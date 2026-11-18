package runtime_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
)

// reporting is a Control API whose log and clock a test holds, and what
// posts a browser's error report to it, with no token.
func reporting(t *testing.T) (post func(body string) int, log *bytes.Buffer, pass func(time.Duration)) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	log = &bytes.Buffer{}
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(runtime.API{Control: service.New(s), OperatorSHA256: runtime.HashToken(token),
		RelaySHA256: runtime.HashToken(relayToken), ConsoleOrigins: []string{"https://console.example.com"},
		Now: func() time.Time { return now }, Log: slog.New(slog.NewJSONHandler(log, nil))}.Handler())
	t.Cleanup(srv.Close)
	post = func(body string) int {
		t.Helper()
		// As navigator.sendBeacon sends a string: text/plain, which needs no preflight.
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/client-errors", strings.NewReader(body))
		req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
		req.Header.Set("Origin", "https://console.example.com")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	return post, log, func(d time.Duration) { now = now.Add(d) }
}

const consoleError = `{"app":"fleet-console","page":"/deployments","message":"x is undefined","stack":"TypeError: x is undefined\n    at view (index.js:1:2)","component":"fleet-deployments","phase":"view"}`

// An error in the console happens before sign-in as well as after, so its
// report carries no token; fleet control logs it where the operator reads.
func TestAnErrorTheConsoleReportsIsLogged(t *testing.T) {
	post, log, _ := reporting(t)
	if status := post(consoleError); status != http.StatusNoContent {
		t.Fatalf("a report: %d", status)
	}
	var line map[string]any
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatalf("the log is one JSON line: %v\n%s", err, log)
	}
	for key, want := range map[string]any{"level": "WARN", "event": "client_error", "app": "fleet-console", "page": "/deployments",
		"message": "x is undefined", "client_component": "fleet-deployments", "phase": "view",
		"stack": "TypeError: x is undefined\n    at view (index.js:1:2)"} {
		if line[key] != want {
			t.Errorf("logged %s = %v, want %v", key, line[key], want)
		}
	}
}

// Anyone who reaches fleet control can post here: what does not hold to the
// contract is refused and logged nowhere, and a body is read only so far.
func TestAReportThatDoesNotHoldIsRefusedAndNotLogged(t *testing.T) {
	post, log, _ := reporting(t)
	for what, body := range map[string]string{
		"not JSON":             `boom`,
		"a page with a query":  strings.Replace(consoleError, `"/deployments"`, `"/deployments?token=secret"`, 1),
		"a message over lines": strings.Replace(consoleError, `x is undefined","stack`, `x\n{\"event\":\"start\"}","stack`, 1),
		"a stack too long":     strings.Replace(consoleError, `TypeError`, strings.Repeat("a", 1100), 1),
		"a body too long":      strings.Replace(consoleError, `"phase":"view"`, `"phase":"view","more":"`+strings.Repeat("a", 20_000)+`"`, 1),
	} {
		if status := post(body); status != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", what, status)
		}
	}
	if log.Len() != 0 {
		t.Fatalf("a refused report was logged:\n%s", log)
	}
}

// A page that fails in a loop, or someone writing to the log on purpose, is
// held to thirty reports a minute; what is over is counted, and said once.
func TestOnlySoManyReportsAMinuteAreLogged(t *testing.T) {
	post, log, pass := reporting(t)
	for i := range 30 {
		if status := post(consoleError); status != http.StatusNoContent {
			t.Fatalf("report %d: %d", i+1, status)
		}
	}
	for range 5 {
		if status := post(consoleError); status != http.StatusTooManyRequests {
			t.Fatalf("a report over the limit: %d, want 429", status)
		}
	}
	if n := strings.Count(log.String(), `"event":"client_error"`); n != 30 {
		t.Fatalf("logged %d reports; want 30", n)
	}
	if n := strings.Count(log.String(), `"event":"client_errors_limited"`); n != 1 {
		t.Fatalf("said %d times that reports are being dropped; want once a minute", n)
	}
	pass(time.Minute)
	if status := post(consoleError); status != http.StatusNoContent {
		t.Fatalf("a report a minute later: %d", status)
	}
}

// The operator's endpoints still need the operator's token.
func TestReportingAnErrorOpensNothingElse(t *testing.T) {
	post, _, _ := reporting(t)
	_ = post
	a := controlAPI(t)
	if status, _ := a.callAs("", "GET", "/v1/servers", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("GET /v1/servers with no token: %d", status)
	}
	if status, _ := a.callAs("", "GET", "/v1/client-errors", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("GET /v1/client-errors: %d; nothing reads reports back", status)
	}
}
