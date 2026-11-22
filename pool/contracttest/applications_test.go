//go:build contract

package contracttest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	peopleruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/runtime"
	peopleservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/service"
	peoplestore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	peopletypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/mail"
)

// operator calls fleet control's Control API with the operator's token and
// decodes the answer into out, when there is one.
func operator(t *testing.T, method, url string, body, out any) int {
	t.Helper()
	var in io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		in = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, in)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+operatorToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s answered %d %s: %v", method, url, res.StatusCode, data, err)
		}
	}
	return res.StatusCode
}

// chatDeployment puts the example deployment into fleet control, as the
// operator would, and answers it.
func chatDeployment(t *testing.T, control string) contracts.Deployment {
	t.Helper()
	data, err := os.ReadFile("../../contracts/examples/valid/deployment.json")
	if err != nil {
		t.Fatal(err)
	}
	var chat contracts.Deployment
	if err := json.Unmarshal(data, &chat); err != nil {
		t.Fatal(err)
	}
	if code := operator(t, http.MethodPut, control+"/v1/deployments/"+chat.ID, chat, nil); code != http.StatusOK {
		t.Fatalf("the deployment: %d", code)
	}
	return chat
}

// poolPeople is the pool's people part, on a database of its own, against
// fleet control, with the global terms published.
func poolPeople(t *testing.T, control string) (*peoplestore.Store, *peopleservice.Applications, *peopleservice.Members) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// The audit log's table, which the store writes its entries into.
	if _, err := audit.Open(db.Write, db.Read); err != nil {
		t.Fatal(err)
	}
	store, err := peoplestore.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	mailer, err := mail.New(nil, os.ReadFile, log)
	if err != nil {
		t.Fatal(err)
	}
	fleet := peopleruntime.Fleet{API: control, Token: operatorToken, HTTP: &http.Client{Timeout: 10 * time.Second}}
	apps := &peopleservice.Applications{Store: store, Mail: mailer, Fleet: fleet, Region: "us-east", RegionName: "US East",
		AdminSite: "https://admin.open-pool.com", OperatorEmail: "ops@open-pool.com", Now: time.Now, NewID: peopleservice.RandomID, Log: log}
	members := &peopleservice.Members{Store: store, Mail: mailer, Fleet: fleet, Region: "us-east", RegionName: "US East",
		AdminSite: "https://admin.open-pool.com", OperatorEmail: "ops@open-pool.com", Now: time.Now, NewID: peopleservice.RandomID, Log: log}
	if _, err := (&peopleservice.Terms{Store: store, Now: time.Now}).Publish(context.Background(), "ops@open-pool.com", peopletypes.Global, "Be good."); err != nil {
		t.Fatal(err)
	}
	return store, apps, members
}

// applyAsNewWallet applies with two servers, signed by a new wallet, and
// answers the wallet's address and the application.
func applyAsNewWallet(t *testing.T, apps *peopleservice.Applications) (string, peopletypes.Application) {
	t.Helper()
	ctx := context.Background()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	address := crypto.PubkeyToAddress(key.PublicKey).Hex()
	draft := peopletypes.Draft{DisplayName: "Alice", Servers: []peopletypes.ServerSpec{
		{Label: "big", GPUs: []peopletypes.GPU{{Model: "NVIDIA RTX 4090", Count: 2}}},
		{Label: "small", GPUs: []peopletypes.GPU{{Model: "NVIDIA RTX 3060", Count: 1}}},
	}}
	message, err := apps.Message(ctx, address, draft)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := crypto.Sign(accounts.TextHash([]byte(message)), key)
	if err != nil {
		t.Fatal(err)
	}
	sig[crypto.RecoveryIDOffset] += 27
	app, err := apps.Submit(ctx, address, draft, hexutil.Encode(sig))
	if err != nil {
		t.Fatal(err)
	}
	return address, app
}

func TestApprovalLeavesTheMembersServersInFleetControlOnProbation(t *testing.T) {
	ctx := context.Background()
	control := fleetControl(t)
	chat := chatDeployment(t, control)
	people, apps, _ := poolPeople(t, control)
	_, app := applyAsNewWallet(t, apps)

	// An approval naming a deployment fleet control does not have changes
	// nothing.
	if _, err := apps.Approve(ctx, "ops@open-pool.com", app.ID, [][]string{{"paint"}, {}}); err == nil {
		t.Fatal("approved with a deployment fleet control does not have")
	}
	m, err := apps.Approve(ctx, "ops@open-pool.com", app.ID, [][]string{{chat.ID}, {}})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range m.Servers {
		if s.Registration != peopletypes.Registered {
			t.Fatalf("%+v", m.Servers)
		}
	}

	// Fleet control has both, owned by the member; the first serves chat,
	// on probation until it passes its test.
	var big, small contracts.Server
	if code := operator(t, http.MethodGet, control+"/v1/servers/"+m.Servers[0].ID, nil, &big); code != http.StatusOK {
		t.Fatalf("big: %d", code)
	}
	if big.OwnerID != "member:"+m.ID || len(big.Instances) != 1 || big.Instances[0].DeploymentID != chat.ID ||
		big.Instances[0].Rotation != "probation" {
		t.Fatalf("big: %+v", big)
	}
	if code := operator(t, http.MethodGet, control+"/v1/servers/"+m.Servers[1].ID, nil, &small); code != http.StatusOK ||
		small.OwnerID != "member:"+m.ID || len(small.Instances) != 0 {
		t.Fatalf("small: %d %+v", code, small)
	}

	// Registering again, as after an answer that was lost, finds them the
	// member's and changes nothing.
	if err := people.SetRegistration(ctx, m.Servers[0].ID, peopletypes.Registering, ""); err != nil {
		t.Fatal(err)
	}
	apps.RegisterWaiting(ctx)
	if again, err := people.Member(ctx, m.ID); err != nil || again.Servers[0].Registration != peopletypes.Registered {
		t.Fatalf("%+v, %v", again.Servers, err)
	}
	var list contracts.ServerList
	if code := operator(t, http.MethodGet, control+"/v1/servers", nil, &list); code != http.StatusOK || len(list.Servers) != 2 {
		t.Fatalf("fleet control has %d: %+v", code, list)
	}
}

// credentialHash answers the SHA-256 relays hold for the server's
// credential, read from fleet control as a relay reads it.
func credentialHash(t *testing.T, control, server string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, control+"/v1/relay/config", nil)
	req.Header.Set("Authorization", "Bearer "+relayToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var cfg contracts.RelayConfig
	if err := json.NewDecoder(res.Body).Decode(&cfg); err != nil {
		t.Fatal(err)
	}
	for _, s := range cfg.Servers {
		if s.ID == server {
			return s.CredentialSHA256
		}
	}
	t.Fatalf("relays do not know %s", server)
	return ""
}

func TestAMembersCredentialAndTheServersTheyAskForGoThroughFleetControl(t *testing.T) {
	ctx := context.Background()
	control := fleetControl(t)
	chat := chatDeployment(t, control)
	_, apps, members := poolPeople(t, control)
	alice, app := applyAsNewWallet(t, apps)
	m, err := apps.Approve(ctx, "ops@open-pool.com", app.ID, [][]string{{chat.ID}, {}})
	if err != nil {
		t.Fatal(err)
	}
	big := m.Servers[0].ID

	// Each credential the member takes replaces the one relays hold.
	first, command, err := members.IssueCredential(ctx, alice, big)
	if err != nil {
		t.Fatal(err)
	}
	// It comes with the command that starts the fleet agent with it.
	if !strings.HasPrefix(command, "docker run ") || !strings.Contains(command, " -e FLEET_SERVER_ID="+big+" ") ||
		!strings.Contains(command, " -e FLEET_CREDENTIAL="+first+" ") || !strings.HasSuffix(command, " registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0") {
		t.Fatalf("the command: %s", command)
	}
	if got := credentialHash(t, control, big); got != sha(first) {
		t.Fatalf("relays hold %s, not the first credential's hash", got)
	}
	second, _, err := members.IssueCredential(ctx, alice, big)
	if err != nil {
		t.Fatal(err)
	}
	if got := credentialHash(t, control, big); got != sha(second) || second == first {
		t.Fatalf("relays hold %s after the second", got)
	}

	// A server she asks for reaches fleet control once the operator approves it.
	r, err := members.RequestServer(ctx, alice, peopletypes.ServerSpec{Label: "third",
		GPUs: []peopletypes.GPU{{Model: "NVIDIA RTX 4090", Count: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	var list contracts.ServerList
	if operator(t, http.MethodGet, control+"/v1/servers", nil, &list); len(list.Servers) != 2 {
		t.Fatalf("before approval fleet control has %d servers", len(list.Servers))
	}
	s, err := members.ApproveRequest(ctx, "ops@open-pool.com", r.ID, []string{chat.ID})
	if err != nil || s.Registration != peopletypes.Registered {
		t.Fatalf("%+v, %v", s, err)
	}
	var third contracts.Server
	if code := operator(t, http.MethodGet, control+"/v1/servers/"+s.ID, nil, &third); code != http.StatusOK ||
		third.OwnerID != "member:"+m.ID || len(third.Instances) != 1 || third.Instances[0].Rotation != "probation" {
		t.Fatalf("%d %+v", code, third)
	}
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestABanTakesTheMembersServersOutOfServiceInFleetControl(t *testing.T) {
	ctx := context.Background()
	control := fleetControl(t)
	chat := chatDeployment(t, control)
	_, apps, members := poolPeople(t, control)
	alice, app := applyAsNewWallet(t, apps)
	m, err := apps.Approve(ctx, "ops@open-pool.com", app.ID, [][]string{{chat.ID}, {}})
	if err != nil {
		t.Fatal(err)
	}
	big := m.Servers[0].ID
	credential, _, err := members.IssueCredential(ctx, alice, big)
	if err != nil {
		t.Fatal(err)
	}

	banned, err := members.Ban(ctx, "ops@open-pool.com", m.ID, "Returned garbage.")
	if err != nil || !banned.StandingApplied {
		t.Fatalf("%+v, %v", banned, err)
	}
	var s contracts.Server
	if code := operator(t, http.MethodGet, control+"/v1/servers/"+big, nil, &s); code != http.StatusOK || !s.Instances[0].Hold ||
		s.Instances[0].Rotation != "out" || s.Instances[0].Reason != "member banned: Returned garbage." {
		t.Fatalf("%d %+v", code, s)
	}
	// Relays no longer hold the credential she had, so her server is disconnected.
	if got := credentialHash(t, control, big); got == sha(credential) {
		t.Fatal("relays still hold her credential")
	}

	if _, err := members.Unban(ctx, "ops@open-pool.com", m.ID); err != nil {
		t.Fatal(err)
	}
	if code := operator(t, http.MethodGet, control+"/v1/servers/"+big, nil, &s); code != http.StatusOK || s.Instances[0].Hold {
		t.Fatalf("still held: %d %+v", code, s)
	}
	if _, _, err := members.IssueCredential(ctx, alice, big); err != nil {
		t.Fatalf("a credential after the unban: %v", err)
	}
}
