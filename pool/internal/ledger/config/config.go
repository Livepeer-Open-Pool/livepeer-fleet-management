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
	// CountsFrom is the first day the pool counts, 00:00 UTC: usage that ended
	// and redemptions that settled before it are not booked.
	CountsFrom time.Time
	PollEvery  time.Duration // how often the ledger reads the usage log: every minute by default
}

// Parse reads the pool service's JSON config, and the Control API token from
// the file it names, using read. Unknown fields are refused, so a secret is
// never written into the config itself.
func Parse(data []byte, read func(string) ([]byte, error)) (Config, error) {
	var raw struct {
		Listen           string `json:"listen"`
		ReaderTokenFile  string `json:"reader_token_file"`
		CountsFrom       string `json:"counts_from"`
		Database         string `json:"database"`
		ControlAPI       string `json:"control_api"`
		ControlTokenFile string `json:"control_token_file"`
		PollEvery        string `json:"poll_every"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("pool config: %w", err)
	}
	cfg := Config{Listen: raw.Listen, Database: raw.Database, ControlAPI: raw.ControlAPI, PollEvery: time.Minute}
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
	reader, err := read(raw.ReaderTokenFile)
	if err != nil {
		return Config{}, fmt.Errorf("pool config: reader_token_file: %w", err)
	}
	if strings.TrimSpace(string(reader)) == "" {
		return Config{}, errors.New("pool config: reader_token_file is empty")
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(string(reader))))
	cfg.ReaderTokenSHA256 = hex.EncodeToString(sum[:])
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
	return cfg, nil
}
