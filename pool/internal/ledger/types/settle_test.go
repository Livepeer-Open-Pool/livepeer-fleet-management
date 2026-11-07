package types_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

const eth = "000000000000000000" // 18 zeros: wei in an ether

func lines(b types.Batch) map[string]types.Line {
	out := map[string]types.Line{}
	for _, l := range b.Lines {
		out[l.OwnerID] = l
	}
	return out
}

// The member journey's payday: the node redeemed 0.5 ETH, Alice's server
// served 20% of all usage value, the commission is 15%.
func TestAlicesPaydayFromTheMemberJourney(t *testing.T) {
	b, err := types.Settle("5"+eth[1:], "0", "0.15", []types.OwnerUsage{
		{OwnerID: "member:alice", ValueUSD: "20"}, {OwnerID: "member:bob", ValueUSD: "80"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(b)["member:alice"].PaymentWei; got != "85"+eth[3:] { // 0.085 ETH
		t.Fatalf("Alice is paid %s wei, want 0.085 ETH", got)
	}
	if b.PayableWei != "425"+eth[3:] || b.CommissionWei != "75"+eth[3:] { // 0.425 and 0.075 ETH
		t.Fatalf("payable %s, commission %s", b.PayableWei, b.CommissionWei)
	}
}

// The operator's own servers count, and the operator keeps their share.
func TestTheOperatorKeepsItsServersShare(t *testing.T) {
	b, err := types.Settle("1"+eth, "0", "0.15", []types.OwnerUsage{
		{OwnerID: "member:alice", ValueUSD: "20"}, {OwnerID: "member:bob", ValueUSD: "20"}, {OwnerID: "operator", ValueUSD: "60"},
	})
	if err != nil {
		t.Fatal(err)
	}
	l := lines(b)
	if l["member:alice"].PaymentWei != "17"+eth[2:] || l["member:bob"].PaymentWei != "17"+eth[2:] { // 0.17 ETH each
		t.Fatalf("members: %+v", b.Lines)
	}
	if op := l["operator"]; op.PaymentWei != "51"+eth[2:] || op.Paid { // 0.51 ETH, kept
		t.Fatalf("the operator's line: %+v", op)
	}
	if !l["member:alice"].Paid || b.RemainderWei != "0" || b.UsageUSD != "100" {
		t.Fatalf("batch: %+v", b)
	}
}

// Every amount rounds down to the wei, and the batch says what is left.
func TestAmountsRoundDownAndTheRemainderIsRecorded(t *testing.T) {
	b, err := types.Settle("10", "0", "0.15", []types.OwnerUsage{
		{OwnerID: "a", ValueUSD: "0.000000000000000001"}, {OwnerID: "b", ValueUSD: "0.000000000000000001"},
		{OwnerID: "c", ValueUSD: "0.000000000000000001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// payable = floor(10 × 0.85) = 8; each = floor(8 / 3) = 2; left = 8 − 6 = 2.
	if b.PayableWei != "8" || b.CommissionWei != "2" || b.RemainderWei != "2" || b.UsageUSD != "0.000000000000000003" {
		t.Fatalf("batch: %+v", b)
	}
	for _, l := range b.Lines {
		if l.PaymentWei != "2" {
			t.Fatalf("line: %+v", l)
		}
	}
	if b.Lines[0].OwnerID != "a" || b.Lines[2].OwnerID != "c" {
		t.Fatalf("lines in owner order: %+v", b.Lines)
	}
}

// With no usage at all, nobody's share can be worked out: the pot carries over.
func TestAPotWithNoUsageCarriesOver(t *testing.T) {
	b, err := types.Settle("7"+eth, "0", "0.15", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b.CarriedOutWei != "7"+eth || b.PayableWei != "0" || b.CommissionWei != "0" || len(b.Lines) != 0 {
		t.Fatalf("batch: %+v", b)
	}
	b, err = types.Settle("0", "0", "0.15", []types.OwnerUsage{{OwnerID: "a", ValueUSD: "0"}})
	if err != nil || b.CarriedOutWei != "0" || len(b.Lines) != 0 {
		t.Fatalf("usage worth nothing: %+v, %v", b, err)
	}
}

// A pot carried in from the window before is paid out with this one's.
func TestAPotCarriedInIsPaidWithThisWindows(t *testing.T) {
	b, err := types.Settle("1"+eth, "1"+eth, "0", []types.OwnerUsage{{OwnerID: "a", ValueUSD: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if b.PotWei != "2"+eth || lines(b)["a"].PaymentWei != "2"+eth || b.CarriedOutWei != "0" {
		t.Fatalf("batch: %+v", b)
	}
}

func TestRefusesAmountsItCannotRead(t *testing.T) {
	for name, c := range map[string][3]string{
		"a pot that is not wei":       {"1.5", "0", "0.15"},
		"a commission of 100%":        {"1", "0", "1"},
		"a negative commission":       {"1", "0", "-0.1"},
		"a commission past 18 places": {"1", "0", "0.1234567890123456789"},
	} {
		if _, err := types.Settle(c[0], c[1], c[2], nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := types.Settle("1", "0", "0.15", []types.OwnerUsage{{OwnerID: "a", ValueUSD: "1e3"}}); err == nil {
		t.Error("a usage value that is not a decimal: no error")
	}
}

func TestTallyAddsEachOwnersUsageUpExactly(t *testing.T) {
	owners, total, err := types.Tally([]types.OwnerUsage{{OwnerID: "b", ValueUSD: "0.1"}, {OwnerID: "a", ValueUSD: "1"},
		{OwnerID: "b", ValueUSD: "0.2"}, {OwnerID: "a", ValueUSD: "0.000000000000000001"}})
	if err != nil {
		t.Fatal(err)
	}
	if total != "1.300000000000000001" || len(owners) != 2 || owners[0] != (types.OwnerUsage{OwnerID: "a", ValueUSD: "1.000000000000000001"}) ||
		owners[1] != (types.OwnerUsage{OwnerID: "b", ValueUSD: "0.3"}) {
		t.Fatalf("got %+v, total %s", owners, total)
	}
	if _, _, err := types.Tally([]types.OwnerUsage{{OwnerID: "a", ValueUSD: "x"}}); err == nil {
		t.Fatal("a value that is not a decimal: no error")
	}
}

func TestTotalWeiAddsFaceValuesUpExactly(t *testing.T) {
	total, err := types.TotalWei([]types.Redemption{{FaceValueWei: "999999999999999999"}, {FaceValueWei: "1"}})
	if err != nil || total != "1"+eth {
		t.Fatalf("got %s, %v", total, err)
	}
	if total, err := types.TotalWei(nil); err != nil || total != "0" {
		t.Fatalf("none: got %s, %v", total, err)
	}
}
