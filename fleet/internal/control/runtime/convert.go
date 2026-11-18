package runtime

import (
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// The Control API's shapes and fleet control's values meet here, and nowhere
// else.

func toDeployment(d types.Deployment) contracts.Deployment {
	out := contracts.Deployment{ID: d.ID, Capability: d.Capability, Image: d.Image, Command: append([]string{}, d.Command...),
		Env: make([]contracts.EnvVar, 0, len(d.Env)), Port: int64(d.Port), GPUs: d.GPUs, ShmSize: d.ShmSize, CachePath: d.CachePath,
		Mode: d.Mode, Capacity: int64(d.Capacity), PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath,
		Envelope: d.Envelope}
	for _, e := range d.Env {
		out.Env = append(out.Env, contracts.EnvVar{Name: e.Name, Value: e.Value})
	}
	return out
}

func fromDeployment(d contracts.Deployment) types.Deployment {
	out := types.Deployment{ID: d.ID, Capability: d.Capability, Image: d.Image, Command: d.Command, Port: int(d.Port),
		GPUs: d.GPUs, ShmSize: d.ShmSize, CachePath: d.CachePath, Mode: d.Mode, Capacity: int(d.Capacity),
		PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath, Envelope: d.Envelope}
	for _, e := range d.Env {
		out.Env = append(out.Env, types.EnvVar{Name: e.Name, Value: e.Value})
	}
	return out
}

func toServer(s types.Server) contracts.Server {
	out := contracts.Server{ID: s.ID, OwnerID: s.OwnerID, Deployments: s.Deployments, Instances: make([]contracts.Instance, 0, len(s.Instances)),
		Retiring: s.Retiring, RelayID: s.Status.RelayID, Sessions: int64(s.Status.Sessions),
		CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339Nano)}
	for _, in := range s.Instances {
		out.Instances = append(out.Instances, toInstance(in))
	}
	return out
}

func toInstance(in types.Instance) contracts.Instance {
	return contracts.Instance{DeploymentID: in.DeploymentID, Rotation: in.Rotation, Hold: in.Hold, Reason: in.Reason,
		Failures: int64(in.Failures), Passes: int64(in.Passes), Moving: in.Moving(), Leaving: in.Leaving(), Capacity: int64(in.Capacity)}
}

func toRollouts(rollouts []types.Rollout) contracts.RolloutList {
	out := contracts.RolloutList{Rollouts: make([]contracts.Rollout, 0, len(rollouts))}
	for _, r := range rollouts {
		instances := make([]contracts.RolloutInstance, 0, len(r.Instances))
		for _, in := range r.Instances {
			instances = append(instances, contracts.RolloutInstance{ServerID: in.ServerID, State: in.State, Rotation: in.Rotation,
				Sessions: int64(in.Sessions), MovingMs: in.MovingFor.Milliseconds()})
		}
		out.Rollouts = append(out.Rollouts, contracts.Rollout{DeploymentID: r.DeploymentID, Instances: instances})
	}
	return out
}

func toTestResults(results []types.TestResult) contracts.TestResultList {
	out := contracts.TestResultList{Results: make([]contracts.TestResult, 0, len(results))}
	for _, r := range results {
		out.Results = append(out.Results, contracts.TestResult{ID: r.ID, ServerID: r.ServerID, DeploymentID: r.DeploymentID,
			At: r.At.UTC().Format(time.RFC3339Nano), OK: r.OK, LatencyMs: r.LatencyMs, Detail: r.Detail})
	}
	return out
}

// fromTestResults reads a relay's report. The contract has checked each
// time already.
func fromTestResults(list contracts.TestResultList) []types.TestResult {
	out := make([]types.TestResult, 0, len(list.Results))
	for _, r := range list.Results {
		at, _ := time.Parse(time.RFC3339Nano, r.At)
		out = append(out, types.TestResult{ID: r.ID, ServerID: r.ServerID, DeploymentID: r.DeploymentID, At: at,
			OK: r.OK, LatencyMs: r.LatencyMs, Detail: r.Detail})
	}
	return out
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
			Capacity: int64(d.Capacity), PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, EventsPath: d.EventsPath, Envelope: d.Envelope})
	}
	for _, s := range view.Servers {
		d := s.DesiredState
		capacities := make([]contracts.RelayCapacity, 0, len(s.Deployments))
		for _, deployment := range s.Deployments { // in order, one for each
			capacities = append(capacities, contracts.RelayCapacity{DeploymentID: deployment, Capacity: int64(s.Capacities[deployment])})
		}
		out.Servers = append(out.Servers, contracts.RelayServer{ID: s.ID, OwnerID: s.OwnerID, CredentialSHA256: s.CredentialSHA256,
			Deployments: s.Deployments, InRotation: s.InRotation, Capacities: capacities, DesiredState: contracts.DesiredState{ServerID: d.ServerID,
				IssuedAt: d.IssuedAt, Generation: d.Generation, Compose: d.Compose, Signature: d.Signature}})
	}
	return out
}

func fromUsage(r contracts.UsageRecord) types.UsageRecord {
	return types.UsageRecord{RecordID: r.RecordID, Kind: r.Kind, RelayID: r.RelayID, ServerID: r.ServerID,
		DeploymentID: r.DeploymentID, OwnerID: r.OwnerID, SessionID: r.SessionID, StartedAt: r.StartedAt, EndedAt: r.EndedAt,
		DurationMs: r.DurationMs, Requests: r.Requests, PriceUSD: r.PriceUSD, PriceUnit: r.PriceUnit, ValueUSD: r.ValueUSD}
}

func toUsage(r types.UsageRecord) contracts.UsageRecord {
	return contracts.UsageRecord{RecordID: r.RecordID, Kind: r.Kind, RelayID: r.RelayID, ServerID: r.ServerID,
		DeploymentID: r.DeploymentID, OwnerID: r.OwnerID, SessionID: r.SessionID, StartedAt: r.StartedAt, EndedAt: r.EndedAt,
		DurationMs: r.DurationMs, Requests: r.Requests, PriceUSD: r.PriceUSD, PriceUnit: r.PriceUnit, ValueUSD: r.ValueUSD}
}
