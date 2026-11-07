package types_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

func TestUsageIsValuedExactlyAndRoundedDown(t *testing.T) {
	for name, c := range map[string]struct {
		got, want string
	}{
		"half an hour at 0.60":         {types.SessionValue("0.60", 30*60*1000), "0.3"},
		"an hour at 2":                 {types.SessionValue("2", 60*60*1000), "2"},
		"a millisecond, rounded down":  {types.SessionValue("0.60", 1), "0.000000166666666666"},
		"no time":                      {types.SessionValue("0.60", 0), "0"},
		"three requests at 0.001":      {types.RequestsValue("0.001", 3), "0.003"},
		"a price to 18 places":         {types.RequestsValue("0.000000000000000001", 7), "0.000000000000000007"},
		"many requests, no float slip": {types.RequestsValue("0.1", 3), "0.3"},
	} {
		if c.got != c.want {
			t.Errorf("%s: want %s, got %s", name, c.want, c.got)
		}
	}
}
