package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// ErrInvalidCapacity is the error every cap that does not hold wraps.
var ErrInvalidCapacity = errors.New("the cap does not hold")

// maxCapacity is the most sessions the node takes for one app.
const maxCapacity = 10000

// CapInstance caps the sessions an instance takes, below or above its
// deployment's capacity, as when its server's GPUs take more or fewer than
// most; 0 gives it its deployment's capacity again. Relays register and
// place sessions by it.
func (c *Control) CapInstance(ctx context.Context, serverID, deploymentID string, capacity int) (types.Instance, error) {
	if capacity < 0 || capacity > maxCapacity {
		return types.Instance{}, fmt.Errorf("%w: an instance takes 1 to %d sessions, or 0 for its deployment's capacity", ErrInvalidCapacity, maxCapacity)
	}
	in, err := c.store.ChangeInstance(ctx, serverID, deploymentID, func(in types.Instance) types.Instance {
		in.Capacity = capacity
		return in
	})
	return in, c.notify(err)
}
