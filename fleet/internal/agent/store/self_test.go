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
)

// TestAnAgentsContainerIsReplacedAgainstRealDocker drives the Docker daemon:
// a container started as the agent command starts one is replaced by another
// image with its own settings, and takes its place back when the new image
// cannot be started. It runs with the contract tests (make contract).
func TestAnAgentsContainerIsReplacedAgainstRealDocker(t *testing.T) {
	docker := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("docker", "image", "inspect", "busybox:stable").CombinedOutput(); err != nil {
		docker("pull", "--quiet", "busybox:stable")
		_ = out
	}
	name := fmt.Sprintf("fleet-self-%d", time.Now().UnixNano())
	v1, v2, agent, old := name+":v1", name+":v2", name+"-agent", name+"-agent-old"
	docker("tag", "busybox:stable", v1)
	docker("tag", "busybox:stable", v2)
	docker("network", "create", name+"-net")
	t.Cleanup(func() {
		for _, c := range []string{agent, old} {
			_ = exec.Command("docker", "rm", "-f", c).Run()
		}
		_ = exec.Command("docker", "network", "rm", name+"-net").Run()
		_ = exec.Command("docker", "volume", "rm", name+"-state").Run()
		_ = exec.Command("docker", "rmi", v1, v2).Run()
	})
	// As the command that comes with a credential starts an agent, on a
	// network of the test's and with a command to keep busybox running.
	docker("run", "-d", "--name", agent, "--restart", "unless-stopped", "--user", "0", "--network", name+"-net",
		"-v", name+"-state:/var/lib/fleet-agent", "-e", "FLEET_SERVER_ID=gpu-1", "-e", "FLEET_CREDENTIAL=a secret, with spaces",
		"--add-host", "relay.example:10.0.0.9", v1, "sleep", "300")
	first := docker("inspect", "--format", "{{.Id}}", agent)

	ctx := context.Background()
	self := store.Self{}
	if got, err := self.NameOf(ctx, first[:12]); err != nil || got != agent {
		t.Fatalf("the name of the container by its id: %q, %v", got, err)
	}
	if up, err := self.Running(ctx, agent); err != nil || !up {
		t.Fatalf("the agent's container is up: %t, %v", up, err)
	}

	if err := self.Replace(ctx, agent, old, v2); err != nil {
		t.Fatal(err)
	}
	settings := "{{.Config.Image}}|{{.Config.User}}|{{.HostConfig.RestartPolicy.Name}}|{{.HostConfig.NetworkMode}}|" +
		"{{.HostConfig.Binds}}|{{.HostConfig.ExtraHosts}}|{{.Config.Cmd}}"
	want := v2 + "|0|unless-stopped|" + name + "-net|[" + name + "-state:/var/lib/fleet-agent]|[relay.example:10.0.0.9]|[sleep 300]"
	if got := docker("inspect", "--format", settings, agent); got != want {
		t.Fatalf("the new container:\n  %s\nwant\n  %s", got, want)
	}
	env := docker("exec", agent, "env")
	if !strings.Contains(env, "FLEET_SERVER_ID=gpu-1") || !strings.Contains(env, "FLEET_CREDENTIAL=a secret, with spaces") {
		t.Fatalf("the new container's environment:\n%s", env)
	}
	if got := docker("inspect", "--format", "{{.Id}} {{.State.Running}}", old); got != first+" true" {
		t.Fatalf("the old container, set aside and still up: %s", got)
	}
	if up, err := self.Running(ctx, agent); err != nil || !up {
		t.Fatalf("the new container is up: %t, %v", up, err)
	}

	// The old one goes; removing it again, or one that never was, is no error.
	for range 2 {
		if err := self.Remove(ctx, old); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("docker", "inspect", old).CombinedOutput(); err == nil {
		t.Fatalf("the old container is still there: %s", out)
	}

	// An image Docker cannot start: the container keeps its name and goes on.
	second := docker("inspect", "--format", "{{.Id}}", agent)
	if err := self.Replace(ctx, agent, old, name+":no-such-tag"); err == nil {
		t.Fatal("replaced with an image there is none of")
	}
	if got := docker("inspect", "--format", "{{.Id}} {{.State.Running}}", agent); got != second+" true" {
		t.Fatalf("the container after a replacement that failed: %s", got)
	}
	if out, err := exec.Command("docker", "inspect", old).CombinedOutput(); err == nil {
		t.Fatalf("a container was left aside: %s", out)
	}
	if err := self.Pull(ctx, name+":no-such-tag"); err == nil {
		t.Fatal("pulled an image there is none of")
	}
	// An image the server already has is not asked of a registry.
	if err := self.Pull(ctx, v2); err != nil {
		t.Fatalf("an image already here: %v", err)
	}

	// A container that exits is not running, and one Docker had to start again is not settled.
	docker("stop", "-t", "0", agent)
	if up, err := self.Running(ctx, agent); err != nil || up {
		t.Fatalf("a stopped container: %t, %v", up, err)
	}
	if err := self.Rename(ctx, agent, old); err != nil {
		t.Fatal(err)
	}
	if got := docker("inspect", "--format", "{{.Id}}", old); got != second {
		t.Fatalf("renamed: %s", got)
	}
}
