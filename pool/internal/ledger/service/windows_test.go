package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

func TestListsEachWindowFromTheFirstDayThroughTheOneOpenNow(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	owned := func(seq int64, owner, value string, ended time.Time) types.Usage {
		u := entry(seq, owner+"-"+value)
		u.OwnerID, u.ValueUSD, u.EndedAt = owner, value, ended
		return u
	}
	if _, err := l.Book(ctx, []types.Usage{owned(1, "member:alice", "20", monday.Add(time.Hour)),
		owned(2, "operator", "60", monday.Add(2*time.Hour)), owned(3, "member:alice", "0.003", monday.AddDate(0, 0, 8))}, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := l.BookRedemptions(ctx, []types.Redemption{{TicketID: "0xa", FaceValueWei: "4", SettledAt: monday.Add(time.Hour)},
		{TicketID: "0xb", FaceValueWei: "6", SettledAt: monday.Add(time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	closedAt := monday.AddDate(0, 0, 7).Add(10 * time.Minute)
	if _, err := l.CloseWindow(ctx, types.WindowOf(monday), closedAt, "0.15"); err != nil {
		t.Fatal(err)
	}

	now := monday.AddDate(0, 0, 9) // Wednesday of the second week
	got, err := service.Windows(ctx, l, monday.Add(36*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d windows, want this week's and last week's", len(got))
	}
	first, second := got[0], got[1]
	if !first.Window.Start.Equal(monday) || !first.ClosedAt.Equal(closedAt) || first.RedeemedWei != "10" || first.UsageUSD != "80" ||
		len(first.Owners) != 2 || first.Owners[0] != (types.OwnerUsage{OwnerID: "member:alice", ValueUSD: "20"}) {
		t.Fatalf("the closed week: %+v", first)
	}
	if !second.Window.Start.Equal(monday.AddDate(0, 0, 7)) || !second.ClosedAt.IsZero() || second.RedeemedWei != "0" ||
		second.UsageUSD != "0.003" || len(second.Owners) != 1 {
		t.Fatalf("the open week: %+v", second)
	}
}

func TestListsNoWindowBeforeThePoolCounts(t *testing.T) {
	got, err := service.Windows(context.Background(), ledger(t), monday.AddDate(0, 0, 14), monday)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestReadsABatchOnlyOnceItsWindowHasClosed(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	if _, _, err := service.Batch(ctx, l, monday); err == nil || !strings.Contains(err.Error(), "not closed") {
		t.Fatalf("an open window: %v", err)
	}
	if _, err := l.CloseWindow(ctx, types.WindowOf(monday), monday.AddDate(0, 0, 7), "0.15"); err != nil {
		t.Fatal(err)
	}
	if b, _, err := service.Batch(ctx, l, monday); err != nil || b.Commission != "0.15" {
		t.Fatalf("got %+v, %v", b, err)
	}
	if _, _, err := service.Batch(ctx, l, monday.AddDate(0, 0, 1)); err == nil || !strings.Contains(err.Error(), "Monday") {
		t.Fatalf("a Tuesday: %v", err)
	}
}
