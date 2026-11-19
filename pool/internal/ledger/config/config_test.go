package config_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/config"
)

func files(name string) ([]byte, error) {
	switch name {
	case "/run/secrets/control_token":
		return []byte("operator-token\n"), nil
	case "/run/secrets/reader_token":
		return []byte("reader-token\n"), nil
	case "/run/secrets/api_token":
		return []byte("operator-pool-token\n"), nil
	}
	return nil, errors.New("no such file")
}

const base = `"listen": "127.0.0.1:8090", "database": "/data/pool.sqlite", "control_api": "https://fleet.example.com",
	"control_token_file": "/run/secrets/control_token", "reader_token_file": "/run/secrets/reader_token", "api_token_file": "/run/secrets/api_token", "counts_from": "2026-11-09"`

func TestReadsTheLedgerFleetControlTheReaderAndTheFirstDay(t *testing.T) {
	cfg, err := config.Parse([]byte(`{`+base+`, "poll_every": "30s"}`), files)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("reader-token"))
	operator := sha256.Sum256([]byte("operator-pool-token"))
	if cfg.APITokenSHA256 != hex.EncodeToString(operator[:]) {
		t.Fatalf("the operator's token: got %+v", cfg)
	}
	if cfg.Listen != "127.0.0.1:8090" || cfg.Database != "/data/pool.sqlite" || cfg.ControlAPI != "https://fleet.example.com" ||
		cfg.ControlToken != "operator-token" || cfg.ReaderTokenSHA256 != hex.EncodeToString(sum[:]) ||
		!cfg.CountsFrom.Equal(time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)) || cfg.PollEvery != 30*time.Second {
		t.Fatalf("got %+v", cfg)
	}
	cfg, err = config.Parse([]byte(`{`+base+`}`), files)
	if err != nil || cfg.PollEvery != time.Minute || cfg.SettleDelay != 10*time.Minute {
		t.Fatalf("every minute and ten minutes by default: got %+v, %v", cfg, err)
	}
	cfg, err = config.Parse([]byte(`{`+base+`, "settle_delay": "1h"}`), files)
	if err != nil || cfg.SettleDelay != time.Hour {
		t.Fatalf("got %+v, %v", cfg, err)
	}
}

func TestRefusesWhatItCannotUse(t *testing.T) {
	without := func(field string) string {
		var kept []string
		for _, f := range strings.Split(base, ", ") {
			if !strings.Contains(f, `"`+field+`"`) {
				kept = append(kept, f)
			}
		}
		return `{` + strings.Join(kept, ", ") + `}`
	}
	swap := func(field, value string) string {
		return strings.Replace(without(field), `{`, `{"`+field+`": `+value+`, `, 1)
	}
	for name, doc := range map[string]string{
		"no listen":            without("listen"),
		"a relative database":  swap("database", `"pool.sqlite"`),
		"an api with a path":   swap("control_api", `"https://f.example.com/v1"`),
		"a missing token":      swap("control_token_file", `"/run/secrets/nothing"`),
		"no reader token":      without("reader_token_file"),
		"no operator token":    without("api_token_file"),
		"no first day":         without("counts_from"),
		"a first day and time": swap("counts_from", `"2026-11-09T10:00:00Z"`),
		"too often":            `{` + base + `, "poll_every": "10ms"}`,
		"a commission, which the settings section gives": `{` + base + `, "commission": "0.2"}`,
		"a negative delay": `{` + base + `, "settle_delay": "-1m"}`,
		"an unknown field": `{` + base + `, "reader_token": "reader-token"}`,
	} {
		if _, err := config.Parse([]byte(doc), files); err == nil || !strings.Contains(err.Error(), "pool config") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// A test stack moves the pool's clock ahead, so a week closes without
// waiting for it; the clock provider decides where that is allowed.
func TestReadsAClockOffset(t *testing.T) {
	cfg, err := config.Parse([]byte(`{`+base+`}`), files)
	if err != nil || cfg.ClockOffset != 0 {
		t.Fatalf("no offset by default: got %+v, %v", cfg, err)
	}
	cfg, err = config.Parse([]byte(`{`+base+`, "clock_offset": "168h"}`), files)
	if err != nil || cfg.ClockOffset != 168*time.Hour {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	for name, offset := range map[string]string{"negative": `"-1h"`, "not a duration": `"a week"`} {
		if _, err := config.Parse([]byte(`{`+base+`, "clock_offset": `+offset+`}`), files); err == nil ||
			!strings.Contains(err.Error(), "clock_offset") {
			t.Errorf("a %s offset: got %v", name, err)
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

// The pool sends its traces to the collector its config names, and none
// without one.
func TestTracesGoWhereTheConfigSays(t *testing.T) {
	cfg, err := config.Parse([]byte(`{`+base+`, "otlp_endpoint": "http://jaeger:4318"}`), files)
	if err != nil || cfg.OTLPEndpoint != "http://jaeger:4318" {
		t.Fatalf("got %q, %v", cfg.OTLPEndpoint, err)
	}
	if cfg, err := config.Parse([]byte(`{`+base+`}`), files); err != nil || cfg.OTLPEndpoint != "" {
		t.Fatalf("without it: %q, %v", cfg.OTLPEndpoint, err)
	}
	if _, err := config.Parse([]byte(`{`+base+`, "otlp_endpoint": "jaeger:4318"}`), files); err == nil || !strings.Contains(err.Error(), "otlp_endpoint") {
		t.Fatalf("what is no address: %v", err)
	}
}
