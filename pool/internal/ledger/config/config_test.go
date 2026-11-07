package config_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/config"
)

func files(name string) ([]byte, error) {
	if name == "/run/secrets/control_token" {
		return []byte("operator-token\n"), nil
	}
	return nil, errors.New("no such file")
}

func TestReadsTheLedgerAndWhereFleetControlIs(t *testing.T) {
	cfg, err := config.Parse([]byte(`{"database": "/data/pool.sqlite", "control_api": "https://fleet.example.com",
		"control_token_file": "/run/secrets/control_token", "poll_every": "30s"}`), files)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database != "/data/pool.sqlite" || cfg.ControlAPI != "https://fleet.example.com" || cfg.ControlToken != "operator-token" ||
		cfg.PollEvery != 30*time.Second {
		t.Fatalf("got %+v", cfg)
	}
	cfg, err = config.Parse([]byte(`{"database": "/data/pool.sqlite", "control_api": "http://127.0.0.1:8080",
		"control_token_file": "/run/secrets/control_token"}`), files)
	if err != nil || cfg.PollEvery != time.Minute {
		t.Fatalf("every minute by default: got %+v, %v", cfg, err)
	}
}

func TestRefusesWhatItCannotUse(t *testing.T) {
	const ok = `"database": "/data/pool.sqlite", "control_api": "https://fleet.example.com", "control_token_file": "/run/secrets/control_token"`
	for name, doc := range map[string]string{
		"a relative database": `{"database": "pool.sqlite", "control_api": "https://f.example.com", "control_token_file": "/run/secrets/control_token"}`,
		"no control api":      `{"database": "/p.sqlite", "control_token_file": "/run/secrets/control_token"}`,
		"an api with a path":  `{"database": "/p.sqlite", "control_api": "https://f.example.com/v1", "control_token_file": "/run/secrets/control_token"}`,
		"a missing token":     `{"database": "/p.sqlite", "control_api": "https://f.example.com", "control_token_file": "/run/secrets/nothing"}`,
		"too often":           `{` + ok + `, "poll_every": "10ms"}`,
		"an unknown field":    `{` + ok + `, "control_token": "operator-token"}`,
	} {
		if _, err := config.Parse([]byte(doc), files); err == nil || !strings.Contains(err.Error(), "pool config") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
