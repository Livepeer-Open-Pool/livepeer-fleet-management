package runtime

import (
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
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
		out.Tests = append(out.Tests, contracts.RelayTest{DeploymentID: t.DeploymentID, Test: toTest(t.Test)})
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

func toTest(t apptest.Test) contracts.DeploymentTest {
	out := contracts.DeploymentTest{Method: t.Method, Path: t.Path, Headers: make([]contracts.TestHeader, 0, len(t.Headers)),
		BodyKind: t.BodyKind, Body: t.Body, ExpectStatus: int64(t.ExpectStatus), ExpectContentType: t.ExpectContentType,
		ExpectContains: append([]string{}, t.ExpectContains...), ExpectJSON: make([]contracts.ValueCheck, 0, len(t.ExpectJSON)),
		ExpectMinBytes: t.ExpectMinBytes, TimeoutMs: int64(t.TimeoutMs),
		ExpectStream: contracts.StreamCheck{MinEvents: int64(t.ExpectStream.MinEvents), LastContains: t.ExpectStream.LastContains}}
	for _, h := range t.Headers {
		out.Headers = append(out.Headers, contracts.TestHeader{Name: h.Name, Value: h.Value})
	}
	for _, c := range t.ExpectJSON {
		out.ExpectJSON = append(out.ExpectJSON, contracts.ValueCheck{Path: c.Path, Is: c.Is, Value: c.Value})
	}
	return out
}

func fromTest(t contracts.DeploymentTest) apptest.Test {
	out := apptest.Test{Method: t.Method, Path: t.Path, BodyKind: t.BodyKind, Body: t.Body, ExpectStatus: int(t.ExpectStatus),
		ExpectContentType: t.ExpectContentType, ExpectContains: t.ExpectContains, ExpectMinBytes: t.ExpectMinBytes,
		TimeoutMs:    int(t.TimeoutMs),
		ExpectStream: apptest.StreamCheck{MinEvents: int(t.ExpectStream.MinEvents), LastContains: t.ExpectStream.LastContains}}
	for _, h := range t.Headers {
		out.Headers = append(out.Headers, apptest.Header{Name: h.Name, Value: h.Value})
	}
	for _, c := range t.ExpectJSON {
		out.ExpectJSON = append(out.ExpectJSON, apptest.ValueCheck{Path: c.Path, Is: c.Is, Value: c.Value})
	}
	return out
}
