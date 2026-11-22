//go:build contract

package contracttest

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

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
