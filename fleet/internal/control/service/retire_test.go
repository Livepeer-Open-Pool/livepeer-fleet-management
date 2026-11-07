package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

func TestAStatusNoRelayConfirmsLatelyIsForgotten(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	_ = s.PutDeployment(ctx, types.Deployment{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerRequest})
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	start := c.Now()
	_, _ = c.RecordStatus(ctx, "relay-1", 1, []types.ServerStatus{{ServerID: "gpu-1", Sessions: 2}})
	c.Now = func() time.Time { return start.Add(service.StatusFresh) }
	if got, _ := c.Server(ctx, "gpu-1"); got.Status.RelayID != "relay-1" || got.Status.Sessions != 2 {
		t.Fatalf("still fresh: %+v", got.Status)
	}
	c.Now = func() time.Time { return start.Add(service.StatusFresh + time.Second) }
	if got, _ := c.Server(ctx, "gpu-1"); got.Status.RelayID != "" || got.Status.Sessions != 0 {
		t.Fatalf("stale, it is forgotten: %+v", got.Status)
	}
}

func TestARetiringServerNoRelayReportsIsRemovedOnceItCannotBeConnected(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	_ = s.PutDeployment(ctx, types.Deployment{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerRequest})
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	_, _, _ = c.AddServer(ctx, "gpu-2", "operator", []string{"chat"})
	start := c.Now()
	if _, err := c.Retire(ctx, "gpu-1"); err != nil {
		t.Fatal(err)
	}
	c.Now = func() time.Time { return start.Add(service.StatusFresh) }
	if removed, _ := c.FinishRetirements(ctx); len(removed) != 0 {
		t.Fatalf("a relay could still report it: removed %v", removed)
	}
	c.Now = func() time.Time { return start.Add(service.StatusFresh + time.Second) }
	removed, err := c.FinishRetirements(ctx)
	if err != nil || !slices.Equal(removed, []string{"gpu-1"}) {
		t.Fatalf("connected to no relay, it is removed: %v, %v", removed, err)
	}
	if _, err := c.Server(ctx, "gpu-2"); err != nil {
		t.Fatalf("a server not retiring stays: %v", err)
	}
}

func TestRetiringTwiceKeepsTheFirstRetirement(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	_ = s.PutDeployment(ctx, types.Deployment{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerRequest})
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	first, _ := c.Retire(ctx, "gpu-1")
	c.Now = func() time.Time { return first.RetiringAt.Add(time.Minute) }
	again, err := c.Retire(ctx, "gpu-1")
	if err != nil || again.RetiringRevision != first.RetiringRevision || !again.RetiringAt.Equal(first.RetiringAt) {
		t.Fatalf("want the first retirement kept: %+v, then %+v, %v", first, again, err)
	}
}
