package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	ledger "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	people "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

var (
	monday = time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	made   = time.Date(2026, 11, 9, 0, 10, 0, 0, time.UTC)
)

type books struct {
	mu     sync.Mutex
	closed map[time.Time]ledger.Batch
}

func (b *books) Batch(_ context.Context, w ledger.Window) (ledger.Batch, time.Time, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	batch, ok := b.closed[w.Start]
	if !ok {
		return ledger.Batch{}, time.Time{}, ledger.ErrNotClosed
	}
	return batch, w.End, nil
}

type roster map[string]people.Member

func (r roster) Member(_ context.Context, id string) (people.Member, error) {
	m, ok := r[id]
	if !ok {
		return people.Member{}, people.NotFound{Reason: "no member " + id}
	}
	return m, nil
}

type nomail struct{}

func (nomail) Send(context.Context, string, string, string) error { return nil }

func call(t *testing.T, method, url, token, body string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s answered %d %s: %v", method, url, res.StatusCode, data, err)
		}
	}
	return res.StatusCode
}

func serve(t *testing.T) (string, string, string, *books, *service.Payouts) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// The audit log's table, which the store writes its entries into.
	if _, err := audit.Open(db.Write, db.Read); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	b := &books{closed: map[time.Time]ledger.Batch{}}
	members := roster{"aaaaaaaaaaaa": {ID: "aaaaaaaaaaaa", Address: "0x8ba1f109551bD432803012645Ac136ddd64DBA72", DisplayName: "Alice",
		Status: people.Active}}
	payouts := &service.Payouts{Store: s, Ledger: b, Mail: nomail{}, OperatorEmail: "ops@open-pool.com", CountsFrom: monday,
		MemberOf: func(_ context.Context, address string) (people.Member, error) {
			for _, m := range members {
				if m.Address == address {
					return m, nil
				}
			}
			return people.Member{}, people.Forbidden{Reason: "this wallet is not a member here"}
		},
		Weeks: func(context.Context) ([]ledger.WindowSummary, error) {
			return []ledger.WindowSummary{{Window: ledger.WindowOf(monday), Owners: []ledger.OwnerUsage{
				{OwnerID: "member:aaaaaaaaaaaa", ValueUSD: "1.5"}}}}, nil
		},
		Now: func() time.Time { return made }, Log: slog.New(slog.DiscardHandler),
		NeedApproval: func(context.Context) (bool, error) { return true, nil },
		Members:      members}
	tokens, _ := session.NewTokens([]byte(strings.Repeat("s", 40)), time.Hour, func() time.Time { return made })
	mux := http.NewServeMux()
	runtime.API{Payouts: payouts, Gate: session.Gate{Tokens: tokens}, Log: slog.New(slog.DiscardHandler)}.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	operator, _ := tokens.Issue(session.Operator, "ops@open-pool.com")
	wallet, _ := tokens.Issue(session.Wallet, "0xAbC")
	return srv.URL, operator, wallet, b, payouts
}

func TestTheOperatorReadsAndApprovesEachWeeksPayout(t *testing.T) {
	url, operator, wallet, b, payouts := serve(t)
	b.closed[monday] = ledger.Batch{PayableWei: "425", Lines: []ledger.Line{
		{OwnerID: "member:aaaaaaaaaaaa", PaymentWei: "85", Paid: true}, {OwnerID: "operator", PaymentWei: "340"}}}
	payouts.MakeDue(context.Background())

	var refusal contracts.Error
	for _, token := range []string{"", wallet} {
		if code := call(t, http.MethodGet, url+"/v1/payouts", token, "", &refusal); code != http.StatusUnauthorized {
			t.Errorf("list with %q: %d", token, code)
		}
		if code := call(t, http.MethodPost, url+"/v1/payouts/2026-11-02/approve", token, "", &refusal); code != http.StatusUnauthorized {
			t.Errorf("approve with %q: %d", token, code)
		}
	}
	var list contracts.PayoutList
	if code := call(t, http.MethodGet, url+"/v1/payouts", operator, "", &list); code != http.StatusOK || len(list.Payouts) != 1 ||
		list.Payouts[0].WindowStart != "2026-11-02T00:00:00Z" || list.Payouts[0].Status != "waiting" || list.Payouts[0].PayingWei != "85" {
		t.Fatalf("%d %+v", code, list)
	}
	var p contracts.Payout
	line := url + "/v1/payouts/2026-11-02/lines/member:aaaaaaaaaaaa"
	if code := call(t, http.MethodPut, line, operator, `{"included":false}`, &p); code != http.StatusOK ||
		p.Lines[0].State != "excluded" || !p.Lines[0].SetByOperator || p.PayingWei != "0" {
		t.Fatalf("%d %+v", code, p)
	}
	if code := call(t, http.MethodPut, line, operator, `{"included":true}`, &p); code != http.StatusOK || p.Lines[0].State != "included" {
		t.Fatalf("%d %+v", code, p)
	}
	if code := call(t, http.MethodPut, url+"/v1/payouts/2026-11-02/lines/member:bbbbbbbbbbbb", operator, `{"included":true}`, &refusal); code !=
		http.StatusNotFound {
		t.Fatalf("a line it does not have: %d", code)
	}
	if code := call(t, http.MethodPost, url+"/v1/payouts/2026-11-02/approve", operator, "", &p); code != http.StatusOK ||
		p.Status != "approved" || p.ApprovedBy != "ops@open-pool.com" || p.ApprovedAt == "" {
		t.Fatalf("%d %+v", code, p)
	}
	if code := call(t, http.MethodPut, line, operator, `{"included":false}`, &refusal); code != http.StatusConflict {
		t.Fatalf("a line changed after approval: %d", code)
	}
	if code := call(t, http.MethodGet, url+"/v1/payouts/2026-11-09", operator, "", &refusal); code != http.StatusNotFound {
		t.Fatalf("a week not closed: %d", code)
	}
	if code := call(t, http.MethodGet, url+"/v1/payouts/next-week", operator, "", &refusal); code != http.StatusBadRequest {
		t.Fatalf("not a date: %d", code)
	}
}

func TestAPayoutIsMadeOnTheTickAfterItsWeekCloses(t *testing.T) {
	_, _, _, b, payouts := serve(t)
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() { runtime.Run(ctx, payouts, nil, tick); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	b.mu.Lock()
	b.closed[monday] = ledger.Batch{PayableWei: "85", Lines: []ledger.Line{{OwnerID: "member:aaaaaaaaaaaa", PaymentWei: "85", Paid: true}}}
	b.mu.Unlock()
	select {
	case tick <- time.Now():
	case <-time.After(5 * time.Second):
		t.Fatal("the loop took no tick")
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := payouts.Get(ctx, monday); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no payout")
		}
	}
}

func TestTheOperatorReadsTheWalletAndRetriesFailedPayments(t *testing.T) {
	url, operator, wallet, b, payouts := serve(t)
	b.closed[monday] = ledger.Batch{PayableWei: "425", Lines: []ledger.Line{{OwnerID: "member:aaaaaaaaaaaa", PaymentWei: "85", Paid: true}}}
	payouts.MakeDue(context.Background())

	var w contracts.PayoutWallet
	if code := call(t, http.MethodGet, url+"/v1/payout-wallet", operator, "", &w); code != http.StatusOK || w.Configured || w.OwedWei != "0" {
		t.Fatalf("before approval, without a wallet: %d %+v", code, w)
	}
	var refusal contracts.Error
	if code := call(t, http.MethodGet, url+"/v1/payout-wallet", wallet, "", &refusal); code != http.StatusUnauthorized {
		t.Fatalf("a wallet session reads the payout wallet: %d", code)
	}
	var p contracts.Payout
	if code := call(t, http.MethodPost, url+"/v1/payouts/2026-11-02/approve", operator, "", &p); code != http.StatusOK ||
		p.Lines[0].Payment != "to_pay" {
		t.Fatalf("%d %+v", code, p)
	}
	if code := call(t, http.MethodGet, url+"/v1/payout-wallet", operator, "", &w); code != http.StatusOK || w.OwedWei != "85" {
		t.Fatalf("after approval: %d %+v", code, w)
	}
	if code := call(t, http.MethodPost, url+"/v1/payouts/2026-11-02/retry", operator, "", &refusal); code != http.StatusConflict {
		t.Fatalf("a retry with nothing failed: %d %+v", code, refusal)
	}
	if err := payouts.Store.Fail(context.Background(), monday, "member:aaaaaaaaaaaa", "refused"); err != nil {
		t.Fatal(err)
	}
	if code := call(t, http.MethodPost, url+"/v1/payouts/2026-11-02/retry", wallet, "", &refusal); code != http.StatusUnauthorized {
		t.Fatalf("a wallet session retries: %d", code)
	}
	if code := call(t, http.MethodPost, url+"/v1/payouts/2026-11-02/retry", operator, "", &p); code != http.StatusOK ||
		p.Lines[0].Payment != "to_pay" {
		t.Fatalf("retried: %d %+v", code, p)
	}
}

func TestAMemberReadsTheirOwnEarnings(t *testing.T) {
	url, operator, _, _, _ := serve(t)
	tokens, _ := session.NewTokens([]byte(strings.Repeat("s", 40)), time.Hour, func() time.Time { return made })
	alice, _ := tokens.Issue(session.Wallet, "0x8ba1f109551bD432803012645Ac136ddd64DBA72")
	stranger, _ := tokens.Issue(session.Wallet, "0x0000000000000000000000000000000000000001")

	var weeks contracts.MemberWeekList
	if code := call(t, http.MethodGet, url+"/v1/me/earnings", alice, "", &weeks); code != http.StatusOK || len(weeks.Weeks) != 1 ||
		weeks.Weeks[0].UsageUSD != "1.5" || weeks.Weeks[0].PaymentWei != "" || weeks.Weeks[0].Line != "none" ||
		weeks.Weeks[0].WindowStart != "2026-11-02T00:00:00Z" {
		t.Fatalf("%d %+v", code, weeks)
	}
	var refusal contracts.Error
	for token, want := range map[string]int{stranger: http.StatusForbidden, operator: http.StatusUnauthorized, "": http.StatusUnauthorized} {
		if code := call(t, http.MethodGet, url+"/v1/me/earnings", token, "", &refusal); code != want {
			t.Errorf("%q: %d, want %d", token, code, want)
		}
	}
}
