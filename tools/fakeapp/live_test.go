package fakeapp_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/fakeapp"
)

// node stands in for livepeer/node's runner callbacks and trickle server,
// recording what the app sent.
type node struct {
	mu       sync.Mutex
	channels string // the token and body of the channels callback
	segment  string // the path and body of the published segment
}

func (n *node) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/channels"):
		n.channels = r.Header.Get("Livepeer-Session-Token") + " " + string(body)
		_, _ = io.WriteString(w, `{"channels":[{"name":"out","channel_name":"channel_abc-out","url":"http://public/ai/trickle/channel_abc-out","internal_url":"http://`+r.Host+`/ai/trickle/channel_abc-out","mime_type":"text/plain"}]}`)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/ai/trickle/"):
		n.segment = r.URL.Path + " " + string(body)
	default:
		http.NotFound(w, r)
	}
}

func TestALiveSessionPublishesToTheChannelItCreates(t *testing.T) {
	fake := &node{}
	srv := httptest.NewServer(fake)
	defer srv.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/live/start", nil)
	req.Header.Set("Livepeer-Session-Id", "session_1")
	req.Header.Set("Livepeer-Session-Token", "tok")
	req.Header.Set("Livepeer-Session-Control", srv.URL+"/runner/relay-1-live/session/session_1")
	rec := httptest.NewRecorder()
	fakeapp.NewHandler("live", srv.Client()).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	var answer struct {
		Session  string `json:"session"`
		Channels []struct {
			Name, URL string
		} `json:"channels"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || answer.Session != "session_1" ||
		len(answer.Channels) != 1 || answer.Channels[0].URL != "http://public/ai/trickle/channel_abc-out" {
		t.Fatalf("want the session and the channel's public URL, got %s", rec.Body.String())
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if !strings.HasPrefix(fake.channels, "tok ") || !strings.Contains(fake.channels, `"name":"out"`) {
		t.Errorf("channels callback: %q", fake.channels)
	}
	if fake.segment != "/ai/trickle/channel_abc-out/0 hello from session_1" {
		t.Errorf("segment: %q", fake.segment)
	}
}

func TestALiveStartWithoutItsSessionIsRefused(t *testing.T) {
	rec := httptest.NewRecorder()
	fakeapp.NewHandler("live", http.DefaultClient).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/live/start", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestTheAppKeepsTheSessionEventsItIsTold(t *testing.T) {
	h := fakeapp.NewHandler("live", http.DefaultClient)
	for _, event := range []string{"reserved", "released"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/live/events",
			strings.NewReader(`{"event":"`+event+`","session":"s1","app_id":"relay-1-live","timestamp":"2026-11-06T20:00:00Z"}`)))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("telling %s: got %d", event, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/live/events?session=s1", nil))
	if strings.TrimSpace(rec.Body.String()) != `["reserved","released"]` {
		t.Fatalf("got %s", rec.Body.String())
	}
}
