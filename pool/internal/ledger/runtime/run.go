package runtime

import (
	"context"
	"log/slog"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/service"
)

// Settings are the ledger's rules: the first day it counts, how long a
// window waits after its end to close, and the operator's commission.
type Settings struct {
	CountsFrom  time.Time
	SettleDelay time.Duration
	Commission  func(context.Context) (string, error)
}

// Run catches the ledger up with fleet control's usage log now and at every
// tick, until the context ends, counting usage that ended from CountsFrom
// on, then closes every window that is due by now(), at the commission in
// force then. A failed read or close is logged and tried again at the next
// tick, from where the ledger left off.
func Run(ctx context.Context, l service.Ledger, f service.Feed, s Settings, now func() time.Time, ticks <-chan time.Time,
	log *slog.Logger) error {
	for {
		added, ignored, err := service.CatchUp(ctx, l, f, s.CountsFrom)
		if added > 0 || ignored > 0 {
			after, _ := l.Cursor(ctx)
			log.Info("usage booked", "event", "usage_booked", "records", added, "before_counts_from", ignored, "after", after)
		}
		if err != nil && ctx.Err() == nil {
			log.Warn("could not read fleet control's usage log", "event", "usage_read_failed", "error", err.Error())
		}
		var closed []service.Closed
		commission, err := s.Commission(ctx)
		if err == nil {
			closed, err = service.CloseDue(ctx, l, now(), s.CountsFrom, s.SettleDelay, commission)
		}
		for _, c := range closed {
			b := c.Batch
			log.Info("a window closed", "event", "window_closed", "window", c.Window.Start.Format("2006-01-02"),
				"pot_wei", b.PotWei, "carried_in_wei", b.CarriedInWei, "payable_wei", b.PayableWei, "usage_usd", b.UsageUSD,
				"lines", len(b.Lines), "remainder_wei", b.RemainderWei, "carried_out_wei", b.CarriedOutWei)
		}
		if err != nil && ctx.Err() == nil {
			log.Error("could not close a window", "event", "window_close_failed", "error", err.Error())
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticks:
		}
	}
}
