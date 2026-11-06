// Package config reads a relay's settings.
package config

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Config is a relay's settings.
type Config struct {
	RelayID         string             `json:"relay_id"`
	Listen          string             `json:"listen"`        // where the node reaches the runner endpoint
	TunnelListen    string             `json:"tunnel_listen"` // where servers' agents dial in; required with servers
	QUICListen      string             `json:"quic_listen"`   // the UDP address for tunnels over QUIC; optional
	TLSCertFile     string             `json:"tls_cert_file"` // the relay's certificate, required with quic_listen
	TLSKeyFile      string             `json:"tls_key_file"`  // its private key, a secret
	TLS             *tls.Certificate   `json:"-"`             // read from the two files
	PublicURL       string             `json:"public_url"`    // where the node reaches this relay
	NodeURL         string             `json:"node_url"`
	NodeCAFile      string             `json:"node_ca_file"` // certificates to trust the node's public address by; the system's when empty
	NodeCAs         *x509.CertPool     `json:"-"`
	NodeTLSAddress  string             `json:"node_tls_address"`           // the node's TLS proxy, host:port: the one place servers' fallback connections go
	SecretFile      string             `json:"node_bootstrap_secret_file"` // holds the node's bootstrap secret
	StateDir        string             `json:"state_dir"`                  // what the relay keeps across restarts
	Version         string             `json:"version"`
	Deployments     []types.Deployment `json:"deployments"`
	Servers         []types.Server     `json:"servers"`
	BootstrapSecret string             `json:"-"` // read from SecretFile; never in the config itself
}

var relayID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Parse reads a relay's JSON config, and the node's bootstrap secret from the
// file it names, using read. Unknown fields are refused, so a typo is not
// silently ignored.
func Parse(data []byte, read func(path string) ([]byte, error)) (Config, error) {
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("relay config: %w", err)
	}
	if cfg.SecretFile == "" {
		return Config{}, errors.New("relay config: node_bootstrap_secret_file is empty; name the file holding the node's bootstrap secret")
	}
	secret, err := read(cfg.SecretFile)
	if err != nil {
		return Config{}, fmt.Errorf("relay config: read the secret file %s (node_bootstrap_secret_file): %w", cfg.SecretFile, err)
	}
	if cfg.BootstrapSecret = strings.TrimSpace(string(secret)); cfg.BootstrapSecret == "" {
		return Config{}, fmt.Errorf("relay config: the secret file %s is empty", cfg.SecretFile)
	}
	if cfg.NodeCAFile != "" {
		pem, err := read(cfg.NodeCAFile)
		if err != nil {
			return Config{}, fmt.Errorf("relay config: read node_ca_file %s: %w", cfg.NodeCAFile, err)
		}
		cfg.NodeCAs = x509.NewCertPool()
		if !cfg.NodeCAs.AppendCertsFromPEM(pem) {
			return Config{}, fmt.Errorf("relay config: node_ca_file %s holds no PEM certificate", cfg.NodeCAFile)
		}
	}
	if cfg.QUICListen != "" {
		if cfg.TLS, err = loadTLS(cfg.TLSCertFile, cfg.TLSKeyFile, read); err != nil {
			return Config{}, fmt.Errorf("relay config: %w", err)
		}
	}
	if cfg.Version == "" {
		cfg.Version = "fleet-relay/dev"
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("relay config: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	switch {
	case !relayID.MatchString(c.RelayID):
		return fmt.Errorf("relay_id %q must be lower-case letters, digits, '-' or '_'", c.RelayID)
	case c.Listen == "":
		return errors.New("listen is empty; give an address such as :7000")
	case !types.AbsoluteHTTP(c.PublicURL):
		return fmt.Errorf("public_url %q must be an absolute http or https URL the node can reach", c.PublicURL)
	case !types.AbsoluteHTTP(c.NodeURL):
		return fmt.Errorf("node_url %q must be an absolute http or https URL", c.NodeURL)
	case c.NodeTLSAddress != "" && !hostPort(c.NodeTLSAddress):
		return fmt.Errorf("node_tls_address %q must be the node's TLS proxy as host:port", c.NodeTLSAddress)
	case !filepath.IsAbs(c.StateDir):
		return fmt.Errorf("state_dir %q must be an absolute path to a directory only the relay can write", c.StateDir)
	case len(c.Deployments) == 0:
		return errors.New("give at least one deployment")
	}
	served := map[string]bool{} // deployment id → whether something serves it
	for _, d := range c.Deployments {
		if err := d.Validate(); err != nil {
			return err
		}
		if _, dup := served[d.ID]; dup {
			return fmt.Errorf("deployment id %s is used twice", d.ID)
		}
		served[d.ID] = false
	}
	if len(c.Servers) > 0 && c.TunnelListen == "" {
		return errors.New("tunnel_listen is empty; servers need an address to dial, such as :7443")
	}
	ids, hashes := map[string]bool{}, map[string]bool{}
	for _, s := range c.Servers {
		if err := s.Validate(); err != nil {
			return err
		}
		if ids[s.ID] {
			return fmt.Errorf("server id %s is used twice", s.ID)
		}
		if hashes[s.CredentialSHA256] {
			return fmt.Errorf("server %s shares its credential with another server; give each server its own", s.ID)
		}
		ids[s.ID], hashes[s.CredentialSHA256] = true, true
		for _, d := range s.Deployments {
			if _, ok := served[d]; !ok {
				return fmt.Errorf("server %s serves deployment %s, which this relay does not have", s.ID, d)
			}
			served[d] = true
		}
	}
	for _, d := range c.Deployments {
		if !served[d.ID] {
			return fmt.Errorf("no server serves deployment %s; list it in a server's deployments", d.ID)
		}
	}
	return nil
}

// loadTLS reads the relay's certificate and key, which QUIC requires.
func loadTLS(certFile, keyFile string, read func(string) ([]byte, error)) (*tls.Certificate, error) {
	if certFile == "" || keyFile == "" {
		return nil, errors.New("quic_listen needs tls_cert_file and tls_key_file: QUIC always runs TLS")
	}
	certPEM, err := read(certFile)
	if err != nil {
		return nil, fmt.Errorf("read tls_cert_file %s: %w", certFile, err)
	}
	keyPEM, err := read(keyFile)
	if err != nil {
		return nil, fmt.Errorf("read tls_key_file %s: %w", keyFile, err)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("the certificate in tls_cert_file and the key in tls_key_file do not load: %w", err)
	}
	return &cert, nil
}

// hostPort reports whether addr is host:port with a host.
func hostPort(addr string) bool {
	host, port, err := net.SplitHostPort(addr)
	n, perr := strconv.Atoi(port)
	return err == nil && host != "" && !strings.ContainsAny(host, "/:") && perr == nil && n > 0 && n < 65536
}
