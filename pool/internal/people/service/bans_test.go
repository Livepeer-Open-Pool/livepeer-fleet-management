package service_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func TestABanTakesTheMembersServersOutOfServiceAndAnUnbanLetsThemBack(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	m := f.member(t, alice)
	big, small := m.Servers[0].ID, m.Servers[1].ID
	pending, err := f.members.RequestServer(f.ctx, alice.address, third())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.members.Ban(f.ctx, "ops@open-pool.com", m.ID, " "); !is[types.Refusal](err) {
		t.Fatalf("no reason: %v", err)
	}
	banned, err := f.members.Ban(f.ctx, "ops@open-pool.com", m.ID, " Returned empty answers\nto customers. ")
	if err != nil || banned.Status != types.Banned || banned.Reason != "Returned empty answers\nto customers." || !banned.StandingApplied {
		t.Fatalf("%+v, %v", banned, err)
	}
	// Fleet control holds every instance out and has replaced every credential.
	if got := f.fleet.server(big); got.holds["chat"] != "member banned: Returned empty answers to customers." || got.credentials != 2 {
		t.Fatalf("big: %+v", got)
	}
	if got := f.fleet.server(small); got.credentials != 2 {
		t.Fatalf("small: %+v", got)
	}
	if _, err := f.members.Ban(f.ctx, "ops@open-pool.com", m.ID, "Again."); !is[types.Conflict](err) {
		t.Fatalf("banned twice: %v", err)
	}

	// Her session reaches her standing, and nothing else.
	if got, err := f.members.Member(f.ctx, alice.address); err != nil || got.Status != types.Banned {
		t.Fatalf("her standing: %+v, %v", got, err)
	}
	for name, err := range map[string]error{
		"a server":   func() error { _, err := f.members.Own(f.ctx, alice.address, big); return err }(),
		"credential": func() error { _, _, err := f.members.IssueCredential(f.ctx, alice.address, big); return err }(),
		"a request": func() error {
			_, err := f.members.RequestServer(f.ctx, alice.address, types.ServerSpec{Label: "x", GPUs: third().GPUs})
			return err
		}(),
		"requests": func() error { _, err := f.members.MyRequests(f.ctx, alice.address); return err }(),
		"applying": func() error { _, err := f.apps.Message(f.ctx, alice.address, twoServers()); return err }(),
	} {
		if !is[types.Forbidden](err) {
			t.Errorf("%s while banned: %v", name, err)
		}
	}
	// A request she made before the ban waits for it to be lifted.
	if _, err := f.members.ApproveRequest(f.ctx, "ops@open-pool.com", pending.ID, nil); !is[types.Conflict](err) {
		t.Fatalf("her request approved while banned: %v", err)
	}

	// The operator holds big out for a reason of their own while she is banned.
	f.fleet.set(func(f *fleet) { f.servers[big].holds["chat"] = "operator: the GPU overheats" })
	unbanned, err := f.members.Unban(f.ctx, "ops@open-pool.com", m.ID)
	if err != nil || unbanned.Status != types.Active || unbanned.Reason != "" || !unbanned.StandingApplied {
		t.Fatalf("%+v, %v", unbanned, err)
	}
	if got := f.fleet.server(big); got.holds["chat"] != "operator: the GPU overheats" || got.credentials != 2 {
		t.Fatalf("the operator's own hold was released, or a credential replaced: %+v", got)
	}
	if _, err := f.members.Unban(f.ctx, "ops@open-pool.com", m.ID); !is[types.Conflict](err) {
		t.Fatalf("unbanned twice: %v", err)
	}
	if _, _, err := f.members.IssueCredential(f.ctx, alice.address, big); err != nil {
		t.Fatalf("a credential after the unban: %v", err)
	}
	if _, err := f.members.Ban(f.ctx, "ops@open-pool.com", "000000000000", "Why."); !is[types.NotFound](err) {
		t.Fatalf("an unknown member: %v", err)
	}

	entries, _, _ := f.audit.Page(f.ctx, 0, 2)
	if len(entries) != 2 || entries[0].Action != "member.unban" || entries[1].Action != "member.ban" || entries[1].Subject != m.ID ||
		entries[1].Detail != "Returned empty answers\nto customers." {
		t.Fatalf("audited %+v", entries)
	}
}

func TestABanFleetControlCouldNotApplyIsAppliedOnALaterPass(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	m := f.member(t, newWallet(t))
	big := m.Servers[0].ID

	f.fleet.set(func(f *fleet) { f.down = true })
	banned, err := f.members.Ban(f.ctx, "ops@open-pool.com", m.ID, "Returned garbage.")
	if err != nil || banned.Status != types.Banned || banned.StandingApplied {
		t.Fatalf("the ban stands in the pool: %+v, %v", banned, err)
	}
	f.members.ApplyStandings(f.ctx)
	if got, _ := f.store.Member(f.ctx, m.ID); got.StandingApplied {
		t.Fatal("applied while fleet control was down")
	}
	f.fleet.set(func(f *fleet) { f.down = false })
	f.members.ApplyStandings(f.ctx)
	if got, _ := f.store.Member(f.ctx, m.ID); !got.StandingApplied {
		t.Fatalf("not applied once fleet control answered: %+v", got)
	}
	if got := f.fleet.server(big); got.holds["chat"] != "member banned: Returned garbage." || got.credentials != 2 {
		t.Fatalf("%+v", got)
	}
}
