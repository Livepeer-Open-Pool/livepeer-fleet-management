package service_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// moveEvery is how often the agents in these tests try to move; their Sleep
// tells it from a backoff by its length, and waits for the test's tick.
const moveEvery = time.Hour

// moving is an agent whose first transport, standing in for QUIC, failed to
// open and whose fallback, standing in for TCP, did, with a relay for each.
type moving struct {
	agent       *service.Agent
	quic, tcp   chan tunnel.Session // the tunnels each relay accepts
	ticks       chan struct{}       // each lets one wait between moves end
	moves       atomic.Int64        // how often the agent tried to move
	refuseMoves atomic.Int64        // how many more moves the relay refuses
	duringMove  func()              // runs as each move dials, if set
}

func newMoving(t *testing.T, handler http.Handler) *moving {
	t.Helper()
	quicURL, quic := relay(t)
	tcpURL, tcp := relay(t)
	m := &moving{quic: quic, tcp: tcp, ticks: make(chan struct{})}
	m.agent = service.New([]service.Dialer{
		{Transport: "quic", Dial: func(context.Context) (tunnel.Session, error) {
			return nil, context.DeadlineExceeded // a handshake slower than the dial allows
		}, Move: func(ctx context.Context) (tunnel.Session, error) {
			m.moves.Add(1)
			if m.duringMove != nil {
				m.duringMove()
			}
			if m.refuseMoves.Add(-1) >= 0 {
				return nil, &tunnel.Refused{Status: http.StatusConflict, Message: "sessions are bound"}
			}
			return tunnel.Dial(ctx, quicURL, nil, tunnel.Options{})
		}},
		{Transport: "websocket", Dial: func(ctx context.Context) (tunnel.Session, error) {
			return tunnel.Dial(ctx, tcpURL, nil, tunnel.Options{})
		}},
	}, handler, quiet())
	m.agent.MoveEvery = moveEvery
	m.agent.Sleep = func(ctx context.Context, d time.Duration) bool {
		if d != moveEvery {
			return true
		}
		select {
		case <-m.ticks:
			return true
		case <-ctx.Done():
			return false
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = m.agent.Run(ctx) }()
	return m
}

// tick ends the agent's wait between moves, once it is waiting.
func (m *moving) tick(t *testing.T) {
	t.Helper()
	select {
	case m.ticks <- struct{}{}:
	case <-time.After(5 * time.Second):
		t.Fatal("the agent is not waiting to move")
	}
}

// within waits for c, failing the test after a while; nothing in these
// tests waits without end.
func within(t *testing.T, c <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(30 * time.Second):
		t.Fatalf("gave up waiting for %s", what)
	}
}

// fetch sends a request to the agent over the tunnel, as the relay does, from
// a goroutine of its own: it answers what came back, or the error.
func fetch(s tunnel.Session, path string) string {
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return s.Open(ctx) },
		DisableKeepAlives: true,
	}}
	resp, err := client.Get("http://server" + path)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return string(body)
}

func served() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "served "+r.URL.Path) })
}

// An agent whose QUIC handshake was too slow, and that fell back to TCP,
// tries QUIC again while nothing runs on its tunnel, and moves to it: new
// requests come over QUIC, and its tunnel over TCP closes (lfm-47y).
func TestAnAgentOnItsFallbackMovesToItsFirstTransportOnceIdle(t *testing.T) {
	m := newMoving(t, served())
	tcp := next(t, m.tcp)
	if got := get(t, tcp, "/d/gpu/x"); got != "served /d/gpu/x" {
		t.Fatalf("over TCP: got %q", got)
	}

	m.tick(t)
	quic := next(t, m.quic)
	if got := get(t, quic, "/d/gpu/y"); got != "served /d/gpu/y" {
		t.Fatalf("over QUIC, after the move: got %q", got)
	}
	select {
	case <-tcp.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the tunnel over TCP is still open after the move")
	}
	if open, opens := m.agent.Tunnels(); !open || opens["quic"] != 1 {
		t.Fatalf("after the move: open %v, opened %v; want one over QUIC", open, opens)
	}
}

// An agent does not move while a request or a stream to the node runs on its
// tunnel: closing the tunnel would cut it.
func TestAnAgentDoesNotMoveWhileARequestOrAStreamToTheNodeRuns(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	m := newMoving(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "served "+r.URL.Path)
	}))
	tcp := next(t, m.tcp)
	answered := make(chan string, 1)
	go func() { answered <- fetch(tcp, "/d/gpu/slow") }()
	within(t, entered, "the request to reach the app")
	m.tick(t)
	m.tick(t) // the agent waits again: it looked, and did not move
	if n := m.moves.Load(); n != 0 {
		t.Fatalf("tried to move %d times while a request ran", n)
	}
	close(release)
	if got := <-answered; got != "served /d/gpu/slow" {
		t.Fatalf("the request: got %q", got)
	}

	stream, err := m.agent.OpenToNode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m.tick(t)
	m.tick(t)
	if n := m.moves.Load(); n != 0 {
		t.Fatalf("tried to move %d times while a stream to the node was open", n)
	}
	_ = stream.Close()
	m.tick(t)
	next(t, m.quic) // nothing runs now: it moves
}

// A move the relay refuses, while a session is bound to the tunnel, leaves
// the agent serving the tunnel it has; it asks again after MoveEvery.
func TestAnAgentWhoseMoveIsRefusedStaysAndAsksAgainLater(t *testing.T) {
	m := newMoving(t, served())
	m.refuseMoves.Store(1)
	tcp := next(t, m.tcp)
	m.tick(t)
	for deadline := time.Now().Add(30 * time.Second); m.moves.Load() == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the agent never asked to move")
		}
	}
	if got := get(t, tcp, "/d/gpu/x"); got != "served /d/gpu/x" {
		t.Fatalf("after a refused move, over TCP: got %q", got)
	}
	m.tick(t)
	next(t, m.quic) // the second ask moves it
	if n := m.moves.Load(); n != 2 {
		t.Fatalf("asked to move %d times; want twice", n)
	}
}

// A request that arrives on the old tunnel while the agent moves, before the
// relay takes the new one, is answered there before the old tunnel closes.
func TestARequestThatArrivesAsTheAgentMovesIsAnswered(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	m := newMoving(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/d/gpu/late" {
			close(entered)
			<-release
		}
		_, _ = io.WriteString(w, "served "+r.URL.Path)
	}))
	tcp := next(t, m.tcp)
	answered := make(chan string, 1)
	m.duringMove = func() {
		go func() { answered <- fetch(tcp, "/d/gpu/late") }()
		select { // within, without failing the test from the agent's goroutine
		case <-entered:
		case <-time.After(30 * time.Second):
		}
	}
	m.tick(t)
	next(t, m.quic)
	select {
	case <-tcp.Done():
		t.Fatal("the old tunnel closed with a request running on it")
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	if got := <-answered; got != "served /d/gpu/late" {
		t.Fatalf("the request that arrived as the agent moved: got %q", got)
	}
	select {
	case <-tcp.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the old tunnel did not close once nothing ran on it")
	}
}

// An agent on its first transport has nowhere better to move.
func TestAnAgentOnItsFirstTransportNeverMoves(t *testing.T) {
	url, tunnels := relay(t)
	var moves atomic.Int64
	waits := make(chan time.Duration, 16)
	a := service.New([]service.Dialer{{Transport: "quic", Dial: func(ctx context.Context) (tunnel.Session, error) {
		return tunnel.Dial(ctx, url, nil, tunnel.Options{})
	}, Move: func(context.Context) (tunnel.Session, error) {
		moves.Add(1)
		return nil, context.Canceled
	}}}, served(), quiet())
	a.MoveEvery = moveEvery
	a.Sleep = func(_ context.Context, d time.Duration) bool { waits <- d; return true }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = a.Run(ctx) }()
	if got := get(t, next(t, tunnels), "/d/gpu/x"); got != "served /d/gpu/x" {
		t.Fatalf("got %q", got)
	}
	select {
	case d := <-waits:
		t.Fatalf("an agent on its first transport waited %v", d)
	case <-time.After(300 * time.Millisecond):
	}
	if n := moves.Load(); n != 0 {
		t.Fatalf("asked to move %d times", n)
	}
}
