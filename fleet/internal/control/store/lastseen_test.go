package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// A relay that no longer lists a server has lost it, and its status goes at
// once. When it was last reported stays, which tells a server on its way
// back from one that is gone.
func TestAServerARelayNoLongerListsIsRememberedAsLastSeen(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	at := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	for _, id := range []string{"gpu-1", "gpu-2", "gpu-3"} {
		if err := s.AddServer(ctx, id, "operator", nil, id+"-hash", at); err != nil {
			t.Fatal(err)
		}
	}
	both := []types.ServerStatus{{ServerID: "gpu-1"}, {ServerID: "gpu-2"}}
	if err := s.RecordStatus(ctx, "relay-1", 1, both, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordStatus(ctx, "relay-1", 1, both[:1], at.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	servers, err := s.Servers(ctx)
	if err != nil || len(servers) != 3 {
		t.Fatalf("%+v, %v", servers, err)
	}
	if got := servers[0]; got.Status.RelayID != "relay-1" || !got.LastSeenAt.Equal(at.Add(2*time.Minute)) {
		t.Fatalf("gpu-1 is reported still: %+v", got)
	}
	if got := servers[1]; got.Status.RelayID != "" || !got.Status.SeenAt.IsZero() || !got.LastSeenAt.Equal(at.Add(time.Minute)) {
		t.Fatalf("gpu-2 has no status, and was last seen when relay-1 last listed it: %+v", got)
	}
	if got := servers[2]; !got.LastSeenAt.IsZero() {
		t.Fatalf("no relay ever reported gpu-3: %+v", got)
	}
}
