package service_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func TestTheOperatorRetiresAMembersServerThroughThePool(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice, bob := newWallet(t), newWallet(t)
	hers, his := f.member(t, alice), f.member(t, bob)
	big := hers.Servers[0].ID

	got, err := f.members.RetireServer(f.ctx, "ops@open-pool.com", hers.ID, big)
	if err != nil || got.Registration != types.Retired {
		t.Fatalf("got %+v, %v", got, err)
	}
	if !f.fleet.server(big).retiring {
		t.Fatal("fleet control was not told to retire the server")
	}
	entries, _, _ := f.audit.Page(f.ctx, 0, 50)
	if entries[0].Action != "member_server.retire" || entries[0].Subject != big || entries[0].Actor != "ops@open-pool.com" {
		t.Fatalf("the audit log: %+v", entries[0])
	}
	if _, err := f.members.RetireServer(f.ctx, "ops@open-pool.com", hers.ID, big); !is[types.Conflict](err) {
		t.Fatalf("retired twice: %v", err)
	}
	// A server is retired as its own member's, not another's.
	if _, err := f.members.RetireServer(f.ctx, "ops@open-pool.com", his.ID, hers.Servers[1].ID); !is[types.NotFound](err) {
		t.Fatalf("her server as his: %v", err)
	}
}

func TestAMemberRemovesTheirOwnServer(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice, bob := newWallet(t), newWallet(t)
	hers := f.member(t, alice)
	f.member(t, bob)
	small := hers.Servers[1].ID

	if _, err := f.members.RetireMine(f.ctx, bob.address, small); !is[types.NotFound](err) {
		t.Fatalf("bob removed her server: %v", err)
	}
	got, err := f.members.RetireMine(f.ctx, alice.address, small)
	if err != nil || got.Registration != types.Retired || !f.fleet.server(small).retiring {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestARetirementFleetControlDoesNotTakeChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	hers := f.member(t, alice)
	f.fleet.set(func(fl *fleet) { fl.down = true })
	if _, err := f.members.RetireMine(f.ctx, alice.address, hers.Servers[0].ID); !is[types.Unavailable](err) {
		t.Fatalf("got %v", err)
	}
	if s, _ := f.store.Server(f.ctx, hers.Servers[0].ID); s.Registration != types.Registered {
		t.Fatalf("retired in the pool while fleet control kept it: %+v", s)
	}
}

func TestAServerFleetControlNoLongerHasIsRetiredAllTheSame(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	hers := f.member(t, alice)
	big := hers.Servers[0].ID
	f.fleet.set(func(fl *fleet) { delete(fl.servers, big) })
	if got, err := f.members.RetireServer(f.ctx, "ops@open-pool.com", hers.ID, big); err != nil || got.Registration != types.Retired {
		t.Fatalf("got %+v, %v", got, err)
	}
}
