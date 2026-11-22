package runtime_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/forwarding/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

// seen is what fleet control was asked.
type seen struct {
	method, uri, auth, cookie, origin, body string
}

type fleet struct {
	mu    sync.Mutex
	asked []seen
}

func (f *fleet) last() seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked[len(f.asked)-1]
}

func setup(t *testing.T) (pool string, f *fleet, log *audit.Log, operator, wallet string, stop func()) {
	t.Helper()
	f = &fleet{}
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.asked = append(f.asked, seen{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), r.Header.Get("Cookie"),
			r.Header.Get("Origin"), string(body)})
		f.mu.Unlock()
		w.Header().Set("Access-Control-Allow-Origin", "https://console.example")
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/missing") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"no server has the id missing"}`))
			return
		}
		_, _ = w.Write([]byte(`{"servers":[]}`))
	}))
	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if log, err = audit.Open(db.Write, db.Read); err != nil {
		t.Fatal(err)
	}
	tokens, _ := session.NewTokens([]byte(strings.Repeat("s", 40)), time.Hour, func() time.Time { return noon })
	target, _ := url.Parse(control.URL + "/")
	mux := http.NewServeMux()
	runtime.Forward{Control: target, Token: "control-token", Gate: session.Gate{Tokens: tokens}, Audit: log,
		Now: func() time.Time { return noon }, Log: slog.New(slog.DiscardHandler),
		// The pool's members' servers: every id that starts with "5b0e7d2a91c4-".
		MembersServer: func(_ context.Context, id string) (bool, error) { return strings.HasPrefix(id, "5b0e7d2a91c4-"), nil },
	}.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	operator, _ = tokens.Issue(session.Operator, "ops@open-pool.com")
	wallet, _ = tokens.Issue(session.Wallet, "0xAbC")
	return srv.URL, f, log, operator, wallet, control.Close
}

func send(t *testing.T, method, url, token, body string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Cookie", "a=b")
	req.Header.Set("Origin", "https://admin.open-pool.com")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res, string(data)
}

func TestTheOperatorsFleetCallsGoToFleetControlWithThePoolsToken(t *testing.T) {
	pool, f, log, operator, _, _ := setup(t)

	res, body := send(t, http.MethodGet, pool+"/fleet/v1/servers?owner=member", operator, "")
	if res.StatusCode != http.StatusOK || body != `{"servers":[]}` || res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("%d %s %v", res.StatusCode, body, res.Header)
	}
	got := f.last()
	if got.method != "GET" || got.uri != "/v1/servers?owner=member" || got.auth != "Bearer control-token" || got.cookie != "" ||
		got.origin != "" {
		t.Fatalf("fleet control saw %+v", got)
	}

	// A change is forwarded with its body, and audited once fleet control
	// has made it; a refusal is answered as fleet control gave it.
	if res, _ := send(t, http.MethodPost, pool+"/fleet/v1/servers/gpu-1/retire", operator, `{}`); res.StatusCode != http.StatusOK {
		t.Fatalf("%d", res.StatusCode)
	}
	if got := f.last(); got.method != "POST" || got.uri != "/v1/servers/gpu-1/retire" || got.body != "{}" {
		t.Fatalf("%+v", got)
	}
	if res, body := send(t, http.MethodDelete, pool+"/fleet/v1/servers/missing", operator, ""); res.StatusCode != http.StatusNotFound ||
		!strings.Contains(body, "no server has the id missing") {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	entries, _, _ := log.Page(context.Background(), 0, 10)
	if len(entries) != 1 || entries[0].Actor != "ops@open-pool.com" || entries[0].Action != "fleet.call" ||
		entries[0].Subject != "POST /v1/servers/gpu-1/retire" {
		t.Fatalf("audited %+v", entries)
	}
}

func TestOnlyTheOperatorsFleetEndpointsAreForwarded(t *testing.T) {
	pool, f, _, operator, wallet, stop := setup(t)
	for token, want := range map[string]int{"": http.StatusUnauthorized, wallet: http.StatusUnauthorized} {
		if res, _ := send(t, http.MethodGet, pool+"/fleet/v1/servers", token, ""); res.StatusCode != want {
			t.Errorf("%q: %d, want %d", token, res.StatusCode, want)
		}
	}
	for _, path := range []string{"/fleet/v1/relay/config", "/fleet/v1/relay/usage", "/fleet/healthz", "/fleet/v1/../v1/relay/config",
		"/fleet/v2/servers"} {
		if res, _ := send(t, http.MethodGet, pool+path, operator, ""); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	if res, _ := send(t, http.MethodPatch, pool+"/fleet/v1/servers/gpu-1", operator, ""); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("PATCH: %d", res.StatusCode)
	}
	if len(f.asked) != 0 {
		t.Fatalf("fleet control was asked %+v", f.asked)
	}
	stop()
	if res, body := send(t, http.MethodGet, pool+"/fleet/v1/servers", operator, ""); res.StatusCode != http.StatusBadGateway ||
		!strings.Contains(body, "fleet control did not answer") {
		t.Fatalf("fleet control down: %d %s", res.StatusCode, body)
	}
}

func TestAMembersServerIsRetiredThroughThePoolNotTheFleetPages(t *testing.T) {
	pool, f, _, operator, _, stop := setup(t)
	defer stop()
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/fleet/v1/servers/5b0e7d2a91c4-1/retire"},
		{http.MethodDelete, "/fleet/v1/servers/5b0e7d2a91c4-1"},
	} {
		res, body := send(t, c.method, pool+c.path, operator, "")
		if res.StatusCode != http.StatusConflict || !strings.Contains(body, "member's page") {
			t.Errorf("%s %s: %d %s", c.method, c.path, res.StatusCode, body)
		}
	}
	if len(f.asked) != 0 {
		t.Fatalf("fleet control was asked: %+v", f.asked)
	}
	// The operator's own servers are retired and removed as before.
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/fleet/v1/servers/gpu-1/retire"},
		{http.MethodDelete, "/fleet/v1/servers/gpu-1"},
	} {
		if res, body := send(t, c.method, pool+c.path, operator, ""); res.StatusCode != http.StatusOK {
			t.Errorf("%s %s: %d %s", c.method, c.path, res.StatusCode, body)
		}
	}
}

func TestWhatAMembersServerRunsIsNotChangedThroughTheFleetPages(t *testing.T) {
	pool, f, _, operator, _, stop := setup(t)
	defer stop()
	res, body := send(t, http.MethodPut, pool+"/fleet/v1/servers/5b0e7d2a91c4-1/deployments", operator, `{"deployments":["image"]}`)
	if res.StatusCode != http.StatusConflict || !strings.Contains(body, "server 5b0e7d2a91c4-1 is a member's, and the pool keeps what it runs: change it on the member's page") {
		t.Errorf("a member's server: %d %s", res.StatusCode, body)
	}
	if len(f.asked) != 0 {
		t.Fatalf("fleet control was asked: %+v", f.asked)
	}
	// The operator's own servers change as before.
	if res, body := send(t, http.MethodPut, pool+"/fleet/v1/servers/gpu-1/deployments", operator, `{"deployments":["image"]}`); res.StatusCode != http.StatusOK {
		t.Errorf("the operator's server: %d %s", res.StatusCode, body)
	}
}

// The deployments page shows each rollout's progress, and the servers page a
// server's test results and its agent's image: all are fleet control's to say.
func TestRolloutsAgentsAndTestResultsAreForwarded(t *testing.T) {
	pool, f, _, operator, _, stop := setup(t)
	defer stop()
	for _, path := range []string{"/fleet/v1/rollouts", "/fleet/v1/agents", "/fleet/v1/servers/gpu-1/test-results"} {
		if res, body := send(t, http.MethodGet, pool+path, operator, ""); res.StatusCode == http.StatusNotFound && strings.Contains(body, "the pool forwards only") {
			t.Errorf("GET %s was not forwarded: %s", path, body)
			continue
		}
		if got := f.last(); got.method != http.MethodGet || got.uri != strings.TrimPrefix(path, "/fleet") {
			t.Errorf("GET %s reached fleet control as %+v", path, got)
		}
	}
	if res, _ := send(t, http.MethodGet, pool+"/fleet/v1/rollouts/chat", operator, ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("a path under rollouts, which fleet control has none of: %d", res.StatusCode)
	}
}

func TestTheFilesTestsUploadAreForwarded(t *testing.T) {
	pool, f, _, operator, _, stop := setup(t)
	defer stop()
	file := "sha256:" + strings.Repeat("ab", 32)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/fleet/v1/test-files", ""},
		{http.MethodPost, "/fleet/v1/test-files", "--x\r\nContent-Disposition: form-data; name=\"file\"; filename=\"clip.mp3\"\r\n\r\nID3\r\n--x--\r\n"},
		{http.MethodGet, "/fleet/v1/test-files/" + file, ""},
		{http.MethodGet, "/fleet/v1/test-files/sample:speech.wav", ""},
	} {
		if res, body := send(t, c.method, pool+c.path, operator, c.body); res.StatusCode == http.StatusNotFound && strings.Contains(body, "the pool forwards only") {
			t.Errorf("%s %s was not forwarded: %s", c.method, c.path, body)
			continue
		}
		if got := f.last(); got.method != c.method || got.uri != strings.TrimPrefix(c.path, "/fleet") || got.body != c.body {
			t.Errorf("%s %s reached fleet control as %+v", c.method, c.path, got)
		}
	}
	// The relays' own way to them is not the operator's.
	if res, _ := send(t, http.MethodGet, pool+"/fleet/v1/relay/test-files/"+file, operator, ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("the relays' path: %d", res.StatusCode)
	}
}

func TestAMembersServerIsNotCappedThroughTheFleetPages(t *testing.T) {
	pool, f, _, operator, _, stop := setup(t)
	defer stop()
	res, body := send(t, http.MethodPut, pool+"/fleet/v1/servers/5b0e7d2a91c4-1/instances/chat/capacity", operator, `{"capacity":4}`)
	if res.StatusCode != http.StatusConflict || !strings.Contains(body, "server 5b0e7d2a91c4-1 is a member's, and the pool keeps what it runs: change it on the member's page") {
		t.Errorf("a member's server: %d %s", res.StatusCode, body)
	}
	if len(f.asked) != 0 {
		t.Fatalf("fleet control was asked: %+v", f.asked)
	}
	// The operator's own servers are capped as before.
	if res, body := send(t, http.MethodPut, pool+"/fleet/v1/servers/gpu-1/instances/chat/capacity", operator, `{"capacity":4}`); res.StatusCode == http.StatusConflict {
		t.Errorf("the operator's server: %d %s", res.StatusCode, body)
	}
}
