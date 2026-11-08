package service_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// drifting is a relay's meter and its drift check, with the check's log.
func drifting(t *testing.T, catalog types.Catalog) (*service.Meter, *service.Drift, *bytes.Buffer) {
	t.Helper()
	f := service.NewFleet(nil, nil)
	f.Update(catalog)
	m := &service.Meter{Fleet: f, RelayID: "relay-1"}
	var log bytes.Buffer
	return m, &service.Drift{Meter: m, Fleet: f, RelayID: "relay-1", Log: slog.New(slog.NewJSONHandler(&log, nil))}, &log
}

func live(seconds float64) nodetypes.Charges {
	return nodetypes.Charges{"relay-1-live": {BilledSeconds: seconds}}
}

// The node charges a live session every second, in whole seconds, from when
// it is paid for, so it charges a little less than the relay metered: up to
// two seconds a session is how it charges, not drift.
func TestUsageWithinTheNodesWayOfChargingIsNoDrift(t *testing.T) {
	m, d, log := drifting(t, meteredCatalog("0.60"))
	if got := d.Check(t10, live(0)); len(got) != 0 {
		t.Fatalf("the first check sets where both start: %+v", got)
	}
	for i, session := range []string{"s1", "s2", "s3"} {
		start := t10.Add(time.Duration(i) * time.Minute)
		m.Reserved("live", session, "gpu-1", start)
		m.Released(session, start.Add(40*time.Second))
	}
	if got := d.Check(t10.Add(5*time.Minute), live(115)); len(got) != 0 { // 120 s metered
		t.Fatalf("5 s short over three sessions is how the node charges: %+v", got)
	}
	if strings.Contains(log.String(), "usage_drift") {
		t.Fatalf("logged drift:\n%s", log)
	}
}

// The node charged for live work the relay never metered, as when the
// relay lost the node's events: the relay warns once, naming the deployment,
// its app and both amounts, and starts again from there.
func TestTheNodeChargingMoreThanTheRelayMeteredIsDrift(t *testing.T) {
	m, d, log := drifting(t, meteredCatalog("0.60"))
	d.Check(t10, live(1000))
	m.Reserved("live", "s1", "gpu-1", t10)
	m.Released("s1", t10.Add(60*time.Second))
	got := d.Check(t10.Add(5*time.Minute), live(1600)) // 600 s charged, 60 s metered
	want := service.UsageDrift{Deployment: "live", AppID: "relay-1-live", Unit: "seconds", Node: 600, Relay: 60, Allowed: 2}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v\nwant %+v", got, []service.UsageDrift{want})
	}
	for _, field := range []string{`"level":"WARN"`, `"event":"usage_drift"`, `"deployment_id":"live"`, `"app_id":"relay-1-live"`,
		`"unit":"seconds"`, `"node":600`, `"relay":60`} {
		if !strings.Contains(log.String(), field) {
			t.Errorf("the warning lacks %s:\n%s", field, log)
		}
	}
	if again := d.Check(t10.Add(10*time.Minute), live(1600)); len(again) != 0 {
		t.Fatalf("warned again for the same drift: %+v", again)
	}
}

// The relay metered live work the node charged nothing for.
func TestTheRelayMeteringMoreThanTheNodeChargedIsDrift(t *testing.T) {
	m, d, _ := drifting(t, meteredCatalog("0.60"))
	d.Check(t10, live(0))
	m.Reserved("live", "s1", "gpu-1", t10)
	got := d.Check(t10.Add(5*time.Minute), live(0)) // s1 open for 300 s, charged nothing
	if len(got) != 1 || got[0].Node != 0 || got[0].Relay != 300 || got[0].Allowed != 2 {
		t.Fatalf("got %+v", got)
	}
}

// A node that restarted counts its charges from zero again: the relay
// starts again from there, and warns of nothing.
func TestANodeRestartIsNoDrift(t *testing.T) {
	m, d, _ := drifting(t, meteredCatalog("0.60"))
	d.Check(t10, live(5000))
	m.Reserved("live", "s1", "gpu-1", t10)
	m.Released("s1", t10.Add(60*time.Second))
	if got := d.Check(t10.Add(2*time.Minute), live(20)); len(got) != 0 {
		t.Fatalf("a restarted node's charges fell: %+v", got)
	}
	m.Reserved("live", "s2", "gpu-1", t10.Add(2*time.Minute))
	m.Released("s2", t10.Add(3*time.Minute))
	if got := d.Check(t10.Add(4*time.Minute), live(79)); len(got) != 0 {
		t.Fatalf("from the restart on, 59 s charged for 60 s metered: %+v", got)
	}
}

// Single-shot requests: the node charges each once, as it proxies it, so
// only those under way at either end of the span may be counted on one side
// alone. A span runs from the check that began it until one finds drift, so
// small differences add up rather than pass unseen.
func TestSingleShotRequestsDriftByWhatOnlyOneSideCounted(t *testing.T) {
	m, d, _ := drifting(t, meteredCatalog("0.60"))
	echo := func(n float64) nodetypes.Charges { return nodetypes.Charges{"relay-1-echo": {FixedCharges: n}} }
	d.Check(t10, echo(0))
	for i := range 10 {
		session := "r" + string(rune('0'+i))
		m.Reserved("echo", session, "gpu-1", t10.Add(time.Duration(i)*time.Second))
		m.Released(session, t10.Add(time.Duration(i)*time.Second+100*time.Millisecond))
	}
	m.Reserved("echo", "under-way", "gpu-1", t10.Add(time.Minute))
	if got := d.Check(t10.Add(time.Minute), echo(10)); len(got) != 0 {
		t.Fatalf("one under way, charged or not yet: %+v", got)
	}
	m.Released("under-way", t10.Add(61*time.Second))
	m.Reserved("echo", "late", "gpu-1", t10.Add(90*time.Second))
	m.Released("late", t10.Add(91*time.Second))
	// Since the first check: 25 charged, 12 metered, none under way at either end.
	got := d.Check(t10.Add(2*time.Minute), echo(25))
	if len(got) != 1 || got[0].Unit != "requests" || got[0].Node != 25 || got[0].Relay != 12 || got[0].Allowed != 0 {
		t.Fatalf("got %+v", got)
	}
}

// A deployment that costs nothing is charged nothing: there is nothing to
// reconcile.
func TestAFreeDeploymentIsNotReconciled(t *testing.T) {
	m, d, _ := drifting(t, meteredCatalog("0"))
	d.Check(t10, nil)
	m.Reserved("live", "s1", "gpu-1", t10)
	m.Released("s1", t10.Add(time.Hour))
	if got := d.Check(t10.Add(2*time.Hour), nil); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// The relay checks every interval. A node whose metrics it cannot read is
// warned of once, until it reads them again, and nothing is checked
// meanwhile.
func TestANodeWhoseMetricsCannotBeReadIsWarnedOfOnce(t *testing.T) {
	_, d, log := drifting(t, meteredCatalog("0.60"))
	reads := 0
	ctx, cancel := context.WithCancel(context.Background())
	read := func(context.Context) (nodetypes.Charges, error) {
		reads++
		if reads == 6 {
			cancel()
		}
		if reads <= 3 {
			return nil, errors.New("connection refused")
		}
		return live(0), nil
	}
	d.Run(ctx, time.Millisecond, read)
	if n := strings.Count(log.String(), `"event":"usage_unreconciled"`); n != 1 {
		t.Fatalf("want one warning for three failed reads, got %d:\n%s", n, log)
	}
	if !strings.Contains(log.String(), "connection refused") || !strings.Contains(log.String(), `"event":"usage_reconciled_again"`) {
		t.Fatalf("want the reason, and word when it reads again:\n%s", log)
	}
}
