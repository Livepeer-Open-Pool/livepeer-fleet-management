//go:build contract

package contracttest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestTheSiteImagesServeTheSitesAsFrontendSays: the images a pool's operator
// runs for the admin and member sites, each built from dev/site.Dockerfile as
// the release publishes it, serve the built site as docs/FRONTEND.md says a
// host must: /config.json listing the regions POOL_REGIONS gives, the page at
// each of the site's addresses, and the Content-Security-Policy with every
// region's pool, on everything they serve. Each runs as a user of its own,
// and refuses to start without regions it can name in its policy.
func TestTheSiteImagesServeTheSitesAsFrontendSays(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("the contract tests need Docker; make test runs the others")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// Two regions, one with a block explorer; a name holds the quotes that
	// would end a string in the web server's config, or in the policy.
	const regions = `[{"id":"us-east","name":"US \"East\", O'Hare","api":"https://us-east.pool.example.com","tx_url":"https://arbiscan.io/tx/{tx}"},` +
		`{"id":"eu-central","name":"EU Central","api":"http://eu.pool.example.com:8090"}]`
	const policy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
		"connect-src 'self' https://us-east.pool.example.com http://eu.pool.example.com:8090; " +
		"img-src 'self' data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

	for _, site := range []struct {
		name, element string
		addresses     []string
	}{
		{"admin", "<pool-admin>", []string{"/applications/app-1", "/payouts/2026-11-02", "/fleet/servers"}},
		{"member", "<pool-member>", []string{"/apply", "/servers", "/earnings"}},
	} {
		t.Run(site.name, func(t *testing.T) {
			image := "lfm-ct-" + site.name + "-" + randomName(t)
			if out, err := exec.Command("docker", "build", "--quiet", "--file", filepath.Join(root, "dev", "site.Dockerfile"),
				"--build-arg", "SITE="+site.name, "--tag", image, root).CombinedOutput(); err != nil {
				t.Fatalf("building the %s site's image: %v\n%s", site.name, err, out)
			}
			t.Cleanup(func() { _ = exec.Command("docker", "rmi", "--force", image).Run() })

			port := freePort(t)
			if out, err := exec.Command("docker", "run", "--detach", "--name", image, "--publish", fmt.Sprintf("127.0.0.1:%d:8080", port),
				"--env", "POOL_REGIONS="+regions, image).CombinedOutput(); err != nil {
				t.Fatalf("starting the %s site: %v\n%s", site.name, err, out)
			}
			t.Cleanup(func() {
				if t.Failed() {
					logs, _ := exec.Command("docker", "logs", image).CombinedOutput()
					t.Logf("the %s site's log:\n%s", site.name, logs)
				}
				_ = exec.Command("docker", "rm", "--force", image).Run()
			})
			base := fmt.Sprintf("http://127.0.0.1:%d", port)
			waitUntil(t, "the "+site.name+" site to serve its page", 30*time.Second, func() bool {
				resp, err := http.Get(base + "/")
				if err != nil {
					return false
				}
				resp.Body.Close()
				return resp.StatusCode == http.StatusOK
			})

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
			if !strings.Contains(page, site.element) {
				t.Fatalf("the page is not the %s site's:\n%s", site.name, page)
			}
			for _, path := range site.addresses {
				if got := fetch(path, "text/html"); got != page {
					t.Errorf("GET %s: want the site's page, so a reload or a mailed link opens it", path)
				}
			}
			script := regexp.MustCompile(`src="(/assets/[^"]+\.js)"`).FindStringSubmatch(page)
			if script == nil {
				t.Fatalf("the page names no built script:\n%s", page)
			}
			fetch(script[1], "javascript")

			var want []any
			if err := json.Unmarshal([]byte(regions), &want); err != nil {
				t.Fatal(err)
			}
			var config struct {
				Regions []any `json:"regions"`
			}
			if err := json.Unmarshal([]byte(fetch("/config.json", "application/json")), &config); err != nil ||
				!reflect.DeepEqual(config.Regions, want) {
				t.Fatalf("/config.json: want the regions POOL_REGIONS gives, got %+v, %v", config, err)
			}

			if out, err := exec.Command("docker", "exec", image, "id", "-u").Output(); err != nil || strings.TrimSpace(string(out)) == "0" {
				t.Errorf("the site runs as root, or could not say: %q, %v", out, err)
			}

			// The policy names each region's origin as it is, and the site
			// asks the regions in the list's order: anything that is not a
			// list of regions, each with an origin, stops the site from
			// starting.
			for _, value := range []string{
				"",
				"us-east",
				"[]",
				`{"id":"us-east","name":"US East","api":"https://pool.example.com"}`,
				`[{"id":"us-east","name":"US East","api":"https://pool.example.com/v1"}]`,
				`[{"id":"us-east","name":"US East","api":"https://pool.example.com; script-src *"}]`,
				`[{"id":"US East","name":"US East","api":"https://pool.example.com"}]`,
				`[{"id":"us-east","api":"https://pool.example.com"}]`,
				`[{"id":"us-east","name":"US East","api":"https://pool.example.com","tx_url":"https://arbiscan.io/tx/"}]`,
				`[{"id":"us-east","name":"US East","api":"https://pool.example.com","token":"x"}]`,
			} {
				// A site that starts instead would serve until stopped: it is
				// given ten seconds to refuse, then removed.
				refusing := image + "-refusing"
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				out, err := exec.CommandContext(ctx, "docker", "run", "--rm", "--name", refusing, "--env", "POOL_REGIONS="+value, image).CombinedOutput()
				started := ctx.Err() != nil
				cancel()
				if started {
					_ = exec.Command("docker", "rm", "--force", refusing).Run()
				}
				if started || err == nil || !strings.Contains(string(out), "POOL_REGIONS") {
					t.Errorf("POOL_REGIONS=%q: want the site to refuse to start, naming it; got %v\n%s", value, err, out)
				}
			}
		})
	}
}

// TestThePublicSiteImageRendersWithItsConfigAndServesIt: the image a pool's
// operator runs for the public site, built from dev/public-site.Dockerfile
// as the release publishes it, renders every page when it starts, with the
// regions, the member site and the origin its environment gives, and serves
// them as docs/FRONTEND.md says a host must: each page as a file that reads
// without scripts, /config.json, the sitemap, the 404 page with status 404,
// and the policy with every region's pool, on everything it serves. It runs
// as a user of its own, and refuses to start without a config.
func TestThePublicSiteImageRendersWithItsConfigAndServesIt(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("the contract tests need Docker; make test runs the others")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	image := "lfm-ct-public-" + randomName(t)
	if out, err := exec.Command("docker", "build", "--quiet", "--file", filepath.Join(root, "dev", "public-site.Dockerfile"),
		"--tag", image, root).CombinedOutput(); err != nil {
		t.Fatalf("building the public site's image: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "--force", image).Run() })

	const regions = `[{"id":"us-east","name":"US East","api":"https://us-east.pool.example.com"},` +
		`{"id":"eu-central","name":"EU Central","api":"https://eu.pool.example.com"}]`
	port := freePort(t)
	if out, err := exec.Command("docker", "run", "--detach", "--name", image, "--publish", fmt.Sprintf("127.0.0.1:%d:8080", port),
		"--env", "POOL_REGIONS="+regions, "--env", "MEMBER_SITE=https://members.pool.example.com",
		"--env", "SITE_ORIGIN=https://pool.example.com", image).CombinedOutput(); err != nil {
		t.Fatalf("starting the public site: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		if t.Failed() {
			logs, _ := exec.Command("docker", "logs", image).CombinedOutput()
			t.Logf("the public site's log:\n%s", logs)
		}
		_ = exec.Command("docker", "rm", "--force", image).Run()
	})
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	waitUntil(t, "the public site to render and serve its pages", time.Minute, func() bool {
		resp, err := http.Get(base + "/")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})

	fetch := func(path string, status int, contentType string) string {
		t.Helper()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != status || !strings.Contains(resp.Header.Get("Content-Type"), contentType) {
			t.Fatalf("GET %s: %d %s, want %d %s", path, resp.StatusCode, resp.Header.Get("Content-Type"), status, contentType)
		}
		policy := resp.Header.Get("Content-Security-Policy")
		if !strings.Contains(policy, "connect-src 'self' https://us-east.pool.example.com https://eu.pool.example.com;") ||
			!strings.Contains(policy, "script-src 'self';") {
			t.Errorf("GET %s: Content-Security-Policy\n%s\nwant its own scripts, and calls to the two regions only", path, policy)
		}
		return string(body)
	}

	if home := fetch("/", http.StatusOK, "text/html"); !strings.Contains(home, `<link rel="canonical" href="https://pool.example.com/"`) {
		t.Errorf("the home page does not name the origin SITE_ORIGIN gives as its canonical address:\n%s", home)
	}
	if join := fetch("/join/", http.StatusOK, "text/html"); !strings.Contains(join, `href="https://members.pool.example.com/apply"`) {
		t.Errorf("the join page does not lead to the member site MEMBER_SITE gives:\n%s", join)
	}
	if sitemap := fetch("/sitemap.xml", http.StatusOK, "xml"); !strings.Contains(sitemap, "<loc>https://pool.example.com/how-it-works/</loc>") {
		t.Errorf("the sitemap does not list the pages at the origin SITE_ORIGIN gives:\n%s", sitemap)
	}
	if missing := fetch("/no-such-page/", http.StatusNotFound, "text/html"); !strings.Contains(missing, "<h1") {
		t.Errorf("an address that is no page: want the 404 page, got:\n%s", missing)
	}
	var want []any
	if err := json.Unmarshal([]byte(regions), &want); err != nil {
		t.Fatal(err)
	}
	var config struct {
		Regions    []any  `json:"regions"`
		MemberSite string `json:"member_site"`
		Origin     string `json:"origin"`
	}
	if err := json.Unmarshal([]byte(fetch("/config.json", http.StatusOK, "application/json")), &config); err != nil ||
		!reflect.DeepEqual(config.Regions, want) || config.MemberSite != "https://members.pool.example.com" || config.Origin != "https://pool.example.com" {
		t.Fatalf("/config.json: want the config the environment gives, got %+v, %v", config, err)
	}

	if out, err := exec.Command("docker", "exec", image, "id", "-u").Output(); err != nil || strings.TrimSpace(string(out)) == "0" {
		t.Errorf("the site runs as root, or could not say: %q, %v", out, err)
	}

	// The pages are rendered with the config, so without one, or with one
	// that is wrong, the site does not start, and says which setting to fix.
	for _, c := range []struct {
		env  []string
		says string
	}{
		{nil, "POOL_REGIONS"},
		{[]string{"POOL_REGIONS=" + regions, "SITE_ORIGIN=https://pool.example.com"}, "MEMBER_SITE"},
		{[]string{"POOL_REGIONS=" + regions, "MEMBER_SITE=https://members.pool.example.com"}, "SITE_ORIGIN"},
		{[]string{"POOL_REGIONS=us-east", "MEMBER_SITE=https://members.pool.example.com", "SITE_ORIGIN=https://pool.example.com"}, "POOL_REGIONS"},
	} {
		refusing := image + "-refusing"
		args := []string{"run", "--rm", "--name", refusing}
		for _, e := range c.env {
			args = append(args, "--env", e)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		out, err := exec.CommandContext(ctx, "docker", append(args, image)...).CombinedOutput()
		started := ctx.Err() != nil
		cancel()
		if started {
			_ = exec.Command("docker", "rm", "--force", refusing).Run()
		}
		if started || err == nil || !strings.Contains(string(out), c.says) {
			t.Errorf("with %q: want the site to refuse to start, naming %s; got %v\n%s", c.env, c.says, err, out)
		}
	}
}

// randomName is eight hex digits, to tell one test's images and containers
// from another's.
func randomName(t *testing.T) string {
	t.Helper()
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
