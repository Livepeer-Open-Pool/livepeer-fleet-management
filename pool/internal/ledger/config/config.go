// Package config reads the pool service's settings.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config is the pool service's settings.
type Config struct {
	Listen string // where the pool's API is served, such as 127.0.0.1:8090
	// MetricsListen is where the pool serves its metrics, such as :9102;
	// optional. It is a listener of its own: the pool's API is public, and
	// never answers /metrics.
	MetricsListen string
	// OTLPEndpoint is the collector the pool sends its traces to, over
	// OTLP/HTTP, such as http://jaeger:4318; optional.
	OTLPEndpoint string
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
	// SettleDelay is how long after its end a window waits to close, for
	// what is still on its way: ten minutes by default.
	SettleDelay time.Duration
	// ClockOffset moves the pool's clock ahead of the real one, so a test
	// stack can close a week without waiting for it: zero by default. The
	// clock provider refuses it on any chain but a local test chain.
	ClockOffset time.Duration
}

// Parse reads the pool service's JSON config, and the Control API token from
// the file it names, using read. Unknown fields are refused, so a secret is
// never written into the config itself.
func Parse(data []byte, read func(string) ([]byte, error)) (Config, error) {
	var raw struct {
		Listen           string `json:"listen"`
		MetricsListen    string `json:"metrics_listen"`
		OTLPEndpoint     string `json:"otlp_endpoint"`
		ReaderTokenFile  string `json:"reader_token_file"`
		APITokenFile     string `json:"api_token_file"`
		CountsFrom       string `json:"counts_from"`
		Database         string `json:"database"`
		ControlAPI       string `json:"control_api"`
		ControlTokenFile string `json:"control_token_file"`
		PollEvery        string `json:"poll_every"`
		SettleDelay      string `json:"settle_delay"`
		ClockOffset      string `json:"clock_offset"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("pool config: %w", err)
	}
	cfg := Config{Listen: raw.Listen, MetricsListen: raw.MetricsListen, Database: raw.Database, ControlAPI: raw.ControlAPI,
		PollEvery: time.Minute, SettleDelay: 10 * time.Minute}
	if cfg.OTLPEndpoint = raw.OTLPEndpoint; cfg.OTLPEndpoint != "" {
		if u, err := url.Parse(cfg.OTLPEndpoint); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return Config{}, errors.New("pool config: otlp_endpoint must be a collector's address, such as http://jaeger:4318")
		}
	}
	if cfg.MetricsListen != "" && !listenAddress(cfg.MetricsListen) {
		return Config{}, errors.New("pool config: metrics_listen must be an address to serve metrics at, such as :9102")
	}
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
	if raw.SettleDelay != "" {
		delay, err := time.ParseDuration(raw.SettleDelay)
		if err != nil || delay < 0 {
			return Config{}, errors.New("pool config: settle_delay must be a duration of zero or more, such as 10m")
		}
		cfg.SettleDelay = delay
	}
	if raw.ClockOffset != "" {
		offset, err := time.ParseDuration(raw.ClockOffset)
		if err != nil || offset < 0 {
			return Config{}, errors.New("pool config: clock_offset must be a duration of zero or more, such as 168h")
		}
		cfg.ClockOffset = offset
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

// listenAddress says s is an address to listen at: a port, with or without
// a host.
func listenAddress(s string) bool {
	_, port, err := net.SplitHostPort(s)
	n, convErr := strconv.Atoi(port)
	return err == nil && convErr == nil && n > 0 && n < 65536
}
