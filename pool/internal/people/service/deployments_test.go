package service_test

import (
	"context"
	"maps"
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

func (f *fleet) CapInstance(_ context.Context, id, deployment string, capacity int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[id]
	switch {
	case f.down || f.addsDown:
		return errDown
	case !ok:
		return types.NotFound{Reason: "fleet control has no server " + id}
	}
	if s.caps == nil {
		s.caps = map[string]int{}
	}
	s.caps[deployment] = capacity
	f.servers[id] = s
	return nil
}

func TestTheOperatorCapsAMembersServerThroughThePool(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	hers := f.member(t, newWallet(t))
	big := hers.Servers[0].ID

	got, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"chat", "transcribe"}, map[string]int{"chat": 4})
	if err != nil || !maps.Equal(got.Capacities, map[string]int{"chat": 4}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if kept, _ := f.store.Server(f.ctx, big); !maps.Equal(kept.Capacities, map[string]int{"chat": 4}) {
		t.Fatalf("the pool keeps %+v", kept.Capacities)
	}
	if caps := f.fleet.server(big).caps; caps["chat"] != 4 || caps["transcribe"] != 0 {
		t.Fatalf("fleet control caps %v", caps)
	}
	entries, _, _ := f.audit.Page(f.ctx, 0, 50)
	if e := entries[0]; e.Action != "member_server.deployments" || e.Detail != "chat, at most 4 sessions; transcribe" {
		t.Fatalf("the audit log: %+v", e)
	}

	// Without a cap, the instance takes its deployment's capacity again.
	if got, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"chat"}, nil); err != nil || len(got.Capacities) != 0 {
		t.Fatalf("uncapped: %+v, %v", got, err)
	}
	if caps := f.fleet.server(big).caps; caps["chat"] != 0 {
		t.Fatalf("fleet control still caps %v", caps)
	}

	for name, caps := range map[string]map[string]int{
		"a cap on a deployment it does not run": {"transcribe": 2},
		"a cap of no sessions":                  {"chat": 0},
		"a cap too big":                         {"chat": 10001},
	} {
		if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"chat"}, caps); !is[types.Refusal](err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAWaitingServerTakesItsCapsWhenThePoolRegistersIt(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	a := f.apply(t, newWallet(t), twoServers())
	f.fleet.set(func(f *fleet) { f.addsDown = true })
	m, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{"chat"}, {}})
	if err != nil {
		t.Fatal(err)
	}
	big := m.Servers[0].ID
	if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", m.ID, big, []string{"chat"}, map[string]int{"chat": 2}); err != nil {
		t.Fatal(err)
	}
	f.fleet.set(func(f *fleet) { f.addsDown = false })
	f.apps.RegisterWaiting(f.ctx)
	if s, _ := f.store.Server(f.ctx, big); s.Registration != types.Registered || f.fleet.server(big).caps["chat"] != 2 {
		t.Fatalf("registered %+v with caps %v", s, f.fleet.server(big).caps)
	}
}

func TestTheOperatorChangesWhatAMembersServerRunsThroughThePool(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice, bob := newWallet(t), newWallet(t)
	hers, his := f.member(t, alice), f.member(t, bob)
	big := hers.Servers[0].ID

	got, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"transcribe"}, nil)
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
		if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, refused, nil); !is[types.Refusal](err) {
			t.Fatalf("%v: %v", refused, err)
		}
	}
	if !slices.Equal(f.fleet.server(big).deployments, []string{"transcribe"}) {
		t.Fatalf("a refused change reached fleet control: %+v", f.fleet.server(big).deployments)
	}
	// A server is changed as its own member's, not another's.
	if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", his.ID, big, []string{"chat"}, nil); !is[types.NotFound](err) {
		t.Fatalf("her server as his: %v", err)
	}
	// A retired server runs nothing.
	if _, err := f.members.RetireServer(f.ctx, "ops@open-pool.com", hers.ID, big); err != nil {
		t.Fatal(err)
	}
	if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"chat"}, nil); !is[types.Conflict](err) {
		t.Fatalf("a retired server: %v", err)
	}
}

func TestAChangeFleetControlDoesNotTakeChangesNothingInThePool(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	hers := f.member(t, newWallet(t))
	big := hers.Servers[0].ID
	f.fleet.set(func(fl *fleet) { fl.addsDown = true })
	if _, err := f.members.SetServerDeployments(f.ctx, "ops@open-pool.com", hers.ID, big, []string{"transcribe"}, nil); !is[types.Unavailable](err) {
		t.Fatalf("got %v", err)
	}
	if s, _ := f.store.Server(f.ctx, big); !slices.Equal(s.Deployments, []string{"chat"}) {
		t.Fatalf("changed in the pool while fleet control kept it: %+v", s.Deployments)
	}
}
