package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

func TestAMeterCheckpointIsKeptUntilItIsBooked(t *testing.T) {
	dir := t.TempDir()
	if _, found, err := store.NewMeterCheckpoints(dir).Load(); found || err != nil {
		t.Fatalf("nothing kept yet: %v, %v", found, err)
	}
	at := time.Date(2026, 11, 7, 10, 20, 0, 0, time.UTC)
	kept := types.MeterCheckpoint{At: at,
		Open: []types.OpenSession{{Session: "s1", Server: "gpu-1", Owner: "member-42", Start: at.Add(-time.Minute),
			Deployment: types.Deployment{ID: "live", Mode: types.Persistent, Capacity: 2, PriceUSD: "0.60", PriceUnit: types.PerHour}}},
		Done:     []types.UsageRecord{{RecordID: "relay-1:s0", Kind: types.SessionUsage, DurationMs: 1000}},
		Requests: []types.RequestCount{{Server: "gpu-1", Owner: "operator", Deployment: "echo", Minute: at, Price: "0.001", Requests: 3}}}
	if err := store.NewMeterCheckpoints(dir).Save(kept); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.NewMeterCheckpoints(dir).Load()
	if err != nil || !found || !reflect.DeepEqual(got, kept) {
		t.Fatalf("got %+v, %v, %v", got, found, err)
	}
	if info, err := os.Stat(filepath.Join(dir, store.MeterCheckpointFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("only its owner reads it: %v, %v", info.Mode(), err)
	}
	if err := store.NewMeterCheckpoints(dir).Clear(); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.NewMeterCheckpoints(dir).Load(); found {
		t.Fatal("a booked checkpoint is gone")
	}
}
