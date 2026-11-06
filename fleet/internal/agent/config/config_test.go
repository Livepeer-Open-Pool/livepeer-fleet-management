package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/config"
)

const valid = `{
  "server_id": "gpu-1",
  "relay_url": "wss://relay.example.com/tunnel",
  "credential_file": "/run/secrets/server_credential",
  "apps": [{"deployment": "gpu", "url": "http://127.0.0.1:8000"}]
}`

func read(path string) ([]byte, error) {
	if path == "/run/secrets/server_credential" {
		return []byte("cred\n"), nil
	}
	return nil, errors.New("no such file")
}

func TestParsesAValidConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), read)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ServerID != "gpu-1" || cfg.Credential != "cred" || len(cfg.Apps) != 1 || cfg.Apps[0].Deployment != "gpu" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestRefusesWhatWouldFailLater(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"http relay URL", `"wss://relay.example.com/tunnel"`, `"https://relay.example.com/tunnel"`, "relay_url"},
		{"no credential file", `"/run/secrets/server_credential"`, `""`, "credential_file"},
		{"unreadable credential", `"/run/secrets/server_credential"`, `"/nope"`, "/nope"},
		{"no apps", `[{"deployment": "gpu", "url": "http://127.0.0.1:8000"}]`, `[]`, "at least one app"},
		{"relative app URL", `"http://127.0.0.1:8000"`, `"127.0.0.1:8000"`, "url"},
		{"twice the same deployment", `[{"deployment": "gpu", "url": "http://127.0.0.1:8000"}]`,
			`[{"deployment": "gpu", "url": "http://127.0.0.1:8000"}, {"deployment": "gpu", "url": "http://127.0.0.1:8001"}]`, "twice"},
		{"unknown field", `"server_id"`, `"serverid": "x", "server_id"`, "serverid"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := strings.Replace(valid, c.from, c.to, 1)
			if input == valid {
				t.Fatal("the case changed nothing")
			}
			_, err := config.Parse([]byte(input), read)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}
