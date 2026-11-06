package fakeapp_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/fakeapp"
)

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	fakeapp.Handler("echo").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("want 200 ok, got %d %q", rec.Code, rec.Body.String())
	}
}

// The echo shows every header that reached the app, so a test can prove what
// a relay forwarded and what it removed.
func TestEchoesTheRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions?stream=false", strings.NewReader("12345"))
	req.Header.Set("Livepeer-Session-Id", "s1")
	req.Header.Set("Livepeer-Payment", "ticket")
	rec := httptest.NewRecorder()
	fakeapp.Handler("echo").ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("want 200 JSON, got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var got fakeapp.Echo
	body, _ := io.ReadAll(rec.Body)
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("answer is not an Echo: %v\n%s", err, body)
	}
	want := fakeapp.Echo{App: "echo", Method: "POST", Path: "/v1/chat/completions", Query: "stream=false", BodyBytes: 5}
	if got.App != want.App || got.Method != want.Method || got.Path != want.Path || got.Query != want.Query || got.BodyBytes != want.BodyBytes {
		t.Fatalf("want %+v, got %+v", want, got)
	}
	for name, value := range map[string]string{"Livepeer-Session-Id": "s1", "Livepeer-Payment": "ticket"} {
		if values := got.Headers[name]; len(values) != 1 || values[0] != value {
			t.Errorf("header %s: want [%s], got %v", name, value, values)
		}
	}
}
