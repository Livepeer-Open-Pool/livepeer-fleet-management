// Package types holds the pool's ledger: its windows, and the usage booked
// in them.
package types

import "time"

// Window is a payout window: seven calendar days in UTC, an ISO week, from
// Monday 00:00 to the next Monday 00:00. An input counts in the window its
// time falls in, the end excluded.
type Window struct {
	Start time.Time
	End   time.Time
}

// WindowOf is the window t falls in.
func WindowOf(t time.Time) Window {
	t = t.UTC()
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	start := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7)) // back to Monday
	return Window{Start: start, End: start.AddDate(0, 0, 7)}
}

// BookedIn is the window an input at time at is booked in: its own window,
// or, when that one has closed, the window still open after lastClosed, so a
// late input is paid late rather than lost. lastClosed is nil until a window
// closes.
func BookedIn(at time.Time, lastClosed *Window) Window {
	own := WindowOf(at)
	if lastClosed != nil && own.Start.Before(lastClosed.End) {
		return WindowOf(lastClosed.End)
	}
	return own
}

// Usage is a usage record as fleet control's log numbered it.
type Usage struct {
	Seq          int64 // its number in fleet control's usage log
	RecordID     string
	Kind         string // session or requests
	RelayID      string
	ServerID     string
	DeploymentID string
	OwnerID      string
	SessionID    string
	StartedAt    time.Time
	EndedAt      time.Time
	DurationMs   int64
	Requests     int64
	PriceUSD     string
	PriceUnit    string
	ValueUSD     string // exact, in US dollars
}

// Redemption is a winning ticket the node redeemed, as the redemption reader
// delivered it. Its face value adds to the pot of the window it is booked in.
type Redemption struct {
	TicketID     string // the ticket's signature, which names it
	NodeID       string
	FaceValueWei string // exact, in wei
	Sender       string
	Recipient    string
	TxHash       string
	SettledAt    time.Time
}

// WindowSummary is a window and what is booked in it so far.
type WindowSummary struct {
	Window      Window
	ClosedAt    time.Time // zero while it is open
	RedeemedWei string    // the redemptions booked in it, before any pot carried in
	UsageUSD    string    // every owner's usage booked in it
	Owners      []OwnerUsage
}
