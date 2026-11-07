package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/config"
)

const valid = `{"listen": ":8080", "database": "/var/lib/fleet-control/fleet.db", "api_token_file": "/run/secrets/api_token",
  "relay_token_file": "/run/secrets/relay_token", "signing_key_file": "/var/lib/fleet-control/signing.key"}`

func read(path string) ([]byte, error) {
	switch path {
	case "/run/secrets/api_token":
		return []byte("operator-token\n"), nil
	case "/run/secrets/relay_token":
		return []byte("relay-token\n"), nil
	}
	return nil, errors.New("no such file")
}

func TestParsesAValidConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), read)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != ":8080" || cfg.Database != "/var/lib/fleet-control/fleet.db" || len(cfg.APITokenSHA256) != 64 ||
		cfg.SigningKeyFile != "/var/lib/fleet-control/signing.key" ||
		len(cfg.RelayTokenSHA256) != 64 || cfg.RelayTokenSHA256 == cfg.APITokenSHA256 {
		t.Fatalf("got %+v", cfg)
	}
	if strings.Contains(cfg.APITokenSHA256, "operator-token") {
		t.Fatal("the token itself must not be kept")
	}
}

func TestRefusesWhatWouldFailLater(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"no listen", `":8080"`, `""`, "listen"},
		{"relative database", `"/var/lib/fleet-control/fleet.db"`, `"fleet.db"`, "database"},
		{"unreadable token", `"/run/secrets/api_token"`, `"/nope"`, "/nope"},
		{"unreadable relay token", `"/run/secrets/relay_token"`, `"/nada"`, "/nada"},
		{"unknown field", `"listen"`, `"port": 1, "listen"`, "port"},
		{"relative signing key", `"/var/lib/fleet-control/signing.key"`, `"signing.key"`, "signing_key_file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := config.Parse([]byte(strings.Replace(valid, c.from, c.to, 1)), read)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
	empty := func(string) ([]byte, error) { return []byte(" \n"), nil }
	if _, err := config.Parse([]byte(valid), empty); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("an empty token: got %v", err)
	}
}

func TestTheConsolesOriginsAreOriginsOnly(t *testing.T) {
	with := strings.Replace(valid, `"listen"`, `"console_origins": ["https://console.example.com", "http://127.0.0.1:5173"], "listen"`, 1)
	cfg, err := config.Parse([]byte(with), read)
	if err != nil || len(cfg.ConsoleOrigins) != 2 {
		t.Fatalf("got %+v, %v", cfg.ConsoleOrigins, err)
	}
	for _, bad := range []string{"https://console.example.com/", "console.example.com", "ftp://console.example.com", "https://console.example.com/app"} {
		input := strings.Replace(valid, `"listen"`, `"console_origins": ["`+bad+`"], "listen"`, 1)
		if _, err := config.Parse([]byte(input), read); err == nil || !strings.Contains(err.Error(), "console_origins") {
			t.Errorf("%q: want an error naming console_origins, got %v", bad, err)
		}
	}
}

func TestTheAgentsImageAndRelaysAreWhatACommandCanCarry(t *testing.T) {
	with := func(agent string) string {
		return strings.Replace(valid, `"listen"`, `"agent": `+agent+`, "listen"`, 1)
	}
	cfg, err := config.Parse([]byte(with(`{"image": "ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0",
		"relay_url": "wss://relay.us-east.open-pool.com/tunnel", "relay_quic": "relay.us-east.open-pool.com:443"}`)), read)
	if err != nil || cfg.Agent.Image != "ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0" ||
		cfg.Agent.RelayURL != "wss://relay.us-east.open-pool.com/tunnel" || cfg.Agent.RelayQUIC != "relay.us-east.open-pool.com:443" {
		t.Fatalf("got %+v, %v", cfg.Agent, err)
	}
	if cfg, err := config.Parse([]byte(valid), read); err != nil || cfg.Agent.Image != "" {
		t.Fatalf("no agent section: %+v, %v", cfg.Agent, err)
	}
	for name, agent := range map[string]string{
		"no image":                `{"relay_url": "wss://relay.example/tunnel"}`,
		"an image with a space":   `{"image": "fleet agent", "relay_url": "wss://relay.example/tunnel"}`,
		"an image and a command":  `{"image": "ghcr.io/x/fleet-agent;rm", "relay_url": "wss://relay.example/tunnel"}`,
		"no relay":                `{"image": "ghcr.io/x/fleet-agent:v1"}`,
		"a relay over https":      `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "https://relay.example/tunnel"}`,
		"a relay with a quote":    `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example/tun'nel"}`,
		"a QUIC address, no port": `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example/tunnel", "relay_quic": "relay.example"}`,
	} {
		if _, err := config.Parse([]byte(with(agent)), read); err == nil || !strings.Contains(err.Error(), "agent") {
			t.Errorf("%s: want an error naming agent, got %v", name, err)
		}
	}
}
