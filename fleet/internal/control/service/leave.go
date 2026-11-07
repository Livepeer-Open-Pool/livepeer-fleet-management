package service

import "context"

// FinishLeaving removes each instance taken off its server that is done:
// one whose server's relay, having served the revision that took it out of
// rotation, reports no sessions on it; or one whose server no relay has
// reported since well after it began leaving, as it is connected to none and
// so serves nothing. It returns them as server/deployment.
func (c *Control) FinishLeaving(ctx context.Context) ([]string, error) {
	servers, err := c.store.Servers(ctx)
	if err != nil {
		return nil, err
	}
	now := c.Now()
	var left []string
	for _, s := range servers {
		fresh := now.Sub(s.Status.SeenAt) <= StatusFresh
		for _, in := range s.Instances {
			if !in.Leaving() {
				continue
			}
			drained := fresh && s.Status.Revision >= in.LeavingRevision && s.Status.Instances[in.DeploymentID] == 0
			gone := !fresh && now.Sub(in.LeavingSince) > StatusFresh
			if !drained && !gone {
				continue
			}
			if err := c.notify(c.store.RemoveInstance(ctx, s.ID, in.DeploymentID)); err != nil {
				return left, err
			}
			left = append(left, s.ID+"/"+in.DeploymentID)
		}
	}
	return left, nil
}
