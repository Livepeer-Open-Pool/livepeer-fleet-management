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
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

const echoImage = "ghcr.io/example/echo@sha256:" + "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"

func echoDeployment(name string) types.Deployment {
	return types.Deployment{ID: "echo", Capability: "echo", Image: echoImage, Command: []string{"-name", name}, Port: 9000,
		GPUs: "none", Mode: types.SingleShot, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerRequest}
}

// runs is the command gpu-1's signed desired state gives echo.
func runs(t *testing.T, c *service.Control) []string {
	t.Helper()
	view, err := c.RelayView(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file, err := desired.Parse([]byte(view.Servers[0].DesiredState.Compose))
	if err != nil {
		t.Fatal(err)
	}
	return file.Services["app-echo"].Command
}

func pass(t *testing.T, c *service.Control) []string {
	t.Helper()
	moved, err := c.RunRollouts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range moved {
		out = append(out, m.Action+" "+m.ServerID)
	}
	return out
}

func TestARolloutMovesAnInstanceToTheNewSpecOnceItsSessionsFinish(t *testing.T) {
	c, s := control(t)
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	ctx := context.Background()
	_ = c.PutDeployment(ctx, echoDeployment("v1"))
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"echo"})
	_, _ = c.HoldInstance(ctx, "gpu-1", "echo", types.InRotation, "")
	_, _ = c.ReleaseInstance(ctx, "gpu-1", "echo")
	report := func(sessions int) {
		revision, _ := s.Revision(ctx)
		_, _ = c.RecordStatus(ctx, "relay-1", revision, []types.ServerStatus{{ServerID: "gpu-1", Sessions: sessions,
			Instances: map[string]int{"echo": sessions}}})
	}
	report(1)
	if got := pass(t, c); len(got) != 0 {
		t.Fatalf("nothing changed: %v", got)
	}

	_ = c.PutDeployment(ctx, echoDeployment("v2"))
	if got := pass(t, c); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("it stops taking sessions first: %v", got)
	}
	if got := runs(t, c); !slices.Equal(got, []string{"-name", "v1"}) {
		t.Fatalf("still told v1 while it finishes its session: %v", got)
	}
	server, _ := c.Server(ctx, "gpu-1")
	if in := server.Instances[0]; !in.Moving() || in.Rotation != types.OutOfIt {
		t.Fatalf("moving, out of rotation: %+v", in)
	}

	report(1)
	if got := pass(t, c); len(got) != 0 {
		t.Fatalf("a session is still running: %v", got)
	}
	report(0)
	if got := pass(t, c); !slices.Equal(got, []string{"deploy gpu-1"}) {
		t.Fatalf("its session done, it is told v2: %v", got)
	}
	if got := runs(t, c); !slices.Equal(got, []string{"-name", "v2"}) {
		t.Fatalf("told v2: %v", got)
	}
	server, _ = c.Server(ctx, "gpu-1")
	if in := server.Instances[0]; in.Rotation != types.Probation || in.Hold {
		t.Fatalf("on probation, released, for its test to put it back: %+v", in)
	}

	_ = c.RecordTestResults(ctx, []types.TestResult{{ID: "00000000000000000000000000000001", ServerID: "gpu-1",
		DeploymentID: "echo", At: time.Now(), OK: true}})
	if got := pass(t, c); !slices.Equal(got, []string{"done gpu-1"}) {
		t.Fatalf("its test passed: done: %v", got)
	}
	server, _ = c.Server(ctx, "gpu-1")
	if in := server.Instances[0]; in.Moving() || in.Rotation != types.InRotation {
		t.Fatalf("in rotation on v2: %+v", in)
	}
}
