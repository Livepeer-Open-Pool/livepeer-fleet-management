package config_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/config"
)

const valid = `{"listen": ":8080", "database": "/var/lib/fleet-control/fleet.db", "api_token_file": "/run/secrets/api_token",
  "relay_token_file": "/run/secrets/relay_token", "signing_key_file": "/var/lib/fleet-control/signing.key"}`

func read(path string) ([]byte, error) {
	switch path {
	case "/run/secrets/api_token":
		return []byte("operator-token\n"), nil
	case "/run/secrets/relay_token":
		return []byte("relay-token\n"), nil
	}
	return nil, errors.New("no such file")
}

func TestParsesAValidConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), read)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != ":8080" || cfg.Database != "/var/lib/fleet-control/fleet.db" || len(cfg.APITokenSHA256) != 64 ||
		cfg.SigningKeyFile != "/var/lib/fleet-control/signing.key" ||
		len(cfg.RelayTokenSHA256) != 64 || cfg.RelayTokenSHA256 == cfg.APITokenSHA256 {
		t.Fatalf("got %+v", cfg)
	}
	if strings.Contains(cfg.APITokenSHA256, "operator-token") {
		t.Fatal("the token itself must not be kept")
	}
}

func TestRefusesWhatWouldFailLater(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"no listen", `":8080"`, `""`, "listen"},
		{"relative database", `"/var/lib/fleet-control/fleet.db"`, `"fleet.db"`, "database"},
		{"unreadable token", `"/run/secrets/api_token"`, `"/nope"`, "/nope"},
		{"unreadable relay token", `"/run/secrets/relay_token"`, `"/nada"`, "/nada"},
		{"unknown field", `"listen"`, `"port": 1, "listen"`, "port"},
		{"relative signing key", `"/var/lib/fleet-control/signing.key"`, `"signing.key"`, "signing_key_file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := config.Parse([]byte(strings.Replace(valid, c.from, c.to, 1)), read)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
	empty := func(string) ([]byte, error) { return []byte(" \n"), nil }
	if _, err := config.Parse([]byte(valid), empty); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("an empty token: got %v", err)
	}
}

func TestTheConsolesOriginsAreOriginsOnly(t *testing.T) {
	with := strings.Replace(valid, `"listen"`, `"console_origins": ["https://console.example.com", "http://127.0.0.1:5173"], "listen"`, 1)
	cfg, err := config.Parse([]byte(with), read)
	if err != nil || len(cfg.ConsoleOrigins) != 2 {
		t.Fatalf("got %+v, %v", cfg.ConsoleOrigins, err)
	}
	for _, bad := range []string{"https://console.example.com/", "console.example.com", "ftp://console.example.com", "https://console.example.com/app"} {
		input := strings.Replace(valid, `"listen"`, `"console_origins": ["`+bad+`"], "listen"`, 1)
		if _, err := config.Parse([]byte(input), read); err == nil || !strings.Contains(err.Error(), "console_origins") {
			t.Errorf("%q: want an error naming console_origins, got %v", bad, err)
		}
	}
}

func TestTheAgentsImageAndRelaysAreWhatACommandCanCarry(t *testing.T) {
	with := func(agent string) string {
		return strings.Replace(valid, `"listen"`, `"agent": `+agent+`, "listen"`, 1)
	}
	cfg, err := config.Parse([]byte(with(`{"image": "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0",
		"relay_url": "wss://relay.us-east.open-pool.com/tunnel", "relay_quic": "relay.us-east.open-pool.com:443"}`)), read)
	if err != nil || cfg.Agent.Image != "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0" ||
		cfg.Agent.RelayURL != "wss://relay.us-east.open-pool.com/tunnel" || cfg.Agent.RelayQUIC != "relay.us-east.open-pool.com:443" {
		t.Fatalf("got %+v, %v", cfg.Agent, err)
	}
	if cfg, err := config.Parse([]byte(valid), read); err != nil || cfg.Agent.Image != "" {
		t.Fatalf("no agent section: %+v, %v", cfg.Agent, err)
	}
	for name, agent := range map[string]string{
		"no image":                `{"relay_url": "wss://relay.example/tunnel"}`,
		"an image with a space":   `{"image": "fleet agent", "relay_url": "wss://relay.example/tunnel"}`,
		"an image and a command":  `{"image": "ghcr.io/x/fleet-agent;rm", "relay_url": "wss://relay.example/tunnel"}`,
		"no relay":                `{"image": "ghcr.io/x/fleet-agent:v1"}`,
		"a relay over https":      `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "https://relay.example/tunnel"}`,
		"a relay with a quote":    `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example/tun'nel"}`,
		"a QUIC address, no port": `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example/tunnel", "relay_quic": "relay.example"}`,
	} {
		if _, err := config.Parse([]byte(with(agent)), read); err == nil || !strings.Contains(err.Error(), "agent") {
			t.Errorf("%s: want an error naming agent, got %v", name, err)
		}
	}
}

// The agent's image is named as the release's images.env names it, by its tag
// and the digest its push gave, which no later push changes; and it may be
// at a registry with a port of its own (lfm-2z5).
func TestTheAgentsImageMayBePinnedByDigestAtAnyRegistry(t *testing.T) {
	digest := "@sha256:" + strings.Repeat("5c", 32)
	for _, image := range []string{
		"registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.2.0" + digest,
		"registry.livepeer.tools/livepeer-open-pool/fleet-agent" + digest,
		"127.0.0.1:5000/livepeer-open-pool/fleet-agent:v0.2.0" + digest,
		"registry.example:5000/fleet-agent:v1",
	} {
		input := strings.Replace(valid, `"listen"`, `"agent": {"image": "`+image+`", "relay_url": "wss://relay.example/tunnel"}, "listen"`, 1)
		if cfg, err := config.Parse([]byte(input), read); err != nil || cfg.Agent.Image != image {
			t.Errorf("%s: got %q, %v", image, cfg.Agent.Image, err)
		}
	}
}

// selfSigned answers a new self-signed certificate for host, DER-encoded.
func selfSigned(t *testing.T, host string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// A relay's QUIC certificate that no public authority signed: fleet control
// reads it from relay_ca_file and keeps it as the command carries it, each
// certificate's DER in base64, separated by commas.
func TestTheRelaysQUICCertificatesAreKeptAsTheCommandCarriesThem(t *testing.T) {
	current, next := selfSigned(t, "relay.example.com"), selfSigned(t, "relay.example.com")
	bundle := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: current}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: next})...)
	files := map[string][]byte{"/etc/fleet/relay-ca.pem": bundle, "/etc/fleet/not-a-cert.pem": []byte("hello\n")}
	readAll := func(path string) ([]byte, error) {
		if b, ok := files[path]; ok {
			return b, nil
		}
		return read(path)
	}
	with := func(agent string) []byte {
		return []byte(strings.Replace(valid, `"listen"`, `"agent": `+agent+`, "listen"`, 1))
	}
	cfg, err := config.Parse(with(`{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example.com/tunnel",
		"relay_quic": "relay.example.com:443", "relay_ca_file": "/etc/fleet/relay-ca.pem"}`), readAll)
	want := base64.StdEncoding.EncodeToString(current) + "," + base64.StdEncoding.EncodeToString(next)
	if err != nil || cfg.Agent.RelayCA != want {
		t.Fatalf("got %q, %v; want %q", cfg.Agent.RelayCA, err, want)
	}
	for name, agent := range map[string]string{
		"certificates for a relay that takes no QUIC": `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example.com/tunnel",
			"relay_ca_file": "/etc/fleet/relay-ca.pem"}`,
		"a file with no certificate": `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example.com/tunnel",
			"relay_quic": "relay.example.com:443", "relay_ca_file": "/etc/fleet/not-a-cert.pem"}`,
		"a file that is not there": `{"image": "ghcr.io/x/fleet-agent:v1", "relay_url": "wss://relay.example.com/tunnel",
			"relay_quic": "relay.example.com:443", "relay_ca_file": "/etc/fleet/missing.pem"}`,
	} {
		if _, err := config.Parse(with(agent), readAll); err == nil || !strings.Contains(err.Error(), "relay_ca_file") {
			t.Errorf("%s: want an error naming relay_ca_file, got %v", name, err)
		}
	}
}

// Fleet control serves its metrics on a listener of their own, when its
// config names one: the Control API's address never answers /metrics.
func TestMetricsAreServedWhereTheConfigSays(t *testing.T) {
	cfg, err := config.Parse([]byte(strings.Replace(valid, `"listen"`, `"metrics_listen": ":9100", "listen"`, 1)), read)
	if err != nil || cfg.MetricsListen != ":9100" {
		t.Fatalf("got %q, %v", cfg.MetricsListen, err)
	}
	if cfg, err := config.Parse([]byte(valid), read); err != nil || cfg.MetricsListen != "" {
		t.Fatalf("without it: %q, %v", cfg.MetricsListen, err)
	}
	if _, err := config.Parse([]byte(strings.Replace(valid, `"listen"`, `"metrics_listen": "nine thousand", "listen"`, 1)), read); err == nil ||
		!strings.Contains(err.Error(), "metrics_listen") {
		t.Fatalf("what is no address: %v", err)
	}
}

// Fleet control sends its traces to the collector its config names, and none
// without one.
func TestTracesGoWhereTheConfigSays(t *testing.T) {
	cfg, err := config.Parse([]byte(strings.Replace(valid, `"listen"`, `"otlp_endpoint": "http://jaeger:4318", "listen"`, 1)), read)
	if err != nil || cfg.OTLPEndpoint != "http://jaeger:4318" {
		t.Fatalf("got %q, %v", cfg.OTLPEndpoint, err)
	}
	if _, err := config.Parse([]byte(strings.Replace(valid, `"listen"`, `"otlp_endpoint": "jaeger:4318", "listen"`, 1)), read); err == nil ||
		!strings.Contains(err.Error(), "otlp_endpoint") {
		t.Fatalf("what is no address: %v", err)
	}
}

// The node's public address is what agents are told in their signed state,
// and what an agent that cannot reach it answers for on its apps' networks.
func TestTheNodesAddressIsANameAndAPort(t *testing.T) {
	with := func(address string) string {
		return strings.Replace(valid, `"listen"`, `"node_address": "`+address+`", "listen"`, 1)
	}
	if cfg, err := config.Parse([]byte(with("node.example.com:443")), read); err != nil || cfg.NodeAddress != "node.example.com:443" {
		t.Fatalf("got %q, %v", cfg.NodeAddress, err)
	}
	if cfg, err := config.Parse([]byte(valid), read); err != nil || cfg.NodeAddress != "" {
		t.Fatalf("none by default: %q, %v", cfg.NodeAddress, err)
	}
	for _, bad := range []string{"node.example.com", "https://node.example.com:443", "node.example.com:0", "--alias x:443"} {
		if _, err := config.Parse([]byte(with(bad)), read); err == nil || !strings.Contains(err.Error(), "node_address") {
			t.Errorf("%q: want an error naming node_address, got %v", bad, err)
		}
	}
}
