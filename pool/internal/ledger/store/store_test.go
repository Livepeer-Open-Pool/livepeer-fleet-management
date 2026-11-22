package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

var monday = time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)

func record(seq int64, id string, ended time.Time) types.Usage {
	return types.Usage{Seq: seq, RecordID: id, Kind: "requests", RelayID: "relay-1", ServerID: "gpu-1", DeploymentID: "chat",
		OwnerID: "member-a", StartedAt: ended.Add(-time.Minute), EndedAt: ended, Requests: 3, PriceUSD: "0.001",
		PriceUnit: "request", ValueUSD: "0.003"}
}

func open(t *testing.T, path string) *store.Store {
	t.Helper()
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ids(us []types.Usage) []string {
	var out []string
	for _, u := range us {
		out = append(out, u.RecordID)
	}
	return out
}

func TestKeepsOneCopyOfEachRecordAndMovesTheCursorWithIt(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	if after, err := s.Cursor(ctx); err != nil || after != 0 {
		t.Fatalf("a new ledger starts at the log's beginning: %d, %v", after, err)
	}
	page := []types.Usage{record(1, "a", monday.Add(time.Hour)), record(2, "b", monday.Add(2*time.Hour))}
	if added, err := s.Book(ctx, page, 2); err != nil || added != 2 {
		t.Fatalf("got %d, %v", added, err)
	}
	if added, err := s.Book(ctx, page, 2); err != nil || added != 0 {
		t.Fatalf("the same page again: got %d, %v", added, err)
	}
	if added, err := s.Book(ctx, page[:1], 1); err != nil || added != 0 {
		t.Fatalf("an older page: got %d, %v", added, err)
	}
	if after, _ := s.Cursor(ctx); after != 2 {
		t.Fatalf("the cursor never moves back: got %d", after)
	}
	booked, err := s.Booked(ctx, types.WindowOf(monday))
	if err != nil || len(booked) != 2 || booked[0] != page[0] || booked[1] != page[1] {
		t.Fatalf("got %+v, %v", booked, err)
	}
}

func TestBooksALateRecordInTheWindowStillOpen(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"))
	week, next := types.WindowOf(monday), types.WindowOf(monday.AddDate(0, 0, 7))
	if _, err := s.Book(ctx, []types.Usage{record(1, "on-time", monday.Add(time.Hour))}, 1); err != nil {
		t.Fatal(err)
	}
	if err := closeWindow(ctx, s, week, monday.AddDate(0, 0, 7).Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Book(ctx, []types.Usage{record(2, "late", monday.Add(2*time.Hour))}, 2); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Booked(ctx, week); len(got) != 1 || got[0].RecordID != "on-time" {
		t.Fatalf("the closed week: got %v", ids(got))
	}
	if got, _ := s.Booked(ctx, next); len(got) != 1 || got[0].RecordID != "late" {
		t.Fatalf("the week still open: got %v", ids(got))
	}
}

func TestResumesAfterARestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Book(ctx, []types.Usage{record(7, "a", monday)}, 7); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	again := open(t, path)
	if after, err := again.Cursor(ctx); err != nil || after != 7 {
		t.Fatalf("got %d, %v", after, err)
	}
	if got, _ := again.Booked(ctx, types.WindowOf(monday)); len(got) != 1 {
		t.Fatalf("got %v", ids(got))
	}
}
