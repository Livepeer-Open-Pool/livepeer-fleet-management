package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// A transaction that holds the write lock for longer than SQLite's busy wait
// fails no other writer: writers take their turns, each waiting for as long
// as its own context allows, and reads go on meanwhile. On a busy disk,
// SQLite's own wait, which is not fair, left some writers out for all of it
// while others came and went (lfm-968).
func TestWritersTakeTurnsHoweverLongATransactionHoldsTheLock(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "control.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	before, _ := s.Revision(ctx)

	held, release, first := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		first <- s.change(ctx, func(*sql.Tx) error { close(held); <-release; return nil })
	}()
	<-held

	start := time.Now()
	if _, err := s.Revision(ctx); err != nil || time.Since(start) > time.Second {
		t.Errorf("a read while a transaction holds the write lock: %v, after %v", err, time.Since(start))
	}
	short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	if err := s.change(short, func(*sql.Tx) error { return nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a writer whose context ends while it waits: %v, want its context's end", err)
	}
	second := make(chan error, 1)
	go func() { second <- s.change(ctx, func(*sql.Tx) error { return nil }) }()
	time.Sleep(busyWait + time.Second)
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; err != nil {
		t.Fatalf("a writer that waited past SQLite's busy wait: %v", err)
	}
	if after, _ := s.Revision(ctx); after != before+2 {
		t.Errorf("the revision went from %d to %d; want both writers' changes", before, after)
	}
}
