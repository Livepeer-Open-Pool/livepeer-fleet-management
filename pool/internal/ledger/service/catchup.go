// Package service keeps the pool's ledger up with fleet control's usage log.
package service

import (
	"context"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// Feed is fleet control's usage log, read a page at a time after a number.
type Feed interface {
	Page(ctx context.Context, after int64) (records []types.Usage, nextAfter int64, err error)
}

// Ledger is where usage is booked, with how far the log has been read.
type Ledger interface {
	Cursor(ctx context.Context) (int64, error)
	Book(ctx context.Context, records []types.Usage, nextAfter int64) (int, error)
}

// CatchUp books what the log holds after the ledger's cursor, a page at a
// time, until a page comes back empty. Each page is booked with the cursor
// that follows it, so a failure leaves the ledger after the last page booked.
// It answers how many records were new.
func CatchUp(ctx context.Context, l Ledger, f Feed) (int, error) {
	total := 0
	for {
		after, err := l.Cursor(ctx)
		if err != nil {
			return total, err
		}
		page, next, err := f.Page(ctx, after)
		if err != nil || len(page) == 0 {
			return total, err
		}
		added, err := l.Book(ctx, page, next)
		total += added
		if err != nil {
			return total, err
		}
	}
}
