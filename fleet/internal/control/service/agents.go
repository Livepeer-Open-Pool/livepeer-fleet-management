package service

import (
	"context"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// Agents says, for every server, what image its fleet agent runs and where
// it is on the way to wanted, the image fleet control's config names. With
// none wanted, no agent is behind.
func (c *Control) Agents(ctx context.Context, wanted string) ([]types.Agent, error) {
	servers, err := c.Servers(ctx) // with only the status relays confirm lately
	if err != nil {
		return nil, err
	}
	agents := make([]types.Agent, 0, len(servers))
	for _, s := range servers {
		agents = append(agents, types.Agent{ServerID: s.ID, Image: s.Status.AgentImage, State: agentState(s, wanted)})
	}
	return agents, nil
}

// agentState is where a server's agent is on the way to wanted.
func agentState(s types.Server, wanted string) string {
	switch {
	case s.Status.RelayID == "":
		return types.AgentNotConnected
	case s.Status.AgentImage == "":
		return types.AgentUnknown
	case wanted == "" || s.Status.AgentImage == wanted:
		return types.AgentCurrent
	}
	return types.AgentBehind
}
