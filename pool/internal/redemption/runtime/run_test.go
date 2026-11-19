package runtime_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/logging"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"
)

// payments stands in for the node's database, which a test changes between ticks.
type payments struct {
	mu         sync.Mutex
	migrations []types.Migration
	tickets    []types.Redemption
	fail       error
}

func (p *payments) Migrations(context.Context) ([]types.Migration, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.migrations, p.fail
}

func (p *payments) Settled(context.Context, time.Time) ([]types.Redemption, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tickets, nil
}

func (p *payments) set(f func(p *payments)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(p)
}

// logs is a log the test reads while the reader writes it.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(b)
}

func (l *logs) events() []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(l.buf.String()), "\n") {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) == nil {
			out = append(out, rec)
		}
	}
	return out
}

// waitFor waits for the reader's log to hold n events.
func waitFor(t *testing.T, l *logs, n int) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if got := l.events(); len(got) >= n {
			return got
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("got %v, want %d events", l.events(), n)
	return nil
}

// ledger stands in for the pool's ledger: it keeps what it is given, refuses
// a ticket named 0xbad, and fails when the test says.
type ledger struct {
	mu   sync.Mutex
	got  []string
	fail error
}

func (l *ledger) Refuses(r types.Redemption) error {
	if r.Sig == "0xbad" {
		return errors.New("not a ticket signature")
	}
	return nil
}

func (l *ledger) Deliver(_ context.Context, rs []types.Redemption) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fail != nil {
		return l.fail
	}
	for _, r := range rs {
		l.got = append(l.got, r.Sig)
	}
	return nil
}

func (l *ledger) set(f func(l *ledger)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f(l)
}

func (l *ledger) received() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.got, " ")
}

func ticket(sig string, sec int) types.Redemption {
	return types.Redemption{Sig: sig, FaceValueWei: big.NewInt(1_000_000_000_000_000_000), SettledAt: time.Date(2026, 11, 7, 10, 0, sec, 0, time.UTC)}
}

func events(records []map[string]any) string {
	var out []string
	for _, r := range records {
		out = append(out, r["event"].(string))
	}
	return strings.Join(out, " ")
}

func TestDeliversWhatItReadsUntilThePoolHasIt(t *testing.T) {
	p := &payments{migrations: types.TestedMigrations, tickets: []types.Redemption{ticket("0xa", 0)}}
	l := &ledger{}
	logs := &logs{}
	ticks := make(chan time.Time)
	done := make(chan error, 1)
	go func() {
		done <- runtime.Run(context.Background(), service.NewReader(p), l, ticks, logging.New(logs, "pool-redemption-reader"))
	}()

	got := waitFor(t, logs, 2)
	if got[0]["event"] != "redemption_settled" || got[0]["sig"] != "0xa" || got[0]["face_value_wei"] != "1000000000000000000" ||
		got[0]["settled_at"] != "2026-11-07T10:00:00Z" || got[1]["event"] != "redemptions_delivered" || got[1]["redemptions"] != 1.0 {
		t.Fatalf("got %v", got)
	}

	// The pool cannot be reached: what was read waits for the next tick.
	l.set(func(l *ledger) { l.fail = errors.New("the pool's ledger: connection refused") })
	p.set(func(p *payments) { p.tickets = append(p.tickets, ticket("0xb", 1)) })
	ticks <- time.Now()
	if got := waitFor(t, logs, 4); events(got[2:]) != "redemption_settled redemptions_undelivered" || got[3]["level"] != "WARN" ||
		got[3]["pending"] != 1.0 {
		t.Fatalf("got %v", got[2:])
	}
	l.set(func(l *ledger) { l.fail = nil })
	ticks <- time.Now()
	if got := waitFor(t, logs, 5); got[4]["event"] != "redemptions_delivered" || l.received() != "0xa 0xb" {
		t.Fatalf("got %v; the pool has %s", got[4], l.received())
	}

	// A ticket the contract refuses is logged and set aside, not retried.
	p.set(func(p *payments) { p.tickets = append(p.tickets, ticket("0xbad", 2)) })
	ticks <- time.Now()
	if got := waitFor(t, logs, 7); events(got[5:]) != "redemption_settled redemption_refused" || got[6]["level"] != "ERROR" {
		t.Fatalf("got %v", got[5:])
	}

	p.set(func(p *payments) {
		p.migrations = append(append([]types.Migration(nil), types.TestedMigrations...),
			types.Migration{Version: 4, Filename: "004_more.sql", SHA256: strings.Repeat("0", 64)})
	})
	ticks <- time.Now()
	if err := <-done; !errors.Is(err, service.ErrUntestedMigrations) {
		t.Fatalf("got %v", err)
	}
	if got := waitFor(t, logs, 8); got[7]["event"] != "untested_migrations" || got[7]["level"] != "ERROR" || l.received() != "0xa 0xb" {
		t.Fatalf("got %v; the pool has %s", got[7], l.received())
	}
}

// The reader keeps count of what it did, for its metrics to read: what it
// delivered, what waits for the pool, what the contract refused, and when
// it last read the node's database.
func TestTheReaderKeepsCountOfWhatItDid(t *testing.T) {
	p := &payments{migrations: types.TestedMigrations, tickets: []types.Redemption{ticket("0xa", 0), ticket("0xbad", 1)}}
	l := &ledger{}
	logs := &logs{}
	ticks := make(chan time.Time)
	progress := &runtime.Progress{}
	go func() {
		_ = runtime.RunWith(context.Background(), service.NewReader(p), l, ticks, logging.New(logs, "pool-redemption-reader"), progress)
	}()
	waitFor(t, logs, 4) // two settled, one refused, one delivered
	if got := progress.Read(); got.Delivered != 1 || got.Refused != 1 || got.Pending != 0 || got.LastRead.IsZero() || got.ReadFailures != 0 {
		t.Fatalf("after the first pass: %+v", got)
	}

	// The pool cannot be reached: the next ticket waits.
	l.set(func(l *ledger) { l.fail = errors.New("the pool's ledger: connection refused") })
	p.set(func(p *payments) { p.tickets = append(p.tickets, ticket("0xb", 2)) })
	ticks <- time.Now()
	waitFor(t, logs, 6)
	if got := progress.Read(); got.Delivered != 1 || got.Pending != 1 {
		t.Fatalf("with the pool down: %+v", got)
	}
}
