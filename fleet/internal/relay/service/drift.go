package service

import (
	"context"
	"log/slog"
	"math"
	"math/big"
	"sync"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// chargeSlack is how far the node's charges for one live session may trail
// what the relay metered for it: the node charges each paid live session
// every second, in whole seconds, from when it is paid for
// (ChargePaidSessions at the pinned commit), so it leaves up to a second
// uncharged at each end.
const chargeSlack = 2.0

// UsageDrift is a deployment whose usage, as the relay metered it, parted
// from what the node charged for its app by more than the node's way of
// charging explains, over the span since the last check that found none.
type UsageDrift struct {
	Deployment string
	AppID      string
	Unit       string  // "seconds" of live work, or single-shot "requests"
	Node       float64 // what the node charged over the span
	Relay      float64 // what the relay metered over the span
	Allowed    float64 // how far apart they may be
}

// Drift sets what the relay metered for each priced deployment beside what
// the node charged for its app, and warns when they part: usage the relay
// lost, or work the node did not charge for. Safe for concurrent use.
type Drift struct {
	Meter   *Meter
	Fleet   *Fleet
	RelayID string
	Log     *slog.Logger

	mu   sync.Mutex
	from map[string]driftPoint // by deployment: where the span being checked began
}

// driftPoint is where a deployment's span began: both counts then, and its
// sessions opened and open then.
type driftPoint struct {
	at          time.Time
	node, relay float64
	sessions    int64
	open        int64
}

// Check compares, at now, what the node charged, by app id, with what the
// relay metered since each deployment's span began, and answers, and logs,
// those that drifted. A deployment seen for the first time, or whose node
// charges fell, as when the node restarted, begins a span; so does one
// found to drift, so each drift is told once.
func (d *Drift) Check(now time.Time, charges nodetypes.Charges) []UsageDrift {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.from == nil {
		d.from = map[string]driftPoint{}
	}
	metered := d.Meter.Totals(now)
	var drifted []UsageDrift
	for _, dep := range d.Fleet.Deployments() {
		if free(dep.PriceUSD) {
			continue
		}
		appID := dep.AppID(d.RelayID)
		m, c := metered[dep.ID], charges[appID]
		here := driftPoint{at: now, sessions: m.Sessions, open: m.Open}
		unit := "seconds"
		if dep.Mode == types.Persistent {
			here.node, here.relay = c.BilledSeconds, m.Seconds
		} else {
			unit, here.node, here.relay = "requests", c.FixedCharges, float64(m.Requests)
		}
		from, ok := d.from[dep.ID]
		if !ok || here.node < from.node {
			d.from[dep.ID] = here
			continue
		}
		node, relay := here.node-from.node, here.relay-from.relay
		allowed := float64(from.open + here.open)
		if dep.Mode == types.Persistent {
			allowed = chargeSlack * float64(here.sessions-from.sessions+from.open)
		}
		if math.Abs(node-relay) <= allowed {
			continue
		}
		u := UsageDrift{Deployment: dep.ID, AppID: appID, Unit: unit, Node: node, Relay: relay, Allowed: allowed}
		drifted = append(drifted, u)
		d.Log.Warn("usage drifted from what the node charged", "event", "usage_drift", "deployment_id", u.Deployment,
			"app_id", u.AppID, "unit", u.Unit, "node", u.Node, "relay", u.Relay, "allowed", u.Allowed,
			"since", from.at.UTC().Format(time.RFC3339))
		d.from[dep.ID] = here
	}
	return drifted
}

// Run checks every interval until ctx ends, reading what the node charged
// with read. While the node's metrics cannot be read, nothing is checked,
// and that is warned of once, until they can be again.
func (d *Drift) Run(ctx context.Context, every time.Duration, read func(context.Context) (nodetypes.Charges, error)) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	failing := false
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			charges, err := read(ctx)
			switch {
			case err != nil && !failing:
				d.Log.Warn("cannot read what the node charged; usage is not reconciled", "event", "usage_unreconciled", "error", err.Error())
				failing = true
				continue
			case err != nil:
				continue
			case failing:
				d.Log.Info("reading what the node charged again", "event", "usage_reconciled_again")
				failing = false
			}
			d.Check(now, charges)
		}
	}
}

// free reports whether a deployment's price is zero, so the node charges
// nothing for it.
func free(price string) bool {
	r, ok := new(big.Rat).SetString(price)
	return ok && r.Sign() == 0
}
