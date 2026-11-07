package store_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/store"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

func TestTheLastStateIsKeptInTheStateFolder(t *testing.T) {
	file := store.NewStateFile(t.TempDir())
	if _, ok, err := file.Load(); ok || err != nil {
		t.Fatalf("nothing kept yet: %v, %v", ok, err)
	}
	state := desired.Signed{ServerID: "gpu-1", IssuedAt: 1_800_000_000, Generation: "0123456789abcdef0123456789abcdef",
		Compose: `{"name":"fleet","services":{}}`, Signature: "c2ln"}
	if err := file.Save(state); err != nil {
		t.Fatal(err)
	}
	got, ok, err := file.Load()
	if err != nil || !ok || got != state {
		t.Fatalf("got %+v, %v, %v", got, ok, err)
	}
}
