package clock_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/clock"
)

var monday = time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)

func realClock() time.Time { return monday }

func TestWithoutAnOffsetTheClockIsTheRealOne(t *testing.T) {
	for _, chain := range []int64{0, clock.LocalTestChain, 42161} {
		now, err := clock.New(0, chain, realClock)
		if err != nil {
			t.Fatalf("on chain %d: %v", chain, err)
		}
		if got := now(); !got.Equal(monday) {
			t.Errorf("on chain %d: got %s, want %s", chain, got, monday)
		}
	}
}

func TestAnOffsetMovesTheClockAheadOnTheLocalTestChain(t *testing.T) {
	now, err := clock.New(168*time.Hour, clock.LocalTestChain, realClock)
	if err != nil {
		t.Fatal(err)
	}
	if got := now(); !got.Equal(monday.Add(168 * time.Hour)) {
		t.Fatalf("got %s, want a week after %s", got, monday)
	}
}

// A pool that pays real money never closes a week early.
func TestAnOffsetIsRefusedWhereThePoolPaysRealMoneyOrPaysNothing(t *testing.T) {
	for name, chain := range map[string]int64{"Arbitrum One": 42161, "no payouts": 0} {
		if _, err := clock.New(time.Hour, chain, realClock); err == nil || !strings.Contains(err.Error(), "clock_offset") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
