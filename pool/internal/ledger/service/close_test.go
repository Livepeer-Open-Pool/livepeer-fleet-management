package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

const settleDelay = 10 * time.Minute

func starts(closed []service.Closed) []string {
	var out []string
	for _, c := range closed {
		out = append(out, c.Window.Start.Format("2006-01-02"))
	}
	return out
}

func TestAWindowClosesOnceItsEndAndTheSettleDelayHavePassed(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	countsFrom := monday.Add(36 * time.Hour) // Tuesday noon: the first window is still this week
	end := types.WindowOf(monday).End
	for _, now := range []time.Time{monday.Add(48 * time.Hour), end, end.Add(settleDelay - time.Nanosecond)} {
		if closed, err := service.CloseDue(ctx, l, now, countsFrom, settleDelay, "0.15"); err != nil || len(closed) != 0 {
			t.Fatalf("at %s: closed %v, %v", now, starts(closed), err)
		}
	}
	closed, err := service.CloseDue(ctx, l, end.Add(settleDelay), countsFrom, settleDelay, "0.15")
	if err != nil || len(closed) != 1 || !closed[0].Window.Start.Equal(monday) {
		t.Fatalf("closed %v, %v", starts(closed), err)
	}
	if again, err := service.CloseDue(ctx, l, end.Add(settleDelay), countsFrom, settleDelay, "0.15"); err != nil || len(again) != 0 {
		t.Fatalf("closed again: %v, %v", starts(again), err)
	}
}

func TestEveryWindowDueClosesInOrderAfterThePoolWasDown(t *testing.T) {
	ctx := context.Background()
	l := ledger(t)
	now := monday.AddDate(0, 0, 21).Add(time.Hour) // three weeks on
	closed, err := service.CloseDue(ctx, l, now, monday, settleDelay, "0.15")
	if err != nil {
		t.Fatal(err)
	}
	if got := starts(closed); len(got) != 3 || got[0] != "2026-11-02" || got[1] != "2026-11-09" || got[2] != "2026-11-16" {
		t.Fatalf("closed %v", got)
	}
	if closed[2].Batch.PotWei != "0" {
		t.Fatalf("an empty week's batch: %+v", closed[2].Batch)
	}
}
