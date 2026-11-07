package types_test

import (
	"testing"

	money "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/money/types"
)

func TestUSDIsExactAndRoundedDownTo18Places(t *testing.T) {
	sum := money.Zero()
	for _, v := range []string{"0.1", "0.2", "0.000000000000000001"} {
		sum = sum.Add(money.MustParse(v))
	}
	if got := sum.String(); got != "0.300000000000000001" {
		t.Fatalf("0.1 + 0.2 + 1e-18: got %s", got)
	}
	if got := money.MustParse("0.60").Times(30 * 60 * 1000).Over(60 * 60 * 1000).String(); got != "0.3" {
		t.Fatalf("half an hour at 0.60: got %s", got)
	}
	if got := money.MustParse("0.60").Times(1).Over(60 * 60 * 1000).String(); got != "0.000000166666666666" {
		t.Fatalf("rounded down: got %s", got)
	}
	if got := money.Zero().String(); got != "0" {
		t.Fatalf("zero: got %s", got)
	}
	if _, err := money.Parse("1e3"); err == nil {
		t.Fatal("only decimal strings")
	}
}
