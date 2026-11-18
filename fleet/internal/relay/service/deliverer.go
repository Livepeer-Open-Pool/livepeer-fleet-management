package service

import (
	"context"
	"log/slog"
	"time"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// retryDelivery is how long a state an agent did not take waits to be sent
// again.
const retryDelivery = 5 * time.Second

// Sender hands a server's agent its desired state, over its tunnel, and
// returns the image the agent says it runs, which is empty when it does not
// say; an agent says so whether or not it takes the state.
type Sender interface {
	SendDesiredState(ctx context.Context, link Link, server string, state desired.Signed) (agentImage string, err error)
}

// Deliverer hands each connected server's agent the desired state fleet
// control signed for it: when the server connects, and whenever the state
// changes. The agent verifies it; the relay only carries it.
type Deliverer struct {
	Fleet  *Fleet
	Sender Sender
	Log    *slog.Logger
	Now    func() time.Time

	delivered map[string]delivery // by server
}

// delivery is the last state sent to a server's agent, over which tunnel,
// and whether the agent took it.
type delivery struct {
	tunnel     uint64
	generation string
	taken      bool
	at         time.Time
}

// Run makes a pass every tick until ctx ends.
func (d *Deliverer) Run(ctx context.Context, tick time.Duration) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		d.Pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Pass sends each agent whose state it has not taken its state, waiting
// retryDelivery after a failure.
func (d *Deliverer) Pass(ctx context.Context) {
	if d.delivered == nil {
		d.delivered = map[string]delivery{}
	}
	now := d.Now()
	present := map[string]bool{}
	for _, x := range d.Fleet.Deliverables() {
		present[x.Server] = true
		last, ok := d.delivered[x.Server]
		same := ok && last.tunnel == x.Tunnel && last.generation == x.State.Generation
		if same && (last.taken || now.Sub(last.at) < retryDelivery) {
			continue
		}
		image, err := d.Sender.SendDesiredState(ctx, x.Link, x.Server, x.State)
		d.Fleet.SetAgentImage(x.Server, x.Tunnel, image)
		d.delivered[x.Server] = delivery{tunnel: x.Tunnel, generation: x.State.Generation, taken: err == nil, at: now}
		if err != nil {
			d.Log.Warn("the agent did not take its desired state", "event", "desired_state_undelivered",
				"server_id", x.Server, "generation", x.State.Generation, "error", err)
			continue
		}
		d.Log.Info("handed the agent its desired state", "event", "desired_state_delivered",
			"server_id", x.Server, "generation", x.State.Generation)
	}
	for server := range d.delivered {
		if !present[server] {
			delete(d.delivered, server)
		}
	}
}
