package runtime_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
)

// control serves file at GET /v1/usage, as fleet control would, and records
// what it was asked.
func control(t *testing.T, status int, file string) (*httptest.Server, *http.Request) {
	t.Helper()
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	asked := &http.Request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = *r
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, asked
}

const examples = "../../../../contracts/examples/"

func TestReadsAPageOfTheUsageLogAsTheOperator(t *testing.T) {
	srv, asked := control(t, http.StatusOK, examples+"valid/usage-feed-page.json")
	c := runtime.Control{API: srv.URL + "/", Token: "operator-token", HTTP: srv.Client()}
	page, next, err := c.Page(context.Background(), 40)
	if err != nil {
		t.Fatal(err)
	}
	if asked.URL.Path != "/v1/usage" || asked.URL.Query().Get("after") != "40" || asked.URL.Query().Get("limit") != "500" ||
		asked.Header.Get("Authorization") != "Bearer operator-token" {
		t.Fatalf("asked %s %s", asked.URL, asked.Header.Get("Authorization"))
	}
	if next != 42 || len(page) != 2 {
		t.Fatalf("got %d records, next after %d", len(page), next)
	}
	s := page[0]
	if s.Seq != 41 || s.RecordID != "relay-1:2f9c41d0a7b3" || s.OwnerID != "member:mbr_01" || s.ValueUSD != "0.75" ||
		s.DurationMs != 5_400_000 || !s.EndedAt.Equal(time.Date(2026, 11, 6, 11, 30, 0, 0, time.UTC)) {
		t.Fatalf("got %+v", s)
	}
}

func TestRefusesAnAnswerThatIsNotAPage(t *testing.T) {
	srv, _ := control(t, http.StatusOK, examples+"invalid/usage-feed-page.bad-nested-record.json")
	c := runtime.Control{API: srv.URL, Token: "t", HTTP: srv.Client()}
	if _, _, err := c.Page(context.Background(), 0); err == nil {
		t.Fatal("took a malformed page")
	}
}

func TestSaysWhyFleetControlRefused(t *testing.T) {
	path := t.TempDir() + "/error.json"
	if err := os.WriteFile(path, []byte(`{"error":"after \"x\" must be an entry's number, from 0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, _ := control(t, http.StatusBadRequest, path)
	c := runtime.Control{API: srv.URL, Token: "t", HTTP: srv.Client()}
	if _, _, err := c.Page(context.Background(), 0); err == nil || !strings.Contains(err.Error(), "must be an entry's number") ||
		!strings.Contains(err.Error(), "400") {
		t.Fatalf("got %v", err)
	}
}
