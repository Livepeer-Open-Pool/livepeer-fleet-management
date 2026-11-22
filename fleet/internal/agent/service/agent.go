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
	"sync/atomic"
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
	// MoveEvery is how often an agent on a fallback tries its first transport
	// again; zero never.
	MoveEvery time.Duration

	dialers []Dialer
	handler http.Handler
	log     *slog.Logger

	mu      sync.Mutex
	current *served          // the tunnel being served, or nil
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

// served is a tunnel the agent serves, and what runs on it now.
type served struct {
	session   tunnel.Session
	transport string
	requests  atomic.Int64 // the relay's requests being answered
	toNode    atomic.Int64 // streams open to the node
}

// idle says nothing runs on the tunnel.
func (s *served) idle() bool { return s.requests.Load() == 0 && s.toNode.Load() == 0 }

// counting counts, in n, the requests h is answering.
func counting(h http.Handler, n *atomic.Int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		defer n.Add(-1)
		h.ServeHTTP(w, r)
	})
}

// counted is a stream that counts itself out of n once it is closed.
type counted struct {
	net.Conn
	n    *atomic.Int64
	once sync.Once
}

func (c *counted) Close() error {
	c.once.Do(func() { c.n.Add(-1) })
	return c.Conn.Close()
}

// Pause closes the tunnel and opens no other until Resume. An agent handing
// its server to its successor lets go first: a relay holds one tunnel a
// server, so two agents dialing would take it from each other.
func (a *Agent) Pause() {
	a.mu.Lock()
	if a.resumed == nil {
		a.resumed = make(chan struct{})
	}
	current := a.current
	a.mu.Unlock()
	if current != nil {
		_ = current.session.Close()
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
	// Move, if set, dials as Dial does for an agent that holds a tunnel over
	// a later dialer and asks the relay to move it to this one.
	Move func(ctx context.Context) (tunnel.Session, error)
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
	current := a.current
	a.mu.Unlock()
	if current == nil {
		return nil, errors.New("no tunnel to the relay is open")
	}
	stream, err := current.session.Open(ctx)
	if err != nil {
		return nil, err
	}
	current.toNode.Add(1)
	counted := &counted{Conn: stream, n: &current.toNode}
	if _, err := io.WriteString(stream, nodeTarget); err != nil {
		counted.Close()
		return nil, err
	}
	return counted, nil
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
			// Serve the tunnel, and each it moves to.
			for s := a.take(session, transport); s != nil; s = a.serve(ctx, s) {
			}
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

// take makes a tunnel that just opened the one the agent serves.
func (a *Agent) take(session tunnel.Session, transport string) *served {
	s := &served{session: session, transport: transport}
	a.log.Info("tunnel open", "event", "tunnel_open", "transport", transport)
	a.mu.Lock()
	a.current = s
	paused := a.resumed != nil
	if a.opens == nil {
		a.opens = map[string]int64{}
	}
	a.opens[transport]++
	a.mu.Unlock()
	if paused {
		// Paused between dialing and serving: let go of this one too.
		_ = session.Close()
	}
	return s
}

// serve answers the relay's streams until the tunnel ends or ctx does, and
// then returns nil; or until the agent moves to a better tunnel, which it
// returns, still answering what runs on this one until nothing does.
func (a *Agent) serve(ctx context.Context, s *served) (next *served) {
	server := &http.Server{Handler: counting(a.handler, &s.requests), ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan struct{})
	go func() {
		_ = server.Serve(listen(s.session)) // returns when the tunnel stops accepting, or the server closes
		close(stopped)
	}()
	moveCtx, stopMoving := context.WithCancel(ctx)
	moved := make(chan tunnel.Session, 1)
	var moving sync.WaitGroup
	better := a.better(s.transport)
	if better != nil {
		moving.Go(func() { a.tryMoves(moveCtx, s, *better, moved) })
	}
	var moveTo tunnel.Session
	select {
	case <-ctx.Done():
	case <-s.session.Done():
	case <-stopped:
	case moveTo = <-moved:
	}
	stopMoving()
	moving.Wait()
	if moveTo == nil {
		select {
		case moveTo = <-moved: // as the tunnel ended
		default:
		}
	}
	if moveTo != nil && ctx.Err() == nil {
		a.log.Info("moved the tunnel", "event", "tunnel_moved", "from", s.transport, "to", better.Transport)
		go a.drain(ctx, s, server)
		return a.take(moveTo, better.Transport)
	}
	if moveTo != nil {
		_ = moveTo.Close()
	}
	_ = server.Close()
	_ = s.session.Close()
	a.mu.Lock()
	if a.current == s {
		a.current = nil
	}
	a.mu.Unlock()
	return nil
}

// better is the dialer an agent serving a tunnel over transport moves to: the
// first, when it can move and this is a later one.
func (a *Agent) better(transport string) *Dialer {
	if a.MoveEvery <= 0 || len(a.dialers) == 0 || a.dialers[0].Move == nil || a.dialers[0].Transport == transport {
		return nil
	}
	return &a.dialers[0]
}

// tryMoves asks the relay, every MoveEvery while nothing runs on s, to move
// it to the dialer to, until a move opens, which it sends on moved, or ctx
// ends. The relay refuses while a session is bound to s.
func (a *Agent) tryMoves(ctx context.Context, s *served, to Dialer, moved chan<- tunnel.Session) {
	for a.Sleep(ctx, a.MoveEvery) {
		if !s.idle() {
			continue
		}
		next, err := to.Move(ctx)
		if err == nil {
			moved <- next
			return
		}
		if ctx.Err() != nil {
			return
		}
		var refused *tunnel.Refused
		if errors.As(err, &refused) && refused.Status == http.StatusConflict {
			a.log.Info("sessions are bound to the tunnel; moving later", "event", "tunnel_move_waiting", "to", to.Transport,
				"retry_in", a.MoveEvery.String())
			continue
		}
		a.log.Info("could not move the tunnel", "event", "tunnel_move_failed", "to", to.Transport, "error", err,
			"retry_in", a.MoveEvery.String())
	}
}

// listening is a tunnel as the agent's HTTP server listens on it. Closing it
// stops the server accepting and leaves the tunnel open, so that a server
// shut down on a tunnel the agent moved from still writes the answers it
// owes; the agent closes the tunnel itself.
type listening struct {
	tunnel.Session
	accepted chan accepted
	closed   chan struct{}
	once     sync.Once
}

type accepted struct {
	conn net.Conn
	err  error
}

// listen accepts the tunnel's streams, until it ends, for the server.
func listen(session tunnel.Session) *listening {
	l := &listening{Session: session, accepted: make(chan accepted), closed: make(chan struct{})}
	go func() {
		for {
			conn, err := session.Accept()
			select {
			case l.accepted <- accepted{conn, err}:
				if err != nil {
					return
				}
			case <-l.closed: // no server takes it
				if err == nil {
					_ = conn.Close()
				}
				return
			}
		}
	}()
	return l
}

func (l *listening) Accept() (net.Conn, error) {
	select {
	case a := <-l.accepted:
		return a.conn, a.err
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *listening) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

// drain answers what still runs on a tunnel the agent moved from, every
// request to its last byte and every stream to the node, and closes the
// tunnel once nothing does; the relay sends it nothing new.
func (a *Agent) drain(ctx context.Context, s *served, server *http.Server) {
	defer func() {
		_ = server.Close()
		_ = s.session.Close()
	}()
	_ = server.Shutdown(ctx) // returns once each request's answer is written, or ctx ends
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for !s.idle() {
		select {
		case <-ctx.Done():
			return
		case <-s.session.Done():
			return
		case <-tick.C:
		}
	}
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
