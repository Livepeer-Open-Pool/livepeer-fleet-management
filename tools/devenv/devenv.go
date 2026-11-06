// Package devenv gives each git worktree its own Compose project name, block
// of local ports and runner bootstrap secret, so several worktrees can run the
// whole system at once.
package devenv

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Ranges of the ports handed out: Slots blocks of BlockSize ports each,
// starting at FirstPort.
const (
	FirstPort = 20000
	BlockSize = 10
	Slots     = 400
)

// Env is one worktree's settings, written to dev/.state/env.
type Env struct {
	Project         string
	NodePort        int
	NodeMetricsPort int
	FakeAppPort     int
	MetricsPort     int
	LogsPort        int
	TracesPort      int
	OTLPPort        int
	BootstrapSecret string
}

// Ports lists every port the worktree uses.
func (e Env) Ports() []int {
	return []int{e.NodePort, e.NodeMetricsPort, e.FakeAppPort, e.MetricsPort, e.LogsPort, e.TracesPort, e.OTLPPort}
}

// Allocate chooses settings for the worktree at root. The project name comes
// from the worktree's path; the ports are the first block, starting from one
// chosen by that path, in which free reports every port free.
func Allocate(root string, free func(port int) bool) (Env, error) {
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return Env{}, err
	}
	start := int(binary.BigEndian.Uint32(sum[4:8]) % Slots)
	for i := 0; i < Slots; i++ {
		base := FirstPort + ((start+i)%Slots)*BlockSize
		env := Env{
			Project:  "lfm-" + hex.EncodeToString(sum[:4]),
			NodePort: base, NodeMetricsPort: base + 1, FakeAppPort: base + 2,
			MetricsPort: base + 3, LogsPort: base + 4, TracesPort: base + 5, OTLPPort: base + 6,
			BootstrapSecret: hex.EncodeToString(secret),
		}
		if allFree(env, free) {
			return env, nil
		}
	}
	return Env{}, fmt.Errorf("devenv: no free block of %d ports between %d and %d; stop another worktree's stack with make down",
		BlockSize, FirstPort, FirstPort+Slots*BlockSize)
}

func allFree(env Env, free func(int) bool) bool {
	for _, p := range env.Ports() {
		if !free(p) {
			return false
		}
	}
	return true
}

// PortFree reports whether nothing listens on the local port.
func PortFree(port int) bool {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

// LoadOrAllocate reads the settings in file, or allocates and writes them. A
// written file is kept, because the worktree's own running stack holds its ports.
func LoadOrAllocate(file, root string, free func(port int) bool) (Env, error) {
	if data, err := os.ReadFile(file); err == nil {
		return parse(file, data)
	} else if !os.IsNotExist(err) {
		return Env{}, err
	}
	env, err := Allocate(root, free)
	if err != nil {
		return Env{}, err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return Env{}, err
	}
	return env, os.WriteFile(file, []byte(format(env)), 0o600)
}

// fields pairs each env file key with its place in Env.
func fields(e *Env) []struct {
	key  string
	text *string
	port *int
} {
	return []struct {
		key  string
		text *string
		port *int
	}{
		{"LFM_PROJECT", &e.Project, nil},
		{"LFM_NODE_PORT", nil, &e.NodePort},
		{"LFM_NODE_METRICS_PORT", nil, &e.NodeMetricsPort},
		{"LFM_FAKEAPP_PORT", nil, &e.FakeAppPort},
		{"LFM_METRICS_PORT", nil, &e.MetricsPort},
		{"LFM_LOGS_PORT", nil, &e.LogsPort},
		{"LFM_TRACES_PORT", nil, &e.TracesPort},
		{"LFM_OTLP_PORT", nil, &e.OTLPPort},
		{"LFM_BOOTSTRAP_SECRET", &e.BootstrapSecret, nil},
	}
}

func format(env Env) string {
	var b strings.Builder
	b.WriteString("# Written once by tools/cmd/devenv for this worktree. Delete it to choose new ports.\n")
	for _, f := range fields(&env) {
		if f.text != nil {
			fmt.Fprintf(&b, "%s=%s\n", f.key, *f.text)
		} else {
			fmt.Fprintf(&b, "%s=%d\n", f.key, *f.port)
		}
	}
	return b.String()
}

func parse(file string, data []byte) (Env, error) {
	values := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			values[key] = value
		}
	}
	var env Env
	for _, f := range fields(&env) {
		value, ok := values[f.key]
		if !ok {
			return Env{}, fmt.Errorf("devenv: %s lacks %s; delete the file to allocate again", file, f.key)
		}
		if f.text != nil {
			*f.text = value
			continue
		}
		port, err := strconv.Atoi(value)
		if err != nil {
			return Env{}, fmt.Errorf("devenv: %s has %s=%q, which is not a port; delete the file to allocate again", file, f.key, value)
		}
		*f.port = port
	}
	return env, nil
}
