package runtime_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// seen is what the app received.
type seen struct {
	Method, Path, Query, Body string
	Header                    http.Header
}

func app(t *testing.T) (*httptest.Server, chan seen) {
	t.Helper()
	got := make(chan seen, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- seen{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Clone()}
		_, _ = io.WriteString(w, "from the app")
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func relay(t *testing.T, deployments ...types.Deployment) *httptest.Server {
	t.Helper()
	h, err := runtime.Handler(deployments, service.NewFleet(deployments, nil), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func deployment(id, appURL string) types.Deployment {
	return types.Deployment{ID: id, Capability: "chat", Mode: types.SingleShot, Capacity: 1, PriceUSD: "0.01", PriceUnit: types.PerRequest, AppURL: appURL}
}

func TestARequestReachesTheDeploymentsAppWithItsPathQueryAndBody(t *testing.T) {
	target, got := app(t)
	r := relay(t, deployment("echo", target.URL+"/base"))

	resp, err := http.Post(r.URL+"/d/echo/v1/echo?x=1", "text/plain", strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "from the app" {
		t.Fatalf("want the app's answer, got %d %q", resp.StatusCode, body)
	}
	s := received(t, got)
	if s.Method != http.MethodPost || s.Path != "/base/v1/echo" || s.Query != "x=1" || s.Body != "hello" {
		t.Fatalf("app saw %+v", s)
	}
}

func TestPaymentHeadersStopAtTheRelayAndSessionHeadersPassThrough(t *testing.T) {
	target, got := app(t)
	r := relay(t, deployment("echo", target.URL))

	req, _ := http.NewRequest(http.MethodGet, r.URL+"/d/echo/", nil)
	for name, value := range map[string]string{
		"Livepeer-Payment": "ticket", "Livepeer-Segment": "seg",
		"Livepeer-Runner-Route": "relay-1-echo", "Livepeer-Session-Id": "s1",
		"Livepeer-Session-Token": "tok", "Livepeer-Session-Control": "http://node/control",
	} {
		req.Header.Set(name, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	s := received(t, got)
	for _, name := range []string{"Livepeer-Payment", "Livepeer-Segment"} {
		if v := s.Header.Get(name); v != "" {
			t.Errorf("%s reached the app: %q", name, v)
		}
	}
	for _, name := range []string{"Livepeer-Runner-Route", "Livepeer-Session-Id", "Livepeer-Session-Token", "Livepeer-Session-Control"} {
		if s.Header.Get(name) == "" {
			t.Errorf("%s did not reach the app", name)
		}
	}
	if s.Path != "/" {
		t.Errorf("want the app's root, got %q", s.Path)
	}
}

func TestAnUnknownDeploymentIsNotFound(t *testing.T) {
	r := relay(t, deployment("echo", "http://127.0.0.1:1"))
	resp, err := http.Get(r.URL + "/d/nope/x")
	if err != nil {
		t.Fatal(err)
	}
	assertError(t, resp, http.StatusNotFound)
}

func TestAnUnreachableAppIsABadGateway(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	r := relay(t, deployment("echo", down.URL))
	resp, err := http.Get(r.URL + "/d/echo/x")
	if err != nil {
		t.Fatal(err)
	}
	assertError(t, resp, http.StatusBadGateway)
}

func TestHealthz(t *testing.T) {
	r := relay(t, deployment("echo", "http://127.0.0.1:1"))
	resp, err := http.Get(r.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

func assertError(t *testing.T, resp *http.Response, status int) {
	t.Helper()
	defer resp.Body.Close()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Error == "" {
		t.Errorf("want a JSON error body, got %v", err)
	}
	if resp.StatusCode != status {
		t.Fatalf("want %d, got %d", status, resp.StatusCode)
	}
}

func received(t *testing.T, got chan seen) seen {
	t.Helper()
	select {
	case s := <-got:
		return s
	case <-time.After(2 * time.Second):
		t.Fatal("the request never reached the app")
		return seen{}
	}
}
