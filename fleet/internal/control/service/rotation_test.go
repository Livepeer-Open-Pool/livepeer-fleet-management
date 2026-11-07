package service_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

func result(n int, ok bool) types.TestResult {
	return types.TestResult{ID: fmt.Sprintf("%032d", n), ServerID: "gpu-1", DeploymentID: "chat", At: time.Now(), OK: ok}
}

func TestTestResultsAreKeptForTwoWeeks(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	_ = s.PutDeployment(ctx, types.Deployment{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerRequest})
	if _, _, err := c.AddServer(ctx, "gpu-1", "operator", []string{"chat"}); err != nil {
		t.Fatal(err)
	}
	start := c.Now()
	if err := c.RecordTestResults(ctx, []types.TestResult{result(1, false)}); err != nil {
		t.Fatal(err)
	}
	c.Now = func() time.Time { return start.Add(14*24*time.Hour - time.Second) }
	_ = c.RecordTestResults(ctx, []types.TestResult{result(2, false)})
	if got, _ := c.TestResults(ctx, "gpu-1"); len(got) != 2 {
		t.Fatalf("within two weeks, both are kept: %d", len(got))
	}
	c.Now = func() time.Time { return start.Add(14*24*time.Hour + time.Second) }
	_ = c.RecordTestResults(ctx, []types.TestResult{result(3, false)})
	got, _ := c.TestResults(ctx, "gpu-1")
	if len(got) != 2 || got[0].ID != result(3, false).ID || got[1].ID != result(2, false).ID {
		t.Fatalf("the first went once it was two weeks old: %+v", got)
	}
}

func TestOnlyAMoveRaisesTheRevision(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	_ = s.PutDeployment(ctx, types.Deployment{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerRequest})
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	before, _ := s.Revision(ctx)
	_ = c.RecordTestResults(ctx, []types.TestResult{result(1, false), result(2, false)})
	if now, _ := s.Revision(ctx); now != before {
		t.Fatalf("failures on probation move nothing relays see: revision %d, then %d", before, now)
	}
	_ = c.RecordTestResults(ctx, []types.TestResult{result(3, true)})
	if now, _ := s.Revision(ctx); now != before+1 {
		t.Fatalf("a pass moves it into rotation: revision %d, then %d", before, now)
	}
}
