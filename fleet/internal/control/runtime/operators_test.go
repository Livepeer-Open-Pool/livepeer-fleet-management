package runtime_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// The owner, who holds the token in fleet control's config, gives each
// person who operates the fleet a token of their own.
func TestTheOwnerGivesAnOperatorATokenOfTheirOwn(t *testing.T) {
	a := controlAPI(t)
	var me contracts.SignedIn
	if status, _ := a.call("GET", "/v1/whoami", "", &me); status != 200 || me.Name != "owner" || !me.Owner {
		t.Fatalf("the config's token is the owner's: %d %+v", status, me)
	}

	var issued contracts.OperatorToken
	if status, body := a.call("POST", "/v1/operators", `{"name":"alice"}`, &issued); status != http.StatusCreated {
		t.Fatalf("add alice: %d %s", status, body)
	}
	if issued.Operator.Name != "alice" || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(issued.Token) {
		t.Fatalf("alice and her token: %+v", issued)
	}
	// Her token opens what the operator's does, as her.
	var servers contracts.ServerList
	if status, body := a.callAs(issued.Token, "GET", "/v1/servers", "", &servers); status != 200 {
		t.Fatalf("alice lists the servers: %d %s", status, body)
	}
	if status, _ := a.callAs(issued.Token, "GET", "/v1/whoami", "", &me); status != 200 || me.Name != "alice" || me.Owner {
		t.Fatalf("alice's token is alice's: %d %+v", status, me)
	}
	// It is shown once: the list has her name and no token.
	var list contracts.OperatorAccountList
	status, body := a.callAs(issued.Token, "GET", "/v1/operators", "", &list)
	if status != 200 || len(list.Operators) != 1 || list.Operators[0].Name != "alice" || strings.Contains(body, issued.Token) {
		t.Fatalf("the operators: %d %s", status, body)
	}
	// It opens nothing of the relays'.
	if status, _ := a.callAs(issued.Token, "GET", "/v1/relay/config", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("alice's token on a relay's endpoint: %d", status)
	}
}

func TestOnlyTheOwnerAddsAndRemovesOperators(t *testing.T) {
	a := controlAPI(t)
	var alice, bob contracts.OperatorToken
	a.call("POST", "/v1/operators", `{"name":"alice"}`, &alice)
	a.call("POST", "/v1/operators", `{"name":"bob"}`, &bob)
	for what, c := range map[string]struct{ method, path, body string }{
		"adding one":       {"POST", "/v1/operators", `{"name":"carol"}`},
		"removing one":     {"DELETE", "/v1/operators/bob", ""},
		"removing oneself": {"DELETE", "/v1/operators/alice", ""},
	} {
		status, body := a.callAs(alice.Token, c.method, c.path, c.body, nil)
		if status != http.StatusForbidden || !strings.Contains(body, "only the owner") {
			t.Errorf("%s, as alice: %d %s", what, status, body)
		}
	}
	if status, _ := a.callAs(relayToken, "POST", "/v1/operators", `{"name":"carol"}`, nil); status != http.StatusUnauthorized {
		t.Errorf("a relay's token adds no operator: %d", status)
	}
}

// Removing an operator withdraws their token at once; everyone else's works.
func TestARemovedOperatorIsRefusedAtOnce(t *testing.T) {
	a := controlAPI(t)
	var alice, bob contracts.OperatorToken
	a.call("POST", "/v1/operators", `{"name":"alice"}`, &alice)
	a.call("POST", "/v1/operators", `{"name":"bob"}`, &bob)
	if status, body := a.call("DELETE", "/v1/operators/alice", "", nil); status != http.StatusNoContent {
		t.Fatalf("remove alice: %d %s", status, body)
	}
	if status, _ := a.callAs(alice.Token, "GET", "/v1/servers", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("alice's token after she was removed: %d", status)
	}
	if status, _ := a.callAs(bob.Token, "GET", "/v1/servers", "", nil); status != 200 {
		t.Fatalf("bob's token: %d", status)
	}
	if status, _ := a.call("GET", "/v1/servers", "", nil); status != 200 {
		t.Fatalf("the owner's token: %d", status)
	}
	if status, _ := a.call("DELETE", "/v1/operators/alice", "", nil); status != http.StatusNotFound {
		t.Fatalf("removing her twice: %d", status)
	}
}

func TestAnOperatorWhoCannotBeAddedIsRefusedSayingWhy(t *testing.T) {
	a := controlAPI(t)
	a.call("POST", "/v1/operators", `{"name":"alice"}`, nil)
	for what, c := range map[string]struct {
		body   string
		status int
		why    string
	}{
		"a name taken":        {`{"name":"alice"}`, http.StatusConflict, "an operator already has this name"},
		"the owner's name":    {`{"name":"owner"}`, http.StatusBadRequest, "the owner is whoever holds the token"},
		"a name that is none": {`{"name":"Alice Smith"}`, http.StatusBadRequest, "name"},
	} {
		status, body := a.call("POST", "/v1/operators", c.body, nil)
		if status != c.status || !strings.Contains(body, c.why) {
			t.Errorf("%s: %d %s", what, status, body)
		}
	}
}
