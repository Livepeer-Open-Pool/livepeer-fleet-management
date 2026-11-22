// Package config reads a fleet agent's settings.
package config

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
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

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// Config is a fleet agent's settings. The apps it serves come from the
// desired state fleet control signs; the config can name apps too, for a
// server whose operator starts them.
type Config struct {
	ServerID           string `json:"server_id"`            // for its logs; the relay knows the server by its credential
	RelayURL           string `json:"relay_url"`            // the relay's tunnel endpoint, ws:// or wss://
	CredentialFile     string `json:"credential_file"`      // holds the server's credential
	RelayQUIC          string `json:"relay_quic"`           // the relay's QUIC address, host:port; tried before relay_url
	RelayCAFile        string `json:"relay_ca_file"`        // certificates to trust the relay by; the system's when empty
	NodeFallbackListen string `json:"node_fallback_listen"` // where, on the server's own network, the node's hostname leads when it cannot reach the node
	// MetricsListen is where the agent serves its metrics, such as :9104, for
	// whoever runs the server to scrape; optional, and none by default. The
	// agent opens no other listener of its own.
	MetricsListen string `json:"metrics_listen"`
	// OTLPEndpoint is the collector the agent sends its traces to, over
	// OTLP/HTTP; optional, and none by default: a member's machine sends
	// nothing anywhere unless whoever runs it says so.
	OTLPEndpoint    string `json:"otlp_endpoint"`
	OperatorKeyFile string `json:"operator_key_file"` // holds fleet control's public key, which desired state is signed with
	StateDir        string `json:"state_dir"`         // where the agent keeps the last desired state it accepted
	// ComposeProject, when set, is the Docker Compose project the agent runs
	// its desired state in; without it, the agent keeps the state but runs
	// only the apps its config names.
	ComposeProject string            `json:"compose_project"`
	AgentContainer string            `json:"agent_container"` // the agent's own container, which joins its apps' networks
	RelayCAs       *x509.CertPool    `json:"-"`
	OperatorKey    ed25519.PublicKey `json:"-"`
	Apps           []types.App       `json:"apps"`
	Credential     string            `json:"-"` // read from CredentialFile; never in the config itself
	// QUICRetry is how often an agent that fell back to TCP tries QUIC
	// again, while nothing runs on its tunnel, as a duration such as "10m";
	// QUICRetryEvery is it parsed, DefaultQUICRetryEvery when it is empty.
	QUICRetry      string        `json:"quic_retry_every"`
	QUICRetryEvery time.Duration `json:"-"`
}

// DefaultQUICRetryEvery is how often an agent on TCP tries QUIC again when
// its settings do not say.
const DefaultQUICRetryEvery = 10 * time.Minute

// retryEvery parses QUICRetry into QUICRetryEvery.
func (c *Config) retryEvery() error {
	if c.QUICRetry == "" {
		c.QUICRetryEvery = DefaultQUICRetryEvery
		return nil
	}
	d, err := time.ParseDuration(c.QUICRetry)
	if err != nil || d <= 0 {
		return fmt.Errorf("quic_retry_every %q must be a duration longer than none, such as 10m", c.QUICRetry)
	}
	c.QUICRetryEvery = d
	return nil
}

var composeProject = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Parse reads an agent's JSON config, and its credential from the file the
// config names, using read. Unknown fields are refused.
func Parse(data []byte, read func(path string) ([]byte, error)) (Config, error) {
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("agent config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("agent config: %w", err)
	}
	if err := cfg.retryEvery(); err != nil {
		return Config{}, fmt.Errorf("agent config: %w", err)
	}
	if cfg.CredentialFile == "" {
		return Config{}, errors.New("agent config: credential_file is empty; name the file holding this server's credential")
	}
	secret, err := read(cfg.CredentialFile)
	if err != nil {
		return Config{}, fmt.Errorf("agent config: read the credential file %s: %w", cfg.CredentialFile, err)
	}
	if cfg.Credential = strings.TrimSpace(string(secret)); cfg.Credential == "" {
		return Config{}, fmt.Errorf("agent config: the credential file %s is empty", cfg.CredentialFile)
	}
	key, err := read(cfg.OperatorKeyFile)
	if err != nil {
		return Config{}, fmt.Errorf("agent config: read operator_key_file %s: %w", cfg.OperatorKeyFile, err)
	}
	if cfg.OperatorKey, err = desired.ParsePublicKey(string(key)); err != nil {
		return Config{}, fmt.Errorf("agent config: operator_key_file %s: %w", cfg.OperatorKeyFile, err)
	}
	if cfg.RelayCAFile != "" {
		pem, err := read(cfg.RelayCAFile)
		if err != nil {
			return Config{}, fmt.Errorf("agent config: read relay_ca_file %s: %w", cfg.RelayCAFile, err)
		}
		cfg.RelayCAs = x509.NewCertPool()
		if !cfg.RelayCAs.AppendCertsFromPEM(pem) {
			return Config{}, fmt.Errorf("agent config: relay_ca_file %s holds no PEM certificate", cfg.RelayCAFile)
		}
	}
	return cfg, nil
}

func (c Config) validate() error {
	u, err := url.Parse(c.RelayURL)
	switch {
	case err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "":
		return fmt.Errorf("relay_url %q must be the relay's ws:// or wss:// tunnel address", c.RelayURL)
	case !filepath.IsAbs(c.StateDir):
		return fmt.Errorf("state_dir %q must be an absolute path", c.StateDir)
	case c.ComposeProject == "" && len(c.Apps) == 0:
		return errors.New("give at least one app, or a compose_project to run the desired state in")
	case c.ComposeProject != "" && !composeProject.MatchString(c.ComposeProject):
		return fmt.Errorf("compose_project %q must be lower-case letters, digits, '-' or '_'", c.ComposeProject)
	case c.ComposeProject != "" && c.AgentContainer == "":
		return errors.New("agent_container is empty; name the agent's own container, which joins its apps' networks")
	case c.RelayQUIC != "" && !hostPort(c.RelayQUIC):
		return fmt.Errorf("relay_quic %q must be the relay's QUIC address as host:port", c.RelayQUIC)
	case c.OTLPEndpoint != "" && !collector(c.OTLPEndpoint):
		return fmt.Errorf("otlp_endpoint %q must be a collector's absolute http or https URL, such as http://collector.example:4318", c.OTLPEndpoint)
	case c.MetricsListen != "" && !listenAddr(c.MetricsListen):
		return fmt.Errorf("metrics_listen %q must be an address to listen on, such as :9104", c.MetricsListen)
	case c.NodeFallbackListen != "" && !listenAddr(c.NodeFallbackListen):
		return fmt.Errorf("node_fallback_listen %q must be an address to listen on, such as :8443", c.NodeFallbackListen)
	}
	seen := map[string]bool{}
	for _, a := range c.Apps {
		if err := a.Validate(); err != nil {
			return err
		}
		if seen[a.Deployment] {
			return fmt.Errorf("deployment %s is served twice", a.Deployment)
		}
		seen[a.Deployment] = true
	}
	return nil
}

func hostPort(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	n, perr := strconv.Atoi(port)
	return err == nil && host != "" && !strings.ContainsAny(host, "/:") && perr == nil && n > 0 && n < 65536
}

// listenAddr reports whether addr is [host]:port.
func listenAddr(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	n, perr := strconv.Atoi(port)
	return err == nil && !strings.ContainsAny(host, "/") && perr == nil && n > 0 && n < 65536
}

// FromEnv reads an agent's settings from its environment, as the command
// fleet control gives a server's owner starts it: FLEET_RELAY_URL,
// FLEET_RELAY_QUIC (optional), FLEET_RELAY_CA (optional: the certificates to
// trust the relay's QUIC by, each one's DER in base64, separated by commas;
// the system's roots without it), FLEET_CREDENTIAL, FLEET_OPERATOR_KEY and
// FLEET_SERVER_ID. It runs fleet control's desired state in the Compose
// project FLEET_COMPOSE_PROJECT ("fleet"), joining its apps' networks as
// FLEET_AGENT_CONTAINER ("fleet-agent"), and keeps it in FLEET_STATE_DIR
// ("/var/lib/fleet-agent"). On TCP, it tries QUIC again every
// FLEET_QUIC_RETRY_EVERY ("10m").
func FromEnv(getenv func(string) string) (Config, error) {
	or := func(name, fallback string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return fallback
	}
	cfg := Config{ServerID: or("FLEET_SERVER_ID", ""), RelayURL: or("FLEET_RELAY_URL", ""), RelayQUIC: or("FLEET_RELAY_QUIC", ""),
		StateDir: or("FLEET_STATE_DIR", "/var/lib/fleet-agent"), ComposeProject: or("FLEET_COMPOSE_PROJECT", "fleet"),
		AgentContainer: or("FLEET_AGENT_CONTAINER", "fleet-agent"), NodeFallbackListen: or("FLEET_NODE_FALLBACK_LISTEN", ""),
		MetricsListen: or("FLEET_METRICS_LISTEN", ""), OTLPEndpoint: or("FLEET_OTLP_ENDPOINT", ""),
		Credential: or("FLEET_CREDENTIAL", ""), QUICRetry: or("FLEET_QUIC_RETRY_EVERY", "")}
	if cfg.RelayURL == "" {
		return Config{}, errors.New("agent environment: FLEET_RELAY_URL is empty; give the relay's wss:// tunnel address")
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("agent environment: %w", err)
	}
	if err := cfg.retryEvery(); err != nil {
		return Config{}, fmt.Errorf("agent environment: %w", err)
	}
	if cfg.Credential == "" {
		return Config{}, errors.New("agent environment: FLEET_CREDENTIAL is empty; give this server's credential")
	}
	key := or("FLEET_OPERATOR_KEY", "")
	if key == "" {
		return Config{}, errors.New("agent environment: FLEET_OPERATOR_KEY is empty; give fleet control's public key")
	}
	var err error
	if cfg.OperatorKey, err = desired.ParsePublicKey(key); err != nil {
		return Config{}, fmt.Errorf("agent environment: FLEET_OPERATOR_KEY: %w", err)
	}
	if ca := or("FLEET_RELAY_CA", ""); ca != "" {
		if cfg.RelayCAs, err = certificates(ca); err != nil {
			return Config{}, fmt.Errorf("agent environment: FLEET_RELAY_CA: %w", err)
		}
	}
	return cfg, nil
}

// certificates reads certificates as the agent's command carries them: each
// one's DER in base64, separated by commas.
func certificates(list string) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	for i, part := range strings.Split(list, ",") {
		der, err := base64.StdEncoding.DecodeString(part)
		if err != nil || len(der) == 0 {
			return nil, fmt.Errorf("certificate %d is not base64 DER", i+1)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("certificate %d: %w", i+1, err)
		}
		pool.AddCert(cert)
	}
	return pool, nil
}

// collector says s is a collector's address: an absolute http or https URL.
func collector(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
