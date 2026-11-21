package types_test

import (
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

func TestTheAgentsCommandCarriesWhatItNeedsToStart(t *testing.T) {
	setup := types.AgentSetup{Image: "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0", RelayURL: "wss://relay.us-east.open-pool.com/tunnel",
		RelayQUIC: "relay.us-east.open-pool.com:443"}
	got := types.AgentCommand(setup, "gpu-1", "c0ffee", "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo")
	want := "docker run -d --name fleet-agent --restart unless-stopped --user 0" +
		" -v /var/run/docker.sock:/var/run/docker.sock -v fleet-agent:/var/lib/fleet-agent -v /etc/fleet-agent/docker:/root/.docker:ro" +
		" -e FLEET_SERVER_ID=gpu-1 -e FLEET_CREDENTIAL=c0ffee -e FLEET_RELAY_URL=wss://relay.us-east.open-pool.com/tunnel" +
		" -e FLEET_RELAY_QUIC=relay.us-east.open-pool.com:443 -e FLEET_OPERATOR_KEY=11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo" +
		" registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	// A relay that takes no QUIC tunnels: the agent dials its WebSocket only.
	setup.RelayQUIC = ""
	if got := types.AgentCommand(setup, "gpu-1", "c0ffee", "key"); got != "docker run -d --name fleet-agent --restart unless-stopped --user 0"+
		" -v /var/run/docker.sock:/var/run/docker.sock -v fleet-agent:/var/lib/fleet-agent -v /etc/fleet-agent/docker:/root/.docker:ro"+
		" -e FLEET_SERVER_ID=gpu-1 -e FLEET_CREDENTIAL=c0ffee"+
		" -e FLEET_RELAY_URL=wss://relay.us-east.open-pool.com/tunnel -e FLEET_OPERATOR_KEY=key registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0" {
		t.Fatalf("got %s", got)
	}
	// No image named, no command.
	if got := types.AgentCommand(types.AgentSetup{}, "gpu-1", "c0ffee", "key"); got != "" {
		t.Fatalf("got %s", got)
	}
}

// A relay whose QUIC certificate no public authority signed: the command
// carries the certificate, so the agent trusts the relay's QUIC by it.
func TestTheAgentsCommandCarriesTheRelaysCertificate(t *testing.T) {
	setup := types.AgentSetup{Image: "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0", RelayURL: "wss://relay.example.com/tunnel",
		RelayQUIC: "relay.example.com:443", RelayCA: "MIIBcert=,MIIBnext="}
	got := types.AgentCommand(setup, "gpu-1", "c0ffee", "key")
	if !strings.Contains(got, " -e FLEET_RELAY_QUIC=relay.example.com:443 -e FLEET_RELAY_CA=MIIBcert=,MIIBnext= -e FLEET_OPERATOR_KEY=key ") {
		t.Fatalf("want the relay's certificates after its QUIC address: %s", got)
	}
}
