package service

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"strconv"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// PublicKey is the half of the signing key agents are installed with.
func (c *Control) PublicKey() ed25519.PublicKey { return c.Key.Public().(ed25519.PublicKey) }

// signDesiredStates signs, for each server in view, the Compose file of the
// deployments assigned to it, in rotation or not: an instance out of
// rotation still runs, so that it can be tested.
func (c *Control) signDesiredStates(ctx context.Context, view *types.RelayView) error {
	deployments := make(map[string]types.Deployment, len(view.Deployments))
	for _, d := range view.Deployments {
		deployments[d.ID] = d
	}
	moves, err := c.store.AgentMoves(ctx)
	if err != nil {
		return err
	}
	now := c.Now()
	for i, s := range view.Servers {
		spec := desired.Spec{NodeAddress: c.NodeAddress}
		// A server found idle is told the image its agent is to run.
		if m, ok := moves[s.ID]; ok && m.Offered && m.GaveUpAt.IsZero() {
			spec.AgentImage = m.Image
		}
		for _, id := range s.Deployments {
			a, err := app(deployments[id], s.Deployed[id])
			if err != nil {
				return fmt.Errorf("server %s's spec of %s: %w", s.ID, id, err)
			}
			spec.Apps = append(spec.Apps, a)
		}
		file, err := desired.Generate(spec)
		if err != nil {
			return fmt.Errorf("server %s's desired state: %w", s.ID, err)
		}
		view.Servers[i].DesiredState = desired.Sign(c.Key, s.ID, now, file)
	}
	return nil
}

// app is how a deployment runs on a server: by the spec the server was last
// given (deployed, a Spec's Key), or the deployment's current one if it was
// given none. Its cache volume is named after the deployment, so a new image
// does not download the model files again.
func app(d types.Deployment, deployed string) (desired.App, error) {
	spec := d.Spec()
	if deployed != "" {
		var err error
		if spec, err = types.ParseSpec(deployed); err != nil {
			return desired.App{}, err
		}
	}
	a := desired.App{Deployment: d.ID, CacheID: d.ID, Image: spec.Image, Command: spec.Command, Port: spec.Port,
		ShmSize: spec.ShmSize, CachePath: spec.CachePath}
	if len(spec.Env) > 0 {
		a.Env = make(map[string]string, len(spec.Env))
		for _, e := range spec.Env {
			a.Env[e.Name] = e.Value
		}
	}
	switch spec.GPUs {
	case "none":
		a.NoGPU = true
	case "all", "":
	default:
		a.GPUs, _ = strconv.Atoi(spec.GPUs) // the contract allows only a number here
	}
	return a, nil
}
