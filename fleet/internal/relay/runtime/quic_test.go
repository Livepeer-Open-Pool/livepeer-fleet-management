package runtime_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// relayOverQUIC runs a relay that takes tunnels over QUIC, returning its
// runner endpoint, its QUIC address, the TLS settings an agent trusts it
// with, and its fleet.
func relayOverQUIC(t *testing.T) (runner, addr string, trust *tls.Config, fleet *service.Fleet) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "relay"}, DNSNames: []string{"relay"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	deployments := []types.Deployment{{ID: "gpu", Capability: "llm", Mode: types.SingleShot, Capacity: 2, PriceUSD: "0.01", PriceUnit: types.PerRequest}}
	servers := []types.Server{{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"gpu"}, InRotation: []string{"gpu"}}}
	fleet = service.NewFleet(deployments, servers)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ln, err := tunnel.ListenQUIC("127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}, tunnel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); ln.Close() })
	go runtime.Tunnels{Fleet: fleet, Log: log}.ServeQUIC(ctx, ln)
	r := httptest.NewServer(runtime.Handler(fleet, service.NewSessions(fleet, "relay-1", log), log))
	t.Cleanup(r.Close)
	return r.URL, ln.Addr().String(), &tls.Config{RootCAs: pool, ServerName: "relay"}, fleet
}

func TestAServerCanConnectOverQUIC(t *testing.T) {
	runner, addr, trust, fleet := relayOverQUIC(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := tunnel.DialQUIC(ctx, addr, trust, credential, tunnel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "over quic "+r.URL.Path)
	})}
	go func() { _ = srv.Serve(s) }()
	t.Cleanup(func() { srv.Close(); s.Close() })
	waitForCapacity(t, fleet, 2)

	req, _ := http.NewRequest(http.MethodGet, runner+"/d/gpu/x", nil)
	req.Header.Set("Livepeer-Session-Id", "s1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "over quic /d/gpu/x" {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
	s.Close()
	waitForCapacity(t, fleet, 0)
}

func TestAnUnknownCredentialIsRefusedOverQUIC(t *testing.T) {
	_, addr, trust, fleet := relayOverQUIC(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := tunnel.DialQUIC(ctx, addr, trust, "not-the-credential", tunnel.Options{})
	var refused *tunnel.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized {
		t.Fatalf("want a 401 refusal, got %v", err)
	}
	if fleet.Capacity("gpu") != 0 {
		t.Fatal("a refused server added capacity")
	}
}

// A server that holds its tunnel over TCP and asks to move to QUIC is turned
// away, 409, while a session is bound to that tunnel, which the move would
// drop; once none is, its QUIC tunnel takes the old one's place (lfm-47y).
func TestAServerMovesToQUICOnlyWhileNoSessionIsBoundToItsTunnel(t *testing.T) {
	runner, addr, trust, fleet := relayOverQUIC(t)
	fleet.Connect("gpu-1", broken{}) // its tunnel over TCP
	if _, _, err := fleet.Bind("gpu", "s1", "tok-s1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := tunnel.DialQUIC(ctx, addr, trust, credential, tunnel.Options{Switch: true})
	var refused *tunnel.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusConflict {
		t.Fatalf("a move while a session is bound: want a 409 refusal, got %v", err)
	}
	if !fleet.Busy("gpu-1") {
		t.Fatal("the refused move took the session's tunnel")
	}

	fleet.Release("s1")
	s, err := tunnel.DialQUIC(ctx, addr, trust, credential, tunnel.Options{Switch: true})
	if err != nil {
		t.Fatalf("a move with no session bound: %v", err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "over quic "+r.URL.Path)
	})}
	go func() { _ = srv.Serve(s) }()
	t.Cleanup(func() { srv.Close(); s.Close() })
	req, _ := http.NewRequest(http.MethodGet, runner+"/d/gpu/x", nil)
	req.Header.Set("Livepeer-Session-Id", "s2")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "over quic /d/gpu/x" {
		t.Fatalf("a request after the move: got %d %q; want it over the QUIC tunnel", resp.StatusCode, body)
	}
}
