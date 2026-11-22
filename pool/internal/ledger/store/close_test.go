package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const eth = "000000000000000000"

// closeWindow closes w at 15% commission, for tests about what is booked
// around a close.
func closeWindow(ctx context.Context, s *store.Store, w types.Window, at time.Time) error {
	_, err := s.CloseWindow(ctx, w, at, "0.15")
	return err
}

func used(seq int64, owner, value string, ended time.Time) types.Usage {
	u := record(seq, fmt.Sprintf("%s-%d", owner, seq), ended)
	u.OwnerID, u.ValueUSD = owner, value
	return u
}

func ticket(id string, wei string, settled time.Time) types.Redemption {
	r := redemption(id, settled)
	r.FaceValueWei = wei
	return r
}

func TestClosingAWindowWritesTheBatchTheRuleGives(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	week := types.WindowOf(monday)
	if _, err := s.Book(ctx, []types.Usage{used(1, "member:alice", "12.5", monday.Add(time.Hour)),
		used(2, "member:alice", "7.5", monday.Add(2*time.Hour)), used(3, "member:bob", "20", monday.Add(3*time.Hour)),
		used(4, "operator", "60", monday.Add(4*time.Hour))}, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BookRedemptions(ctx, []types.Redemption{ticket("a", "4"+eth[1:], monday.Add(time.Hour)),
		ticket("b", "6"+eth[1:], monday.Add(5*time.Hour))}); err != nil {
		t.Fatal(err)
	}
	closedAt := week.End.Add(10 * time.Minute)
	b, err := s.CloseWindow(ctx, week, closedAt, "0.15")
	if err != nil {
		t.Fatal(err)
	}
	want := types.Batch{PotWei: "1" + eth, CarriedInWei: "0", Commission: "0.15", CommissionWei: "15" + eth[2:],
		PayableWei: "85" + eth[2:], UsageUSD: "100", RemainderWei: "0", CarriedOutWei: "0", Lines: []types.Line{
			{OwnerID: "member:alice", UsageUSD: "20", PaymentWei: "17" + eth[2:], Paid: true},
			{OwnerID: "member:bob", UsageUSD: "20", PaymentWei: "17" + eth[2:], Paid: true},
			{OwnerID: "operator", UsageUSD: "60", PaymentWei: "51" + eth[2:], Paid: false},
		}}
	if fmt.Sprint(b) != fmt.Sprint(want) {
		t.Fatalf("got  %+v\nwant %+v", b, want)
	}
	kept, at, err := s.Batch(ctx, week)
	if err != nil || fmt.Sprint(kept) != fmt.Sprint(want) || !at.Equal(closedAt) {
		t.Fatalf("kept %+v at %s, %v", kept, at, err)
	}
}

func TestAWindowClosesOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	week := types.WindowOf(monday)
	first, second := open(t, path), open(t, path)
	if _, err := first.Book(ctx, []types.Usage{used(1, "member:alice", "1", monday)}, 1); err != nil {
		t.Fatal(err)
	}
	// Two closers at once, as a pool restarted mid-close might be.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, s := range []*store.Store{first, second} {
		wg.Go(func() { _, errs[i] = s.CloseWindow(ctx, week, week.End, "0.15") })
	}
	wg.Wait()
	closed, refused := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			closed++
		case errors.Is(err, store.ErrClosed):
			refused++
		default:
			t.Fatal(err)
		}
	}
	if closed != 1 || refused != 1 {
		t.Fatalf("closed %d times, refused %d", closed, refused)
	}
	if _, err := first.CloseWindow(ctx, week, week.End, "0.15"); !errors.Is(err, store.ErrClosed) {
		t.Fatalf("again: %v", err)
	}
}

func TestAPotWithNoUsageCarriesIntoTheNextWindow(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	week, next := types.WindowOf(monday), types.WindowOf(monday.AddDate(0, 0, 7))
	if _, err := s.BookRedemptions(ctx, []types.Redemption{ticket("a", "1"+eth, monday.Add(time.Hour))}); err != nil {
		t.Fatal(err)
	}
	b, err := s.CloseWindow(ctx, week, week.End, "0.15")
	if err != nil || b.CarriedOutWei != "1"+eth || len(b.Lines) != 0 {
		t.Fatalf("the first week: %+v, %v", b, err)
	}
	if _, err := s.Book(ctx, []types.Usage{used(1, "member:alice", "1", next.Start.Add(time.Hour))}, 1); err != nil {
		t.Fatal(err)
	}
	b, err = s.CloseWindow(ctx, next, next.End, "0.15")
	if err != nil || b.CarriedInWei != "1"+eth || b.PotWei != "1"+eth || b.Lines[0].PaymentWei != "85"+eth[2:] {
		t.Fatalf("the next week: %+v, %v", b, err)
	}
}

func TestClosesOnlyTheWindowAfterTheLastOneClosed(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	week := types.WindowOf(monday)
	later := types.WindowOf(monday.AddDate(0, 0, 14))
	if err := closeWindow(ctx, s, week, week.End); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseWindow(ctx, later, later.End, "0.15"); err == nil || !strings.Contains(err.Error(), "before") {
		t.Fatalf("skipped a window: %v", err)
	}
}

// TestACloseStoppedMidwayLeavesNothingBehind: a close that fails after
// writing part of its batch, as one stopped midway does, leaves the window
// open with no batch; started again, the pool closes it into the whole batch.
func TestACloseStoppedMidwayLeavesNothingBehind(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	week := types.WindowOf(monday)
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Book(ctx, []types.Usage{used(1, "member:alice", "1", monday.Add(time.Hour)),
		used(2, "member:bob", "3", monday.Add(time.Hour))}, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BookRedemptions(ctx, []types.Redemption{ticket("a", "1"+eth, monday.Add(time.Hour))}); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	written := func() int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM windows) + (SELECT count(*) FROM batches) +
			(SELECT count(*) FROM batch_lines)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// The close stops at Bob's line: the window, the batch and Alice's line
	// are written by then.
	if _, err := db.Exec(`CREATE TRIGGER stop BEFORE INSERT ON batch_lines WHEN NEW.owner_id = 'member:bob'
		BEGIN SELECT RAISE(ABORT, 'the pool stopped'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseWindow(ctx, week, week.End, "0.15"); err == nil || !strings.Contains(err.Error(), "the pool stopped") {
		t.Fatalf("the close was not stopped: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TRIGGER stop`); err != nil {
		t.Fatal(err)
	}
	if n := written(); n != 0 {
		t.Fatalf("the stopped close left %d rows behind", n)
	}

	// Started again, the pool finds the week open, and closes it whole:
	// 1 ETH less 15%, shared $1 to $3.
	s = open(t, path)
	if _, ok, err := s.LastClosed(ctx); err != nil || ok {
		t.Fatalf("a window closed: %v, %v", ok, err)
	}
	b, err := s.CloseWindow(ctx, week, week.End, "0.15")
	if err != nil {
		t.Fatal(err)
	}
	want := types.Batch{PotWei: "1" + eth, CarriedInWei: "0", Commission: "0.15", CommissionWei: "15" + eth[2:],
		PayableWei: "85" + eth[2:], UsageUSD: "4", RemainderWei: "0", CarriedOutWei: "0", Lines: []types.Line{
			{OwnerID: "member:alice", UsageUSD: "1", PaymentWei: "2125" + eth[4:], Paid: true},
			{OwnerID: "member:bob", UsageUSD: "3", PaymentWei: "6375" + eth[4:], Paid: true},
		}}
	if fmt.Sprint(b) != fmt.Sprint(want) {
		t.Fatalf("got  %+v\nwant %+v", b, want)
	}
	if n := written(); n != 4 {
		t.Fatalf("the close wrote %d rows; want the window, the batch and two lines", n)
	}
}

// TestNothingBookedDuringACloseIsLost: records booked while their window
// closes are either in its batch or in the next window, never neither.
func TestNothingBookedDuringACloseIsLost(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	booker, closer := open(t, path), open(t, path)
	week, next := types.WindowOf(monday), types.WindowOf(monday.AddDate(0, 0, 7))
	const records = 200
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := int64(1); i <= records; i++ {
			if _, err := booker.Book(ctx, []types.Usage{used(i, "member:alice", "1", monday.Add(time.Hour))}, i); err != nil {
				t.Error(err)
				return
			}
		}
	})
	var b types.Batch
	wg.Go(func() {
		time.Sleep(time.Millisecond) // let some records in first
		// The booker can keep the database busy for longer than the store
		// waits, on a slow machine: that close fails, and the pool tries it
		// again at its next tick, as this does (lfm-yoz).
		for try := 1; ; try++ {
			var err error
			b, err = closer.CloseWindow(ctx, week, week.End, "0.15")
			if err == nil {
				return
			}
			if !busy(err) || try == 10 {
				t.Errorf("closing, try %d: %v", try, err)
				return
			}
		}
	})
	wg.Wait()
	late, err := booker.Booked(ctx, next)
	if err != nil {
		t.Fatal(err)
	}
	if atoi(t, b.UsageUSD)+len(late) != records {
		t.Fatalf("the batch counted %s and the next week holds %d; want %d together", b.UsageUSD, len(late), records)
	}
}

// busy says SQLite found the database locked for longer than the store waits.
func busy(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code()&0xff == sqlite3.SQLITE_BUSY
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	var n int
	if _, err := fmt.Sscan(s, &n); err != nil {
		t.Fatalf("%q: %v", s, err)
	}
	return n
}
