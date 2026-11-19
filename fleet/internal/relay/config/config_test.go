package config_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/config"
)

// valid is a relay's whole config: who it is, where it listens, the node, and
// fleet control, which says what it serves. No deployment or server is named
// here.
const valid = `{
  "relay_id": "relay-1",
  "listen": ":7000",
  "tunnel_listen": ":7443",
  "public_url": "http://relay:7000",
  "node_url": "http://node:8935",
  "node_bootstrap_secret_file": "/run/secrets/node_bootstrap",
  "state_dir": "/var/lib/fleet-relay",
  "control_url": "http://fleet-control:8080",
  "control_token_file": "/run/secrets/relay_token"
}`

// files reads from a map, as a relay reads its secret files.
func files(contents map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		data, ok := contents[path]
		if !ok {
			return nil, errors.New("no such file")
		}
		return []byte(data), nil
	}
}

var secrets = map[string]string{"/run/secrets/node_bootstrap": "s3cret\n", "/run/secrets/relay_token": "relay-token\n"}

var secretFile = files(secrets)

func with(extra map[string]string) func(string) ([]byte, error) {
	all := map[string]string{}
	for k, v := range secrets {
		all[k] = v
	}
	for k, v := range extra {
		all[k] = v
	}
	return files(all)
}

func TestParsesAValidConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RelayID != "relay-1" || cfg.BootstrapSecret != "s3cret" || cfg.StateDir != "/var/lib/fleet-relay" ||
		cfg.ControlURL != "http://fleet-control:8080" || cfg.ControlToken != "relay-token" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestRefusesWhatWouldFailLater(t *testing.T) {
	cases := []struct {
		name, from, to, want string
		read                 func(string) ([]byte, error)
	}{
		{"no secret file named", `"node_bootstrap_secret_file": "/run/secrets/node_bootstrap",`, "", "node_bootstrap_secret_file", secretFile},
		{"unreadable secret file", "", "", "/run/secrets/node_bootstrap", files(map[string]string{"/run/secrets/relay_token": "t"})},
		{"empty secret file", "", "", "is empty", with(map[string]string{"/run/secrets/node_bootstrap": " \n"})},
		{"relative state dir", `"/var/lib/fleet-relay"`, `"state"`, "state_dir", secretFile},
		{"bad relay id", `"relay-1"`, `"relay 1"`, "relay_id", secretFile},
		{"relative public URL", `"http://relay:7000"`, `"relay:7000"`, "public_url", secretFile},
		{"no tunnel listener", `"tunnel_listen": ":7443",`, "", "tunnel_listen", secretFile},
		{"relative control URL", `"http://fleet-control:8080"`, `"fleet-control:8080"`, "control_url", secretFile},
		{"unreadable control token", "", "", "/run/secrets/relay_token", files(map[string]string{"/run/secrets/node_bootstrap": "s"})},
		{"a deployment in the file", `"relay_id"`, `"deployments": [], "relay_id"`, "deployments", secretFile},
		{"unknown field", `"relay_id"`, `"relay_name": "x", "relay_id"`, "relay_name", secretFile},
		{"relative node metrics URL", `"relay_id"`, `"node_metrics_url": "node:8936/metrics", "relay_id"`, "node_metrics_url", secretFile},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := valid
			if c.from != "" {
				input = strings.Replace(valid, c.from, c.to, 1)
				if input == valid {
					t.Fatal("the case changed nothing")
				}
			}
			_, err := config.Parse([]byte(input), c.read)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

// tlsFiles is a certificate and key for "relay", as PEM files a relay reads.
func tlsFiles(t *testing.T) map[string]string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "relay"}, DNSNames: []string{"relay"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(key)
	return map[string]string{
		"/etc/fleet/relay.crt":       string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		"/run/secrets/relay_tls_key": string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})),
	}
}

const withQUIC = `"tunnel_listen": ":7443", "quic_listen": ":7443",
  "tls_cert_file": "/etc/fleet/relay.crt", "tls_key_file": "/run/secrets/relay_tls_key",`

func TestServersMayDialOverQUICWithTheRelaysCertificate(t *testing.T) {
	cfg, err := config.Parse([]byte(strings.Replace(valid, `"tunnel_listen": ":7443",`, withQUIC, 1)), with(tlsFiles(t)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QUICListen != ":7443" || cfg.TLS == nil || cfg.TLS.Leaf == nil || cfg.TLS.Leaf.Subject.CommonName != "relay" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestQUICNeedsAUsableCertificate(t *testing.T) {
	quic := strings.Replace(valid, `"tunnel_listen": ":7443",`, withQUIC, 1)
	good := tlsFiles(t)
	broken := tlsFiles(t)
	broken["/run/secrets/relay_tls_key"] = "not a key"
	cases := []struct {
		name, input, want string
		files             map[string]string
	}{
		{"no certificate named", strings.Replace(quic, `"tls_cert_file": "/etc/fleet/relay.crt", `, "", 1), "tls_cert_file", good},
		{"unreadable key", quic, "/run/secrets/relay_tls_key", map[string]string{"/etc/fleet/relay.crt": good["/etc/fleet/relay.crt"]}},
		{"a key that is not one", quic, "tls", broken},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := config.Parse([]byte(c.input), with(c.files))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

func TestTheRelayMayTrustTheNodesPublicAddressByAGivenCertificate(t *testing.T) {
	withCA := strings.Replace(valid, `"node_url": "http://node:8935",`, `"node_url": "http://node:8935", "node_ca_file": "/etc/fleet/node-ca.pem",`, 1)
	good := tlsFiles(t)
	good["/etc/fleet/node-ca.pem"] = good["/etc/fleet/relay.crt"]
	cfg, err := config.Parse([]byte(withCA), with(good))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.NodeCAs == nil {
		t.Fatal("the certificates were not loaded")
	}
	if _, err := config.Parse([]byte(withCA), secretFile); err == nil || !strings.Contains(err.Error(), "/etc/fleet/node-ca.pem") {
		t.Errorf("an unreadable file: want an error naming it, got %v", err)
	}
	bad := tlsFiles(t)
	bad["/etc/fleet/node-ca.pem"] = "not a certificate"
	if _, err := config.Parse([]byte(withCA), with(bad)); err == nil || !strings.Contains(err.Error(), "node_ca_file") {
		t.Errorf("a file with no certificate: want an error mentioning node_ca_file, got %v", err)
	}
}

func TestTheFallbackReachesOnlyTheNodesTLSProxy(t *testing.T) {
	input := strings.Replace(valid, `"node_url": "http://node:8935",`, `"node_url": "http://node:8935", "node_tls_address": "node-public:8443",`, 1)
	cfg, err := config.Parse([]byte(input), secretFile)
	if err != nil || cfg.NodeTLSAddress != "node-public:8443" {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	bad := strings.Replace(valid, `"node_url": "http://node:8935",`, `"node_url": "http://node:8935", "node_tls_address": "https://node-public:8443",`, 1)
	if _, err := config.Parse([]byte(bad), secretFile); err == nil || !strings.Contains(err.Error(), "node_tls_address") {
		t.Fatalf("want an error mentioning node_tls_address, got %v", err)
	}
}

// A relay set beside a node that charges reads what it charged from the
// node's metrics; without node_metrics_url it reconciles nothing.
func TestTheNodesMetricsAreOptional(t *testing.T) {
	cfg, err := config.Parse([]byte(strings.Replace(valid, `"relay_id"`, `"node_metrics_url": "http://node:8936/metrics", "relay_id"`, 1)), secretFile)
	if err != nil || cfg.NodeMetricsURL != "http://node:8936/metrics" {
		t.Fatalf("got %q, %v", cfg.NodeMetricsURL, err)
	}
	if cfg, err := config.Parse([]byte(valid), secretFile); err != nil || cfg.NodeMetricsURL != "" {
		t.Fatalf("without it: %q, %v", cfg.NodeMetricsURL, err)
	}
}

// A relay serves its metrics on a listener of their own, when its config
// names one: the address the node reaches it at never answers /metrics.
func TestTheRelaysOwnMetricsAreServedWhereTheConfigSays(t *testing.T) {
	cfg, err := config.Parse([]byte(strings.Replace(valid, `"relay_id"`, `"metrics_listen": ":9101", "relay_id"`, 1)), secretFile)
	if err != nil || cfg.MetricsListen != ":9101" {
		t.Fatalf("got %q, %v", cfg.MetricsListen, err)
	}
	if cfg, err := config.Parse([]byte(valid), secretFile); err != nil || cfg.MetricsListen != "" {
		t.Fatalf("without it: %q, %v", cfg.MetricsListen, err)
	}
	if _, err := config.Parse([]byte(strings.Replace(valid, `"relay_id"`, `"metrics_listen": "9101", "relay_id"`, 1)), secretFile); err == nil ||
		!strings.Contains(err.Error(), "metrics_listen") {
		t.Fatalf("an address with no port: %v", err)
	}
}

// A relay sends its traces to the collector its config names, and none
// without one.
func TestTheRelaysTracesGoWhereTheConfigSays(t *testing.T) {
	cfg, err := config.Parse([]byte(strings.Replace(valid, `"relay_id"`, `"otlp_endpoint": "http://jaeger:4318", "relay_id"`, 1)), secretFile)
	if err != nil || cfg.OTLPEndpoint != "http://jaeger:4318" {
		t.Fatalf("got %q, %v", cfg.OTLPEndpoint, err)
	}
	if cfg, err := config.Parse([]byte(valid), secretFile); err != nil || cfg.OTLPEndpoint != "" {
		t.Fatalf("without it: %q, %v", cfg.OTLPEndpoint, err)
	}
	if _, err := config.Parse([]byte(strings.Replace(valid, `"relay_id"`, `"otlp_endpoint": "jaeger:4318", "relay_id"`, 1)), secretFile); err == nil ||
		!strings.Contains(err.Error(), "otlp_endpoint") {
		t.Fatalf("what is no address: %v", err)
	}
}
