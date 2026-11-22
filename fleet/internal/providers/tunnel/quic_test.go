package tunnel_test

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
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// certificate makes a self-signed certificate for 127.0.0.1, and a pool
// that trusts it.
func certificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "relay"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, DNSNames: []string{"relay"},
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, IsCA: true, BasicConstraintsValid: true,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// quicPair connects an agent to a relay over QUIC, the relay admitting the
// credential "good" and refusing any other.
func quicPair(t *testing.T, opts tunnel.Options, credential string, via func(string) string) (agent, relay tunnel.Session, err error) {
	t.Helper()
	cert, pool := certificate(t)
	ln, err := tunnel.ListenQUIC("127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	admitted := make(chan tunnel.Session, 1)
	go func() {
		pending, err := ln.Accept(context.Background())
		if err != nil {
			return
		}
		if pending.Credential != "good" {
			pending.Refuse(http.StatusUnauthorized, "unknown server credential")
			return
		}
		s, err := pending.Admit()
		if err == nil {
			admitted <- s
		}
	}()
	addr := ln.Addr().String()
	if via != nil {
		addr = via(addr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	agent, err = tunnel.DialQUIC(ctx, addr, &tls.Config{RootCAs: pool, ServerName: "relay"}, credential, opts)
	if err != nil {
		return nil, nil, err
	}
	select {
	case relay = <-admitted:
	case <-ctx.Done():
		t.Fatal("the relay never admitted the agent")
	}
	t.Cleanup(func() { agent.Close(); relay.Close() })
	return agent, relay, nil
}

func TestOverQUICTheRelaysStreamsReachTheAgentBothWays(t *testing.T) {
	agent, relay, err := quicPair(t, tunnel.Options{}, "good", nil)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		stream, err := agent.Accept()
		if err != nil {
			return
		}
		defer stream.Close()
		_, _ = io.Copy(stream, stream)
	}()
	stream, err := relay.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	payload := strings.Repeat("quic bytes ", 20_000)
	go func() {
		_, _ = io.WriteString(stream, payload)
		_ = stream.(interface{ CloseWrite() error }).CloseWrite()
	}()
	echoed, err := io.ReadAll(stream)
	if err != nil || string(echoed) != payload {
		t.Fatalf("echoed %d bytes of %d: %v", len(echoed), len(payload), err)
	}
}

func TestOverQUICTheAgentServesHTTP(t *testing.T) {
	agent, relay, err := quicPair(t, tunnel.Options{}, "good", nil)
	if err != nil {
		t.Fatal(err)
	}
	app := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, r.URL.Path+" "+string(body))
	})}
	go func() { _ = app.Serve(agent) }()
	t.Cleanup(func() { app.Close() })
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return relay.Open(ctx) },
		DisableKeepAlives: true,
	}}
	for i := 0; i < 3; i++ {
		resp, err := client.Post("http://server/v1/x", "text/plain", strings.NewReader("hi"))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != "/v1/x hi" {
			t.Fatalf("request %d: got %q", i, body)
		}
	}
}

func TestOverQUICARefusedCredentialSaysWhy(t *testing.T) {
	_, _, err := quicPair(t, tunnel.Options{}, "bad", nil)
	var refused *tunnel.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized || refused.Message != "unknown server credential" {
		t.Fatalf("want a 401 refusal with its reason, got %v", err)
	}
}

func TestOverQUICATunnelEndsWhenItsPeerCloses(t *testing.T) {
	agent, relay, err := quicPair(t, tunnel.Options{}, "good", nil)
	if err != nil {
		t.Fatal(err)
	}
	agent.Close()
	select {
	case <-relay.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the relay never noticed the agent left")
	}
}

func TestOverQUICASilentPeerIsNoticed(t *testing.T) {
	silence := make(chan struct{})
	opts := tunnel.Options{KeepAliveInterval: 50 * time.Millisecond, KeepAliveTimeout: 200 * time.Millisecond}
	_, relay, err := quicPair(t, opts, "good", func(target string) string { return udpBlackhole(t, target, silence) })
	if err != nil {
		t.Fatal(err)
	}
	close(silence)
	select {
	case <-relay.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the relay never noticed the agent went silent")
	}
}

// udpBlackhole forwards datagrams between one client and target until
// silence closes, then drops them all.
func udpBlackhole(t *testing.T, target string, silence chan struct{}) string {
	t.Helper()
	front, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	back, err := net.Dial("udp", target)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { front.Close(); back.Close() })
	client := make(chan net.Addr, 1)
	silent := func() bool {
		select {
		case <-silence:
			return true
		default:
			return false
		}
	}
	go func() { // client → target
		buf := make([]byte, 64<<10)
		first := true
		for {
			n, from, err := front.ReadFrom(buf)
			if err != nil {
				return
			}
			if first {
				client <- from
				first = false
			}
			if !silent() {
				_, _ = back.Write(buf[:n])
			}
		}
	}()
	go func() { // target → client
		buf := make([]byte, 64<<10)
		to := <-client
		for {
			n, err := back.Read(buf)
			if err != nil {
				return
			}
			if !silent() {
				_, _ = front.WriteTo(buf[:n], to)
			}
		}
	}()
	return front.LocalAddr().String()
}

// A relay that crashed and came back, with the same certificate, resets the
// tunnels its earlier self held at the agents' next keepalive, even on an
// idle tunnel, instead of leaving them to wait out the idle timeout.
func TestARestartedRelayEndsItsEarlierTunnelsAtOnce(t *testing.T) {
	cert, pool := certificate(t)
	opts := tunnel.Options{KeepAliveInterval: 100 * time.Millisecond, KeepAliveTimeout: time.Minute}
	serve := func() *tunnel.QUICListener {
		ln, err := tunnel.ListenQUIC("127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}}, opts)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go func() {
			for {
				p, err := ln.Accept(context.Background())
				if err != nil {
					return
				}
				_, _ = p.Admit()
			}
		}()
		return ln
	}
	before := serve()
	addr, switchTo := udpSwitch(t, before.Addr().String())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	agent, err := tunnel.DialQUIC(ctx, addr, &tls.Config{RootCAs: pool, ServerName: "relay"}, "good", opts)
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()

	after := serve()                // the relay's next life, at the same address
	switchTo(after.Addr().String()) // its earlier self hears nothing more; the agent stays idle
	select {
	case <-agent.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("the agent's tunnel outlived the relay that held it")
	}
}

// udpSwitch forwards one client's datagrams to target, and their answers back,
// until switchTo points it at another target.
func udpSwitch(t *testing.T, target string) (addr string, switchTo func(string)) {
	t.Helper()
	front, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { front.Close() })
	var mu sync.Mutex
	var back net.Conn
	var client net.Addr
	connect := func(target string) {
		c, err := net.Dial("udp", target)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		if back != nil {
			back.Close()
		}
		back = c
		mu.Unlock()
		go func() {
			buf := make([]byte, 64<<10)
			for {
				n, err := c.Read(buf)
				if err != nil {
					return
				}
				mu.Lock()
				to := client
				mu.Unlock()
				_, _ = front.WriteTo(buf[:n], to)
			}
		}()
	}
	connect(target)
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, from, err := front.ReadFrom(buf)
			if err != nil {
				return
			}
			mu.Lock()
			client = from
			c := back
			mu.Unlock()
			_, _ = c.Write(buf[:n])
		}
	}()
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		back.Close()
	})
	return front.LocalAddr().String(), connect
}

// An agent that holds its tunnel over TCP and dials QUIC to move to it says
// so in the handshake, so that the relay can refuse it while sessions run on
// the tunnel it would replace (lfm-47y). Its credential is the same.
func TestOverQUICAnAgentSaysItIsMovingFromTheTunnelItHolds(t *testing.T) {
	cert, pool := certificate(t)
	ln, err := tunnel.ListenQUIC("127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}}, tunnel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	for _, moving := range []bool{false, true} {
		heard := make(chan *tunnel.Pending, 1)
		go func() {
			pending, err := ln.Accept(context.Background())
			if err != nil {
				return
			}
			heard <- pending
			pending.Refuse(http.StatusConflict, "test")
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = tunnel.DialQUIC(ctx, ln.Addr().String(), &tls.Config{RootCAs: pool, ServerName: "relay"}, "good",
			tunnel.Options{Switch: moving})
		cancel()
		select {
		case p := <-heard:
			if p.Credential != "good" || p.Switch != moving {
				t.Errorf("a dial with Switch %v: the relay heard credential %q, switch %v", moving, p.Credential, p.Switch)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the relay heard no handshake")
		}
	}
}
