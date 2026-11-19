package runtime_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// approved applies as a and has the operator approve, the first server
// serving chat.
func approved(t *testing.T, p pool, a applicant) contracts.Member {
	t.Helper()
	app := apply(t, p, a)
	var m contracts.Member
	if code := call(t, http.MethodPost, p.url+"/v1/applications/"+app.ID+"/approve", p.operator,
		`{"servers":[{"deployments":["chat"]},{"deployments":[]}]}`, &m); code != http.StatusOK {
		t.Fatalf("approve: %d", code)
	}
	return m
}

func TestAMemberSeesTheirServersAndTakesEachCredentialOnce(t *testing.T) {
	p := serve(t)
	publishTerms(t, p)
	alice, bob, carol := newApplicant(t, p), newApplicant(t, p), newApplicant(t, p)
	hers, his := approved(t, p, alice), approved(t, p, bob)

	var m contracts.Member
	if code := call(t, http.MethodGet, p.url+"/v1/me/member", alice.session, "", &m); code != http.StatusOK || m.ID != hers.ID {
		t.Fatalf("her membership: %d %+v", code, m)
	}
	var refusal contracts.Error
	for token, want := range map[string]int{carol.session: http.StatusForbidden, p.operator: http.StatusUnauthorized, "": http.StatusUnauthorized} {
		for _, path := range []string{"/v1/me/member", "/v1/me/servers", "/v1/me/server-requests"} {
			if code := call(t, http.MethodGet, p.url+path, token, "", &refusal); code != want {
				t.Errorf("%s: %d, want %d", path, code, want)
			}
		}
	}

	// Her servers, as fleet control sees them: the first connected and
	// serving, on probation for chat.
	p.control.set(func(c *control) {
		s := c.servers[hers.Servers[0].ID]
		s.RelayID, s.Sessions = "relay-1", 2
		c.servers[s.ID] = s
	})
	var list contracts.MemberServerStateList
	if code := call(t, http.MethodGet, p.url+"/v1/me/servers", alice.session, "", &list); code != http.StatusOK || len(list.Servers) != 2 {
		t.Fatalf("%d %+v", code, list)
	}
	big, small := list.Servers[0], list.Servers[1]
	if big.Server.ID != hers.Servers[0].ID || !big.Connected || big.Sessions != 2 || len(big.Instances) != 1 ||
		big.Instances[0].DeploymentID != "chat" || big.Instances[0].Rotation != "probation" {
		t.Fatalf("big: %+v", big)
	}
	if small.Connected || len(small.Instances) != 0 || small.Server.Registration != "registered" {
		t.Fatalf("small: %+v", small)
	}

	// Its test results, and none of anyone else's.
	p.control.set(func(c *control) {
		c.results = []contracts.TestResult{{ID: strings.Repeat("1", 32), ServerID: hers.Servers[0].ID, DeploymentID: "chat",
			At: "2026-11-07T12:00:00Z", OK: false, LatencyMs: 900, Detail: "the answer was empty"}}
	})
	var results contracts.TestResultList
	if code := call(t, http.MethodGet, p.url+"/v1/me/servers/"+hers.Servers[0].ID+"/test-results", alice.session, "", &results); code !=
		http.StatusOK || len(results.Results) != 1 || results.Results[0].Detail != "the answer was empty" {
		t.Fatalf("%d %+v", code, results)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/me/servers/"+his.Servers[0].ID+"/test-results", alice.session, "", &refusal); code !=
		http.StatusNotFound {
		t.Fatalf("his: %d", code)
	}

	// A credential, shown once; asking again issues another.
	credential := p.url + "/v1/me/servers/" + hers.Servers[0].ID + "/credential"
	var first, second contracts.MemberCredential
	if code := call(t, http.MethodPost, credential, alice.session, "", &first); code != http.StatusOK ||
		first.ServerID != hers.Servers[0].ID || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(first.Credential) ||
		first.AgentCommand != "docker run -e FLEET_CREDENTIAL="+first.Credential+" registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0" {
		t.Fatalf("%d %+v", code, first)
	}
	if code := call(t, http.MethodPost, credential, alice.session, "", &second); code != http.StatusOK || second.Credential == first.Credential {
		t.Fatalf("again: %d %+v", code, second)
	}
	if code := call(t, http.MethodPost, p.url+"/v1/me/servers/"+his.Servers[0].ID+"/credential", alice.session, "", &refusal); code !=
		http.StatusNotFound {
		t.Fatalf("a credential for his server: %d", code)
	}

	// A server fleet control no longer has shows no instances; fleet
	// control not answering is 503.
	p.control.set(func(c *control) { delete(c.servers, hers.Servers[1].ID) })
	if code := call(t, http.MethodGet, p.url+"/v1/me/servers", alice.session, "", &list); code != http.StatusOK ||
		len(list.Servers) != 2 || len(list.Servers[1].Instances) != 0 {
		t.Fatalf("one gone: %d %+v", code, list)
	}
	p.control.set(func(c *control) { c.down = true })
	if code := call(t, http.MethodGet, p.url+"/v1/me/servers", alice.session, "", &refusal); code != http.StatusServiceUnavailable {
		t.Fatalf("fleet control down: %d", code)
	}
	if code := call(t, http.MethodPost, credential, alice.session, "", &refusal); code != http.StatusServiceUnavailable {
		t.Fatalf("a credential while fleet control is down: %d", code)
	}
}

func TestAMemberAsksForAServerAndTheOperatorDecides(t *testing.T) {
	p := serve(t)
	publishTerms(t, p)
	alice := newApplicant(t, p)
	hers := approved(t, p, alice)

	third := `{"label":"third","gpus":[{"model":"NVIDIA RTX 4090","count":1}]}`
	var r contracts.ServerRequest
	if code := call(t, http.MethodPost, p.url+"/v1/me/servers", alice.session, third, &r); code != http.StatusCreated ||
		r.Status != "pending" || r.MemberID != hers.ID || r.ServerID != "" {
		t.Fatalf("%d %+v", code, r)
	}
	var refusal contracts.Error
	if code := call(t, http.MethodPost, p.url+"/v1/me/servers", alice.session, third, &refusal); code != http.StatusConflict {
		t.Fatalf("the same label again: %d", code)
	}
	p.control.set(func(c *control) {
		if len(c.servers) != 2 {
			t.Errorf("fleet control has %d servers before the operator decides", len(c.servers))
		}
	})
	var mine, pending contracts.ServerRequestList
	if code := call(t, http.MethodGet, p.url+"/v1/me/server-requests", alice.session, "", &mine); code != http.StatusOK || len(mine.Requests) != 1 {
		t.Fatalf("hers: %d %+v", code, mine)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/server-requests", alice.session, "", &refusal); code != http.StatusUnauthorized {
		t.Fatalf("a member lists every request: %d", code)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/server-requests?status=pending", p.operator, "", &pending); code != http.StatusOK ||
		len(pending.Requests) != 1 {
		t.Fatalf("pending: %d %+v", code, pending)
	}

	approve := p.url + "/v1/server-requests/" + r.ID + "/approve"
	if code := call(t, http.MethodPost, approve, alice.session, `{"deployments":["chat"]}`, &refusal); code != http.StatusUnauthorized {
		t.Fatalf("a member approves: %d", code)
	}
	var s contracts.MemberServer
	if code := call(t, http.MethodPost, approve, p.operator, `{"deployments":["chat"]}`, &s); code != http.StatusOK ||
		s.ID != hers.ID+"-3" || s.Registration != "registered" {
		t.Fatalf("%d %+v", code, s)
	}
	p.control.set(func(c *control) {
		if c.servers[s.ID].OwnerID != "member:"+hers.ID {
			t.Errorf("in fleet control: %+v", c.servers[s.ID])
		}
	})
	if code := call(t, http.MethodPost, approve, p.operator, `{"deployments":[]}`, &refusal); code != http.StatusConflict {
		t.Fatalf("approved twice: %d", code)
	}

	var fourth contracts.ServerRequest
	call(t, http.MethodPost, p.url+"/v1/me/servers", alice.session, strings.Replace(third, "third", "fourth", 1), &fourth)
	if code := call(t, http.MethodPost, p.url+"/v1/server-requests/"+fourth.ID+"/decline", p.operator, `{"reason":"Not now."}`, &fourth); code !=
		http.StatusOK || fourth.Status != "declined" || fourth.Reason != "Not now." {
		t.Fatalf("declined: %d %+v", code, fourth)
	}
	if code := call(t, http.MethodPost, p.url+"/v1/server-requests/000000000000/decline", p.operator, `{"reason":"No."}`, &refusal); code !=
		http.StatusNotFound {
		t.Fatalf("an unknown request: %d", code)
	}
}
