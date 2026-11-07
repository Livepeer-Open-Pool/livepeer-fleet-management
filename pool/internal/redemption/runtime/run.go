// Package runtime runs the redemption reader: it reads the node's settled
// tickets now and at every tick, and delivers them to the pool's ledger,
// until the context ends or the node's database has migrations the reader
// was not tested against.
package runtime

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"
)

// batch is the most redemptions sent at once.
const batch = 500

// Ledger is where redemptions are delivered: the pool's API.
type Ledger interface {
	// Refuses says why a redemption could never be delivered, or nil.
	Refuses(r types.Redemption) error
	Deliver(ctx context.Context, rs []types.Redemption) error
}

// Run polls r now and at every tick, and delivers what it read to the ledger.
// What could not be delivered waits for the next tick, oldest first; a
// redemption the contract refuses is logged as an error and set aside. An
// untested database stops the reader with service.ErrUntestedMigrations,
// logged as an error to alert on.
func Run(ctx context.Context, r *service.Reader, ledger Ledger, ticks <-chan time.Time, log *slog.Logger) error {
	var pending []types.Redemption
	for {
		read, err := r.Poll(ctx)
		switch {
		case errors.Is(err, service.ErrUntestedMigrations):
			log.Error("the node's payments database has changed; stopping", "event", "untested_migrations", "error", err.Error())
			return err
		case err != nil:
			log.Warn("could not read the node's payments database", "event", "read_failed", "error", err.Error())
		}
		for _, t := range read {
			log.Info("a ticket settled", "event", "redemption_settled", "sig", t.Sig,
				"face_value_wei", t.FaceValueWei.String(), "settled_at", t.SettledAt.Format(time.RFC3339Nano))
			if err := ledger.Refuses(t); err != nil {
				log.Error("a settled ticket cannot be delivered", "event", "redemption_refused", "sig", t.Sig, "error", err.Error())
				continue
			}
			pending = append(pending, t)
		}
		pending = deliver(ctx, ledger, pending, log)
		select {
		case <-ctx.Done():
			return nil
		case <-ticks:
		}
	}
}

// deliver sends pending in batches, and answers what is left.
func deliver(ctx context.Context, ledger Ledger, pending []types.Redemption, log *slog.Logger) []types.Redemption {
	for len(pending) > 0 {
		n := min(len(pending), batch)
		if err := ledger.Deliver(ctx, pending[:n]); err != nil {
			log.Warn("could not deliver redemptions to the pool", "event", "redemptions_undelivered", "pending", len(pending), "error", err.Error())
			return pending
		}
		log.Info("delivered redemptions to the pool", "event", "redemptions_delivered", "redemptions", n)
		pending = pending[n:]
	}
	return nil
}
