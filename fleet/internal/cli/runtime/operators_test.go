package runtime_test

import (
	"regexp"
	"strings"
	"testing"

	clistore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/cli/store"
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
