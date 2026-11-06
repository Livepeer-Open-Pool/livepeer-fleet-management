package service_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// relay accepts tunnels and hands each to the test.
func relay(t *testing.T) (url string, tunnels chan tunnel.Session) {
	t.Helper()
	tunnels = make(chan tunnel.Session, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := tunnel.Accept(w, r, tunnel.Options{})
		if err == nil {
			tunnels <- s
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http"), tunnels
}

func TestTheAgentServesTheRelaysRequestsAndRedialsWhenTheTunnelEnds(t *testing.T) {
	url, tunnels := relay(t)
	answer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "served "+r.URL.Path) })
	a := service.New(websocket(func(ctx context.Context) (tunnel.Session, error) {
		return tunnel.Dial(ctx, url, nil, tunnel.Options{})
	}), answer, quiet())
	a.Sleep = func(context.Context, time.Duration) bool { return true }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	first := next(t, tunnels)
	if got := get(t, first, "/d/gpu/x"); got != "served /d/gpu/x" {
		t.Fatalf("got %q", got)
	}
	first.Close()
	second := next(t, tunnels) // the agent dialed again
	if got := get(t, second, "/d/gpu/y"); got != "served /d/gpu/y" {
		t.Fatalf("after redialing, got %q", got)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a stopped agent returns nil, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the agent did not stop")
	}
}

func TestBackoffDoublesToItsCapAndResetsAfterAStableTunnel(t *testing.T) {
	now := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	failures := 7
	a := service.New(websocket(func(context.Context) (tunnel.Session, error) {
		if failures > 0 {
			failures--
			return nil, errors.New("connection refused")
		}
		return &lasting{advance: func() { now = now.Add(2 * time.Minute) }}, nil
	}), http.NotFoundHandler(), quiet())
	a.Now = func() time.Time { return now }
	var waits []time.Duration
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Sleep = func(_ context.Context, d time.Duration) bool {
		waits = append(waits, d)
		if len(waits) == 8 {
			cancel()
			return false
		}
		return true
	}
	_ = a.Run(ctx)
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 1} // seconds; the last follows a two-minute tunnel
	for i := range want {
		want[i] *= time.Second
	}
	if len(waits) != len(want) {
		t.Fatalf("want waits %v, got %v", want, waits)
	}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("want waits %v, got %v", want, waits)
		}
	}
}

func TestARefusedCredentialIsLoggedAndRetried(t *testing.T) {
	var out bytes.Buffer
	var mu sync.Mutex
	log := slog.New(slog.NewJSONHandler(&lockedWriter{w: &out, mu: &mu}, nil))
	a := service.New(websocket(func(context.Context) (tunnel.Session, error) {
		return nil, &tunnel.Refused{Status: http.StatusUnauthorized, Message: "unknown server credential"}
	}), http.NotFoundHandler(), log)
	tries := 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Sleep = func(context.Context, time.Duration) bool {
		tries++
		if tries == 2 {
			cancel()
			return false
		}
		return true
	}
	_ = a.Run(ctx)
	mu.Lock()
	defer mu.Unlock()
	if tries != 2 || !strings.Contains(out.String(), `"event":"tunnel_refused"`) || !strings.Contains(out.String(), `"status":401`) {
		t.Fatalf("want the refusal logged with its status and the dial retried; tries %d, logs:\n%s", tries, out.String())
	}
}

func TestQUICIsTriedFirstAndTCPIsTheFallback(t *testing.T) {
	url, tunnels := relay(t)
	var out bytes.Buffer
	var mu sync.Mutex
	log := slog.New(slog.NewJSONHandler(&lockedWriter{w: &out, mu: &mu}, nil))
	var quicTries int
	var tries sync.Mutex
	a := service.New([]service.Dialer{
		{Transport: "quic", Dial: func(context.Context) (tunnel.Session, error) {
			tries.Lock()
			defer tries.Unlock()
			quicTries++
			return nil, errors.New("no UDP here")
		}},
		{Transport: "websocket", Dial: func(ctx context.Context) (tunnel.Session, error) {
			return tunnel.Dial(ctx, url, nil, tunnel.Options{})
		}},
	}, http.NotFoundHandler(), log)
	a.Sleep = func(context.Context, time.Duration) bool { return true }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = a.Run(ctx) }()

	next(t, tunnels).Close() // served over the fallback, then ended
	next(t, tunnels)         // and opened again
	tries.Lock()
	n := quicTries
	tries.Unlock()
	if n < 2 {
		t.Fatalf("QUIC should be tried first each time; tried %d times", n)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(out.String(), `"event":"tunnel_open","transport":"websocket"`) ||
		!strings.Contains(out.String(), `"event":"tunnel_failed","transport":"quic"`) {
		t.Fatalf("want the QUIC failure and the fallback logged:\n%s", out.String())
	}
}

func websocket(dial func(context.Context) (tunnel.Session, error)) []service.Dialer {
	return []service.Dialer{{Transport: "websocket", Dial: dial}}
}

// lasting is a tunnel that lasts until the agent first serves it, moving the
// clock forward as it goes.
type lasting struct {
	advance func()
	once    sync.Once
	done    chan struct{}
	mu      sync.Mutex
}

func (l *lasting) init() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done == nil {
		l.done = make(chan struct{})
	}
}

func (l *lasting) Accept() (net.Conn, error) {
	l.init()
	l.once.Do(func() { l.advance(); close(l.done) })
	return nil, net.ErrClosed
}
func (l *lasting) Close() error                           { l.init(); l.once.Do(func() { close(l.done) }); return nil }
func (l *lasting) Addr() net.Addr                         { return &net.TCPAddr{} }
func (l *lasting) Open(context.Context) (net.Conn, error) { return nil, net.ErrClosed }
func (l *lasting) Done() <-chan struct{}                  { l.init(); return l.done }

type lockedWriter struct {
	w  io.Writer
	mu *sync.Mutex
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func next(t *testing.T, tunnels chan tunnel.Session) tunnel.Session {
	t.Helper()
	select {
	case s := <-tunnels:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("the agent never dialed")
		return nil
	}
}

// get sends a request to the agent over the tunnel, as the relay does.
func get(t *testing.T, s tunnel.Session, path string) string {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return s.Open(ctx) },
		DisableKeepAlives: true,
	}}
	resp, err := client.Get("http://server" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return string(body)
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func TestTheNodeIsReachedThroughTheCurrentTunnel(t *testing.T) {
	url, tunnels := relay(t)
	a := service.New(websocket(func(ctx context.Context) (tunnel.Session, error) {
		return tunnel.Dial(ctx, url, nil, tunnel.Options{})
	}), http.NotFoundHandler(), quiet())
	if _, err := a.OpenToNode(context.Background()); err == nil {
		t.Fatal("with no tunnel open, the node cannot be reached")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = a.Run(ctx) }()
	relaySide := next(t, tunnels)

	var stream net.Conn
	deadline := time.Now().Add(3 * time.Second)
	for stream == nil {
		stream, _ = a.OpenToNode(ctx) // once the agent is serving its tunnel
		if time.Now().After(deadline) {
			t.Fatal("the agent never offered its tunnel")
		}
	}
	_, _ = io.WriteString(stream, "client hello")
	got, err := relaySide.Accept()
	if err != nil {
		t.Fatal(err)
	}
	_ = got.SetDeadline(time.Now().Add(3 * time.Second))
	want := "node\nclient hello"
	buf := make([]byte, len(want))
	if _, err := io.ReadFull(got, buf); err != nil || string(buf) != want {
		t.Fatalf("the relay got %q, %v; want %q", buf, err, want)
	}
}
