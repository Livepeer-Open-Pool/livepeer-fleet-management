package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

var (
	monday = time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	made   = time.Date(2026, 11, 9, 0, 10, 0, 0, time.UTC)
)

func open(t *testing.T, path string) *store.Store {
	t.Helper()
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func is[T error](err error) bool {
	var target T
	return errors.As(err, &target)
}

func payout(start time.Time) types.Payout {
	return types.Payout{WindowStart: start, Status: types.Waiting, PayableWei: "425", CreatedAt: made, Lines: []types.Line{
		{OwnerID: "member:aaaaaaaaaaaa", MemberID: "aaaaaaaaaaaa", DisplayName: "Alice", Address: "0x8ba1f109551bD432803012645Ac136ddd64DBA72",
			AmountWei: "85", State: types.Included, Payment: types.NoPayment},
		{OwnerID: "member:bbbbbbbbbbbb", MemberID: "bbbbbbbbbbbb", DisplayName: "Bob", Address: "0x71C7656EC7ab88b098defB751B7401B5f6d8976F",
			AmountWei: "40", State: types.Excluded, Reason: "banned when the payout was made", Payment: types.NoPayment},
	}}
}

func TestAPayoutIsKeptOncePerWeek(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	s := open(t, path)
	if _, ok, err := s.LastPayout(ctx); err != nil || ok {
		t.Fatalf("before any: %v, %v", ok, err)
	}
	p := payout(monday)
	if err := s.AddPayout(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPayout(ctx, p); !is[types.Conflict](err) {
		t.Fatalf("the same week twice: %v", err)
	}
	next := payout(monday.AddDate(0, 0, 7))
	next.Lines, next.Status = nil, types.Empty
	if err := s.AddPayout(ctx, next); err != nil {
		t.Fatal(err)
	}

	s = open(t, path)
	if last, ok, err := s.LastPayout(ctx); err != nil || !ok || !last.Equal(next.WindowStart) {
		t.Fatalf("last: %v, %v, %v", last, ok, err)
	}
	if got, err := s.Payout(ctx, monday); err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("got  %+v, %v\nwant %+v", got, err, p)
	}
	if all, err := s.Payouts(ctx); err != nil || len(all) != 2 || !all[0].WindowStart.Equal(next.WindowStart) || len(all[0].Lines) != 0 {
		t.Fatalf("newest first: %+v, %v", all, err)
	}
	if _, err := s.Payout(ctx, monday.AddDate(0, 0, 14)); !is[types.NotFound](err) {
		t.Fatalf("a week with no payout: %v", err)
	}
}

func TestLinesChangeOnlyUntilApproval(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	if err := s.AddPayout(ctx, payout(monday)); err != nil {
		t.Fatal(err)
	}
	got, err := s.SetLine(ctx, monday, "member:bbbbbbbbbbbb", types.Included, "included by the operator", nil)
	if err != nil || got.Lines[1].State != types.Included || !got.Lines[1].SetByOperator || got.Lines[1].Reason != "included by the operator" {
		t.Fatalf("%+v, %v", got.Lines, err)
	}
	if _, err := s.SetLine(ctx, monday, "member:cccccccccccc", types.Excluded, "", nil); !is[types.NotFound](err) {
		t.Fatalf("a line it does not have: %v", err)
	}

	// Approval applies its decisions to the lines the operator did not
	// choose, and keeps the operator's.
	at := made.Add(time.Hour)
	decisions := map[string]types.Line{
		"member:aaaaaaaaaaaa": {State: types.Excluded, Reason: "banned when the payout was approved"},
		"member:bbbbbbbbbbbb": {State: types.Excluded, Reason: "banned when the payout was approved"},
	}
	approved, err := s.Approve(ctx, monday, decisions, "ops@open-pool.com", at, nil)
	if err != nil || approved.Status != types.Approved || approved.ApprovedBy != "ops@open-pool.com" || !approved.ApprovedAt.Equal(at) {
		t.Fatalf("%+v, %v", approved, err)
	}
	if approved.Lines[0].State != types.Excluded || approved.Lines[1].State != types.Included {
		t.Fatalf("lines: %+v", approved.Lines)
	}
	if _, err := s.SetLine(ctx, monday, "member:aaaaaaaaaaaa", types.Included, "", nil); !is[types.Conflict](err) {
		t.Fatalf("a line changed after approval: %v", err)
	}
	if _, err := s.Approve(ctx, monday, nil, "ops@open-pool.com", at, nil); !is[types.Conflict](err) {
		t.Fatalf("approved twice: %v", err)
	}
}

func TestADecisionCommitsOnlyWithWhatItAlsoWrites(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	if err := s.AddPayout(ctx, payout(monday)); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("the audit log refused it")
	refuse := func(*sql.Tx) error { return failed }
	if _, err := s.SetLine(ctx, monday, "member:aaaaaaaaaaaa", types.Excluded, "", refuse); !errors.Is(err, failed) {
		t.Fatalf("got %v", err)
	}
	if _, err := s.Approve(ctx, monday, nil, "ops@open-pool.com", made, refuse); !errors.Is(err, failed) {
		t.Fatalf("got %v", err)
	}
	if got, _ := s.Payout(ctx, monday); got.Status != types.Waiting || got.Lines[0].State != types.Included {
		t.Fatalf("changed without its audit entry: %+v", got)
	}
}
