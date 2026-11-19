package service_test

import (
	"slices"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

var t0 = time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)

// on is an instance of gpu-<n> running spec "v1", in rotation, connected to
// a relay that reported it at revision 10 with sessions.
func on(n string, sessions int) service.Rolling {
	return service.Rolling{ServerID: "gpu-" + n, Deployed: "v1", Rotation: types.InRotation,
		Connected: true, Sessions: sessions, StatusRevision: 10}
}

func steps(plan []service.Step) []string {
	var out []string
	for _, s := range plan {
		out = append(out, s.Action+" "+s.ServerID)
	}
	slices.Sort(out)
	return out
}

// Ported from the fork's TestNewVersionReachesMachinesAFewAtATime.
func TestANewSpecReachesInstancesAFewAtATimeIdleFirst(t *testing.T) {
	five := []service.Rolling{on("1", 1), on("2", 1), on("3", 1), on("4", 1), on("5", 0)}
	// A quarter of five, rounded up, is two: the idle one first, then by server.
	if got := steps(service.Plan("v2", five, t0)); !slices.Equal(got, []string{"hold gpu-1", "hold gpu-5"}) {
		t.Fatalf("got %v", got)
	}
}

func TestAMovingInstanceIsGivenTheNewSpecOnceItsSessionsAreDone(t *testing.T) {
	moving := on("1", 1)
	moving.Rotation, moving.Hold, moving.UpgradingSince, moving.UpgradeRevision = types.OutOfIt, true, t0, 11
	others := []service.Rolling{on("2", 1), on("3", 1), on("4", 1)}

	stale := moving
	stale.Sessions, stale.StatusRevision = 0, 10 // a report from before it was held out
	if got := steps(service.Plan("v2", append([]service.Rolling{stale}, others...), t0)); len(got) != 0 {
		t.Fatalf("a relay that had not heard of the move is not believed: %v", got)
	}
	busy := moving
	busy.StatusRevision = 11
	if got := steps(service.Plan("v2", append([]service.Rolling{busy}, others...), t0)); len(got) != 0 {
		t.Fatalf("it still has a session: %v", got)
	}
	drained := busy
	drained.Sessions = 0
	if got := steps(service.Plan("v2", append([]service.Rolling{drained}, others...), t0)); !slices.Equal(got, []string{"deploy gpu-1"}) {
		t.Fatalf("its sessions done, it gets the new spec: %v", got)
	}
}

func TestAMovedInstanceIsDoneWhenItsTestPutsItBackOrItTakesTooLong(t *testing.T) {
	moved := on("1", 0)
	moved.Deployed, moved.Rotation, moved.UpgradingSince = "v2", types.Probation, t0
	if got := steps(service.Plan("v2", []service.Rolling{moved, on("2", 0)}, t0.Add(time.Minute))); len(got) != 0 {
		t.Fatalf("on probation, still moving, and the next waits: %v", got)
	}
	back := moved
	back.Rotation = types.InRotation
	if got := steps(service.Plan("v2", []service.Rolling{back, on("2", 0)}, t0.Add(time.Minute))); !slices.Equal(got, []string{"done gpu-1", "hold gpu-2"}) {
		t.Fatalf("back in rotation, it is done, and the next goes: %v", got)
	}
	late := t0.Add(15 * time.Minute)
	if got := steps(service.Plan("v2", []service.Rolling{moved, on("2", 0), on("3", 0)}, late)); !slices.Equal(got, []string{"done gpu-1", "hold gpu-2"}) {
		t.Fatalf("after 15 minutes the rollout moves on: %v", got)
	}
	// The fork moved on whatever was left. Here the last instance serving
	// stays, so a spec that fails its test does not take the deployment down.
	if got := steps(service.Plan("v2", []service.Rolling{moved, on("2", 0)}, late)); !slices.Equal(got, []string{"done gpu-1"}) {
		t.Fatalf("after 15 minutes it is done with gpu-1, and gpu-2, which alone serves, stays: %v", got)
	}
}

// Ported from the fork's TestMachineWithNothingRunningIsToldAtOnce.
func TestAnInstanceNothingServesIsGivenTheNewSpecAtOnce(t *testing.T) {
	gone := on("1", 0)
	gone.Connected = false
	fresh := on("2", 0)
	fresh.Deployed = ""
	if got := steps(service.Plan("v2", []service.Rolling{gone, fresh, on("3", 1)}, t0)); !slices.Equal(got, []string{"deploy gpu-1", "deploy gpu-2", "hold gpu-3"}) {
		t.Fatalf("got %v", got)
	}
}

// Ported from the fork's TestRunnerOnHoldIsNotMoved.
func TestAnInstanceTheOperatorHoldsIsNotMoved(t *testing.T) {
	held := on("1", 0)
	held.Hold = true
	if got := steps(service.Plan("v2", []service.Rolling{held}, t0)); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestNothingMovesWhenEveryInstanceRunsTheSpec(t *testing.T) {
	current := on("1", 0)
	current.Deployed = "v2"
	if got := steps(service.Plan("v2", []service.Rolling{current}, t0)); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// What a rollout says of each instance, to whoever watches it.
func TestARolloutSaysWhereEachInstanceIs(t *testing.T) {
	waiting := on("1", 1)
	held := on("2", 0)
	held.Hold = true
	draining := on("3", 2)
	draining.Rotation, draining.Hold, draining.UpgradingSince, draining.UpgradeRevision = types.OutOfIt, true, t0, 11
	testing := draining
	testing.ServerID, testing.Deployed, testing.Rotation, testing.Hold = "gpu-4", "v2", types.Probation, false
	done := on("5", 0)
	done.Deployed = "v2"
	leftBehind := done
	leftBehind.ServerID, leftBehind.Rotation = "gpu-6", types.OutOfIt
	never := on("7", 0)
	never.Deployed, never.Hold = "", true // given the spec at the next pass, held or not
	gone := on("8", 0)
	gone.Connected, gone.Hold = false, true

	for _, c := range []struct {
		in   service.Rolling
		want string
	}{
		{waiting, types.RolloutWaiting}, {held, types.RolloutHeld}, {draining, types.RolloutDraining},
		{testing, types.RolloutTesting}, {done, types.RolloutDone}, {leftBehind, types.RolloutNotInRotation},
		{never, types.RolloutWaiting}, {gone, types.RolloutWaiting},
	} {
		if got := c.in.State("v2"); got != c.want {
			t.Errorf("%s: got %s, want %s", c.in.ServerID, got, c.want)
		}
	}
}
