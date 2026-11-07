package service

import (
	"cmp"
	"context"
	"slices"
	"time"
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
func Plan(current string, instances []Rolling, now time.Time) []Step {
	var plan []Step
	running := 0
	for _, in := range instances {
		if in.Connected {
			running++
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
		plan = append(plan, Step{in.ServerID, StepHold})
		moving++
	}
	return plan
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
	servers, err := c.Servers(ctx) // with only the status relays confirm lately
	if err != nil {
		return nil, err
	}
	now := c.Now()
	var done []Moved
	for _, d := range deployments {
		current := d.Spec().Key()
		var instances []Rolling
		for _, s := range servers {
			for _, in := range s.Instances {
				// One leaving its server only finishes its sessions.
				if in.DeploymentID != d.ID || in.Leaving() {
					continue
				}
				instances = append(instances, Rolling{ServerID: s.ID, Deployed: in.Deployed, Rotation: in.Rotation, Hold: in.Hold,
					UpgradingSince: in.UpgradingSince, UpgradeRevision: in.UpgradeRevision, Connected: s.Status.RelayID != "",
					Sessions: s.Status.Instances[d.ID], StatusRevision: s.Status.Revision})
			}
		}
		for _, step := range Plan(current, instances, now) {
			if err := c.take(ctx, step, d.ID, current, moving(instances, step.ServerID), now); err != nil {
				return done, err
			}
			done = append(done, Moved{ServerID: step.ServerID, DeploymentID: d.ID, Action: step.Action})
		}
	}
	return done, nil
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
