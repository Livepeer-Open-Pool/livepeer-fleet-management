// Package service is what a fleet agent does: keep its server's tunnel to
// its relay open, and serve what the relay sends over it.
package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// Backoff between attempts to open the tunnel: it doubles from minBackoff to
// maxBackoff, and starts over after a tunnel that lasted stableAfter.
const (
	minBackoff  = time.Second
	maxBackoff  = 30 * time.Second
	stableAfter = time.Minute
)

// Agent keeps one tunnel to its relay open and serves it. The server opens
// no port: every request arrives on a stream the relay opened on the tunnel.
type Agent struct {
	Sleep func(ctx context.Context, d time.Duration) bool // waits d; false if ctx ended first
	Now   func() time.Time

	dialers []Dialer
	handler http.Handler
	log     *slog.Logger

	mu      sync.Mutex
	current tunnel.Session   // the tunnel being served, or nil
	resumed chan struct{}    // open while the agent is paused; nil otherwise
	opens   map[string]int64 // tunnels opened, by transport
}

// Tunnels says whether a tunnel is open now, and how many the agent has
// opened over each transport since it started.
func (a *Agent) Tunnels() (open bool, opens map[string]int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	opens = make(map[string]int64, len(a.opens))
	for transport, n := range a.opens {
		opens[transport] = n
	}
	return a.current != nil, opens
}

// Pause closes the tunnel and opens no other until Resume. An agent handing
// its server to its successor lets go first: a relay holds one tunnel a
// server, so two agents dialing would take it from each other.
func (a *Agent) Pause() {
	a.mu.Lock()
	if a.resumed == nil {
		a.resumed = make(chan struct{})
	}
	session := a.current
	a.mu.Unlock()
	if session != nil {
		_ = session.Close()
	}
}

// Resume lets a paused agent dial again.
func (a *Agent) Resume() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.resumed != nil {
		close(a.resumed)
		a.resumed = nil
	}
}

// awaitResume waits while the agent is paused; false if ctx ended first.
func (a *Agent) awaitResume(ctx context.Context) bool {
	a.mu.Lock()
	resumed := a.resumed
	a.mu.Unlock()
	if resumed == nil {
		return ctx.Err() == nil
	}
	a.log.Info("the tunnel is let go until this agent is told to take it again", "event", "tunnel_paused")
	select {
	case <-ctx.Done():
		return false
	case <-resumed:
		return true
	}
}

// Dialer opens a tunnel over one transport.
type Dialer struct {
	Transport string // for the logs: quic or websocket
	Dial      func(ctx context.Context) (tunnel.Session, error)
}

// New returns an agent that opens tunnels with the first of dialers that
// works, and serves their requests with handler.
func New(dialers []Dialer, handler http.Handler, log *slog.Logger) *Agent {
	return &Agent{Sleep: sleep, Now: time.Now, dialers: dialers, handler: handler, log: log}
}

// nodeTarget is what the relay passes to the node's TLS proxy: a stream that
// starts with it, on its own line.
const nodeTarget = "node\n"

// OpenToNode opens a connection to the node's public address through the
// current tunnel: a stream the relay passes, untouched, to the node's TLS
// proxy. It fails while no tunnel is open.
func (a *Agent) OpenToNode(ctx context.Context) (net.Conn, error) {
	a.mu.Lock()
	session := a.current
	a.mu.Unlock()
	if session == nil {
		return nil, errors.New("no tunnel to the relay is open")
	}
	stream, err := session.Open(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(stream, nodeTarget); err != nil {
		stream.Close()
		return nil, err
	}
	return stream, nil
}

// dial tries each dialer in order and returns the first tunnel that opens.
func (a *Agent) dial(ctx context.Context, backoff time.Duration) (tunnel.Session, string, bool) {
	for _, d := range a.dialers {
		session, err := d.Dial(ctx)
		if err == nil {
			return session, d.Transport, true
		}
		a.logFailure(ctx, d.Transport, err, backoff)
	}
	return nil, "", false
}

// Run keeps the tunnel open until ctx ends, dialing again whenever it fails
// or ends. A credential the relay refuses is retried too: the operator may
// fix it on the relay's side.
func (a *Agent) Run(ctx context.Context) error {
	backoff := minBackoff
	for ctx.Err() == nil {
		if !a.awaitResume(ctx) {
			break
		}
		if session, transport, ok := a.dial(ctx, backoff); ok {
			started := a.Now()
			a.log.Info("tunnel open", "event", "tunnel_open", "transport", transport)
			a.mu.Lock()
			if a.opens == nil {
				a.opens = map[string]int64{}
			}
			a.opens[transport]++
			a.mu.Unlock()
			a.serve(ctx, session)
			if ctx.Err() != nil {
				break
			}
			if a.Now().Sub(started) >= stableAfter {
				backoff = minBackoff
			}
			a.log.Warn("tunnel ended; dialing again", "event", "tunnel_ended", "retry_in", backoff.String())
		}
		if !a.Sleep(ctx, backoff) {
			break
		}
		backoff = min(backoff*2, maxBackoff)
	}
	return nil
}

// serve answers the relay's streams until the tunnel ends or ctx does.
func (a *Agent) serve(ctx context.Context, session tunnel.Session) {
	a.mu.Lock()
	a.current = session
	paused := a.resumed != nil
	a.mu.Unlock()
	if paused {
		// Paused between dialing and serving: let go of this one too.
		_ = session.Close()
	}
	defer func() {
		a.mu.Lock()
		a.current = nil
		a.mu.Unlock()
	}()
	server := &http.Server{Handler: a.handler, ReadHeaderTimeout: 10 * time.Second}
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-session.Done():
		case <-stop:
		}
		_ = server.Close()
		_ = session.Close()
	}()
	_ = server.Serve(session) // returns when the tunnel stops accepting
	close(stop)
	_ = session.Close()
}

func (a *Agent) logFailure(ctx context.Context, transport string, err error, backoff time.Duration) {
	if ctx.Err() != nil {
		return
	}
	var refused *tunnel.Refused
	if errors.As(err, &refused) {
		a.log.Warn("the relay refused the tunnel", "event", "tunnel_refused", "transport", transport, "status", refused.Status,
			"reason", refused.Message, "retry_in", backoff.String())
		return
	}
	a.log.Warn("could not open the tunnel", "event", "tunnel_failed", "transport", transport, "error", err, "retry_in", backoff.String())
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
