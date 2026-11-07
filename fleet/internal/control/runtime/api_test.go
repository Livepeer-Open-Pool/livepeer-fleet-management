package runtime_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
)

// token is the operator's API token.
const (
	token = "operator-token"
	image = "ghcr.io/example/vllm@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type api struct {
	t   *testing.T
	url string
}

func controlAPI(t *testing.T) api {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewServer(runtime.Handler(service.New(s), runtime.HashToken(token), slog.New(slog.NewJSONHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	return api{t, srv.URL}
}

// call sends a request with the operator's token, decodes a 2xx answer into
// out with the generated contract, and returns the status and raw body.
func (a api) call(method, path, body string, out any) (int, string) {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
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
	return `{"id":"` + id + `","capability":"chat","image":"` + image + `","port":8000,"mode":"single-shot","capacity":4,` +
		`"price_usd":"` + price + `","price_unit":"request","events_path":""}`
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
	if got.PriceUSD != "0.003" || got.Image != image {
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
	if status, body := a.call("POST", "/v1/servers", `{"id":"gpu-1","deployments":["chat"]}`, &added); status != 201 {
		t.Fatalf("add: %d %s", status, body)
	}
	if added.Server.Rotation != "out" || len(added.Server.Deployments) != 1 {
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
	if status, _ := a.call("POST", "/v1/servers", `{"id":"gpu-1","deployments":[]}`, nil); status != 409 {
		t.Errorf("a second gpu-1: want 409, got %d", status)
	}
	if status, why := a.call("POST", "/v1/servers", `{"id":"gpu-2","deployments":["nope"]}`, nil); status != 400 || !strings.Contains(why, "nope") {
		t.Errorf("an unknown deployment: %d %q", status, why)
	}
}

func TestAServersAssignmentsChangeAndItCanBeRemoved(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	a.call("POST", "/v1/servers", `{"id":"gpu-1","deployments":[]}`, nil)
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
