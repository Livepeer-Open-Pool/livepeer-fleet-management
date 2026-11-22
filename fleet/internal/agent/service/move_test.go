package service_test

import (
	"context"
	"io"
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
