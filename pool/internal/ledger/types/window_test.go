package types_test

import (
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

func utc(y int, m time.Month, d, h, min, s, ns int) time.Time {
	return time.Date(y, m, d, h, min, s, ns, time.UTC)
}

// 2026-11-02 is a Monday.
var monday = utc(2026, 11, 2, 0, 0, 0, 0)

func TestAWindowIsTheISOWeekATimeFallsIn(t *testing.T) {
	for _, c := range []struct {
		at   time.Time
		want time.Time
	}{
		{monday, monday},
		{utc(2026, 11, 7, 15, 30, 0, 0), monday},
		{utc(2026, 11, 8, 23, 59, 59, 999_999_999), monday},
		{utc(2026, 11, 9, 0, 0, 0, 0), monday.AddDate(0, 0, 7)},
		{utc(2026, 11, 1, 23, 59, 59, 0), monday.AddDate(0, 0, -7)},
		// 00:30 on Monday in Berlin is still Sunday in UTC.
		{time.Date(2026, 11, 9, 0, 30, 0, 0, time.FixedZone("CET", 3600)), monday},
	} {
		if got := types.WindowOf(c.at); !got.Start.Equal(c.want) || !got.End.Equal(c.want.AddDate(0, 0, 7)) {
			t.Errorf("%s: got %s to %s, want the week from %s", c.at, got.Start, got.End, c.want)
		}
	}
}

func TestAnInputIsBookedInItsWindowOrTheOneStillOpen(t *testing.T) {
	week := types.WindowOf(monday)
	next := types.WindowOf(monday.AddDate(0, 0, 7))
	// Nothing closed yet: every input in its own window.
	if got := types.BookedIn(monday.Add(time.Hour), nil); got != week {
		t.Errorf("nothing closed: got %v", got)
	}
	// The week closed: a late input lands in the window still open.
	if got := types.BookedIn(monday.Add(time.Hour), &week); got != next {
		t.Errorf("a late input: got %v, want %v", got, next)
	}
	// An input ending after the last closed window keeps its own.
	later := types.WindowOf(monday.AddDate(0, 0, 15))
	if got := types.BookedIn(monday.AddDate(0, 0, 15), &week); got != later {
		t.Errorf("an input in a later window: got %v, want %v", got, later)
	}
}
