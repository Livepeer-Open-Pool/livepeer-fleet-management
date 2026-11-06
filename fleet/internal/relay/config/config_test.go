package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/config"
)

const valid = `{
  "relay_id": "relay-1",
  "listen": ":7000",
  "public_url": "http://relay:7000",
  "node_url": "http://node:8935",
  "node_bootstrap_secret_file": "/run/secrets/node_bootstrap",
  "state_dir": "/var/lib/fleet-relay",
  "deployments": [
    {"id": "echo", "capability": "chat", "mode": "single-shot", "capacity": 2,
     "price_usd": "0.002", "price_unit": "request", "app_url": "http://fakeapp:9000"}
  ]
}`

// files reads from a map, as a relay reads its secret file.
func files(contents map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		data, ok := contents[path]
		if !ok {
			return nil, errors.New("no such file")
		}
		return []byte(data), nil
	}
}

var secretFile = files(map[string]string{"/run/secrets/node_bootstrap": "s3cret\n"})

func TestParsesAValidConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RelayID != "relay-1" || cfg.BootstrapSecret != "s3cret" || cfg.StateDir != "/var/lib/fleet-relay" || len(cfg.Deployments) != 1 {
		t.Fatalf("got %+v", cfg)
	}
	d := cfg.Deployments[0]
	if d.ID != "echo" || d.Capability != "chat" || d.Capacity != 2 || d.PriceUSD != "0.002" || d.PriceUnit != "request" {
		t.Fatalf("deployment not parsed: %+v", d)
	}
}

func TestRefusesWhatWouldFailLater(t *testing.T) {
	cases := []struct {
		name, from, to, want string
		read                 func(string) ([]byte, error)
	}{
		{"no secret file named", `"node_bootstrap_secret_file": "/run/secrets/node_bootstrap",`, "", "node_bootstrap_secret_file", secretFile},
		{"unreadable secret file", "", "", "/run/secrets/node_bootstrap", files(nil)},
		{"empty secret file", "", "", "is empty", files(map[string]string{"/run/secrets/node_bootstrap": " \n"})},
		{"relative state dir", `"/var/lib/fleet-relay"`, `"state"`, "state_dir", secretFile},
		{"bad relay id", `"relay-1"`, `"relay 1"`, "relay_id", secretFile},
		{"relative public URL", `"http://relay:7000"`, `"relay:7000"`, "public_url", secretFile},
		{"no deployments", valid, `{"relay_id": "relay-1", "listen": ":7000", "public_url": "http://relay:7000", "node_url": "http://node:8935",
			"node_bootstrap_secret_file": "/run/secrets/node_bootstrap", "state_dir": "/var/lib/fleet-relay", "deployments": []}`, "at least one deployment", secretFile},
		{"zero capacity", `"capacity": 2`, `"capacity": 0`, "capacity", secretFile},
		{"unknown price unit", `"price_unit": "request"`, `"price_unit": "minute"`, "price_unit", secretFile},
		{"float-looking price", `"price_usd": "0.002"`, `"price_usd": "2e-3"`, "price_usd", secretFile},
		{"unknown mode", `"mode": "single-shot"`, `"mode": "batch"`, "mode", secretFile},
		{"relative app URL", `"app_url": "http://fakeapp:9000"`, `"app_url": "fakeapp:9000"`, "app_url", secretFile},
		{"unknown field", `"relay_id"`, `"relay_name": "x", "relay_id"`, "relay_name", secretFile},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := valid
			if c.from != "" {
				input = strings.Replace(valid, c.from, c.to, 1)
			}
			_, err := config.Parse([]byte(input), c.read)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

// withServers is the valid config with its deployment served by servers
// through tunnels instead of a direct app.
const withServers = `{
  "relay_id": "relay-1",
  "listen": ":7000",
  "tunnel_listen": ":7443",
  "public_url": "http://relay:7000",
  "node_url": "http://node:8935",
  "node_bootstrap_secret_file": "/run/secrets/node_bootstrap",
  "state_dir": "/var/lib/fleet-relay",
  "deployments": [
    {"id": "echo", "capability": "chat", "mode": "single-shot", "capacity": 2,
     "price_usd": "0.002", "price_unit": "request"}
  ],
  "servers": [
    {"id": "gpu-1", "credential_sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", "deployments": ["echo"]}
  ]
}`

func TestServersServeDeploymentsThroughTunnels(t *testing.T) {
	cfg, err := config.Parse([]byte(withServers), secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TunnelListen != ":7443" || len(cfg.Servers) != 1 || cfg.Servers[0].ID != "gpu-1" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestRefusesServersThatCannotServe(t *testing.T) {
	second := `{"id": "gpu-2", "credential_sha256": "%s", "deployments": ["echo"]}`
	cases := []struct{ name, from, to, want string }{
		{"no tunnel listener", `"tunnel_listen": ":7443",`, "", "tunnel_listen"},
		{"unknown deployment", `"deployments": ["echo"]}`, `"deployments": ["nope"]}`, "nope"},
		{"bad server", `"id": "gpu-1"`, `"id": "GPU 1"`, "server id"},
		{"duplicate server id", `["echo"]}
  ]`, `["echo"]}, ` + strings.Replace(strings.Replace(second, "gpu-2", "gpu-1", 1), "%s", strings.Repeat("ab", 32), 1) + `
  ]`, "gpu-1"},
		{"shared credential", `["echo"]}
  ]`, `["echo"]}, ` + strings.Replace(second, "%s", "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", 1) + `
  ]`, "credential"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := strings.Replace(withServers, c.from, c.to, 1)
			if input == withServers {
				t.Fatalf("the case changed nothing; fix its from text")
			}
			_, err := config.Parse([]byte(input), secretFile)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

func TestADeploymentNeedsAnAppOrAServer(t *testing.T) {
	input := strings.Replace(withServers, `"price_unit": "request"}`, `"price_unit": "request"},
    {"id": "orphan", "capability": "chat", "mode": "single-shot", "capacity": 1, "price_usd": "0.01", "price_unit": "request"}`, 1)
	_, err := config.Parse([]byte(input), secretFile)
	if err == nil || !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("want an error naming the deployment nothing serves, got %v", err)
	}
}
