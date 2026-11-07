package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	ledger "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	people "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

// memberOf is the people's answer for a signed-in wallet, as the member
// endpoints give it: the member, or a people.Forbidden.
func (r *roster) memberOf(_ context.Context, address string) (people.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.members {
		if m.Address == address {
			if m.Status == people.Banned {
				return people.Member{}, people.Forbidden{Reason: "this membership is banned: " + m.Reason}
			}
			return m, nil
		}
	}
	return people.Member{}, people.Forbidden{Reason: "this wallet is not a member here"}
}

func TestAMemberReadsTheirOwnEarningsWeekByWeek(t *testing.T) {
	f := newFixture(t)
	next := monday.AddDate(0, 0, 7)
	closed := next.Add(10 * time.Minute)
	f.books.close(monday, paid("member:aaaaaaaaaaaa", "212500000000000000"), paid("member:cccccccccccc", "106250000000000000"),
		ledger.Line{OwnerID: "operator", PaymentWei: "531250000000000000"})
	f.payouts.Weeks = func(context.Context) ([]ledger.WindowSummary, error) {
		return []ledger.WindowSummary{
			{Window: ledger.WindowOf(monday), ClosedAt: closed, Owners: []ledger.OwnerUsage{
				{OwnerID: "member:aaaaaaaaaaaa", ValueUSD: "1.000000000000000001"}, {OwnerID: "member:cccccccccccc", ValueUSD: "0.5"},
				{OwnerID: "operator", ValueUSD: "2.5"}}},
			{Window: ledger.WindowOf(next), Owners: []ledger.OwnerUsage{{OwnerID: "member:aaaaaaaaaaaa", ValueUSD: "0.37"}}},
		}, nil
	}
	f.payouts.MemberOf = f.roster.memberOf
	f.payouts.MakeDue(f.ctx)
	if _, err := f.payouts.Approve(f.ctx, "ops@open-pool.com", monday); err != nil {
		t.Fatal(err)
	}

	weeks, err := f.payouts.Earnings(f.ctx, alice)
	if err != nil || len(weeks) != 2 {
		t.Fatalf("%+v, %v", weeks, err)
	}
	if w := weeks[0]; !w.WindowStart.Equal(next) || !w.ClosedAt.IsZero() || w.UsageUSD != "0.37" || w.PaymentWei != "" ||
		w.Line != types.NoPayment || w.Payment != types.NoPayment {
		t.Fatalf("the open week: %+v", w)
	}
	if w := weeks[1]; !w.WindowStart.Equal(monday) || !w.ClosedAt.Equal(closed) || w.UsageUSD != "1.000000000000000001" ||
		w.PaymentWei != "212500000000000000" || w.Line != types.Included || w.Payment != types.ToPay || w.TxHash != "" {
		t.Fatalf("the closed week: %+v", w)
	}

	// Paid, the week names its transaction.
	hash := "0x" + strings.Repeat("e", 64)
	if err := f.payouts.Store.Sign(f.ctx, monday, "member:aaaaaaaaaaaa", 0, types.Tx{Hash: hash, Raw: []byte{1}, GasPriceWei: "1",
		SignedAt: made}); err != nil {
		t.Fatal(err)
	}
	if err := f.payouts.Store.Paid(f.ctx, monday, "member:aaaaaaaaaaaa", hash, made); err != nil {
		t.Fatal(err)
	}
	weeks, _ = f.payouts.Earnings(f.ctx, alice)
	if w := weeks[1]; w.Payment != types.Paid || w.TxHash != hash {
		t.Fatalf("paid: %+v", w)
	}

	// Carol reads only her own week; Bob, banned, and a stranger read nothing.
	if weeks, err := f.payouts.Earnings(f.ctx, carol); err != nil || len(weeks) != 1 || weeks[0].PaymentWei != "106250000000000000" {
		t.Fatalf("carol: %+v, %v", weeks, err)
	}
	for _, who := range []string{bob, "0x0000000000000000000000000000000000000001"} {
		if _, err := f.payouts.Earnings(f.ctx, who); !is[people.Forbidden](err) {
			t.Errorf("%s: %v", who, err)
		}
	}
}
