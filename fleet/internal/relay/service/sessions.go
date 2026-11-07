package service

import (
	"log/slog"
	"strings"
	"sync"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

// Sessions follows the sessions the node opens on a relay's deployments. It
// is safe for concurrent use.
type Sessions struct {
	// OnEvent is told of each event for a session bound to a server, with
	// that server, after the session is bound and before it is freed.
	OnEvent func(deployment, server string, e nodetypes.SessionEvent)
	// Meter, when set, turns the sessions bound here into usage.
	Meter *Meter

	fleet  *Fleet
	prefix string // the relay's app ids are prefix + deployment id
	log    *slog.Logger
	mu     sync.Mutex
	open   map[string]opened // session id → its app, and when it was reserved
}

// NewSessions returns an empty session table for the relay relayID, binding
// and freeing sessions in fleet.
func NewSessions(fleet *Fleet, relayID string, log *slog.Logger) *Sessions {
	return &Sessions{fleet: fleet, prefix: relayID + "-", log: log, open: map[string]opened{}}
}

// Observe records one session event from the node. A reserved session is
// bound to a server now, unless its first request got there first; a released
// one frees its place. The duration of a released session comes from the
// node's own timestamps. Session tokens are credentials and are never logged.
func (s *Sessions) Observe(e nodetypes.SessionEvent) {
	deployment, ours := strings.CutPrefix(e.AppID, s.prefix)
	switch e.Kind {
	case nodetypes.Reserved:
		if ours {
			// A request finding no server answers for itself.
			if server, _, err := s.fleet.Bind(deployment, e.Session, e.Token); err == nil {
				s.tell(deployment, server, e)
				if s.Meter != nil {
					s.Meter.Reserved(deployment, e.Session, server, e.At)
				}
			}
		}
	case nodetypes.Released:
		if server, ok := s.fleet.ServerOf(e.Session); ok && ours {
			s.tell(deployment, server, e)
		}
		if s.Meter != nil {
			s.Meter.Released(e.Session, e.At)
		}
		s.fleet.Release(e.Session)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch e.Kind {
	case nodetypes.Reserved:
		s.open[e.Session] = opened{app: e.AppID, at: e.At}
		s.log.Info("session reserved", "event", "session_reserved", "app_id", e.AppID, "session_id", e.Session)
	case nodetypes.Released:
		attrs := []any{"event", "session_released", "app_id", e.AppID, "session_id", e.Session}
		if start, ok := s.open[e.Session]; ok {
			attrs = append(attrs, "duration_ms", e.At.Sub(start.at).Milliseconds())
			delete(s.open, e.Session)
		}
		s.log.Info("session released", attrs...)
	}
}

// opened is a session reserved and not yet released.
type opened struct {
	app string
	at  time.Time
}

// EndAll releases every open session at at, as the node would have: for a
// node that restarted, which forgets its sessions and never releases them.
// Each one's usage ends then, and its server's place is freed.
func (s *Sessions) EndAll(at time.Time) int {
	s.mu.Lock()
	ended := make([]nodetypes.SessionEvent, 0, len(s.open))
	for session, o := range s.open {
		ended = append(ended, nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: o.app, Session: session, At: at})
	}
	s.mu.Unlock()
	for _, e := range ended {
		s.Observe(e)
	}
	return len(ended)
}

// Open counts the sessions reserved and not yet released.
func (s *Sessions) Open() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.open)
}

func (s *Sessions) tell(deployment, server string, e nodetypes.SessionEvent) {
	if s.OnEvent != nil {
		s.OnEvent(deployment, server, e)
	}
}
