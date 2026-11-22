package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	ledger "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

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

func TestTermsAreVersionedPerScope(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	s := open(t, path)
	if inForce, err := s.TermsInForce(ctx); err != nil || len(inForce) != 0 {
		t.Fatalf("before any: %+v, %v", inForce, err)
	}
	first, err := s.PublishTerms(ctx, types.Global, "Be good.", noon, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := (types.Terms{Scope: types.Global, Version: 1, Body: "Be good.", Hash: types.Hash("Be good."), PublishedAt: noon}); first != want {
		t.Fatalf("got  %+v\nwant %+v", first, want)
	}
	// Publishing the text in force changes nothing: that is how the admin
	// site brings every region level.
	if again, err := s.PublishTerms(ctx, types.Global, "Be good.", noon.Add(time.Hour), nil); err != nil || again != first {
		t.Fatalf("again: %+v, %v", again, err)
	}
	second, err := s.PublishTerms(ctx, types.Global, "Be very good.", noon.Add(time.Hour), nil)
	if err != nil || second.Version != 2 || second.Hash == first.Hash {
		t.Fatalf("the second: %+v, %v", second, err)
	}
	regional, err := s.PublishTerms(ctx, types.Regional, "In this region, also be on time.", noon.Add(2*time.Hour), nil)
	if err != nil || regional.Version != 1 {
		t.Fatalf("regional: %+v, %v", regional, err)
	}

	// They outlast the process, and share the file with the ledger.
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := ledger.Open(db.Write, db.Read); err != nil {
		t.Fatalf("the ledger on the same file: %v", err)
	}
	reopened := open(t, path)
	inForce, err := reopened.TermsInForce(ctx)
	if err != nil || len(inForce) != 2 || inForce[0] != second || inForce[1] != regional {
		t.Fatalf("in force: %+v, %v", inForce, err)
	}
}
