package runtime_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

// pool serves the pool's API over a fresh ledger that counts from countsFrom.
func pool(t *testing.T, countsFrom time.Time) (*httptest.Server, *store.Store) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("reader-token"))
	operator := sha256.Sum256([]byte("operator-pool-token"))
	api := runtime.API{Ledger: s, ReaderTokenSHA256: hex.EncodeToString(sum[:]), OperatorTokenSHA256: hex.EncodeToString(operator[:]),
		CountsFrom: countsFrom, Now: func() time.Time { return countsFrom.AddDate(0, 0, 9) },
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	return srv, s
}

func post(t *testing.T, url, token, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url+"/v1/redemptions", strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(answer)
}

func example(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(examples + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The valid example holds two redemptions, settled on Friday 6 November 2026.
var friday = time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)

func TestTheReaderDeliversRedemptionsEachKeptOnce(t *testing.T) {
	srv, s := pool(t, friday)
	report := example(t, "valid/redemption-report.json")
	for range 2 {
		if status, answer := post(t, srv.URL, "reader-token", report); status != http.StatusNoContent {
			t.Fatalf("got %d: %s", status, answer)
		}
	}
	got, err := s.Redemptions(context.Background(), types.WindowOf(friday))
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].NodeID != "us-east-1" || got[0].FaceValueWei != "400000000000" || !got[0].SettledAt.Equal(friday.Add(12*time.Hour+5*time.Second)) {
		t.Fatalf("got %+v", got[0])
	}
}

func TestBooksNoRedemptionFromBeforeThePoolStarted(t *testing.T) {
	srv, s := pool(t, friday.AddDate(0, 0, 1))
	if status, answer := post(t, srv.URL, "reader-token", example(t, "valid/redemption-report.json")); status != http.StatusNoContent {
		t.Fatalf("got %d: %s", status, answer)
	}
	if got, _ := s.Redemptions(context.Background(), types.WindowOf(friday)); len(got) != 0 {
		t.Fatalf("booked %+v", got)
	}
}

func TestOnlyTheReaderDeliversRedemptions(t *testing.T) {
	srv, s := pool(t, friday)
	for _, token := range []string{"", "operator-token"} {
		status, answer := post(t, srv.URL, token, example(t, "valid/redemption-report.json"))
		if status != http.StatusUnauthorized || !strings.Contains(answer, `"error"`) {
			t.Fatalf("token %q: got %d: %s", token, status, answer)
		}
	}
	if got, _ := s.Redemptions(context.Background(), types.WindowOf(friday)); len(got) != 0 {
		t.Fatalf("booked %+v", got)
	}
}

func TestRefusesABodyThatIsNotARedemptionReport(t *testing.T) {
	srv, _ := pool(t, friday)
	status, answer := post(t, srv.URL, "reader-token", example(t, "invalid/redemption-report.face-value-as-number.json"))
	if status != http.StatusBadRequest || !strings.Contains(answer, "face_value_wei") {
		t.Fatalf("got %d: %s", status, answer)
	}
}

func TestSaysItIsServing(t *testing.T) {
	srv, _ := pool(t, friday)
	res, err := http.Get(srv.URL + "/healthz")
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("got %v, %v", res, err)
	}
}
