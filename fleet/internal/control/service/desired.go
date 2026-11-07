package service

import (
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
func (c *Control) signDesiredStates(view *types.RelayView) error {
	deployments := make(map[string]types.Deployment, len(view.Deployments))
	for _, d := range view.Deployments {
		deployments[d.ID] = d
	}
	now := c.Now()
	for i, s := range view.Servers {
		var spec desired.Spec
		for _, id := range s.Deployments {
			spec.Apps = append(spec.Apps, app(deployments[id]))
		}
		file, err := desired.Generate(spec)
		if err != nil {
			return fmt.Errorf("server %s's desired state: %w", s.ID, err)
		}
		view.Servers[i].DesiredState = desired.Sign(c.Key, s.ID, now, file)
	}
	return nil
}

// app is how a deployment runs on a server. Its cache volume is named after
// it, so a new image does not download the model files again.
func app(d types.Deployment) desired.App {
	a := desired.App{Deployment: d.ID, CacheID: d.ID, Image: d.Image, Command: d.Command, Port: d.Port,
		ShmSize: d.ShmSize, CachePath: d.CachePath}
	if len(d.Env) > 0 {
		a.Env = make(map[string]string, len(d.Env))
		for _, e := range d.Env {
			a.Env[e.Name] = e.Value
		}
	}
	switch d.GPUs {
	case "none":
		a.NoGPU = true
	case "all", "":
	default:
		a.GPUs, _ = strconv.Atoi(d.GPUs) // the contract allows only a number here
	}
	return a
}
