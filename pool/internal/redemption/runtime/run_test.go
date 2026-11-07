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

func TestLogsEachRedemptionReadAndStopsOnAnUntestedDatabase(t *testing.T) {
	p := &payments{migrations: types.TestedMigrations, tickets: []types.Redemption{
		{Sig: "0x01", FaceValueWei: big.NewInt(1_000_000_000_000_000_000), SettledAt: time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)},
	}}
	l := &logs{}
	ticks := make(chan time.Time)
	done := make(chan error, 1)
	go func() {
		done <- runtime.Run(context.Background(), service.NewReader(p), ticks, logging.New(l, "pool-redemption-reader"))
	}()

	got := waitFor(t, l, 1)[0]
	if got["event"] != "redemption_settled" || got["sig"] != "0x01" || got["face_value_wei"] != "1000000000000000000" ||
		got["settled_at"] != "2026-11-07T10:00:00Z" {
		t.Fatalf("got %v", got)
	}

	p.set(func(p *payments) { p.fail = errors.New("database is locked") })
	ticks <- time.Now()
	if got := waitFor(t, l, 2)[1]; got["event"] != "read_failed" || got["level"] != "WARN" {
		t.Fatalf("a failed read is retried at the next tick: got %v", got)
	}

	p.set(func(p *payments) {
		p.fail = nil
		p.migrations = append(append([]types.Migration(nil), types.TestedMigrations...),
			types.Migration{Version: 4, Filename: "004_more.sql", SHA256: strings.Repeat("0", 64)})
	})
	ticks <- time.Now()
	if err := <-done; !errors.Is(err, service.ErrUntestedMigrations) {
		t.Fatalf("got %v", err)
	}
	if got := waitFor(t, l, 3)[2]; got["event"] != "untested_migrations" || got["level"] != "ERROR" {
		t.Fatalf("got %v", got)
	}
}
