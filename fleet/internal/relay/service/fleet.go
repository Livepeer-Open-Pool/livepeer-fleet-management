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
	// OnDrop is told, once, of each session no server can serve: its server
	// left, or none could take it. It is called outside the fleet's lock.
	OnDrop func(deployment, session, token string)

	perServer map[string]int             // deployment → sessions one server takes
	allowed   map[string]map[string]bool // server → the deployments it serves

	mu        sync.Mutex
	connected map[string]*connection // by server id
	bound     map[string]*binding    // by session id
	dropped   map[string]bool        // sessions reported to OnDrop, until released
	changed   chan struct{}
}

// connection is one server's current tunnel.
type connection struct {
	server   string
	link     Link
	serves   map[string]bool
	sessions int
}

// binding is a session placed on a server.
type binding struct {
	conn                       *connection
	deployment, session, token string
}

// NewFleet returns a table for these deployments and the servers allowed to
// serve them.
func NewFleet(deployments []types.Deployment, servers []types.Server) *Fleet {
	f := &Fleet{
		Pick:      rand.IntN,
		perServer: map[string]int{},
		allowed:   map[string]map[string]bool{},
		connected: map[string]*connection{},
		bound:     map[string]*binding{},
		dropped:   map[string]bool{},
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
// what to call when this tunnel ends. Sessions bound to a replaced or ended
// tunnel are dropped with it.
func (f *Fleet) Connect(serverID string, link Link) (disconnect func()) {
	c := &connection{server: serverID, link: link, serves: f.allowed[serverID]}
	f.mu.Lock()
	var lost []*binding
	if old := f.connected[serverID]; old != nil {
		lost = f.unbindLocked(old)
	}
	f.connected[serverID] = c
	f.mu.Unlock()
	f.drop(lost...)
	f.signal()
	return func() {
		f.mu.Lock()
		current := f.connected[serverID] == c
		var lost []*binding
		if current {
			delete(f.connected, serverID)
			lost = f.unbindLocked(c)
		}
		f.mu.Unlock()
		if current {
			f.drop(lost...)
			f.signal()
		}
	}
}

// unbindLocked removes c's bindings and returns them, marked dropped.
func (f *Fleet) unbindLocked(c *connection) []*binding {
	var lost []*binding
	for session, b := range f.bound {
		if b.conn == c {
			delete(f.bound, session)
			f.dropped[session] = true
			lost = append(lost, b)
		}
	}
	c.sessions = 0
	return lost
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
// connected. A session no server can take is dropped.
func (f *Fleet) Bind(deployment, session, token string) (serverID string, link Link, err error) {
	f.mu.Lock()
	if b := f.bound[session]; b != nil {
		if b.token == "" {
			b.token = token
		}
		f.mu.Unlock()
		return b.conn.server, b.conn.link, nil
	}
	c, err := f.chooseLocked(deployment)
	if err != nil {
		first := !f.dropped[session]
		f.dropped[session] = true
		f.mu.Unlock()
		if first {
			f.drop(&binding{deployment: deployment, session: session, token: token})
		}
		return "", nil, err
	}
	c.sessions++
	f.bound[session] = &binding{conn: c, deployment: deployment, session: session, token: token}
	f.mu.Unlock()
	return c.server, c.link, nil
}

func (f *Fleet) chooseLocked(deployment string) (*connection, error) {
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
		return nil, ErrNoServer
	}
	if len(fewest) == 0 {
		return nil, ErrFull
	}
	slices.SortFunc(fewest, func(a, b *connection) int { return strings.Compare(a.server, b.server) }) // a stable order for Pick
	return fewest[f.Pick(len(fewest))], nil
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

// ServerOf returns the server a session is bound to.
func (f *Fleet) ServerOf(session string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b := f.bound[session]; b != nil {
		return b.conn.server, true
	}
	return "", false
}

// Release frees a session's place on its server, once the node has ended it.
func (f *Fleet) Release(session string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b := f.bound[session]; b != nil {
		b.conn.sessions--
		delete(f.bound, session)
	}
	delete(f.dropped, session)
}

// Changed signals, once per batch of changes, that Capacity may have changed.
func (f *Fleet) Changed() <-chan struct{} { return f.changed }

func (f *Fleet) signal() {
	select {
	case f.changed <- struct{}{}:
	default: // a signal is already waiting
	}
}

func (f *Fleet) drop(lost ...*binding) {
	if f.OnDrop == nil {
		return
	}
	for _, b := range lost {
		f.OnDrop(b.deployment, b.session, b.token)
	}
}
