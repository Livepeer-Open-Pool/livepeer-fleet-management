package runtime_test

import (
	"crypto/ed25519"
	"reflect"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

func TestTheOperatorReadsThePublicKeyAgentsAreInstalledWith(t *testing.T) {
	a := controlAPI(t)
	var key contracts.SigningKey
	if status, body := a.call("GET", "/v1/signing-key", "", &key); status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	if want := desired.EncodePublicKey(a.key.Public().(ed25519.PublicKey)); key.PublicKey != want {
		t.Fatalf("want %s, got %s", want, key.PublicKey)
	}
}

func TestARelayGetsEachServersDesiredStateSignedForIt(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	a.call("POST", "/v1/servers", `{"id":"gpu-2","owner_id":"operator","deployments":[]}`, nil)
	var cfg contracts.RelayConfig
	before := time.Now().Unix()
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &cfg)
	public := a.key.Public().(ed25519.PublicKey)
	files := map[string]*desired.File{}
	for _, s := range cfg.Servers {
		d := s.DesiredState
		if d.ServerID != s.ID || d.IssuedAt < before {
			t.Fatalf("%s's state is for %s, issued at %d", s.ID, d.ServerID, d.IssuedAt)
		}
		file, err := desired.Verify(public, desired.Signed{ServerID: d.ServerID, IssuedAt: d.IssuedAt, Generation: d.Generation,
			Compose: d.Compose, Signature: d.Signature})
		if err != nil {
			t.Fatalf("%s's state does not verify: %v", s.ID, err)
		}
		files[s.ID] = file
	}
	chat := files["gpu-1"].Services["app-chat"]
	want := desired.Service{Image: image, Command: []string{"--model", "Qwen/Qwen2.5-7B-Instruct"},
		Environment: map[string]string{"PROMPT": "cost: $$5"}, Labels: map[string]string{"fleet.deployment": "chat", "fleet.port": "8000"},
		Restart: "unless-stopped", ShmSize: "8g", Volumes: []string{"cache-chat:/cache"}, Networks: []string{"net-chat"}}
	if len(files["gpu-1"].Services) != 1 || !reflect.DeepEqual(chat, want) {
		t.Fatalf("gpu-1 runs chat as deployed, with no GPU:\nwant %+v\n got %+v", want, chat)
	}
	if len(files["gpu-2"].Services) != 0 {
		t.Fatalf("gpu-2 is assigned nothing, and runs nothing: %+v", files["gpu-2"].Services)
	}
}
