package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

func open(t *testing.T, path string, first types.Settings) *store.Store {
	t.Helper()
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := store.Open(db.Write, db.Read, first, noon)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestConfigGivesOnlyTheFirstValues(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	first := types.Settings{Commission: "0.15", BatchesNeedApproval: true}
	s := open(t, path, first)
	if got, err := s.Settings(ctx); err != nil || got != first {
		t.Fatalf("got %+v, %v", got, err)
	}
	changed := types.Settings{Commission: "0.2", BatchesNeedApproval: false}
	var was types.Settings
	ok, err := s.Change(ctx, changed, noon.Add(time.Hour), func(_ *sql.Tx, before types.Settings) error {
		was = before
		return nil
	})
	if err != nil || !ok || was != first {
		t.Fatalf("changed %v, %v; was %+v", ok, err, was)
	}
	// A restart with the config's values unchanged keeps the operator's.
	s = open(t, path, first)
	if got, err := s.Settings(ctx); err != nil || got != changed {
		t.Fatalf("after a restart: %+v, %v", got, err)
	}
}

func TestAChangeIsAllOrNothingWithWhatItAlsoWrites(t *testing.T) {
	ctx := context.Background()
	first := types.Settings{Commission: "0.15", BatchesNeedApproval: true}
	s := open(t, filepath.Join(t.TempDir(), "pool.sqlite"), first)
	failed := errors.New("the audit log refused it")
	if _, err := s.Change(ctx, types.Settings{Commission: "0.3"}, noon, func(*sql.Tx, types.Settings) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("got %v", err)
	}
	if got, _ := s.Settings(ctx); got != first {
		t.Fatalf("a change whose audit failed stayed: %+v", got)
	}
	// Settings that change nothing write nothing.
	called := false
	ok, err := s.Change(ctx, first, noon, func(*sql.Tx, types.Settings) error { called = true; return nil })
	if err != nil || ok || called {
		t.Fatalf("changed %v, %v; also called %v", ok, err, called)
	}
}
