package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	settingstypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

// One store's transaction that holds the pool's database for longer than
// SQLite's busy wait fails no other store's write: the stores take their
// turns, each writer waiting for as long as its own context allows, and
// reads go on meanwhile. With a pool of connections each, SQLite's own wait,
// which is not fair, failed some writers after all of it while others came
// and went (lfm-0rj).
func TestTheStoresTakeTurnsToWriteHoweverLongOneHoldsTheDatabase(t *testing.T) {
	first := settingstypes.Settings{Commission: "0.15", BatchesNeedApproval: true}
	s, err := openStores(filepath.Join(t.TempDir(), "pool.sqlite"), first, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()

	held, release, changed := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		_, err := s.settings.Change(ctx, settingstypes.Settings{Commission: "0.2"}, time.Now(),
			func(*sql.Tx, settingstypes.Settings) error { close(held); <-release; return nil })
		changed <- err
	}()
	<-held

	start := time.Now()
	if _, err := s.ledger.Cursor(ctx); err != nil || time.Since(start) > time.Second {
		t.Errorf("a read while another store's transaction holds the database: %v, after %v", err, time.Since(start))
	}
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if _, err := s.ledger.Book(short, nil, 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a writer whose context ends while it waits: %v, want its context's end", err)
	}
	booked := make(chan error, 1)
	go func() { _, err := s.ledger.Book(ctx, nil, 7); booked <- err }()
	time.Sleep(database.BusyWait + time.Second)
	close(release)
	if err := <-changed; err != nil {
		t.Fatal(err)
	}
	if err := <-booked; err != nil {
		t.Fatalf("another store's writer that waited past SQLite's busy wait: %v", err)
	}
	if after, err := s.ledger.Cursor(ctx); err != nil || after != 7 {
		t.Errorf("the ledger's cursor is %d (%v); want 7, booked once the settings changed", after, err)
	}
}
