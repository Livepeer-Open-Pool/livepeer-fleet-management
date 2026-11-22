package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

var monday = time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

// feed stands in for fleet control's usage log: numbered entries, served a
// page at a time after a number, as GET /v1/usage serves them.
type feed struct {
	entries []types.Usage
	size    int
	fail    func(after int64) error
	asked   []int64
}

func (f *feed) Page(_ context.Context, after int64) ([]types.Usage, int64, error) {
	f.asked = append(f.asked, after)
	if f.fail != nil {
		if err := f.fail(after); err != nil {
			return nil, 0, err
		}
	}
	var page []types.Usage
	next := after
	for _, e := range f.entries {
		if e.Seq > after && len(page) < f.size {
			page = append(page, e)
			next = e.Seq
		}
	}
	return page, next, nil
}

func entry(seq int64, id string) types.Usage {
	return types.Usage{Seq: seq, RecordID: id, Kind: "requests", OwnerID: "member-a", EndedAt: monday.Add(time.Duration(seq) * time.Minute),
		StartedAt: monday, Requests: 1, PriceUSD: "0.001", PriceUnit: "request", ValueUSD: "0.001"}
}

func ledger(t *testing.T) *store.Store {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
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

func TestReadsTheLogAPageAtATimeFromWhereItLeftOff(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	f := &feed{size: 2, entries: []types.Usage{entry(1, "a"), entry(2, "b"), entry(3, "c")}}
	if added, _, err := service.CatchUp(ctx, l, f, time.Time{}); err != nil || added != 3 {
		t.Fatalf("got %d, %v", added, err)
	}
	if want := []int64{0, 2, 3}; !equal(f.asked, want) {
		t.Fatalf("asked after %v, want %v", f.asked, want)
	}
	f.entries = append(f.entries, entry(4, "d"))
	f.asked = nil
	if added, _, err := service.CatchUp(ctx, l, f, time.Time{}); err != nil || added != 1 || f.asked[0] != 3 {
		t.Fatalf("got %d, %v, asked after %v", added, err, f.asked)
	}
}

func TestKeepsEveryRecordOnceWhenTheLogHoldsItTwice(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	f := &feed{size: 2, entries: []types.Usage{entry(1, "a"), entry(2, "b"), entry(3, "a"), entry(4, "b")}}
	if added, _, err := service.CatchUp(ctx, l, f, time.Time{}); err != nil || added != 2 {
		t.Fatalf("got %d, %v", added, err)
	}
	if got, _ := l.Booked(ctx, types.WindowOf(monday)); len(got) != 2 {
		t.Fatalf("got %d records booked, want 2", len(got))
	}
}

func TestAFailedPageLeavesTheCursorAfterTheLastOneBooked(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	down := errors.New("fleet control could not be reached")
	f := &feed{size: 1, entries: []types.Usage{entry(1, "a"), entry(2, "b")},
		fail: func(after int64) error {
			if after == 1 {
				return down
			}
			return nil
		}}
	if added, _, err := service.CatchUp(ctx, l, f, time.Time{}); !errors.Is(err, down) || added != 1 {
		t.Fatalf("got %d, %v", added, err)
	}
	if after, _ := l.Cursor(ctx); after != 1 {
		t.Fatalf("got cursor %d", after)
	}
	f.fail = nil
	if added, _, err := service.CatchUp(ctx, l, f, time.Time{}); err != nil || added != 1 {
		t.Fatalf("got %d, %v", added, err)
	}
}

func equal(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCountsNoUsageFromBeforeThePoolStarted(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	countsFrom := monday.Add(2 * time.Minute)
	f := &feed{size: 10, entries: []types.Usage{entry(1, "before"), entry(2, "at"), entry(3, "after")}}
	added, ignored, err := service.CatchUp(ctx, l, f, countsFrom)
	if err != nil || added != 2 || ignored != 1 {
		t.Fatalf("got %d added, %d ignored, %v", added, ignored, err)
	}
	if after, _ := l.Cursor(ctx); after != 3 {
		t.Fatalf("the cursor moves past what is not counted: got %d", after)
	}
	booked, _ := l.Booked(ctx, types.WindowOf(monday))
	if len(booked) != 2 || booked[0].RecordID != "at" || booked[1].RecordID != "after" {
		t.Fatalf("got %+v", booked)
	}
}

func TestTakesEachRedemptionOnceAndNoneFromBeforeThePoolStarted(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	countsFrom := monday
	settled := func(id string, at time.Time) types.Redemption {
		return types.Redemption{TicketID: id, NodeID: "us-east-1", FaceValueWei: "1", SettledAt: at}
	}
	rs := []types.Redemption{settled("history", monday.Add(-time.Hour)), settled("a", monday), settled("b", monday.Add(time.Hour))}
	if added, ignored, err := service.TakeRedemptions(ctx, l, rs, countsFrom); err != nil || added != 2 || ignored != 1 {
		t.Fatalf("got %d added, %d ignored, %v", added, ignored, err)
	}
	if added, ignored, err := service.TakeRedemptions(ctx, l, rs, countsFrom); err != nil || added != 0 || ignored != 1 {
		t.Fatalf("again: got %d added, %d ignored, %v", added, ignored, err)
	}
	if got, _ := l.Redemptions(ctx, types.WindowOf(monday)); len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
}
