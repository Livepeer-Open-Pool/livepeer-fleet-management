//go:build contract

package contracttest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestTheConsoleImageServesTheConsoleAsFrontendSays: the image an operator
// runs for the fleet console, built from dev/console.Dockerfile as the
// release publishes it, serves the built console as docs/FRONTEND.md says a
// host must: /config.json naming the fleet control FLEET_API_URL gives, the
// page at each of the console's addresses, and the Content-Security-Policy
// with fleet control's origin, on everything it serves. It runs as a user of
// its own, and refuses to start without an origin to name.
func TestTheConsoleImageServesTheConsoleAsFrontendSays(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("the contract tests need Docker; make test runs the others")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	image := "lfm-ct-console-" + randomHex(t, 4)
	if out, err := exec.Command("docker", "build", "--quiet", "--file", filepath.Join(root, "dev", "console.Dockerfile"),
		"--tag", image, root).CombinedOutput(); err != nil {
		t.Fatalf("building the console's image: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "--force", image).Run() })

	port := freePort(t)
	if out, err := exec.Command("docker", "run", "--detach", "--name", image, "--publish", fmt.Sprintf("127.0.0.1:%d:8080", port),
		"--env", "FLEET_API_URL=https://fleet.example.com", image).CombinedOutput(); err != nil {
		t.Fatalf("starting the console: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "--force", image).Run() })
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	waitFor(t, "the console to serve its page", 30*time.Second, func() bool {
		_, err := get(base + "/")
		return err == nil
	})

	const policy = "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self' https://fleet.example.com; " +
		"img-src 'self' data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	fetch := func(path, contentType string) string {
		t.Helper()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), contentType) {
			t.Fatalf("GET %s: %d %s, want 200 %s", path, resp.StatusCode, resp.Header.Get("Content-Type"), contentType)
		}
		if got := resp.Header.Get("Content-Security-Policy"); got != policy {
			t.Errorf("GET %s: Content-Security-Policy\n%s\nwant\n%s", path, got, policy)
		}
		return string(body)
	}

	page := fetch("/", "text/html")
	if !strings.Contains(page, "<fleet-console>") {
		t.Fatalf("the page is not the console's:\n%s", page)
	}
	for _, path := range []string{"/deployments", "/usage", "/operators", "/audit"} {
		if got := fetch(path, "text/html"); got != page {
			t.Errorf("GET %s: want the console's page, so a reload opens it", path)
		}
	}
	script := regexp.MustCompile(`src="(/assets/[^"]+\.js)"`).FindStringSubmatch(page)
	if script == nil {
		t.Fatalf("the page names no built script:\n%s", page)
	}
	fetch(script[1], "javascript")

	var config struct {
		API string `json:"api"`
	}
	if err := json.Unmarshal([]byte(fetch("/config.json", "application/json")), &config); err != nil ||
		config.API != "https://fleet.example.com" {
		t.Fatalf("/config.json: want the api FLEET_API_URL gives, got %+v, %v", config, err)
	}

	if out, err := exec.Command("docker", "exec", image, "id", "-u").Output(); err != nil || strings.TrimSpace(string(out)) == "0" {
		t.Errorf("the console runs as root, or could not say: %q, %v", out, err)
	}

	// FLEET_API_URL names fleet control's origin, which the policy needs as it
	// is: a path, or nothing, stops the console from starting.
	for _, value := range []string{"https://fleet.example.com/v1", "fleet.example.com", ""} {
		out, err := exec.Command("docker", "run", "--rm", "--env", "FLEET_API_URL="+value, image).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "FLEET_API_URL") {
			t.Errorf("FLEET_API_URL=%q: want the console to refuse to start, naming it; got %v\n%s", value, err, out)
		}
	}
}
