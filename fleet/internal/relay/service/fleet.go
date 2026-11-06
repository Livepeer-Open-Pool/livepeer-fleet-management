package service

import (
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Errors a binding can meet.
var (
	ErrNoServer = errors.New("no server is connected for this deployment")
	ErrFull     = errors.New("every connected server of this deployment is full")
)

// Link is a server's tunnel, as the fleet needs it.
type Link interface {
	Open(ctx context.Context) (net.Conn, error)
}

// Fleet is the relay's table of connected servers and the sessions bound to
// them. It lives in memory: tunnels and sessions end with the relay anyway.
// It is safe for concurrent use.
type Fleet struct {
	Pick func(n int) int // chooses among n tied servers; random unless a test sets it

	perServer map[string]int             // deployment → sessions one server takes
	allowed   map[string]map[string]bool // server → the deployments it serves

	mu        sync.Mutex
	connected map[string]*connection // by server id
	bound     map[string]*connection // by session id
	changed   chan struct{}
}

// connection is one server's current tunnel.
type connection struct {
	server   string
	link     Link
	serves   map[string]bool
	sessions int
}

// NewFleet returns a table for these deployments and the servers allowed to
// serve them.
func NewFleet(deployments []types.Deployment, servers []types.Server) *Fleet {
	f := &Fleet{
		Pick:      rand.IntN,
		perServer: map[string]int{},
		allowed:   map[string]map[string]bool{},
		connected: map[string]*connection{},
		bound:     map[string]*connection{},
		changed:   make(chan struct{}, 1),
	}
	for _, d := range deployments {
		f.perServer[d.ID] = d.Capacity
	}
	for _, s := range servers {
		f.allowed[s.ID] = map[string]bool{}
		for _, d := range s.Deployments {
			f.allowed[s.ID][d] = true
		}
	}
	return f
}

// Connect records a server's tunnel, replacing any earlier one, and returns
// what to call when this tunnel ends. Sessions bound to a replaced tunnel are
// dropped with it.
func (f *Fleet) Connect(serverID string, link Link) (disconnect func()) {
	c := &connection{server: serverID, link: link, serves: f.allowed[serverID]}
	f.mu.Lock()
	if old := f.connected[serverID]; old != nil {
		f.unbindLocked(old)
	}
	f.connected[serverID] = c
	f.mu.Unlock()
	f.signal()
	return func() {
		f.mu.Lock()
		current := f.connected[serverID] == c
		if current {
			delete(f.connected, serverID)
			f.unbindLocked(c)
		}
		f.mu.Unlock()
		if current {
			f.signal()
		}
	}
}

func (f *Fleet) unbindLocked(c *connection) {
	for session, bound := range f.bound {
		if bound == c {
			delete(f.bound, session)
		}
	}
	c.sessions = 0
}

// Capacity is how many sessions the connected servers of a deployment take
// together. The node counts the sessions in use itself.
func (f *Fleet) Capacity(deployment string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	for _, c := range f.connected {
		if c.serves[deployment] {
			total += f.perServer[deployment]
		}
	}
	return total
}

// Bind returns the server a session goes to. The first time, it chooses the
// connected server of the deployment with the fewest sessions, breaking ties
// with Pick; after that the session stays on that server while it is
// connected.
func (f *Fleet) Bind(deployment, session string) (serverID string, link Link, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.bound[session]; c != nil {
		return c.server, c.link, nil
	}
	var fewest []*connection
	any := false
	for _, c := range f.connected {
		if !c.serves[deployment] {
			continue
		}
		any = true
		switch {
		case c.sessions >= f.perServer[deployment]:
		case len(fewest) == 0 || c.sessions < fewest[0].sessions:
			fewest = []*connection{c}
		case c.sessions == fewest[0].sessions:
			fewest = append(fewest, c)
		}
	}
	if !any {
		return "", nil, ErrNoServer
	}
	if len(fewest) == 0 {
		return "", nil, ErrFull
	}
	slices.SortFunc(fewest, func(a, b *connection) int { return strings.Compare(a.server, b.server) }) // a stable order for Pick
	c := fewest[f.Pick(len(fewest))]
	c.sessions++
	f.bound[session] = c
	return c.server, c.link, nil
}

// Link returns a connected server's current tunnel.
func (f *Fleet) Link(serverID string) (Link, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.connected[serverID]
	if c == nil {
		return nil, false
	}
	return c.link, true
}

// Release frees a session's place on its server.
func (f *Fleet) Release(session string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.bound[session]; c != nil {
		c.sessions--
		delete(f.bound, session)
	}
}

// Changed signals, once per batch of changes, that Capacity may have changed.
func (f *Fleet) Changed() <-chan struct{} { return f.changed }

func (f *Fleet) signal() {
	select {
	case f.changed <- struct{}{}:
	default: // a signal is already waiting
	}
}
