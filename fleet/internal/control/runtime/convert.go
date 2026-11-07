package runtime

import (
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// The Control API's shapes and fleet control's values meet here, and nowhere
// else.

func toDeployment(d types.Deployment) contracts.Deployment {
	return contracts.Deployment{ID: d.ID, Capability: d.Capability, Image: d.Image, Port: int64(d.Port), Mode: d.Mode,
		Capacity: int64(d.Capacity), PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath}
}

func fromDeployment(d contracts.Deployment) types.Deployment {
	return types.Deployment{ID: d.ID, Capability: d.Capability, Image: d.Image, Port: int(d.Port), Mode: d.Mode,
		Capacity: int(d.Capacity), PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath}
}

func toServer(s types.Server) contracts.Server {
	return contracts.Server{ID: s.ID, Deployments: s.Deployments, Rotation: s.Rotation,
		CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339Nano)}
}

func toRelayConfig(view types.RelayView) contracts.RelayConfig {
	out := contracts.RelayConfig{Revision: view.Revision,
		Deployments: make([]contracts.RelayDeployment, 0, len(view.Deployments)),
		Tests:       make([]contracts.RelayTest, 0, len(view.Tests)),
		Servers:     make([]contracts.RelayServer, 0, len(view.Servers))}
	for _, t := range view.Tests {
		out.Tests = append(out.Tests, contracts.RelayTest{DeploymentID: t.DeploymentID, Test: t.Test.Contract()})
	}
	for _, d := range view.Deployments {
		out.Deployments = append(out.Deployments, contracts.RelayDeployment{ID: d.ID, Capability: d.Capability, Mode: d.Mode,
			Capacity: int64(d.Capacity), PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath})
	}
	for _, s := range view.Servers {
		out.Servers = append(out.Servers, contracts.RelayServer{ID: s.ID, CredentialSHA256: s.CredentialSHA256, Deployments: s.Deployments})
	}
	return out
}
