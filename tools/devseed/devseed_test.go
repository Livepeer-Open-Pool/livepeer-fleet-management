package devseed_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/devseed"
)

// operatorKey is fleet control's public key, as it shows it.
const operatorKey = "O2onvM62pC1io6jQKm8Nc2UyFXcd4kOmOsBIoYtZ2ik"

// fakeappImage is the fake app's image, pinned, as the stack pushes it.
const fakeappImage = "127.0.0.1:20009/fakeapp@sha256:" + "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"

// control stands in for fleet control's API, recording the calls it gets.
type control struct {
	mu      sync.Mutex
	calls   []string
	servers map[string]bool
	issued  int
}

func (c *control) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer op" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(r.Body)
	c.calls = append(c.calls, r.Method+" "+r.URL.Path)
	if r.Method == "POST" && r.URL.Path == "/v1/servers" {
		c.calls = append(c.calls, "added "+string(body))
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/servers/")
	id = strings.Split(id, "/")[0]
	credential := func() {
		c.issued++
		_, _ = io.WriteString(w, `{"server":{"id":"`+id+`","deployments":[],"instances":[],"created_at":"2026-11-06T20:00:00Z"},"credential":"`+strings.Repeat("a", 63)+string(rune('0'+c.issued))+`"}`)
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/v1/signing-key":
		_, _ = io.WriteString(w, `{"public_key":"`+operatorKey+`"}`)
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v1/servers/"):
		if !c.servers[id] {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no server has this id"}`)
			return
		}
		_, _ = io.WriteString(w, `{}`)
	case r.Method == "POST" && r.URL.Path == "/v1/servers":
		var added struct{ ID string }
		_ = json.Unmarshal(body, &added)
		c.servers[added.ID] = true
		id = added.ID
		w.WriteHeader(http.StatusCreated)
		credential()
	case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/credential"):
		credential()
	default:
		_, _ = io.WriteString(w, `{}`)
	}
}

func (c *control) took() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.calls
	c.calls = nil
	return out
}

func TestSeedingCreatesTheStackAndHandsEachAgentItsCredential(t *testing.T) {
	ctl := &control{servers: map[string]bool{}}
	srv := httptest.NewServer(ctl)
	defer srv.Close()
	dir := t.TempDir()
	if err := devseed.Seed(context.Background(), srv.Client(), srv.URL, "op", dir, fakeappImage); err != nil {
		t.Fatal(err)
	}
	first := strings.Join(ctl.took(), "|")
	for _, want := range []string{"PUT /v1/deployments/echo", "PUT /v1/deployments/live", "PUT /v1/deployments/live-far",
		"PUT /v1/deployments/broken", "PUT /v1/deployments/echo/test", "PUT /v1/deployments/live/test",
		"PUT /v1/deployments/live-far/test", "PUT /v1/deployments/broken/test",
		"PUT /v1/deployments/applied", "PUT /v1/deployments/applied/test",
		`added {"deployments":["applied"],"id":"gpu-3","owner_id":"operator"}`,
		"GET /v1/servers/gpu-1", "POST /v1/servers"} {
		if !strings.Contains(first, want) {
			t.Errorf("the first seeding did not %s: %s", want, first)
		}
	}
	if key, err := os.ReadFile(filepath.Join(dir, "operator.key")); err != nil || strings.TrimSpace(string(key)) != operatorKey {
		t.Errorf("the agents' copy of the operator's key: %q, %v", key, err)
	}
	if strings.Contains(first, "/hold") {
		t.Errorf("nothing is held: the instances' tests put them in rotation: %s", first)
	}
	for _, id := range []string{"gpu-1", "gpu-2", "gpu-3"} {
		data, err := os.ReadFile(filepath.Join(dir, id+".credential"))
		if err != nil || len(strings.TrimSpace(string(data))) != 64 {
			t.Fatalf("%s's credential: %q, %v", id, data, err)
		}
	}

	if err := devseed.Seed(context.Background(), srv.Client(), srv.URL, "op", dir, fakeappImage); err != nil {
		t.Fatal(err)
	}
	if again := strings.Join(ctl.took(), "|"); strings.Contains(again, "POST") {
		t.Errorf("a second seeding must issue nothing: %s", again)
	}

	_ = os.Remove(filepath.Join(dir, "gpu-1.credential"))
	if err := devseed.Seed(context.Background(), srv.Client(), srv.URL, "op", dir, fakeappImage); err != nil {
		t.Fatal(err)
	}
	if lost := strings.Join(ctl.took(), "|"); !strings.Contains(lost, "POST /v1/servers/gpu-1/credential") {
		t.Errorf("a lost credential is issued again: %s", lost)
	}
}

func TestWithoutTheFakeAppsImageGPU3RunsNothing(t *testing.T) {
	ctl := &control{servers: map[string]bool{}}
	srv := httptest.NewServer(ctl)
	defer srv.Close()
	if err := devseed.Seed(context.Background(), srv.Client(), srv.URL, "op", t.TempDir(), ""); err != nil {
		t.Fatal(err)
	}
	calls := strings.Join(ctl.took(), "|")
	if strings.Contains(calls, "/v1/deployments/applied") || !strings.Contains(calls, `added {"deployments":[],"id":"gpu-3","owner_id":"operator"}`) {
		t.Fatalf("no image, nothing to run: %s", calls)
	}
}
