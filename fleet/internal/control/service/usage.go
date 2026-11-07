package service

import (
	"context"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// RecordUsage keeps what relays delivered in the usage log, each record
// once, and returns how many were new.
func (c *Control) RecordUsage(ctx context.Context, records []types.UsageRecord) (int, error) {
	return c.store.AppendUsage(ctx, records, c.Now())
}

// Usage reads at most limit entries of the usage log after number after.
func (c *Control) Usage(ctx context.Context, after int64, limit int) ([]types.UsageEntry, error) {
	return c.store.UsageAfter(ctx, after, limit)
}
