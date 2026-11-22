// Package config reads fleet control's settings.
package config

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// Config is fleet control's settings.
type Config struct {
	Listen string `json:"listen"` // where the Control API is served
	// MetricsListen is where fleet control serves its metrics, such as
	// :9100; optional. It is a listener of its own, so the Control API's
	// address never answers /metrics.
	MetricsListen string `json:"metrics_listen"`
	// OTLPEndpoint is the collector fleet control sends its traces to, over
	// OTLP/HTTP, such as http://jaeger:4318; optional.
	OTLPEndpoint     string `json:"otlp_endpoint"`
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
	// NodeAddress is the node's public address, host:port, where live apps
	// make their sessions' channels: RunnerServiceURL's. Every server's
	// signed state names it, and an agent whose server cannot reach it
	// answers for its name on its apps' networks and carries what they send
	// there through its tunnel. Empty, no agent does.
	NodeAddress string `json:"node_address"`
	// Agent is how servers' owners start the fleet agent, so each new
	// credential comes with the command that does: the image, and the relay
	// addresses it dials. None by default: credentials then come alone.
	Agent Agent `json:"agent"`
}

// Agent is the image servers' owners run, and the relays it dials.
type Agent struct {
	Image     string `json:"image"`      // such as registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0
	RelayURL  string `json:"relay_url"`  // the relays' public tunnel endpoint, wss://; ws:// only on a private network, as the local stack's
	RelayQUIC string `json:"relay_quic"` // their public QUIC address, host:port; optional
	// RelayCAFile holds the certificates, PEM, that agents trust the relays'
	// QUIC by, for relays whose certificate no public authority signed;
	// optional, and only with relay_quic.
	RelayCAFile string `json:"relay_ca_file"`
	RelayCA     string `json:"-"` // read from RelayCAFile: each certificate's DER in base64, separated by commas
}

// The agent's command is pasted into a shell, so each part it carries is
// held to characters a shell takes as they are.
var (
	// An image reference: a registry that may have a port, the repository,
	// a tag, and a digest, as the release's images.env names the agent's.
	agentImage = regexp.MustCompile(`^([a-z0-9][a-z0-9.-]*(:[0-9]+)?/)?[a-z0-9][a-z0-9._/-]*(:[A-Za-z0-9._-]+)?(@sha256:[0-9a-f]{64})?$`)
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
	case cfg.OTLPEndpoint != "" && !collector(cfg.OTLPEndpoint):
		return Config{}, fmt.Errorf("fleet control config: otlp_endpoint %q must be a collector's absolute http or https URL, such as http://jaeger:4318", cfg.OTLPEndpoint)
	case cfg.MetricsListen != "" && !listenAddress(cfg.MetricsListen):
		return Config{}, fmt.Errorf("fleet control config: metrics_listen %q must be an address to serve metrics at, such as :9100", cfg.MetricsListen)
	}
	for _, o := range cfg.ConsoleOrigins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
			return Config{}, fmt.Errorf("fleet control config: console_origins %q must be an origin, as https://console.example.com", o)
		}
	}
	if cfg.NodeAddress != "" {
		if _, _, err := desired.SplitNodeAddress(cfg.NodeAddress); err != nil {
			return Config{}, fmt.Errorf("fleet control config: node_address: %w", err)
		}
	}
	if cfg.Agent != (Agent{}) {
		switch {
		case !agentImage.MatchString(cfg.Agent.Image):
			return Config{}, fmt.Errorf("fleet control config: agent image %q must be an image reference, as registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0", cfg.Agent.Image)
		case !agentRelay.MatchString(cfg.Agent.RelayURL):
			return Config{}, fmt.Errorf("fleet control config: agent relay_url %q must be the relays' wss:// tunnel address", cfg.Agent.RelayURL)
		case cfg.Agent.RelayQUIC != "" && !agentQUIC.MatchString(cfg.Agent.RelayQUIC):
			return Config{}, fmt.Errorf("fleet control config: agent relay_quic %q must be the relays' QUIC address, as host:443", cfg.Agent.RelayQUIC)
		case cfg.Agent.RelayCAFile != "" && cfg.Agent.RelayQUIC == "":
			return Config{}, errors.New("fleet control config: agent relay_ca_file names certificates for the relays' QUIC, but relay_quic is empty")
		}
	}
	var err error
	if cfg.Agent.RelayCAFile != "" {
		if cfg.Agent.RelayCA, err = relayCertificates(read, cfg.Agent.RelayCAFile); err != nil {
			return Config{}, err
		}
	}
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

// relayCertificates reads the PEM certificates at path as the agent's command
// carries them: each one's DER in base64, separated by commas, characters a
// shell takes as they are.
func relayCertificates(read func(string) ([]byte, error), path string) (string, error) {
	data, err := read(path)
	if err != nil {
		return "", fmt.Errorf("fleet control config: read agent relay_ca_file %s: %w", path, err)
	}
	var certs []string
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		if block.Type != "CERTIFICATE" {
			continue
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			return "", fmt.Errorf("fleet control config: agent relay_ca_file %s: %w", path, err)
		}
		certs = append(certs, base64.StdEncoding.EncodeToString(block.Bytes))
	}
	if len(certs) == 0 {
		return "", fmt.Errorf("fleet control config: agent relay_ca_file %s holds no PEM certificate", path)
	}
	return strings.Join(certs, ","), nil
}

// listenAddress says s is an address to listen at: a port, with or without
// a host.
func listenAddress(s string) bool {
	_, port, err := net.SplitHostPort(s)
	n, convErr := strconv.Atoi(port)
	return err == nil && convErr == nil && n > 0 && n < 65536
}

// collector says s is a collector's address: an absolute http or https URL.
func collector(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
