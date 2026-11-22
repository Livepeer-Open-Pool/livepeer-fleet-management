//go:build contract

package contracttest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ledgerruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
	ledgerstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

// redemption is one ticket in the node's database: its redemption
// transactions, oldest first, and whether the node has recorded it settled.
type redemption struct {
	sig      byte
	faceWei  int64
	txs      []redemptionTx
	settled  bool
	ticketTx string // winning_tickets.tx_hash, which the node can set before the ticket settles
}

// redemptionTx is a row of the node's redemption_transactions.
type redemptionTx struct {
	hash     string
	phase    string
	replaces string
}

func txHash(b byte) string { return "0x" + strings.Repeat(fmt.Sprintf("%02x", b), 32) }

// store writes the ticket and its transactions as the pinned node's
// redeemer writes them, at settledAt when it is settled.
func (r redemption) store(t *testing.T, path string, at time.Time) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sig := bytes.Repeat([]byte{r.sig}, 65)
	var redeemedAt, ticketTx any
	if r.settled {
		redeemedAt = at.UTC().Format(time.RFC3339Nano)
	}
	if r.ticketTx != "" {
		ticketTx = r.ticketTx
	}
	if _, err := db.Exec(`INSERT INTO winning_tickets(payer_address,recipient,face_value,win_prob,ticket_nonce,recipient_rand,
		recipient_rand_hash,sig,creation_round,creation_round_block_hash,params_expiration_block,enqueued_at,redeemed_at,tx_hash)
		VALUES('0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed','0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359',?,?,1,?,'0xhash',?,4000,
		'0xblock','123',?,?,?)`,
		big.NewInt(r.faceWei).Bytes(), []byte{1}, []byte{2}, sig, at.Add(-time.Hour).UTC().Format(time.RFC3339Nano), redeemedAt, ticketTx); err != nil {
		t.Fatal(err)
	}
	root := ""
	for i, tx := range r.txs {
		if i == 0 {
			root = tx.hash
		}
		var replaces, broadcastAt any
		if tx.replaces != "" {
			replaces = tx.replaces
		}
		if tx.phase != "prepared" {
			broadcastAt = at.Add(-30 * time.Minute).UTC().Format(time.RFC3339Nano)
		}
		if _, err := db.Exec(`INSERT INTO redemption_transactions(hash,sig,root_hash,replaces_hash,raw_transaction,redeemer_address,nonce,
			phase,error,prepared_at,broadcast_at,acknowledged) VALUES(?,?,?,?,?,?,?,?,NULL,?,?,?)`,
			tx.hash, sig, root, replaces, []byte{0xf8}, "0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359", fmt.Sprint(7+i), tx.phase,
			at.Add(-40*time.Minute).UTC().Format(time.RFC3339Nano), broadcastAt, tx.phase != "prepared"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestOnlySettledTicketsReachThePoolWhateverPhaseTheirRedemptionIsIn: the
// node's database, as the pinned node creates it, holds a ticket whose
// redemption is in each phase its redeemer writes. The node can set a
// ticket's transaction before it settles, and a transaction can replace
// another. Only the two settled tickets reach the pool, each once, with the
// transaction that settled them, however often the reader starts.
func TestOnlySettledTicketsReachThePoolWhateverPhaseTheirRedemptionIsIn(t *testing.T) {
	path := nodeDatabase(t)
	monday := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	at := monday.Add(26 * time.Hour)
	tickets := []redemption{
		{sig: 0x11, faceWei: 1, txs: []redemptionTx{{hash: txHash(0x11), phase: "prepared"}}},
		{sig: 0x12, faceWei: 2, txs: []redemptionTx{{hash: txHash(0x12), phase: "broadcast"}}, ticketTx: txHash(0x12)},
		{sig: 0x13, faceWei: 3, txs: []redemptionTx{{hash: txHash(0x13), phase: "submitted"}}, ticketTx: txHash(0x13)},
		{sig: 0x14, faceWei: 4, txs: []redemptionTx{{hash: txHash(0x14), phase: "reverted"}}, ticketTx: txHash(0x14)},
		{sig: 0x15, faceWei: 5, txs: []redemptionTx{{hash: txHash(0x15), phase: "expired"}}},
		// Settled by its transaction.
		{sig: 0x16, faceWei: 600, txs: []redemptionTx{{hash: txHash(0x16), phase: "confirmed"}}, ticketTx: txHash(0x16), settled: true},
		// Its first transaction was replaced, and the replacement settled it.
		{sig: 0x17, faceWei: 700, txs: []redemptionTx{{hash: txHash(0x17), phase: "expired"}, {hash: txHash(0x27), phase: "confirmed",
			replaces: txHash(0x17)}}, ticketTx: txHash(0x27), settled: true},
		// A replacement still waiting: not settled.
		{sig: 0x18, faceWei: 8, txs: []redemptionTx{{hash: txHash(0x18), phase: "expired"}, {hash: txHash(0x28), phase: "submitted",
			replaces: txHash(0x18)}}, ticketTx: txHash(0x28)},
	}
	for _, r := range tickets {
		r.store(t, path, at)
	}

	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ledger, err := ledgerstore.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("reader-token"))
	api := ledgerruntime.API{Ledger: ledger, ReaderTokenSHA256: hex.EncodeToString(sum[:]), CountsFrom: monday,
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	var deliveries atomic.Int64
	handler := api.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
		if r.URL.Path == "/v1/redemptions" {
			deliveries.Add(1)
		}
	}))
	defer srv.Close()

	read(t, path, srv.URL, &deliveries)
	read(t, path, srv.URL, &deliveries)
	got, err := ledger.Redemptions(context.Background(), types.WindowOf(monday))
	if err != nil {
		t.Fatal(err)
	}
	booked := map[string]string{}
	for _, r := range got {
		booked[r.TicketID] = r.FaceValueWei + " " + r.TxHash
	}
	want := map[string]string{
		"0x" + strings.Repeat("16", 65): "600 " + txHash(0x16),
		"0x" + strings.Repeat("17", 65): "700 " + txHash(0x27),
	}
	if len(got) != len(want) || fmt.Sprint(booked) != fmt.Sprint(want) {
		t.Fatalf("booked %v, want %v", booked, want)
	}
}
