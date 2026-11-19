//go:build contract

package contracttest

import (
	"crypto/rand"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
	"testing"
)

// installSubnets is where this package's installs put their networks.
// `make contract` runs this package's tests beside the other system's,
// against one Docker daemon, and both install the Fleet Manager: with
// ranges that do not meet (the Fleet Manager's, 10.64.0.0/10), their networks can never overlap.
var installSubnets = netip.MustParsePrefix("10.128.0.0/10")

func TestAnInstallsSubnetIsInThisPackagesRange(t *testing.T) {
	seen := map[string]bool{}
	for range 2000 {
		subnet, err := netip.ParsePrefix(installSubnet(t))
		if err != nil || subnet.Bits() != 24 || !installSubnets.Contains(subnet.Addr()) {
			t.Fatalf("%v, %v: want a /24 within %v", subnet, err, installSubnets)
		}
		seen[subnet.String()] = true
	}
	// Drawn from port numbers, there were 500 to draw from.
	if len(seen) < 1500 {
		t.Fatalf("2000 installs drew %d different subnets", len(seen))
	}
}

// installSubnet draws the subnet an install's own network gets: one of the
// 16,384 in installSubnets, so that two worktrees' installs on one daemon
// rarely draw the same.
func installSubnet(t *testing.T) string {
	t.Helper()
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	base := installSubnets.Addr().As4()
	return fmt.Sprintf("%d.%d.%d.0/24", base[0], int(base[1])+int(b[0]%64), b[1])
}

// networks says which networks the Docker daemon has, with their subnets,
// for a failure to show what an install's network met.
func networks() string {
	ids, err := exec.Command("docker", "network", "ls", "--quiet").Output()
	if err != nil {
		return err.Error()
	}
	args := append([]string{"network", "inspect", "--format", "{{.Name}}{{range .IPAM.Config}} {{.Subnet}}{{end}}"}, strings.Fields(string(ids))...)
	out, _ := exec.Command("docker", args...).CombinedOutput()
	return string(out)
}
