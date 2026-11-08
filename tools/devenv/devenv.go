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
	"time"
)

// Ranges of the ports handed out: Slots blocks of BlockSize ports each,
// starting at FirstPort.
const (
	FirstPort = 20000
	BlockSize = 20
	Slots     = 200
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
	RelayPort       int
	BootstrapSecret string
	ControlPort     int
	RegistryPort    int    // the registry the stack pushes the fake app to
	APIToken        string // fleet control's operator API token
	RelayToken      string // the token relays present to fleet control
	PoolPort        int    // the pool's API
	PoolAPIToken    string // the operator's token for the pool's API, which openpool uses
	ReaderToken     string // the token the redemption reader presents to the pool
	SessionSecret   string // signs the pool's sessions
	CountsFrom      string // the first day the pool counts: the day the stack was set up
	SignerPort      int    // the devnet signer's payment API, which customers call
}

// Ports lists every port the worktree uses.
func (e Env) Ports() []int {
	var ports []int
	for _, f := range fields(&e) {
		if f.port != nil {
			ports = append(ports, *f.port)
		}
	}
	return ports
}

// Allocate chooses settings for the worktree at root. The project name comes
// from the worktree's path; the ports are the first block, starting from one
// chosen by that path, in which free reports every port free.
func Allocate(root string, free func(port int) bool) (Env, error) {
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	secret, err := randomHex()
	if err != nil {
		return Env{}, err
	}
	env := Env{Project: "lfm-" + hex.EncodeToString(sum[:4]), BootstrapSecret: secret}
	for _, f := range fields(&env) {
		if err := f.generate(); err != nil {
			return Env{}, err
		}
	}
	start := int(binary.BigEndian.Uint32(sum[4:8]) % Slots)
	for i := 0; i < Slots; i++ {
		base := FirstPort + ((start+i)%Slots)*BlockSize
		for _, f := range fields(&env) {
			if f.port != nil {
				*f.port = base + f.offset
			}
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
		env, gained, err := parse(file, data)
		if err != nil || !gained {
			return env, err
		}
		return env, os.WriteFile(file, []byte(format(env)), 0o600)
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

// field is one env file key and its place in Env. A port's offset is its
// place within the worktree's block, which starts at the node's port.
type field struct {
	key    string
	text   *string
	port   *int
	offset int
	fresh  bool // a secret an older file may lack: generated when missing
	today  bool // a date an older file may lack: today's, when missing
}

// generate fills a field an older file may lack: a fresh secret, or today's date.
func (f field) generate() error {
	switch {
	case f.fresh:
		secret, err := randomHex()
		*f.text = secret
		return err
	case f.today:
		*f.text = time.Now().UTC().Format(time.DateOnly)
	}
	return nil
}

// fields lists every key. Add a port at the end with the next offset, so a
// worktree's existing file can gain it from its own block.
func fields(e *Env) []field {
	return []field{
		{key: "LFM_PROJECT", text: &e.Project},
		{key: "LFM_NODE_PORT", port: &e.NodePort, offset: 0},
		{key: "LFM_NODE_METRICS_PORT", port: &e.NodeMetricsPort, offset: 1},
		{key: "LFM_FAKEAPP_PORT", port: &e.FakeAppPort, offset: 2},
		{key: "LFM_METRICS_PORT", port: &e.MetricsPort, offset: 3},
		{key: "LFM_LOGS_PORT", port: &e.LogsPort, offset: 4},
		{key: "LFM_TRACES_PORT", port: &e.TracesPort, offset: 5},
		{key: "LFM_OTLP_PORT", port: &e.OTLPPort, offset: 6},
		{key: "LFM_RELAY_PORT", port: &e.RelayPort, offset: 7},
		{key: "LFM_BOOTSTRAP_SECRET", text: &e.BootstrapSecret},
		{key: "LFM_CONTROL_PORT", port: &e.ControlPort, offset: 8},
		{key: "LFM_API_TOKEN", text: &e.APIToken, fresh: true},
		{key: "LFM_RELAY_TOKEN", text: &e.RelayToken, fresh: true},
		{key: "LFM_REGISTRY_PORT", port: &e.RegistryPort, offset: 9},
		{key: "LFM_POOL_PORT", port: &e.PoolPort, offset: 10},
		{key: "LFM_POOL_API_TOKEN", text: &e.PoolAPIToken, fresh: true},
		{key: "LFM_READER_TOKEN", text: &e.ReaderToken, fresh: true},
		{key: "LFM_SESSION_SECRET", text: &e.SessionSecret, fresh: true},
		{key: "LFM_COUNTS_FROM", text: &e.CountsFrom, today: true},
		{key: "LFM_SIGNER_PORT", port: &e.SignerPort, offset: 11},
	}
}

func randomHex() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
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

// parse reads an env file. gained reports ports the file lacked, taken from
// the worktree's block, because the file predates them.
func parse(file string, data []byte) (env Env, gained bool, err error) {
	values := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			values[key] = value
		}
	}
	var missing []field
	for _, f := range fields(&env) {
		value, ok := values[f.key]
		switch {
		case !ok && (f.fresh || f.today):
			if err := f.generate(); err != nil {
				return Env{}, false, err
			}
			gained = true
		case !ok && f.port != nil && f.offset > 0:
			missing = append(missing, f)
		case !ok:
			return Env{}, false, fmt.Errorf("devenv: %s lacks %s; delete the file to allocate again", file, f.key)
		case f.text != nil:
			*f.text = value
		default:
			port, err := strconv.Atoi(value)
			if err != nil {
				return Env{}, false, fmt.Errorf("devenv: %s has %s=%q, which is not a port; delete the file to allocate again", file, f.key, value)
			}
			*f.port = port
		}
	}
	for _, f := range missing {
		*f.port = env.NodePort + f.offset
	}
	return env, gained || len(missing) > 0, nil
}
