package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/config"
)

func TestReadsTheDatabaseAndHowOftenToRead(t *testing.T) {
	cfg, err := config.Parse([]byte(`{"payments_database": "/data/payments.sqlite", "poll_every": "30s"}`))
	if err != nil || cfg.PaymentsDatabase != "/data/payments.sqlite" || cfg.PollEvery != 30*time.Second {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	cfg, err = config.Parse([]byte(`{"payments_database": "/data/payments.sqlite"}`))
	if err != nil || cfg.PollEvery != time.Minute {
		t.Fatalf("by default every minute: got %+v, %v", cfg, err)
	}
}

func TestRefusesWhatItCannotUse(t *testing.T) {
	for name, doc := range map[string]string{
		"no database":      `{}`,
		"a relative path":  `{"payments_database": "payments.sqlite"}`,
		"not a duration":   `{"payments_database": "/p.sqlite", "poll_every": "often"}`,
		"too often":        `{"payments_database": "/p.sqlite", "poll_every": "100ms"}`,
		"an unknown field": `{"payments_database": "/p.sqlite", "pool_every": "1m"}`,
	} {
		if _, err := config.Parse([]byte(doc)); err == nil || !strings.Contains(err.Error(), "redemption reader config") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
