package service_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

var rules = service.Rules{FailuresToSuspend: 3, PassesToReinstate: 3}

// run applies results in order, true for a pass, and returns the instance
// after each.
func run(from types.Instance, results ...bool) []types.Instance {
	var out []types.Instance
	for _, ok := range results {
		detail := ""
		if !ok {
			detail = "answered 500, expected 200: CUDA out of memory"
		}
		from = rules.After(from, ok, detail)
		out = append(out, from)
	}
	return out
}

// Ported from the fork's TestPassingItsTestTakesARunnerOffProbation.
func TestPassingItsTestTakesAnInstanceOffProbation(t *testing.T) {
	steps := run(types.Instance{Rotation: types.Probation}, false, false, false, false, true)
	for i, s := range steps[:4] {
		if s.Rotation != types.Probation || s.Failures != i+1 {
			t.Fatalf("a failure on probation keeps it there, counted: step %d is %+v", i, s)
		}
	}
	if got := steps[4]; got.Rotation != types.InRotation || got.Reason != "passed its test" || got.Failures != 0 || got.Passes != 1 {
		t.Fatalf("a pass puts it in rotation: %+v", got)
	}
}

// Ported from the fork's TestRepeatedFailuresSuspendAndPassesReinstate.
func TestRepeatedFailuresTakeAnInstanceOutAndPassesBringItBack(t *testing.T) {
	steps := run(types.Instance{Rotation: types.InRotation}, false, false, true, false, false, false, true, true, false, true, true, true)
	want := []string{"in", "in", "in", "in", "in", "out", "out", "out", "out", "out", "out", "in"}
	for i, s := range steps {
		if s.Rotation != want[i] {
			t.Fatalf("step %d: want %s, got %+v", i, want[i], s)
		}
	}
	if out := steps[5]; out.Reason != "failed 3 tests in a row: answered 500, expected 200: CUDA out of memory" || out.Passes != 0 {
		t.Fatalf("the third failure in a row takes it out, saying why: %+v", out)
	}
	if back := steps[11]; back.Reason != "passed 3 tests in a row" || back.Failures != 0 {
		t.Fatalf("the third pass in a row brings it back: %+v", back)
	}
}

func TestAHeldInstanceIsTestedButNotMoved(t *testing.T) {
	for _, held := range []types.Instance{
		{Rotation: types.Probation, Hold: true, Reason: "held by the operator"},
		{Rotation: types.InRotation, Hold: true, Reason: "held by the operator"},
		{Rotation: types.OutOfIt, Hold: true, Reason: "held by the operator"},
	} {
		steps := run(held, true, true, true, false, false, false)
		last := steps[len(steps)-1]
		if last.Rotation != held.Rotation || last.Reason != held.Reason || !last.Hold || last.Failures != 3 {
			t.Fatalf("held %s: want it unmoved, with its results counted, got %+v", held.Rotation, last)
		}
	}
}
