package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

const (
	// agentTimeout is how long an agent told its new image has to come back
	// running it, before its server is put back to work as it is.
	agentTimeout = 15 * time.Minute
	// agentRetryAfter is how long an agent that did not move is left before
	// it is tried again.
	agentRetryAfter = time.Hour
)

// What a pass does to a server whose agent is to move.
const (
	AgentHold    = "hold"    // stop its instances taking sessions, so that it empties
	AgentOffer   = "offer"   // name the image in its signed desired state
	AgentRelease = "release" // it runs the image; let its instances be tested
	AgentDone    = "done"    // its instances are back, or it is to start over
	AgentGiveUp  = "give_up" // it took too long; put its instances back, and leave it a while
	AgentSlow    = "slow"    // it has not emptied after slowDrain, and is waited for longer; say so, once
)

// Reasons a held instance gives while its server's agent moves, and after.
const (
	agentMovingReason = "its server's agent is moving to a new version; finishing its sessions"
	agentMovedReason  = "its server's agent moved"
)

// AgentOf is what a pass knows of one server's agent.
type AgentOf struct {
	ServerID string
	Image    string // what it said it runs; empty when it has said none
	// Connected says a relay reported its server lately; Sessions is how
	// many sessions that relay, serving StatusRevision, had on it.
	Connected      bool
	Sessions       int
	StatusRevision int64
	// Movable says nothing else has the server: it is not retiring, and none
	// of its instances is held, leaving, or being moved by a rollout.
	Movable bool
	// Moving says fleet control holds the server out to move its agent to
	// Wanted, since the revision MoveRevision; Offered, that its signed state
	// names the image; Released, that its agent came back with the image and
	// its instances were let go, each since Since. InRotation says every
	// instance it runs takes sessions.
	Moving       bool
	Offered      bool
	Released     bool
	InRotation   bool
	Wanted       string
	Since        time.Time
	MoveRevision int64
	// GaveUpAt is when fleet control stopped waiting for it; zero if it never did.
	GaveUpAt time.Time
	// Persistent says it runs a persistent deployment, whose sessions may
	// be live streams of hours; Warned, that its move was said to be slow.
	Persistent, Warned bool
	// Runs are the deployments it has an instance of; Serves, those whose
	// instance here takes sessions now: in rotation, on a connected server.
	Runs, Serves []string
	// LastSeen is when a relay last reported it, however long ago; zero if
	// none ever did.
	LastSeen time.Time
}

// notEmptied says why a server held for its agent's move was not found empty.
func notEmptied(a AgentOf, now time.Time) string {
	held := now.Sub(a.Since).Round(time.Minute)
	switch {
	case !a.Connected:
		return fmt.Sprintf("held %s ago, and not connected since", held)
	case a.StatusRevision < a.MoveRevision:
		return fmt.Sprintf("held %s ago, at revision %d, and its relay has reported it only at revision %d since", held, a.MoveRevision, a.StatusRevision)
	}
	return fmt.Sprintf("held %s ago, and its relay still reports %d sessions on it", held, a.Sessions)
}

// AgentStep is one thing a pass does. Why says, for a move given up, what it
// waited on.
type AgentStep struct{ ServerID, Action, Why string }

// PlanAgents is one pass of moving servers' agents to wanted, the image
// fleet control's config names. Replacing an agent drops its tunnel, which
// ends the sessions on its server, so a server is first held out of rotation,
// and told the image only once a relay that knew it was held reports no
// session left on it. As a deployment's rollout does, at most a quarter of
// the connected servers, and at least one, move at once, idle ones first.
// When an agent says it runs the image, its instances are let go to be
// tested, and the move is done once they are back in rotation, so that the
// next server is not taken out while this one serves nothing yet. An agent
// that has not come back after agentTimeout is left as it is, and tried
// again after agentRetryAfter; and instances not back after as long no
// longer hold the others up. So is a server not found empty within its
// drainLimit, so that one whose sessions do not end, or whose relay goes on
// counting one that did, is not out of rotation for good: fifteen minutes
// for requests, and twelve hours for a server that runs a persistent
// deployment, whose sessions may be live streams; such a server is said to
// be slow, once, after fifteen. A server is not taken out while it alone
// serves a deployment that others run: after a relay starts again its
// servers come back one by one, and the first back must not be the first to
// go; one gone for agentTimeout is not waited for. An agent that does not
// say what it runs is never moved: it could not be seen
// to arrive.
func PlanAgents(wanted string, agents []AgentOf, now time.Time) []AgentStep {
	var plan []AgentStep
	connected, moving := 0, 0
	for _, a := range agents {
		if a.Connected {
			connected++
		}
	}
	limit := max(1, (connected+3)/4)
	// How many servers around run each deployment, connected or reported
	// within agentTimeout, and how many serve it now and are not on their way
	// out. One gone longer is not waited for, as a rollout waits for none.
	run, serve := map[string]int{}, map[string]int{}
	for _, a := range agents {
		if !a.Connected && (a.LastSeen.IsZero() || now.Sub(a.LastSeen) >= agentTimeout) {
			continue
		}
		for _, d := range a.Runs {
			run[d]++
		}
		if !a.Moving {
			for _, d := range a.Serves {
				serve[d]++
			}
		}
	}
	var waiting []AgentOf
	for _, a := range agents {
		switch {
		case a.Moving && (a.Wanted != wanted || (a.Released && (a.InRotation || now.Sub(a.Since) >= agentTimeout))):
			plan = append(plan, AgentStep{ServerID: a.ServerID, Action: AgentDone})
		case a.Moving && a.Released:
			moving++
		case a.Moving && a.Connected && a.Image == wanted:
			plan = append(plan, AgentStep{ServerID: a.ServerID, Action: AgentRelease})
			moving++
		case a.Moving && a.Offered && now.Sub(a.Since) >= agentTimeout:
			plan = append(plan, AgentStep{ServerID: a.ServerID, Action: AgentGiveUp,
				Why: fmt.Sprintf("its agent was told to run %s %s ago and has not come back with it", wanted, now.Sub(a.Since).Round(time.Minute))})
		case a.Moving && !a.Offered:
			held := now.Sub(a.Since)
			switch {
			case a.Connected && a.StatusRevision >= a.MoveRevision && a.Sessions == 0:
				plan = append(plan, AgentStep{ServerID: a.ServerID, Action: AgentOffer})
			case held >= drainLimit(a.Persistent):
				// Not empty in its time: put back to work, as an agent that
				// did not come back is, so that it is not out for good.
				plan = append(plan, AgentStep{ServerID: a.ServerID, Action: AgentGiveUp, Why: notEmptied(a, now)})
				continue
			case held >= slowDrain && !a.Warned:
				plan = append(plan, AgentStep{ServerID: a.ServerID, Action: AgentSlow, Why: notEmptied(a, now)})
			}
			moving++
		case a.Moving:
			moving++
		case wanted == "" || !a.Connected || a.Image == "" || a.Image == wanted || !a.Movable:
		case !a.GaveUpAt.IsZero() && now.Sub(a.GaveUpAt) < agentRetryAfter:
		default:
			waiting = append(waiting, a)
		}
	}
	slices.SortFunc(waiting, func(a, b AgentOf) int {
		if idle := cmp.Compare(min(a.Sessions, 1), min(b.Sessions, 1)); idle != 0 {
			return idle
		}
		return cmp.Compare(a.ServerID, b.ServerID)
	})
	for _, a := range waiting {
		if moving >= limit {
			break
		}
		alone := false
		for _, d := range a.Serves {
			alone = alone || (run[d] > 1 && serve[d] <= 1)
		}
		if alone {
			continue
		}
		for _, d := range a.Serves {
			serve[d]--
		}
		plan = append(plan, AgentStep{ServerID: a.ServerID, Action: AgentHold})
		moving++
	}
	return plan
}

// agentsOf is what a pass knows of every server's agent.
func (c *Control) agentsOf(ctx context.Context) ([]types.Server, []AgentOf, error) {
	servers, err := c.Servers(ctx) // with only the status relays confirm lately
	if err != nil {
		return nil, nil, err
	}
	moves, err := c.store.AgentMoves(ctx)
	if err != nil {
		return nil, nil, err
	}
	deployments, err := c.store.Deployments(ctx)
	if err != nil {
		return nil, nil, err
	}
	persistent := map[string]bool{}
	for _, d := range deployments {
		persistent[d.ID] = d.Mode == types.Persistent
	}
	agents := make([]AgentOf, 0, len(servers))
	for _, s := range servers {
		a := AgentOf{ServerID: s.ID, Image: s.Status.AgentImage, Connected: s.Status.RelayID != "", Sessions: s.Status.Sessions,
			StatusRevision: s.Status.Revision, Movable: !s.Retiring, LastSeen: s.LastSeenAt}
		a.InRotation = true
		for _, in := range s.Instances {
			if in.Hold || in.Moving() || in.Leaving() {
				a.Movable = false
			}
			if in.Leaving() {
				continue
			}
			a.Runs = append(a.Runs, in.DeploymentID)
			a.Persistent = a.Persistent || persistent[in.DeploymentID]
			if in.Rotation != types.InRotation {
				a.InRotation = false
			} else if a.Connected {
				a.Serves = append(a.Serves, in.DeploymentID)
			}
		}
		if m, ok := moves[s.ID]; ok {
			a.Wanted, a.Since, a.MoveRevision, a.GaveUpAt = m.Image, m.Since, m.Revision, m.GaveUpAt
			a.Moving, a.Offered, a.Released, a.Warned = m.GaveUpAt.IsZero(), m.Offered, m.Released, m.Warned
		}
		agents = append(agents, a)
	}
	return servers, agents, nil
}

// AgentMoved is one step a pass took, and why, for a move given up.
type AgentMoved struct{ ServerID, Action, Why string }

// RunAgentMoves makes one pass of moving servers' agents to wanted, and
// returns what it did.
func (c *Control) RunAgentMoves(ctx context.Context, wanted string) ([]AgentMoved, error) {
	_, agents, err := c.agentsOf(ctx)
	if err != nil {
		return nil, err
	}
	now := c.Now()
	var done []AgentMoved
	for _, step := range PlanAgents(wanted, agents, now) {
		switch step.Action {
		case AgentHold:
			err = c.store.HoldForAgent(ctx, step.ServerID, wanted, agentMovingReason, now)
		case AgentOffer:
			err = c.store.OfferAgent(ctx, step.ServerID, now)
		case AgentRelease:
			err = c.store.ReleaseForAgent(ctx, step.ServerID, agentMovingReason, agentMovedReason, now)
		case AgentDone:
			err = c.store.FinishAgentMove(ctx, step.ServerID, agentMovingReason, agentMovedReason, time.Time{})
		case AgentGiveUp:
			err = c.store.FinishAgentMove(ctx, step.ServerID, agentMovingReason, agentMovedReason, now)
		case AgentSlow:
			err = c.store.WarnAgentMove(ctx, step.ServerID)
		}
		if err := c.notify(err); err != nil {
			return done, err
		}
		done = append(done, AgentMoved(step))
	}
	return done, nil
}

// Agents says, for every server, what image its fleet agent runs and where
// it is on the way to wanted, the image fleet control's config names. With
// none wanted, no agent is behind.
func (c *Control) Agents(ctx context.Context, wanted string) ([]types.Agent, error) {
	_, agents, err := c.agentsOf(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]types.Agent, 0, len(agents))
	for _, a := range agents {
		out = append(out, types.Agent{ServerID: a.ServerID, Image: a.Image, State: agentState(a, wanted)})
	}
	return out, nil
}

// agentState is where a server's agent is on the way to wanted. One that is
// moving is away from its relay for a while, and still moving.
func agentState(a AgentOf, wanted string) string {
	switch {
	case a.Moving && a.Released:
		return types.AgentCurrent // its instances are being tested, which the servers show
	case a.Moving && a.Offered:
		return types.AgentUpgrading
	case a.Moving:
		return types.AgentDraining
	case !a.Connected:
		return types.AgentNotConnected
	case a.Image == "":
		return types.AgentUnknown
	case wanted == "" || a.Image == wanted:
		return types.AgentCurrent
	}
	return types.AgentBehind
}
