package runtime_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/logging"
)

// feed is fleet control's usage log, changed by the test between ticks.
type feed struct {
	mu      sync.Mutex
	entries []types.Usage
	fail    error
}

func (f *feed) Page(_ context.Context, after int64) ([]types.Usage, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, 0, f.fail
	}
	var page []types.Usage
	next := after
	for _, e := range f.entries {
		if e.Seq > after {
			page, next = append(page, e), e.Seq
		}
	}
	return page, next, nil
}

func (f *feed) set(fn func(f *feed)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(b)
}

func (l *logs) wait(t *testing.T, n int) []map[string]any {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		l.mu.Lock()
		text := strings.TrimSpace(l.buf.String())
		l.mu.Unlock()
		var out []map[string]any
		for _, line := range strings.Split(text, "\n") {
			var rec map[string]any
			if json.Unmarshal([]byte(line), &rec) == nil {
				out = append(out, rec)
			}
		}
		if len(out) >= n {
			return out
		}
	}
	t.Fatalf("want %d log records, got %s", n, l.buf.String())
	return nil
}

func usage(seq int64, id string) types.Usage {
	return types.Usage{Seq: seq, RecordID: id, Kind: "requests", OwnerID: "member-a", StartedAt: time.Unix(0, 0).UTC(),
		EndedAt: time.Date(2026, 11, 2, 1, 0, 0, 0, time.UTC), Requests: 1, PriceUSD: "0.001", PriceUnit: "request", ValueUSD: "0.001"}
}

func TestCatchesUpNowAndAtEveryTick(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	f := &feed{entries: []types.Usage{usage(1, "a"), usage(2, "b")}}
	l := &logs{}
	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runtime.Run(ctx, s, f, runtime.Settings{SettleDelay: 10 * time.Minute, Commission: fixed("0.15")}, func() time.Time { return time.Time{} }, ticks, logging.New(l, "pool"))
	}()

	if got := l.wait(t, 1)[0]; got["event"] != "usage_booked" || got["records"] != 2.0 || got["after"] != 2.0 {
		t.Fatalf("got %v", got)
	}
	f.set(func(f *feed) { f.fail = errors.New("fleet control could not be reached") })
	ticks <- time.Now()
	if got := l.wait(t, 2)[1]; got["event"] != "usage_read_failed" || got["level"] != "WARN" {
		t.Fatalf("got %v", got)
	}
	f.set(func(f *feed) { f.fail = nil; f.entries = append(f.entries, usage(3, "c")) })
	ticks <- time.Now()
	if got := l.wait(t, 3)[2]; got["records"] != 1.0 || got["after"] != 3.0 {
		t.Fatalf("got %v", got)
	}
	ticks <- time.Now() // nothing new: nothing logged
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := l.wait(t, 3); len(got) != 3 {
		t.Fatalf("logged a tick with nothing new: %v", got)
	}
}

func TestClosesEachWindowThatIsDueAndSaysWhatItPays(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	f := &feed{entries: []types.Usage{usage(1, "a")}}
	var mu sync.Mutex
	now := monday.Add(time.Hour)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	l := &logs{}
	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	settings := runtime.Settings{CountsFrom: monday, SettleDelay: 10 * time.Minute, Commission: fixed("0.15")}
	go func() { done <- runtime.Run(ctx, s, f, settings, clock, ticks, logging.New(l, "pool")) }()
	if got := l.wait(t, 1)[0]; got["event"] != "usage_booked" {
		t.Fatalf("got %v", got)
	}
	mu.Lock()
	now = monday.AddDate(0, 0, 7).Add(10 * time.Minute)
	mu.Unlock()
	ticks <- time.Now()
	got := l.wait(t, 2)[1]
	if got["event"] != "window_closed" || got["window"] != "2026-11-02" || got["usage_usd"] != "0.001" || got["pot_wei"] != "0" ||
		got["lines"] != 1.0 || got["carried_out_wei"] != "0" {
		t.Fatalf("got %v", got)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestAWindowClosesAtTheCommissionInForceWhenItCloses(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "pool.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	now, commission := monday.AddDate(0, 0, 7).Add(10*time.Minute), "0.15"
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	inForce := func(context.Context) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		return commission, nil
	}
	l := &logs{}
	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	settings := runtime.Settings{CountsFrom: monday, SettleDelay: 10 * time.Minute, Commission: inForce}
	go func() { done <- runtime.Run(ctx, s, &feed{}, settings, clock, ticks, logging.New(l, "pool")) }()
	l.wait(t, 1)

	// The operator changes the commission; the next week closes at it.
	mu.Lock()
	now, commission = monday.AddDate(0, 0, 14).Add(10*time.Minute), "0.2"
	mu.Unlock()
	ticks <- time.Now()
	l.wait(t, 2)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	for week, want := range map[int]string{0: "0.15", 1: "0.2"} {
		b, _, err := s.Batch(context.Background(), types.WindowOf(monday.AddDate(0, 0, 7*week)))
		if err != nil || b.Commission != want {
			t.Errorf("week %d closed at %q, %v; want %s", week, b.Commission, err, want)
		}
	}
}

func fixed(commission string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return commission, nil }
}
