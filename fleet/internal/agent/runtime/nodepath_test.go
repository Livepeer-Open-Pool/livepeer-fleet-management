package runtime_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/runtime"
)

// refusing is an address on this host that refuses connections for as long
// as the test runs: bound, so nothing else is given it, and not listening.
func refusing(t *testing.T) string {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	bound, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("127.0.0.1:%d", bound.(*syscall.SockaddrInet4).Port)
}

func TestAServerReachesANodeThatAnswersAndNotOneThatDoesNot(t *testing.T) {
	answering, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer answering.Close()
	// The tests' node is on this host's loopback, which is not the agent's
	// own address here.
	path := &runtime.NodePath{Log: quiet(), Own: func() []net.IP { return nil }}
	ctx := context.Background()
	if !path.Reaches(ctx, answering.Addr().String()) {
		t.Error("a node that takes the connection is reached")
	}
	if path.Reaches(ctx, refusing(t)) {
		t.Error("a node that refuses the connection is not reached")
	}
	if path.Reaches(ctx, "no-such-node.invalid:443") {
		t.Error("a name that does not resolve is not reached")
	}
}

// On a network where the agent answers for the node, the node's name is the
// agent's own: a connection there is one to itself, and says nothing of the
// node. An agent that took it for the node would stop carrying at its next
// state, and start again at the one after.
func TestAnAgentThatAnswersForTheNodeDoesNotTakeItselfForTheNode(t *testing.T) {
	itself, err := net.Listen("tcp", "127.0.0.1:0") // the agent's own listener
	if err != nil {
		t.Fatal(err)
	}
	defer itself.Close()
	path := &runtime.NodePath{Log: quiet(), Own: func() []net.IP { return []net.IP{net.IPv4(127, 0, 0, 1)} }}
	if path.Reaches(context.Background(), itself.Addr().String()) {
		t.Fatal("the agent took its own listener for the node")
	}
	// By default the agent's own addresses are those of its container.
	if (&runtime.NodePath{Log: quiet()}).Reaches(context.Background(), itself.Addr().String()) {
		t.Fatal("this host's loopback is one of its own addresses")
	}
}

// Carry listens where the node's name will lead, and each connection there
// goes to the node through the tunnel; Stop ends it.
func TestTheAgentCarriesWhatArrivesForTheNodeUntilItIsToldToStop(t *testing.T) {
	var listening net.Listener
	listens := 0
	path := &runtime.NodePath{Log: quiet(),
		Open: func(context.Context) (net.Conn, error) {
			agentEnd, relayEnd := net.Pipe()
			go func() { defer relayEnd.Close(); _, _ = io.Copy(relayEnd, relayEnd) }() // the node, echoing
			return agentEnd, nil
		},
		Listen: func(port int) (net.Listener, error) {
			if port != 8443 {
				t.Errorf("asked to listen on %d", port)
			}
			listens++
			l, err := net.Listen("tcp", "127.0.0.1:0")
			listening = l
			return l, err
		}}
	for range 2 { // asked again for the same port, it listens once
		if err := path.Carry(8443); err != nil {
			t.Fatal(err)
		}
	}
	if listens != 1 {
		t.Fatalf("listened %d times", listens)
	}
	c, err := net.Dial("tcp", listening.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	_, _ = io.WriteString(c, "client hello")
	got := make([]byte, len("client hello"))
	if _, err := io.ReadFull(c, got); err != nil || string(got) != "client hello" {
		t.Fatalf("through the tunnel and back: %q, %v", got, err)
	}

	path.Stop()
	path.Stop() // and once more does no harm
	if late, err := net.DialTimeout("tcp", listening.Addr().String(), time.Second); err == nil {
		late.Close()
		t.Fatal("still listening after Stop")
	}
	if err := path.Carry(8443); err != nil || listens != 2 {
		t.Fatalf("asked again after Stop, it listens again: %v, %d", err, listens)
	}
	path.Stop()
}
