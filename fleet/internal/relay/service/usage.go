package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// usageAtOnce is how many records one delivery carries.
const usageAtOnce = 500

// UsageOutbox keeps the usage records not yet delivered.
type UsageOutbox interface {
	Append([]types.UsageRecord) error
	Pending(max int) ([]types.UsageRecord, error)
	Remove(ids []string) error
}

// UsageReporter delivers usage records to fleet control's usage log.
type UsageReporter interface {
	ReportUsage(ctx context.Context, records []types.UsageRecord) error
}

// UsageDelivery moves the meter's finished records into the outbox, on disk,
// and from there to fleet control, at least once: a record leaves the outbox
// only after fleet control took it.
type UsageDelivery struct {
	Meter    *Meter
	Outbox   UsageOutbox
	Reporter UsageReporter
	Log      *slog.Logger
	Now      func() time.Time

	failing bool
}

// Run makes a pass every interval until ctx ends.
func (u *UsageDelivery) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		u.Pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Pass keeps what the meter finished, then delivers what the outbox holds.
func (u *UsageDelivery) Pass(ctx context.Context) {
	if err := u.Outbox.Append(u.Meter.Take(u.Now())); err != nil {
		// The records are lost: the meter handed them over. Say so loudly.
		u.Log.Error("could not keep usage records", "event", "usage_unkept", "error", err)
	}
	for {
		pending, err := u.Outbox.Pending(usageAtOnce)
		if err != nil {
			u.Log.Error("could not read the usage outbox", "event", "usage_unread", "error", err)
			return
		}
		if len(pending) == 0 {
			return
		}
		if err := u.Reporter.ReportUsage(ctx, pending); err != nil {
			if !u.failing && ctx.Err() == nil {
				u.Log.Warn("fleet control did not take usage; it waits in the outbox", "event", "usage_undelivered",
					"records", len(pending), "error", err)
			}
			u.failing = true
			return
		}
		u.failing = false
		ids := make([]string, len(pending))
		for i, r := range pending {
			ids[i] = r.RecordID
		}
		if err := u.Outbox.Remove(ids); err != nil {
			u.Log.Error("could not clear delivered usage; it will be sent again", "event", "usage_uncleared", "error", err)
			return
		}
		u.Log.Info("usage delivered", "event", "usage_delivered", "records", len(pending))
	}
}
