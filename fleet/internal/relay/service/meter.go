package service

import (
	"sort"
	"sync"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// minuteGrace is how long after its minute a single-shot bucket waits for
// releases still on their way.
const minuteGrace = 5 * time.Second

// Meter turns the sessions the relay serves into usage records, at the price
// agreed when each session was reserved: a persistent session is worth its
// duration at its hourly price; a single-shot deployment's requests are
// counted per instance per minute, at their price per request. Times are the
// node's, from its session events. It is safe for concurrent use.
type Meter struct {
	Fleet   *Fleet
	RelayID string

	mu      sync.Mutex
	open    map[string]metered // by session
	done    []types.UsageRecord
	buckets map[bucket]int64 // requests released in a minute
}

// metered is a reserved session and what it was agreed at.
type metered struct {
	deployment types.Deployment
	server     string
	owner      string
	start      time.Time
}

// bucket is one instance's single-shot requests in one minute, at one price.
type bucket struct {
	server, owner, deployment string
	minute                    time.Time
	price                     string
}

// Reserved starts metering a session the relay bound to server.
func (m *Meter) Reserved(deployment, session, server string, at time.Time) {
	d, ok := m.Fleet.Deployment(deployment)
	if !ok {
		return
	}
	owner := "operator"
	if s, ok := m.Fleet.Server(server); ok {
		owner = s.Owner()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.open == nil {
		m.open = map[string]metered{}
	}
	m.open[session] = metered{deployment: d, server: server, owner: owner, start: at}
}

// Released ends a session's metering: a persistent one becomes a record;
// a single-shot one counts in its instance's minute.
func (m *Meter) Released(session string, at time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.open[session]
	if !ok {
		return
	}
	delete(m.open, session)
	d := s.deployment
	if d.Mode == types.Persistent {
		duration := max(at.Sub(s.start).Milliseconds(), 0)
		m.done = append(m.done, types.UsageRecord{RecordID: m.RelayID + ":" + session, Kind: types.SessionUsage,
			RelayID: m.RelayID, ServerID: s.server, DeploymentID: d.ID, OwnerID: s.owner, SessionID: session,
			StartedAt: stamp(s.start), EndedAt: stamp(at), DurationMs: duration, PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit,
			ValueUSD: types.SessionValue(d.PriceUSD, duration)})
		return
	}
	if m.buckets == nil {
		m.buckets = map[bucket]int64{}
	}
	m.buckets[bucket{server: s.server, owner: s.owner, deployment: d.ID, minute: at.UTC().Truncate(time.Minute), price: d.PriceUSD}]++
}

// Take returns the records finished by now: every session released, and
// every minute of requests over, a few seconds since, at now.
func (m *Meter) Take(now time.Time) []types.UsageRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.done
	m.done = nil
	for b, n := range m.buckets {
		end := b.minute.Add(time.Minute)
		if now.Sub(end) < minuteGrace {
			continue
		}
		delete(m.buckets, b)
		out = append(out, types.UsageRecord{RecordID: m.RelayID + ":" + b.server + ":" + b.deployment + ":" + stamp(b.minute) + ":" + b.price,
			Kind: types.RequestsUsage, RelayID: m.RelayID, ServerID: b.server, DeploymentID: b.deployment, OwnerID: b.owner,
			StartedAt: stamp(b.minute), EndedAt: stamp(end), Requests: n, PriceUSD: b.price, PriceUnit: types.PerRequest,
			ValueUSD: types.RequestsValue(b.price, n)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].EndedAt < out[j].EndedAt })
	return out
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
