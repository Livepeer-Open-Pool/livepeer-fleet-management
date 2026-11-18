// Package runtime runs the redemption reader: it reads the node's settled
// tickets now and at every tick, and delivers them to the pool's ledger,
// until the context ends or the node's database has migrations the reader
// was not tested against.
package runtime

import (
	"context"
	"errors"
	"log/slog"
	"sync"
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
	return RunWith(ctx, r, ledger, ticks, log, nil)
}

// Counts is what the reader has done since it started.
type Counts struct {
	Delivered    int64     // redemptions the pool took
	Refused      int64     // settled tickets the contract refuses, set aside
	Pending      int       // redemptions read and not yet delivered
	ReadFailures int64     // readings of the node's database that failed
	LastRead     time.Time // the last reading that worked; zero before the first
}

// Progress keeps the reader's counts, for its metrics to read while it runs.
// It is safe for concurrent use.
type Progress struct {
	mu     sync.Mutex
	counts Counts
}

// Read returns the counts as they are now.
func (p *Progress) Read() Counts {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.counts
}

func (p *Progress) change(f func(c *Counts)) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	f(&p.counts)
}

// RunWith is Run, keeping count in progress of what it does; progress may
// be nil.
func RunWith(ctx context.Context, r *service.Reader, ledger Ledger, ticks <-chan time.Time, log *slog.Logger, progress *Progress) error {
	var pending []types.Redemption
	for {
		read, err := r.Poll(ctx)
		if err == nil {
			progress.change(func(c *Counts) { c.LastRead = time.Now() })
		} else {
			progress.change(func(c *Counts) { c.ReadFailures++ })
		}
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
				progress.change(func(c *Counts) { c.Refused++ })
				continue
			}
			pending = append(pending, t)
		}
		had := len(pending)
		pending = deliver(ctx, ledger, pending, log)
		progress.change(func(c *Counts) { c.Delivered, c.Pending = c.Delivered+int64(had-len(pending)), len(pending) })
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
