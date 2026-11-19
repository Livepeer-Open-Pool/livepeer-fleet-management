package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"slices"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// moved is an instance of gpu-<n> given spec "v2" that does not serve: its
// test has not put it back in rotation.
func moved(n string) service.Rolling {
	in := on(n, 0)
	in.Deployed, in.Rotation = "v2", types.OutOfIt
	return in
}

// gone is an instance of gpu-<n> no relay has, given spec "v2" for when it
// comes back, and last reported so long ago.
func gone(n string, ago time.Duration) service.Rolling {
	in := moved(n)
	in.Connected, in.LastSeen = false, t0.Add(-ago)
	return in
}

// A spec whose test fails must not take a deployment down: the first
// instance moved does not come back, and the last one serving stays.
func TestTheOnlyInstanceServingWaitsWhileAnotherIsConnected(t *testing.T) {
	if got := steps(service.Plan("v2", []service.Rolling{on("1", 0), moved("2")}, t0)); len(got) != 0 {
		t.Fatalf("gpu-1 alone serves, and gpu-2 is there to come back: %v", got)
	}
}

// After a relay starts again its servers come back one by one: the first
// back must not be the first to go.
func TestTheOnlyInstanceServingWaitsForOneSeenLately(t *testing.T) {
	if got := steps(service.Plan("v2", []service.Rolling{on("1", 0), gone("2", time.Minute)}, t0)); len(got) != 0 {
		t.Fatalf("gpu-2 was there a minute ago: %v", got)
	}
}

// A server that is gone does not hold a rollout up for good.
func TestTheOnlyInstanceServingMovesWhenTheOthersAreLongGone(t *testing.T) {
	never := gone("3", 0)
	never.LastSeen = time.Time{}
	instances := []service.Rolling{on("1", 0), gone("2", 16*time.Minute), never}
	if got := steps(service.Plan("v2", instances, t0)); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("nothing else is coming back: %v", got)
	}
}

func TestALoneInstanceMoves(t *testing.T) {
	if got := steps(service.Plan("v2", []service.Rolling{on("1", 1)}, t0)); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("got %v", got)
	}
}

// An instance that serves nothing costs nothing to move, so it goes while
// the one serving waits.
func TestAnInstanceThatDoesNotServeMovesWhileTheOnlyOneServingWaits(t *testing.T) {
	out := on("2", 0)
	out.Rotation = types.OutOfIt
	if got := steps(service.Plan("v2", []service.Rolling{on("1", 0), out}, t0)); !slices.Equal(got, []string{"hold gpu-2"}) {
		t.Fatalf("got %v", got)
	}
}

// A quarter of five is two, and one pass must not take both of the two
// that serve.
func TestOnePassLeavesOneServing(t *testing.T) {
	instances := []service.Rolling{on("1", 0), on("2", 0), moved("3"), moved("4"), moved("5")}
	if got := steps(service.Plan("v2", instances, t0)); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("got %v", got)
	}
}

// Fleet control forgets a status no relay confirms within twenty seconds,
// and still knows when the server was last reported: that is what tells a
// server on its way back from one that is gone.
func TestARolloutWaitsForAServerLastReportedAMinuteAgoAndNotForOneLongGone(t *testing.T) {
	c, s := control(t)
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	ctx := context.Background()
	_ = c.PutDeployment(ctx, echoDeployment("v1"))
	report := func(servers ...string) {
		revision, _ := s.Revision(ctx)
		var statuses []types.ServerStatus
		for _, id := range servers {
			statuses = append(statuses, types.ServerStatus{ServerID: id, Instances: map[string]int{}})
		}
		if _, err := c.RecordStatus(ctx, "relay-1", revision, statuses); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"gpu-1", "gpu-2"} {
		_, _, _ = c.AddServer(ctx, id, "operator", []string{"echo"})
		_, _ = c.HoldInstance(ctx, id, "echo", types.InRotation, "")
		_, _ = c.ReleaseInstance(ctx, id, "echo")
	}
	report("gpu-1", "gpu-2")
	if got := pass(t, c); len(got) != 0 {
		t.Fatalf("both run v1: %v", got)
	}

	_ = c.PutDeployment(ctx, echoDeployment("v2"))
	now = now.Add(time.Minute)
	report("gpu-1") // gpu-2's tunnel is down
	if got := pass(t, c); !slices.Equal(got, []string{"deploy gpu-2"}) {
		t.Fatalf("gpu-2 is given v2 for when it is back, and gpu-1, which alone serves, waits for it: %v", got)
	}
	now = now.Add(15 * time.Minute)
	report("gpu-1")
	if got := pass(t, c); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("gpu-2 has been gone sixteen minutes, and no longer holds gpu-1 up: %v", got)
	}
}
