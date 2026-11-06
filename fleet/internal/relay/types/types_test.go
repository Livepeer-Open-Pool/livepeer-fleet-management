package types_test

import (
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

const hash = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" // sha256("test")

func TestAServerNeedsAnIdACredentialHashAndDeployments(t *testing.T) {
	valid := types.Server{ID: "gpu-1", CredentialSHA256: hash, Deployments: []string{"echo"}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid server refused: %v", err)
	}
	cases := map[string]struct {
		server types.Server
		want   string
	}{
		"bad id":         {types.Server{ID: "GPU 1", CredentialSHA256: hash, Deployments: []string{"echo"}}, "server id"},
		"short hash":     {types.Server{ID: "gpu-1", CredentialSHA256: "abc", Deployments: []string{"echo"}}, "credential_sha256"},
		"no deployments": {types.Server{ID: "gpu-1", CredentialSHA256: hash}, "deployments"},
	}
	for name, c := range cases {
		if err := c.server.Validate(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error mentioning %q, got %v", name, c.want, err)
		}
	}
}

func TestACredentialIsKnownByItsHash(t *testing.T) {
	s := types.Server{ID: "gpu-1", CredentialSHA256: hash, Deployments: []string{"echo"}}
	if !s.Accepts("test") {
		t.Error("the server's own credential was refused")
	}
	if s.Accepts("tset") || s.Accepts("") {
		t.Error("another credential was accepted")
	}
}

func TestADeploymentsEventsPathIsAPathOnItsApp(t *testing.T) {
	d := types.Deployment{ID: "live", Capability: "live-echo", Mode: types.Persistent, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerHour}
	for _, good := range []string{"", "/v1/live/events"} {
		d.EventsPath = good
		if err := d.Validate(); err != nil {
			t.Errorf("%q refused: %v", good, err)
		}
	}
	for _, bad := range []string{"v1/events", "/v1/../admin", "/events?x=1", "http://elsewhere/events"} {
		d.EventsPath = bad
		if err := d.Validate(); err == nil || !strings.Contains(err.Error(), "events_path") {
			t.Errorf("%q: want an error mentioning events_path, got %v", bad, err)
		}
	}
}
