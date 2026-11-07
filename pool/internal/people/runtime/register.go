package runtime

import (
	"context"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/service"
)

// RegisterWaiting registers with fleet control the members' servers it has
// not taken yet, once at the start and then on each tick, until ctx ends.
func RegisterWaiting(ctx context.Context, apps *service.Applications, tick <-chan time.Time) {
	for {
		apps.RegisterWaiting(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}
