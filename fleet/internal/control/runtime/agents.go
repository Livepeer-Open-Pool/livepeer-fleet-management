package runtime

import (
	"net/http"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// agents says what image each server's fleet agent runs, beside the image
// fleet control's config names.
func (a *api) agents(w http.ResponseWriter, r *http.Request) {
	agents, err := a.c.Agents(r.Context(), a.agent.Image)
	if a.failed(w, err, "") {
		return
	}
	out := contracts.AgentList{Wanted: a.agent.Image, Agents: make([]contracts.Agent, 0, len(agents))}
	for _, ag := range agents {
		out.Agents = append(out.Agents, contracts.Agent{ServerID: ag.ServerID, Image: ag.Image, State: ag.State})
	}
	reply(w, http.StatusOK, out)
}
