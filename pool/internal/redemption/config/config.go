// Package config reads the redemption reader's settings.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var nodeID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Config is the redemption reader's settings.
type Config struct {
	// PaymentsDatabase is the node's payments.sqlite, an absolute path. The
	// reader runs as the node's user, since the node keeps the file owner-only.
	PaymentsDatabase string
	// NodeID names the node in what the reader delivers, such as us-east-1.
	NodeID string
	// PoolAPI is the pool service, such as http://pool.internal:8090.
	PoolAPI string
	// PoolToken is the reader's token for the pool, read from the file the
	// config names.
	PoolToken string
	// MetricsListen is where the reader serves its metrics, such as :9103;
	// optional. The reader opens no other listener.
	MetricsListen string
	// PollEvery is how often the reader reads the database: every minute by
	// default.
	PollEvery time.Duration
}

// Parse reads the reader's JSON config, and its token from the file the
// config names, using read. Unknown fields are refused, so a secret is never
// written into the config itself.
func Parse(data []byte, read func(string) ([]byte, error)) (Config, error) {
	var raw struct {
		PaymentsDatabase string `json:"payments_database"`
		NodeID           string `json:"node_id"`
		PoolAPI          string `json:"pool_api"`
		PoolTokenFile    string `json:"pool_token_file"`
		PollEvery        string `json:"poll_every"`
		MetricsListen    string `json:"metrics_listen"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("redemption reader config: %w", err)
	}
	cfg := Config{PaymentsDatabase: raw.PaymentsDatabase, NodeID: raw.NodeID, PoolAPI: raw.PoolAPI, PollEvery: time.Minute,
		MetricsListen: raw.MetricsListen}
	if cfg.MetricsListen != "" && !listenAddress(cfg.MetricsListen) {
		return Config{}, errors.New("redemption reader config: metrics_listen must be an address to serve metrics at, such as :9103")
	}
	if !filepath.IsAbs(cfg.PaymentsDatabase) {
		return Config{}, errors.New("redemption reader config: payments_database must be an absolute path")
	}
	if !nodeID.MatchString(cfg.NodeID) {
		return Config{}, errors.New("redemption reader config: node_id must be lower-case letters, digits, - and _, such as us-east-1")
	}
	api, err := url.Parse(cfg.PoolAPI)
	if err != nil || (api.Scheme != "https" && api.Scheme != "http") || api.Host == "" || strings.Trim(api.Path, "/") != "" {
		return Config{}, errors.New("redemption reader config: pool_api must be the pool service's address, such as http://pool.internal:8090")
	}
	token, err := read(raw.PoolTokenFile)
	if err != nil {
		return Config{}, fmt.Errorf("redemption reader config: pool_token_file: %w", err)
	}
	if cfg.PoolToken = strings.TrimSpace(string(token)); cfg.PoolToken == "" {
		return Config{}, errors.New("redemption reader config: pool_token_file is empty")
	}
	if raw.PollEvery != "" {
		every, err := time.ParseDuration(raw.PollEvery)
		if err != nil || every < time.Second {
			return Config{}, errors.New("redemption reader config: poll_every must be a duration of a second or more, such as 1m")
		}
		cfg.PollEvery = every
	}
	return cfg, nil
}

// listenAddress says s is an address to listen at: a port, with or without
// a host.
func listenAddress(s string) bool {
	_, port, err := net.SplitHostPort(s)
	n, convErr := strconv.Atoi(port)
	return err == nil && convErr == nil && n > 0 && n < 65536
}
