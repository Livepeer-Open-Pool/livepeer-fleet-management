// Package runtime runs the redemption reader: it reads the node's settled
// tickets now and at every tick, until the context ends or the node's
// database has migrations the reader was not tested against.
package runtime

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/service"
)

// Run polls r now and at every tick, logging each redemption read. A failed
// read is logged and tried again at the next tick. An untested database
// stops the reader with service.ErrUntestedMigrations, logged as an error to
// alert on: the reader must be tested against the node's new migrations
// before it reads that database again.
func Run(ctx context.Context, r *service.Reader, ticks <-chan time.Time, log *slog.Logger) error {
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
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticks:
		}
	}
}
