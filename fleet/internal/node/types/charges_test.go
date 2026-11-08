package types_test

import (
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

// metrics is what a paid node's metrics endpoint answers, cut down: two of
// relay-1's apps and one of another runner's, with the labels the node
// gives its charges (docs/references/livepeer-node/metrics.md).
const metrics = `# HELP livepeer_payment_billed_seconds_total Seconds of live work charged.
# TYPE livepeer_payment_billed_seconds_total counter
livepeer_payment_billed_seconds_total{app="live",app_id="relay-1-live",mode="persistent",runner_id="relay-1"} 1795
livepeer_payment_billed_seconds_total{app="live",app_id="relay-2-live",mode="persistent",runner_id="relay-2"} 40
# HELP livepeer_payment_fixed_charges_total Fixed-price requests charged.
# TYPE livepeer_payment_fixed_charges_total counter
livepeer_payment_fixed_charges_total{app="echo",app_id="relay-1-echo",mode="single-shot",runner_id="relay-1"} 1.2e+03
livepeer_payment_charge_eth_total{app="echo",app_id="relay-1-echo",mode="single-shot",runner_id="relay-1"} 0.0004
livepeer_payment_tickets_total{kind="winning"} 3
`

// A relay reads what the node charged for its own apps, by app id: the
// seconds of live work and the fixed-price requests. Other runners' apps
// and other measures are not its.
func TestARelayReadsWhatTheNodeChargedForItsApps(t *testing.T) {
	got, err := types.ParseCharges(strings.NewReader(metrics), "relay-1")
	if err != nil {
		t.Fatal(err)
	}
	want := types.Charges{
		"relay-1-live": {BilledSeconds: 1795},
		"relay-1-echo": {FixedCharges: 1200},
	}
	if len(got) != len(want) || got["relay-1-live"] != want["relay-1-live"] || got["relay-1-echo"] != want["relay-1-echo"] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A node that has charged nothing yet, or charges nothing, answers no
// charges, which is not an error.
func TestANodeThatChargedNothingAnswersNoCharges(t *testing.T) {
	got, err := types.ParseCharges(strings.NewReader("# HELP up\nlivepeer_runners 2\n"), "relay-1")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// A charge line that cannot be read is an error, not a zero.
func TestAChargeThatCannotBeReadIsAnError(t *testing.T) {
	for _, line := range []string{
		`livepeer_payment_billed_seconds_total{app_id="relay-1-live",runner_id="relay-1"} lots`,
		`livepeer_payment_billed_seconds_total{app_id="relay-1-live",runner_id="relay-1" 12`,
		`livepeer_payment_fixed_charges_total{app_id="relay-1-echo",runner_id="relay-1"} -3`,
	} {
		if _, err := types.ParseCharges(strings.NewReader(line+"\n"), "relay-1"); err == nil {
			t.Errorf("%s: want an error", line)
		}
	}
}
