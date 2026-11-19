package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	payoutstypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	peopletypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/metrics"
)

// The pool's metrics are read from its own database when it is scraped: its
// members, the applications waiting for the operator, and its payouts and
// their payments by state. No label is a member or a week.
func TestThePoolsMetricsSayWhoItHasAndWhatItOwes(t *testing.T) {
	reg := metrics.New()
	down := false
	poolMetrics(reg, func(context.Context) ([]peopletypes.Member, error) {
		return []peopletypes.Member{{ID: "5b0e7d2a91c4", Status: peopletypes.Active}, {ID: "aa", Status: peopletypes.Active}, {ID: "bb", Status: peopletypes.Banned}}, nil
	}, func(context.Context) (int, error) {
		if down {
			return 0, errors.New("the database is locked")
		}
		return 4, nil
	}, func(context.Context) ([]payoutstypes.Payout, error) {
		return []payoutstypes.Payout{
			{Status: payoutstypes.Waiting}, {Status: payoutstypes.Paid, Lines: []payoutstypes.Line{{Payment: payoutstypes.Paid}, {Payment: payoutstypes.Paid}}},
			{Status: payoutstypes.Approved, Lines: []payoutstypes.Line{{Payment: payoutstypes.Sending}, {Payment: payoutstypes.Failed}, {Payment: payoutstypes.NoPayment}}},
		}, nil
	})
	scrape := func() string {
		rec := httptest.NewRecorder()
		reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		return rec.Body.String()
	}
	text := scrape()
	for _, line := range []string{
		`pool_members{status="active"} 2`, `pool_members{status="banned"} 1`, "pool_applications_waiting 4",
		`pool_payouts{status="waiting"} 1`, `pool_payouts{status="approved"} 1`, `pool_payouts{status="paid"} 1`, `pool_payouts{status="empty"} 0`,
		`pool_payments{state="paid"} 2`, `pool_payments{state="sending"} 1`, `pool_payments{state="failed"} 1`, `pool_payments{state="to_pay"} 0`,
	} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("the scrape lacks %q", line)
		}
	}
	if strings.Contains(text, "5b0e7d2a91c4") {
		t.Error("a member reached a label")
	}
	// What cannot be read is left out of the scrape, which still answers.
	down = true
	if text := scrape(); strings.Contains(text, "pool_applications_waiting ") || !strings.Contains(text, `pool_members{status="active"} 2`) {
		t.Errorf("with the applications unreadable:\n%s", text)
	}
}
