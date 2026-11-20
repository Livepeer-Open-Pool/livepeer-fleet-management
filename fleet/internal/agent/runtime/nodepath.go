package runtime

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"
)

// reachWithin is how long the node has to take a connection for a server to
// count as reaching it.
const reachWithin = 3 * time.Second

// NodePath is this server's way to the node's public address: whether the
// server reaches it, and the fallback listener for when it does not. The
// listener is on the agent's own container, which publishes no port, so only
// the apps whose networks the agent has joined reach it.
type NodePath struct {
	// Open opens a stream to the node through the tunnel. The agent's
	// tunnel is made after its apps are started, so it may be given later,
	// with Use; until then nothing is carried.
	Open func(context.Context) (net.Conn, error)
	// Listen listens on a port of the agent's container; nil listens on
	// every address of it.
	Listen func(port int) (net.Listener, error)
	Log    *slog.Logger

	mu   sync.Mutex
	port int
	stop func() // ends the listener on port; nil when there is none
}

// Reaches says whether the node takes a connection from here at address
// within reachWithin. An agent's container is on the server's own network,
// as its apps' are.
func (n *NodePath) Reaches(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, reachWithin)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Carry listens on port and carries each connection to the node through the
// tunnel, until Stop. Asked again for the port it listens on, it does
// nothing; asked for another, it moves.
func (n *NodePath) Carry(port int) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.stop != nil && n.port == port {
		return nil
	}
	listen := n.Listen
	if listen == nil {
		listen = func(port int) (net.Listener, error) { return net.Listen("tcp", ":"+strconv.Itoa(port)) }
	}
	l, err := listen(port)
	if err != nil {
		return err
	}
	if n.stop != nil {
		n.stop()
	}
	ctx, cancel := context.WithCancel(context.Background())
	// The listener is closed here, at once, and not when the server of it
	// notices: after Stop nothing answers for the node.
	n.port, n.stop = port, func() { cancel(); _ = l.Close() }
	go ServeNodeFallback(ctx, l, n.open, n.Log)
	return nil
}

// Use gives the way to open a stream to the node through the tunnel.
func (n *NodePath) Use(open func(context.Context) (net.Conn, error)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Open = open
}

func (n *NodePath) open(ctx context.Context) (net.Conn, error) {
	n.mu.Lock()
	open := n.Open
	n.mu.Unlock()
	if open == nil {
		return nil, errors.New("the agent has no tunnel yet")
	}
	return open(ctx)
}

// Stop ends what Carry began, if anything.
func (n *NodePath) Stop() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.stop != nil {
		n.stop()
		n.port, n.stop = 0, nil
	}
}
