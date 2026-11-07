package runtime_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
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
	send := runtime.SessionEvents(fleet, log)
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
