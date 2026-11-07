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
	Approved = "approved" // approved: its lines are fixed, and its included lines being paid
	Paid     = "paid"     // every included line paid
	Empty    = "empty"    // the week's batch paid no member
)

// Payment states of a line.
const (
	NoPayment = "none"    // not approved, or excluded
	ToPay     = "to_pay"  // approved and included, nothing signed yet
	Sending   = "sending" // a transaction is stored, and may be on chain
	Failed    = "failed"  // never paid by what was signed, and safe to pay again
	// A paid payment's state is Paid.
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
	PaidAt      time.Time // zero until every included line is paid
	Problem     string    // what holds its payments up
	Lines       []Line    // by owner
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
	Payment       string // NoPayment, ToPay, Sending, Paid or Failed
	TxHash        string // the transaction that paid it, or the latest sent for it
	Problem       string // why it failed, or what it waits for
}

// Payment is an included line of an approved payout, as the payout wallet
// sends it.
type Payment struct {
	WindowStart time.Time
	OwnerID     string
	Address     string
	AmountWei   string
	State       string // ToPay, Sending, Paid or Failed
	Nonce       uint64 // the wallet's nonce its transactions use, once signed
	Txs         []Tx   // every transaction signed for it, oldest first; at most one can be mined
	Problem     string
}

// Tx is a transaction signed for a payment, stored before it is broadcast.
type Tx struct {
	Hash        string // 0x and 64 hex digits
	Raw         []byte // the signed transaction, as sent
	GasPriceWei string
	SignedAt    time.Time
}

// Wallet is the payout wallet as the operator sees it.
type Wallet struct {
	Configured bool
	Address    string
	ChainID    int64
	BalanceWei string // empty when the chain did not answer
	OwedWei    string // what approved payouts still have to pay
	Problem    string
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

// Week is one week of a member's earnings.
type Week struct {
	WindowStart time.Time
	ClosedAt    time.Time // zero while the week is open
	UsageUSD    string    // what their servers served
	PaymentWei  string    // what the week's batch pays them; empty while open
	Line        string    // their payout line's state: NoPayment until the payout is made, then Included or Excluded
	Reason      string
	Payment     string // their payment's state
	TxHash      string // the transaction that paid them
}
