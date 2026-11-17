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
	// Checkpoints, if set, keeps what the meter holds on each pass, so a
	// relay that stops books it when it starts again (Meter.Recover).
	Checkpoints MeterCheckpoints
	Log         *slog.Logger
	Now         func() time.Time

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

// MeterCheckpoints keeps the meter's last checkpoint.
type MeterCheckpoints interface {
	Save(types.MeterCheckpoint) error
}

// Pass keeps a checkpoint of the meter, then what the meter finished, then
// delivers what the outbox holds. The checkpoint comes first, so that what
// the meter hands the outbox is always in one or the other.
func (u *UsageDelivery) Pass(ctx context.Context) {
	now := u.Now()
	if u.Checkpoints != nil {
		if err := u.Checkpoints.Save(u.Meter.Checkpoint(now)); err != nil {
			u.Log.Error("could not keep the meter's checkpoint; a relay that stops now loses its open sessions' usage",
				"event", "meter_checkpoint_unkept", "error", err)
		}
	}
	if err := u.Outbox.Append(u.Meter.Take(now)); err != nil {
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

// KeptCheckpoint is a meter checkpoint a relay kept, as it starts again.
type KeptCheckpoint interface {
	Load() (types.MeterCheckpoint, bool, error)
	Clear() error
}

// BookCheckpoint books what a relay that stopped held at its last checkpoint:
// the records go to the outbox, on disk, and only then is the checkpoint
// forgotten. It answers how many records it booked, and the sessions that
// were open then, which the relay has lost (EndLost).
func BookCheckpoint(m *Meter, kept KeptCheckpoint, outbox UsageOutbox) (int, []types.OpenSession, error) {
	c, found, err := kept.Load()
	if err != nil || !found {
		return 0, nil, err
	}
	records := m.Recover(c)
	if err := outbox.Append(records); err != nil {
		return 0, nil, err
	}
	return len(records), c.Open, kept.Clear()
}

// EndLost ends the sessions a relay held when it stopped, which BookCheckpoint
// booked up to its last checkpoint. The relay no longer knows which server
// held each, and the node goes on holding them, so the customer goes on
// paying: stop releases each persistent one on the node, as for a session
// whose server left. A single-shot session was one request, which ended
// with the relay. Sessions refuses each until the node has let it go.
func EndLost(sessions *Sessions, lost []types.OpenSession, stop func(deployment, session, token string)) {
	for _, o := range lost {
		sessions.Lose(o.Deployment.ID, o.Session)
		if o.Deployment.Mode == types.Persistent {
			stop(o.Deployment.ID, o.Session, o.Token)
		}
	}
}
