package runtime_test

import (
	"net/http"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

func TestTheOperatorAndTheMemberRetireAServerThroughThePool(t *testing.T) {
	p := serve(t)
	publishTerms(t, p)
	alice, bob := newApplicant(t, p), newApplicant(t, p)
	hers := approved(t, p, alice)
	approved(t, p, bob)
	big, small := hers.Servers[0].ID, hers.Servers[1].ID
	operatorRetire := p.url + "/v1/members/" + hers.ID + "/servers/" + big + "/retire"

	var refusal contracts.Error
	if code := call(t, http.MethodPost, operatorRetire, alice.session, "", &refusal); code != http.StatusUnauthorized {
		t.Fatalf("a member through the operator's endpoint: %d", code)
	}
	var s contracts.MemberServer
	if code := call(t, http.MethodPost, operatorRetire, p.operator, "", &s); code != http.StatusOK || s.ID != big || s.Registration != "retired" {
		t.Fatalf("the operator: %d %+v", code, s)
	}
	p.control.set(func(c *control) {
		if !c.servers[big].Retiring {
			t.Error("fleet control was not told to retire it")
		}
	})
	if code := call(t, http.MethodPost, operatorRetire, p.operator, "", &refusal); code != http.StatusConflict {
		t.Fatalf("retired twice: %d", code)
	}

	mine := p.url + "/v1/me/servers/" + small + "/retire"
	if code := call(t, http.MethodPost, mine, bob.session, "", &refusal); code != http.StatusNotFound {
		t.Fatalf("bob on her server: %d", code)
	}
	p.control.set(func(c *control) { c.down = true })
	if code := call(t, http.MethodPost, mine, alice.session, "", &refusal); code != http.StatusServiceUnavailable {
		t.Fatalf("fleet control down: %d", code)
	}
	p.control.set(func(c *control) { c.down = false })
	if code := call(t, http.MethodPost, mine, alice.session, "", &s); code != http.StatusOK || s.Registration != "retired" {
		t.Fatalf("her own: %d %+v", code, s)
	}
}
