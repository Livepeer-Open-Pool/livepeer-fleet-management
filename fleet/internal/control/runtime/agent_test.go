package runtime_test

import (
	"crypto/ed25519"
	"net/http"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

func TestEachCredentialComesWithTheCommandThatStartsTheAgent(t *testing.T) {
	setup := types.AgentSetup{Image: "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0", RelayURL: "wss://relay.example/tunnel",
		RelayQUIC: "relay.example:443"}
	a := controlAPIWith(t, setup)
	key := desired.EncodePublicKey(a.key.Public().(ed25519.PublicKey))
	var added contracts.ServerCredential
	if code, body := a.call(http.MethodPost, "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":[]}`, &added); code !=
		http.StatusCreated {
		t.Fatalf("%d %s", code, body)
	}
	if want := types.AgentCommand(setup, "gpu-1", added.Credential, key); added.AgentCommand != want {
		t.Fatalf("got  %s\nwant %s", added.AgentCommand, want)
	}
	var fresh contracts.ServerCredential
	a.call(http.MethodPost, "/v1/servers/gpu-1/credential", "", &fresh)
	if want := types.AgentCommand(setup, "gpu-1", fresh.Credential, key); fresh.AgentCommand != want || fresh.Credential == added.Credential {
		t.Fatalf("a new credential's command: %s", fresh.AgentCommand)
	}

	// Without an agent setup, a credential comes alone.
	plain := controlAPI(t)
	plain.call(http.MethodPost, "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":[]}`, &added)
	if added.AgentCommand != "" {
		t.Fatalf("got %s", added.AgentCommand)
	}
}
