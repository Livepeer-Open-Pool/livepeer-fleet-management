package types_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

func TestTheAgentsCommandCarriesWhatItNeedsToStart(t *testing.T) {
	setup := types.AgentSetup{Image: "ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0", RelayURL: "wss://relay.us-east.open-pool.com/tunnel",
		RelayQUIC: "relay.us-east.open-pool.com:443"}
	got := types.AgentCommand(setup, "gpu-1", "c0ffee", "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo")
	want := "docker run -d --name fleet-agent --restart unless-stopped --user 0" +
		" -v /var/run/docker.sock:/var/run/docker.sock -v fleet-agent:/var/lib/fleet-agent" +
		" -e FLEET_SERVER_ID=gpu-1 -e FLEET_CREDENTIAL=c0ffee -e FLEET_RELAY_URL=wss://relay.us-east.open-pool.com/tunnel" +
		" -e FLEET_RELAY_QUIC=relay.us-east.open-pool.com:443 -e FLEET_OPERATOR_KEY=11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo" +
		" ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	// A relay that takes no QUIC tunnels: the agent dials its WebSocket only.
	setup.RelayQUIC = ""
	if got := types.AgentCommand(setup, "gpu-1", "c0ffee", "key"); got != "docker run -d --name fleet-agent --restart unless-stopped --user 0"+
		" -v /var/run/docker.sock:/var/run/docker.sock -v fleet-agent:/var/lib/fleet-agent -e FLEET_SERVER_ID=gpu-1 -e FLEET_CREDENTIAL=c0ffee"+
		" -e FLEET_RELAY_URL=wss://relay.us-east.open-pool.com/tunnel -e FLEET_OPERATOR_KEY=key ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0" {
		t.Fatalf("got %s", got)
	}
	// No image named, no command.
	if got := types.AgentCommand(types.AgentSetup{}, "gpu-1", "c0ffee", "key"); got != "" {
		t.Fatalf("got %s", got)
	}
}
