package runtime

import (
	"context"
	"sync"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
)

// Metrics gives reg fleet control's metrics, each read from its own state
// when it is scraped: its servers, their instances by rotation, the sessions
// relays report, and how far its agents are from wanted, the image its
// config names. No label is a server.
func Metrics(reg *metrics.Registry, c *service.Control, wanted string) {
	// One reading of the servers serves every metric of a scrape that asks
	// within a second of the last.
	var (
		mu      sync.Mutex // a scrape reads its metrics side by side
		read    time.Time
		servers []types.Server
	)
	fleet := func() []types.Server {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(read) > time.Second {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if s, err := c.Servers(ctx); err == nil {
				servers, read = s, time.Now()
			}
		}
		return servers
	}
	reg.Gauge("fleet_control_servers", "Servers, by whether a relay has them.", []string{"state"}, func(emit metrics.Emit) {
		states := map[string]int{"connected": 0, "not_connected": 0, "retiring": 0}
		for _, s := range fleet() {
			switch {
			case s.Retiring:
				states["retiring"]++
			case s.Status.RelayID != "":
				states["connected"]++
			default:
				states["not_connected"]++
			}
		}
		for state, n := range states {
			emit(float64(n), state)
		}
	})
	reg.Gauge("fleet_control_instances", "Instances, by deployment and rotation.", []string{"deployment", "rotation"},
		func(emit metrics.Emit) {
			type key struct{ deployment, rotation string }
			count := map[key]int{}
			for _, s := range fleet() {
				for _, in := range s.Instances {
					count[key{in.DeploymentID, in.Rotation}]++
				}
			}
			for k, n := range count {
				emit(float64(n), k.deployment, k.rotation)
			}
		})
	reg.Gauge("fleet_control_sessions", "Sessions relays report on connected servers, by deployment.", []string{"deployment"},
		func(emit metrics.Emit) {
			sessions := map[string]int{}
			for _, s := range fleet() {
				for _, in := range s.Instances {
					sessions[in.DeploymentID] += s.Status.Instances[in.DeploymentID]
				}
			}
			for deployment, n := range sessions {
				emit(float64(n), deployment)
			}
		})
	reg.Gauge("fleet_control_agents", "Servers' agents, by how far each is from the image fleet control wants.", []string{"state"},
		func(emit metrics.Emit) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			agents, err := c.Agents(ctx, wanted)
			if err != nil {
				return
			}
			states := map[string]int{}
			for _, a := range agents {
				states[a.State]++
			}
			for state, n := range states {
				emit(float64(n), state)
			}
		})
	reg.Gauge("fleet_control_revision", "The revision of fleet control's state, raised by every change relays serve.", nil,
		func(emit metrics.Emit) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if n, err := c.Revision(ctx); err == nil {
				emit(float64(n))
			}
		})
}
