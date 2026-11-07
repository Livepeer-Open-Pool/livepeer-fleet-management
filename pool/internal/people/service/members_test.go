package service_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

// member makes w a member with twoServers, the first serving chat.
func (f *fixture) member(t *testing.T, w wallet) types.Member {
	t.Helper()
	a := f.apply(t, w, twoServers())
	m, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{"chat"}, {}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func third() types.ServerSpec {
	return types.ServerSpec{Label: " third ", GPUs: []types.GPU{{Model: "NVIDIA RTX 4090", Count: 1}}}
}

func TestAMemberReachesOnlyTheirOwnServers(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice, bob, carol := newWallet(t), newWallet(t), newWallet(t)
	hers, his := f.member(t, alice), f.member(t, bob)

	if got, err := f.members.Member(f.ctx, alice.address); err != nil || got.ID != hers.ID || len(got.Servers) != 2 {
		t.Fatalf("hers: %+v, %v", got, err)
	}
	if _, err := f.members.Member(f.ctx, carol.address); !is[types.Forbidden](err) {
		t.Fatalf("not a member: %v", err)
	}
	if got, err := f.members.Own(f.ctx, alice.address, hers.Servers[1].ID); err != nil || got.Label != "small" {
		t.Fatalf("her server: %+v, %v", got, err)
	}
	if _, err := f.members.Own(f.ctx, alice.address, his.Servers[0].ID); !is[types.NotFound](err) {
		t.Fatalf("his server: %v", err)
	}
	if _, _, err := f.members.IssueCredential(f.ctx, alice.address, his.Servers[0].ID); !is[types.NotFound](err) {
		t.Fatalf("a credential for his server: %v", err)
	}
	if _, err := f.members.Own(f.ctx, carol.address, his.Servers[0].ID); !is[types.Forbidden](err) {
		t.Fatalf("not a member: %v", err)
	}
}

func TestACredentialComesFromFleetControlEachTimeItIsAskedFor(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	m := f.member(t, alice)
	big := m.Servers[0].ID

	first, _, err := f.members.IssueCredential(f.ctx, alice.address, big)
	if err != nil || first != fmt.Sprintf("%064x", 2) {
		t.Fatalf("first: %q, %v", first, err)
	}
	second, _, err := f.members.IssueCredential(f.ctx, alice.address, big)
	if err != nil || second == first || f.fleet.server(big).credentials != 3 {
		t.Fatalf("second: %q, %v; fleet control issued %d", second, err, f.fleet.server(big).credentials)
	}
	f.fleet.set(func(f *fleet) { f.down = true })
	if _, _, err := f.members.IssueCredential(f.ctx, alice.address, big); !is[types.Unavailable](err) {
		t.Fatalf("fleet control down: %v", err)
	}

	// A server fleet control does not have yet has no credential to give.
	bob := newWallet(t)
	f.fleet.set(func(f *fleet) { f.down = false })
	a := f.apply(t, bob, twoServers())
	f.fleet.set(func(f *fleet) { f.addsDown = true })
	his, err := f.apps.Approve(f.ctx, "ops@open-pool.com", a.ID, [][]string{{}, {}})
	if err != nil {
		t.Fatal(err)
	}
	f.fleet.set(func(f *fleet) { f.addsDown = false })
	if _, _, err := f.members.IssueCredential(f.ctx, bob.address, his.Servers[0].ID); !is[types.Conflict](err) {
		t.Fatalf("before fleet control has it: %v", err)
	}
}

func TestAServerAMemberAsksForReachesFleetControlOnlyOnceApproved(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	m := f.member(t, alice)
	mailed := len(f.mail.letters())

	r, err := f.members.RequestServer(f.ctx, alice.address, third())
	if err != nil || r.Status != types.Pending || r.MemberID != m.ID || r.Server.Label != "third" || r.ServerID != "" {
		t.Fatalf("%+v, %v", r, err)
	}
	if len(f.fleet.servers) != 2 {
		t.Fatalf("fleet control has %d servers", len(f.fleet.servers))
	}
	letters := f.mail.letters()
	if len(letters) != mailed+1 || letters[mailed].subject != "Open Pool US East: Alice asks to add a server" ||
		!strings.Contains(letters[mailed].text, "- third: 1 x NVIDIA RTX 4090") ||
		!strings.Contains(letters[mailed].text, "https://admin.open-pool.com/server-requests/"+r.ID+"?region=us-east") {
		t.Fatalf("mailed %+v", letters[mailed:])
	}
	for name, spec := range map[string]types.ServerSpec{
		"a label she has":   {Label: "big", GPUs: third().GPUs},
		"a label she asked": third(),
	} {
		if _, err := f.members.RequestServer(f.ctx, alice.address, spec); !is[types.Conflict](err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.members.RequestServer(f.ctx, alice.address, types.ServerSpec{Label: "bare"}); !is[types.Refusal](err) {
		t.Fatalf("no GPUs: %v", err)
	}
	if _, err := f.members.RequestServer(f.ctx, newWallet(t).address, third()); !is[types.Forbidden](err) {
		t.Fatalf("not a member: %v", err)
	}

	// The operator's approval is checked with fleet control first.
	if _, err := f.members.ApproveRequest(f.ctx, "ops@open-pool.com", r.ID, []string{"paint"}); !is[types.Refusal](err) {
		t.Fatalf("an unknown deployment: %v", err)
	}
	f.fleet.set(func(f *fleet) { f.down = true })
	if _, err := f.members.ApproveRequest(f.ctx, "ops@open-pool.com", r.ID, []string{"chat"}); !is[types.Unavailable](err) {
		t.Fatalf("fleet control down: %v", err)
	}
	f.fleet.set(func(f *fleet) { f.down = false })
	s, err := f.members.ApproveRequest(f.ctx, "ops@open-pool.com", r.ID, []string{"chat"})
	if err != nil || s.ID != m.ID+"-3" || s.Registration != types.Registered {
		t.Fatalf("%+v, %v", s, err)
	}
	if got := f.fleet.server(s.ID); got.owner != types.Owner(m.ID) || got.deployments[0] != "chat" {
		t.Fatalf("in fleet control: %+v", got)
	}
	mine, err := f.members.MyRequests(f.ctx, alice.address)
	if err != nil || len(mine) != 1 || mine[0].Status != types.Approved || mine[0].ServerID != s.ID {
		t.Fatalf("hers: %+v, %v", mine, err)
	}
	if _, err := f.members.ApproveRequest(f.ctx, "ops@open-pool.com", r.ID, nil); !is[types.Conflict](err) {
		t.Fatalf("approved twice: %v", err)
	}
}

func TestADeclinedRequestSaysWhyAndTheMemberMayAskAgain(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	f.member(t, alice)
	r, err := f.members.RequestServer(f.ctx, alice.address, third())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.members.DeclineRequest(f.ctx, "ops@open-pool.com", r.ID, " "); !is[types.Refusal](err) {
		t.Fatalf("no reason: %v", err)
	}
	declined, err := f.members.DeclineRequest(f.ctx, "ops@open-pool.com", r.ID, " One 4090 is too few. ")
	if err != nil || declined.Status != types.Declined || declined.Reason != "One 4090 is too few." {
		t.Fatalf("%+v, %v", declined, err)
	}
	if pending, _ := f.members.Requests(f.ctx, types.Pending); len(pending) != 0 {
		t.Fatalf("%+v", pending)
	}
	if _, err := f.members.Requests(f.ctx, "withdrawn"); !is[types.Refusal](err) {
		t.Fatalf("an unknown status: %v", err)
	}
	if _, err := f.members.RequestServer(f.ctx, alice.address, third()); err != nil {
		t.Fatal(err)
	}
}

func TestAMemberHasAtMostTwentyRequestsWaiting(t *testing.T) {
	f := newFixture(t)
	f.publish(t, types.Global, "Be good.")
	alice := newWallet(t)
	f.member(t, alice)
	for i := range types.MaxServers {
		spec := third()
		spec.Label = fmt.Sprintf("extra-%d", i)
		if _, err := f.members.RequestServer(f.ctx, alice.address, spec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.members.RequestServer(f.ctx, alice.address, third()); !is[types.Conflict](err) {
		t.Fatalf("one more: %v", err)
	}
}
