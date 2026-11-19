package runtime_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	clistore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/cli/store"
	controlruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// as is the same terminal with another operator's token.
func (term *terminal) as(token string) *terminal {
	term.t.Helper()
	client, err := clistore.NewClient(term.control, token, nil)
	if err != nil {
		term.t.Fatal(err)
	}
	other := *term
	other.client = client
	return &other
}

// The owner gives each person a token of their own from a terminal, and
// takes it back.
func TestTheOwnerAddsListsAndRemovesOperatorsFromATerminal(t *testing.T) {
	term := newTerminal(t)
	expect(t, "whoami", term.ok("whoami"), "owner", "adds and removes operators")
	expect(t, "operators, with none", term.ok("operators"), "NAME", "SINCE")

	added := term.ok("operator", "add", "alice")
	token := regexp.MustCompile(`token: ([0-9a-f]{64})\n`).FindStringSubmatch(added)
	if token == nil {
		t.Fatalf("alice's token, once:\n%s", added)
	}
	expect(t, "operator add", added, "operator alice", "shown once")
	listed := term.ok("operators")
	expect(t, "operators", listed, "alice")
	if strings.Contains(listed, token[1]) {
		t.Fatalf("the list shows a token:\n%s", listed)
	}

	alice := term.as(token[1])
	expect(t, "whoami, as alice", alice.ok("whoami"), "alice")
	expect(t, "servers, as alice", alice.ok("servers"), "ID")
	if _, errs, code := alice.run("operator", "add", "bob"); code == 0 || !strings.Contains(errs, "only the owner") {
		t.Errorf("alice adds an operator: exit %d, %q", code, errs)
	}

	expect(t, "operator remove", term.ok("operator", "remove", "alice"), "operator alice removed")
	if _, errs, code := alice.run("servers"); code == 0 || !strings.Contains(errs, "operator's API token") {
		t.Errorf("alice, once removed: exit %d, %q", code, errs)
	}
	if _, errs, code := term.run("operator", "remove", "alice"); code == 0 || !strings.Contains(errs, "no operator has this name") {
		t.Errorf("removing her twice: exit %d, %q", code, errs)
	}
	if _, errs, code := term.run("operator", "rename", "alice"); code != 2 || !strings.Contains(errs, "fleet operator add|remove") {
		t.Errorf("a command operator has none of: exit %d, %q", code, errs)
	}
}

// The owner reads who changed what, newest first, from a terminal.
func TestTheOperatorReadsWhoChangedWhat(t *testing.T) {
	term := newTerminal(t)
	added := term.ok("operator", "add", "alice")
	alice := term.as(regexp.MustCompile(`token: ([0-9a-f]{64})\n`).FindStringSubmatch(added)[1])
	alice.ok("server", "add", "gpu-1")
	alice.ok("server", "retire", "gpu-1")

	out := term.ok("audit")
	expect(t, "audit", out, "AT", "WHO", "WHAT", "TO", "alice", "server.retire", "gpu-1", "server.add", "owner", "operator.add")
	if strings.Index(out, "server.retire") > strings.Index(out, "operator.add") {
		t.Errorf("the newest change comes first:\n%s", out)
	}
	if lines := strings.Count(term.ok("audit", "--limit", "1"), "\n"); lines != 2 {
		t.Errorf("--limit 1 prints the header and one change, not %d lines", lines)
	}
	if _, errs, code := term.run("audit", "--limit", "0"); code == 0 || !strings.Contains(errs, "limit is 1 to 1000") {
		t.Errorf("--limit 0: exit %d, %q", code, errs)
	}
}

// The operator reads which image each server's agent runs, and which are
// behind the one fleet control wants.
func TestTheOperatorReadsWhichImageEachAgentRuns(t *testing.T) {
	const wanted = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"
	term := newTerminalWith(t, func(api *controlruntime.API) {
		api.Agent = types.AgentSetup{Image: wanted, RelayURL: "wss://relay.example/tunnel"}
	})
	term.ok("server", "add", "gpu-1")
	term.ok("server", "add", "gpu-2")
	report := `{"relay_id":"relay-1","revision":1,"servers":[{"server_id":"gpu-1","sessions":0,"instances":[],` +
		`"agent_image":"registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0"}]}`
	req, _ := http.NewRequest(http.MethodPost, term.control+"/v1/relay/status", strings.NewReader(report))
	req.Header.Set("Authorization", "Bearer "+relayToken)
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("reporting status: %v, %v", resp, err)
	}
	out := term.ok("agents")
	expect(t, "agents", out, "wanted: "+wanted, "SERVER", "IMAGE", "STATE", "gpu-1", "fleet-agent:v0.1.0", "behind", "gpu-2", "not connected")
}
