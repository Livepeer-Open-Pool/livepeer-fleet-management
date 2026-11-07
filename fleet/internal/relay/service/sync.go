package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Waits between failed requests for the catalog: doubling from the first to
// the last.
const (
	firstCatalogRetry = time.Second
	lastCatalogRetry  = 30 * time.Second
)

// Sync keeps the fleet's catalog current with fleet control, and keeps each
// new catalog in the cache, so a relay restarted while fleet control is down
// serves what it served.
type Sync struct {
	Control interface {
		// Catalog answers once fleet control's state is past after, or with
		// the same revision after a while; with after -1, at once.
		Catalog(ctx context.Context, after int64) (types.Catalog, error)
	}
	Cache interface{ Save(types.Catalog) error }
	Fleet *Fleet
	Log   *slog.Logger
	Sleep func(ctx context.Context, d time.Duration) bool // waits d; false if ctx ended first
}

// Run follows fleet control until ctx ends. While fleet control cannot be
// reached, the fleet keeps the catalog it has.
func (s *Sync) Run(ctx context.Context) error {
	sleep := s.Sleep
	if sleep == nil {
		sleep = pause
	}
	retry := firstCatalogRetry
	for ctx.Err() == nil {
		held := s.Fleet.Revision()
		cat, err := s.Control.Catalog(ctx, held)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			s.Log.Warn("could not get the catalog from fleet control; serving the one held", "event", "catalog_failed",
				"revision", held, "error", err, "retry_in", retry.String())
			if !sleep(ctx, retry) {
				break
			}
			retry = min(retry*2, lastCatalogRetry)
			continue
		}
		retry = firstCatalogRetry
		if cat.Revision == held {
			continue // nothing changed while fleet control waited
		}
		s.Fleet.Update(cat)
		if err := s.Cache.Save(cat); err != nil {
			s.Log.Warn("could not keep the catalog", "event", "catalog_not_kept", "revision", cat.Revision, "error", err)
		}
		s.Log.Info("serving a new catalog", "event", "catalog_updated", "revision", cat.Revision,
			"deployments", len(cat.Deployments), "servers", len(cat.Servers))
	}
	return nil
}

func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
