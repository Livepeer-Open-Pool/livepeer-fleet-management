package types

import (
	"math/big"
	"strings"
)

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

// msPerHour turns a duration in milliseconds into hours.
var msPerHour = big.NewRat(60*60*1000, 1)

// SessionValue is what a session of durationMs was worth at an hourly price,
// a decimal string: exact, rounded down to 18 decimal places.
func SessionValue(priceUSD string, durationMs int64) string {
	value := new(big.Rat).Mul(rat(priceUSD), big.NewRat(durationMs, 1))
	return decimal(value.Quo(value, msPerHour))
}

// RequestsValue is what n requests were worth at a price per request.
func RequestsValue(priceUSD string, n int64) string {
	return decimal(new(big.Rat).Mul(rat(priceUSD), big.NewRat(n, 1)))
}

// rat reads a decimal string the catalog validated.
func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return r
}

// scale is 10^18: values are kept to 18 decimal places.
var scale = new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)

// decimal writes a non-negative value rounded down to 18 decimal places,
// without trailing zeros.
func decimal(r *big.Rat) string {
	units := new(big.Int).Mul(r.Num(), scale)
	units.Quo(units, r.Denom()) // rounds toward zero, which is down for values
	whole, frac := new(big.Int).QuoRem(units, scale, new(big.Int))
	if frac.Sign() == 0 {
		return whole.String()
	}
	digits := strings.TrimRight(leftPad(frac.String(), 18), "0")
	return whole.String() + "." + digits
}

func leftPad(s string, n int) string {
	return strings.Repeat("0", n-len(s)) + s
}
