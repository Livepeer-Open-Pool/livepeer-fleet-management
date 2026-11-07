// Package types holds money as the Fleet Manager counts it: US dollars as
// exact rationals, written as decimal strings rounded down to 18 places.
// Money is never a float (ARCHITECTURE.md, invariant 9).
package types

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// USD is an amount of US dollars. The zero USD is not valid; use Zero.
type USD struct{ r *big.Rat }

var decimalString = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]{1,18})?$`)

// Zero is no dollars.
func Zero() USD { return USD{new(big.Rat)} }

// Parse reads a decimal string, as contracts carry amounts.
func Parse(s string) (USD, error) {
	if !decimalString.MatchString(s) {
		return USD{}, fmt.Errorf("%q is not a decimal amount of US dollars", s)
	}
	r, _ := new(big.Rat).SetString(s)
	return USD{r}, nil
}

// MustParse is Parse for amounts already checked, such as a contract's.
func MustParse(s string) USD {
	u, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

// Add is u + v.
func (u USD) Add(v USD) USD { return USD{new(big.Rat).Add(u.r, v.r)} }

// Times is u × n.
func (u USD) Times(n int64) USD { return USD{new(big.Rat).Mul(u.r, big.NewRat(n, 1))} }

// Over is u ÷ n, n positive.
func (u USD) Over(n int64) USD { return USD{new(big.Rat).Quo(u.r, big.NewRat(n, 1))} }

// scale is 10^18: amounts are written to 18 decimal places.
var scale = new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)

// String writes the amount rounded down to 18 decimal places, without
// trailing zeros: the form contracts carry.
func (u USD) String() string {
	units := new(big.Int).Mul(u.r.Num(), scale)
	units.Quo(units, u.r.Denom()) // toward zero: down, for the amounts counted here
	whole, frac := new(big.Int).QuoRem(units, scale, new(big.Int))
	if frac.Sign() == 0 {
		return whole.String()
	}
	digits := frac.String()
	digits = strings.Repeat("0", 18-len(digits)) + digits
	return whole.String() + "." + strings.TrimRight(digits, "0")
}
