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
