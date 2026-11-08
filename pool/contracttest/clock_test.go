//go:build contract

package contracttest

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// A test stack closes this week without waiting for it: the pool starts
// again with its clock a week and an hour ahead, on the dev chain, and closes
// the week a redemption settled in now.
func TestAPoolStartedAWeekAheadClosesThisWeek(t *testing.T) {
	_, chain := devChain(t)
	control := fleetControl(t)
	now := time.Now().UTC()
	thisMonday := time.Date(now.Year(), now.Month(), now.Day()-(int(now.Weekday())+6)%7, 0, 0, 0, 0, time.UTC)

	pool := buildPool(t)
	pool.start(control, chain, thisMonday, "10m")
	pool.call(http.MethodPost, "/v1/redemptions", readerTok, contracts.RedemptionReport{Redemptions: []contracts.Redemption{{
		TicketID: "0x" + strings.Repeat("ab", 65), NodeID: "us-east-1", FaceValueWei: "400000000000",
		Sender: "0x" + strings.Repeat("1", 40), Recipient: "0x" + strings.Repeat("2", 40), TxHash: "0x" + strings.Repeat("c", 64),
		SettledAt: now.Format(time.RFC3339Nano)}}}, nil)
	week := func() contracts.Window {
		var list contracts.WindowList
		pool.call(http.MethodGet, "/v1/windows", apiToken, nil, &list)
		for _, w := range list.Windows {
			if w.Start == thisMonday.Format(time.RFC3339) {
				return w
			}
		}
		t.Fatalf("no window starts %s: %+v", thisMonday, list)
		return contracts.Window{}
	}
	if w := week(); w.State != "open" || w.RedeemedWei != "400000000000" {
		t.Fatalf("this week, before: %+v", w)
	}

	pool.kill()
	pool.clockOffset = "169h"
	pool.start(control, chain, thisMonday, "10m")
	waitUntil(t, "this week to close", 30*time.Second, func() bool { return week().State == "closed" })
	if w := week(); w.RedeemedWei != "400000000000" {
		t.Fatalf("this week closed without its redemption: %+v", w)
	}
}
