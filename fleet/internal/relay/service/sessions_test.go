package service_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
)

func TestASessionIsLoggedWhenReservedAndWhenReleasedWithItsDuration(t *testing.T) {
	var out bytes.Buffer
	sessions := service.NewSessions(service.NewFleet(nil, nil), "relay-1", slog.New(slog.NewJSONHandler(&out, nil)))
	start := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)

	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-echo", Session: "s1", Token: "tok-secret", At: start})
	if sessions.Open() != 1 {
		t.Fatalf("want 1 open session, got %d", sessions.Open())
	}
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-echo", Session: "s1", At: start.Add(2 * time.Second)})
	if sessions.Open() != 0 {
		t.Fatalf("want no open sessions, got %d", sessions.Open())
	}

	records := logRecords(t, &out)
	if len(records) != 2 {
		t.Fatalf("want two records, got %d:\n%s", len(records), out.String())
	}
	if r := records[0]; r["event"] != "session_reserved" || r["app_id"] != "relay-1-echo" || r["session_id"] != "s1" {
		t.Errorf("reserved record: %v", r)
	}
	if r := records[1]; r["event"] != "session_released" || r["session_id"] != "s1" || r["duration_ms"] != float64(2000) {
		t.Errorf("released record: %v", r)
	}
	if strings.Contains(out.String(), "tok-secret") {
		t.Error("the session token is a credential and must never be logged")
	}
}

func TestAReleaseWithoutItsReservationIsLoggedWithoutADuration(t *testing.T) {
	var out bytes.Buffer
	sessions := service.NewSessions(service.NewFleet(nil, nil), "relay-1", slog.New(slog.NewJSONHandler(&out, nil)))
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-echo", Session: "s7", At: time.Now()})
	records := logRecords(t, &out)
	if len(records) != 1 || records[0]["event"] != "session_released" {
		t.Fatalf("got %v", records)
	}
	if _, ok := records[0]["duration_ms"]; ok {
		t.Errorf("a duration needs the reservation; got %v", records[0])
	}
	if sessions.Open() != 0 {
		t.Errorf("want no open sessions, got %d", sessions.Open())
	}
}

func TestTheNodesEventsBindAndFreeSessions(t *testing.T) {
	cfg, f := served() // gpu-1 takes 2 sessions of deployment gpu
	f.Connect("gpu-1", link("tunnel"))
	sessions := service.NewSessions(f, cfg.RelayID, quiet())
	at := time.Now()
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s1", At: at})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s2", At: at})
	if _, _, err := f.Bind("gpu", "s3", "tok"); !errors.Is(err, service.ErrFull) {
		t.Fatalf("two reserved sessions should fill gpu-1; got %v", err)
	}
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-gpu", Session: "s1", At: at})
	if _, _, err := f.Bind("gpu", "s3", "tok"); err != nil {
		t.Fatalf("a released session frees its place; got %v", err)
	}
}

func logRecords(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("not a JSON record: %s", line)
		}
		records = append(records, r)
	}
	return records
}

func TestTheNodesEventsAreToldWithTheSessionsServer(t *testing.T) {
	cfg, f := served() // gpu-1 serves deployment gpu
	f.Connect("gpu-1", link("tunnel"))
	sessions := service.NewSessions(f, cfg.RelayID, quiet())
	var told []string
	sessions.OnEvent = func(deployment, server string, e nodetypes.SessionEvent) {
		told = append(told, deployment+" "+server+" "+e.Kind+" "+e.Session)
	}
	at := time.Now()
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s1", Token: "tok", At: at})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-gpu", Session: "s1", At: at})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-gpu", Session: "never-bound", At: at})
	want := []string{"gpu gpu-1 reserved s1", "gpu gpu-1 released s1"}
	if strings.Join(told, "|") != strings.Join(want, "|") {
		t.Fatalf("want %v, got %v", want, told)
	}
}

// The node may send reserved after the session's first request reached the
// relay, which bound it then: the session stays where it went, metered once.
func TestReservedArrivingAfterTheFirstRequestKeepsTheSessionWhereItWent(t *testing.T) {
	f := fleet(1, "gpu-1", "gpu-2") // one session each; ties go to the last
	f.Connect("gpu-1", link("a"))
	f.Connect("gpu-2", link("b"))
	sessions := service.NewSessions(f, "relay-1", quiet())
	meter := &service.Meter{Fleet: f, RelayID: "relay-1"}
	sessions.Meter = meter

	first, _, err := f.Bind("echo", "s1", "tok-s1") // the first request
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-echo", Session: "s1", Token: "tok-s1", At: at})
	if server, _ := f.ServerOf("s1"); server != first {
		t.Fatalf("s1 moved from %s to %s", first, server)
	}
	other, _, err := f.Bind("echo", "s2", "tok-s2")
	if err != nil || other == first {
		t.Fatalf("s1 should hold one place only: s2 went to %s, %v", other, err)
	}
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-echo", Session: "s1", At: at.Add(time.Second)})
	records := meter.Take(at.Add(time.Hour))
	if len(records) != 1 || records[0].ServerID != first || records[0].Requests != 1 {
		t.Fatalf("s1 metered as %+v", records)
	}
}
