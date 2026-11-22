package config_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/config"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

const valid = `{
  "server_id": "gpu-1",
  "relay_url": "wss://relay.example.com/tunnel",
  "credential_file": "/run/secrets/server_credential",
  "operator_key_file": "/etc/fleet/operator.key",
  "state_dir": "/var/lib/fleet-agent",
  "apps": [{"deployment": "gpu", "url": "http://127.0.0.1:8000"}]
}`

// operatorKey is fleet control's public key, as it shows it.
const operatorKey = "O2onvM62pC1io6jQKm8Nc2UyFXcd4kOmOsBIoYtZ2ik"

func read(path string) ([]byte, error) {
	switch path {
	case "/run/secrets/server_credential":
		return []byte("cred\n"), nil
	case "/etc/fleet/operator.key":
		return []byte(operatorKey + "\n"), nil
	case "/etc/fleet/not-a-key":
		return []byte("not a key\n"), nil
	}
	return nil, errors.New("no such file")
}

func TestParsesAValidConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(valid), read)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ServerID != "gpu-1" || cfg.Credential != "cred" || len(cfg.Apps) != 1 || cfg.Apps[0].Deployment != "gpu" ||
		desired.EncodePublicKey(cfg.OperatorKey) != operatorKey || cfg.StateDir != "/var/lib/fleet-agent" {
		t.Fatalf("got %+v", cfg)
	}
}

func TestRefusesWhatWouldFailLater(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"http relay URL", `"wss://relay.example.com/tunnel"`, `"https://relay.example.com/tunnel"`, "relay_url"},
		{"no credential file", `"/run/secrets/server_credential"`, `""`, "credential_file"},
		{"unreadable credential", `"/run/secrets/server_credential"`, `"/nope"`, "/nope"},
		{"no apps", `[{"deployment": "gpu", "url": "http://127.0.0.1:8000"}]`, `[]`, "at least one app"},
		{"relative app URL", `"http://127.0.0.1:8000"`, `"127.0.0.1:8000"`, "url"},
		{"twice the same deployment", `[{"deployment": "gpu", "url": "http://127.0.0.1:8000"}]`,
			`[{"deployment": "gpu", "url": "http://127.0.0.1:8000"}, {"deployment": "gpu", "url": "http://127.0.0.1:8001"}]`, "twice"},
		{"unknown field", `"server_id"`, `"serverid": "x", "server_id"`, "serverid"},
		{"no operator key", `"/etc/fleet/operator.key"`, `"/nope"`, "operator_key_file"},
		{"not a key", `"/etc/fleet/operator.key"`, `"/etc/fleet/not-a-key"`, "the 43 characters"},
		{"relative state folder", `"/var/lib/fleet-agent"`, `"state"`, "state_dir"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := strings.Replace(valid, c.from, c.to, 1)
			if input == valid {
				t.Fatal("the case changed nothing")
			}
			_, err := config.Parse([]byte(input), read)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

func TestQUICIsOptionalAndNamesTheRelaysAddress(t *testing.T) {
	input := strings.Replace(valid, `"credential_file"`, `"relay_quic": "relay.example.com:443", "credential_file"`, 1)
	cfg, err := config.Parse([]byte(input), read)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RelayQUIC != "relay.example.com:443" {
		t.Fatalf("got %+v", cfg)
	}
	for name, bad := range map[string]string{"no port": "relay.example.com", "a URL": "https://relay.example.com:443"} {
		input := strings.Replace(valid, `"credential_file"`, `"relay_quic": "`+bad+`", "credential_file"`, 1)
		if _, err := config.Parse([]byte(input), read); err == nil || !strings.Contains(err.Error(), "relay_quic") {
			t.Errorf("%s: want an error mentioning relay_quic, got %v", name, err)
		}
	}
}

func TestARelayCAFileMustHoldACertificate(t *testing.T) {
	withCA := strings.Replace(valid, `"credential_file"`, `"relay_ca_file": "/etc/fleet/relay-ca.pem", "credential_file"`, 1)
	files := func(ca string) func(string) ([]byte, error) {
		return func(path string) ([]byte, error) {
			if path == "/etc/fleet/relay-ca.pem" && ca != "" {
				return []byte(ca), nil
			}
			return read(path)
		}
	}
	if _, err := config.Parse([]byte(withCA), files("")); err == nil || !strings.Contains(err.Error(), "/etc/fleet/relay-ca.pem") {
		t.Errorf("an unreadable file: want an error naming it, got %v", err)
	}
	if _, err := config.Parse([]byte(withCA), files("not a certificate")); err == nil || !strings.Contains(err.Error(), "relay_ca_file") {
		t.Errorf("a file with no certificate: want an error mentioning relay_ca_file, got %v", err)
	}
}

func TestTheNodeFallbackListensOnTheServersOwnNetwork(t *testing.T) {
	input := strings.Replace(valid, `"credential_file"`, `"node_fallback_listen": ":8443", "credential_file"`, 1)
	cfg, err := config.Parse([]byte(input), read)
	if err != nil || cfg.NodeFallbackListen != ":8443" {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	bad := strings.Replace(valid, `"credential_file"`, `"node_fallback_listen": "8443", "credential_file"`, 1)
	if _, err := config.Parse([]byte(bad), read); err == nil || !strings.Contains(err.Error(), "node_fallback_listen") {
		t.Fatalf("want an error mentioning node_fallback_listen, got %v", err)
	}
}

func TestAnAgentThatRunsItsDesiredStateNeedsNoAppsOfItsOwn(t *testing.T) {
	applying := strings.Replace(valid, `"apps": [{"deployment": "gpu", "url": "http://127.0.0.1:8000"}]`,
		`"compose_project": "fleet-gpu-1", "agent_container": "fleet-agent", "apps": []`, 1)
	cfg, err := config.Parse([]byte(applying), read)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ComposeProject != "fleet-gpu-1" || cfg.AgentContainer != "fleet-agent" || len(cfg.Apps) != 0 {
		t.Fatalf("got %+v", cfg)
	}
	for name, c := range map[string]struct{ from, to, want string }{
		"a project with no container":  {`"agent_container": "fleet-agent"`, `"agent_container": ""`, "agent_container"},
		"a project that is not a name": {`"fleet-gpu-1"`, `"Fleet GPU"`, "compose_project"},
		"neither apps nor a project":   {`"compose_project": "fleet-gpu-1", "agent_container": "fleet-agent", `, ``, "at least one app"},
	} {
		t.Run(name, func(t *testing.T) {
			input := strings.Replace(applying, c.from, c.to, 1)
			if input == applying {
				t.Fatal("the case changed nothing")
			}
			if _, err := config.Parse([]byte(input), read); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want an error mentioning %q, got %v", c.want, err)
			}
		})
	}
}

func TestAnAgentStartedByTheCommandReadsItsEnvironment(t *testing.T) {
	env := map[string]string{
		"FLEET_SERVER_ID": "gpu-1", "FLEET_CREDENTIAL": "c0ffee\n", "FLEET_RELAY_URL": "wss://relay.example/tunnel",
		"FLEET_RELAY_QUIC": "relay.example:443", "FLEET_OPERATOR_KEY": "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo",
	}
	getenv := func(name string) string { return env[name] }
	cfg, err := config.FromEnv(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ServerID != "gpu-1" || cfg.Credential != "c0ffee" || cfg.RelayURL != "wss://relay.example/tunnel" ||
		cfg.RelayQUIC != "relay.example:443" || len(cfg.OperatorKey) != 32 || cfg.StateDir != "/var/lib/fleet-agent" ||
		cfg.ComposeProject != "fleet" || cfg.AgentContainer != "fleet-agent" || len(cfg.Apps) != 0 {
		t.Fatalf("got %+v", cfg)
	}
	env["FLEET_STATE_DIR"], env["FLEET_COMPOSE_PROJECT"], env["FLEET_AGENT_CONTAINER"] = "/state", "gpu1", "agent-1"
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.StateDir != "/state" || cfg.ComposeProject != "gpu1" ||
		cfg.AgentContainer != "agent-1" {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	for _, name := range []string{"FLEET_CREDENTIAL", "FLEET_RELAY_URL", "FLEET_OPERATOR_KEY"} {
		was := env[name]
		env[name] = ""
		if _, err := config.FromEnv(getenv); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
		env[name] = was
	}
	env["FLEET_OPERATOR_KEY"] = "not a key"
	if _, err := config.FromEnv(getenv); err == nil {
		t.Fatal("took a key that is not one")
	}
}

// selfSigned answers a new self-signed certificate for host.
func selfSigned(t *testing.T, host string) *x509.Certificate {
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
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

// The command fleet control gives carries the certificates to trust the
// relay's QUIC by, each one's DER in base64, separated by commas, when no
// public authority signed the relay's certificate. Without them the agent
// trusts the system's roots.
func TestAnAgentStartedByTheCommandTrustsTheRelaysQUICByTheCertificatesItCarries(t *testing.T) {
	current, next, stranger := selfSigned(t, "relay.example"), selfSigned(t, "relay.example"), selfSigned(t, "relay.example")
	env := map[string]string{
		"FLEET_CREDENTIAL": "c0ffee", "FLEET_RELAY_URL": "wss://relay.example/tunnel", "FLEET_RELAY_QUIC": "relay.example:443",
		"FLEET_OPERATOR_KEY": operatorKey,
	}
	getenv := func(name string) string { return env[name] }
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.RelayCAs != nil {
		t.Fatalf("without FLEET_RELAY_CA: want the system's roots, got %v, %v", cfg.RelayCAs, err)
	}

	env["FLEET_RELAY_CA"] = base64.StdEncoding.EncodeToString(current.Raw) + "," + base64.StdEncoding.EncodeToString(next.Raw)
	cfg, err := config.FromEnv(getenv)
	if err != nil {
		t.Fatal(err)
	}
	trusts := func(c *x509.Certificate) bool {
		_, err := c.Verify(x509.VerifyOptions{Roots: cfg.RelayCAs, DNSName: "relay.example"})
		return cfg.RelayCAs != nil && err == nil
	}
	if !trusts(current) || !trusts(next) || trusts(stranger) {
		t.Fatalf("want the relay trusted by its two certificates and no other: %v %v %v", trusts(current), trusts(next), trusts(stranger))
	}

	for name, value := range map[string]string{
		"not base64":        "not base64!",
		"not a certificate": base64.StdEncoding.EncodeToString([]byte("hello")),
		"an empty one":      base64.StdEncoding.EncodeToString(current.Raw) + ",",
	} {
		env["FLEET_RELAY_CA"] = value
		if _, err := config.FromEnv(getenv); err == nil || !strings.Contains(err.Error(), "FLEET_RELAY_CA") {
			t.Errorf("%s: want an error naming FLEET_RELAY_CA, got %v", name, err)
		}
	}
}

// An agent serves its metrics only where whoever runs the server says: the
// command a credential comes with names no listener, and it opens none.
func TestAnAgentServesMetricsOnlyWhereItIsTold(t *testing.T) {
	env := map[string]string{
		"FLEET_SERVER_ID": "gpu-1", "FLEET_CREDENTIAL": "c0ffee", "FLEET_RELAY_URL": "wss://relay.example/tunnel",
		"FLEET_OPERATOR_KEY": "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo",
	}
	getenv := func(name string) string { return env[name] }
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.MetricsListen != "" {
		t.Fatalf("as the command starts it: %q, %v", cfg.MetricsListen, err)
	}
	env["FLEET_METRICS_LISTEN"] = "127.0.0.1:9104"
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.MetricsListen != "127.0.0.1:9104" {
		t.Fatalf("told where: %q, %v", cfg.MetricsListen, err)
	}
	env["FLEET_METRICS_LISTEN"] = "everywhere"
	if _, err := config.FromEnv(getenv); err == nil || !strings.Contains(err.Error(), "metrics_listen") {
		t.Fatalf("told nowhere one can listen: %v", err)
	}
}

// An agent sends traces only where whoever runs the server says.
func TestAnAgentSendsTracesOnlyWhereItIsTold(t *testing.T) {
	env := map[string]string{
		"FLEET_SERVER_ID": "gpu-1", "FLEET_CREDENTIAL": "c0ffee", "FLEET_RELAY_URL": "wss://relay.example/tunnel",
		"FLEET_OPERATOR_KEY": "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo",
	}
	getenv := func(name string) string { return env[name] }
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.OTLPEndpoint != "" {
		t.Fatalf("as the command starts it: %q, %v", cfg.OTLPEndpoint, err)
	}
	env["FLEET_OTLP_ENDPOINT"] = "http://collector.example:4318"
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.OTLPEndpoint != "http://collector.example:4318" {
		t.Fatalf("told where: %q, %v", cfg.OTLPEndpoint, err)
	}
	env["FLEET_OTLP_ENDPOINT"] = "collector"
	if _, err := config.FromEnv(getenv); err == nil || !strings.Contains(err.Error(), "otlp_endpoint") {
		t.Fatalf("told what is no address: %v", err)
	}
}

// An agent that fell back to TCP tries QUIC again every ten minutes, or as
// often as it is told (lfm-47y).
func TestAnAgentOnTCPTriesQUICAgainEveryTenMinutesUnlessTold(t *testing.T) {
	env := map[string]string{
		"FLEET_SERVER_ID": "gpu-1", "FLEET_CREDENTIAL": "c0ffee", "FLEET_RELAY_URL": "wss://relay.example/tunnel",
		"FLEET_OPERATOR_KEY": "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo",
	}
	getenv := func(name string) string { return env[name] }
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.QUICRetryEvery != 10*time.Minute {
		t.Fatalf("as the command starts it: %v, %v", cfg.QUICRetryEvery, err)
	}
	env["FLEET_QUIC_RETRY_EVERY"] = "30s"
	if cfg, err := config.FromEnv(getenv); err != nil || cfg.QUICRetryEvery != 30*time.Second {
		t.Fatalf("told 30s: %v, %v", cfg.QUICRetryEvery, err)
	}
	for _, bad := range []string{"soon", "0s", "-1m"} {
		env["FLEET_QUIC_RETRY_EVERY"] = bad
		if _, err := config.FromEnv(getenv); err == nil || !strings.Contains(err.Error(), "quic_retry_every") {
			t.Errorf("told %q: want an error mentioning quic_retry_every, got %v", bad, err)
		}
	}

	if cfg, err := config.Parse([]byte(valid), read); err != nil || cfg.QUICRetryEvery != 10*time.Minute {
		t.Fatalf("a config file that says nothing: %v, %v", cfg.QUICRetryEvery, err)
	}
	input := strings.Replace(valid, `"credential_file"`, `"quic_retry_every": "1m", "credential_file"`, 1)
	if cfg, err := config.Parse([]byte(input), read); err != nil || cfg.QUICRetryEvery != time.Minute {
		t.Fatalf("a config file that says 1m: %v, %v", cfg.QUICRetryEvery, err)
	}
}
