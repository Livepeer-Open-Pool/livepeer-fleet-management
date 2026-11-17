package store_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"
)

// nodeDatabase builds a payments database as the pinned node does: owner-only,
// in WAL mode, with the node's own migrations applied and recorded.
func nodeDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "payments.sqlite")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	db := open(t, path)
	exec(t, db, `PRAGMA journal_mode=WAL`)
	exec(t, db, `CREATE TABLE migrations (version INTEGER PRIMARY KEY CHECK(version > 0), filename TEXT NOT NULL UNIQUE,
		sha256 TEXT NOT NULL, applied_at_ms INTEGER NOT NULL)`)
	files, err := filepath.Glob("testdata/node-migrations/*.sql")
	if err != nil || len(files) != 5 {
		t.Fatalf("the node's migrations: %v %v", files, err)
	}
	for i, file := range files {
		contents, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(strings.TrimPrefix(string(contents), "-- UP\n"), "-- DOWN")
		exec(t, db, up)
		sum := sha256.Sum256(contents)
		exec(t, db, `INSERT INTO migrations VALUES(?,?,?,?)`, i+1, filepath.Base(file), hex.EncodeToString(sum[:]), 1)
	}
	return path
}

func open(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// The addresses the node writes, checksummed as go-ethereum writes them.
const (
	payer     = "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"
	recipient = "0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359"
)

// sigOf is a 65-byte ticket signature made of b, and sigHex the same in hex.
func sigOf(b byte) []byte { return bytes.Repeat([]byte{b}, 65) }

func sigHex(b byte) string { return "0x" + strings.Repeat(fmt.Sprintf("%02x", b), 65) }

// txOf is the redemption transaction the node records for ticket b.
func txOf(b byte) string { return "0x" + strings.Repeat(fmt.Sprintf("%02x", b), 32) }

// win stores a winning ticket as the node does, settled at redeemedAt
// (RFC 3339, as the node writes it) with its transaction, or not yet when it
// is empty.
func win(t *testing.T, path string, sig byte, faceWei string, redeemedAt string) {
	t.Helper()
	face, _ := new(big.Int).SetString(faceWei, 10)
	var settled, tx any
	if redeemedAt != "" {
		settled, tx = redeemedAt, txOf(sig)
	}
	exec(t, open(t, path), `INSERT INTO winning_tickets(payer_address,recipient,face_value,win_prob,ticket_nonce,recipient_rand,
		recipient_rand_hash,sig,creation_round,creation_round_block_hash,params_expiration_block,enqueued_at,redeemed_at,tx_hash)
		VALUES(?,?,?,?,1,?,'0xhash',?,4000,'0xblock','123','2026-11-07T00:00:00Z',?,?)`,
		payer, recipient, face.Bytes(), []byte{1}, []byte{2}, sigOf(sig), settled, tx)
}

func TestReadsTheMigrationsTheNodeApplied(t *testing.T) {
	p, err := store.OpenPayments(nodeDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	got, err := p.Migrations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []types.Migration{
		{Version: 1, Filename: "001_initial.sql", SHA256: "02186f908213b9c9b41432e724691d72d721744b3feff9e8dc7c677921e4d0c6"},
		{Version: 2, Filename: "002_redemption_transactions.sql", SHA256: "2de819942e22a697c12b6a21b67a44f9ef2b6518f80f8bc65708dba6b109cfdd"},
		{Version: 3, Filename: "003_ticket_enqueue_time.sql", SHA256: "2151a98edb09677d3c66dee4b9346bc1eb6fa4b0ff4e288b37e7f557d2dba85b"},
		{Version: 4, Filename: "004_collateral_watermark.sql", SHA256: "36b1ec44e2edd3f290c96464d5fe098e5e56cd992a0914fc9a9b4f120b004642"},
		{Version: 5, Filename: "005_delivery_state.sql", SHA256: "fe4b087067b268333a09669866e92a9fa1497da989698f401de2547c02c218b9"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("migration %d: got %+v, want %+v", i+1, got[i], want[i])
		}
	}
}

func TestReadsEachSettledTicketsSignatureFaceValueAndTime(t *testing.T) {
	path := nodeDatabase(t)
	win(t, path, 1, "1000000000000000000", "2026-11-07T10:00:00.25Z")
	win(t, path, 2, "5", "") // not settled yet
	p, err := store.OpenPayments(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	got, err := p.Settled(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d redemptions, want the one settled", len(got))
	}
	r := got[0]
	if r.Sig != sigHex(1) || r.FaceValueWei.String() != "1000000000000000000" || r.Sender != payer || r.Recipient != recipient ||
		r.TxHash != txOf(1) || !r.SettledAt.Equal(time.Date(2026, 11, 7, 10, 0, 0, 250_000_000, time.UTC)) {
		t.Fatalf("got %+v", r)
	}
}

func TestReadsTicketsSettledSinceATimeToTheNanosecond(t *testing.T) {
	path := nodeDatabase(t)
	win(t, path, 1, "1", "2026-11-07T09:59:59.999999999Z")
	win(t, path, 2, "2", "2026-11-07T10:00:00Z")
	win(t, path, 3, "3", "2026-11-07T10:00:00.5Z")
	win(t, path, 4, "4", "2026-11-07T10:00:01Z")
	p, err := store.OpenPayments(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	got, err := p.Settled(context.Background(), time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	var sigs []string
	for _, r := range got {
		sigs = append(sigs, r.Sig)
	}
	if strings.Join(sigs, " ") != strings.Join([]string{sigHex(2), sigHex(3), sigHex(4)}, " ") {
		t.Fatalf("got %v, want the three settled at or after 10:00:00, in time order", sigs)
	}
}

func TestOpensTheDatabaseOnlyToRead(t *testing.T) {
	path := nodeDatabase(t)
	win(t, path, 1, "7", "2026-11-07T10:00:00Z")
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	p, err := store.OpenPayments(path)
	if err != nil {
		t.Fatalf("a read-only file: %v", err)
	}
	defer p.Close()
	if got, err := p.Settled(context.Background(), time.Time{}); err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestNeverCreatesADatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "payments.sqlite")
	if _, err := store.OpenPayments(path); err == nil {
		t.Fatal("opened a database that does not exist")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the reader created %s", path)
	}
}
