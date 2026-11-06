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

const valid = `{
  "relay_id": "relay-1",
  "listen": ":7000",
  "tunnel_listen": ":7443",
  "public_url": "http://relay:7000",
  "node_url": "http://node:8935",
  "node_bootstrap_secret_file": "/run/secrets/node_bootstrap",
  "state_dir": "/var/lib/fleet-relay",
  "deployments": [
    {"id": "echo", "capability": "chat", "mode": "single-shot", "capacity": 2,
     "price_usd": "0.002", "price_unit": "request"}
  ],
  "servers": [
    {"id": "gpu-1", "credential_sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", "deployments": ["echo"]}
  ]
}`

// files reads from a map, as a relay reads its secret file.
func files(contents map[string]string) func(string) ([]byte, error) {
	return func(path string) ([]byte, error) {
		data, ok := contents[path]
		if !ok {
			return nil, errors.New("no such file")
		}
		return []byte(data), nil
	}
}

var secretFile = files(map[string]string{"/run/secrets/node_bootstrap": "s3cret\n"})

func TestParsesAValidConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RelayID != "relay-1" || cfg.BootstrapSecret != "s3cret" || cfg.StateDir != "/var/lib/fleet-relay" || len(cfg.Deployments) != 1 {
		t.Fatalf("got %+v", cfg)
	}
	d := cfg.Deployments[0]
	if d.ID != "echo" || d.Capability != "chat" || d.Capacity != 2 || d.PriceUSD != "0.002" || d.PriceUnit != "request" {
		t.Fatalf("deployment not parsed: %+v", d)
	}
}

func TestRefusesWhatWouldFailLater(t *testing.T) {
	cases := []struct {
		name, from, to, want string
		read                 func(string) ([]byte, error)
	}{
		{"no secret file named", `"node_bootstrap_secret_file": "/run/secrets/node_bootstrap",`, "", "node_bootstrap_secret_file", secretFile},
		{"unreadable secret file", "", "", "/run/secrets/node_bootstrap", files(nil)},
		{"empty secret file", "", "", "is empty", files(map[string]string{"/run/secrets/node_bootstrap": " \n"})},
		{"relative state dir", `"/var/lib/fleet-relay"`, `"state"`, "state_dir", secretFile},
		{"bad relay id", `"relay-1"`, `"relay 1"`, "relay_id", secretFile},
		{"relative public URL", `"http://relay:7000"`, `"relay:7000"`, "public_url", secretFile},
		{"no deployments", valid, `{"relay_id": "relay-1", "listen": ":7000", "public_url": "http://relay:7000", "node_url": "http://node:8935",
			"node_bootstrap_secret_file": "/run/secrets/node_bootstrap", "state_dir": "/var/lib/fleet-relay", "deployments": [], "servers": []}`, "at least one deployment", secretFile},
		{"zero capacity", `"capacity": 2`, `"capacity": 0`, "capacity", secretFile},
		{"unknown price unit", `"price_unit": "request"`, `"price_unit": "minute"`, "price_unit", secretFile},
		{"float-looking price", `"price_usd": "0.002"`, `"price_usd": "2e-3"`, "price_usd", secretFile},
		{"unknown mode", `"mode": "single-shot"`, `"mode": "batch"`, "mode", secretFile},
		{"an app the relay reaches directly", `"price_unit": "request"}`, `"price_unit": "request", "app_url": "http://fakeapp:9000"}`, "app_url", secretFile},
		{"unknown field", `"relay_id"`, `"relay_name": "x", "relay_id"`, "relay_name", secretFile},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := valid
			if c.from != "" {
				input = strings.Replace(valid, c.from, c.to, 1)
			}
			_, err := config.Parse([]byte(input), c.read)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

func TestServersServeDeploymentsThroughTunnels(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), secretFile)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TunnelListen != ":7443" || len(cfg.Servers) != 1 || cfg.Servers[0].ID != "gpu-1" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestRefusesServersThatCannotServe(t *testing.T) {
	second := `{"id": "gpu-2", "credential_sha256": "%s", "deployments": ["echo"]}`
	cases := []struct{ name, from, to, want string }{
		{"no tunnel listener", `"tunnel_listen": ":7443",`, "", "tunnel_listen"},
		{"unknown deployment", `"deployments": ["echo"]}`, `"deployments": ["nope"]}`, "nope"},
		{"bad server", `"id": "gpu-1"`, `"id": "GPU 1"`, "server id"},
		{"duplicate server id", `["echo"]}
  ]`, `["echo"]}, ` + strings.Replace(strings.Replace(second, "gpu-2", "gpu-1", 1), "%s", strings.Repeat("ab", 32), 1) + `
  ]`, "gpu-1"},
		{"shared credential", `["echo"]}
  ]`, `["echo"]}, ` + strings.Replace(second, "%s", "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", 1) + `
  ]`, "credential"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := strings.Replace(valid, c.from, c.to, 1)
			if input == valid {
				t.Fatalf("the case changed nothing; fix its from text")
			}
			_, err := config.Parse([]byte(input), secretFile)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

func TestADeploymentNeedsAServer(t *testing.T) {
	input := strings.Replace(valid, `"price_unit": "request"}`, `"price_unit": "request"},
    {"id": "orphan", "capability": "chat", "mode": "single-shot", "capacity": 1, "price_usd": "0.01", "price_unit": "request"}`, 1)
	_, err := config.Parse([]byte(input), secretFile)
	if err == nil || !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("want an error naming the deployment nothing serves, got %v", err)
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
		"/run/secrets/node_bootstrap": "s3cret",
		"/etc/fleet/relay.crt":        string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		"/run/secrets/relay_tls_key":  string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})),
	}
}

const withQUIC = `"tunnel_listen": ":7443", "quic_listen": ":7443",
  "tls_cert_file": "/etc/fleet/relay.crt", "tls_key_file": "/run/secrets/relay_tls_key",`

func TestServersMayDialOverQUICWithTheRelaysCertificate(t *testing.T) {
	cfg, err := config.Parse([]byte(strings.Replace(valid, `"tunnel_listen": ":7443",`, withQUIC, 1)), files(tlsFiles(t)))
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
		{"unreadable key", quic, "/run/secrets/relay_tls_key", map[string]string{"/run/secrets/node_bootstrap": "s", "/etc/fleet/relay.crt": good["/etc/fleet/relay.crt"]}},
		{"a key that is not one", quic, "tls", broken},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := config.Parse([]byte(c.input), files(c.files))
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
	cfg, err := config.Parse([]byte(withCA), files(good))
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
	if _, err := config.Parse([]byte(withCA), files(bad)); err == nil || !strings.Contains(err.Error(), "node_ca_file") {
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
