//go:build contract

package contracttest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A member's server serves a real live session: in an install from deploy/,
// a server's agent starts mux-concept's live-transcode runner from the
// desired state fleet control signed, on the machine's GPU when it has one,
// and a customer runs a whole session on it.
//
// The server here does not reach the node: its agent finds the node's name
// leading back to itself. So the agent answers for the node on the runner's
// network, and the session's channels and media go through its tunnel, as
// they would from a member whose network blocks the node.
//
// As TestARealLiveTranscodeRunnerServesASession, it runs only where someone
// has the runner's image: make real-runner, with LFM_LIVE_TRANSCODE_IMAGE.
func TestARealLiveTranscodeRunnerServesASessionFromAnAgentsDesiredState(t *testing.T) {
	image := os.Getenv(runnerImage)
	if image == "" {
		t.Skipf("no real runner here: set %s to the live-transcode runner's image and run make real-runner (dev/README.md#a-real-runner)", runnerImage)
	}
	const app, source = "relay-1-transcode", 16 // seconds of source
	in := install(t)
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	authority := filepath.Join(in.dir, "caddy-root.crt")
	node := "node.fleet.test:" + in.https

	// With an NVIDIA GPU the deployment asks for it, and the runner must
	// encode on it; without one, the same ladder on the CPU.
	encoder, gpus := "libx264", "none"
	if nvidia() {
		encoder, gpus = "h264_nvenc", "all"
	}
	// A deployment cannot mount a file, and this stack's certificates are
	// signed by Caddy's own authority. So the runner is told to trust a file
	// in its cache volume, which the test puts there once the agent has made
	// the volume. An operator's node has a certificate anyone trusts.
	registry := in.app[:strings.Index(in.app, "/")]
	in.cli("deployment", "put", in.file("transcode.json", fmt.Sprintf(`{"id":"transcode","capability":"live-transcode","image":%q,`+
		`"command":[],"env":[{"name":"ZIO_RUNNER_HOST","value":"0.0.0.0"},{"name":"ZIO_RUNNER_ENCODER","value":%q},`+
		`{"name":"SSL_CERT_FILE","value":"/cache/authority.crt"}],"port":9200,"gpus":%q,"shm_size":"","cache_path":"/cache",`+
		`"mode":"persistent","capacity":1,"price_usd":"0.7125","price_unit":"hour","events_path":"","envelope":""}`,
		pushed(t, registry, image), encoder, gpus)))
	in.cli("deployment", "test", "put", "transcode", in.file("transcode-test.json", `{"method":"GET","path":"/healthz","headers":[],`+
		`"body_kind":"none","body":"","parts":[],"expect_status":200,"expect_content_type":"application/json","expect_contains":["ready"],`+
		`"expect_json":[],"expect_min_bytes":0,"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`))

	command := regexp.MustCompile(`(?m)^  (docker run .*)$`).FindStringSubmatch(in.cli("server", "add", "gpu-live", "--deployments", "transcode"))
	if command == nil {
		t.Fatal("fleet server add printed no agent command")
	}
	// This server's network does not lead to the node: the node's name
	// comes back to the server itself, as a blocked address would not answer.
	agent := pastedAgent(t, command[1], in.project+"-gpu-live", in.socket, in.project+"_internet",
		"-e", "SSL_CERT_FILE=/etc/fleet/test-root.crt", "-v", authority+":/etc/fleet/test-root.crt:ro", "--add-host", "node.fleet.test:127.0.0.1")
	runner := agent + "-app-transcode-1"

	waitFor(t, "the agent to start the runner", 5*time.Minute, func() bool {
		out, err := exec.Command("docker", "inspect", "--format", "{{.State.Running}}", runner).Output()
		return err == nil && strings.TrimSpace(string(out)) == "true"
	})
	if out, err := exec.Command("docker", "cp", authority, runner+":/cache/authority.crt").CombinedOutput(); err != nil {
		t.Fatalf("putting the stack's authority in the runner's cache: %v\n%s", err, out)
	}
	waitFor(t, "the runner to pass its test, on "+encoder+", and the node to offer it", 5*time.Minute, func() bool {
		body, err := in.get("https://" + node + "/discovery")
		return err == nil && strings.Contains(in.cli("servers"), "transcode:in") && strings.Contains(body, "/apps/"+app+"/")
	})

	// The customer, as a gateway on the internet: the runner's own SDK,
	// from the runner's image, reaching the node by its public name.
	customer := exec.Command("docker", "run", "--rm", "--network", in.project+"_internet",
		"-e", "NODE=https://"+node, "-e", "SSL_CERT_FILE=/etc/fleet/test-root.crt", "-v", authority+":/etc/fleet/test-root.crt:ro",
		"-v", filepath.Join(root, "dev", "real-runner", "customer.py")+":/customer.py:ro", "--entrypoint", "python",
		image, "/customer.py", app, fmt.Sprint(source))
	out, err := customer.CombinedOutput()
	if err != nil {
		logs, _ := exec.Command("docker", "logs", "--tail", "40", runner).CombinedOutput()
		t.Fatalf("the customer: %v\n%s\nthe runner's log:\n%s", err, out, logs)
	}
	got := said(t, string(out))
	if got.StartStatus != 201 {
		logs, _ := exec.Command("docker", "logs", "--tail", "40", runner).CombinedOutput()
		t.Logf("the runner's log:\n%s", logs)
	}
	got.whole(t, source, encoder)

	// The session's way to the node was the agent's tunnel, and the relay's
	// passing it on to the node's TLS proxy.
	if logs, _ := exec.Command("docker", "logs", agent).CombinedOutput(); !hasField(string(logs), "node_fallback_on", "node_address", node) ||
		hasEvent(string(logs), "node_fallback_off") {
		t.Errorf("the agent did not say it answers for the node at %s, or stopped answering for it:\n%s", node, logs)
	}
	relay, _ := in.compose(time.Minute, "logs", "--no-color", "--no-log-prefix", "relay")
	if !hasField(relay, "node_passthrough", "server_id", "gpu-live") {
		t.Error("the runner's connections to the node did not pass through the relay")
	}
	if !hasRecord(relay, "session_reserved", got.SessionID) {
		t.Errorf("the relay did not see session %s reserved", got.SessionID)
	}
	waitFor(t, "fleet control to hold the session's usage", time.Minute, func() bool {
		today := time.Now().UTC()
		usage := in.cli("usage", "--group", "deployment", "--period", "day",
			"--from", today.Add(-24*time.Hour).Format(time.DateOnly), "--to", today.Add(48*time.Hour).Format(time.DateOnly))
		return strings.Contains(usage, "transcode")
	})
}

// nvidia says this machine has an NVIDIA GPU that Docker can give a
// container.
func nvidia() bool {
	if exec.Command("nvidia-smi", "-L").Run() != nil {
		return false
	}
	runtimes, err := exec.Command("docker", "info", "--format", "{{json .Runtimes}}").Output()
	return err == nil && strings.Contains(string(runtimes), "nvidia")
}
