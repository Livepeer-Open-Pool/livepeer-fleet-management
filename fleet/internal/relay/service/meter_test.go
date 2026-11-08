package service_test

import (
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

var t10 = time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)

func meteredCatalog(livePrice string) types.Catalog {
	return types.Catalog{Revision: 1,
		Deployments: []types.Deployment{
			{ID: "live", Capability: "live", Mode: types.Persistent, Capacity: 2, PriceUSD: livePrice, PriceUnit: types.PerHour},
			{ID: "echo", Capability: "echo", Mode: types.SingleShot, Capacity: 4, PriceUSD: "0.001", PriceUnit: types.PerRequest},
		},
		Servers: []types.Server{{ID: "gpu-1", OwnerID: "member-42", Deployments: []string{"live", "echo"}, InRotation: []string{"live", "echo"}}}}
}

func TestASessionIsWorthItsTimeAtThePriceAgreedWhenItWasReserved(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	m := &service.Meter{Fleet: f, RelayID: "relay-1"}
	m.Reserved("live", "s1", "gpu-1", t10)
	f.Update(meteredCatalog("1.20")) // a new price for new sessions
	m.Released("s1", t10.Add(30*time.Minute))
	got := m.Take(t10.Add(30 * time.Minute))
	want := types.UsageRecord{RecordID: "relay-1:s1", Kind: "session", RelayID: "relay-1", ServerID: "gpu-1", DeploymentID: "live",
		OwnerID: "member-42", SessionID: "s1", StartedAt: "2026-11-07T10:00:00Z", EndedAt: "2026-11-07T10:30:00Z",
		DurationMs: 30 * 60 * 1000, PriceUSD: "0.60", PriceUnit: "hour", ValueUSD: "0.3"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("want %+v\n got %+v", want, got)
	}
	if again := m.Take(t10.Add(time.Hour)); len(again) != 0 {
		t.Fatalf("taken once: %+v", again)
	}
}

func TestSingleShotRequestsAreCountedPerInstancePerMinute(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	m := &service.Meter{Fleet: f, RelayID: "relay-1"}
	for i, offset := range []time.Duration{5 * time.Second, 40 * time.Second, 70 * time.Second} {
		session := []string{"r1", "r2", "r3"}[i]
		m.Reserved("echo", session, "gpu-1", t10.Add(offset-time.Second))
		m.Released(session, t10.Add(offset))
	}
	if got := m.Take(t10.Add(59 * time.Second)); len(got) != 0 {
		t.Fatalf("the minute is not over: %+v", got)
	}
	got := m.Take(t10.Add(66 * time.Second))
	want := types.UsageRecord{RecordID: "relay-1:gpu-1:echo:2026-11-07T10:00:00Z:0.001", Kind: "requests", RelayID: "relay-1",
		ServerID: "gpu-1", DeploymentID: "echo", OwnerID: "member-42", StartedAt: "2026-11-07T10:00:00Z", EndedAt: "2026-11-07T10:01:00Z",
		Requests: 2, PriceUSD: "0.001", PriceUnit: "request", ValueUSD: "0.002"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("want %+v\n got %+v", want, got)
	}
	if got := m.Take(t10.Add(126 * time.Second)); len(got) != 1 || got[0].Requests != 1 || got[0].StartedAt != "2026-11-07T10:01:00Z" {
		t.Fatalf("the next minute on its own: %+v", got)
	}
}

func TestOnlyASessionReservedHereIsUsage(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	m := &service.Meter{Fleet: f, RelayID: "relay-1"}
	m.Released("never-reserved", t10)
	m.Reserved("gone", "s2", "gpu-1", t10) // a deployment the relay does not serve
	m.Released("s2", t10.Add(time.Minute))
	if got := m.Take(t10.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// A relay that stops books, when it starts again, what its meter held at its
// last checkpoint: a session open then ends then, at the price agreed for it;
// a session released and requests counted are booked as they would have been.
func TestARestartedRelayBooksWhatItsMeterHeldAtItsLastCheckpoint(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	m := &service.Meter{Fleet: f, RelayID: "relay-1"}
	m.Reserved("live", "open", "gpu-1", t10)
	m.Reserved("live", "done", "gpu-1", t10)
	m.Released("done", t10.Add(10*time.Minute))
	m.Reserved("echo", "r1", "gpu-1", t10.Add(20*time.Minute))
	m.Released("r1", t10.Add(20*time.Minute))
	checkpoint := m.Checkpoint(t10.Add(20 * time.Minute))

	// The relay dies; a new one, on the same state, books the checkpoint.
	restarted := &service.Meter{Fleet: service.NewFleet(nil, nil), RelayID: "relay-1"}
	got := map[string]types.UsageRecord{}
	for _, r := range restarted.Recover(checkpoint) {
		got[r.RecordID] = r
	}
	if open := got["relay-1:open"]; open.StartedAt != "2026-11-07T10:00:00Z" || open.EndedAt != "2026-11-07T10:20:00Z" ||
		open.DurationMs != 20*60*1000 || open.PriceUSD != "0.60" || open.OwnerID != "member-42" || open.ValueUSD != "0.2" {
		t.Errorf("the session open at the checkpoint ends then: %+v", open)
	}
	if done := got["relay-1:done"]; done.DurationMs != 10*60*1000 {
		t.Errorf("the session released before it: %+v", done)
	}
	if requests := got["relay-1:gpu-1:echo:2026-11-07T10:20:00Z:0.001"]; requests.Requests != 1 || requests.EndedAt != "2026-11-07T10:21:00Z" {
		t.Errorf("the requests counted: %+v", requests)
	}
	if len(got) != 3 {
		t.Errorf("booked %d records: %+v", len(got), got)
	}
}

// What the relay metered for each deployment since it started, to set beside
// what the node charged: a persistent deployment's seconds, its open
// sessions' up to now included; a single-shot one's requests, those still
// open included; and for each, the sessions opened and those open now.
// Taking the records changes none of it.
func TestTheMeterTotalsWhatItMeteredForEachDeployment(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	m := &service.Meter{Fleet: f, RelayID: "relay-1"}
	m.Reserved("live", "s1", "gpu-1", t10)
	m.Released("s1", t10.Add(30*time.Second))
	m.Reserved("live", "s2", "gpu-1", t10.Add(time.Minute))
	m.Reserved("live", "s2", "gpu-1", t10.Add(time.Minute)) // told twice, one session
	m.Reserved("echo", "r1", "gpu-1", t10)
	m.Released("r1", t10.Add(time.Second))
	m.Reserved("echo", "r2", "gpu-1", t10.Add(2*time.Second))
	now := t10.Add(90 * time.Second)
	m.Take(now)

	got := m.Totals(now)
	want := map[string]service.Metered{
		"live": {Seconds: 60, Sessions: 2, Open: 1}, // 30 s booked, 30 s of s2 so far
		"echo": {Requests: 2, Sessions: 2, Open: 1}, // r1 answered, r2 under way
	}
	if len(got) != len(want) || got["live"] != want["live"] || got["echo"] != want["echo"] {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
