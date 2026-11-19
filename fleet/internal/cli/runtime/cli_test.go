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
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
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
	return newTerminalWith(t, func(*controlruntime.API) {})
}

// newTerminalWith is newTerminal with fleet control's API set up as change
// says, such as with the agent's image named.
func newTerminalWith(t *testing.T, change func(*controlruntime.API)) *terminal {
	t.Helper()
	s, err := controlstore.Open(filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c := service.New(s)
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	api := controlruntime.API{Control: c, OperatorSHA256: controlruntime.HashToken(operatorToken),
		RelaySHA256: controlruntime.HashToken(relayToken), RelayWait: time.Second,
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	change(&api)
	srv := httptest.NewServer(api.Handler())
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
		`"gpus":"1","shm_size":"","cache_path":"","mode":"single-shot","capacity":4,"price_usd":"0.002","price_unit":"request","events_path":"","envelope":""}`)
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

// report delivers a relay's usage record: gpu-1 served a live session for
// half an hour, from 10:00 on 2026-11-07, worth 0.3 USD.
func (term *terminal) report() {
	term.t.Helper()
	report := `{"records":[{"record_id":"relay-1:s1","kind":"session","relay_id":"relay-1","server_id":"gpu-1","deployment_id":"live",` +
		`"owner_id":"operator","session_id":"s1","started_at":"2026-11-07T10:00:00Z","ended_at":"2026-11-07T10:30:00Z",` +
		`"duration_ms":1800000,"requests":0,"price_usd":"0.60","price_unit":"hour","value_usd":"0.3"}]}`
	req, _ := http.NewRequest(http.MethodPost, term.control+"/v1/relay/usage", strings.NewReader(report))
	req.Header.Set("Authorization", "Bearer "+relayToken)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusNoContent {
		term.t.Fatalf("reporting usage: %v, %v", resp, err)
	}
}

// An instance that stays out of rotation says why: the operator reads what
// each of a relay's tests of the server found, newest first.
func TestTheOperatorReadsWhatAServersTestsFound(t *testing.T) {
	term := newTerminal(t)
	chat := term.file("chat.json", `{"id":"chat","capability":"chat","image":"`+image+`","command":[],"env":[],"port":8000,`+
		`"gpus":"1","shm_size":"","cache_path":"","mode":"single-shot","capacity":4,"price_usd":"0.002","price_unit":"request","events_path":"","envelope":""}`)
	term.ok("deployment", "put", chat)
	term.ok("server", "add", "gpu-1", "--deployments", "chat")
	expect(t, "server tests, before any", term.ok("server", "tests", "gpu-1"), "AT", "OUTCOME")

	at := func(ago time.Duration) string { return time.Now().UTC().Add(-ago).Format(time.RFC3339) }
	results := `{"results":[` +
		`{"id":"` + strings.Repeat("a", 32) + `","server_id":"gpu-1","deployment_id":"chat","at":"` + at(time.Minute) + `","ok":true,"latency_ms":41,"detail":""},` +
		`{"id":"` + strings.Repeat("b", 32) + `","server_id":"gpu-1","deployment_id":"chat","at":"` + at(time.Second) + `","ok":false,"latency_ms":5000,"detail":"status 503, want 200"}]}`
	req, _ := http.NewRequest(http.MethodPost, term.control+"/v1/relay/test-results", strings.NewReader(results))
	req.Header.Set("Authorization", "Bearer "+relayToken)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("reporting test results: %v, %v", resp, err)
	}

	out := term.ok("server", "tests", "gpu-1")
	expect(t, "server tests", out, "chat", "41 ms", "passed", "5000 ms", "failed: status 503, want 200")
	if strings.Index(out, "failed") > strings.Index(out, "passed") {
		t.Errorf("the newest result comes first:\n%s", out)
	}
	if _, errs, code := term.run("server", "tests", "no-such"); code == 0 || !strings.Contains(errs, "no server has this id") {
		t.Errorf("tests of a server fleet control does not have: exit %d, %q", code, errs)
	}
}

// A change to a deployment's spec reaches its instances a few at a time: the
// operator reads how many run it and are back in rotation, and where each of
// the others is.
func TestTheOperatorReadsHowFarARolloutHasGot(t *testing.T) {
	term := newTerminal(t)
	spec := func(port string) string {
		return term.file("chat.json", `{"id":"chat","capability":"chat","image":"`+image+`","command":[],"env":[],"port":`+port+`,`+
			`"gpus":"1","shm_size":"","cache_path":"","mode":"single-shot","capacity":4,"price_usd":"0.002","price_unit":"request","events_path":"","envelope":""}`)
	}
	term.ok("deployment", "put", spec("8000"))
	expect(t, "rollouts, with no server", term.ok("rollouts"), "DEPLOYMENT", "DONE", "THE REST", "chat", "no instances")

	term.ok("server", "add", "gpu-1", "--deployments", "chat")
	expect(t, "rollouts, with a new server", term.ok("rollouts"), "0 of 1", "gpu-1 not in rotation (probation)")
	term.ok("server", "hold", "gpu-1", "chat", "in")
	expect(t, "rollouts, in rotation", term.ok("rollouts"), "1 of 1")

	term.ok("deployment", "put", spec("8001"))
	// No relay has gpu-1, so the rollout's next pass gives it the spec, held or not.
	expect(t, "rollouts, after the spec changed", term.ok("rollouts"), "0 of 1", "gpu-1 waiting")

	var list contracts.RolloutList
	if err := json.Unmarshal([]byte(term.ok("--json", "rollouts")), &list); err != nil || len(list.Rollouts) != 1 {
		t.Fatalf("--json prints the Control API's answer: %v", err)
	}
}

// Where a rollout has an instance, as the CLI words it.
func TestAnInstancesPlaceInARolloutIsWorded(t *testing.T) {
	for want, in := range map[string]contracts.RolloutInstance{
		"gpu-1 finishing 2 sessions (3m)":  {ServerID: "gpu-1", State: "draining", Rotation: "out", Sessions: 2, MovingMs: 185_000},
		"gpu-1 finishing 1 session (0m)":   {ServerID: "gpu-1", State: "draining", Rotation: "out", Sessions: 1, MovingMs: 5_000},
		"gpu-1 waiting for its test (14m)": {ServerID: "gpu-1", State: "testing", Rotation: "probation", MovingMs: 899_000},
		"gpu-1 not in rotation (out)":      {ServerID: "gpu-1", State: "not_in_rotation", Rotation: "out"},
		"gpu-1 held":                       {ServerID: "gpu-1", State: "held", Rotation: "in"},
		"gpu-1 waiting":                    {ServerID: "gpu-1", State: "waiting", Rotation: "in"},
	} {
		if got := cli.RolloutPlace(in); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestUsageIsReadByServerOrDeploymentByDay(t *testing.T) {
	term := newTerminal(t)
	term.report()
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

// A credential comes with the one command that starts the server's agent,
// when fleet control names the agent's image, so the operator pastes it on
// the server; a new credential comes with its own.
func TestANewCredentialComesWithTheCommandThatStartsTheAgent(t *testing.T) {
	term := newTerminalWith(t, func(api *controlruntime.API) {
		api.Agent = types.AgentSetup{Image: "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0", RelayURL: "wss://relay.example.com/tunnel"}
	})
	added := term.ok("server", "add", "gpu-1")
	command := regexp.MustCompile(`(?m)^  (docker run .*)$`).FindStringSubmatch(added)
	if command == nil || !strings.Contains(command[1], " -e FLEET_SERVER_ID=gpu-1 ") ||
		!strings.HasSuffix(command[1], " registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0") {
		t.Fatalf("server add: want the agent's command on a line of its own:\n%s", added)
	}
	credential := regexp.MustCompile(`credential: ([0-9a-f]{64})\n`).FindStringSubmatch(added)
	if credential == nil || !strings.Contains(command[1], " -e FLEET_CREDENTIAL="+credential[1]+" ") {
		t.Fatalf("server add: want the command to carry the credential shown:\n%s", added)
	}

	replaced := term.ok("server", "credential", "gpu-1")
	again := regexp.MustCompile(`(?m)^  (docker run .*)$`).FindStringSubmatch(replaced)
	if again == nil || again[1] == command[1] || !strings.Contains(again[1], " -e FLEET_SERVER_ID=gpu-1 ") {
		t.Fatalf("server credential: want a command with the new credential:\n%s", replaced)
	}
}

// The operator caps the sessions an instance takes, as when its server's GPUs
// take more or fewer than most, and gives it its deployment's capacity again
// with 0.
func TestTheOperatorCapsAnInstance(t *testing.T) {
	term := newTerminal(t)
	chat := term.file("chat.json", `{"id":"chat","capability":"chat","image":"`+image+`","command":[],"env":[],"port":8000,`+
		`"gpus":"1","shm_size":"","cache_path":"","mode":"single-shot","capacity":4,"price_usd":"0.002","price_unit":"request","events_path":"","envelope":""}`)
	term.ok("deployment", "put", chat)
	term.ok("server", "add", "gpu-1", "--deployments", "chat")

	expect(t, "server cap", term.ok("server", "cap", "gpu-1", "chat", "6"), "gpu-1 chat: takes 6 sessions")
	var s contracts.Server
	if err := json.Unmarshal([]byte(term.ok("--json", "server", "show", "gpu-1")), &s); err != nil ||
		len(s.Instances) != 1 || s.Instances[0].Capacity != 6 {
		t.Fatalf("want gpu-1's chat capped at 6: %+v, %v", s.Instances, err)
	}
	expect(t, "server cap 0", term.ok("server", "cap", "gpu-1", "chat", "0"), "gpu-1 chat: takes its deployment's capacity")

	if _, errs, code := term.run("server", "cap", "gpu-1", "chat", "lots"); code != 2 || !strings.Contains(errs, "server cap") {
		t.Errorf("a cap that is not a number: %d %q", code, errs)
	}
	if _, errs, code := term.run("server", "cap", "gpu-1", "chat", "20000"); code != 1 || !strings.Contains(errs, "10000") {
		t.Errorf("a cap fleet control refuses: %d %q", code, errs)
	}
}

// The files tests send: the samples fleet control comes with, and the
// operator's own, uploaded once and named in a test by their id. A file's
// type comes from --type, else its name's extension, else its content.
func TestTheOperatorListsAndUploadsTheFilesTestsSend(t *testing.T) {
	term := newTerminal(t)
	expect(t, "test-files", term.ok("test-files"), "ID", "NAME", "TYPE", "SIZE", "sample:speech.wav")

	uploaded := term.ok("test-file", "upload", term.file("hello.wav", "RIFF\x24\x00\x00\x00WAVEfmt "), "--type", "audio/wav")
	id := regexp.MustCompile(`test file (sha256:[0-9a-f]{64}) kept: hello\.wav \(audio/wav, 16 bytes\)`).FindStringSubmatch(uploaded)
	if id == nil {
		t.Fatalf("test-file upload: want the file's id, name, type and size:\n%s", uploaded)
	}
	expect(t, "test-files after the upload", term.ok("test-files"), id[1], "hello.wav", "audio/wav")

	var png contracts.TestFile
	if err := json.Unmarshal([]byte(term.ok("--json", "test-file", "upload", term.file("cat.png", "\x89PNG\r\n\x1a\n"))), &png); err != nil ||
		png.Name != "cat.png" || png.ContentType != "image/png" {
		t.Fatalf("a .png's type comes from its name: %+v, %v", png, err)
	}

	if _, errs, code := term.run("test-file", "upload", filepath.Join(term.dir, "missing.wav")); code != 1 || !strings.Contains(errs, "missing.wav") {
		t.Errorf("a file that is not there: %d %q", code, errs)
	}
	if _, errs, code := term.run("test-file", "upload", term.file("empty.wav", ""), "--type", "audio/wav"); code != 1 || !strings.Contains(errs, "empty") {
		t.Errorf("a file fleet control refuses: %d %q", code, errs)
	}
}

// Usage by server, by hour, as fleet control answers it with --json, and as
// the console exports it with --csv, for the operator's own accounting.
func TestUsageIsReadByServerByHourAndExportedAsCSV(t *testing.T) {
	term := newTerminal(t)
	term.report()
	query := []string{"usage", "--group", "server", "--period", "hour", "--from", "2026-11-07", "--to", "2026-11-08"}
	expect(t, "usage by server by hour", term.ok(query...), "STARTS", "SERVER", "2026-11-07 10:00", "gpu-1", "0.3", "30m0s")

	var summary contracts.UsageSummary
	if err := json.Unmarshal([]byte(term.ok(append([]string{"--json"}, query...)...)), &summary); err != nil ||
		summary.Group != "server" || summary.Period != "hour" || len(summary.Rows) != 1 {
		t.Fatalf("--json usage prints fleet control's summary: %+v, %v", summary, err)
	}
	want := "starts_at,server,value_usd,sessions,session_ms,requests\r\n" +
		"2026-11-07T10:00:00Z,gpu-1,0.3,1,1800000,0\r\n"
	if got := term.ok(append(query, "--csv")...); got != want {
		t.Fatalf("usage --csv: got\n%q\nwant the console's export\n%q", got, want)
	}
}

// The rest of what the console does with deployments and servers: a
// deployment shown, its test kept, shown and removed; a deployment removed,
// but not while a server runs it; a server shown, given other deployments,
// and retired.
func TestTheOperatorChangesDeploymentsAndServersFromATerminal(t *testing.T) {
	term := newTerminal(t)
	for _, id := range []string{"chat", "embed", "spare"} {
		term.ok("deployment", "put", term.file(id+".json", `{"id":"`+id+`","capability":"chat","image":"`+image+`","command":[],"env":[],`+
			`"port":8000,"gpus":"1","shm_size":"","cache_path":"","mode":"single-shot","capacity":4,"price_usd":"0.002",`+
			`"price_unit":"request","events_path":"","envelope":""}`))
	}
	expect(t, "deployment show", term.ok("deployment", "show", "chat"), "chat", "single-shot", "0.002 USD a request", image)

	test := term.file("test.json", `{"method":"GET","path":"/healthz","headers":[],"body_kind":"none","body":"","parts":[],`+
		`"expect_status":200,"expect_content_type":"","expect_contains":[],"expect_json":[],"expect_min_bytes":0,`+
		`"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`)
	expect(t, "deployment test put", term.ok("deployment", "test", "put", "chat", test), "the test of chat kept")
	expect(t, "deployment test", term.ok("deployment", "test", "chat"), "GET /healthz, expecting 200 within 5000 ms")
	expect(t, "deployment test delete", term.ok("deployment", "test", "delete", "chat"), "the test of chat removed")
	if _, _, code := term.run("deployment", "test", "chat"); code != 1 {
		t.Errorf("a removed test: want fleet control to say there is none, got exit %d", code)
	}

	term.ok("server", "add", "gpu-1", "--deployments", "chat")
	expect(t, "server show", term.ok("server", "show", "gpu-1"), "gpu-1", "operator", "serving", "chat:probation")
	expect(t, "server assign", term.ok("server", "assign", "gpu-1", "chat,embed"), "chat:probation", "embed:probation")
	if _, errs, code := term.run("deployment", "delete", "embed"); code != 1 || errs == "" {
		t.Errorf("a deployment a server runs stays: %d %q", code, errs)
	}
	expect(t, "deployment delete", term.ok("deployment", "delete", "spare"), "deployment spare removed")
	expect(t, "server retire", term.ok("server", "retire", "gpu-1"), "gpu-1", "retiring")
}
