package service

import (
	"context"
	"errors"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// Closed is a window that closed, and its batch.
type Closed struct {
	Window types.Window
	Batch  types.Batch
}

// CloseDue closes, in order, every window whose end and settle delay have
// passed by now, starting after the last window closed, or with the window
// countsFrom falls in: a pool that was down for weeks closes each of them.
// Each closes at the commission given. A window another closer closed first
// is passed over.
func CloseDue(ctx context.Context, l Ledger, now, countsFrom time.Time, settleDelay time.Duration, commission string) ([]Closed, error) {
	var closed []Closed
	for {
		last, ok, err := l.LastClosed(ctx)
		if err != nil {
			return closed, err
		}
		next := types.WindowOf(countsFrom)
		if ok {
			next = types.WindowOf(last.End)
		}
		if now.Before(next.End.Add(settleDelay)) {
			return closed, nil
		}
		b, err := l.CloseWindow(ctx, next, now, commission)
		switch {
		case errors.Is(err, store.ErrClosed):
			continue
		case err != nil:
			return closed, err
		}
		closed = append(closed, Closed{Window: next, Batch: b})
	}
}
