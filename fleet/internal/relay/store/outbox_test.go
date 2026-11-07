package store_test

import (
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

func usage(id string) types.UsageRecord {
	return types.UsageRecord{RecordID: id, Kind: "session", RelayID: "relay-1", ServerID: "gpu-1", DeploymentID: "live",
		OwnerID: "operator", SessionID: id, StartedAt: "2026-11-07T10:00:00Z", EndedAt: "2026-11-07T10:30:00Z",
		DurationMs: 1800000, PriceUSD: "0.60", PriceUnit: "hour", ValueUSD: "0.3"}
}

func ids(records []types.UsageRecord) []string {
	var out []string
	for _, r := range records {
		out = append(out, r.RecordID)
	}
	return out
}

func TestUsageWaitsInTheOutboxUntilFleetControlTakesIt(t *testing.T) {
	dir := t.TempDir()
	box := store.NewOutbox(dir)
	if pending, err := box.Pending(10); err != nil || len(pending) != 0 {
		t.Fatalf("an empty outbox: %v, %v", pending, err)
	}
	if err := box.Append([]types.UsageRecord{usage("a"), usage("b"), usage("c")}); err != nil {
		t.Fatal(err)
	}
	pending, _ := box.Pending(2)
	if got := ids(pending); len(got) != 2 || got[0] != "a" || got[1] != "b" || pending[0] != usage("a") {
		t.Fatalf("the oldest first, at most 2: %v", got)
	}
	if err := box.Remove([]string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	_ = box.Append([]types.UsageRecord{usage("d")})

	restarted := store.NewOutbox(dir)
	pending, _ = restarted.Pending(10)
	if got := ids(pending); len(got) != 2 || got[0] != "c" || got[1] != "d" {
		t.Fatalf("what fleet control has not taken survives a restart: %v", got)
	}
}
