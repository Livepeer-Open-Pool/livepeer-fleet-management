//go:build contract

package contracttest

import (
	"fmt"
	mathrand "math/rand/v2"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The contract tests choose their ports above the dev stacks' (tools/devenv,
// from 20000 for 4,000) and below the range the kernel hands out itself, from
// 32768 unless set otherwise: the fleet's from fleetTestPorts, the pool's
// from testPorts, since both packages run at once.
const (
	fleetTestPorts  = 24000
	testPorts       = 28384
	kernelPortsFrom = 32768
)

// chosen are the ports freePort has answered in this run, which it never
// answers again: a port it chose is free until whatever it is for binds it,
// minutes later for Compose, and a second test could choose it meanwhile.
var chosen = struct {
	sync.Mutex
	ports map[int]bool
}{ports: map[int]bool{}}

// freePort answers a port nothing on this host holds, for TCP or UDP, for a
// container to publish or a process to listen on, from this package's own
// ports: not one of the kernel's, which it gives to Docker publishing a port
// it chooses and to every client's socket (lfm-519), nor one the other
// package's tests choose, nor one it chose before (lfm-11y).
func freePort(t *testing.T) int {
	t.Helper()
	chosen.Lock()
	defer chosen.Unlock()
	for range 100 {
		port := testPorts + mathrand.IntN(kernelPortsFrom-testPorts)
		if chosen.ports[port] {
			continue
		}
		tcp, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err != nil {
			continue
		}
		udp, err := net.ListenPacket("udp", fmt.Sprintf(":%d", port))
		_ = tcp.Close()
		if err != nil {
			continue
		}
		_ = udp.Close()
		chosen.ports[port] = true
		return port
	}
	t.Fatalf("no free port from %d to %d", testPorts, kernelPortsFrom)
	return 0
}

// A port a test chooses, then hands to Docker or to a process it starts, is
// not one the kernel hands out of its own range: the kernel gives those to
// Docker when it publishes a port it chooses itself, and to every client's
// socket, and one of them can take it before what it was chosen for binds it.
// One did in CI: "Bind for 127.0.0.1:33407 failed: port is already allocated"
// (lfm-519). Nor is it one the worktrees' dev stacks use.
func TestThePortsATestChoosesAreNoneTheKernelHandsOut(t *testing.T) {
	ephemeral := kernelPorts(t)
	for range 50 {
		if port := freePort(t); port >= ephemeral || port < testPorts {
			t.Fatalf("freePort chose %d; want one from %d up to the kernel's own, which start at %d", port, testPorts, ephemeral)
		}
	}
}

// kernelPorts is where the kernel's own range of ports starts.
func kernelPorts(t *testing.T) int {
	t.Helper()
	b, err := os.ReadFile("/proc/sys/net/ipv4/ip_local_port_range")
	if err != nil {
		t.Skipf("no Linux port range to read: %v", err)
	}
	low, err := strconv.Atoi(strings.Fields(string(b))[0])
	if err != nil {
		t.Fatal(err)
	}
	return low
}

// The fleet's and the pool's contract tests run at once, each choosing ports
// minutes before Compose binds them, so the pool's choose from a half of the
// range of their own, the fleet's from the other, and neither package chooses
// a port twice (lfm-11y): CI's pool install once found its port taken.
func TestThePortsATestChoosesAreThePoolsAloneAndEachChosenOnce(t *testing.T) {
	seen := map[int]bool{}
	for range 500 {
		port := freePort(t)
		if port < testPorts || port >= kernelPortsFrom {
			t.Fatalf("freePort chose %d; the pool's tests choose from %d, above the fleet's from %d, up to %d", port, testPorts, fleetTestPorts, kernelPortsFrom)
		}
		if seen[port] {
			t.Fatalf("freePort chose %d twice", port)
		}
		seen[port] = true
	}
}
