package runtime_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/runtime"
)

// listen runs the agent's fallback listener with open, returning its address.
func listen(t *testing.T, open func(context.Context) (net.Conn, error)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); l.Close() })
	go runtime.ServeNodeFallback(ctx, l, open, quiet())
	return l.Addr().String()
}

func TestAConnectionToTheNodesHostnameGoesThroughTheTunnel(t *testing.T) {
	addr := listen(t, func(context.Context) (net.Conn, error) {
		agentEnd, relayEnd := net.Pipe()
		go func() { defer relayEnd.Close(); _, _ = io.Copy(relayEnd, relayEnd) }() // the node, echoing
		return agentEnd, nil
	})
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = io.WriteString(c, "client hello")
	got := make([]byte, len("client hello"))
	if _, err := io.ReadFull(c, got); err != nil || string(got) != "client hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestAConnectionIsClosedWhenNoTunnelIsOpen(t *testing.T) {
	addr := listen(t, func(context.Context) (net.Conn, error) { return nil, errors.New("no tunnel to the relay") })
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	n, err := c.Read(make([]byte, 1))
	var timeout net.Error
	if err == nil || (errors.As(err, &timeout) && timeout.Timeout()) {
		t.Fatalf("want the connection closed, got %d bytes and %v", n, err)
	}
}
