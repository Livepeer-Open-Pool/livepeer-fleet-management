package service

import (
	"fmt"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// Rules decide an instance's rotation from its test results, for every
// server, a pool member's included: the go-livepeer pool's rules, ported. An
// operator, or the pool's bans, override them by holding an instance.
type Rules struct {
	FailuresToSuspend int // failures in a row that take an instance out of rotation
	PassesToReinstate int // passes in a row that bring it back
}

// After is the instance once a test result is counted: ok, or failed with
// detail saying why. A pass ends probation; enough failures in a row take an
// instance in rotation out, and enough passes in a row bring it back. A
// failure on probation keeps the instance there. A held instance's results
// are counted and move nothing.
func (r Rules) After(in types.Instance, ok bool, detail string) types.Instance {
	if ok {
		in.Failures, in.Passes = 0, in.Passes+1
	} else {
		in.Failures, in.Passes = in.Failures+1, 0
	}
	if in.Hold {
		return in
	}
	switch {
	case ok && in.Rotation == types.Probation:
		in.Rotation, in.Reason = types.InRotation, "passed its test"
	case ok && in.Rotation == types.OutOfIt && in.Passes >= r.PassesToReinstate:
		in.Rotation, in.Reason = types.InRotation, fmt.Sprintf("passed %d tests in a row", in.Passes)
	case !ok && in.Rotation == types.InRotation && in.Failures >= r.FailuresToSuspend:
		in.Rotation, in.Reason = types.OutOfIt, fmt.Sprintf("failed %d tests in a row: %s", in.Failures, detail)
	}
	return in
}
