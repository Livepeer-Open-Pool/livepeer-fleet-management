package service

import (
	"context"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// StatusFresh is how long a relay's report of a server holds: relays report
// every few seconds, so a server no relay has reported for longer is
// connected to none.
const StatusFresh = 20 * time.Second

// retiringReason is what a retiring server's instances say.
const retiringReason = "retiring: finishing its sessions"

// RecordStatus keeps what a relay reported, and removes the retiring
// servers that are done. It returns the ids of the servers it removed.
func (c *Control) RecordStatus(ctx context.Context, relayID string, revision int64, servers []types.ServerStatus) ([]string, error) {
	if err := c.store.RecordStatus(ctx, relayID, revision, servers, c.Now()); err != nil {
		return nil, err
	}
	return c.FinishRetirements(ctx)
}

// Retire takes a server's instances out of rotation, and removes the server
// once its sessions have finished; its credential then stops working.
func (c *Control) Retire(ctx context.Context, id string) (types.Server, error) {
	if err := c.notify(c.store.Retire(ctx, id, retiringReason, c.Now())); err != nil {
		return types.Server{}, err
	}
	return c.Server(ctx, id)
}

// FinishRetirements removes each retiring server that is done: one whose
// relay, having served the revision that began its retirement, reports no
// sessions; or one no relay has reported since well after its retirement
// began, as it is connected to none and so serves nothing. It returns the
// ids of the servers it removed.
func (c *Control) FinishRetirements(ctx context.Context) ([]string, error) {
	retiring, err := c.store.RetiringServers(ctx)
	if err != nil {
		return nil, err
	}
	now := c.Now()
	var removed []string
	for _, s := range retiring {
		fresh := now.Sub(s.Status.SeenAt) <= StatusFresh
		drained := fresh && s.Status.Revision >= s.RetiringRevision && s.Status.Sessions == 0
		gone := !fresh && now.Sub(s.RetiringAt) > StatusFresh
		if !drained && !gone {
			continue
		}
		if err := c.RemoveServer(ctx, s.ID); err != nil {
			return removed, err
		}
		removed = append(removed, s.ID)
	}
	return removed, nil
}

// withFreshStatus forgets a status no relay has confirmed lately.
func (c *Control) withFreshStatus(s types.Server) types.Server {
	if c.Now().Sub(s.Status.SeenAt) > StatusFresh {
		s.Status = types.Status{}
	}
	return s
}
