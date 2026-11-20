package runtime_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// token is the operator's API token; relayToken is the relays'.
const (
	token      = "operator-token"
	relayToken = "relay-token"
	image      = "ghcr.io/example/vllm@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type api struct {
	t   *testing.T
	url string
	key ed25519.PrivateKey // fleet control's signing key
	// control is the service behind the API, for a test to make the passes
	// the running service makes on a timer.
	control *service.Control
}

func controlAPI(t *testing.T) api { return controlAPIWith(t, types.AgentSetup{}) }

// controlAPIWith is the Control API with this agent setup in its config.
func controlAPIWith(t *testing.T, agent types.AgentSetup) api {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	c := service.New(s)
	c.Key = key
	srv := httptest.NewServer(runtime.API{Control: c, OperatorSHA256: runtime.HashToken(token),
		RelaySHA256: runtime.HashToken(relayToken), RelayWait: 200 * time.Millisecond, Agent: agent,
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))}.Handler())
	t.Cleanup(srv.Close)
	return api{t, srv.URL, key, c}
}

// call sends a request with the operator's token, decodes a 2xx answer into
// out with the generated contract, and returns the status and raw body.
func (a api) call(method, path, body string, out any) (int, string) {
	a.t.Helper()
	return a.callAs(token, method, path, body, out)
}

// callAs is call with another token.
func (a api) callAs(bearer, method, path, body string, out any) (int, string) {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var e contracts.Error
		if err := json.Unmarshal(raw, &e); err != nil {
			a.t.Fatalf("%s %s answered %d with something other than an Error: %s", method, path, resp.StatusCode, raw)
		}
		return resp.StatusCode, e.Error
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			a.t.Fatalf("%s %s answered with something that breaks its contract: %v\n%s", method, path, err, raw)
		}
	}
	return resp.StatusCode, string(raw)
}

func deployment(id, price string) string {
	return `{"id":"` + id + `","capability":"chat","image":"` + image + `","command":["--model","Qwen/Qwen2.5-7B-Instruct"],` +
		`"env":[{"name":"PROMPT","value":"cost: $5"}],"port":8000,"gpus":"none","shm_size":"8g","cache_path":"/cache",` +
		`"mode":"single-shot","capacity":4,"price_usd":"` + price + `","price_unit":"request","events_path":"","envelope":""}`
}

// withEnvelope is a deployment with this envelope, a JSON string's contents.
func withEnvelope(id, envelope string) string {
	quoted, _ := json.Marshal(envelope)
	return strings.Replace(deployment(id, "0.002"), `"envelope":""`, `"envelope":`+string(quoted), 1)
}

// A deployment's envelope is the live runner standard's: fleet control keeps
// it and gives it to relays exactly as the operator wrote it, since the
// standard counts its bytes as registered. It reads none of its keys, so one
// the standard adds, as v0.3.0 added reasoning, needs nothing here.
func TestADeploymentsEnvelopeReachesRelaysAsItWasGiven(t *testing.T) {
	a := controlAPI(t)
	const envelope = `{"runner_contract":1,"deployment_revision":"sha256:` +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" + `","endpoints":{"chat_completions":{"profile":"openai.chat.v2"}},` +
		`"reasoning":{"default":"off"}}`
	var got contracts.Deployment
	if status, body := a.call("PUT", "/v1/deployments/chat", withEnvelope("chat", envelope), &got); status != 200 || got.Envelope != envelope {
		t.Fatalf("put: %d %s", status, body)
	}
	a.call("GET", "/v1/deployments/chat", "", &got)
	if got.Envelope != envelope {
		t.Fatalf("read back %q", got.Envelope)
	}
	var cfg contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &cfg)
	if len(cfg.Deployments) != 1 || cfg.Deployments[0].Envelope != envelope {
		t.Fatalf("the relay got %+v", cfg.Deployments)
	}
}

func TestAnEnvelopeTheNodeCouldNotCarryIsRefusedSayingWhy(t *testing.T) {
	a := controlAPI(t)
	if status, why := a.call("PUT", "/v1/deployments/chat", withEnvelope("chat", `{not json}`), nil); status != 400 || !strings.Contains(why, "envelope") {
		t.Errorf("an envelope that is not JSON: %d %q", status, why)
	}
	long := `{"attributes":{"note":"` + strings.Repeat("x", 1024) + `"}}`
	if status, why := a.call("PUT", "/v1/deployments/chat", withEnvelope("chat", long), nil); status != 400 || !strings.Contains(why, "1,024") {
		t.Errorf("an envelope over 1,024 bytes: %d %q", status, why)
	}
	if status, _ := a.call("GET", "/v1/deployments/chat", "", nil); status != 404 {
		t.Errorf("a refused deployment is not kept: %d", status)
	}
}

func TestEveryCallButHealthNeedsTheOperatorsToken(t *testing.T) {
	a := controlAPI(t)
	for _, auth := range []string{"", "Bearer wrong", token} {
		req, _ := http.NewRequest(http.MethodGet, a.url+"/v1/deployments", nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("authorization %q: want 401, got %d", auth, resp.StatusCode)
		}
	}
	resp, _ := http.Get(a.url + "/healthz")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("healthz: got %d", resp.StatusCode)
	}
}

func TestADeploymentIsPutReadAndListed(t *testing.T) {
	a := controlAPI(t)
	var put, got contracts.Deployment
	if status, body := a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), &put); status != 200 {
		t.Fatalf("put: %d %s", status, body)
	}
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.003"), &put)
	a.call("GET", "/v1/deployments/chat", "", &got)
	if got.PriceUSD != "0.003" || got.Image != image || got.GPUs != "none" || got.ShmSize != "8g" || got.CachePath != "/cache" ||
		len(got.Command) != 2 || len(got.Env) != 1 || got.Env[0].Value != "cost: $5" {
		t.Fatalf("got %+v", got)
	}
	var list contracts.DeploymentList
	a.call("GET", "/v1/deployments", "", &list)
	if len(list.Deployments) != 1 {
		t.Fatalf("got %+v", list)
	}
	if status, _ := a.call("GET", "/v1/deployments/nope", "", nil); status != 404 {
		t.Fatalf("want 404, got %d", status)
	}
}

func TestABadDeploymentIsRefusedSayingWhy(t *testing.T) {
	a := controlAPI(t)
	unpinned := strings.Replace(deployment("chat", "0.002"), image, "ghcr.io/example/vllm:latest", 1)
	if status, why := a.call("PUT", "/v1/deployments/chat", unpinned, nil); status != 400 || !strings.Contains(why, "image") {
		t.Errorf("an unpinned image: %d %q", status, why)
	}
	if status, why := a.call("PUT", "/v1/deployments/other", deployment("chat", "0.002"), nil); status != 400 || !strings.Contains(why, "id") {
		t.Errorf("a body for another id: %d %q", status, why)
	}
}

func TestAServersCredentialIsShownOnceWhenItIsAdded(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	var added contracts.ServerCredential
	if status, body := a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":["chat"]}`, &added); status != 201 {
		t.Fatalf("add: %d %s", status, body)
	}
	if len(added.Server.Instances) != 1 || added.Server.Instances[0].Rotation != "probation" || len(added.Server.Deployments) != 1 {
		t.Fatalf("got %+v", added)
	}
	_, raw := a.call("GET", "/v1/servers/gpu-1", "", &contracts.Server{})
	if strings.Contains(raw, added.Credential) {
		t.Fatal("the credential is shown again")
	}
	var fresh contracts.ServerCredential
	a.call("POST", "/v1/servers/gpu-1/credential", "", &fresh)
	if fresh.Credential == added.Credential {
		t.Fatal("a new credential was not issued")
	}
	if status, _ := a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":[]}`, nil); status != 409 {
		t.Errorf("a second gpu-1: want 409, got %d", status)
	}
	if status, why := a.call("POST", "/v1/servers", `{"id":"gpu-2","owner_id":"operator","deployments":["nope"]}`, nil); status != 400 || !strings.Contains(why, "nope") {
		t.Errorf("an unknown deployment: %d %q", status, why)
	}
}

func TestAServersAssignmentsChangeAndItCanBeRemoved(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":[]}`, nil)
	var server contracts.Server
	if status, body := a.call("PUT", "/v1/servers/gpu-1/deployments", `{"deployments":["chat"]}`, &server); status != 200 || len(server.Deployments) != 1 {
		t.Fatalf("assign: %d %s", status, body)
	}
	if status, _ := a.call("DELETE", "/v1/deployments/chat", "", nil); status != 409 {
		t.Errorf("deleting an assigned deployment: want 409, got %d", status)
	}
	var list contracts.ServerList
	a.call("GET", "/v1/servers", "", &list)
	if len(list.Servers) != 1 {
		t.Fatalf("got %+v", list)
	}
	if status, _ := a.call("DELETE", "/v1/servers/gpu-1", "", nil); status != 204 {
		t.Fatalf("remove: %d", status)
	}
	if status, _ := a.call("GET", "/v1/servers/gpu-1", "", nil); status != 404 {
		t.Fatalf("a removed server: want 404, got %d", status)
	}
	if status, _ := a.call("DELETE", "/v1/deployments/chat", "", nil); status != 204 {
		t.Fatalf("delete: %d", status)
	}
}

func TestEachTokenOpensOnlyItsOwnEndpoints(t *testing.T) {
	a := controlAPI(t)
	if status, _ := a.callAs(token, "GET", "/v1/relay/config", "", nil); status != 401 {
		t.Errorf("the operator's token on the relay endpoint: want 401, got %d", status)
	}
	if status, _ := a.callAs(relayToken, "GET", "/v1/deployments", "", nil); status != 401 {
		t.Errorf("the relay token on an operator endpoint: want 401, got %d", status)
	}
}

func TestARelayGetsEveryDeploymentAndServerWithItsCredentialsHash(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	var added contracts.ServerCredential
	a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":["chat"]}`, &added)
	var cfg contracts.RelayConfig
	if status, body := a.callAs(relayToken, "GET", "/v1/relay/config", "", &cfg); status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	if cfg.Revision < 2 || len(cfg.Deployments) != 1 || cfg.Deployments[0].PriceUSD != "0.002" || len(cfg.Servers) != 1 {
		t.Fatalf("got %+v", cfg)
	}
	if cfg.Servers[0].CredentialSHA256 != runtime.HashToken(added.Credential) {
		t.Fatal("the relay should get the credential's SHA-256")
	}
}

func TestARelayWaitingAfterItsRevisionHearsOfTheNextChange(t *testing.T) {
	a := controlAPI(t)
	a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":[]}`, nil)
	var now contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &now)
	got := make(chan contracts.RelayConfig, 1)
	go func() {
		var next contracts.RelayConfig
		a.callAs(relayToken, "GET", "/v1/relay/config?after="+strconv.FormatInt(now.Revision, 10), "", &next)
		got <- next
	}()
	time.Sleep(50 * time.Millisecond)
	var fresh contracts.ServerCredential
	a.call("POST", "/v1/servers/gpu-1/credential", "", &fresh)
	next := <-got
	if next.Revision <= now.Revision || next.Servers[0].CredentialSHA256 != runtime.HashToken(fresh.Credential) {
		t.Fatalf("want the new credential at a later revision than %d, got %+v", now.Revision, next)
	}
}

func TestAWaitWithNothingNewEndsWithTheSameRevision(t *testing.T) {
	a := controlAPI(t)
	var now, later contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &now)
	start := time.Now()
	a.callAs(relayToken, "GET", "/v1/relay/config?after="+strconv.FormatInt(now.Revision, 10), "", &later)
	if later.Revision != now.Revision || time.Since(start) < 150*time.Millisecond {
		t.Fatalf("want the same revision after the wait, got %d after %v", later.Revision, time.Since(start))
	}
	if status, _ := a.callAs(relayToken, "GET", "/v1/relay/config?after=soon", "", nil); status != 400 {
		t.Errorf("a revision that is not a number: want 400, got %d", status)
	}
}
