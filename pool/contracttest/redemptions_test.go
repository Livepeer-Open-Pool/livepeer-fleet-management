//go:build contract

// Package contracttest runs the pool's parts against what they read: the
// pinned node's payments database, created by the node itself, and a fleet
// control built from this checkout.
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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	ledgerruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
	ledgerstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	readerruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/service"
	paymentsstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/store"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

// nodeImage is the pinned node's image, as dev/compose.yaml names it.
func nodeImage(t *testing.T) string {
	t.Helper()
	compose, err := os.ReadFile("../../dev/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	image := regexp.MustCompile(`image: (ghcr\.io/livepeer/node:(?:v\d+\.\d+\.\d+|sha-[0-9a-f]{40}))`).FindSubmatch(compose)
	if image == nil {
		t.Fatal("dev/compose.yaml names no pinned node image")
	}
	return string(image[1])
}

// nodeDatabase has the pinned node create its payments database with its own
// migrations, as `livepeer orchestrator redemptions` does.
func nodeDatabase(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "payments.sqlite")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Rootless Docker maps the container's root to this user; rootful
	// Docker runs it as this user directly.
	user := strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
	if info, err := exec.Command("docker", "info", "--format", "{{.SecurityOptions}}").Output(); err == nil && strings.Contains(string(info), "rootless") {
		user = "0:0"
	}
	out, err := exec.Command("docker", "run", "--rm", "--user", user, "-v", dir+":/data", nodeImage(t),
		"orchestrator", "redemptions", "--network", "offchain", "--config", "", "--data-dir", "/data",
		"--redeemer-db", "/data/payments.sqlite").CombinedOutput()
	if err != nil {
		t.Fatalf("the node could not create its database: %v\n%s", err, out)
	}
	return path
}

// win stores a ticket the node redeemed, as the node stores it.
func win(t *testing.T, path string, sig byte, faceWei int64, settledAt time.Time) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO winning_tickets(payer_address,recipient,face_value,win_prob,ticket_nonce,recipient_rand,
		recipient_rand_hash,sig,creation_round,creation_round_block_hash,params_expiration_block,enqueued_at,redeemed_at,tx_hash)
		VALUES('0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed','0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359',?,?,1,?,'0xhash',?,4000,
		'0xblock','123',?,?,?)`,
		big.NewInt(faceWei).Bytes(), []byte{1}, []byte{2}, bytes.Repeat([]byte{sig}, 65), settledAt.Format(time.RFC3339Nano),
		settledAt.UTC().Format(time.RFC3339Nano), "0x"+strings.Repeat(fmt.Sprintf("%02x", sig), 32))
	if err != nil {
		t.Fatal(err)
	}
}

// read runs the redemption reader against the node's database, delivering
// to the pool at url, until the pool has taken one more delivery.
func read(t *testing.T, path, url string, deliveries *atomic.Int64) {
	t.Helper()
	payments, err := paymentsstore.OpenPayments(path)
	if err != nil {
		t.Fatal(err)
	}
	defer payments.Close()
	pool := readerruntime.Pool{API: url, Token: "reader-token", NodeID: "us-east-1", HTTP: &http.Client{Timeout: 10 * time.Second}}
	// Counted before the reader starts: one that delivers at once is not
	// taken for a delivery that was already there.
	before := deliveries.Load()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- readerruntime.Run(ctx, service.NewReader(payments), pool, nil, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("the reader stopped: %v", err)
		}
	}()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if deliveries.Load() > before {
			return
		}
	}
	t.Fatal("the reader delivered nothing to the pool")
}

// TestTheNodesSettledTicketsReachTheLedger: the pinned node's own database,
// read by the redemption reader, delivered to the pool's API, booked once.
func TestTheNodesSettledTicketsReachTheLedger(t *testing.T) {
	path := nodeDatabase(t)
	monday := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	win(t, path, 1, 999, monday.Add(-time.Hour)) // before the pool counts
	win(t, path, 2, 400_000_000_000, monday.Add(time.Hour+123456789))
	win(t, path, 3, 600_000_000_000, monday.Add(26*time.Hour))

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

	week := types.WindowOf(monday)
	read(t, path, srv.URL, &deliveries)
	read(t, path, srv.URL, &deliveries) // a reader started again sends everything again
	got, err := ledger.Redemptions(context.Background(), week)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].TicketID != "0x"+strings.Repeat("02", 65) || got[0].FaceValueWei != "400000000000" || got[0].NodeID != "us-east-1" ||
		!got[0].SettledAt.Equal(monday.Add(time.Hour+123456789)) || got[1].FaceValueWei != "600000000000" {
		t.Fatalf("got %+v", got)
	}
	if before, _ := ledger.Redemptions(context.Background(), types.WindowOf(monday.Add(-time.Hour))); len(before) != 0 {
		t.Fatalf("booked a ticket from before the pool counts: %+v", before)
	}

	// The week closes into the batch the rule gives: a pot of 0.000001 ETH
	// (400,000,000,000 + 600,000,000,000 wei), 15% commission, shared by
	// what each owner's servers served: Alice $1, the operator's own $3.
	usage := func(seq int64, owner, value string) types.Usage {
		return types.Usage{Seq: seq, RecordID: fmt.Sprint("r", seq), Kind: "requests", OwnerID: owner, StartedAt: monday,
			EndedAt: monday.Add(2 * time.Hour), Requests: 1, PriceUSD: value, PriceUnit: "request", ValueUSD: value}
	}
	if _, err := ledger.Book(context.Background(), []types.Usage{usage(1, "member:alice", "1"), usage(2, "operator", "3")}, 2); err != nil {
		t.Fatal(err)
	}
	b, err := ledger.CloseWindow(context.Background(), week, week.End.Add(10*time.Minute), "0.15")
	if err != nil {
		t.Fatal(err)
	}
	if b.PotWei != "1000000000000" || b.PayableWei != "850000000000" || len(b.Lines) != 2 ||
		b.Lines[0].OwnerID != "member:alice" || b.Lines[0].PaymentWei != "212500000000" || !b.Lines[0].Paid ||
		b.Lines[1].PaymentWei != "637500000000" || b.Lines[1].Paid || b.RemainderWei != "0" {
		t.Fatalf("the batch: %+v", b)
	}
}
