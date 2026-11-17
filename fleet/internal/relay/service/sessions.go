package service

import (
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

// Sessions follows the sessions the node opens on a relay's deployments. It
// is safe for concurrent use.
//
// The node tells of its sessions in o2r events, trickle segments that a
// reader which falls behind skips, so any reserved or released can be lost.
// A request for a session not yet reserved opens it (Bind), a single-shot
// session ends once its request is answered (Answered), and each heartbeat's
// answer, which lists the node's live sessions, ends those whose release
// never came (Reconcile).
type Sessions struct {
	// OnEvent is told of each event for a session bound to a server, with
	// that server, after the session is bound and before it is freed.
	OnEvent func(deployment, server string, e nodetypes.SessionEvent)
	// Meter, when set, turns the sessions bound here into usage.
	Meter *Meter
	// Now is the relay's clock; time.Now when nil.
	Now func() time.Time

	fleet  *Fleet
	prefix string // the relay's app ids are prefix + deployment id
	log    *slog.Logger
	mu     sync.Mutex
	open   map[string]opened    // session id → its app, and when it was reserved
	ended  map[string]time.Time // sessions ended lately, by when, so late events change nothing
	lost   map[string]lostAt    // sessions a stopped relay held, until the node lets them go
}

// ErrEnded refuses a request for a session the relay ended when it started
// again: it held the session when it stopped, and has booked it.
var ErrEnded = errors.New("the session ended when its relay restarted")

// lostAt is a lost session's app, and when the relay started refusing it.
type lostAt struct {
	app string
	at  time.Time
}

// endedFor is how long an ended session is remembered: far longer than an
// o2r reader lags.
const endedFor = 10 * time.Minute

// NewSessions returns an empty session table for the relay relayID, binding
// and freeing sessions in fleet.
func NewSessions(fleet *Fleet, relayID string, log *slog.Logger) *Sessions {
	return &Sessions{fleet: fleet, prefix: relayID + "-", log: log, open: map[string]opened{}, ended: map[string]time.Time{},
		lost: map[string]lostAt{}}
}

func (s *Sessions) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Observe records one session event from the node. A reserved session is
// bound to a server now, unless its first request got there first; a released
// one frees its place. The duration of a released session comes from the
// node's own timestamps. Events for a session that ended lately change
// nothing. Session tokens are credentials and are never logged.
func (s *Sessions) Observe(e nodetypes.SessionEvent) {
	deployment, ours := strings.CutPrefix(e.AppID, s.prefix)
	s.mu.Lock()
	if e.Kind == nodetypes.Released {
		delete(s.lost, e.Session) // the node has let it go: no request for it can come
	}
	if _, ended := s.ended[e.Session]; ended {
		s.mu.Unlock()
		return
	}
	_, known := s.open[e.Session]
	if e.Kind == nodetypes.Reserved && !known {
		s.open[e.Session] = opened{app: e.AppID, at: e.At, seen: s.now()}
	}
	s.mu.Unlock()
	switch e.Kind {
	case nodetypes.Reserved:
		if ours {
			// A request finding no server answers for itself.
			if server, _, err := s.fleet.Bind(deployment, e.Session, e.Token); err == nil && !known {
				s.opened(deployment, server, e)
			}
		}
		if !known {
			s.log.Info("session reserved", "event", "session_reserved", "app_id", e.AppID, "session_id", e.Session)
		}
	case nodetypes.Released:
		if server, ok := s.fleet.ServerOf(e.Session); ok && ours {
			s.tell(deployment, server, e)
		}
		if s.Meter != nil {
			s.Meter.Released(e.Session, e.At)
		}
		s.fleet.Release(e.Session)
		attrs := []any{"event", "session_released", "app_id", e.AppID, "session_id", e.Session}
		s.mu.Lock()
		if start, ok := s.open[e.Session]; ok {
			attrs = append(attrs, "duration_ms", e.At.Sub(start.at).Milliseconds())
			delete(s.open, e.Session)
		}
		s.ended[e.Session] = s.now()
		s.mu.Unlock()
		s.log.Info("session released", attrs...)
	}
}

// opened tells the app and the meter of a session bound now.
func (s *Sessions) opened(deployment, server string, e nodetypes.SessionEvent) {
	s.tell(deployment, server, e)
	if s.Meter != nil {
		s.Meter.Reserved(deployment, e.Session, server, e.At)
	}
}

// Bind places a session for a request through the relay. When the node's
// reserved has not come, late or lost, the session opens here as a reserved
// would open it, so its usage is metered either way.
func (s *Sessions) Bind(deployment, session, token string) (string, Link, error) {
	s.mu.Lock()
	_, lost := s.lost[session]
	s.mu.Unlock()
	if lost {
		return "", nil, ErrEnded
	}
	server, link, err := s.fleet.Bind(deployment, session, token)
	if err != nil {
		return server, link, err
	}
	at := s.now()
	s.mu.Lock()
	_, known := s.open[session]
	if !known {
		s.open[session] = opened{app: s.prefix + deployment, at: at, seen: at}
	}
	s.mu.Unlock()
	if !known {
		s.opened(deployment, server, nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: s.prefix + deployment, Session: session,
			Token: token, At: at})
		s.log.Info("session reserved", "event", "session_reserved", "app_id", s.prefix+deployment, "session_id", session, "by", "request")
	}
	return server, link, nil
}

// Lose refuses a deployment's session from now on: one a relay held when it
// stopped, and booked when it started again. Bound afresh it would be
// metered a second time under the record id already booked. It is refused
// until the node releases it, or a heartbeat's answer no longer lists it.
func (s *Sessions) Lose(deployment, session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lost[session] = lostAt{app: s.prefix + deployment, at: s.now()}
}

// Answered ends a single-shot session once the relay has answered its one
// request, as the node's released would: that may come late, or not at all,
// and then changes nothing.
func (s *Sessions) Answered(deployment, session string) {
	s.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: s.prefix + deployment, Session: session, At: s.now()})
}

// Reconcile ends, as released now, the open sessions of each app in listed
// that the node no longer lists: their release was lost. It forgets the lost
// sessions the node no longer lists, too (Lose). listed is a
// heartbeat answer's live sessions per app, for a heartbeat sent at sent;
// sessions first seen after sent are kept, as the node may not have listed
// them yet, and apps the answer leaves out are not touched. It answers how
// many sessions it ended.
func (s *Sessions) Reconcile(listed map[string][]string, sent time.Time) int {
	now := s.now()
	live := map[string]bool{}
	for _, sessions := range listed {
		for _, id := range sessions {
			live[id] = true
		}
	}
	s.mu.Lock()
	var lost []nodetypes.SessionEvent
	for session, o := range s.open {
		if _, reported := listed[o.app]; reported && !live[session] && o.seen.Before(sent) {
			lost = append(lost, nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: o.app, Session: session, At: now})
		}
	}
	for session, at := range s.ended {
		if now.Sub(at) > endedFor {
			delete(s.ended, session)
		}
	}
	for session, l := range s.lost {
		if !live[session] && l.at.Before(sent) {
			delete(s.lost, session)
		}
	}
	s.mu.Unlock()
	for _, e := range lost {
		s.Observe(e)
	}
	if len(lost) > 0 {
		s.log.Warn("the node no longer lists sessions whose release never came; they end now", "event", "sessions_reconciled",
			"sessions", len(lost))
	}
	return len(lost)
}

// opened is a session reserved and not yet released: its app, when the node
// reserved it, and when this relay first saw it, by its own clock.
type opened struct {
	app  string
	at   time.Time
	seen time.Time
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
