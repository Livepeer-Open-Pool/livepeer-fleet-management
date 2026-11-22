package service_test

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	ledger "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	people "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

var (
	monday = time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	made   = time.Date(2026, 11, 9, 0, 10, 0, 0, time.UTC)
)

const (
	alice = "0x8ba1f109551bD432803012645Ac136ddd64DBA72"
	bob   = "0x71C7656EC7ab88b098defB751B7401B5f6d8976F"
	carol = "0x2546BcD3c84621e976D8185a91A922aE77ECEc30"
	eve   = "0xbDA5747bFD65F08deb54cb465eB87D40e51B197E"
)

// books is the ledger's closed weeks, by their Monday.
type books struct {
	mu     sync.Mutex
	closed map[time.Time]ledger.Batch
	broken error
}

func (b *books) Batch(_ context.Context, w ledger.Window) (ledger.Batch, time.Time, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.broken != nil {
		return ledger.Batch{}, time.Time{}, b.broken
	}
	batch, ok := b.closed[w.Start]
	if !ok {
		return ledger.Batch{}, time.Time{}, ledger.ErrNotClosed
	}
	return batch, w.End.Add(10 * time.Minute), nil
}

func (b *books) close(start time.Time, lines ...ledger.Line) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed[start] = ledger.Batch{PayableWei: "425", Lines: lines}
}

// roster is the pool's members, by id.
type roster struct {
	mu      sync.Mutex
	members map[string]people.Member
}

func (r *roster) Member(_ context.Context, id string) (people.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.members[id]
	if !ok {
		return people.Member{}, people.NotFound{Reason: "no member has the id " + id}
	}
	return m, nil
}

func (r *roster) ban(id string)   { r.set(id, people.Banned) }
func (r *roster) unban(id string) { r.set(id, people.Active) }

func (r *roster) set(id, status string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.members[id]
	m.Status = status
	r.members[id] = m
}

type letter struct{ to, subject, text string }

type mailbox struct {
	mu   sync.Mutex
	sent []letter
}

func (m *mailbox) Send(_ context.Context, to, subject, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, letter{to, subject, text})
	return nil
}

type fixture struct {
	ctx     context.Context
	payouts *service.Payouts
	books   *books
	roster  *roster
	mail    *mailbox
	audit   *audit.Log
	approve bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	log, err := audit.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{ctx: context.Background(), books: &books{closed: map[time.Time]ledger.Batch{}}, mail: &mailbox{}, audit: log,
		approve: true, roster: &roster{members: map[string]people.Member{
			"aaaaaaaaaaaa": {ID: "aaaaaaaaaaaa", Address: alice, DisplayName: "Alice", Status: people.Active},
			"bbbbbbbbbbbb": {ID: "bbbbbbbbbbbb", Address: bob, DisplayName: "Bob", Status: people.Banned, Reason: "Returned garbage."},
			"cccccccccccc": {ID: "cccccccccccc", Address: carol, DisplayName: "Carol", Status: people.Active},
			"eeeeeeeeeeee": {ID: "eeeeeeeeeeee", Address: eve, DisplayName: "Eve", Status: people.Banned, Reason: "Spam."},
		}}}
	f.payouts = &service.Payouts{Store: s, Ledger: f.books, Members: f.roster, Mail: f.mail, OperatorEmail: "ops@open-pool.com",
		Region: "us-east", RegionName: "US East", AdminSite: "https://admin.open-pool.com", CountsFrom: monday,
		Now: func() time.Time { return made }, Log: slog.New(slog.DiscardHandler),
		NeedApproval: func(context.Context) (bool, error) { return f.approve, nil }}
	return f
}

func paid(owner, wei string) ledger.Line {
	return ledger.Line{OwnerID: owner, PaymentWei: wei, Paid: true}
}

func is[T error](err error) bool {
	var target T
	return errors.As(err, &target)
}

func TestEachClosedWeekBecomesAPayoutOfTheLinesItPays(t *testing.T) {
	f := newFixture(t)
	f.books.close(monday, paid("member:aaaaaaaaaaaa", "85"), paid("member:bbbbbbbbbbbb", "40"), paid("member:dddddddddddd", "5"),
		ledger.Line{OwnerID: "operator", PaymentWei: "295", Paid: false})
	f.payouts.MakeDue(f.ctx)
	f.payouts.MakeDue(f.ctx) // again, as on the next tick: nothing more

	all, err := f.payouts.List(f.ctx)
	if err != nil || len(all) != 1 {
		t.Fatalf("%+v, %v", all, err)
	}
	p := all[0]
	if !p.WindowStart.Equal(monday) || p.Status != types.Waiting || p.PayableWei != "425" || p.PayingWei() != "85" || len(p.Lines) != 3 {
		t.Fatalf("%+v", p)
	}
	want := []types.Line{
		{OwnerID: "member:aaaaaaaaaaaa", MemberID: "aaaaaaaaaaaa", DisplayName: "Alice", Address: alice, AmountWei: "85", State: types.Included, Payment: types.NoPayment},
		{OwnerID: "member:bbbbbbbbbbbb", MemberID: "bbbbbbbbbbbb", DisplayName: "Bob", Address: bob, AmountWei: "40", State: types.Excluded,
			Reason: "banned when the payout was made", Payment: types.NoPayment},
		{OwnerID: "member:dddddddddddd", AmountWei: "5", State: types.Excluded, Reason: "no member has this reference",
			Payment: types.NoPayment},
	}
	for i := range want {
		if p.Lines[i] != want[i] {
			t.Errorf("line %d: got %+v, want %+v", i, p.Lines[i], want[i])
		}
	}
	if len(f.mail.sent) != 1 || f.mail.sent[0].subject != "Open Pool US East: the payout for the week of 2026-11-02 needs approval" ||
		!strings.Contains(f.mail.sent[0].text, "https://admin.open-pool.com/payouts/2026-11-02?region=us-east") {
		t.Fatalf("mailed %+v", f.mail.sent)
	}

	// A week that paid no member is empty, and nobody is mailed.
	f.books.close(monday.AddDate(0, 0, 7), ledger.Line{OwnerID: "operator", PaymentWei: "425", Paid: false})
	f.payouts.MakeDue(f.ctx)
	if p, err := f.payouts.Get(f.ctx, monday.AddDate(0, 0, 7)); err != nil || p.Status != types.Empty || len(p.Lines) != 0 {
		t.Fatalf("%+v, %v", p, err)
	}
	if len(f.mail.sent) != 1 {
		t.Fatalf("mailed %+v", f.mail.sent)
	}
	if _, err := f.payouts.Approve(f.ctx, "ops@open-pool.com", monday.AddDate(0, 0, 7)); !is[types.Conflict](err) {
		t.Fatalf("approved an empty payout: %v", err)
	}
}

func TestApprovalChecksBansThenAndKeepsTheOperatorsChoices(t *testing.T) {
	f := newFixture(t)
	f.books.close(monday, paid("member:aaaaaaaaaaaa", "85"), paid("member:bbbbbbbbbbbb", "40"), paid("member:cccccccccccc", "20"),
		paid("member:dddddddddddd", "5"), paid("member:eeeeeeeeeeee", "7"))
	f.payouts.MakeDue(f.ctx)

	// The operator pays Bob despite his ban; Carol is banned after the payout was made.
	if _, err := f.payouts.SetLine(f.ctx, "ops@open-pool.com", monday, "member:bbbbbbbbbbbb", true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.payouts.SetLine(f.ctx, "ops@open-pool.com", monday, "member:dddddddddddd", true); !is[types.Refusal](err) {
		t.Fatalf("included a line with no address: %v", err)
	}
	f.roster.ban("cccccccccccc")
	// Eve's ban is lifted before approval: her line stays excluded unless the operator includes it.
	f.roster.unban("eeeeeeeeeeee")

	p, err := f.payouts.Approve(f.ctx, "api token", monday)
	if err != nil || p.Status != types.Approved || p.ApprovedBy != "api token" || !p.ApprovedAt.Equal(made) {
		t.Fatalf("%+v, %v", p, err)
	}
	states := map[string]string{}
	for _, l := range p.Lines {
		states[l.OwnerID] = l.State + ": " + l.Reason
	}
	want := map[string]string{
		"member:aaaaaaaaaaaa": "included: ",
		"member:bbbbbbbbbbbb": "included: included by the operator",
		"member:cccccccccccc": "excluded: banned when the payout was approved",
		"member:dddddddddddd": "excluded: no member has this reference",
		"member:eeeeeeeeeeee": "excluded: banned when the payout was made",
	}
	for owner, w := range want {
		if states[owner] != w {
			t.Errorf("%s: %q, want %q", owner, states[owner], w)
		}
	}
	if p.PayingWei() != "125" {
		t.Fatalf("paying %s", p.PayingWei())
	}
	if _, err := f.payouts.SetLine(f.ctx, "ops@open-pool.com", monday, "member:aaaaaaaaaaaa", false); !is[types.Conflict](err) {
		t.Fatalf("a line changed after approval: %v", err)
	}
	if _, err := f.payouts.Approve(f.ctx, "ops@open-pool.com", monday); !is[types.Conflict](err) {
		t.Fatalf("approved twice: %v", err)
	}

	entries, _, _ := f.audit.Page(f.ctx, 0, 10)
	if len(entries) != 2 || entries[0].Action != "payout.approve" || entries[0].Actor != "api token" || entries[0].Subject != "2026-11-02" ||
		entries[1].Action != "payout.line" || entries[1].Detail != "member:bbbbbbbbbbbb included" {
		t.Fatalf("audited %+v", entries)
	}
}

func TestWithoutApprovalThePoolApprovesEachPayoutAsItIsMade(t *testing.T) {
	f := newFixture(t)
	f.approve = false
	f.books.close(monday, paid("member:aaaaaaaaaaaa", "85"))
	f.payouts.MakeDue(f.ctx)
	p, err := f.payouts.Get(f.ctx, monday)
	if err != nil || p.Status != types.Approved || p.ApprovedBy != "pool" {
		t.Fatalf("%+v, %v", p, err)
	}
	if len(f.mail.sent) != 0 {
		t.Fatalf("mailed %+v", f.mail.sent)
	}
}

func TestALedgerThatCannotBeReadMakesNothing(t *testing.T) {
	f := newFixture(t)
	f.books.close(monday, paid("member:aaaaaaaaaaaa", "85"))
	f.books.broken = errors.New("disk I/O error")
	f.payouts.MakeDue(f.ctx)
	if all, _ := f.payouts.List(f.ctx); len(all) != 0 {
		t.Fatalf("%+v", all)
	}
	f.books.broken = nil
	f.payouts.MakeDue(f.ctx)
	if all, _ := f.payouts.List(f.ctx); len(all) != 1 {
		t.Fatalf("%+v", all)
	}
}
