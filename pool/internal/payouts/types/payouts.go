// Package types holds the pool's payouts: what each closed week's batch
// pays members, line by line, and the operator's approval of it.
package types

import (
	"math/big"
	"time"
)

// Payout statuses.
const (
	Waiting  = "waiting"  // made from a closed week's batch, waiting for the operator's approval
	Approved = "approved" // approved: its lines are fixed
	Empty    = "empty"    // the week's batch paid no member
)

// Line states.
const (
	Included = "included" // paid with the payout
	Excluded = "excluded" // not paid; what it would have paid stays with the operator
)

// Payout is what a closed week's batch pays members.
type Payout struct {
	WindowStart time.Time // the Monday the week starts, 00:00 UTC
	Status      string
	PayableWei  string // what the batch pays every owner, the operator's own line included
	CreatedAt   time.Time
	ApprovedAt  time.Time // zero until approved
	ApprovedBy  string
	Lines       []Line // by owner
}

// Line is one owner's payment in a payout.
type Line struct {
	OwnerID       string
	MemberID      string // empty when no member has the owner's reference
	DisplayName   string
	Address       string // where it is paid: the address the member signs in with
	AmountWei     string
	State         string // Included or Excluded
	Reason        string // why it is excluded, or that the operator included it
	SetByOperator bool   // the operator chose State; approval keeps it
}

// PayingWei is what the payout's included lines add up to.
func (p Payout) PayingWei() string {
	sum := new(big.Int)
	for _, l := range p.Lines {
		if l.State == Included {
			n, _ := new(big.Int).SetString(l.AmountWei, 10)
			sum.Add(sum, n)
		}
	}
	return sum.String()
}

// Refusal is a request the pool refuses, with a reason a person can act on.
type Refusal struct{ Reason string }

func (r Refusal) Error() string { return r.Reason }

// Conflict is a request the payout's state refuses, such as changing a line
// once it is approved.
type Conflict struct{ Reason string }

func (c Conflict) Error() string { return c.Reason }

// NotFound is a request for a payout, or a line, the pool does not have.
type NotFound struct{ Reason string }

func (n NotFound) Error() string { return n.Reason }
