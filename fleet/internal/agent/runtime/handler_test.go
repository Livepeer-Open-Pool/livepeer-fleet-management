package runtime_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	agent := httptest.NewServer(runtime.Handler([]types.App{{Deployment: "gpu", URL: app.URL + "/base"}}, quiet()))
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
	agent := httptest.NewServer(runtime.Handler([]types.App{{Deployment: "gpu", URL: "http://127.0.0.1:1"}}, quiet()))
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
