//go:build contract

package contracttest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The relay in dev/relay.json registers deployment "echo" as this app.
const appID = "relay-1-echo"

// TestARelayServesTheNode boots the pinned node, the fake app and a relay, and
// checks the whole path: the relay registers, the node lists its app, a
// request through the node reaches the app with session headers and without
// payment headers, and the relay logs the session the node opened and closed.
func TestARelayServesTheNode(t *testing.T) {
	stack := start(t, "node", "fakeapp", "relay")

	waitFor(t, "the node to list the relay's app", 90*time.Second, func() bool {
		body, err := get(stack.node + "/discovery")
		return err == nil && strings.Contains(body, "/apps/"+appID+"/app")
	})

	req, _ := http.NewRequest(http.MethodGet, stack.node+"/apps/"+appID+"/app/v1/echo?x=1", nil)
	req.Header.Set("Livepeer-Payment", "a-ticket")
	req.Header.Set("Livepeer-Segment", "a-segment")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("request through the node: %d %s", resp.StatusCode, body)
	}
	var echo struct {
		Path    string              `json:"path"`
		Query   string              `json:"query"`
		Headers map[string][]string `json:"headers"`
	}
	if err := json.Unmarshal(body, &echo); err != nil {
		t.Fatalf("the app's echo is not JSON: %s", body)
	}
	if echo.Path != "/v1/echo" || echo.Query != "x=1" {
		t.Errorf("the app saw %s?%s; want /v1/echo?x=1", echo.Path, echo.Query)
	}
	for _, name := range []string{"Livepeer-Payment", "Livepeer-Segment"} {
		if _, ok := echo.Headers[name]; ok {
			t.Errorf("%s reached the app", name)
		}
	}
	session := first(echo.Headers["Livepeer-Session-Id"])
	if session == "" || first(echo.Headers["Livepeer-Runner-Route"]) != appID {
		t.Fatalf("session headers did not reach the app: %v", echo.Headers)
	}

	waitFor(t, "the relay to log the session's release", 15*time.Second, func() bool {
		logs := stack.logs("relay")
		return hasRecord(logs, "session_reserved", session) && hasRecord(logs, "session_released", session)
	})
}

// stack is one Compose project of the local stack, on its own free ports.
type stack struct {
	t       *testing.T
	project string
	envFile string
	file    string
	node    string // the node's base URL
}

func start(t *testing.T, services ...string) *stack {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("the contract tests need Docker with Compose; make test runs the others")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	s := &stack{t: t, project: "lfm-ct-" + randomHex(t, 4), file: filepath.Join(root, "dev", "compose.yaml")}
	ports := map[string]int{}
	var env strings.Builder
	fmt.Fprintf(&env, "LFM_PROJECT=%s\nLFM_BOOTSTRAP_SECRET=%s\n", s.project, randomHex(t, 32))
	for _, key := range []string{"NODE", "NODE_METRICS", "FAKEAPP", "RELAY", "METRICS", "LOGS", "TRACES", "OTLP"} {
		ports[key] = freePort(t)
		fmt.Fprintf(&env, "LFM_%s_PORT=%d\n", key, ports[key])
	}
	s.envFile = filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(s.envFile, []byte(env.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	s.node = fmt.Sprintf("http://127.0.0.1:%d", ports["NODE"])

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("logs of %s:\n%s", s.project, s.compose(time.Minute, "logs", "--no-color"))
		}
		s.compose(3*time.Minute, "down", "--volumes", "--remove-orphans", "--rmi", "local")
	})
	args := append([]string{"up", "--detach", "--build", "--wait", "--wait-timeout", "180"}, services...)
	if out, err := s.run(10*time.Minute, args...); err != nil {
		t.Fatalf("compose up: %v\n%s", err, out)
	}
	return s
}

func (s *stack) logs(service string) string {
	return s.compose(time.Minute, "logs", "--no-color", "--no-log-prefix", service)
}

func (s *stack) compose(timeout time.Duration, args ...string) string {
	out, err := s.run(timeout, args...)
	if err != nil {
		s.t.Logf("compose %s: %v", args[0], err)
	}
	return out
}

func (s *stack) run(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := append([]string{"compose", "--env-file", s.envFile, "-f", s.file, "-p", s.project}, args...)
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", full...)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func hasRecord(logs, event, session string) bool {
	for _, line := range strings.Split(logs, "\n") {
		var r map[string]any
		if json.Unmarshal([]byte(line), &r) == nil && r["event"] == event && r["session_id"] == session {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, what string, limit time.Duration, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("gave up after %v waiting for %s", limit, what)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func get(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %d", url, resp.StatusCode)
	}
	return string(body), err
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
