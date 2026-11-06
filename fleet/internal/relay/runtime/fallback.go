package runtime

import (
	"errors"
	"io"
	"net"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// The fallback for a server that cannot reach the node's public address: its
// agent opens a stream on its tunnel and writes nodeTarget on the first line,
// and the relay passes the rest of the stream, untouched, to the node's TLS
// proxy. TLS runs end to end between the app and the node; the relay sees only
// encrypted bytes, and reaches nowhere else, so it is no open proxy.
const (
	nodeTarget     = "node"
	targetLimit    = 64 // the longest first line read
	targetDeadline = 5 * time.Second
	dialTimeout    = 10 * time.Second
)

// serveAgentStreams handles the streams a server's agent opens on its tunnel
// until the tunnel ends.
func (t Tunnels) serveAgentStreams(server types.Server, session tunnel.Session) {
	for {
		stream, err := session.Accept()
		if err != nil {
			return
		}
		go t.passToNode(server, stream)
	}
}

func (t Tunnels) passToNode(server types.Server, stream net.Conn) {
	defer stream.Close()
	_ = stream.SetReadDeadline(time.Now().Add(targetDeadline))
	target, err := readTarget(stream)
	_ = stream.SetReadDeadline(time.Time{})
	if err != nil || target != nodeTarget || t.NodeTLS == "" {
		t.Log.Warn("refused a stream from an agent", "event", "passthrough_refused", "server_id", server.ID,
			"target", target, "node_known", t.NodeTLS != "", "error", err)
		return
	}
	node, err := net.DialTimeout("tcp", t.NodeTLS, dialTimeout)
	if err != nil {
		t.Log.Warn("could not reach the node's TLS proxy", "event", "passthrough_failed", "server_id", server.ID, "error", err)
		return
	}
	defer node.Close()
	toNode, fromNode := splice(stream, node)
	t.Log.Info("passed a connection through to the node", "event", "node_passthrough", "server_id", server.ID,
		"bytes_to_node", toNode, "bytes_from_node", fromNode)
}

// readTarget reads the first line one byte at a time, so that nothing after
// it, the start of the TLS handshake, is taken from the stream.
func readTarget(r io.Reader) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for len(line) < targetLimit {
		if _, err := io.ReadFull(r, b); err != nil {
			return string(line), err
		}
		if b[0] == '\n' {
			return string(line), nil
		}
		line = append(line, b[0])
	}
	return string(line), errors.New("the first line is too long")
}

// splice copies both ways until both directions end, closing each one's
// write side as its source ends, and reports the bytes each way.
func splice(a, b net.Conn) (aToB, bToA int64) {
	done := make(chan struct{})
	go func() {
		aToB, _ = io.Copy(b, a)
		closeWrite(b)
		close(done)
	}()
	bToA, _ = io.Copy(a, b)
	closeWrite(a)
	<-done
	return aToB, bToA
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
		return
	}
	_ = c.Close() // a yamux stream's Close ends only what it sends
}
