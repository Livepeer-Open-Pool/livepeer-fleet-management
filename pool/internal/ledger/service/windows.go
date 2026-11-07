package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// ErrNotAWindow means a day that starts no window: windows start on Mondays.
var ErrNotAWindow = errors.New("a window starts on a Monday, 00:00 UTC")

// Windows lists every window from the one countsFrom falls in through the
// one open at now, oldest first, each with what is booked in it: the
// redemptions and each owner's usage, so far for an open window.
func Windows(ctx context.Context, l Ledger, countsFrom, now time.Time) ([]types.WindowSummary, error) {
	var out []types.WindowSummary
	for w := types.WindowOf(countsFrom); !w.Start.After(now); w = types.WindowOf(w.End) {
		s := types.WindowSummary{Window: w}
		_, closedAt, err := l.Batch(ctx, w)
		switch {
		case err == nil:
			s.ClosedAt = closedAt
		case !errors.Is(err, store.ErrNotClosed):
			return nil, err
		}
		redemptions, err := l.Redemptions(ctx, w)
		if err != nil {
			return nil, err
		}
		if s.RedeemedWei, err = types.TotalWei(redemptions); err != nil {
			return nil, err
		}
		booked, err := l.Booked(ctx, w)
		if err != nil {
			return nil, err
		}
		usage := make([]types.OwnerUsage, 0, len(booked))
		for _, u := range booked {
			usage = append(usage, types.OwnerUsage{OwnerID: u.OwnerID, ValueUSD: u.ValueUSD})
		}
		if s.Owners, s.UsageUSD, err = types.Tally(usage); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// Batch is the batch the window starting at start closed into, and when it
// closed: ErrNotAWindow when start is not a Monday 00:00 UTC, and
// store.ErrNotClosed when the window has not closed.
func Batch(ctx context.Context, l Ledger, start time.Time) (types.Batch, time.Time, error) {
	w := types.WindowOf(start)
	if !w.Start.Equal(start) {
		return types.Batch{}, time.Time{}, fmt.Errorf("%w; %s is not one", ErrNotAWindow, start.Format("2006-01-02 15:04"))
	}
	b, at, err := l.Batch(ctx, w)
	if errors.Is(err, store.ErrNotClosed) {
		return types.Batch{}, time.Time{}, fmt.Errorf("%w: the window from %s", err, start.Format("2006-01-02"))
	}
	return b, at, err
}
