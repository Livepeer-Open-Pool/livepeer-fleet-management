package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// docker records what the applier asks of Docker, refusing up while down.
type docker struct {
	calls []string
	down  bool
}

func (d *docker) Up(_ context.Context, file []byte) error {
	if d.down {
		return errors.New("docker compose up: pull access denied")
	}
	parsed, _ := desired.Parse(file)
	var services []string
	for name := range parsed.Services {
		services = append(services, name)
	}
	slices.Sort(services)
	d.calls = append(d.calls, "up "+joined(services))
	return nil
}
func (d *docker) Join(_ context.Context, network, container, alias string) error {
	call := "join " + network + " " + container
	if alias != "" {
		call += " as " + alias
	}
	d.calls = append(d.calls, call)
	return nil
}
func (d *docker) Leave(_ context.Context, network, container string) error {
	d.calls = append(d.calls, "leave "+network+" "+container)
	return nil
}

func (d *docker) took() []string { out := d.calls; d.calls = nil; return out }

func joined(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += ","
		}
		out += x
	}
	return out
}

func accepted(t *testing.T, key ed25519.PrivateKey, at int64, deployments ...string) (desired.Signed, *desired.File) {
	t.Helper()
	s := stateFor(t, key, "gpu-1", time.Unix(at, 0), deployments...)
	file, err := desired.Parse([]byte(s.Compose))
	if err != nil {
		t.Fatal(err)
	}
	return s, file
}

func TestTheAgentRunsTheAppsOfItsStateAndRoutesToThem(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	d := &docker{}
	a := &service.Applier{Docker: d, Container: "fleet-agent", Log: quiet()}
	ctx := context.Background()

	a.Want(accepted(t, key, 1, "echo"))
	if err := a.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if calls := d.took(); !slices.Equal(calls, []string{"up app-echo", "join net-echo fleet-agent"}) {
		t.Fatalf("it starts echo and joins its network: %v", calls)
	}
	if u, ok := a.Route("echo"); !ok || u.String() != "http://app-echo:9000" {
		t.Fatalf("echo is reached by its service name: %v, %v", u, ok)
	}
	if err := a.Apply(ctx); err != nil || len(d.took()) != 0 {
		t.Fatal("nothing new, nothing done")
	}

	a.Want(accepted(t, key, 2, "live"))
	if err := a.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if calls := d.took(); !slices.Equal(calls, []string{"leave net-echo fleet-agent", "up app-live", "join net-live fleet-agent"}) {
		t.Fatalf("it leaves echo's network before echo goes, and joins live's: %v", calls)
	}
	if _, ok := a.Route("echo"); ok {
		t.Fatal("echo is no longer routed")
	}
}

func TestAStateDockerRefusesIsAppliedAgainLater(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	d := &docker{down: true}
	a := &service.Applier{Docker: d, Container: "fleet-agent", Log: quiet()}
	ctx := context.Background()
	a.Want(accepted(t, key, 1, "echo"))
	if err := a.Apply(ctx); err == nil {
		t.Fatal("want Docker's refusal")
	}
	if _, ok := a.Route("echo"); ok {
		t.Fatal("an app that did not start is not routed")
	}
	d.down = false
	if err := a.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Route("echo"); !ok {
		t.Fatal("applied the second time")
	}
}
