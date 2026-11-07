package runtime_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

func TestTheOperatorChangesWhatAMembersServerRunsThroughThePool(t *testing.T) {
	p := serve(t)
	publishTerms(t, p)
	alice := newApplicant(t, p)
	hers := approved(t, p, alice)
	big := hers.Servers[0].ID
	change := p.url + "/v1/members/" + hers.ID + "/servers/" + big + "/deployments"

	var refusal contracts.Error
	if code := call(t, http.MethodPut, change, alice.session, `{"deployments":["transcribe"]}`, &refusal); code != http.StatusUnauthorized {
		t.Fatalf("a member through the operator's endpoint: %d", code)
	}
	var s contracts.MemberServer
	if code := call(t, http.MethodPut, change, p.operator, `{"deployments":["transcribe"]}`, &s); code != http.StatusOK ||
		s.ID != big || !slices.Equal(s.Deployments, []string{"transcribe"}) {
		t.Fatalf("the operator: %d %+v", code, s)
	}
	p.control.set(func(c *control) {
		if !slices.Equal(c.servers[big].Deployments, []string{"transcribe"}) {
			t.Errorf("fleet control runs %v", c.servers[big].Deployments)
		}
	})
	if code := call(t, http.MethodPut, change, p.operator, `{"deployments":["nothing-such"]}`, &refusal); code != http.StatusBadRequest ||
		refusal.Error != "fleet control has no deployment nothing-such" {
		t.Fatalf("a deployment fleet control does not have: %d %+v", code, refusal)
	}
	if code := call(t, http.MethodPut, change, p.operator, `{"deployments":"chat"}`, &refusal); code != http.StatusBadRequest {
		t.Fatalf("a body that is not the contract: %d", code)
	}
}
