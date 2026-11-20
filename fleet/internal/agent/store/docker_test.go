//go:build contract

package store_test

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/store"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// TestComposeAgainstRealDocker drives the Docker daemon: it pulls busybox and
// starts containers. It runs with the contract tests (make contract).
// Ported from the fork's TestCLIAgainstRealDocker.
func TestComposeAgainstRealDocker(t *testing.T) {
	docker := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// Docker Hub is sometimes slow to answer CI; try the pull a few times.
	for try := 1; ; try++ {
		out, err := exec.Command("docker", "pull", "--quiet", "busybox:stable").CombinedOutput()
		if err == nil {
			break
		}
		if try == 3 {
			t.Fatalf("docker pull busybox:stable failed %d times; the last: %v: %s", try, err, out)
		}
		t.Logf("docker pull busybox:stable, try %d: %v: %s", try, err, out)
		time.Sleep(time.Duration(try) * 10 * time.Second)
	}
	image := docker("image", "inspect", "--format", "{{index .RepoDigests 0}}", "busybox:stable")
	file := func(deployments ...string) []byte {
		var spec desired.Spec
		for _, d := range deployments {
			spec.Apps = append(spec.Apps, desired.App{Deployment: d, CacheID: d, Image: image, Command: []string{"sleep", "300"},
				Env: map[string]string{"PRICE": "$5"}, Port: 8000, NoGPU: true})
		}
		data, err := desired.Generate(spec)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	ctx := context.Background()
	project := fmt.Sprintf("fleet-test-%d", time.Now().UnixNano())
	compose := store.Compose{Project: project}
	t.Cleanup(func() {
		_ = compose.Down(ctx)
		_ = exec.Command("docker", "rm", "-f", project+"-agent").Run()
	})

	if err := compose.Up(ctx, file("a", "b")); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"app-a", "app-b"} {
		if state := docker("inspect", "--format", "{{.State.Status}}", project+"-"+s+"-1"); state != "running" {
			t.Fatalf("%s is %s", s, state)
		}
	}
	if env := docker("exec", project+"-app-a-1", "printenv", "PRICE"); env != "$5" {
		t.Fatalf("a $ of the operator's stays a $: got %q", env)
	}

	// The agent joins an app's network, once however often it is asked, and
	// then reaches the app by its service name.
	docker("run", "--detach", "--name", project+"-agent", image, "sleep", "300")
	for range 2 {
		for _, net := range []string{"net-a", "net-b"} {
			if err := compose.Join(ctx, net, project+"-agent", ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	docker("exec", project+"-agent", "ping", "-c", "1", "-W", "2", "app-a")

	// Asked to be known on a network by the node's name too, the agent is:
	// an app there finds it under that name, and an app on another network
	// does not. Asked again without the name, it is known by its own alone,
	// and still reaches the app.
	finds := func(app string) bool {
		return exec.Command("docker", "exec", project+"-"+app+"-1", "ping", "-c", "1", "-W", "2", "node.fleet.test").Run() == nil
	}
	if finds("app-a") {
		t.Fatal("before it is asked, nothing answers for the node's name")
	}
	for range 2 {
		if err := compose.Join(ctx, "net-a", project+"-agent", "node.fleet.test"); err != nil {
			t.Fatal(err)
		}
	}
	if !finds("app-a") || finds("app-b") {
		t.Fatalf("app-a finds the agent under the node's name: %v; app-b, on another network: %v", finds("app-a"), finds("app-b"))
	}
	if err := compose.Join(ctx, "net-a", project+"-agent", ""); err != nil {
		t.Fatal(err)
	}
	if finds("app-a") {
		t.Fatal("asked to be known by its own name alone, the agent still answers for the node's")
	}
	docker("exec", project+"-agent", "ping", "-c", "1", "-W", "2", "app-a")

	// The agent learns what image its own container runs, as it was started.
	if runs, err := store.ImageOf(ctx, project+"-agent"); err != nil || runs != image {
		t.Fatalf("the image of the agent's container: %q, %v; want %s", runs, err, image)
	}
	if runs, err := store.ImageOf(ctx, project+"-no-such"); err == nil {
		t.Fatalf("the image of a container there is none of: %q", runs)
	}

	// It leaves the network of an app it no longer runs, so that network goes.
	started := docker("inspect", "--format", "{{.State.StartedAt}}", project+"-app-a-1")
	if err := compose.Leave(ctx, "net-b", project+"-agent"); err != nil {
		t.Fatal(err)
	}
	if err := compose.Up(ctx, file("a")); err != nil {
		t.Fatal(err)
	}
	if again := docker("inspect", "--format", "{{.State.StartedAt}}", project+"-app-a-1"); again != started {
		t.Fatal("applying an app again restarted it")
	}
	if out, err := exec.Command("docker", "inspect", project+"-app-b-1").CombinedOutput(); err == nil {
		t.Fatalf("an app no longer in the file is removed: %s", out)
	}
	if nets := docker("network", "ls", "--filter", "name="+project+"_", "--format", "{{.Name}}"); nets != project+"_net-a" {
		t.Fatalf("only net-a is left: %q", nets)
	}
	if err := compose.Leave(ctx, "net-b", project+"-agent"); err != nil {
		t.Fatalf("leaving a network already gone: %v", err)
	}

	if err := compose.Leave(ctx, "net-a", project+"-agent"); err != nil {
		t.Fatal(err)
	}
	if err := compose.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if nets := docker("network", "ls", "--filter", "name="+project+"_", "--format", "{{.Name}}"); nets != "" {
		t.Fatalf("down leaves no network: %q", nets)
	}
	if out, err := exec.Command("docker", "inspect", project+"-app-a-1").CombinedOutput(); err == nil {
		t.Fatalf("down removes the apps: %s", out)
	}

	bad := fmt.Sprintf(`{"name":"fleet","services":{"app-a":{"image":"fleet.invalid/none@sha256:%s","labels":{"fleet.deployment":"a","fleet.port":"1"},"restart":"no","networks":["net-a"]}},"networks":{"net-a":{}}}`, strings.Repeat("0", 64))
	if err := compose.Up(ctx, []byte(bad)); err == nil || !strings.Contains(err.Error(), "docker compose up:") {
		t.Fatalf("what Docker refuses comes back as an error: %v", err)
	}
}
