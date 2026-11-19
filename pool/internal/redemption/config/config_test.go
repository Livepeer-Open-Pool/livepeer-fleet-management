package config_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/config"
)

func files(name string) ([]byte, error) {
	if name == "/run/secrets/reader_token" {
		return []byte("reader-token\n"), nil
	}
	return nil, errors.New("no such file")
}

const base = `"payments_database": "/data/payments.sqlite", "node_id": "us-east-1", "pool_api": "http://pool.internal:8090",
	"pool_token_file": "/run/secrets/reader_token"`

func TestReadsTheDatabaseTheNodeAndThePool(t *testing.T) {
	cfg, err := config.Parse([]byte(`{`+base+`, "poll_every": "30s"}`), files)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PaymentsDatabase != "/data/payments.sqlite" || cfg.NodeID != "us-east-1" || cfg.PoolAPI != "http://pool.internal:8090" ||
		cfg.PoolToken != "reader-token" || cfg.PollEvery != 30*time.Second {
		t.Fatalf("got %+v", cfg)
	}
	cfg, err = config.Parse([]byte(`{`+base+`}`), files)
	if err != nil || cfg.PollEvery != time.Minute {
		t.Fatalf("by default every minute: got %+v, %v", cfg, err)
	}
}

func TestRefusesWhatItCannotUse(t *testing.T) {
	for name, doc := range map[string]string{
		"no database":      `{"node_id": "n", "pool_api": "http://p:1", "pool_token_file": "/run/secrets/reader_token"}`,
		"a relative path":  `{"payments_database": "payments.sqlite", "node_id": "n", "pool_api": "http://p:1", "pool_token_file": "/run/secrets/reader_token"}`,
		"a bad node id":    `{"payments_database": "/p.sqlite", "node_id": "US East", "pool_api": "http://p:1", "pool_token_file": "/run/secrets/reader_token"}`,
		"no pool api":      `{"payments_database": "/p.sqlite", "node_id": "n", "pool_token_file": "/run/secrets/reader_token"}`,
		"a missing token":  `{"payments_database": "/p.sqlite", "node_id": "n", "pool_api": "http://p:1", "pool_token_file": "/run/secrets/none"}`,
		"not a duration":   `{` + base + `, "poll_every": "often"}`,
		"too often":        `{` + base + `, "poll_every": "100ms"}`,
		"an unknown field": `{` + base + `, "pool_token": "reader-token"}`,
	} {
		if _, err := config.Parse([]byte(doc), files); err == nil || !strings.Contains(err.Error(), "redemption reader config") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Metrics are served on a listener of their own, when the config names one.
func TestMetricsAreServedWhereTheConfigSays(t *testing.T) {
	cfg, err := config.Parse([]byte(`{`+base+`, "metrics_listen": ":9102"}`), files)
	if err != nil || cfg.MetricsListen != ":9102" {
		t.Fatalf("got %q, %v", cfg.MetricsListen, err)
	}
	if cfg, err := config.Parse([]byte(`{`+base+`}`), files); err != nil || cfg.MetricsListen != "" {
		t.Fatalf("without it: %q, %v", cfg.MetricsListen, err)
	}
	if _, err := config.Parse([]byte(`{`+base+`, "metrics_listen": "no port"}`), files); err == nil || !strings.Contains(err.Error(), "metrics_listen") {
		t.Fatalf("what is no address: %v", err)
	}
}
