package service

import (
	"log/slog"
	"sync"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

// Sessions follows the sessions the node opens on a relay's deployments. It
// is safe for concurrent use.
type Sessions struct {
	log  *slog.Logger
	mu   sync.Mutex
	open map[string]time.Time // session id → when it was reserved
}

// NewSessions returns an empty session table.
func NewSessions(log *slog.Logger) *Sessions {
	return &Sessions{log: log, open: map[string]time.Time{}}
}

// Observe records one session event from the node. The duration of a released
// session comes from the node's own timestamps. Session tokens are
// credentials and are never logged.
func (s *Sessions) Observe(e nodetypes.SessionEvent) {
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
