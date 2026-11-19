package service

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// rolloutTimeout is how long a rollout waits for a moved instance to pass
// its test before it moves on to the next.
const rolloutTimeout = 15 * time.Minute

// What a rollout does to an instance.
const (
	StepHold   = "hold"   // stop it taking new sessions, so it can be moved
	StepDeploy = "deploy" // give its server the deployment's current spec
	StepDone   = "done"   // it moved, or took too long; the next may go
)

// Rolling is what a rollout knows of one instance of a deployment.
type Rolling struct {
	ServerID string
	// Deployed names the spec its server was last given; empty if none was.
	Deployed string
	Rotation string
	Hold     bool
	// UpgradingSince is when the rollout began moving it, and
	// UpgradeRevision the revision that took it out of rotation; zero when
	// it is not moving.
	UpgradingSince  time.Time
	UpgradeRevision int64
	// Connected says a relay reported its server lately; Sessions is how many
	// sessions that relay, serving StatusRevision, had on the instance.
	Connected      bool
	Sessions       int
	StatusRevision int64
	// LastSeen is when a relay last reported its server, however long ago;
	// zero if none ever did.
	LastSeen time.Time
}

// Step is one thing a rollout pass does.
type Step struct{ ServerID, Action string }

// Plan is one pass of a rollout of a deployment to its current spec, ported
// from the go-livepeer pool: at most a quarter of the instances whose servers
// are connected, and at least one, move at once, idle ones first. A moving
// instance stops taking new sessions; once a relay that knows it stopped
// reports none left on it, its server is given the current spec; and it is
// done when its test puts it back in rotation, or after rolloutTimeout. An
// instance nothing serves, or never given a spec, gets the current one at
// once. An instance the operator holds is left alone.
//
// Unlike the fork's, a rollout leaves the last instance serving where it
// is while another is around: connected, or reported within rolloutTimeout.
// So a spec whose test fails stops at the instances that moved, and after a
// relay starts again the first server back is not the first to go. A lone
// instance moves, and so does one whose fellows are long gone.
func Plan(current string, instances []Rolling, now time.Time) []Step {
	var plan []Step
	running, serving, around := 0, 0, 0
	for _, in := range instances {
		if in.Connected {
			running++
		}
		if in.serves() {
			serving++
		}
		if in.Connected || (!in.LastSeen.IsZero() && now.Sub(in.LastSeen) < rolloutTimeout) {
			around++
		}
	}
	limit := max(1, (running+3)/4)
	moving := 0
	var waiting []Rolling
	for _, in := range instances {
		switch {
		case !in.UpgradingSince.IsZero() && in.Deployed != current:
			drained := in.StatusRevision >= in.UpgradeRevision && in.Sessions == 0
			if !in.Connected || drained {
				plan = append(plan, Step{in.ServerID, StepDeploy})
			}
			moving++
		case !in.UpgradingSince.IsZero():
			if in.Rotation == "in" || now.Sub(in.UpgradingSince) >= rolloutTimeout {
				plan = append(plan, Step{in.ServerID, StepDone})
			} else {
				moving++
			}
		case in.Deployed == current:
		case !in.Connected || in.Deployed == "":
			plan = append(plan, Step{in.ServerID, StepDeploy})
		case !in.Hold:
			waiting = append(waiting, in)
		}
	}
	slices.SortFunc(waiting, func(a, b Rolling) int {
		if idle := cmp.Compare(min(a.Sessions, 1), min(b.Sessions, 1)); idle != 0 {
			return idle
		}
		return cmp.Compare(a.ServerID, b.ServerID)
	})
	for _, in := range waiting {
		if moving >= limit {
			break
		}
		if in.serves() {
			if serving == 1 && around > 1 {
				continue // the last one serving waits for another
			}
			serving--
		}
		plan = append(plan, Step{in.ServerID, StepHold})
		moving++
	}
	return plan
}

// serves says the instance takes sessions now: in rotation, on a connected
// server. One on its way to another spec is out of rotation until its test
// puts it back.
func (in Rolling) serves() bool { return in.Connected && in.Rotation == types.InRotation }

// State is where a rollout to current has the instance, for whoever watches
// it; the Rollout states of types.
func (in Rolling) State(current string) string {
	moving := !in.UpgradingSince.IsZero()
	switch {
	case moving && in.Deployed != current:
		return types.RolloutDraining
	case moving:
		return types.RolloutTesting
	case in.Deployed == current && in.Rotation == types.InRotation:
		return types.RolloutDone
	case in.Deployed == current:
		return types.RolloutNotInRotation
	case in.Hold && in.Connected && in.Deployed != "":
		return types.RolloutHeld
	}
	return types.RolloutWaiting
}

// Reasons a rollout gives an instance it moves.
const (
	movingReason = "moving to a new version; finishing its sessions"
	movedReason  = "moved to a new version"
)

// Moved is one step a rollout pass took.
type Moved struct{ ServerID, DeploymentID, Action string }

// RunRollouts makes one pass of every deployment's rollout to its current
// spec, and returns what it did.
func (c *Control) RunRollouts(ctx context.Context) ([]Moved, error) {
	deployments, err := c.store.Deployments(ctx)
	if err != nil {
		return nil, err
	}
	servers, err := c.store.Servers(ctx)
	if err != nil {
		return nil, err
	}
	now := c.Now()
	var done []Moved
	for _, d := range deployments {
		current := d.Spec().Key()
		instances := c.rolling(d.ID, servers)
		for _, step := range Plan(current, instances, now) {
			if err := c.take(ctx, step, d.ID, current, moving(instances, step.ServerID), now); err != nil {
				return done, err
			}
			done = append(done, Moved{ServerID: step.ServerID, DeploymentID: d.ID, Action: step.Action})
		}
	}
	return done, nil
}

// rolling is what a rollout knows of each instance of a deployment, from
// servers as the store has them: it goes by a status only while relays
// confirm it, and remembers when each server was last reported. One leaving
// its server only finishes its sessions, so it is no part of one.
func (c *Control) rolling(deployment string, servers []types.Server) []Rolling {
	var instances []Rolling
	for _, kept := range servers {
		s := c.withFreshStatus(kept)
		for _, in := range s.Instances {
			if in.DeploymentID != deployment || in.Leaving() {
				continue
			}
			instances = append(instances, Rolling{ServerID: s.ID, Deployed: in.Deployed, Rotation: in.Rotation, Hold: in.Hold,
				UpgradingSince: in.UpgradingSince, UpgradeRevision: in.UpgradeRevision, Connected: s.Status.RelayID != "",
				Sessions: s.Status.Instances[deployment], StatusRevision: s.Status.Revision, LastSeen: kept.LastSeenAt})
		}
	}
	return instances
}

// Rollouts says how far each deployment's instances have got towards its
// current spec, read from what RunRollouts goes by: every deployment, in
// the order they are listed, each with its instances by server.
func (c *Control) Rollouts(ctx context.Context) ([]types.Rollout, error) {
	deployments, err := c.store.Deployments(ctx)
	if err != nil {
		return nil, err
	}
	servers, err := c.store.Servers(ctx)
	if err != nil {
		return nil, err
	}
	now := c.Now()
	rollouts := make([]types.Rollout, 0, len(deployments))
	for _, d := range deployments {
		current := d.Spec().Key()
		r := types.Rollout{DeploymentID: d.ID, Instances: []types.RolloutInstance{}}
		for _, in := range c.rolling(d.ID, servers) {
			at := types.RolloutInstance{ServerID: in.ServerID, State: in.State(current), Rotation: in.Rotation, Sessions: in.Sessions}
			if !in.UpgradingSince.IsZero() {
				at.MovingFor = max(0, now.Sub(in.UpgradingSince))
			}
			r.Instances = append(r.Instances, at)
		}
		rollouts = append(rollouts, r)
	}
	return rollouts, nil
}

func moving(instances []Rolling, server string) bool {
	for _, in := range instances {
		if in.ServerID == server {
			return !in.UpgradingSince.IsZero()
		}
	}
	return false
}

func (c *Control) take(ctx context.Context, step Step, deployment, spec string, moving bool, now time.Time) error {
	switch step.Action {
	case StepHold:
		return c.notify(c.store.HoldForRollout(ctx, step.ServerID, deployment, movingReason, now))
	case StepDeploy:
		return c.notify(c.store.DeploySpec(ctx, step.ServerID, deployment, spec, moving, movedReason))
	default:
		return c.store.FinishMove(ctx, step.ServerID, deployment)
	}
}
