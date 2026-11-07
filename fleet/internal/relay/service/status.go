package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// StatusReporter tells fleet control which servers are connected here.
type StatusReporter interface {
	ReportStatus(ctx context.Context, relayID string, revision int64, servers []types.ServerStatus) error
}

// Status reports to fleet control, every few seconds, the servers connected
// to this relay and the sessions bound to each, as of the catalog revision
// it serves. Fleet control shows it, and retires a server once its relay,
// knowing it is retiring, reports no sessions on it.
type Status struct {
	Fleet    *Fleet
	Reporter StatusReporter
	RelayID  string
	Log      *slog.Logger

	failing bool
}

// Run reports every interval until ctx ends.
func (s *Status) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		s.Report(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Report sends one report. A failure is logged once, until a report goes
// through again.
func (s *Status) Report(ctx context.Context) {
	// The revision is read first: the servers are then at least as current.
	revision := s.Fleet.Revision()
	err := s.Reporter.ReportStatus(ctx, s.RelayID, revision, s.Fleet.Statuses())
	switch {
	case err != nil && !s.failing && ctx.Err() == nil:
		s.Log.Warn("fleet control did not take the relay's status", "event", "status_unreported", "error", err)
		s.failing = true
	case err == nil && s.failing:
		s.Log.Info("fleet control takes the relay's status again", "event", "status_reported")
		s.failing = false
	}
}
