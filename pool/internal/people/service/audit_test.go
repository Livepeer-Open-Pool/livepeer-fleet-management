package service_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func TestEveryOperatorDecisionIsAuditedWithWhoMadeIt(t *testing.T) {
	f := newFixture(t)
	if _, err := f.terms.Publish(f.ctx, "ops@open-pool.com", types.Global, "Be good."); err != nil {
		t.Fatal(err)
	}
	// The text in force already changes nothing, so writes nothing.
	if _, err := f.terms.Publish(f.ctx, "ops@open-pool.com", types.Global, "Be good."); err != nil {
		t.Fatal(err)
	}
	alice, bob := newWallet(t), newWallet(t)
	rejected := f.apply(t, bob, twoServers())
	if _, err := f.apps.Reject(f.ctx, "api token", rejected.ID, "Not yet."); err != nil {
		t.Fatal(err)
	}
	approved := f.apply(t, alice, twoServers())
	m, err := f.apps.Approve(f.ctx, "ops@open-pool.com", approved.ID, [][]string{{"chat"}, {}})
	if err != nil {
		t.Fatal(err)
	}
	more, err := f.members.RequestServer(f.ctx, alice.address, third())
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.members.ApproveRequest(f.ctx, "ops@open-pool.com", more.ID, []string{"chat"})
	if err != nil {
		t.Fatal(err)
	}
	spec := third()
	spec.Label = "fourth"
	fewer, err := f.members.RequestServer(f.ctx, alice.address, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.members.DeclineRequest(f.ctx, "ops@open-pool.com", fewer.ID, "One is enough."); err != nil {
		t.Fatal(err)
	}
	// A decision refused changes nothing, so writes nothing.
	if _, err := f.apps.Reject(f.ctx, "ops@open-pool.com", approved.ID, "Changed my mind."); err == nil {
		t.Fatal("rejected once approved")
	}

	entries, _, err := f.audit.Page(f.ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ actor, action, subject, detail string }
	want := []row{
		{"ops@open-pool.com", "server_request.decline", fewer.ID, "One is enough."},
		{"ops@open-pool.com", "server_request.approve", more.ID, "server " + s.ID},
		{"ops@open-pool.com", "application.approve", approved.ID, "member " + m.ID},
		{"api token", "application.reject", rejected.ID, "Not yet."},
		{"ops@open-pool.com", "terms.publish", "global", "version 1"},
	}
	if len(entries) != len(want) {
		t.Fatalf("got %d entries: %+v", len(entries), entries)
	}
	for i, e := range entries {
		if got := (row{e.Actor, e.Action, e.Subject, e.Detail}); got != want[i] || !e.At.Equal(noon) {
			t.Errorf("entry %d: got %+v at %v, want %+v", i, got, e.At, want[i])
		}
	}
}
