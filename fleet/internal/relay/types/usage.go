package types

import money "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/money/types"

// Usage kinds, as usage records name them.
const (
	SessionUsage  = "session"  // a persistent session, from reserved to released
	RequestsUsage = "requests" // one instance's single-shot requests in one minute
)

// UsageRecord is what one session, or one instance's single-shot requests in
// one minute, was worth at the agreed price, as the relay records it.
type UsageRecord struct {
	RecordID     string `json:"record_id"`
	Kind         string `json:"kind"`
	RelayID      string `json:"relay_id"`
	ServerID     string `json:"server_id"`
	DeploymentID string `json:"deployment_id"`
	OwnerID      string `json:"owner_id"`
	SessionID    string `json:"session_id"`
	StartedAt    string `json:"started_at"` // RFC 3339, UTC
	EndedAt      string `json:"ended_at"`
	DurationMs   int64  `json:"duration_ms"`
	Requests     int64  `json:"requests"`
	PriceUSD     string `json:"price_usd"`
	PriceUnit    string `json:"price_unit"`
	ValueUSD     string `json:"value_usd"`
}

// SessionValue is what a session of durationMs was worth at an hourly price,
// a decimal string: exact, rounded down to 18 decimal places.
func SessionValue(priceUSD string, durationMs int64) string {
	return price(priceUSD).Times(durationMs).Over(60 * 60 * 1000).String()
}

// RequestsValue is what n requests were worth at a price per request.
func RequestsValue(priceUSD string, n int64) string {
	return price(priceUSD).Times(n).String()
}

// price reads a price the catalog validated.
func price(s string) money.USD {
	u, err := money.Parse(s)
	if err != nil {
		return money.Zero()
	}
	return u
}
