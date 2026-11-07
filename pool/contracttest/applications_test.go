//go:build contract

package contracttest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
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

func TestApprovalLeavesTheMembersServersInFleetControlOnProbation(t *testing.T) {
	ctx := context.Background()
	control := fleetControl(t)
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

	people, err := peoplestore.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = people.Close() })
	log := slog.New(slog.DiscardHandler)
	mailer, err := mail.New(nil, os.ReadFile, log)
	if err != nil {
		t.Fatal(err)
	}
	apps := &peopleservice.Applications{Store: people, Mail: mailer, Region: "us-east", RegionName: "US East",
		AdminSite: "https://admin.open-pool.com", OperatorEmail: "ops@open-pool.com", Now: time.Now, NewID: peopleservice.RandomID, Log: log,
		Fleet: peopleruntime.Fleet{API: control, Token: operatorToken, HTTP: &http.Client{Timeout: 10 * time.Second}}}
	if _, err := (&peopleservice.Terms{Store: people, Now: time.Now}).Publish(ctx, peopletypes.Global, "Be good."); err != nil {
		t.Fatal(err)
	}

	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	alice := crypto.PubkeyToAddress(key.PublicKey).Hex()
	draft := peopletypes.Draft{DisplayName: "Alice", Servers: []peopletypes.ServerSpec{
		{Label: "big", GPUs: []peopletypes.GPU{{Model: "NVIDIA RTX 4090", Count: 2}}},
		{Label: "small", GPUs: []peopletypes.GPU{{Model: "NVIDIA RTX 3060", Count: 1}}},
	}}
	message, err := apps.Message(ctx, alice, draft)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := crypto.Sign(accounts.TextHash([]byte(message)), key)
	if err != nil {
		t.Fatal(err)
	}
	sig[crypto.RecoveryIDOffset] += 27
	app, err := apps.Submit(ctx, alice, draft, hexutil.Encode(sig))
	if err != nil {
		t.Fatal(err)
	}

	// An approval naming a deployment fleet control does not have changes
	// nothing.
	if _, err := apps.Approve(ctx, app.ID, [][]string{{"paint"}, {}}); err == nil {
		t.Fatal("approved with a deployment fleet control does not have")
	}
	m, err := apps.Approve(ctx, app.ID, [][]string{{chat.ID}, {}})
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
