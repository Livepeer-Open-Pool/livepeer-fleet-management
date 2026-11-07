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
