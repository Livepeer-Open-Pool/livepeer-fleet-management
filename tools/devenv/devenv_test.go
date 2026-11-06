package devenv_test

import (
	"crypto/sha256"
	"encoding/hex"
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

// A worktree's file written before the relay existed gains the relay's port
// from the same block, and keeps everything else.
func TestAnOlderFileGainsNewPortsFromItsOwnBlock(t *testing.T) {
	file := filepath.Join(t.TempDir(), "env")
	older := "LFM_PROJECT=lfm-0000abcd\nLFM_NODE_PORT=23650\nLFM_NODE_METRICS_PORT=23651\nLFM_FAKEAPP_PORT=23652\n" +
		"LFM_METRICS_PORT=23653\nLFM_LOGS_PORT=23654\nLFM_TRACES_PORT=23655\nLFM_OTLP_PORT=23656\nLFM_BOOTSTRAP_SECRET=abc\n"
	if err := os.WriteFile(file, []byte(older), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil {
		t.Fatal(err)
	}
	if env.RelayPort != 23657 || env.NodePort != 23650 || env.Project != "lfm-0000abcd" {
		t.Fatalf("got %+v", env)
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), "LFM_RELAY_PORT=23657\n") {
		t.Errorf("the file should now name the relay's port:\n%s", data)
	}
}

func TestAWorktreeHasAServerCredentialAndItsHash(t *testing.T) {
	env, _ := devenv.Allocate("/work/one", allFree)
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(env.ServerCredential) {
		t.Fatalf("credential %q is not 32 bytes of hex", env.ServerCredential)
	}
	sum := sha256.Sum256([]byte(env.ServerCredential))
	if env.ServerCredentialSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash %q is not the credential's SHA-256", env.ServerCredentialSHA256)
	}
}

func TestAnOlderFileGainsAServerCredential(t *testing.T) {
	file := filepath.Join(t.TempDir(), "env")
	older := "LFM_PROJECT=lfm-0000abcd\nLFM_NODE_PORT=23650\nLFM_BOOTSTRAP_SECRET=abc\n"
	if err := os.WriteFile(file, []byte(older), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(env.ServerCredential))
	if env.ServerCredential == "" || env.ServerCredentialSHA256 != hex.EncodeToString(sum[:]) || env.BootstrapSecret != "abc" {
		t.Fatalf("got %+v", env)
	}
	again, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil || again != env {
		t.Fatalf("the gained credential was not kept: %+v, %v", again, err)
	}
}

// The local stack has two servers: gpu-1, which reaches the node directly,
// and gpu-2, which reaches it only through its tunnel. Each has a credential.
func TestTheSecondServerHasItsOwnCredential(t *testing.T) {
	env, _ := devenv.Allocate("/work/one", allFree)
	sum := sha256.Sum256([]byte(env.Server2Credential))
	if env.Server2Credential == "" || env.Server2Credential == env.ServerCredential || env.Server2CredentialSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("got %+v", env)
	}
	file := filepath.Join(t.TempDir(), "env")
	_ = os.WriteFile(file, []byte("LFM_PROJECT=lfm-0000abcd\nLFM_NODE_PORT=23650\nLFM_BOOTSTRAP_SECRET=abc\n"), 0o600)
	older, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil || older.Server2Credential == "" {
		t.Fatalf("an older file should gain the second credential: %+v, %v", older, err)
	}
}
