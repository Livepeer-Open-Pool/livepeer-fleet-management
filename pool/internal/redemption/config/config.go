// Package config reads the redemption reader's settings.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// Config is the redemption reader's settings.
type Config struct {
	// PaymentsDatabase is the node's payments.sqlite, an absolute path. The
	// reader runs as the node's user, since the node keeps the file owner-only.
	PaymentsDatabase string
	// PollEvery is how often the reader reads it: every minute by default.
	PollEvery time.Duration
}

// Parse reads the reader's JSON config. Unknown fields are refused.
func Parse(data []byte) (Config, error) {
	var raw struct {
		PaymentsDatabase string `json:"payments_database"`
		PollEvery        string `json:"poll_every"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("redemption reader config: %w", err)
	}
	cfg := Config{PaymentsDatabase: raw.PaymentsDatabase, PollEvery: time.Minute}
	if !filepath.IsAbs(cfg.PaymentsDatabase) {
		return Config{}, errors.New("redemption reader config: payments_database must be an absolute path")
	}
	if raw.PollEvery != "" {
		every, err := time.ParseDuration(raw.PollEvery)
		if err != nil {
			return Config{}, fmt.Errorf("redemption reader config: poll_every: %w", err)
		}
		if every < time.Second {
			return Config{}, errors.New("redemption reader config: poll_every must be a second or more")
		}
		cfg.PollEvery = every
	}
	return cfg, nil
}
