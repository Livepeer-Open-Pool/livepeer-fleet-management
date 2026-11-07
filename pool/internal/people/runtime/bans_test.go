package runtime_test

import (
	"net/http"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

func TestTheOperatorBansAMemberAndLiftsTheBan(t *testing.T) {
	p := serve(t)
	publishTerms(t, p)
	alice := newApplicant(t, p)
	hers := approved(t, p, alice)
	big := hers.Servers[0].ID

	var list contracts.MemberList
	if code := call(t, http.MethodGet, p.url+"/v1/members", p.operator, "", &list); code != http.StatusOK || len(list.Members) != 1 ||
		list.Members[0].ID != hers.ID || list.Members[0].Status != "active" || !list.Members[0].StandingApplied {
		t.Fatalf("%d %+v", code, list)
	}
	var refusal contracts.Error
	ban := p.url + "/v1/members/" + hers.ID + "/ban"
	for _, token := range []string{"", alice.session} {
		if code := call(t, http.MethodPost, ban, token, `{"reason":"No."}`, &refusal); code != http.StatusUnauthorized {
			t.Errorf("ban with %q: %d", token, code)
		}
		if code := call(t, http.MethodGet, p.url+"/v1/members", token, "", &refusal); code != http.StatusUnauthorized {
			t.Errorf("members with %q: %d", token, code)
		}
	}

	var m contracts.Member
	if code := call(t, http.MethodPost, ban, p.operator, `{"reason":"Returned garbage."}`, &m); code != http.StatusOK ||
		m.Status != "banned" || m.Reason != "Returned garbage." || !m.StandingApplied {
		t.Fatalf("%d %+v", code, m)
	}
	p.control.set(func(c *control) {
		if in := c.servers[big].Instances[0]; !in.Hold || in.Rotation != "out" || in.Reason != "member banned: Returned garbage." {
			t.Errorf("in fleet control: %+v", in)
		}
		if c.issued != 2 {
			t.Errorf("credentials replaced: %d, want one per server", c.issued)
		}
	})
	if code := call(t, http.MethodPost, ban, p.operator, `{"reason":"Again."}`, &refusal); code != http.StatusConflict {
		t.Fatalf("banned twice: %d", code)
	}

	// Her session reads her standing, and reaches nothing else.
	if code := call(t, http.MethodGet, p.url+"/v1/me/member", alice.session, "", &m); code != http.StatusOK || m.Status != "banned" {
		t.Fatalf("her standing: %d %+v", code, m)
	}
	for _, req := range [][2]string{
		{http.MethodGet, "/v1/me/servers"}, {http.MethodGet, "/v1/me/server-requests"},
		{http.MethodGet, "/v1/me/servers/" + big + "/test-results"}, {http.MethodPost, "/v1/me/servers/" + big + "/credential"},
	} {
		if code := call(t, req[0], p.url+req[1], alice.session, "", &refusal); code != http.StatusForbidden {
			t.Errorf("%s %s while banned: %d", req[0], req[1], code)
		}
	}

	if code := call(t, http.MethodPost, p.url+"/v1/members/"+hers.ID+"/unban", p.operator, "", &m); code != http.StatusOK ||
		m.Status != "active" || m.Reason != "" {
		t.Fatalf("unban: %d %+v", code, m)
	}
	p.control.set(func(c *control) {
		if in := c.servers[big].Instances[0]; in.Hold {
			t.Errorf("still held: %+v", in)
		}
	})
	var credential contracts.MemberCredential
	if code := call(t, http.MethodPost, p.url+"/v1/me/servers/"+big+"/credential", alice.session, "", &credential); code != http.StatusOK {
		t.Fatalf("a credential after the unban: %d", code)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/members/000000000000", p.operator, "", &refusal); code != http.StatusNotFound {
		t.Fatalf("an unknown member: %d", code)
	}
	if code := call(t, http.MethodGet, p.url+"/v1/members/"+hers.ID, p.operator, "", &m); code != http.StatusOK || m.ID != hers.ID {
		t.Fatalf("one member: %d %+v", code, m)
	}
}
