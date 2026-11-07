package audit_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

// domain is another part of the pool, with its own handle on the database,
// writing an entry in its own transaction.
func domain(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func open(t *testing.T, path string) *audit.Log {
	t.Helper()
	l, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func entry(i int) audit.Entry {
	return audit.Entry{At: noon.Add(time.Duration(i) * time.Minute), Actor: "ops@open-pool.com", Action: "terms.publish",
		Subject: fmt.Sprintf("global %d", i), Detail: ""}
}

func TestAnEntryCommitsOrRollsBackWithTheChangeItRecords(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	open(t, path)
	db := domain(t, path)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.Write(ctx, tx, entry(1)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	tx, _ = db.BeginTx(ctx, nil)
	if err := audit.Write(ctx, tx, entry(2)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	l := open(t, path) // as after a restart
	entries, next, err := l.Page(ctx, 0, 10)
	want := entry(2)
	want.Seq = 1
	if err != nil || next != 0 || !reflect.DeepEqual(entries, []audit.Entry{want}) {
		t.Fatalf("got %+v, %d, %v\nwant %+v", entries, next, err, want)
	}

	// An entry the log cannot read back is refused.
	tx, _ = db.BeginTx(ctx, nil)
	defer tx.Rollback()
	for name, e := range map[string]audit.Entry{
		"no actor":      {At: noon, Action: "terms.publish"},
		"an odd action": {At: noon, Actor: "ops@open-pool.com", Action: "Publish terms"},
		"no time":       {Actor: "ops@open-pool.com", Action: "terms.publish"},
	} {
		if err := audit.Write(ctx, tx, e); err == nil {
			t.Errorf("%s: written", name)
		}
	}
}

func TestTheLogIsReadNewestFirstAPageAtATime(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	l := open(t, path)
	db := domain(t, path)
	for i := 1; i <= 5; i++ {
		tx, _ := db.BeginTx(ctx, nil)
		if err := audit.Write(ctx, tx, entry(i)); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	seqs := func(entries []audit.Entry) []int64 {
		out := []int64{}
		for _, e := range entries {
			out = append(out, e.Seq)
		}
		return out
	}
	first, next, err := l.Page(ctx, 0, 2)
	if err != nil || !reflect.DeepEqual(seqs(first), []int64{5, 4}) || next != 4 {
		t.Fatalf("first: %v, %d, %v", seqs(first), next, err)
	}
	second, next, _ := l.Page(ctx, next, 2)
	if !reflect.DeepEqual(seqs(second), []int64{3, 2}) || next != 2 {
		t.Fatalf("second: %v, %d", seqs(second), next)
	}
	last, next, _ := l.Page(ctx, next, 2)
	if !reflect.DeepEqual(seqs(last), []int64{1}) || next != 0 {
		t.Fatalf("last: %v, %d", seqs(last), next)
	}
}

func TestAnActionElsewhereIsRecordedOnItsOwn(t *testing.T) {
	ctx := context.Background()
	l := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	e := audit.Entry{At: noon, Actor: "ops@open-pool.com", Action: "fleet.call", Subject: "POST /v1/servers/gpu-1/retire"}
	if err := l.Record(ctx, e); err != nil {
		t.Fatal(err)
	}
	if err := l.Record(ctx, audit.Entry{At: noon, Action: "fleet.call"}); err == nil {
		t.Fatal("recorded an entry with no actor")
	}
	entries, _, err := l.Page(ctx, 0, 10)
	e.Seq = 1
	if err != nil || !reflect.DeepEqual(entries, []audit.Entry{e}) {
		t.Fatalf("%+v, %v", entries, err)
	}
}
