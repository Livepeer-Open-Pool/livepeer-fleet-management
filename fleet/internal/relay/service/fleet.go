package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Errors a binding can meet.
var (
	ErrNoServer = errors.New("no server is connected for this deployment")
	ErrFull     = errors.New("every connected server of this deployment is full")
)

// Link is a server's tunnel, as the fleet needs it. A link that is also an
// io.Closer is closed when its server is removed or its credential replaced.
type Link interface {
	Open(ctx context.Context) (net.Conn, error)
}

// Fleet is the relay's table of what it serves (the catalog, from fleet
// control), the servers connected to it, and the sessions bound to them. It
// lives in memory: tunnels and sessions end with the relay anyway. It is safe
// for concurrent use.
type Fleet struct {
	Pick func(n int) int // chooses among n tied servers; random unless a test sets it
	// OnDrop is told, once, of each session no server can serve: its server
	// left, or none could take it. It is called outside the fleet's lock.
	OnDrop func(deployment, session, token string)

	mu          sync.Mutex
	revision    int64
	deployments map[string]types.Deployment
	servers     map[string]types.Server
	inRotation  map[string]map[string]bool // server → those it takes new sessions for
	byHash      map[string]string          // credential SHA-256 → server
	connected   map[string]*connection     // by server id
	bound       map[string]*binding        // by session id
	dropped     map[string]bool            // sessions reported to OnDrop, until released
	joins       uint64                     // numbers each tunnel, so a reconnection is told apart
	changed     chan struct{}
	loaded      chan struct{} // closed by the first Update
	loadedOnce  sync.Once
}

// connection is one server's current tunnel, and the credential it opened
// it with.
type connection struct {
	server, hash string
	link         Link
	sessions     int            // every session bound to the server
	instance     map[string]int // deployment → the sessions bound to its instance here
	number       uint64         // which tunnel of the relay's this is
	agentImage   string         // what its agent said it runs; empty until it says
}

// binding is a session placed on a server.
type binding struct {
	conn                       *connection
	deployment, session, token string
}

// NewFleet returns a table serving these deployments and servers; with none,
// it serves nothing until its first Update.
func NewFleet(deployments []types.Deployment, servers []types.Server) *Fleet {
	f := &Fleet{
		Pick:        rand.IntN,
		revision:    -1,
		deployments: map[string]types.Deployment{},
		servers:     map[string]types.Server{},
		inRotation:  map[string]map[string]bool{},
		byHash:      map[string]string{},
		connected:   map[string]*connection{},
		bound:       map[string]*binding{},
		dropped:     map[string]bool{},
		changed:     make(chan struct{}, 1),
		loaded:      make(chan struct{}),
	}
	if deployments != nil || servers != nil {
		f.Update(types.Catalog{Revision: 0, Deployments: deployments, Servers: servers})
	}
	return f
}

// Update replaces what the relay serves. A connected server that the catalog
// no longer lists, or lists with another credential, is disconnected at once,
// and its sessions dropped.
func (f *Fleet) Update(c types.Catalog) {
	f.mu.Lock()
	f.revision = c.Revision
	f.deployments = make(map[string]types.Deployment, len(c.Deployments))
	for _, d := range c.Deployments {
		f.deployments[d.ID] = d
	}
	f.servers = make(map[string]types.Server, len(c.Servers))
	f.inRotation = make(map[string]map[string]bool, len(c.Servers))
	f.byHash = make(map[string]string, len(c.Servers))
	for _, s := range c.Servers {
		f.servers[s.ID] = s
		f.byHash[s.CredentialSHA256] = s.ID
		f.inRotation[s.ID] = map[string]bool{}
		for _, d := range s.InRotation {
			f.inRotation[s.ID][d] = true
		}
	}
	var lost []*binding
	var closing []Link
	for id, conn := range f.connected {
		if s, ok := f.servers[id]; ok && s.CredentialSHA256 == conn.hash {
			continue
		}
		delete(f.connected, id)
		lost = append(lost, f.unbindLocked(conn)...)
		closing = append(closing, conn.link)
	}
	f.mu.Unlock()
	for _, l := range closing {
		if c, ok := l.(io.Closer); ok {
			_ = c.Close()
		}
	}
	f.drop(lost...)
	f.signal()
	f.loadedOnce.Do(func() { close(f.loaded) })
}

// Loaded is closed once the fleet has had its first catalog.
func (f *Fleet) Loaded() <-chan struct{} { return f.loaded }

// Revision is the catalog's revision, or -1 before the first.
func (f *Fleet) Revision() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.revision
}

// Deployments are the deployments the relay serves, in id order.
func (f *Fleet) Deployments() []types.Deployment {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]types.Deployment, 0, len(f.deployments))
	for _, d := range f.deployments {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b types.Deployment) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// Deployment returns one deployment the relay serves.
func (f *Fleet) Deployment(id string) (types.Deployment, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.deployments[id]
	return d, ok
}

// Server returns one server the catalog lists.
func (f *Fleet) Server(id string) (types.Server, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[id]
	return s, ok
}

// Authorize finds the server a credential belongs to, and the credential's
// SHA-256, which Join takes.
func (f *Fleet) Authorize(credential string) (server, credentialSHA256 string, ok bool) {
	if credential == "" {
		return "", "", false
	}
	sum := sha256.Sum256([]byte(credential))
	hash := hex.EncodeToString(sum[:])
	f.mu.Lock()
	defer f.mu.Unlock()
	server, ok = f.byHash[hash]
	return server, hash, ok
}

// Join records a server's tunnel, opened with the credential whose SHA-256
// is given, replacing any earlier tunnel of that server. It refuses, false, a
// server the catalog no longer lists with that credential. It returns what to
// call when this tunnel ends.
func (f *Fleet) Join(serverID, credentialSHA256 string, link Link) (disconnect func(), ok bool) {
	return f.join(serverID, credentialSHA256, link, false)
}

func (f *Fleet) join(serverID, credentialSHA256 string, link Link, onlyIdle bool) (disconnect func(), ok bool) {
	c := &connection{server: serverID, hash: credentialSHA256, link: link}
	f.mu.Lock()
	if s, known := f.servers[serverID]; !known || s.CredentialSHA256 != credentialSHA256 {
		f.mu.Unlock()
		return func() {}, false
	}
	if old := f.connected[serverID]; onlyIdle && old != nil && old.sessions > 0 {
		f.mu.Unlock()
		return func() {}, false
	}
	f.joins++
	c.number = f.joins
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
	}, true
}

// Connect records a known server's tunnel under its current credential.
func (f *Fleet) Connect(serverID string, link Link) (disconnect func()) {
	f.mu.Lock()
	hash := f.servers[serverID].CredentialSHA256
	f.mu.Unlock()
	disconnect, _ = f.Join(serverID, hash, link)
	return disconnect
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
	c.sessions, c.instance = 0, nil
	return lost
}

// Capacity is how many sessions the connected servers in rotation for a
// deployment take together. The node counts the sessions in use itself.
func (f *Fleet) Capacity(deployment string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	total := 0
	for _, c := range f.connected {
		if f.inRotation[c.server][deployment] {
			total += f.capacityLocked(c.server, deployment)
		}
	}
	return total
}

// capacityLocked is the most sessions a server's instance of a deployment
// takes: its cap in fleet control, or its deployment's capacity.
func (f *Fleet) capacityLocked(server, deployment string) int {
	if capacity := f.servers[server].Capacities[deployment]; capacity > 0 {
		return capacity
	}
	return f.deployments[deployment].Capacity
}

// Bind returns the server a session goes to. The first time, it chooses the
// connected server in rotation for the deployment whose instance of it holds
// the fewest sessions, breaking ties with Pick; after that the session stays on that server while
// it is connected, in rotation or not. A session no server can take is
// dropped.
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
	if c.instance == nil {
		c.instance = map[string]int{}
	}
	c.instance[deployment]++
	f.bound[session] = &binding{conn: c, deployment: deployment, session: session, token: token}
	f.mu.Unlock()
	return c.server, c.link, nil
}

func (f *Fleet) chooseLocked(deployment string) (*connection, error) {
	var fewest []*connection
	any := false
	for _, c := range f.connected {
		if !f.inRotation[c.server][deployment] {
			continue
		}
		any = true
		// An instance's sessions, not its server's: capacity is advertised
		// per instance, and the node sends as many as it was told.
		switch held := c.instance[deployment]; {
		case held >= f.capacityLocked(c.server, deployment):
		case len(fewest) == 0 || held < fewest[0].instance[deployment]:
			fewest = []*connection{c}
		case held == fewest[0].instance[deployment]:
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

// Testable is an instance connected here whose deployment has a test.
type Testable struct {
	Server, Deployment string
	Test               apptest.Test
	Link               Link
	Tunnel             uint64 // changes when the server connects again
	InRotation         bool
}

// Testables are the instances connected here whose deployments have a test,
// in rotation or not.
func (f *Fleet) Testables() []Testable {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Testable
	for id, c := range f.connected {
		for _, d := range f.servers[id].Deployments {
			if dep, ok := f.deployments[d]; ok && dep.Test.Defined() {
				out = append(out, Testable{Server: id, Deployment: d, Test: dep.Test, Link: c.link, Tunnel: c.number,
					InRotation: f.inRotation[id][d]})
			}
		}
	}
	return out
}

// Deliverable is a server connected here, and the desired state its agent
// is to run.
type Deliverable struct {
	Server string
	Link   Link
	Tunnel uint64 // changes when the server connects again
	State  desired.Signed
}

// Deliverables are the servers connected here that fleet control has
// signed a desired state for.
func (f *Fleet) Deliverables() []Deliverable {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Deliverable
	for id, c := range f.connected {
		if state := f.servers[id].DesiredState; state.Generation != "" {
			out = append(out, Deliverable{Server: id, Link: c.link, Tunnel: c.number, State: state})
		}
	}
	return out
}

// SetAgentImage keeps what the agent on a server's tunnel said it runs. An
// answer from a tunnel since replaced is dropped; an agent that says
// nothing leaves what it said before.
func (f *Fleet) SetAgentImage(serverID string, tunnel uint64, image string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.connected[serverID]; c != nil && c.number == tunnel && image != "" {
		c.agentImage = image
	}
}

// Statuses are the servers connected here and their sessions, in id order.
func (f *Fleet) Statuses() []types.ServerStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]types.ServerStatus, 0, len(f.connected))
	byConnection := make(map[*connection]map[string]int, len(f.connected))
	for _, b := range f.bound {
		if byConnection[b.conn] == nil {
			byConnection[b.conn] = map[string]int{}
		}
		byConnection[b.conn][b.deployment]++
	}
	for id, c := range f.connected {
		instances := byConnection[c]
		if instances == nil {
			instances = map[string]int{}
		}
		out = append(out, types.ServerStatus{ServerID: id, Sessions: c.sessions, Instances: instances, AgentImage: c.agentImage})
	}
	slices.SortFunc(out, func(a, b types.ServerStatus) int { return strings.Compare(a.ServerID, b.ServerID) })
	return out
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

// TokenOf is the token the node gave a bound session, with which a runner
// stops it; empty when it never arrived.
func (f *Fleet) TokenOf(session string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b := f.bound[session]; b != nil {
		return b.token
	}
	return ""
}

// Release frees a session's place on its server, once the node has ended it.
func (f *Fleet) Release(session string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b := f.bound[session]; b != nil {
		b.conn.sessions--
		b.conn.instance[b.deployment]--
		delete(f.bound, session)
	}
	delete(f.dropped, session)
}

// Changed signals, once per batch of changes, that what the relay registers
// may have changed: servers came or went, or the catalog changed.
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
