package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
)

func get(t *testing.T, url, token string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

// workedWeek books the plan's worked example in the week of 2 November 2026
// (a pot of 1 ETH; Alice $20, Bob $20, the operator's own servers $60), and
// closes it at 00:10 on the Monday after, at 15%.
func workedWeek(t *testing.T, s *store.Store) {
	t.Helper()
	ctx := context.Background()
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	var booked []types.Usage
	for i, o := range []struct{ owner, value string }{{"member:alice", "20"}, {"member:bob", "20"}, {"operator", "60"}} {
		u := usage(int64(i+1), o.owner)
		u.OwnerID, u.ValueUSD, u.EndedAt = o.owner, o.value, monday.Add(time.Hour)
		booked = append(booked, u)
	}
	if _, err := s.Book(ctx, booked, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BookRedemptions(ctx, []types.Redemption{{TicketID: "0xa", FaceValueWei: "400000000000000000", SettledAt: monday},
		{TicketID: "0xb", FaceValueWei: "600000000000000000", SettledAt: monday}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseWindow(ctx, types.WindowOf(monday), monday.AddDate(0, 0, 7).Add(10*time.Minute), "0.15"); err != nil {
		t.Fatal(err)
	}
}

func TestTheWorkedExampleReadsBackAsTheBatch(t *testing.T) {
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	srv, s := pool(t, monday)
	workedWeek(t, s)
	status, body := get(t, srv.URL+"/v1/windows/2026-11-02/batch", "operator-pool-token")
	if status != http.StatusOK {
		t.Fatalf("got %d: %s", status, body)
	}
	var got, want contracts.Batch
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("not a batch: %v: %s", err, body)
	}
	if err := json.Unmarshal([]byte(example(t, "valid/batch.json")), &want); err != nil {
		t.Fatal(err)
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("got  %s\nwant %s", gotJSON, wantJSON)
	}
}

func TestListsTheWindowsWithWhatIsBookedInEach(t *testing.T) {
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	srv, s := pool(t, monday) // now is the Wednesday of the week after
	workedWeek(t, s)
	status, body := get(t, srv.URL+"/v1/windows", "operator-pool-token")
	var list contracts.WindowList
	if status != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil {
		t.Fatalf("got %d: %s", status, body)
	}
	if len(list.Windows) != 2 {
		t.Fatalf("got %d windows: %s", len(list.Windows), body)
	}
	closed, open := list.Windows[0], list.Windows[1]
	if closed.Start != "2026-11-02T00:00:00Z" || closed.State != "closed" || closed.ClosedAt != "2026-11-09T00:10:00Z" ||
		closed.RedeemedWei != "1000000000000000000" || closed.UsageUSD != "100" || len(closed.Owners) != 3 ||
		closed.Owners[2].OwnerID != "operator" || closed.Owners[2].UsageUSD != "60" {
		t.Fatalf("the closed week: %+v", closed)
	}
	if open.Start != "2026-11-09T00:00:00Z" || open.End != "2026-11-16T00:00:00Z" || open.State != "open" || open.ClosedAt != "" ||
		open.RedeemedWei != "0" || open.UsageUSD != "0" || len(open.Owners) != 0 {
		t.Fatalf("the open week: %+v", open)
	}
}

func TestSaysWhenAWindowHasNoBatch(t *testing.T) {
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	srv, _ := pool(t, monday)
	for path, want := range map[string]int{
		"/v1/windows/2026-11-02/batch": http.StatusNotFound,   // not closed yet
		"/v1/windows/2026-11-03/batch": http.StatusBadRequest, // a Tuesday
		"/v1/windows/last-week/batch":  http.StatusBadRequest,
	} {
		status, body := get(t, srv.URL+path, "operator-pool-token")
		if status != want || !strings.Contains(body, `"error"`) {
			t.Errorf("%s: got %d: %s", path, status, body)
		}
	}
}

func TestOnlyTheOperatorReadsWindowsAndOnlyTheReaderDelivers(t *testing.T) {
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	srv, _ := pool(t, monday)
	for _, token := range []string{"", "reader-token"} {
		if status, _ := get(t, srv.URL+"/v1/windows", token); status != http.StatusUnauthorized {
			t.Errorf("windows with %q: got %d", token, status)
		}
	}
	if status, _ := post(t, srv.URL, "operator-pool-token", example(t, "valid/redemption-report.json")); status != http.StatusUnauthorized {
		t.Errorf("the operator delivered redemptions: got %d", status)
	}
}
