package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

func TestAnInstanceTakesTheCapacityTheOperatorCapsItAt(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	if err := s.PutDeployment(ctx, types.Deployment{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 8, PriceUSD: "1",
		PriceUnit: types.PerRequest}); err != nil {
		t.Fatal(err)
	}
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	_, _, _ = c.AddServer(ctx, "gpu-2", "operator", []string{"chat"})
	served := func() map[string]map[string]int {
		view, _ := s.RelayView(ctx)
		out := map[string]map[string]int{}
		for _, srv := range view.Servers {
			out[srv.ID] = srv.Capacities
		}
		return out
	}
	if got := served(); got["gpu-1"]["chat"] != 8 || got["gpu-2"]["chat"] != 8 {
		t.Fatalf("uncapped, each takes its deployment's: %v", got)
	}

	before, _ := s.Revision(ctx)
	capped, err := c.CapInstance(ctx, "gpu-1", "chat", 4)
	if err != nil || capped.Capacity != 4 {
		t.Fatalf("capped: %+v, %v", capped, err)
	}
	if after, _ := s.Revision(ctx); after <= before {
		t.Fatal("relays did not hear of the cap")
	}
	if got := served(); got["gpu-1"]["chat"] != 4 || got["gpu-2"]["chat"] != 8 {
		t.Fatalf("relays serve %v", got)
	}
	if srv, _ := c.Server(ctx, "gpu-1"); srv.Instances[0].Capacity != 4 {
		t.Fatalf("the server shows %+v", srv.Instances)
	}

	// A cap of 0 gives the instance its deployment's capacity again.
	if back, err := c.CapInstance(ctx, "gpu-1", "chat", 0); err != nil || back.Capacity != 0 || served()["gpu-1"]["chat"] != 8 {
		t.Fatalf("uncapped: %+v, %v, %v", back, err, served())
	}

	for _, bad := range []int{-1, 10001} {
		if _, err := c.CapInstance(ctx, "gpu-1", "chat", bad); !errors.Is(err, service.ErrInvalidCapacity) {
			t.Errorf("a cap of %d: %v", bad, err)
		}
	}
	if _, err := c.CapInstance(ctx, "gpu-1", "image", 2); !errors.Is(err, store.ErrNotAssigned) {
		t.Errorf("an instance the server does not have: %v", err)
	}
}
