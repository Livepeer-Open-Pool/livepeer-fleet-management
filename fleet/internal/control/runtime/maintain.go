package runtime

import (
	"context"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
)

// Maintain, every interval until ctx ends, moves servers' agents to the
// image the config names, moves rollouts on, and removes
// the retiring servers and the instances taken off their servers once they
// have finished their sessions.
func (x API) Maintain(ctx context.Context, every time.Duration) {
	a := &api{c: x.Control, log: x.Log}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		// Agents first: a server held for its agent is one a rollout leaves alone.
		agents, err := a.c.RunAgentMoves(ctx, x.Agent.Image)
		for _, m := range agents {
			switch m.Action {
			case service.AgentGiveUp:
				a.log.Warn("an agent's move was given up; its server is back at work, and is tried again in an hour", "event", "agent_move_give_up",
					"server_id", m.ServerID, "image", x.Agent.Image, "why", m.Why)
			case service.AgentSlow:
				a.log.Warn("a server held for its agent's move has not emptied in fifteen minutes; it runs live streams, and is waited for up to twelve hours",
					"event", "agent_move_slow", "server_id", m.ServerID, "image", x.Agent.Image, "why", m.Why)
			default:
				a.log.Info("an agent's move went on", "event", "agent_move_"+m.Action, "server_id", m.ServerID, "image", x.Agent.Image)
			}
		}
		if err != nil && ctx.Err() == nil {
			a.log.Error("a pass of the agents' moves failed", "event", "agent_moves_failed", "error", err)
		}
		moved, err := a.c.RunRollouts(ctx)
		for _, m := range moved {
			switch m.Action {
			case service.StepGiveUp:
				a.log.Warn("a rollout put an instance back on its version, as its sessions did not finish in time; it is tried again in an hour",
					"event", "rollout_give_up", "server_id", m.ServerID, "deployment_id", m.DeploymentID, "why", m.Why)
			case service.StepSlow:
				a.log.Warn("an instance a rollout holds has not emptied in fifteen minutes; its deployment is persistent, and it is waited for up to twelve hours",
					"event", "rollout_slow", "server_id", m.ServerID, "deployment_id", m.DeploymentID, "why", m.Why)
			default:
				a.log.Info("a rollout moved an instance", "event", "rollout_"+m.Action, "server_id", m.ServerID, "deployment_id", m.DeploymentID)
			}
		}
		if err != nil && ctx.Err() == nil {
			a.log.Error("a rollout pass failed", "event", "rollout_failed", "error", err)
		}
		removed, err := a.c.FinishRetirements(ctx)
		a.logRetired(removed)
		if err != nil && ctx.Err() == nil {
			a.log.Error("finishing retirements failed", "event", "retirements_failed", "error", err)
		}
		left, err := a.c.FinishLeaving(ctx)
		for _, instance := range left {
			a.log.Info("an instance taken off its server left it", "event", "instance_left", "instance", instance)
		}
		if err != nil && ctx.Err() == nil {
			a.log.Error("finishing instances leaving failed", "event", "leaving_failed", "error", err)
		}
	}
}
