package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

func instanceOf(s types.Server, deployment string) (types.Instance, bool) {
	for _, in := range s.Instances {
		if in.DeploymentID == deployment {
			return in, true
		}
	}
	return types.Instance{}, false
}

func twoDeployments(t *testing.T, s *store.Store) {
	t.Helper()
	for _, id := range []string{"chat", "image"} {
		if err := s.PutDeployment(context.Background(), types.Deployment{ID: id, Capability: id, Mode: types.SingleShot, Capacity: 1,
			PriceUSD: "1", PriceUnit: types.PerRequest}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnInstanceTakenOffAServerLeavesOnceItsSessionsFinish(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	twoDeployments(t, s)
	if _, _, err := c.AddServer(ctx, "gpu-1", "operator", []string{"chat"}); err != nil {
		t.Fatal(err)
	}

	// Moved to image, the server runs image; chat leaves: out of rotation and
	// held, so it takes no new session, but still served to the relays, so
	// its sessions go on.
	moved, err := c.AssignDeployments(ctx, "gpu-1", []string{"image"})
	if err != nil || !slices.Equal(moved.Deployments, []string{"image"}) {
		t.Fatalf("moved: %+v, %v", moved.Deployments, err)
	}
	chat, _ := instanceOf(moved, "chat")
	if !chat.Leaving() || chat.Rotation != types.OutOfIt || !chat.Hold {
		t.Fatalf("chat: %+v", chat)
	}
	if image, _ := instanceOf(moved, "image"); image.Leaving() || image.Rotation != types.Probation {
		t.Fatalf("image: %+v", image)
	}
	view, _ := s.RelayView(ctx)
	if srv := view.Servers[0]; !slices.Equal(srv.Deployments, []string{"chat", "image"}) || len(srv.InRotation) != 0 {
		t.Fatalf("what relays serve: %+v", srv)
	}

	report := func(revision int64, sessions int) {
		t.Helper()
		if _, err := c.RecordStatus(ctx, "relay-1", revision, []types.ServerStatus{{ServerID: "gpu-1", Sessions: sessions,
			Instances: map[string]int{"chat": sessions}}}); err != nil {
			t.Fatal(err)
		}
	}
	// A relay still serving the revision before the move proves nothing, and
	// one with a session on chat keeps it.
	report(view.Revision-1, 0)
	if left, _ := c.FinishLeaving(ctx); len(left) != 0 {
		t.Fatalf("left before the relay served the move: %v", left)
	}
	report(view.Revision, 1)
	if left, _ := c.FinishLeaving(ctx); len(left) != 0 {
		t.Fatalf("left with a session on it: %v", left)
	}
	// Its session over, it goes.
	report(view.Revision, 0)
	left, err := c.FinishLeaving(ctx)
	if err != nil || !slices.Equal(left, []string{"gpu-1/chat"}) {
		t.Fatalf("left: %v, %v", left, err)
	}
	after, _ := c.Server(ctx, "gpu-1")
	if _, still := instanceOf(after, "chat"); still || !slices.Equal(after.Deployments, []string{"image"}) {
		t.Fatalf("after: %+v", after)
	}
}

func TestAnInstanceLeavingAServerNoRelayReportsGoesOnceItCannotBeConnected(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	twoDeployments(t, s)
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	start := c.Now()
	if _, err := c.AssignDeployments(ctx, "gpu-1", []string{"image"}); err != nil {
		t.Fatal(err)
	}
	c.Now = func() time.Time { return start.Add(service.StatusFresh) }
	if left, _ := c.FinishLeaving(ctx); len(left) != 0 {
		t.Fatalf("a relay could still report it: %v", left)
	}
	c.Now = func() time.Time { return start.Add(service.StatusFresh + time.Second) }
	if left, err := c.FinishLeaving(ctx); err != nil || !slices.Equal(left, []string{"gpu-1/chat"}) {
		t.Fatalf("connected to no relay, it goes: %v, %v", left, err)
	}
}

func TestAnInstanceAssignedAgainWhileLeavingStays(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	twoDeployments(t, s)
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	if _, err := c.AssignDeployments(ctx, "gpu-1", []string{"image"}); err != nil {
		t.Fatal(err)
	}
	back, err := c.AssignDeployments(ctx, "gpu-1", []string{"chat"})
	if err != nil || !slices.Equal(back.Deployments, []string{"chat"}) {
		t.Fatalf("back: %+v, %v", back.Deployments, err)
	}
	// Back on probation and released, so its test brings it into rotation; image leaves in its turn.
	if chat, _ := instanceOf(back, "chat"); chat.Leaving() || chat.Hold || chat.Rotation != types.Probation {
		t.Fatalf("chat: %+v", chat)
	}
	if image, _ := instanceOf(back, "image"); !image.Leaving() {
		t.Fatalf("image: %+v", image)
	}
}

func TestARolloutLeavesAnInstanceThatIsLeaving(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	twoDeployments(t, s)
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	if _, err := c.AssignDeployments(ctx, "gpu-1", []string{"image"}); err != nil {
		t.Fatal(err)
	}
	// A new version of chat comes while gpu-1's chat is leaving.
	if err := s.PutDeployment(ctx, types.Deployment{ID: "chat", Capability: "chat", Image: "registry.example.com/chat@sha256:" + strings.Repeat("b", 64),
		Mode: types.SingleShot, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerRequest}); err != nil {
		t.Fatal(err)
	}
	moved, err := c.RunRollouts(ctx)
	for _, m := range moved {
		if m.DeploymentID == "chat" {
			t.Fatalf("the rollout moved a leaving instance: %+v", moved)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	after, _ := c.Server(ctx, "gpu-1")
	if chat, _ := instanceOf(after, "chat"); !chat.Leaving() || chat.Rotation != types.OutOfIt || !chat.Hold {
		t.Fatalf("chat: %+v", chat)
	}
}

func TestALeavingInstanceStaysOutOfRotationWhateverItsHold(t *testing.T) {
	c, s := control(t)
	ctx := context.Background()
	twoDeployments(t, s)
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"chat"})
	if _, err := c.AssignDeployments(ctx, "gpu-1", []string{"image"}); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func() (types.Instance, error){
		"released":       func() (types.Instance, error) { return c.ReleaseInstance(ctx, "gpu-1", "chat") },
		"held in":        func() (types.Instance, error) { return c.HoldInstance(ctx, "gpu-1", "chat", types.InRotation, "") },
		"held out again": func() (types.Instance, error) { return c.HoldInstance(ctx, "gpu-1", "chat", types.OutOfIt, "banned") },
	} {
		if got, err := change(); err != nil || !got.Leaving() || got.Rotation != types.OutOfIt || !got.Hold {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
