package service

import (
	"context"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// Keeping and showing test results.
const (
	testResultRetention = 14 * 24 * time.Hour
	testResultsShown    = 100
)

// holdReasons are what an instance held without words says.
var holdReasons = map[string]string{
	types.Probation:  "held on probation by the operator",
	types.InRotation: "held in rotation by the operator",
	types.OutOfIt:    "held out of rotation by the operator",
}

// HoldInstance puts an instance where the operator says, and keeps it there
// whatever its tests find, until it is released. reason, the operator's own
// words, may be empty. An instance leaving its server stays out of rotation,
// held, until it goes, whatever the operator holds or releases.
func (c *Control) HoldInstance(ctx context.Context, serverID, deploymentID, rotation, reason string) (types.Instance, error) {
	if reason == "" {
		reason = holdReasons[rotation]
	}
	in, err := c.store.ChangeInstance(ctx, serverID, deploymentID, func(in types.Instance) types.Instance {
		if in.Leaving() {
			return in // it stays out of rotation until it goes
		}
		in.Rotation, in.Hold, in.Reason = rotation, true, reason
		return in
	})
	return in, c.notify(err)
}

// ReleaseInstance lifts an instance's hold, so that its tests move it again,
// counting from now.
func (c *Control) ReleaseInstance(ctx context.Context, serverID, deploymentID string) (types.Instance, error) {
	in, err := c.store.ChangeInstance(ctx, serverID, deploymentID, func(in types.Instance) types.Instance {
		if in.Leaving() {
			return in // it stays out of rotation until it goes
		}
		in.Hold, in.Reason, in.Failures, in.Passes = false, "released by the operator", 0, 0
		return in
	})
	return in, c.notify(err)
}

// RecordTestResults counts what relays found, in the order given, and moves
// instances as the rules say. A result counted before, or for an instance no
// server has, changes nothing.
func (c *Control) RecordTestResults(ctx context.Context, results []types.TestResult) error {
	now := c.Now()
	movedAny := false
	for _, r := range results {
		moved, err := c.store.RecordTestResult(ctx, r, now, func(in types.Instance) types.Instance {
			return c.Rules.After(in, r.OK, r.Detail)
		})
		if err != nil {
			return err
		}
		movedAny = movedAny || moved
	}
	if movedAny {
		_ = c.notify(nil)
	}
	return c.store.PruneTestResults(ctx, now.Add(-testResultRetention))
}

// TestResults are a server's latest test results, newest first.
func (c *Control) TestResults(ctx context.Context, serverID string) ([]types.TestResult, error) {
	return c.store.TestResults(ctx, serverID, testResultsShown)
}
