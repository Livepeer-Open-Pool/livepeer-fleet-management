//go:build contract

package contracttest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestAnOperatorInstallsFromTheExample: an operator with no pool installs the
// Fleet Manager from deploy/, as deploy/README.md says, with this checkout's
// images under the names the release publishes. The node, fleet control, a
// relay, the console and Caddy start from deploy/compose.yaml; the operator
// adds a deployment and two servers with the fleet CLI and runs, on each
// server, the command its credential came with. One server's agent reaches
// the relay over QUIC, trusting it by the certificate the command carries;
// the other, whose network drops UDP, through Caddy's WebSocket. A customer's
// request through the node's public address reaches their app.
//
// What a test cannot do is stood in for, and nothing else: Caddy's own
// authority stands for Let's Encrypt, which every container is told to trust;
// a network named internet, where Caddy answers for the node's and the
// relay's names and the relay for its QUIC name, stands for the internet; and
// a registry beside the stack holds the app's image.
func TestAnOperatorInstallsFromTheExample(t *testing.T) {
	in := install(t)

	in.cli("deployment", "put", in.file("echo.json", `{"id":"echo","capability":"echo","image":"`+in.app+`",`+
		`"command":["-name","installed"],"env":[],"port":9000,"gpus":"none","shm_size":"","cache_path":"","mode":"single-shot",`+
		`"capacity":2,"price_usd":"0.001","price_unit":"request","events_path":"","envelope":""}`))
	in.cli("deployment", "test", "put", "echo", in.file("test.json", `{"method":"GET","path":"/healthz","headers":[],`+
		`"body_kind":"none","body":"","parts":[],"expect_status":200,"expect_content_type":"","expect_contains":[],"expect_json":[],`+
		`"expect_min_bytes":0,"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`))

	pasted := regexp.MustCompile(`(?m)^  (docker run .*)$`)
	quic := pasted.FindStringSubmatch(in.cli("server", "add", "gpu-1", "--deployments", "echo"))
	tcp := pasted.FindStringSubmatch(in.cli("server", "add", "gpu-2", "--deployments", "echo"))
	if quic == nil || tcp == nil {
		t.Fatal("fleet server add printed no agent command")
	}
	if want := " -e FLEET_RELAY_URL=wss://relay.fleet.test:" + in.https + "/tunnel -e FLEET_RELAY_QUIC=relay-quic.fleet.test:" + in.quic +
		" -e FLEET_RELAY_CA="; !strings.Contains(quic[1], want) {
		t.Fatalf("the agent command, for the relay the example names:\n%s\nwant it to hold\n%s", quic[1], want)
	}
	gpu1 := in.agent("gpu-1", quic[1])
	// gpu-2's network drops UDP: its agent's QUIC leads nowhere.
	gpu2 := in.agent("gpu-2", strings.Replace(tcp[1], "relay-quic.fleet.test:", "nowhere.fleet.test:", 1))

	waitFor(t, "both servers' instances to enter rotation", 3*time.Minute, func() bool {
		out := in.cli("servers")
		return strings.Count(out, "echo:in") == 2
	})
	waitFor(t, "the node to offer the app at its public address", time.Minute, func() bool {
		body, err := in.get("https://node.fleet.test:" + in.https + "/discovery")
		return err == nil && strings.Contains(body, "/apps/relay-1-echo/app")
	})
	body, err := in.get("https://node.fleet.test:" + in.https + "/apps/relay-1-echo/app/v1/echo")
	var echo struct {
		App string `json:"app"`
	}
	if err != nil || json.Unmarshal([]byte(body), &echo) != nil || echo.App != "installed" {
		t.Fatalf("a customer's request through the node's public address: %v %s", err, body)
	}
	// On a loaded host gpu-1's QUIC handshake can take longer than its agent
	// waits, and the agent falls back to TCP; it moves to QUIC once nothing
	// runs on its tunnel, and the agents here try every 10 s (lfm-47y).
	opened := func(name, transport string) (bool, string) {
		logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
		return strings.Contains(string(logs), `"event":"tunnel_open","transport":"`+transport+`"`), string(logs)
	}
	for deadline := time.Now().Add(2 * time.Minute); ; time.Sleep(time.Second) {
		ok, logs := opened(gpu1, "quic")
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("agent %s opened no quic tunnel in 2m:\n%s", gpu1, logs)
			break
		}
	}
	if ok, logs := opened(gpu2, "websocket"); !ok {
		t.Errorf("agent %s opened no websocket tunnel:\n%s", gpu2, logs)
	}

	var config struct {
		API string `json:"api"`
	}
	if body, err := get("http://127.0.0.1:" + in.consolePort + "/config.json"); err != nil || json.Unmarshal([]byte(body), &config) != nil ||
		config.API != "http://127.0.0.1:"+in.controlPort {
		t.Errorf("the console's config: want the fleet control the example runs, got %q, %v", body, err)
	}

	// The node's payments database holds the tickets it has won and not yet
	// redeemed, so it must outlive the node's container, which every upgrade
	// makes again. The node's own command makes the database where the node
	// keeps it: in its data directory, or by its default under its home.
	const database = `${LIVEPEER_ORCHESTRATOR_DATA_DIR:-$HOME/.lpData/offchain/orchestrator}/payments.sqlite`
	in.must(time.Minute, "exec", "-T", "node", "/bin/sh", "-c", `db="`+database+`" && mkdir -p "$(dirname "$db")" && touch "$db" && chmod 600 "$db" &&`+
		` livepeer orchestrator redemptions --network offchain --config=`)
	// A file the operator puts among the node's keys as the guide says, such
	// as its keystore, is the node's own and no one else's, and is kept
	// apart from the data directory, which a pool's reader mounts.
	put := exec.Command("docker", "compose", "--project-directory", in.dir, "-p", in.project, "-f", filepath.Join(in.dir, "compose.yaml"),
		"-f", filepath.Join(in.dir, "test.yaml"), "run", "--rm", "--no-deps", "-T", "--user", "0", "--entrypoint", "install", "node",
		"-o", "livepeer", "-g", "livepeer", "-m", "600", "/dev/stdin", "/home/livepeer/keys/keystore.json")
	put.Stdin = strings.NewReader(`{"a keystore":"stands here"}`)
	if out, err := put.CombinedOutput(); err != nil {
		t.Fatalf("putting a file among the node's keys, as the guide says: %v\n%s", err, out)
	}
	in.must(2*time.Minute, "up", "--detach", "--force-recreate", "--no-deps", "--wait", "node")
	if out, err := in.compose(time.Minute, "exec", "-T", "node", "/bin/sh", "-c", `test -s "`+database+`"`); err != nil {
		t.Errorf("the node's payments database did not outlive its container: %v\n%s", err, out)
	}
	if out, err := in.compose(time.Minute, "exec", "-T", "node", "/bin/sh", "-c",
		`stat -c "%U %a" /home/livepeer/keys/keystore.json && cat /home/livepeer/keys/keystore.json`); err != nil ||
		strings.TrimSpace(out) != "livepeer 600\n"+`{"a keystore":"stands here"}` {
		t.Errorf("the file put among the node's keys: want it the node's alone (livepeer 600) and read by the node, got %q, %v", out, err)
	}

	in.upgrade(gpu1, gpu2)
}

// upgrade moves the install to its next release, as the guide says: the next
// release's images.env in place of this one's, and docker compose up. The
// release is this one's images under another tag, pushed to the registry
// beside the stack, and images.env names each by the digest its push gave,
// as the release's does (lfm-2z5). Fleet control then moves each server's
// agent to it, one at a time and only once its server is idle, while the
// other serves; no one goes to either server.
func (in *installed) upgrade(agents ...string) {
	t := in.t
	t.Helper()
	next := in.version + "-next"
	pins := map[string]string{}
	for _, image := range fleetImages {
		pins[image] = in.pinned(image, next)
	}
	for _, agent := range agents {
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", agent+"-old").Run() })
	}
	write(t, filepath.Join(in.dir, "images.env"), imagesEnv(next, func(image string) string { return pins[image] }))
	swap := exec.Command("sh", "-c", guideCommand(t, in.root, "sed -i "))
	swap.Dir = in.dir
	if out, err := swap.CombinedOutput(); err != nil {
		t.Fatalf("putting the next images.env in place of this one's, as the guide says: %v\n%s", err, out)
	}
	in.must(5*time.Minute, "up", "--detach", "--wait", "--wait-timeout", "120")

	app := "https://node.fleet.test:" + in.https + "/apps/relay-1-echo/app/v1/echo"
	waitFor(t, "the upgraded relay to serve with both servers again", 3*time.Minute, func() bool {
		_, err := in.get(app)
		return err == nil && strings.Count(in.cli("servers"), "echo:in") == 2
	})
	// A customer keeps asking while the agents move.
	stop, failed := make(chan struct{}), make(chan string, 1)
	go func() {
		defer close(failed)
		for {
			select {
			case <-stop:
				return
			case <-time.After(250 * time.Millisecond):
			}
			if body, err := in.get(app); err != nil {
				failed <- fmt.Sprintf("%v %s", err, body)
				return
			}
		}
	}()
	want := pins["fleet-agent"]
	// What fleet control knew, when the move does not finish.
	defer func() {
		if t.Failed() {
			t.Logf("fleet control's agents:\n%s\nits servers:\n%s", in.cli("agents"), in.cli("servers"))
			for _, server := range []string{"gpu-1", "gpu-2"} {
				t.Logf("%s:\n%s", server, in.cli("--json", "server", "show", server))
			}
		}
	}()
	waitFor(t, "fleet control to move both agents to the next release, and their servers back into rotation", 8*time.Minute, func() bool {
		return strings.Count(in.cli("agents"), want+"  current") == 2 && strings.Count(in.cli("servers"), "echo:in") == 2
	})
	close(stop)
	if why, ok := <-failed; ok {
		t.Errorf("a customer's request failed while the agents moved, one server at a time: %s", why)
	}
	for _, agent := range agents {
		image, err := exec.Command("docker", "inspect", "--format", "{{.Config.Image}} {{.State.Running}}", agent).CombinedOutput()
		if err != nil || strings.TrimSpace(string(image)) != want+" true" {
			t.Errorf("agent %s after the upgrade: %s, %v; want it running %s", agent, image, err, want)
		}
		// The old agent removes itself once the new one has stayed up for
		// twenty seconds, its settle: after fleet control may have seen the
		// move done and the server back in rotation.
		for gone := time.Now().Add(time.Minute); ; time.Sleep(time.Second) {
			out, err := exec.Command("docker", "inspect", agent+"-old").CombinedOutput()
			if err != nil {
				break
			}
			if time.Now().After(gone) {
				t.Errorf("agent %s's old container is still there a minute after the move: %s", agent, out)
				break
			}
		}
		logs, _ := exec.Command("docker", "logs", agent).CombinedOutput()
		if !hasField(string(logs), "agent_image", "image", want) || !hasEvent(string(logs), "desired_state_applied") {
			t.Errorf("the new agent %s did not say its image and apply its state:\n%s", agent, logs)
		}
	}
	if out := in.cli("--json", "audit"); strings.Contains(out, "agent") {
		t.Errorf("fleet control's own moves are no operator's change, yet the audit log has: %s", out)
	}
}

// installed is a stack installed from deploy/, and how a test reaches it.
type installed struct {
	t                        *testing.T
	dir, root                string // the copy of deploy/ it runs from, and the checkout
	project, version         string
	registry                 string // the registry beside the stack, host:port
	https, quic              string // the public ports, which Caddy and the relay listen on inside too
	controlPort, consolePort string
	app                      string // the app's image, pinned by digest in the stack's registry
	fleet, token             string // the fleet CLI, and the operator's API token
	socket                   string // the Docker socket the agents drive
	client                   *http.Client
}

// install copies deploy/ to a folder of its own, fills in .env and the
// secrets as deploy/README.md says, builds this checkout's images under the
// release's names, and starts the stack.
func install(t *testing.T) *installed {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("the contract tests need Docker with Compose; make test runs the others")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	in := &installed{t: t, dir: t.TempDir(), project: "lfm-in-" + randomHex(t, 4), token: randomHex(t, 32),
		https: fmt.Sprint(freePort(t)), quic: fmt.Sprint(freePort(t)), controlPort: fmt.Sprint(freePort(t)), consolePort: fmt.Sprint(freePort(t))}
	in.version = "ct-" + strings.TrimPrefix(in.project, "lfm-in-")
	in.socket = "/var/run/docker.sock"
	if host, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		in.socket = host
	}
	for _, f := range []string{"compose.yaml", "Caddyfile"} {
		copyFile(t, filepath.Join(root, "deploy", f), filepath.Join(in.dir, f))
	}
	copyFile(t, filepath.Join(root, "deploy", "node.env.example"), filepath.Join(in.dir, "node.env"))
	in.root = root
	registry := freePort(t)
	in.registry = fmt.Sprintf("127.0.0.1:%d", registry)
	// The release's images.env ends .env, as the guide has it: here for this
	// checkout's images, which the stack builds, so by tag; only a push gives
	// a digest, which the upgrade's images have.
	write(t, filepath.Join(in.dir, ".env"), strings.Join([]string{"NODE_HOST=node.fleet.test", "RELAY_HOST=relay.fleet.test",
		"RELAY_QUIC_HOST=relay-quic.fleet.test", "ACME_EMAIL=ops@fleet.test", "CERT_ISSUER=internal",
		"HTTPS_PORT=" + in.https, "HTTP_PORT=" + fmt.Sprint(freePort(t)), "QUIC_PORT=" + in.quic, "CONTROL_PORT=" + in.controlPort,
		"CONSOLE_PORT=" + in.consolePort, "FLEET_SUBNET=" + installSubnet(t), ""}, "\n")+
		imagesEnv(in.version, func(image string) string {
			return "registry.livepeer.tools/livepeer-open-pool/" + image + ":" + in.version
		}))
	secrets := filepath.Join(in.dir, "secrets")
	if err := os.Mkdir(secrets, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(secrets, "node_bootstrap"), randomHex(t, 32)) // no newline: the node reads it byte for byte
	write(t, filepath.Join(secrets, "api_token"), in.token+"\n")
	write(t, filepath.Join(secrets, "relay_token"), randomHex(t, 32)+"\n")
	selfSigned(t, secrets, "relay-quic.fleet.test")
	for from, to := range map[string]string{"relay-quic.fleet.test-tls.crt": "relay-quic.crt", "relay-quic.fleet.test-tls.key": "relay-quic.key"} {
		if err := os.Rename(filepath.Join(secrets, from), filepath.Join(secrets, to)); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(in.dir, "test.yaml"), testOverride(root, in.dir, registry))

	t.Cleanup(func() {
		if t.Failed() {
			out, _ := in.compose(time.Minute, "logs", "--no-color")
			t.Logf("logs of %s:\n%s", in.project, out)
			t.Logf("the daemon's networks:\n%s", networks())
		}
		_, _ = in.compose(3*time.Minute, "down", "--volumes", "--remove-orphans")
		for _, image := range fleetImages {
			_ = exec.Command("docker", "image", "rm", "registry.livepeer.tools/livepeer-open-pool/"+image+":"+in.version).Run()
		}
	})
	// The agent's image is not a service of the host's: the release builds it
	// from the same Dockerfile.
	agent := exec.Command("docker", "build", "--quiet", "--file", filepath.Join(root, "dev", "agent.Dockerfile"),
		"--tag", "registry.livepeer.tools/livepeer-open-pool/fleet-agent:"+in.version, root)
	if out, err := agent.CombinedOutput(); err != nil {
		t.Fatalf("building the agent's image: %v\n%s", err, out)
	}
	in.must(10*time.Minute, "up", "--detach", "--build", "--wait", "--wait-timeout", "120", "caddy", "registry")
	// Caddy's authority, which every container trusts as they would Let's
	// Encrypt, exists once Caddy has started. Caddy keeps the certificate
	// readable by its owner alone; the relay, which runs as another user,
	// reaches the node through Caddy and must read it too.
	waitFor(t, "Caddy's authority", time.Minute, func() bool {
		authority := filepath.Join(in.dir, "caddy-root.crt")
		if _, err := in.compose(time.Minute, "cp", "caddy:/data/caddy/pki/authorities/local/root.crt", authority); err != nil {
			return false
		}
		return os.Chmod(authority, 0o644) == nil
	})
	in.client = trusting(t, filepath.Join(in.dir, "caddy-root.crt"))
	in.must(10*time.Minute, "up", "--detach", "--build", "--wait", "--wait-timeout", "180")
	waitFor(t, "the relay to register with the node", 2*time.Minute, func() bool {
		out, _ := in.compose(time.Minute, "logs", "--no-color", "--no-log-prefix", "relay")
		return hasEvent(out, "registered")
	})
	// The relay tells the node which release it is, not a build's default.
	if out, _ := in.compose(time.Minute, "logs", "--no-color", "--no-log-prefix", "relay"); !hasField(out, "start", "version", "fleet-relay/"+in.version) {
		t.Errorf("the relay did not start as fleet-relay/%s:\n%s", in.version, out)
	}
	in.app = pushApp(t, root, in.registry)
	in.fleet = filepath.Join(in.dir, "fleet")
	build := exec.Command("go", "build", "-o", in.fleet, "./cmd/fleet")
	build.Dir = filepath.Join(root, "fleet")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the fleet CLI: %v\n%s", err, out)
	}
	return in
}

// testOverride lays over deploy/compose.yaml what only a test needs: this
// checkout's images built under the release's names, Caddy's authority
// trusted, the internet network, and a registry.
func testOverride(root, dir string, registry int) string {
	trust := fmt.Sprintf(`    environment:
      SSL_CERT_FILE: /etc/fleet/test-root.crt
    volumes:
      - %s:/etc/fleet/test-root.crt:ro
`, filepath.Join(dir, "caddy-root.crt"))
	return fmt.Sprintf(`services:
  fleet-control:
    build: {context: %[1]s, dockerfile: dev/control.Dockerfile}
  console:
    build: {context: %[1]s, dockerfile: dev/console.Dockerfile}
  relay:
    build: {context: %[1]s, dockerfile: dev/relay.Dockerfile}
%[2]s    networks:
      default: {}
      internet:
        aliases: [relay-quic.fleet.test]
  caddy:
    networks:
      internet:
        aliases: [node.fleet.test, relay.fleet.test]
  registry:
    image: registry:2.8.3
    ports:
      - 127.0.0.1:%[3]d:5000
networks:
  internet: {}
`, root, trust, registry)
}

// fleetImages are the Fleet Manager's images, which the release's images.env
// names each of.
var fleetImages = []string{"fleet-agent", "fleet-console", "fleet-control", "fleet-relay"}

// imagesEnv is a release's images.env, as the release writes it: the release,
// then each image, named by ref.
func imagesEnv(version string, ref func(image string) string) string {
	lines := []string{"# images.env of " + version + ": its images.", "FLEET_VERSION=" + version}
	for _, image := range fleetImages {
		lines = append(lines, strings.ToUpper(strings.ReplaceAll(image, "-", "_"))+"_IMAGE="+ref(image))
	}
	return strings.Join(append(lines, "# end of images.env"), "\n") + "\n"
}

// pinned pushes this release's image to the registry beside the stack under
// the tag next, and answers it as the release's images.env names an image: by
// its tag and the digest its push gave.
func (in *installed) pinned(image, next string) string {
	in.t.Helper()
	from := "registry.livepeer.tools/livepeer-open-pool/" + image + ":" + in.version
	to := in.registry + "/livepeer-open-pool/" + image + ":" + next
	for _, args := range [][]string{{"tag", from, to}, {"push", "--quiet", to}} {
		if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
			in.t.Fatalf("docker %s %s: %v\n%s", args[0], to, err, out)
		}
	}
	in.t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", to).Run() })
	out, err := exec.Command("docker", "image", "inspect", "--format", `{{range .RepoDigests}}{{println .}}{{end}}`, to).Output()
	if err != nil {
		in.t.Fatal(err)
	}
	for _, digest := range strings.Fields(string(out)) {
		if name, sum, ok := strings.Cut(digest, "@"); ok && name == in.registry+"/livepeer-open-pool/"+image {
			return to + "@" + sum
		}
	}
	in.t.Fatalf("the push of %s gave no digest: %s", to, out)
	return ""
}

// guideCommand is the command deploy/README.md gives that starts with prefix.
func guideCommand(t *testing.T, root, prefix string) string {
	t.Helper()
	guide, err := os.ReadFile(filepath.Join(root, "deploy", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(guide), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, prefix) {
			return line
		}
	}
	t.Fatalf("deploy/README.md gives no command that starts with %q", prefix)
	return ""
}

// pushApp builds the fake app and pushes it to the registry, answering its
// reference pinned by digest, as a deployment names an image.
func pushApp(t *testing.T, root, registry string) string {
	t.Helper()
	ref := registry + "/fakeapp:install"
	for _, args := range [][]string{
		{"build", "--quiet", "--file", filepath.Join(root, "dev", "fakeapp.Dockerfile"), "--tag", ref, root},
		{"push", "--quiet", ref},
	} {
		if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
			t.Fatalf("docker %s: %v\n%s", args[0], err, out)
		}
	}
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", ref).Run() })
	out, err := exec.Command("docker", "image", "inspect", "--format", `{{range .RepoDigests}}{{println .}}{{end}}`, ref).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, digest := range strings.Fields(string(out)) {
		if strings.HasPrefix(digest, registry+"/fakeapp@") {
			return digest
		}
	}
	t.Fatalf("the pushed app has no digest from %s: %s", registry, out)
	return ""
}

// agent runs the command a server's credential came with, on the internet
// network, trusting Caddy's authority as it would Let's Encrypt.
func (in *installed) agent(server, command string) string {
	in.t.Helper()
	root := filepath.Join(in.dir, "caddy-root.crt")
	return pastedAgent(in.t, command, in.project+"-"+server, in.socket, in.project+"_internet",
		"-e", "SSL_CERT_FILE=/etc/fleet/test-root.crt", "-v", root+":/etc/fleet/test-root.crt:ro",
		"-e", "FLEET_QUIC_RETRY_EVERY=10s") // sooner than an operator's agent, for the test's sake
}

// cli runs the fleet CLI against the installed fleet control, as the guide
// says, and fails the test unless it succeeds.
func (in *installed) cli(args ...string) string {
	in.t.Helper()
	cmd := exec.Command(in.fleet, args...)
	cmd.Env = append(os.Environ(), "FLEET_API_URL=http://127.0.0.1:"+in.controlPort, "FLEET_TOKEN="+in.token)
	out, err := cmd.CombinedOutput()
	if err != nil {
		in.t.Fatalf("fleet %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func (in *installed) file(name, content string) string {
	path := filepath.Join(in.dir, name)
	write(in.t, path, content)
	return path
}

// get fetches a page by one of the stack's public names, which lead to this
// host, trusting Caddy's authority.
func (in *installed) get(url string) (string, error) {
	resp, err := in.client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return string(body), fmt.Errorf("GET %s: %d", url, resp.StatusCode)
	}
	return string(body), err
}

func (in *installed) compose(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	all := append([]string{"compose", "--project-directory", in.dir, "-p", in.project,
		"-f", filepath.Join(in.dir, "compose.yaml"), "-f", filepath.Join(in.dir, "test.yaml")}, args...)
	out, err := exec.CommandContext(ctx, "docker", all...).CombinedOutput()
	return string(out), err
}

func (in *installed) must(timeout time.Duration, args ...string) {
	in.t.Helper()
	if out, err := in.compose(timeout, args...); err != nil {
		in.t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// trusting is a client that trusts the certificates in caFile, and reaches
// every name under fleet.test at this host.
func trusting(t *testing.T, caFile string) *http.Client {
	t.Helper()
	pem, err := os.ReadFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatalf("%s holds no certificate", caFile)
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err == nil && strings.HasSuffix(host, ".fleet.test") {
				addr = net.JoinHostPort("127.0.0.1", port)
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	write(t, to, string(data))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
