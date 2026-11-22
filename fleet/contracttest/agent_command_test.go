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

// serverLogins is where, on a server, the agent's command says its registry
// logins are: a Docker client's config, which the agent pulls apps with.
const serverLogins = "/etc/fleet-agent/docker"

// TestAServersOwnerStartsTheAgentWithTheCommandFleetControlGives: a new
// server's credential comes with the one command that starts the fleet agent,
// the image dev/agent.Dockerfile builds and the release publishes, which then
// reads its settings from its environment. Run as given, on the stack's
// network and Docker, the agent connects, runs the server's desired state, and
// its app serves through the node, over QUIC, trusting the relay by the
// certificate the command carries. The server's deployment, owned, is its
// alone, and its app answers with that name.
func TestAServersOwnerStartsTheAgentWithTheCommandFleetControlGives(t *testing.T) {
	stack := start(t, "node", "nodeproxy", "relay", "fakeapp", "registry")
	if out, err := stack.run(5*time.Minute, "build", "agent3"); err != nil {
		t.Fatalf("building the agent's image: %v\n%s", err, out)
	}
	stack.operator(t, http.MethodPut, "/v1/deployments/owned", `{"id":"owned","capability":"echo","image":"`+stack.fakeappImage+
		`","command":["-name","owned"],"env":[],"port":9000,"gpus":"none","shm_size":"","cache_path":"","mode":"single-shot",`+
		`"capacity":2,"price_usd":"0.001","price_unit":"request","events_path":"","envelope":""}`, nil)
	stack.operator(t, http.MethodPut, "/v1/deployments/owned/test", `{"method":"GET","path":"/healthz","headers":[],"body_kind":"none",`+
		`"body":"","parts":[],"expect_status":200,"expect_content_type":"","expect_contains":[],"expect_json":[],"expect_min_bytes":0,`+
		`"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`, nil)

	var added contracts.ServerCredential
	stack.operator(t, http.MethodPost, "/v1/servers", `{"id":"owned-1","owner_id":"operator","deployments":["owned"]}`, &added)
	image := stack.project + "-agent3"
	if command := added.AgentCommand; !strings.HasPrefix(command, "docker run ") || !strings.HasSuffix(command, " "+image) ||
		!strings.Contains(command, " -e FLEET_CREDENTIAL="+added.Credential+" ") ||
		!strings.Contains(command, " -e FLEET_RELAY_URL=ws://relay:7443/tunnel ") ||
		!strings.Contains(command, " -e FLEET_RELAY_QUIC=relay:7443 -e FLEET_RELAY_CA=") {
		t.Fatalf("the command for the stack's agent image and relay: %q", command)
	}

	name := ownersAgent(t, stack, added.AgentCommand)
	waitFor(t, "the owner's agent to run the fake app and the node to offer it", 3*time.Minute, func() bool {
		body, err := get(stack.node + "/discovery")
		return err == nil && strings.Contains(body, "/apps/relay-1-owned/app")
	})
	resp, err := http.Get(stack.node + "/apps/relay-1-owned/app/v1/echo")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var echo struct {
		App string `json:"app"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&echo) != nil || echo.App != "owned" {
		t.Fatalf("want the fake app named owned: %d", resp.StatusCode)
	}
	logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
	if !hasEvent(string(logs), "desired_state_applied") {
		t.Errorf("the owner's agent logged no applied state:\n%s", logs)
	}
	// The agent says what image it runs, and fleet control, which wants that
	// image, shows it as current.
	waitFor(t, "fleet control to know the image the owner's agent runs", 30*time.Second, func() bool {
		var agents contracts.AgentList
		stack.operator(t, http.MethodGet, "/v1/agents", "", &agents)
		for _, a := range agents.Agents {
			if a.ServerID == "owned-1" {
				return agents.Wanted == image && a.Image == image && a.State == "current"
			}
		}
		return false
	})
	// The relay's certificate is the stack's own, which the command carries.
	if !strings.Contains(string(logs), `"event":"tunnel_open","transport":"quic"`) {
		t.Errorf("the owner's agent opened no QUIC tunnel:\n%s", logs)
	}
}

// ownersAgent runs the agent command fleet control gave, as a server's owner
// pastes it, on the stack's network. It answers the container's name.
func ownersAgent(t *testing.T, stack *stack, command string) string {
	t.Helper()
	return pastedAgent(t, command, stack.project+"-owner-agent", stack.dockerSocket, stack.project+"_wan")
}

// pastedAgent runs an agent command as its owner pastes it, with what a test
// needs: the network it reaches its relay on, the Docker socket on this host,
// names of its own for the agent's container, volume and apps, so stacks run
// side by side, a folder of its own for the server's registry logins, and any
// further docker run arguments. It answers the container's name.
func pastedAgent(t *testing.T, command, name, socket, network string, extra ...string) string {
	t.Helper()
	return pastedAgentWith(t, command, name, socket, network, t.TempDir(), extra...)
}

// pastedAgentWith is pastedAgent with logins the folder that stands for the
// server's registry logins.
func pastedAgentWith(t *testing.T, command, name, socket, network, logins string, extra ...string) string {
	t.Helper()
	args := strings.Fields(command)
	if len(args) < 3 || args[0] != "docker" || args[1] != "run" {
		t.Fatalf("not a docker run: %q", command)
	}
	for i, a := range args {
		switch {
		case a == "fleet-agent" && args[i-1] == "--name":
			args[i] = name
		case a == "/var/run/docker.sock:/var/run/docker.sock":
			args[i] = socket + ":/var/run/docker.sock"
		case strings.HasPrefix(a, "fleet-agent:"):
			args[i] = name + ":" + strings.TrimPrefix(a, "fleet-agent:")
		case strings.HasPrefix(a, serverLogins+":"):
			args[i] = logins + strings.TrimPrefix(a, serverLogins)
		}
	}
	run := append([]string{"run", "--network", network, "-e", "FLEET_AGENT_CONTAINER=" + name, "-e", "FLEET_COMPOSE_PROJECT=" + name}, extra...)
	args = append(run, args[2:]...)
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("docker", "logs", name).CombinedOutput()
			t.Logf("the log of agent %s:\n%s", name, out)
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
