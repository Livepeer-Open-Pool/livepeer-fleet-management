package runtime_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	cli "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/cli/runtime"
	clistore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/cli/store"
	controlruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	controlstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
)

const (
	operatorToken = "operator-token"
	relayToken    = "relay-token"
	image         = "ghcr.io/example/vllm@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

// terminal is the CLI in front of a real fleet control.
type terminal struct {
	t       *testing.T
	control string
	client  *clistore.Client
	dir     string
}

func newTerminal(t *testing.T) *terminal {
	t.Helper()
	s, err := controlstore.Open(filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c := service.New(s)
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	srv := httptest.NewServer(controlruntime.API{Control: c, OperatorSHA256: controlruntime.HashToken(operatorToken),
		RelaySHA256: controlruntime.HashToken(relayToken), RelayWait: time.Second,
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))}.Handler())
	t.Cleanup(srv.Close)
	client, err := clistore.NewClient(srv.URL, operatorToken, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return &terminal{t: t, control: srv.URL, client: client, dir: t.TempDir()}
}

// run runs the CLI and returns what it printed and its exit code.
func (term *terminal) run(args ...string) (out, errs string, code int) {
	term.t.Helper()
	var stdout, stderr bytes.Buffer
	code = cli.Run(context.Background(), args, cli.Env{Out: &stdout, Err: &stderr, Client: term.client, ReadFile: os.ReadFile})
	return stdout.String(), stderr.String(), code
}

// ok runs the CLI and fails the test unless it succeeds.
func (term *terminal) ok(args ...string) string {
	term.t.Helper()
	out, errs, code := term.run(args...)
	if code != 0 {
		term.t.Fatalf("fleet %s: exit %d\n%s", strings.Join(args, " "), code, errs)
	}
	return out
}

func (term *terminal) file(name, content string) string {
	path := filepath.Join(term.dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		term.t.Fatal(err)
	}
	return path
}

func expect(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, got)
		}
	}
}

func TestTheOperatorRunsAFleetFromATerminal(t *testing.T) {
	term := newTerminal(t)
	chat := term.file("chat.json", `{"id":"chat","capability":"chat","image":"`+image+`","command":[],"env":[],"port":8000,`+
		`"gpus":"1","shm_size":"","cache_path":"","mode":"single-shot","capacity":4,"price_usd":"0.002","price_unit":"request","events_path":""}`)
	expect(t, "deployment put", term.ok("deployment", "put", chat), "deployment chat kept")
	expect(t, "deployments", term.ok("deployments"), "ID", "MODE", "PRICE", "chat", "single-shot", "0.002 USD a request")

	added := term.ok("server", "add", "gpu-1", "--deployments", "chat")
	if !regexp.MustCompile(`credential: [0-9a-f]{64}\n`).MatchString(added) {
		t.Fatalf("the credential, once:\n%s", added)
	}
	expect(t, "server add", added, "shown once")
	expect(t, "servers", term.ok("servers"), "gpu-1", "operator", "chat:probation")

	expect(t, "server hold", term.ok("server", "hold", "gpu-1", "chat", "in", "--reason", "checked by hand"), "gpu-1 chat: in, held: checked by hand")
	expect(t, "servers", term.ok("servers"), "chat:in(held)")
	expect(t, "server release", term.ok("server", "release", "gpu-1", "chat"), "gpu-1 chat: in, released")

	if key := strings.TrimSpace(term.ok("signing-key")); len(key) != 43 {
		t.Fatalf("the public key agents are installed with: %q", key)
	}

	var list contracts.ServerList
	if err := json.Unmarshal([]byte(term.ok("--json", "servers")), &list); err != nil || len(list.Servers) != 1 {
		t.Fatalf("--json prints the Control API's answer: %v", err)
	}
}

func TestUsageIsReadByServerOrDeploymentByDay(t *testing.T) {
	term := newTerminal(t)
	report := `{"records":[{"record_id":"relay-1:s1","kind":"session","relay_id":"relay-1","server_id":"gpu-1","deployment_id":"live",` +
		`"owner_id":"operator","session_id":"s1","started_at":"2026-11-07T10:00:00Z","ended_at":"2026-11-07T10:30:00Z",` +
		`"duration_ms":1800000,"requests":0,"price_usd":"0.60","price_unit":"hour","value_usd":"0.3"}]}`
	req, _ := http.NewRequest(http.MethodPost, term.control+"/v1/relay/usage", strings.NewReader(report))
	req.Header.Set("Authorization", "Bearer "+relayToken)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("reporting usage: %v, %v", resp, err)
	}
	out := term.ok("usage", "--group", "deployment", "--period", "day", "--from", "2026-11-07", "--to", "2026-11-08")
	expect(t, "usage", out, "STARTS", "DEPLOYMENT", "VALUE (USD)", "2026-11-07", "live", "0.3", "1", "30m0s")
}

func TestARefusalIsShownWithItsReason(t *testing.T) {
	term := newTerminal(t)
	if _, errs, code := term.run("server", "show", "nope"); code != 1 || !strings.Contains(errs, "no server has this id") {
		t.Fatalf("got %d %q", code, errs)
	}
	if _, errs, code := term.run("servers", "extra"); code != 2 || !strings.Contains(errs, "usage") {
		t.Fatalf("a command used wrongly says how to use it: %d %q", code, errs)
	}
	if _, errs, code := term.run("launch"); code != 2 || !strings.Contains(errs, "launch") {
		t.Fatalf("an unknown command: %d %q", code, errs)
	}
}
