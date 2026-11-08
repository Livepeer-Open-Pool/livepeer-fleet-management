// Package config reads fleet control's settings.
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
	"regexp"
	"strings"
)

// Config is fleet control's settings.
type Config struct {
	Listen           string `json:"listen"`           // where the Control API is served
	Database         string `json:"database"`         // the SQLite file, an absolute path
	APITokenFile     string `json:"api_token_file"`   // holds the operator's API token
	APITokenSHA256   string `json:"-"`                // the token is kept only as its SHA-256
	RelayTokenFile   string `json:"relay_token_file"` // holds the token relays present
	RelayTokenSHA256 string `json:"-"`
	// SigningKeyFile holds the key servers' desired state is signed with,
	// an absolute path; fleet control creates it the first time.
	SigningKeyFile string `json:"signing_key_file"`
	// ConsoleOrigins are the origins the fleet console is served from, such
	// as https://console.example.com, which may call the operator's API from
	// a browser. None by default.
	ConsoleOrigins []string `json:"console_origins"`
	// Agent is how servers' owners start the fleet agent, so each new
	// credential comes with the command that does: the image, and the relay
	// addresses it dials. None by default: credentials then come alone.
	Agent Agent `json:"agent"`
}

// Agent is the image servers' owners run, and the relays it dials.
type Agent struct {
	Image     string `json:"image"`      // such as ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0
	RelayURL  string `json:"relay_url"`  // the relays' public tunnel endpoint, wss://; ws:// only on a private network, as the local stack's
	RelayQUIC string `json:"relay_quic"` // their public QUIC address, host:port; optional
}

// The agent's command is pasted into a shell, so each part it carries is
// held to characters a shell takes as they are.
var (
	agentImage = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]*(:[A-Za-z0-9._-]+)?(@sha256:[0-9a-f]{64})?$`)
	agentRelay = regexp.MustCompile(`^wss?://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~/-]*)?$`)
	agentQUIC  = regexp.MustCompile(`^[A-Za-z0-9.-]+:[0-9]{1,5}$`)
)

// Parse reads fleet control's JSON config, and the operator's API token from
// the file it names, using read. Unknown fields are refused.
func Parse(data []byte, read func(string) ([]byte, error)) (Config, error) {
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("fleet control config: %w", err)
	}
	switch {
	case cfg.Listen == "":
		return Config{}, errors.New("fleet control config: listen is empty; give an address such as :8080")
	case !filepath.IsAbs(cfg.Database):
		return Config{}, fmt.Errorf("fleet control config: database %q must be an absolute path", cfg.Database)
	case !filepath.IsAbs(cfg.SigningKeyFile):
		return Config{}, fmt.Errorf("fleet control config: signing_key_file %q must be an absolute path", cfg.SigningKeyFile)
	}
	for _, o := range cfg.ConsoleOrigins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
			return Config{}, fmt.Errorf("fleet control config: console_origins %q must be an origin, as https://console.example.com", o)
		}
	}
	if cfg.Agent != (Agent{}) {
		switch {
		case !agentImage.MatchString(cfg.Agent.Image):
			return Config{}, fmt.Errorf("fleet control config: agent image %q must be an image reference, as ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0", cfg.Agent.Image)
		case !agentRelay.MatchString(cfg.Agent.RelayURL):
			return Config{}, fmt.Errorf("fleet control config: agent relay_url %q must be the relays' wss:// tunnel address", cfg.Agent.RelayURL)
		case cfg.Agent.RelayQUIC != "" && !agentQUIC.MatchString(cfg.Agent.RelayQUIC):
			return Config{}, fmt.Errorf("fleet control config: agent relay_quic %q must be the relays' QUIC address, as host:443", cfg.Agent.RelayQUIC)
		}
	}
	var err error
	if cfg.APITokenSHA256, err = hashedToken(read, "api_token_file", cfg.APITokenFile); err != nil {
		return Config{}, err
	}
	if cfg.RelayTokenSHA256, err = hashedToken(read, "relay_token_file", cfg.RelayTokenFile); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// hashedToken reads a token from its file and keeps only its SHA-256.
func hashedToken(read func(string) ([]byte, error), field, path string) (string, error) {
	token, err := read(path)
	if err != nil {
		return "", fmt.Errorf("fleet control config: read %s %s: %w", field, path, err)
	}
	trimmed := strings.TrimSpace(string(token))
	if trimmed == "" {
		return "", fmt.Errorf("fleet control config: the token file %s is empty", path)
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:]), nil
}
