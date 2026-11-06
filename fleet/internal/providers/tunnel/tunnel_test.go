package tunnel_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// pair connects a dialing side (the agent) to an accepting side (the relay)
// through a test server, optionally through a proxy in between.
func pair(t *testing.T, opts tunnel.Options, via func(target string) string) (dialed, accepted tunnel.Session) {
	t.Helper()
	acceptedCh := make(chan tunnel.Session, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := tunnel.Accept(w, r, opts)
		if err != nil {
			t.Errorf("accept: %v", err)
			return
		}
		acceptedCh <- s
	}))
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")
	if via != nil {
		addr = via(addr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dialed, err := tunnel.Dial(ctx, "ws://"+addr+"/tunnel", nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case accepted = <-acceptedCh:
	case <-ctx.Done():
		t.Fatal("the accepting side never got the tunnel")
	}
	t.Cleanup(func() { dialed.Close(); accepted.Close() })
	return dialed, accepted
}

func TestStreamsTheRelayOpensReachTheAgentBothWays(t *testing.T) {
	agent, relay := pair(t, tunnel.Options{}, nil)
	go func() {
		stream, err := agent.Accept()
		if err != nil {
			return
		}
		defer stream.Close()
		_, _ = io.Copy(stream, stream) // echo
	}()
	stream, err := relay.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	payload := strings.Repeat("tunnel bytes ", 10_000) // larger than one WebSocket message
	go func() {
		_, _ = io.WriteString(stream, payload)
		_ = stream.Close() // a half-close: the read side stays open until the peer closes
	}()
	echoed, err := io.ReadAll(stream)
	if err != nil {
		t.Fatal(err)
	}
	if string(echoed) != payload {
		t.Fatalf("echoed %d bytes, sent %d", len(echoed), len(payload))
	}
}

func TestTheAgentServesHTTPOverStreamsTheRelayOpens(t *testing.T) {
	agent, relay := pair(t, tunnel.Options{}, nil)
	app := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, r.Method+" "+r.URL.Path+" "+string(body))
	})}
	go func() { _ = app.Serve(agent) }()
	t.Cleanup(func() { app.Close() })

	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return relay.Open(ctx) },
	}}
	for i := 0; i < 3; i++ { // reused and fresh streams alike
		resp, err := client.Post("http://server/v1/x", "text/plain", strings.NewReader("hi"))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != "POST /v1/x hi" {
			t.Fatalf("request %d: got %q", i, body)
		}
	}
}

func TestAPeerWithoutTheTunnelProtocolIsRefused(t *testing.T) {
	refused := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := tunnel.Accept(w, r, tunnel.Options{})
		refused <- err
	}))
	defer srv.Close()
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err == nil {
		defer ws.Close()
	}
	if err := <-refused; err == nil {
		t.Fatal("a plain WebSocket became a tunnel")
	}
}

func TestARefusedDialSaysWhy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"unknown server credential"}`, http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := tunnel.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil, tunnel.Options{})
	var refused *tunnel.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized {
		t.Fatalf("want a 401 refusal, got %v", err)
	}
}

func TestATunnelEndsWhenItsPeerCloses(t *testing.T) {
	agent, relay := pair(t, tunnel.Options{}, nil)
	agent.Close()
	select {
	case <-relay.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the relay never noticed the agent left")
	}
}

// A peer that goes silent without closing, as behind a NAT that dropped the
// mapping, is noticed by the keepalive.
func TestKeepaliveNoticesASilentPeer(t *testing.T) {
	silence := make(chan struct{})
	opts := tunnel.Options{KeepAliveInterval: 50 * time.Millisecond, KeepAliveTimeout: 100 * time.Millisecond}
	_, relay := pair(t, opts, func(target string) string { return blackhole(t, target, silence) })
	close(silence)
	select {
	case <-relay.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the relay never noticed the agent went silent")
	}
}

// blackhole forwards TCP to target until silence closes, then swallows
// everything without closing either side.
func blackhole(t *testing.T, target string, silence chan struct{}) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", target)
			if err != nil {
				in.Close()
				return
			}
			t.Cleanup(func() { in.Close(); out.Close() })
			go forward(out, in, silence)
			go forward(in, out, silence)
		}
	}()
	return l.Addr().String()
}

func forward(dst, src net.Conn, silence chan struct{}) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if err != nil {
			return
		}
		select {
		case <-silence:
			continue // swallow
		default:
		}
		if _, err := dst.Write(buf[:n]); err != nil {
			return
		}
	}
}
