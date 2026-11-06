// Package service is what a fleet agent does: keep its server's tunnel to
// its relay open, and serve what the relay sends over it.
package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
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

	dial    func(ctx context.Context) (tunnel.Session, error)
	handler http.Handler
	log     *slog.Logger
}

// New returns an agent that opens tunnels with dial and serves their
// requests with handler.
func New(dial func(ctx context.Context) (tunnel.Session, error), handler http.Handler, log *slog.Logger) *Agent {
	return &Agent{Sleep: sleep, Now: time.Now, dial: dial, handler: handler, log: log}
}

// Run keeps the tunnel open until ctx ends, dialing again whenever it fails
// or ends. A credential the relay refuses is retried too: the operator may
// fix it on the relay's side.
func (a *Agent) Run(ctx context.Context) error {
	backoff := minBackoff
	for ctx.Err() == nil {
		session, err := a.dial(ctx)
		if err != nil {
			a.logFailure(ctx, err, backoff)
		} else {
			started := a.Now()
			a.log.Info("tunnel open", "event", "tunnel_open")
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

func (a *Agent) logFailure(ctx context.Context, err error, backoff time.Duration) {
	if ctx.Err() != nil {
		return
	}
	var refused *tunnel.Refused
	if errors.As(err, &refused) {
		a.log.Warn("the relay refused the tunnel", "event", "tunnel_refused", "status", refused.Status,
			"reason", refused.Message, "retry_in", backoff.String())
		return
	}
	a.log.Warn("could not open the tunnel", "event", "tunnel_failed", "error", err, "retry_in", backoff.String())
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
