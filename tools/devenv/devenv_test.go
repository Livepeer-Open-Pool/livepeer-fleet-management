package devenv_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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

// Fleet control's operator API token and the relays' token are made once per
// worktree; an older file gains them.
func TestAWorktreeHasItsOwnTokensForFleetControl(t *testing.T) {
	env, _ := devenv.Allocate("/work/one", allFree)
	hexToken := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if !hexToken.MatchString(env.APIToken) || !hexToken.MatchString(env.RelayToken) || env.APIToken == env.RelayToken {
		t.Fatalf("got %+v", env)
	}
	if env.ControlPort != env.NodePort+8 {
		t.Fatalf("fleet control's port should be the block's ninth: %+v", env)
	}
	file := filepath.Join(t.TempDir(), "env")
	_ = os.WriteFile(file, []byte("LFM_PROJECT=lfm-0000abcd\nLFM_NODE_PORT=23650\nLFM_BOOTSTRAP_SECRET=abc\n"), 0o600)
	older, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil || older.APIToken == "" || older.RelayToken == "" || older.ControlPort != 23658 {
		t.Fatalf("an older file should gain the tokens and the port: %+v, %v", older, err)
	}
}

// The registry the local stack pushes the fake app to, so a desired state
// can pin its image by digest, takes the block's last port.
func TestAWorktreeHasARegistryPort(t *testing.T) {
	env, _ := devenv.Allocate("/work/one", allFree)
	if env.RegistryPort != env.NodePort+9 {
		t.Fatalf("the registry's port should be the block's tenth: %+v", env)
	}
	file := filepath.Join(t.TempDir(), "env")
	_ = os.WriteFile(file, []byte("LFM_PROJECT=lfm-0000abcd\nLFM_NODE_PORT=23650\nLFM_BOOTSTRAP_SECRET=abc\n"), 0o600)
	older, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil || older.RegistryPort != 23659 {
		t.Fatalf("an older file gains the port from its block: %+v, %v", older, err)
	}
}

func TestAWorktreeHasThePoolsPortSecretsAndFirstDay(t *testing.T) {
	env, err := devenv.Allocate("/work/pool", allFree)
	if err != nil {
		t.Fatal(err)
	}
	if env.PoolPort != env.NodePort+10 {
		t.Errorf("the pool's port is %d, want the block's eleventh, %d", env.PoolPort, env.NodePort+10)
	}
	for name, secret := range map[string]string{"pool API token": env.PoolAPIToken, "reader token": env.ReaderToken, "session secret": env.SessionSecret} {
		if len(secret) != 64 {
			t.Errorf("the %s is %q, want 32 random bytes in hex", name, secret)
		}
	}
	if env.PoolAPIToken == env.ReaderToken || env.ReaderToken == env.SessionSecret {
		t.Error("the pool's secrets should differ")
	}
	if want := time.Now().UTC().Format(time.DateOnly); env.CountsFrom != want {
		t.Errorf("the pool counts from %q, want the day the stack was set up, %s", env.CountsFrom, want)
	}
}

func TestAnOlderFileGainsThePoolsPortSecretsAndFirstDay(t *testing.T) {
	file := filepath.Join(t.TempDir(), "env")
	older := "LFM_PROJECT=lfm-0000abcd\nLFM_NODE_PORT=23650\nLFM_NODE_METRICS_PORT=23651\nLFM_FAKEAPP_PORT=23652\n" +
		"LFM_METRICS_PORT=23653\nLFM_LOGS_PORT=23654\nLFM_TRACES_PORT=23655\nLFM_OTLP_PORT=23656\nLFM_RELAY_PORT=23657\n" +
		"LFM_BOOTSTRAP_SECRET=abc\nLFM_CONTROL_PORT=23658\nLFM_API_TOKEN=def\nLFM_RELAY_TOKEN=ghi\nLFM_REGISTRY_PORT=23659\n"
	if err := os.WriteFile(file, []byte(older), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil {
		t.Fatal(err)
	}
	if env.PoolPort != 23660 || env.PoolAPIToken == "" || env.ReaderToken == "" || env.SessionSecret == "" || env.CountsFrom == "" {
		t.Fatalf("got %+v", env)
	}
	data, _ := os.ReadFile(file)
	for _, line := range []string{"LFM_POOL_PORT=23660\n", "LFM_COUNTS_FROM=" + env.CountsFrom + "\n", "LFM_SESSION_SECRET=" + env.SessionSecret + "\n"} {
		if !strings.Contains(string(data), line) {
			t.Errorf("the file should now hold %q:\n%s", line, data)
		}
	}
}

// The devnet's signer publishes its payment API on the block's twelfth port,
// where customers outside Compose reach it.
func TestAWorktreeHasASignerPort(t *testing.T) {
	env, _ := devenv.Allocate("/work/one", allFree)
	if env.SignerPort != env.NodePort+11 {
		t.Fatalf("the signer's port should be the block's twelfth: %+v", env)
	}
	file := filepath.Join(t.TempDir(), "env")
	_ = os.WriteFile(file, []byte("LFM_PROJECT=lfm-0000abcd\nLFM_NODE_PORT=23650\nLFM_BOOTSTRAP_SECRET=abc\n"), 0o600)
	older, err := devenv.LoadOrAllocate(file, "/work/one", allFree)
	if err != nil || older.SignerPort != 23661 {
		t.Fatalf("an older file gains the port from its block: %+v, %v", older, err)
	}
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), "LFM_SIGNER_PORT=23661\n") {
		t.Errorf("the file should now hold the signer's port:\n%s", data)
	}
}
