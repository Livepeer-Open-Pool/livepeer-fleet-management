package runtime_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/runtime"
)

// reporting is the pool's public API with its log and clock in a test's
// hands, and what posts a site's error report to it, as a browser's beacon
// does: with no token, as text/plain.
func reporting(t *testing.T) (post func(body string) int, log *bytes.Buffer, pass func(time.Duration)) {
	t.Helper()
	log = &bytes.Buffer{}
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	mux := http.NewServeMux()
	runtime.API{Now: func() time.Time { return now }, Log: slog.New(slog.NewJSONHandler(log, nil))}.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	post = func(body string) int {
		t.Helper()
		resp, err := http.Post(srv.URL+"/v1/public/client-errors", "text/plain;charset=UTF-8", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	return post, log, func(d time.Duration) { now = now.Add(d) }
}

const siteError = `{"app":"member","page":"/servers","message":"x is undefined","stack":"TypeError: x is undefined\n    at view (index.js:1:2)","component":"pool-member","phase":"view"}`

// An error in a site of the pool's is logged by its region's pool, where
// the operator reads; a visitor of the public site has no sign-in to send.
func TestAnErrorASiteReportsIsLogged(t *testing.T) {
	post, log, _ := reporting(t)
	if status := post(siteError); status != http.StatusNoContent {
		t.Fatalf("a report: %d", status)
	}
	var line map[string]any
	if err := json.Unmarshal(log.Bytes(), &line); err != nil {
		t.Fatalf("the log is one JSON line: %v\n%s", err, log)
	}
	for key, want := range map[string]any{"level": "WARN", "event": "client_error", "app": "member", "page": "/servers",
		"message": "x is undefined", "client_component": "pool-member", "phase": "view",
		"stack": "TypeError: x is undefined\n    at view (index.js:1:2)"} {
		if line[key] != want {
			t.Errorf("logged %s = %v, want %v", key, line[key], want)
		}
	}
}

// The endpoint faces the internet: what does not hold to the contract is
// refused and logged nowhere, and a body is read only so far.
func TestASitesReportThatDoesNotHoldIsRefusedAndNotLogged(t *testing.T) {
	post, log, _ := reporting(t)
	for what, body := range map[string]string{
		"not JSON":             `boom`,
		"a page with a query":  strings.Replace(siteError, `"/servers"`, `"/sign-in?code=123456"`, 1),
		"a message over lines": strings.Replace(siteError, `x is undefined","stack`, `x\n{\"event\":\"start\"}","stack`, 1),
		"a stack too long":     strings.Replace(siteError, `TypeError`, strings.Repeat("a", 1100), 1),
		"a body too long":      strings.Replace(siteError, `"phase":"view"`, `"phase":"view","more":"`+strings.Repeat("a", 20_000)+`"`, 1),
	} {
		if status := post(body); status != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", what, status)
		}
	}
	if log.Len() != 0 {
		t.Fatalf("a refused report was logged:\n%s", log)
	}
}

// Whoever floods the endpoint writes thirty lines a minute to the pool's
// log, and no more.
func TestOnlySoManyOfTheSitesReportsAMinuteAreLogged(t *testing.T) {
	post, log, pass := reporting(t)
	for i := range 30 {
		if status := post(siteError); status != http.StatusNoContent {
			t.Fatalf("report %d: %d", i+1, status)
		}
	}
	for range 500 {
		if status := post(siteError); status != http.StatusTooManyRequests {
			t.Fatalf("a report over the limit: %d, want 429", status)
		}
	}
	if n := strings.Count(log.String(), "\n"); n != 31 {
		t.Fatalf("the flood wrote %d lines; want 30 reports and one line saying the rest are dropped", n)
	}
	if !strings.Contains(log.String(), `"event":"client_errors_limited"`) {
		t.Fatalf("nothing says reports are being dropped:\n%s", log)
	}
	pass(time.Minute)
	if status := post(siteError); status != http.StatusNoContent {
		t.Fatalf("a report a minute later: %d", status)
	}
}
