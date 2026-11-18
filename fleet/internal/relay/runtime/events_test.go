package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

func TestAnAppThatAsksIsToldOfItsSessionsEvents(t *testing.T) {
	deployments := []types.Deployment{
		{ID: "live", Capability: "live-echo", Mode: types.Persistent, Capacity: 2, PriceUSD: "1", PriceUnit: types.PerHour, EventsPath: "/v1/live/events"},
		{ID: "quiet", Capability: "live-echo", Mode: types.Persistent, Capacity: 2, PriceUSD: "1", PriceUnit: types.PerHour},
	}
	servers := []types.Server{{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"live", "quiet"}, InRotation: []string{"live", "quiet"}}}
	fleet := service.NewFleet(deployments, servers)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	tn := httptest.NewServer(runtime.Tunnels{Fleet: fleet, Log: log}.Handler())
	defer tn.Close()
	_, got, err := agent(t, "ws"+strings.TrimPrefix(tn.URL, "http")+"/tunnel", credential)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for fleet.Capacity("live") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	send := runtime.SessionEvents(fleet, log, runtime.EventRetry{})
	at := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)

	send("quiet", "gpu-1", nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-quiet", Session: "s0", Token: "t0", At: at})
	send("live", "gpu-1", nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-live", Session: "s1", Token: "tok", At: at})
	s := received(t, got)
	if s.Method != "POST" || s.Path != "/d/live/v1/live/events" {
		t.Fatalf("the app got %s %s; a deployment without events_path gets none", s.Method, s.Path)
	}
	if s.Header.Get("Livepeer-Session-Id") != "s1" || s.Header.Get("Livepeer-Session-Token") != "tok" {
		t.Errorf("session headers: %v", s.Header)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(s.Body), &body); err != nil || body["event"] != "reserved" || body["session"] != "s1" ||
		body["app_id"] != "relay-1-live" || body["timestamp"] != "2026-11-06T20:00:00Z" {
		t.Fatalf("body: %s", s.Body)
	}
}

// slowApp connects an app to a relay's tunnels as server gpu-1, serving
// deployment live. It handles an event when it has answered it, and is slow
// to answer the first event of session slow: it waits until another event
// arrives, or a while. It returns what sends events and what it handled, as
// "session event".
func slowApp(t *testing.T) (func(session, kind string), chan string) {
	t.Helper()
	deployments := []types.Deployment{{ID: "live", Capability: "live-echo", Mode: types.Persistent, Capacity: 2, PriceUSD: "1",
		PriceUnit: types.PerHour, EventsPath: "/v1/live/events"}}
	servers := []types.Server{{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"live"}, InRotation: []string{"live"}}}
	fleet := service.NewFleet(deployments, servers)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	tn := httptest.NewServer(runtime.Tunnels{Fleet: fleet, Log: log}.Handler())
	t.Cleanup(tn.Close)
	another := make(chan struct{})
	var once sync.Once
	handled := make(chan string, 4)
	s, err := tunnel.Dial(context.Background(), "ws"+strings.TrimPrefix(tn.URL, "http")+"/tunnel",
		http.Header{"Authorization": {"Bearer " + credential}}, tunnel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	firstOfSlow := true
	var mu sync.Mutex
	app := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e map[string]string
		_ = json.NewDecoder(r.Body).Decode(&e)
		mu.Lock()
		// Whichever event arrives first: the relay sends each session's
		// events from a goroutine of its own.
		slow := firstOfSlow && e["session"] == "slow"
		if slow {
			firstOfSlow = false
		}
		mu.Unlock()
		if slow {
			select {
			case <-another:
			case <-time.After(300 * time.Millisecond):
			}
			handled <- e["session"] + " " + e["event"]
			return
		}
		// Recorded before the slow event is let go, so the order handled
		// shows is the order the app answered in.
		handled <- e["session"] + " " + e["event"]
		once.Do(func() { close(another) })
	})}
	go func() { _ = app.Serve(s) }()
	t.Cleanup(func() { app.Close(); s.Close() })
	for deadline := time.Now().Add(3 * time.Second); fleet.Capacity("live") == 0 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	send := runtime.SessionEvents(fleet, log, runtime.EventRetry{})
	at := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)
	return func(session, kind string) {
		send("live", "gpu-1", nodetypes.SessionEvent{Kind: kind, AppID: "relay-1-live", Session: session, At: at})
	}, handled
}

func handledInOrder(t *testing.T, handled chan string, n int) string {
	t.Helper()
	var order []string
	for range n {
		select {
		case e := <-handled:
			order = append(order, e)
		case <-time.After(5 * time.Second):
			t.Fatalf("the app handled only %v", order)
		}
	}
	return strings.Join(order, ", ")
}

// TestASessionsEventsReachItsAppInOrder: an app slow to answer a session's
// reserved event still handles it before the released event that follows.
func TestASessionsEventsReachItsAppInOrder(t *testing.T) {
	send, handled := slowApp(t)
	send("slow", nodetypes.Reserved)
	send("slow", nodetypes.Released)
	if got := handledInOrder(t, handled, 2); got != "slow reserved, slow released" {
		t.Fatalf("the app handled %s; want reserved, then released", got)
	}
}

// TestSessionsDoNotWaitOnEachOther: while an app is slow to answer one
// session's event, another session's event reaches it.
func TestSessionsDoNotWaitOnEachOther(t *testing.T) {
	send, handled := slowApp(t)
	send("slow", nodetypes.Reserved)
	send("quick", nodetypes.Reserved)
	if got := handledInOrder(t, handled, 2); got != "quick reserved, slow reserved" {
		t.Fatalf("the app handled %s; want the quick session's event while the slow one waits", got)
	}
}
