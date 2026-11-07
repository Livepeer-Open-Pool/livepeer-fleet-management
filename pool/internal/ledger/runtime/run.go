package runtime

import (
	"context"
	"log/slog"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
)

// Run catches the ledger up with fleet control's usage log now and at every
// tick, until the context ends, counting usage that ended from countsFrom
// on. A failed read is logged and tried again at the next tick, from where
// the ledger left off.
func Run(ctx context.Context, l service.Ledger, f service.Feed, countsFrom time.Time, ticks <-chan time.Time, log *slog.Logger) error {
	for {
		added, ignored, err := service.CatchUp(ctx, l, f, countsFrom)
		if added > 0 || ignored > 0 {
			after, _ := l.Cursor(ctx)
			log.Info("usage booked", "event", "usage_booked", "records", added, "before_counts_from", ignored, "after", after)
		}
		if err != nil && ctx.Err() == nil {
			log.Warn("could not read fleet control's usage log", "event", "usage_read_failed", "error", err.Error())
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticks:
		}
	}
}
