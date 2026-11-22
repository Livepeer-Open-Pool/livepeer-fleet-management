//go:build contract

package contracttest

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// An app's image may be in a registry that wants a login, as mux-concept's
// runners are. The agent pulls with the logins its command mounts from the
// server, read-only, and the server's owner writes them there as the guide
// says: a docker login run from the agent's own image. Until then the agent
// cannot pull the app, and says why; once it is there, the agent's next try
// pulls it, with no restart. The login stays on the server: fleet control
// and the relay never hold it.
func TestAServersAgentPullsAnAppWithTheLoginItsOwnerGaveIt(t *testing.T) {
	stack := start(t, "node", "nodeproxy", "relay", "fakeapp", "registry")
	if out, err := stack.run(5*time.Minute, "build", "agent3"); err != nil {
		t.Fatalf("building the agent's image: %v\n%s", err, out)
	}
	agentImage := stack.project + "-agent3"
	registry, user, password := privateRegistry(t, stack.project+"-private")

	// The fake app, in that registry, pinned by digest as a deployment names
	// it. The login is pushed with from the agent's image too: what it wrote
	// is root's, and only root reads it, where Docker runs as root.
	pushing := t.TempDir()
	login(t, stack.dockerSocket, agentImage, pushing, registry, user, password)
	ref := registry + "/private/fakeapp:dev"
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", ref).Run() })
	if out, err := exec.Command("docker", "tag", stack.project+"-fakeapp", ref).CombinedOutput(); err != nil {
		t.Fatalf("docker tag: %v\n%s", err, out)
	}
	if out, err := exec.Command("docker", "run", "--rm", "--user", "0", "-v", stack.dockerSocket+":/var/run/docker.sock", "-v", pushing+":/root/.docker",
		"--entrypoint", "docker", agentImage, "push", "--quiet", ref).CombinedOutput(); err != nil {
		t.Fatalf("docker push from the agent's image, with the login: %v\n%s", err, out)
	}
	digest, err := exec.Command("docker", "image", "inspect", "--format", `{{range .RepoDigests}}{{println .}}{{end}}`, ref).Output()
	if err != nil {
		t.Fatal(err)
	}
	var image string
	for _, d := range strings.Fields(string(digest)) {
		if strings.HasPrefix(d, registry+"/private/fakeapp@") {
			image = d
		}
	}
	if image == "" {
		t.Fatalf("no digest from %s: %s", registry, digest)
	}
	// Gone from this machine, so the agent can only pull it.
	for _, r := range []string{ref, image} {
		_ = exec.Command("docker", "image", "rm", r).Run()
	}
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", image).Run() })

	stack.operator(t, http.MethodPut, "/v1/deployments/private", `{"id":"private","capability":"echo","image":"`+image+
		`","command":["-name","private"],"env":[],"port":9000,"gpus":"none","shm_size":"","cache_path":"","mode":"single-shot",`+
		`"capacity":2,"price_usd":"0.001","price_unit":"request","events_path":"","envelope":""}`, nil)
	stack.operator(t, http.MethodPut, "/v1/deployments/private/test", `{"method":"GET","path":"/healthz","headers":[],"body_kind":"none",`+
		`"body":"","parts":[],"expect_status":200,"expect_content_type":"","expect_contains":[],"expect_json":[],"expect_min_bytes":0,`+
		`"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`, nil)
	var added contracts.ServerCredential
	stack.operator(t, http.MethodPost, "/v1/servers", `{"id":"private-1","owner_id":"operator","deployments":["private"]}`, &added)
	if !strings.Contains(added.AgentCommand, " -v "+serverLogins+":/root/.docker:ro ") {
		t.Fatalf("the agent's command mounts no registry logins from %s: %q", serverLogins, added.AgentCommand)
	}

	logins := t.TempDir() // the server's, empty: its owner has logged in nowhere yet
	agent := pastedAgentWith(t, added.AgentCommand, stack.project+"-private-agent", stack.dockerSocket, stack.project+"_wan", logins)
	waitFor(t, "the agent to say it cannot pull the app without a login", 3*time.Minute, func() bool {
		logs, _ := exec.Command("docker", "logs", agent).CombinedOutput()
		return hasEvent(string(logs), "desired_state_unapplied") && strings.Contains(string(logs), "no basic auth credentials")
	})

	// The owner logs in as the guide says, and the agent's next try pulls.
	login(t, stack.dockerSocket, agentImage, logins, registry, user, password)
	waitFor(t, "the agent to pull the app with the login and the node to offer it", 3*time.Minute, func() bool {
		body, err := get(stack.node + "/discovery")
		return err == nil && strings.Contains(body, "/apps/relay-1-private/app")
	})
	body, err := get(stack.node + "/apps/relay-1-private/app/v1/echo")
	if err != nil || !strings.Contains(body, `"app":"private"`) {
		t.Fatalf("the app pulled with the login: %v %s", err, body)
	}

	// The login is the server's alone: neither fleet control nor the relay
	// says anything of it.
	for _, service := range []string{"fleet-control", "relay"} {
		if strings.Contains(stack.logs(service, time.Time{}), password) {
			t.Errorf("the registry's password is in %s's log", service)
		}
	}
}

// privateRegistry runs a registry that wants a login on a port of this host,
// as the agent's Docker reaches the stack's own registry, and answers its
// address and its one user's name and password.
func privateRegistry(t *testing.T, name string) (address, user, password string) {
	t.Helper()
	user, password = "puller", randomHex(t, 16)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	auth := t.TempDir()
	if err := os.WriteFile(filepath.Join(auth, "htpasswd"), []byte(user+":"+string(hash)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "--force", name).Run() })
	if out, err := exec.Command("docker", "run", "--detach", "--name", name, "-p", fmt.Sprintf("127.0.0.1:%d:5000", port),
		"-v", auth+":/auth:ro", "-e", "REGISTRY_AUTH=htpasswd", "-e", "REGISTRY_AUTH_HTPASSWD_REALM=private",
		"-e", "REGISTRY_AUTH_HTPASSWD_PATH=/auth/htpasswd", "registry:2.8.3").CombinedOutput(); err != nil {
		t.Fatalf("starting a registry that wants a login: %v\n%s", err, out)
	}
	address = fmt.Sprintf("127.0.0.1:%d", port)
	waitFor(t, "the registry to answer, and to want a login", 30*time.Second, func() bool {
		resp, err := http.Get("http://" + address + "/v2/")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusUnauthorized
	})
	return address, user, password
}

// login logs in to registry as the guide tells a server's owner to: docker
// login run from the agent's own image, which keeps the login in the folder
// it is given, as a plain Docker config the agent can read.
func login(t *testing.T, socket, agentImage, folder, registry, user, password string) {
	t.Helper()
	cmd := exec.Command("docker", "run", "--rm", "-i", "--user", "0", "-v", socket+":/var/run/docker.sock", "-v", folder+":/root/.docker",
		"--entrypoint", "docker", agentImage, "login", "--username", user, "--password-stdin", registry)
	cmd.Stdin = strings.NewReader(password)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "Login Succeeded") {
		t.Fatalf("docker login to %s from the agent's image: %v\n%s", registry, err, out)
	}
}
