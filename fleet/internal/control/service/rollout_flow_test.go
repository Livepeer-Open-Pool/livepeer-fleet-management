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

// progress is what fleet control says of echo's rollout: each instance as
// "server state", and how long gpu-1 has been moving.
func progress(t *testing.T, c *service.Control) ([]string, time.Duration) {
	t.Helper()
	rollouts, err := c.Rollouts(context.Background())
	if err != nil || len(rollouts) != 1 || rollouts[0].DeploymentID != "echo" {
		t.Fatalf("the rollouts: %+v, %v", rollouts, err)
	}
	var out []string
	var moving time.Duration
	for _, in := range rollouts[0].Instances {
		out = append(out, in.ServerID+" "+in.State)
		if in.ServerID == "gpu-1" {
			moving = in.MovingFor
		}
	}
	return out, moving
}

func TestARolloutMovesAnInstanceToTheNewSpecOnceItsSessionsFinish(t *testing.T) {
	c, s := control(t)
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	wantProgress := func(want string, moving time.Duration) {
		t.Helper()
		if got, for_ := progress(t, c); !slices.Equal(got, []string{want}) || for_ != moving {
			t.Fatalf("the rollout's progress: %v, moving for %v; want %s, %v", got, for_, want, moving)
		}
	}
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

	wantProgress("gpu-1 done", 0)

	_ = c.PutDeployment(ctx, echoDeployment("v2"))
	wantProgress("gpu-1 waiting", 0)
	if got := pass(t, c); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("it stops taking sessions first: %v", got)
	}
	now = now.Add(2 * time.Minute)
	wantProgress("gpu-1 draining", 2*time.Minute)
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
	wantProgress("gpu-1 testing", 2*time.Minute)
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
	wantProgress("gpu-1 done", 0)
}

// A rollout puts back an instance whose sessions do not finish in time, on
// the spec it runs, and holds it again an hour later: at fifteen minutes for
// a deployment of requests; at twelve hours for a persistent one, whose
// sessions may be live streams, said once each hold to be slow.
func TestARolloutPutsBackAnInstanceThatDoesNotEmptyAndHoldsItAgainLater(t *testing.T) {
	for _, c := range []struct {
		mode, unit string
		steps      []struct {
			after time.Duration
			want  []string
		}
	}{
		{types.SingleShot, types.PerRequest, []struct {
			after time.Duration
			want  []string
		}{{0, []string{"hold gpu-1"}}, {15 * time.Minute, []string{"give_up gpu-1"}}, {59 * time.Minute, nil}, {time.Minute, []string{"hold gpu-1"}}}},
		{types.Persistent, types.PerHour, []struct {
			after time.Duration
			want  []string
		}{{0, []string{"hold gpu-1"}}, {15 * time.Minute, []string{"slow gpu-1"}}, {time.Minute, nil},
			{12*time.Hour - 16*time.Minute, []string{"give_up gpu-1"}}, {time.Hour, []string{"hold gpu-1"}}, {15 * time.Minute, []string{"slow gpu-1"}}}},
	} {
		t.Run(c.mode, func(t *testing.T) {
			control, s := control(t)
			now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
			control.Now = func() time.Time { return now }
			_, control.Key, _ = ed25519.GenerateKey(rand.Reader)
			ctx := context.Background()
			spec := func(name string) types.Deployment {
				d := echoDeployment(name)
				d.Mode, d.PriceUnit = c.mode, c.unit
				return d
			}
			if err := control.PutDeployment(ctx, spec("v1")); err != nil {
				t.Fatal(err)
			}
			_, _, _ = control.AddServer(ctx, "gpu-1", "operator", []string{"echo"})
			_, _ = control.HoldInstance(ctx, "gpu-1", "echo", types.InRotation, "")
			_, _ = control.ReleaseInstance(ctx, "gpu-1", "echo")
			_ = control.PutDeployment(ctx, spec("v2"))
			for _, step := range c.steps {
				now = now.Add(step.after)
				revision, _ := s.Revision(ctx)
				_, _ = control.RecordStatus(ctx, "relay-1", revision, []types.ServerStatus{{ServerID: "gpu-1", Sessions: 1,
					Instances: map[string]int{"echo": 1}}})
				if got := pass(t, control); !slices.Equal(got, step.want) {
					t.Fatalf("%v on: %v, want %v", step.after, got, step.want)
				}
				if !slices.Equal(step.want, []string{"give_up gpu-1"}) {
					continue
				}
				server, _ := control.Server(ctx, "gpu-1")
				if in := server.Instances[0]; in.Moving() || in.Hold || in.Rotation != types.Probation {
					t.Fatalf("put back, on probation for its test to return it: %+v", in)
				}
				if got := runs(t, control); !slices.Equal(got, []string{"-name", "v1"}) {
					t.Fatalf("put back on the spec it ran: %v", got)
				}
				if got, _ := progress(t, control); !slices.Equal(got, []string{"gpu-1 waiting"}) {
					t.Fatalf("the rollout's progress: %v", got)
				}
			}
		})
	}
}
