package runtime_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/types"
)

func TestARequestReachesItsDeploymentsAppWithoutTheRelaysPrefix(t *testing.T) {
	var got string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + "?" + r.URL.RawQuery + " " + string(body) + " " + r.Header.Get("Livepeer-Session-Id")
		_, _ = io.WriteString(w, "from the app")
	}))
	defer app.Close()
	agent := httptest.NewServer(runtime.Handler([]types.App{{Deployment: "gpu", URL: app.URL + "/base"}}, nil, quiet()))
	defer agent.Close()

	req, _ := http.NewRequest(http.MethodPost, agent.URL+"/d/gpu/v1/chat?x=1", strings.NewReader("hi"))
	req.Header.Set("Livepeer-Session-Id", "s1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "from the app" {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
	if got != "POST /base/v1/chat?x=1 hi s1" {
		t.Fatalf("the app saw %q", got)
	}
}

func TestADeploymentThisServerDoesNotServeIsNotFound(t *testing.T) {
	agent := httptest.NewServer(runtime.Handler([]types.App{{Deployment: "gpu", URL: "http://127.0.0.1:1"}}, nil, quiet()))
	defer agent.Close()
	resp, err := http.Get(agent.URL + "/d/other/x")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Error string `json:"error"`
	}
	if resp.StatusCode != http.StatusNotFound || json.NewDecoder(resp.Body).Decode(&body) != nil || body.Error == "" {
		t.Fatalf("want a 404 with a JSON error, got %d", resp.StatusCode)
	}
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func TestADeploymentTheAgentRunsIsRoutedToItsApp(t *testing.T) {
	served := func(name string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, name+" "+r.URL.Path)
		}))
		t.Cleanup(s.Close)
		return s
	}
	configured, running := served("configured"), served("running")
	runs := func(deployment string) (*url.URL, bool) {
		if deployment == "echo" || deployment == "gpu" {
			u, _ := url.Parse(running.URL)
			return u, true
		}
		return nil, false
	}
	agent := httptest.NewServer(runtime.Handler([]types.App{{Deployment: "gpu", URL: configured.URL}}, runs, quiet()))
	defer agent.Close()
	for path, want := range map[string]string{
		"/d/echo/healthz": "running /healthz",
		"/d/gpu/healthz":  "configured /healthz", // the config's apps still win, until they go (lfm-6sx.11)
	} {
		resp, err := http.Get(agent.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(body) != want {
			t.Errorf("%s: want %q, got %q", path, want, body)
		}
	}
	resp, _ := http.Get(agent.URL + "/d/other/healthz")
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a deployment the agent does not run: want 404, got %d", resp.StatusCode)
	}
}

// Many requests at once go to an app over connections the agent keeps and
// reuses, so a busy app does not use up the agent's ports: under make load,
// an agent dialing its app for each request ran out of them.
func TestTheAgentReusesItsConnectionsToAnApp(t *testing.T) {
	var opened sync.Map
	var mu sync.Mutex
	count := 0
	app := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Millisecond)
		_, _ = io.WriteString(w, "ok")
	}))
	app.Config.ConnState = func(c net.Conn, s http.ConnState) {
		if s == http.StateNew {
			if _, seen := opened.LoadOrStore(c, true); !seen {
				mu.Lock()
				count++
				mu.Unlock()
			}
		}
	}
	app.Start()
	defer app.Close()
	agent := httptest.NewServer(runtime.Handler([]types.App{{Deployment: "gpu", URL: app.URL}}, nil, quiet()))
	defer agent.Close()
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 20 {
				resp, err := client.Get(agent.URL + "/d/gpu/v1/x")
				if err != nil {
					t.Error(err)
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		})
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	// A request can dial just before another's connection goes back to the
	// pool, so a few more than 16 may open; without reuse, about half do.
	if count > 32 {
		t.Fatalf("320 requests, 16 at a time, opened %d connections to the app; want at most 32", count)
	}
}
