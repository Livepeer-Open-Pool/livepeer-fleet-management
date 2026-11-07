package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
	money "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/money/types"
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

// Groups and periods a usage summary can have.
const (
	ByServer     = "server"
	ByDeployment = "deployment"
	Hourly       = "hour"
	Daily        = "day"
)

// SummaryRow is what one server or deployment served in one period.
type SummaryRow struct {
	Key       string
	StartsAt  time.Time
	Value     money.USD
	Sessions  int64
	SessionMs int64
	Requests  int64
}

// UsageSummary sums the records that ended from from to to by group (server
// or deployment) and period (hour or day): exact values, sessions and their
// time, and requests. Rows are by period, then key.
func (c *Control) UsageSummary(ctx context.Context, group, period string, from, to time.Time) ([]SummaryRow, error) {
	records, err := c.store.UsageEnded(ctx, from, to)
	if err != nil {
		return nil, err
	}
	step := time.Hour
	if period == Daily {
		step = 24 * time.Hour
	}
	type key struct {
		id    string
		start time.Time
	}
	sums := map[key]*SummaryRow{}
	for _, r := range records {
		ended, err := time.Parse(time.RFC3339Nano, r.EndedAt)
		if err != nil {
			return nil, err
		}
		value, err := money.Parse(r.ValueUSD)
		if err != nil {
			return nil, fmt.Errorf("usage record %s: %w", r.RecordID, err)
		}
		k := key{r.ServerID, ended.UTC().Truncate(step)}
		if group == ByDeployment {
			k.id = r.DeploymentID
		}
		row := sums[k]
		if row == nil {
			row = &SummaryRow{Key: k.id, StartsAt: k.start, Value: money.Zero()}
			sums[k] = row
		}
		row.Value = row.Value.Add(value)
		row.Requests += r.Requests
		if r.Kind == "session" {
			row.Sessions++
			row.SessionMs += r.DurationMs
		}
	}
	out := make([]SummaryRow, 0, len(sums))
	for _, row := range sums {
		out = append(out, *row)
	}
	slices.SortFunc(out, func(a, b SummaryRow) int {
		if c := a.StartsAt.Compare(b.StartsAt); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out, nil
}
