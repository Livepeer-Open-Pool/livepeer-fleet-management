// Package config reads the "sign_in" section of the pool service's config:
// the session secret, from the file it names, how long a session lasts, the
// sites and chain a wallet's message may name, and the operator's address.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Config is how the pool signs people in.
type Config struct {
	SessionSecret []byte
	SessionTTL    time.Duration
	Domains       []string // the sites, as host or host:port, a wallet's message may be addressed to
	ChainID       int      // the chain a wallet's message must name
	OperatorEmail string   // where the operator's sign-in code is mailed
}

var (
	host  = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)
	email = regexp.MustCompile(`^[^\s@]{1,64}@[^\s@]{1,190}$`)
)

// Parse reads the section, and the session secret from the file it names,
// using read. Unknown fields are refused, so the secret is never written
// into the config itself.
func Parse(section []byte, read func(string) ([]byte, error)) (Config, error) {
	var raw struct {
		SessionSecretFile string   `json:"session_secret_file"`
		SessionTTL        string   `json:"session_ttl"`
		Domains           []string `json:"domains"`
		ChainID           *int     `json:"chain_id"`
		OperatorEmail     string   `json:"operator_email"`
	}
	if len(bytes.TrimSpace(section)) == 0 {
		return Config{}, errors.New("pool config: sign_in is missing")
	}
	dec := json.NewDecoder(bytes.NewReader(section))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("pool config: sign_in: %w", err)
	}
	cfg := Config{SessionTTL: 12 * time.Hour, ChainID: 42161, Domains: raw.Domains, OperatorEmail: raw.OperatorEmail}
	secret, err := read(raw.SessionSecretFile)
	if err != nil {
		return Config{}, fmt.Errorf("pool config: sign_in: session_secret_file: %w", err)
	}
	if cfg.SessionSecret = bytes.TrimSpace(secret); len(cfg.SessionSecret) < 32 {
		return Config{}, errors.New("pool config: sign_in: session_secret_file must hold at least 32 bytes")
	}
	if raw.SessionTTL != "" {
		if cfg.SessionTTL, err = time.ParseDuration(raw.SessionTTL); err != nil || cfg.SessionTTL <= 0 {
			return Config{}, errors.New("pool config: sign_in: session_ttl must be a duration, such as 12h")
		}
	}
	if len(cfg.Domains) == 0 {
		return Config{}, errors.New("pool config: sign_in: domains must name the sites people sign in on, such as app.open-pool.com")
	}
	for _, d := range cfg.Domains {
		if !host.MatchString(d) {
			return Config{}, fmt.Errorf("pool config: sign_in: domain %q must be a host, such as app.open-pool.com, without a scheme", d)
		}
	}
	if raw.ChainID != nil {
		if cfg.ChainID = *raw.ChainID; cfg.ChainID < 1 {
			return Config{}, errors.New("pool config: sign_in: chain_id must be a chain's id, such as 42161")
		}
	}
	if !email.MatchString(strings.TrimSpace(cfg.OperatorEmail)) {
		return Config{}, errors.New("pool config: sign_in: operator_email must be the operator's email address")
	}
	return cfg, nil
}
