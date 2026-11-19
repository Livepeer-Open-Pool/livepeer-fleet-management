package runtime_test

import (
	"reflect"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

const (
	agentV1 = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0"
	agentV2 = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"
)

// Each agent says what image it runs, through its relay; fleet control sets
// that beside the image it wants, so the operator sees which servers are
// behind a release.
func TestFleetControlSaysWhichImageEachAgentRuns(t *testing.T) {
	a := controlAPIWith(t, types.AgentSetup{Image: agentV2, RelayURL: "wss://relay.example/tunnel"})
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	for _, id := range []string{"gpu-1", "gpu-2", "gpu-3", "gpu-4"} {
		a.call("POST", "/v1/servers", `{"id":"`+id+`","owner_id":"operator","deployments":["chat"]}`, nil)
	}
	report := `{"relay_id":"relay-1","revision":1,"servers":[` +
		`{"server_id":"gpu-1","sessions":0,"instances":[],"agent_image":"` + agentV2 + `"},` +
		`{"server_id":"gpu-2","sessions":0,"instances":[],"agent_image":"` + agentV1 + `"},` +
		`{"server_id":"gpu-3","sessions":0,"instances":[],"agent_image":""}]}`
	if status, why := a.callAs(relayToken, "POST", "/v1/relay/status", report, nil); status != 204 {
		t.Fatalf("status: %d %s", status, why)
	}

	var list contracts.AgentList
	if status, body := a.call("GET", "/v1/agents", "", &list); status != 200 {
		t.Fatalf("GET /v1/agents: %d %s", status, body)
	}
	want := contracts.AgentList{Wanted: agentV2, Agents: []contracts.Agent{
		{ServerID: "gpu-1", Image: agentV2, State: "current"},
		{ServerID: "gpu-2", Image: agentV1, State: "behind"},
		{ServerID: "gpu-3", Image: "", State: "unknown"}, // connected, and it does not say
		{ServerID: "gpu-4", Image: "", State: "not_connected"},
	}}
	if !reflect.DeepEqual(list, want) {
		t.Fatalf("the agents: %+v", list)
	}
	if status, _ := a.callAs(relayToken, "GET", "/v1/agents", "", nil); status != 401 {
		t.Fatalf("a relay's token reads no agents: %d", status)
	}
}

// A fleet control that names no agent image wants none: no agent is behind.
func TestWithNoImageWantedNoAgentIsBehind(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	report := `{"relay_id":"relay-1","revision":1,"servers":[{"server_id":"gpu-1","sessions":0,"instances":[],"agent_image":"` + agentV1 + `"}]}`
	a.callAs(relayToken, "POST", "/v1/relay/status", report, nil)
	var list contracts.AgentList
	a.call("GET", "/v1/agents", "", &list)
	if list.Wanted != "" || len(list.Agents) != 1 || list.Agents[0] != (contracts.Agent{ServerID: "gpu-1", Image: agentV1, State: "current"}) {
		t.Fatalf("the agents: %+v", list)
	}
}
