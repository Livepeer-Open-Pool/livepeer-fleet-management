package types

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
)

// OperatorOwner owns the operator's own servers. Their usage counts in the
// weights, and the operator keeps their share.
const OperatorOwner = "operator"

var (
	weiPattern     = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	decimalPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]{1,18})?$`)
	atto           = new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil) // 10^18
)

// OwnerUsage is what one owner's servers served in a window, in US dollars.
type OwnerUsage struct {
	OwnerID  string
	ValueUSD string // exact, at most 18 decimal places
}

// Line is one owner's part of a batch.
type Line struct {
	OwnerID    string
	UsageUSD   string
	PaymentWei string
	// Paid says whether the batch pays this line; the operator's own line is
	// kept, not paid.
	Paid bool
}

// Batch is what a closed window pays: every amount in wei is an exact
// integer, every value in US dollars an exact decimal.
type Batch struct {
	PotWei        string // the window's redemptions and the pot carried in
	CarriedInWei  string
	Commission    string // the operator's commission, a fraction such as 0.15
	CommissionWei string // pot − payable
	PayableWei    string // pot × (1 − commission), rounded down
	UsageUSD      string // every owner's usage value together
	RemainderWei  string // payable − every line's payment: what rounding left
	CarriedOutWei string // the pot, when there was no usage to share it by
	Lines         []Line // by owner
}

// ErrNotClosed is the answer for the batch of a window that has not closed.
// It is a type, not the store's alone, so that other parts of the pool can
// tell it apart.
var ErrNotClosed = errors.New("the window has not closed")

// Settle applies the rule (docs/design-docs/settlement.md) to a window: its
// pot is the redemptions booked in it plus any pot carried in; the payable is
// the pot times one minus the commission; each owner's payment is the payable
// times its usage value over every owner's, the operator's own included.
// Every amount rounds down to the wei. With no usage, the pot carries over.
func Settle(redeemedWei, carriedInWei, commission string, usage []OwnerUsage) (Batch, error) {
	redeemed, err := wei("the pot", redeemedWei)
	if err != nil {
		return Batch{}, err
	}
	carried, err := wei("the pot carried in", carriedInWei)
	if err != nil {
		return Batch{}, err
	}
	if err := CheckCommission(commission); err != nil {
		return Batch{}, err
	}
	c, _ := decimal("the commission", commission)
	owners, byOwner, total, err := tally(usage)
	if err != nil {
		return Batch{}, err
	}

	pot := new(big.Int).Add(redeemed, carried)
	b := Batch{PotWei: pot.String(), CarriedInWei: carried.String(), Commission: commission, CommissionWei: "0", PayableWei: "0",
		UsageUSD: usd(total), RemainderWei: "0", CarriedOutWei: "0"}
	if total.Sign() == 0 {
		b.CarriedOutWei = pot.String()
		return b, nil
	}
	payable := new(big.Int).Mul(pot, new(big.Int).Sub(atto, c))
	payable.Quo(payable, atto)
	b.PayableWei = payable.String()
	b.CommissionWei = new(big.Int).Sub(pot, payable).String()
	left := new(big.Int).Set(payable)
	for _, o := range owners {
		pay := new(big.Int).Mul(payable, byOwner[o])
		pay.Quo(pay, total)
		left.Sub(left, pay)
		b.Lines = append(b.Lines, Line{OwnerID: o, UsageUSD: usd(byOwner[o]), PaymentWei: pay.String(), Paid: o != OperatorOwner})
	}
	b.RemainderWei = left.String()
	return b, nil
}

// Tally adds each owner's usage up exactly: one entry per owner, in owner
// order, and every owner's together.
func Tally(usage []OwnerUsage) ([]OwnerUsage, string, error) {
	owners, byOwner, total, err := tally(usage)
	if err != nil {
		return nil, "", err
	}
	out := make([]OwnerUsage, 0, len(owners))
	for _, o := range owners {
		out = append(out, OwnerUsage{OwnerID: o, ValueUSD: usd(byOwner[o])})
	}
	return out, usd(total), nil
}

// TotalWei adds redemptions' face values up exactly.
func TotalWei(rs []Redemption) (string, error) {
	total := new(big.Int)
	for _, r := range rs {
		v, err := wei("the face value of "+r.TicketID, r.FaceValueWei)
		if err != nil {
			return "", err
		}
		total.Add(total, v)
	}
	return total.String(), nil
}

// tally reads each value, in integer 10^-18 dollars, and adds them up by
// owner; it answers the owners in order, their sums and the total.
func tally(usage []OwnerUsage) ([]string, map[string]*big.Int, *big.Int, error) {
	byOwner := map[string]*big.Int{}
	for _, u := range usage {
		v, err := decimal("the usage of "+u.OwnerID, u.ValueUSD)
		if err != nil {
			return nil, nil, nil, err
		}
		if byOwner[u.OwnerID] == nil {
			byOwner[u.OwnerID] = new(big.Int)
		}
		byOwner[u.OwnerID].Add(byOwner[u.OwnerID], v)
	}
	owners := make([]string, 0, len(byOwner))
	total := new(big.Int)
	for o, v := range byOwner {
		owners = append(owners, o)
		total.Add(total, v)
	}
	sort.Strings(owners)
	return owners, byOwner, total, nil
}

// CheckCommission says why commission is not a fraction from 0 up to, but not
// including, 1, with at most 18 decimal places, or nil.
func CheckCommission(commission string) error {
	c, err := decimal("the commission", commission)
	if err != nil {
		return err
	}
	if c.Cmp(atto) >= 0 {
		return fmt.Errorf("the commission %s must be less than 1", commission)
	}
	return nil
}

func wei(what, s string) (*big.Int, error) {
	if !weiPattern.MatchString(s) {
		return nil, fmt.Errorf("%s %q is not a whole number of wei", what, s)
	}
	n, _ := new(big.Int).SetString(s, 10)
	return n, nil
}

// decimal reads an exact decimal of at most 18 places, as integer 10^-18 units.
func decimal(what, s string) (*big.Int, error) {
	if !decimalPattern.MatchString(s) {
		return nil, fmt.Errorf("%s %q is not a decimal of at most 18 places", what, s)
	}
	whole, frac, _ := strings.Cut(s, ".")
	n, _ := new(big.Int).SetString(whole+frac+strings.Repeat("0", 18-len(frac)), 10)
	return n, nil
}

// usd writes integer 10^-18 dollars as an exact decimal.
func usd(n *big.Int) string {
	q, r := new(big.Int).QuoRem(n, atto, new(big.Int))
	if r.Sign() == 0 {
		return q.String()
	}
	digits := r.String()
	frac := strings.TrimRight(strings.Repeat("0", 18-len(digits))+digits, "0")
	return q.String() + "." + frac
}
