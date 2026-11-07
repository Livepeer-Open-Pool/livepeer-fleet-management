// Package types holds the pool's settings: those that change what it pays,
// which the operator changes through the API.
package types

import (
	ledger "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

// Settings are the settings in force.
type Settings struct {
	Commission          string // the operator's share of each window's pot, a fraction such as 0.15
	BatchesNeedApproval bool   // whether the operator approves each batch before it is paid
}

// Check says, as a Refusal, why the pool cannot take s.
func Check(s Settings) error {
	if err := ledger.CheckCommission(s.Commission); err != nil {
		return Refusal{Reason: "the commission must be a fraction less than 1, such as 0.15: " + err.Error()}
	}
	return nil
}

// Refusal is a request the pool refuses, with a reason a person can act on.
type Refusal struct{ Reason string }

func (r Refusal) Error() string { return r.Reason }
