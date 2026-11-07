package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

const (
	alice = "0x8ba1f109551bD432803012645Ac136ddd64DBA72"
	bob   = "0x71C7656EC7ab88b098defB751B7401B5f6d8976F"
)

func application(id, address string, at time.Time) types.Application {
	return types.Application{
		ID: id, Address: address, DisplayName: "Alice",
		Servers: []types.ServerSpec{
			{Label: "big", GPUs: []types.GPU{{Model: "NVIDIA RTX 4090", Count: 2}}},
			{Label: "small", GPUs: []types.GPU{{Model: "NVIDIA RTX 3060", Count: 1}}},
		},
		Terms: []types.Terms{
			{Scope: types.Global, Version: 1, Hash: strings.Repeat("a", 64)},
			{Scope: types.Regional, Version: 2, Hash: strings.Repeat("b", 64)},
		},
		Message: "Open Pool application\n\n…", Signature: "0x" + strings.Repeat("ab", 65),
		Status: types.Pending, CreatedAt: at,
	}
}

func member(id string, a types.Application) types.Member {
	m := types.Member{ID: id, Address: a.Address, DisplayName: a.DisplayName, Status: types.Active, StandingApplied: true}
	for i, s := range a.Servers {
		m.Servers = append(m.Servers, types.MemberServer{ID: types.ServerID(id, i+1), MemberID: id, Label: s.Label, GPUs: s.GPUs,
			Deployments: []string{}, Registration: types.Registering})
	}
	m.Servers[0].Deployments = []string{"chat"}
	return m
}

func is[T error](err error) bool {
	var target T
	return errors.As(err, &target)
}

func TestAnApplicationIsKeptAsSigned(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	s := open(t, path)
	first := application("aaaaaaaaaaaa", alice, noon)
	if err := s.AddApplication(ctx, first); err != nil {
		t.Fatal(err)
	}
	second := application("bbbbbbbbbbbb", bob, noon.Add(time.Minute))
	second.Terms = second.Terms[:1]
	if err := s.AddApplication(ctx, second); err != nil {
		t.Fatal(err)
	}

	s = open(t, path) // as after a restart
	got, err := s.Application(ctx, first.ID)
	if err != nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("got  %+v, %v\nwant %+v", got, err, first)
	}
	all, err := s.Applications(ctx, "", "")
	if err != nil || len(all) != 2 || all[0].ID != second.ID || !reflect.DeepEqual(all[0], second) {
		t.Fatalf("newest first: %+v, %v", all, err)
	}
	if mine, err := s.Applications(ctx, "", alice); err != nil || len(mine) != 1 || mine[0].ID != first.ID {
		t.Fatalf("alice's: %+v, %v", mine, err)
	}
	if none, err := s.Applications(ctx, types.Rejected, ""); err != nil || len(none) != 0 {
		t.Fatalf("rejected: %+v, %v", none, err)
	}
	if _, err := s.Application(ctx, "cccccccccccc"); !is[types.NotFound](err) {
		t.Fatalf("an unknown id: %v", err)
	}
}

func TestTheDatabaseHoldsOnePendingApplicationPerAddress(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	if err := s.AddApplication(ctx, application("aaaaaaaaaaaa", alice, noon)); err != nil {
		t.Fatal(err)
	}
	err := s.AddApplication(ctx, application("bbbbbbbbbbbb", alice, noon.Add(time.Minute)))
	if !is[types.Conflict](err) {
		t.Fatalf("a second pending application: %v", err)
	}
	if all, _ := s.Applications(ctx, "", alice); len(all) != 1 {
		t.Fatalf("kept %d", len(all))
	}

	// Once the first is decided, the address may apply again.
	if _, err := s.Reject(ctx, "aaaaaaaaaaaa", "Not yet.", noon.Add(time.Hour), nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddApplication(ctx, application("bbbbbbbbbbbb", alice, noon.Add(2*time.Hour))); err != nil {
		t.Fatal(err)
	}
}

func TestARejectionIsFinalAndSaysWhy(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	a := application("aaaaaaaaaaaa", alice, noon)
	if err := s.AddApplication(ctx, a); err != nil {
		t.Fatal(err)
	}
	got, err := s.Reject(ctx, a.ID, "We have enough 4090s.", noon.Add(time.Hour), nil)
	if err != nil || got.Status != types.Rejected || got.Reason != "We have enough 4090s." || !got.DecidedAt.Equal(noon.Add(time.Hour)) {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := s.Reject(ctx, a.ID, "Again.", noon.Add(2*time.Hour), nil); !is[types.Conflict](err) {
		t.Fatalf("rejected twice: %v", err)
	}
	if _, err := s.Approve(ctx, a.ID, member("111111111111", a), noon.Add(2*time.Hour), nil); !is[types.Conflict](err) {
		t.Fatalf("approved once rejected: %v", err)
	}
	if _, err := s.Reject(ctx, "cccccccccccc", "Why.", noon, nil); !is[types.NotFound](err) {
		t.Fatalf("an unknown id: %v", err)
	}
}

func TestApprovalMakesAMemberWithTheirServersOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	s := open(t, path)
	a := application("aaaaaaaaaaaa", alice, noon)
	if err := s.AddApplication(ctx, a); err != nil {
		t.Fatal(err)
	}
	want := member("111111111111", a)
	want.CreatedAt = noon.Add(time.Hour)
	got, err := s.Approve(ctx, a.ID, want, noon.Add(time.Hour), nil)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v, %v\nwant %+v", got, err, want)
	}
	s = open(t, path)
	if got, err := s.Member(ctx, want.ID); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("read back: %+v, %v", got, err)
	}
	if got, ok, err := s.MemberByAddress(ctx, alice); err != nil || !ok || got.ID != want.ID {
		t.Fatalf("by address: %+v, %v, %v", got, ok, err)
	}
	if _, ok, err := s.MemberByAddress(ctx, bob); err != nil || ok {
		t.Fatalf("bob: %v, %v", ok, err)
	}
	if decided, _ := s.Application(ctx, a.ID); decided.Status != types.Approved || !decided.DecidedAt.Equal(noon.Add(time.Hour)) {
		t.Fatalf("the application: %+v", decided)
	}

	// The same application approved again makes no second member.
	if _, err := s.Approve(ctx, a.ID, member("222222222222", a), noon.Add(2*time.Hour), nil); !is[types.Conflict](err) {
		t.Fatalf("approved twice: %v", err)
	}
	// Nor does another application from the same wallet: the database holds
	// one member per address, whatever the service checked first.
	again := application("bbbbbbbbbbbb", alice, noon.Add(3*time.Hour))
	if err := s.AddApplication(ctx, again); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Approve(ctx, again.ID, member("333333333333", again), noon.Add(4*time.Hour), nil); !is[types.Conflict](err) {
		t.Fatalf("a second member for one address: %v", err)
	}
	if still, _ := s.Application(ctx, again.ID); still.Status != types.Pending {
		t.Fatalf("the refused approval changed the application: %+v", still)
	}
	if _, err := s.Approve(ctx, "cccccccccccc", member("444444444444", a), noon, nil); !is[types.NotFound](err) {
		t.Fatalf("an unknown id: %v", err)
	}
}

func TestAServerStaysRegisteringUntilFleetControlAnswers(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	a := application("aaaaaaaaaaaa", alice, noon)
	if err := s.AddApplication(ctx, a); err != nil {
		t.Fatal(err)
	}
	m, err := s.Approve(ctx, a.ID, member("111111111111", a), noon, nil)
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := s.ServersRegistering(ctx)
	if err != nil || len(waiting) != 2 || !reflect.DeepEqual(waiting, m.Servers) {
		t.Fatalf("got  %+v, %v\nwant %+v", waiting, err, m.Servers)
	}
	if err := s.SetRegistration(ctx, m.Servers[0].ID, types.Registered, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRegistration(ctx, m.Servers[1].ID, types.Refused, "fleet control has another server called 111111111111-2"); err != nil {
		t.Fatal(err)
	}
	if waiting, err := s.ServersRegistering(ctx); err != nil || len(waiting) != 0 {
		t.Fatalf("still waiting: %+v, %v", waiting, err)
	}
	got, _ := s.Member(ctx, m.ID)
	if got.Servers[0].Registration != types.Registered || got.Servers[1].Registration != types.Refused ||
		got.Servers[1].Problem != "fleet control has another server called 111111111111-2" {
		t.Fatalf("%+v", got.Servers)
	}
}

func TestADecisionCommitsOnlyWithWhatItAlsoWrites(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	a := application("aaaaaaaaaaaa", alice, noon)
	if err := s.AddApplication(ctx, a); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("the audit log refused it")
	refuse := func(*sql.Tx) error { return failed }
	if _, err := s.Reject(ctx, a.ID, "No.", noon, refuse); !errors.Is(err, failed) {
		t.Fatalf("got %v", err)
	}
	if _, err := s.Approve(ctx, a.ID, member("111111111111", a), noon, refuse); !errors.Is(err, failed) {
		t.Fatalf("got %v", err)
	}
	if still, _ := s.Application(ctx, a.ID); still.Status != types.Pending {
		t.Fatalf("decided without its audit entry: %+v", still)
	}
	if _, ok, _ := s.MemberByAddress(ctx, alice); ok {
		t.Fatal("a member was made without the approval's audit entry")
	}
}
