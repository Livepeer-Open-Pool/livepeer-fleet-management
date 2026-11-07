// Package config reads the pool service's settings.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// Config is the pool service's settings.
type Config struct {
	Listen       string // where the pool's API is served, such as 127.0.0.1:8090
	Database     string // the ledger's SQLite file, an absolute path
	ControlAPI   string // fleet control's Control API, such as https://fleet.example.com
	ControlToken string // the operator's API token, read from the file the config names
	// ReaderTokenSHA256 is the SHA-256 of the token the redemption reader
	// presents, read from the file the config names: the pool keeps only it.
	ReaderTokenSHA256 string
	// APITokenSHA256 is the SHA-256 of the operator's token for the pool's
	// API, read from the file the config names.
	APITokenSHA256 string
	// CountsFrom is the first day the pool counts, 00:00 UTC: usage that ended
	// and redemptions that settled before it are not booked.
	CountsFrom time.Time
	PollEvery  time.Duration // how often the ledger reads the usage log: every minute by default
	// Commission is the operator's share of each window's pot, a fraction:
	// 0.15 by default.
	Commission string
	// SettleDelay is how long after its end a window waits to close, for
	// what is still on its way: ten minutes by default.
	SettleDelay time.Duration
}

// Parse reads the pool service's JSON config, and the Control API token from
// the file it names, using read. Unknown fields are refused, so a secret is
// never written into the config itself.
func Parse(data []byte, read func(string) ([]byte, error)) (Config, error) {
	var raw struct {
		Listen           string `json:"listen"`
		ReaderTokenFile  string `json:"reader_token_file"`
		APITokenFile     string `json:"api_token_file"`
		CountsFrom       string `json:"counts_from"`
		Database         string `json:"database"`
		ControlAPI       string `json:"control_api"`
		ControlTokenFile string `json:"control_token_file"`
		PollEvery        string `json:"poll_every"`
		Commission       string `json:"commission"`
		SettleDelay      string `json:"settle_delay"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("pool config: %w", err)
	}
	cfg := Config{Listen: raw.Listen, Database: raw.Database, ControlAPI: raw.ControlAPI, PollEvery: time.Minute,
		Commission: "0.15", SettleDelay: 10 * time.Minute}
	if cfg.Listen == "" {
		return Config{}, errors.New("pool config: listen must name where the pool's API is served, such as 127.0.0.1:8090")
	}
	if !filepath.IsAbs(cfg.Database) {
		return Config{}, errors.New("pool config: database must be an absolute path")
	}
	api, err := url.Parse(cfg.ControlAPI)
	if err != nil || (api.Scheme != "https" && api.Scheme != "http") || api.Host == "" || strings.Trim(api.Path, "/") != "" {
		return Config{}, errors.New("pool config: control_api must be fleet control's address, such as https://fleet.example.com")
	}
	token, err := read(raw.ControlTokenFile)
	if err != nil {
		return Config{}, fmt.Errorf("pool config: control_token_file: %w", err)
	}
	if cfg.ControlToken = strings.TrimSpace(string(token)); cfg.ControlToken == "" {
		return Config{}, errors.New("pool config: control_token_file is empty")
	}
	if cfg.ReaderTokenSHA256, err = tokenSHA256(read, "reader_token_file", raw.ReaderTokenFile); err != nil {
		return Config{}, err
	}
	if cfg.APITokenSHA256, err = tokenSHA256(read, "api_token_file", raw.APITokenFile); err != nil {
		return Config{}, err
	}
	if cfg.CountsFrom, err = time.Parse("2006-01-02", raw.CountsFrom); err != nil {
		return Config{}, errors.New("pool config: counts_from must be the first day the pool counts, such as 2026-11-09")
	}
	if raw.PollEvery != "" {
		every, err := time.ParseDuration(raw.PollEvery)
		if err != nil || every < time.Second {
			return Config{}, errors.New("pool config: poll_every must be a duration of a second or more, such as 1m")
		}
		cfg.PollEvery = every
	}
	if raw.Commission != "" {
		if err := types.CheckCommission(raw.Commission); err != nil {
			return Config{}, fmt.Errorf("pool config: commission must be a fraction such as 0.15: %w", err)
		}
		cfg.Commission = raw.Commission
	}
	if raw.SettleDelay != "" {
		delay, err := time.ParseDuration(raw.SettleDelay)
		if err != nil || delay < 0 {
			return Config{}, errors.New("pool config: settle_delay must be a duration of zero or more, such as 10m")
		}
		cfg.SettleDelay = delay
	}
	return cfg, nil
}

// tokenSHA256 reads the token in the file the field names, and answers only
// its SHA-256: the pool keeps no token itself.
func tokenSHA256(read func(string) ([]byte, error), field, path string) (string, error) {
	token, err := read(path)
	if err != nil {
		return "", fmt.Errorf("pool config: %s: %w", field, err)
	}
	if strings.TrimSpace(string(token)) == "" {
		return "", fmt.Errorf("pool config: %s is empty", field)
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(string(token))))
	return hex.EncodeToString(sum[:]), nil
}
