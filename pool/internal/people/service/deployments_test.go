package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func (f *fleet) AssignDeployments(_ context.Context, id string, deployments []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[id]
	switch {
	case f.down || f.addsDown:
		return errDown
	case !ok:
		return types.NotFound{Reason: "fleet control has no server " + id}
	}
	s.deployments = slices.Clone(deployments)
	f.servers[id] = s
	return nil
}

func TestTheOperatorChangesWhatAMembersServerRunsThroughThePool(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice, bob := newWallet(t), newWallet(t)
	hers, his := f.member(t, alice), f.member(t, bob)
	big := hers.Servers[0].ID

	got, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"transcribe"})
	if err != nil || !slices.Equal(got.Deployments, []string{"transcribe"}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if kept, _ := f.store.Server(f.ctx, big); !slices.Equal(kept.Deployments, []string{"transcribe"}) {
		t.Fatalf("the pool keeps %+v", kept.Deployments)
	}
	if !slices.Equal(f.fleet.server(big).deployments, []string{"transcribe"}) {
		t.Fatalf("fleet control has %+v", f.fleet.server(big).deployments)
	}
	entries, _, _ := f.audit.Page(f.ctx, 0, 50)
	if e := entries[0]; e.Action != "member_server.deployments" || e.Subject != big || e.Actor != "ops@open-pool.com" || e.Detail != "transcribe" {
		t.Fatalf("the audit log: %+v", e)
	}

	// Deployments fleet control does not have, or named twice, change nothing.
	for _, refused := range [][]string{{"chat", "nothing-such"}, {"chat", "chat"}} {
		if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, refused); !is[types.Refusal](err) {
			t.Fatalf("%v: %v", refused, err)
		}
	}
	if !slices.Equal(f.fleet.server(big).deployments, []string{"transcribe"}) {
		t.Fatalf("a refused change reached fleet control: %+v", f.fleet.server(big).deployments)
	}
	// A server is changed as its own member's, not another's.
	if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", his.ID, big, []string{"chat"}); !is[types.NotFound](err) {
		t.Fatalf("her server as his: %v", err)
	}
	// A retired server runs nothing.
	if _, err := f.members.RetireServer(f.ctx, "ops@open-pool.com", hers.ID, big); err != nil {
		t.Fatal(err)
	}
	if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"chat"}); !is[types.Conflict](err) {
		t.Fatalf("a retired server: %v", err)
	}
}

func TestAChangeFleetControlDoesNotTakeChangesNothingInThePool(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	hers := f.member(t, newWallet(t))
	big := hers.Servers[0].ID
	f.fleet.set(func(fl *fleet) { fl.addsDown = true })
	if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"transcribe"}); !is[types.Unavailable](err) {
		t.Fatalf("got %v", err)
	}
	if s, _ := f.store.Server(f.ctx, big); !slices.Equal(s.Deployments, []string{"chat"}) {
		t.Fatalf("changed in the pool while fleet control kept it: %+v", s.Deployments)
	}
}
