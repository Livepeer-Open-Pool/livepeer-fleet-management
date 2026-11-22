package service_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

var noon = time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)

func TestEveryChangeToTheSettingsIsAudited(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	log, err := audit.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read, types.Settings{Commission: "0.15", BatchesNeedApproval: true}, noon)
	if err != nil {
		t.Fatal(err)
	}
	settings := &service.Settings{Store: s, Now: func() time.Time { return noon }}

	if _, err := settings.Change(ctx, "ops@open-pool.com", types.Settings{Commission: "15"}); err == nil {
		t.Fatal("took a percentage")
	}
	got, err := settings.Change(ctx, "ops@open-pool.com", types.Settings{Commission: "0.2", BatchesNeedApproval: true})
	if err != nil || got.Commission != "0.2" {
		t.Fatalf("%+v, %v", got, err)
	}
	if c, err := settings.Commission(ctx); err != nil || c != "0.2" {
		t.Fatalf("the commission in force: %q, %v", c, err)
	}
	if need, err := settings.BatchesNeedApproval(ctx); err != nil || !need {
		t.Fatalf("batches need approval: %v, %v", need, err)
	}
	if _, err := settings.Change(ctx, "api token", types.Settings{Commission: "0.2", BatchesNeedApproval: false}); err != nil {
		t.Fatal(err)
	}
	if need, err := settings.BatchesNeedApproval(ctx); err != nil || need {
		t.Fatalf("after the change: %v, %v", need, err)
	}
	if _, err := settings.Change(ctx, "api token", types.Settings{Commission: "0.2", BatchesNeedApproval: false}); err != nil {
		t.Fatal(err)
	}

	entries, _, err := log.Page(ctx, 0, 10)
	if err != nil || len(entries) != 2 {
		t.Fatalf("%+v, %v", entries, err)
	}
	if e := entries[1]; e.Actor != "ops@open-pool.com" || e.Action != "settings.change" || e.Detail != "commission 0.15 to 0.2" {
		t.Fatalf("the first: %+v", e)
	}
	if e := entries[0]; e.Actor != "api token" || e.Detail != "batches need approval yes to no" {
		t.Fatalf("the second: %+v", e)
	}
}
