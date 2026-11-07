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
	open   map[string]time.Time // session id → when it was reserved
}

// NewSessions returns an empty session table for the relay relayID, binding
// and freeing sessions in fleet.
func NewSessions(fleet *Fleet, relayID string, log *slog.Logger) *Sessions {
	return &Sessions{fleet: fleet, prefix: relayID + "-", log: log, open: map[string]time.Time{}}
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
		s.open[e.Session] = e.At
		s.log.Info("session reserved", "event", "session_reserved", "app_id", e.AppID, "session_id", e.Session)
	case nodetypes.Released:
		attrs := []any{"event", "session_released", "app_id", e.AppID, "session_id", e.Session}
		if start, ok := s.open[e.Session]; ok {
			attrs = append(attrs, "duration_ms", e.At.Sub(start).Milliseconds())
			delete(s.open, e.Session)
		}
		s.log.Info("session released", attrs...)
	}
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
