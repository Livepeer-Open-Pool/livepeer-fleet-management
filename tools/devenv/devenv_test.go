package devenv_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/devenv"
)

func allFree(int) bool { return true }

func TestProjectIsStablePerWorktree(t *testing.T) {
	a1, err := devenv.Allocate("/work/one", allFree)
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := devenv.Allocate("/work/one", allFree)
	b, _ := devenv.Allocate("/work/two", allFree)
	if a1.Project != a2.Project {
		t.Errorf("the same worktree got two projects: %s and %s", a1.Project, a2.Project)
	}
	if a1.Project == b.Project {
		t.Errorf("two worktrees share project %s", a1.Project)
	}
	if !regexp.MustCompile(`^lfm-[0-9a-f]{8}$`).MatchString(a1.Project) {
		t.Errorf("project %q is not lfm-<8 hex>", a1.Project)
	}
}

func TestPortsAreOneBlockOfDistinctPorts(t *testing.T) {
	env, _ := devenv.Allocate("/work/one", allFree)
	seen := map[int]bool{}
	for _, p := range env.Ports() {
		if p < devenv.FirstPort || p >= devenv.FirstPort+devenv.Slots*devenv.BlockSize {
			t.Errorf("port %d is outside the dev range", p)
		}
		if seen[p] {
			t.Errorf("port %d is used twice", p)
		}
		seen[p] = true
	}
}

func TestBusyBlockIsSkipped(t *testing.T) {
	first, _ := devenv.Allocate("/work/one", allFree)
	busy := first.NodePort // something else holds one port of the preferred block
	next, err := devenv.Allocate("/work/one", func(p int) bool { return p != busy })
	if err != nil {
		t.Fatal(err)
	}
	if next.NodePort == first.NodePort {
		t.Fatalf("allocated the busy block again (node port %d)", next.NodePort)
	}
	if next.Project != first.Project {
		t.Errorf("skipping a block must not change the project")
	}
}

func TestSecretIsFreshHex(t *testing.T) {
	a, _ := devenv.Allocate("/work/one", allFree)
	b, _ := devenv.Allocate("/work/one", allFree)
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(a.BootstrapSecret) {
		t.Errorf("secret %q is not 32 bytes of hex", a.BootstrapSecret)
	}
	if a.BootstrapSecret == b.BootstrapSecret {
		t.Error("two allocations returned the same secret")
	}
}

// Once written, a worktree's settings are kept, even when its own running
// stack now holds every port.
func TestLoadOrAllocateKeepsTheWrittenFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "env")
	first, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil {
		t.Fatal(err)
	}
	again, err := devenv.LoadOrAllocate(file, "/work/one", func(int) bool { return false })
	if err != nil {
		t.Fatalf("a written file must be reused, not reallocated: %v", err)
	}
	if again != first {
		t.Fatalf("settings changed:\nfirst %+v\nagain %+v", first, again)
	}
	data, _ := os.ReadFile(file)
	for _, want := range []string{"LFM_PROJECT=" + first.Project + "\n", "LFM_BOOTSTRAP_SECRET=" + first.BootstrapSecret + "\n"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("env file lacks %q:\n%s", want, data)
		}
	}
}

func TestNoFreeBlockIsAnError(t *testing.T) {
	_, err := devenv.Allocate("/work/one", func(int) bool { return false })
	if err == nil || !strings.Contains(err.Error(), "no free block") {
		t.Fatalf("want a no-free-block error, got %v", err)
	}
}
