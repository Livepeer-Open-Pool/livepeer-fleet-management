package runtime_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// The operator reads where a rollout has each instance: every deployment is
// listed, with the instances not leaving their servers.
func TestTheOperatorReadsHowFarEachRolloutHasGot(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	var list contracts.RolloutList
	if status, body := a.call("GET", "/v1/rollouts", "", &list); status != 200 {
		t.Fatalf("GET /v1/rollouts: %d %s", status, body)
	}
	want := contracts.RolloutList{Rollouts: []contracts.Rollout{
		// A new instance is given its deployment's spec with its server, and
		// is on probation until its test passes.
		{DeploymentID: "chat", Instances: []contracts.RolloutInstance{{ServerID: "gpu-1", State: "not_in_rotation", Rotation: "probation"}}},
		{DeploymentID: "embed", Instances: []contracts.RolloutInstance{}},
	}}
	if !reflect.DeepEqual(list, want) {
		t.Fatalf("a new server: %+v", list)
	}

	// The spec changes: the instance waits for the rollout's next pass, which
	// gives a server no relay has it at once.
	a.call("PUT", "/v1/deployments/chat", strings.Replace(deployment("chat", "0.002"), `"port":8000`, `"port":8001`, 1), nil)
	a.call("GET", "/v1/rollouts", "", &list)
	if in := list.Rollouts[0].Instances[0]; in.State != "waiting" {
		t.Fatalf("the spec changed: %+v", in)
	}
	if _, err := a.control.RunRollouts(context.Background()); err != nil {
		t.Fatal(err)
	}
	a.call("GET", "/v1/rollouts", "", &list)
	if in := list.Rollouts[0].Instances[0]; in.State != "not_in_rotation" || in.MovingMs != 0 {
		t.Fatalf("given the new spec: %+v", in)
	}

	if status, _ := a.callAs(relayToken, "GET", "/v1/rollouts", "", nil); status != 401 {
		t.Fatalf("a relay's token reads no rollouts: %d", status)
	}
}
