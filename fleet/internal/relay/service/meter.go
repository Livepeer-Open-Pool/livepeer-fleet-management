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
	buckets map[bucket]int64   // requests released in a minute
	totals  map[string]Metered // by deployment, what ended since the relay started
}

// Metered is what the relay metered for one deployment since it started, to
// set beside what the node charged for it.
type Metered struct {
	Seconds  float64 // a persistent deployment's session time, open sessions' so far included
	Requests int64   // a single-shot deployment's requests, those under way included
	Sessions int64   // sessions opened
	Open     int64   // sessions open now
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
	_, again := m.open[session]
	m.open[session] = metered{deployment: d, server: server, owner: owner, start: at}
	if again {
		return
	}
	if m.totals == nil {
		m.totals = map[string]Metered{}
	}
	t := m.totals[d.ID]
	t.Sessions++
	m.totals[d.ID] = t
}

// Totals is what the relay metered for each deployment since it started, up
// to now: what ended, and what is under way so far.
func (m *Meter) Totals(now time.Time) map[string]Metered {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]Metered, len(m.totals))
	for id, t := range m.totals {
		out[id] = t
	}
	for _, s := range m.open {
		t := out[s.deployment.ID]
		t.Open++
		if s.deployment.Mode == types.Persistent {
			t.Seconds += max(now.Sub(s.start).Seconds(), 0)
		} else {
			t.Requests++
		}
		out[s.deployment.ID] = t
	}
	return out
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
	m.endLocked(session, s, at)
}

// endLocked books a session ended at at: a persistent one as its record, a
// single-shot one as a request in its instance's minute.
func (m *Meter) endLocked(session string, s metered, at time.Time) {
	d := s.deployment
	if m.totals == nil {
		m.totals = map[string]Metered{}
	}
	t := m.totals[d.ID]
	defer func() { m.totals[d.ID] = t }()
	if d.Mode == types.Persistent {
		duration := max(at.Sub(s.start).Milliseconds(), 0)
		t.Seconds += float64(duration) / 1000
		m.done = append(m.done, types.UsageRecord{RecordID: m.RelayID + ":" + session, Kind: types.SessionUsage,
			RelayID: m.RelayID, ServerID: s.server, DeploymentID: d.ID, OwnerID: s.owner, SessionID: session,
			StartedAt: stamp(s.start), EndedAt: stamp(at), DurationMs: duration, PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit,
			ValueUSD: types.SessionValue(d.PriceUSD, duration)})
		return
	}
	t.Requests++
	if m.buckets == nil {
		m.buckets = map[bucket]int64{}
	}
	m.buckets[bucket{server: s.server, owner: s.owner, deployment: d.ID, minute: at.UTC().Truncate(time.Minute), price: d.PriceUSD}]++
}

// Checkpoint is what the meter holds at at, for a relay to keep: what it
// books if the relay stops before it is taken, and each open session's
// token, to end it on the node then.
func (m *Meter) Checkpoint(at time.Time) types.MeterCheckpoint {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := types.MeterCheckpoint{At: at, Open: []types.OpenSession{}, Done: append([]types.UsageRecord{}, m.done...),
		Requests: []types.RequestCount{}}
	for session, s := range m.open {
		c.Open = append(c.Open, types.OpenSession{Session: session, Token: m.Fleet.TokenOf(session), Server: s.server, Owner: s.owner,
			Deployment: s.deployment, Start: s.start})
	}
	sort.Slice(c.Open, func(i, j int) bool { return c.Open[i].Session < c.Open[j].Session })
	for b, n := range m.buckets {
		c.Requests = append(c.Requests, types.RequestCount{Server: b.server, Owner: b.owner, Deployment: b.deployment, Minute: b.minute,
			Price: b.price, Requests: n})
	}
	return c
}

// Recover books what a stopped relay's meter held at its last checkpoint: a
// session open then ends then, as the relay knew it last; the rest is booked
// as it would have been. It answers every record, the minutes not yet over
// included. A record booked twice, from a checkpoint and from the outbox,
// has the same id, and fleet control keeps one.
func (m *Meter) Recover(c types.MeterCheckpoint) []types.UsageRecord {
	recovered := &Meter{RelayID: m.RelayID, done: append([]types.UsageRecord{}, c.Done...), buckets: map[bucket]int64{}}
	for _, r := range c.Requests {
		recovered.buckets[bucket{server: r.Server, owner: r.Owner, deployment: r.Deployment, minute: r.Minute, price: r.Price}] += r.Requests
	}
	for _, o := range c.Open {
		recovered.endLocked(o.Session, metered{deployment: o.Deployment, server: o.Server, owner: o.Owner, start: o.Start}, c.At)
	}
	return recovered.Take(c.At.Add(time.Minute + minuteGrace)) // every minute up to the checkpoint's is over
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
