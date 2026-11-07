// Package service keeps the pool's ledger: it books fleet control's usage log
// and the redemptions the reader delivers, from the day the pool counts from.
package service

import (
	"context"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// Feed is fleet control's usage log, read a page at a time after a number.
type Feed interface {
	Page(ctx context.Context, after int64) (records []types.Usage, nextAfter int64, err error)
}

// Ledger is where usage and redemptions are booked.
type Ledger interface {
	Cursor(ctx context.Context) (int64, error)
	Book(ctx context.Context, records []types.Usage, nextAfter int64) (int, error)
	BookRedemptions(ctx context.Context, rs []types.Redemption) (int, error)
	LastClosed(ctx context.Context) (types.Window, bool, error)
	CloseWindow(ctx context.Context, w types.Window, at time.Time, commission string) (types.Batch, error)
	Batch(ctx context.Context, w types.Window) (types.Batch, time.Time, error)
	Booked(ctx context.Context, w types.Window) ([]types.Usage, error)
	Redemptions(ctx context.Context, w types.Window) ([]types.Redemption, error)
}

// CatchUp books what the log holds after the ledger's cursor, a page at a
// time, until a page comes back empty. Each page is booked with the cursor
// that follows it, so a failure leaves the ledger after the last page booked.
// A record that ended before countsFrom is not booked, but the cursor moves
// past it. It answers how many records were new, and how many were not
// counted.
func CatchUp(ctx context.Context, l Ledger, f Feed, countsFrom time.Time) (added, ignored int, err error) {
	for {
		after, err := l.Cursor(ctx)
		if err != nil {
			return added, ignored, err
		}
		page, next, err := f.Page(ctx, after)
		if err != nil || len(page) == 0 {
			return added, ignored, err
		}
		counted := page[:0:0]
		for _, u := range page {
			if u.EndedAt.Before(countsFrom) {
				ignored++
				continue
			}
			counted = append(counted, u)
		}
		n, err := l.Book(ctx, counted, next)
		added += n
		if err != nil {
			return added, ignored, err
		}
	}
}

// TakeRedemptions books the redemptions that settled at or after countsFrom,
// each once. The node's database holds every ticket it ever redeemed, so the
// pool counts only those from the day it started. It answers how many were
// new, and how many were not counted.
func TakeRedemptions(ctx context.Context, l Ledger, rs []types.Redemption, countsFrom time.Time) (added, ignored int, err error) {
	counted := rs[:0:0]
	for _, r := range rs {
		if r.SettledAt.Before(countsFrom) {
			ignored++
			continue
		}
		counted = append(counted, r)
	}
	added, err = l.BookRedemptions(ctx, counted)
	return added, ignored, err
}
