package store_test

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
)

const aliceLine, bobLine, carolLine = "member:aaaaaaaaaaaa", "member:bbbbbbbbbbbb", "member:cccccccccccc"

// approved opens a store holding the week's payout, approved: Alice and
// Carol included, Bob excluded.
func approved(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	p := payout(monday)
	p.Lines = append(p.Lines, types.Line{OwnerID: carolLine, MemberID: "cccccccccccc", DisplayName: "Carol",
		Address: "0x2546BcD3c84621e976D8185a91A922aE77ECEc30", AmountWei: "20", State: types.Included})
	if err := s.AddPayout(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Approve(ctx, monday, nil, "ops@open-pool.com", made, nil); err != nil {
		t.Fatal(err)
	}
	return s
}

func tx(n byte, at time.Time) types.Tx {
	return types.Tx{Hash: "0x" + strings.Repeat(string("0123456789abcdef"[n%16]), 64), Raw: []byte{n, n}, GasPriceWei: "100", SignedAt: at}
}

func TestApprovalPutsEachIncludedLineInLineToBePaid(t *testing.T) {
	ctx := context.Background()
	s := approved(t)
	p, _ := s.Payout(ctx, monday)
	payments := map[string]string{}
	for _, l := range p.Lines {
		payments[l.OwnerID] = l.Payment
	}
	if want := map[string]string{aliceLine: types.ToPay, bobLine: types.NoPayment, carolLine: types.ToPay}; !reflect.DeepEqual(payments, want) {
		t.Fatalf("got %v, want %v", payments, want)
	}
	due, err := s.Due(ctx)
	if err != nil || len(due) != 2 || due[0].OwnerID != aliceLine || due[0].State != types.ToPay || due[0].AmountWei != "85" ||
		due[0].Address != "0x8ba1f109551bD432803012645Ac136ddd64DBA72" || len(due[0].Txs) != 0 {
		t.Fatalf("due: %+v, %v", due, err)
	}
	if owed, err := s.Owed(ctx); err != nil || owed != "105" {
		t.Fatalf("owed %s, %v", owed, err)
	}
}

func TestASignedTransactionIsKeptBeforeItIsSentAndPaysOnce(t *testing.T) {
	ctx := context.Background()
	s := approved(t)
	first, second := tx(1, made), tx(2, made.Add(10*time.Minute))
	if err := s.Sign(ctx, monday, aliceLine, 7, first); err != nil {
		t.Fatal(err)
	}
	if err := s.Sign(ctx, monday, aliceLine, 8, second); !is[types.Conflict](err) {
		t.Fatalf("signed twice: %v", err)
	}
	if err := s.Replace(ctx, monday, aliceLine, second); err != nil {
		t.Fatal(err)
	}
	due, _ := s.Due(ctx)
	if due[0].State != types.Sending || due[0].Nonce != 7 || !reflect.DeepEqual(due[0].Txs, []types.Tx{first, second}) {
		t.Fatalf("%+v", due[0])
	}
	if n, ok, err := s.MaxNonce(ctx); err != nil || !ok || n != 7 {
		t.Fatalf("max nonce %d, %v, %v", n, ok, err)
	}

	paidAt := made.Add(time.Hour)
	if err := s.Paid(ctx, monday, aliceLine, second.Hash, paidAt); err != nil {
		t.Fatal(err)
	}
	if err := s.Paid(ctx, monday, aliceLine, first.Hash, paidAt); !is[types.Conflict](err) {
		t.Fatalf("paid twice: %v", err)
	}
	p, _ := s.Payout(ctx, monday)
	if p.Status != types.Approved || p.Lines[0].Payment != types.Paid || p.Lines[0].TxHash != second.Hash {
		t.Fatalf("%+v", p)
	}
	if err := s.Sign(ctx, monday, carolLine, 8, tx(3, made)); err != nil {
		t.Fatal(err)
	}
	if err := s.Paid(ctx, monday, carolLine, tx(3, made).Hash, paidAt); err != nil {
		t.Fatal(err)
	}
	// Every included line paid: the payout is paid.
	if p, _ := s.Payout(ctx, monday); p.Status != types.Paid || !p.PaidAt.Equal(paidAt) {
		t.Fatalf("%+v", p)
	}
	if due, _ := s.Due(ctx); len(due) != 0 {
		t.Fatalf("still due: %+v", due)
	}
}

func TestTheDatabaseRefusesTwoPaymentsOnOneNonce(t *testing.T) {
	ctx := context.Background()
	s := approved(t)
	if err := s.Sign(ctx, monday, aliceLine, 7, tx(1, made)); err != nil {
		t.Fatal(err)
	}
	if err := s.Sign(ctx, monday, carolLine, 7, tx(2, made)); !is[types.Conflict](err) {
		t.Fatalf("a second payment on nonce 7: %v", err)
	}
	if due, _ := s.Due(ctx); due[1].State != types.ToPay {
		t.Fatalf("%+v", due[1])
	}
}

func TestAFailedPaymentIsPutBackInLineWithItsTransactionsForgotten(t *testing.T) {
	ctx := context.Background()
	s := approved(t)
	if err := s.Sign(ctx, monday, aliceLine, 7, tx(1, made)); err != nil {
		t.Fatal(err)
	}
	if err := s.Fail(ctx, monday, aliceLine, "its transaction was mined and reverted; nothing was paid"); err != nil {
		t.Fatal(err)
	}
	if due, _ := s.Due(ctx); len(due) != 1 || due[0].OwnerID != carolLine {
		t.Fatalf("a failed payment is due: %+v", due)
	}
	p, _ := s.Payout(ctx, monday)
	if p.Lines[0].Payment != types.Failed || p.Lines[0].Problem != "its transaction was mined and reverted; nothing was paid" {
		t.Fatalf("%+v", p.Lines[0])
	}
	if _, err := s.Retry(ctx, monday, nil); err != nil {
		t.Fatal(err)
	}
	due, _ := s.Due(ctx)
	if len(due) != 2 || due[0].State != types.ToPay || len(due[0].Txs) != 0 || due[0].Problem != "" {
		t.Fatalf("%+v", due)
	}
	if _, err := s.Retry(ctx, monday, nil); !is[types.Conflict](err) {
		t.Fatalf("retried with nothing failed: %v", err)
	}
	if err := s.SetPayoutProblem(ctx, monday, "the payout wallet holds 1 wei"); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Payout(ctx, monday); p.Problem != "the payout wallet holds 1 wei" {
		t.Fatalf("%+v", p)
	}
}
