//go:build contract

package contracttest

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// TestAServersOwnerStartsTheAgentWithTheCommandFleetControlGives: a new
// server's credential comes with the one command that starts the fleet agent,
// the image dev/agent.Dockerfile builds and the release publishes, which then
// reads its settings from its environment. Run as given, on the stack's
// network and Docker, the agent connects, runs the server's desired state, and
// its app serves through the node.
func TestAServersOwnerStartsTheAgentWithTheCommandFleetControlGives(t *testing.T) {
	stack := start(t, "node", "nodeproxy", "relay", "fakeapp", "registry")
	if out, err := stack.run(5*time.Minute, "build", "agent3"); err != nil {
		t.Fatalf("building the agent's image: %v\n%s", err, out)
	}

	var added contracts.ServerCredential
	stack.operator(t, http.MethodPost, "/v1/servers", `{"id":"owned-1","owner_id":"operator","deployments":["applied"]}`, &added)
	image := stack.project + "-agent3"
	if command := added.AgentCommand; !strings.HasPrefix(command, "docker run ") || !strings.HasSuffix(command, " "+image) ||
		!strings.Contains(command, " -e FLEET_CREDENTIAL="+added.Credential+" ") ||
		!strings.Contains(command, " -e FLEET_RELAY_URL=ws://relay:7443/tunnel ") {
		t.Fatalf("the command for the stack's agent image and relay: %q", command)
	}

	name := ownersAgent(t, stack, added.AgentCommand)
	waitFor(t, "the owner's agent to run the fake app and the node to offer it", 3*time.Minute, func() bool {
		body, err := get(stack.node + "/discovery")
		return err == nil && strings.Contains(body, "/apps/relay-1-applied/app")
	})
	resp, err := http.Get(stack.node + "/apps/relay-1-applied/app/v1/echo")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var echo struct {
		App string `json:"app"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&echo) != nil || echo.App != "applied" {
		t.Fatalf("want the fake app named applied: %d", resp.StatusCode)
	}
	if logs, _ := exec.Command("docker", "logs", name).CombinedOutput(); !hasEvent(string(logs), "desired_state_applied") {
		t.Errorf("the owner's agent logged no applied state:\n%s", logs)
	}
}

// ownersAgent runs the agent command fleet control gave, as a server's owner
// pastes it, with what the stack needs: its network, its Docker socket, and
// names of its own for the agent's container, volume and apps, so stacks run
// side by side. It answers the container's name.
func ownersAgent(t *testing.T, stack *stack, command string) string {
	t.Helper()
	name := stack.project + "-owner-agent"
	args := strings.Fields(command)
	if len(args) < 3 || args[0] != "docker" || args[1] != "run" {
		t.Fatalf("not a docker run: %q", command)
	}
	for i, a := range args {
		switch {
		case a == "fleet-agent" && args[i-1] == "--name":
			args[i] = name
		case a == "/var/run/docker.sock:/var/run/docker.sock":
			args[i] = stack.dockerSocket + ":/var/run/docker.sock"
		case strings.HasPrefix(a, "fleet-agent:"):
			args[i] = name + ":" + strings.TrimPrefix(a, "fleet-agent:")
		}
	}
	args = append([]string{"run", "--network", stack.project + "_wan",
		"-e", "FLEET_AGENT_CONTAINER=" + name, "-e", "FLEET_COMPOSE_PROJECT=" + name}, args[2:]...)
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "logs", name).CombinedOutput()
			t.Logf("the owner's agent's log:\n%s", out)
		}
		_ = exec.Command("docker", "rm", "--force", name).Run()
		_ = exec.Command("docker", "compose", "-p", name, "down", "--volumes", "--remove-orphans").Run()
		_ = exec.Command("docker", "volume", "rm", name).Run()
	})
	if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return name
}
