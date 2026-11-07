package runtime_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
)

const console = "https://console.example.com"

func withConsole(t *testing.T) string {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewServer(runtime.API{Control: service.New(s), OperatorSHA256: runtime.HashToken(token),
		RelaySHA256: runtime.HashToken(relayToken), RelayWait: time.Second, ConsoleOrigins: []string{console},
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))}.Handler())
	t.Cleanup(srv.Close)
	return srv.URL
}

func ask(t *testing.T, method, url, origin string, headers map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestTheConsoleMayCallTheOperatorsAPIFromItsOrigin(t *testing.T) {
	url := withConsole(t)
	pre := ask(t, http.MethodOptions, url+"/v1/servers", console, map[string]string{
		"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "authorization, content-type"})
	if pre.StatusCode != http.StatusNoContent || pre.Header.Get("Access-Control-Allow-Origin") != console ||
		pre.Header.Get("Access-Control-Allow-Headers") != "Authorization, Content-Type" ||
		pre.Header.Get("Access-Control-Allow-Methods") != "GET, POST, PUT, DELETE" {
		t.Fatalf("a preflight from the console: %d %v", pre.StatusCode, pre.Header)
	}
	got := ask(t, http.MethodGet, url+"/v1/servers", console, map[string]string{"Authorization": "Bearer " + token})
	if got.StatusCode != http.StatusOK || got.Header.Get("Access-Control-Allow-Origin") != console || got.Header.Get("Vary") != "Origin" {
		t.Fatalf("a request from the console: %d %v", got.StatusCode, got.Header)
	}
	refused := ask(t, http.MethodGet, url+"/v1/servers", console, nil)
	if refused.StatusCode != http.StatusUnauthorized || refused.Header.Get("Access-Control-Allow-Origin") != console {
		t.Fatalf("the console reads a refusal too: %d %v", refused.StatusCode, refused.Header)
	}
}

func TestNoOtherOriginAndNoRelayEndpointGetsCORS(t *testing.T) {
	url := withConsole(t)
	for _, c := range []struct{ path, origin string }{
		{"/v1/servers", "https://elsewhere.example.com"},
		{"/v1/relay/config", console},
	} {
		pre := ask(t, http.MethodOptions, url+c.path, c.origin, map[string]string{"Access-Control-Request-Method": "GET"})
		if pre.Header.Get("Access-Control-Allow-Origin") != "" || pre.StatusCode == http.StatusNoContent {
			t.Errorf("%s from %s: %d %v", c.path, c.origin, pre.StatusCode, pre.Header)
		}
	}
}
