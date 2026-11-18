package metrics_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
)

// scrape is what a registry answers a scrape with.
func scrape(t *testing.T, r *metrics.Registry) string {
	t.Helper()
	rec := httptest.NewRecorder()
	r.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics: %d", rec.Code)
	}
	return rec.Body.String()
}

func has(t *testing.T, text string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("the scrape lacks %q:\n%s", line, text)
		}
	}
}

func TestACounterCountsUnderItsLabels(t *testing.T) {
	r := metrics.New()
	undelivered := r.Counter("fleet_relay_session_events_undelivered_total", "Session events an app was not told of.", "reason")
	undelivered.Add(1, "refused")
	undelivered.Add(2, "gave_up")
	undelivered.Add(1, "refused")
	has(t, scrape(t, r),
		"# HELP fleet_relay_session_events_undelivered_total Session events an app was not told of.",
		"# TYPE fleet_relay_session_events_undelivered_total counter",
		`fleet_relay_session_events_undelivered_total{reason="refused"} 2`,
		`fleet_relay_session_events_undelivered_total{reason="gave_up"} 2`)
}

// Most of what a service knows it already keeps: a gauge or a counter read
// when it is scraped needs no second copy of it.
func TestWhatAServiceKeepsIsReadWhenItIsScraped(t *testing.T) {
	r := metrics.New()
	sessions := map[string]float64{"chat": 2}
	r.Gauge("fleet_relay_sessions_open", "Sessions open now.", []string{"deployment"}, func(emit metrics.Emit) {
		for d, n := range sessions {
			emit(n, d)
		}
	})
	seconds := 60.0
	r.Total("fleet_relay_metered_seconds_total", "Seconds of sessions metered.", nil, func(emit metrics.Emit) { emit(seconds) })
	has(t, scrape(t, r), `fleet_relay_sessions_open{deployment="chat"} 2`, "# TYPE fleet_relay_sessions_open gauge",
		"fleet_relay_metered_seconds_total 60", "# TYPE fleet_relay_metered_seconds_total counter")
	sessions["chat"], sessions["live"], seconds = 0, 1, 61.5
	has(t, scrape(t, r), `fleet_relay_sessions_open{deployment="chat"} 0`, `fleet_relay_sessions_open{deployment="live"} 1`,
		"fleet_relay_metered_seconds_total 61.5")
}

// Requests are counted by the route that served them, never by their path:
// a path holds ids, and a label's values must stay few.
func TestRequestsAreCountedByRouteMethodAndStatus(t *testing.T) {
	r := metrics.New()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/servers/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	mux.HandleFunc("POST /v1/servers", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	h := r.HTTP("fleet_control_api", mux)
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/servers/gpu-1", nil), httptest.NewRequest(http.MethodGet, "/v1/servers/gpu-2", nil),
		httptest.NewRequest(http.MethodPost, "/v1/servers", nil), httptest.NewRequest(http.MethodGet, "/nowhere/"+strings.Repeat("x", 50), nil),
	} {
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	text := scrape(t, r)
	has(t, text,
		`fleet_control_api_requests_total{code="404",method="GET",route="/v1/servers/{id}"} 2`,
		`fleet_control_api_requests_total{code="200",method="POST",route="/v1/servers"} 1`,
		`fleet_control_api_requests_total{code="404",method="GET",route="none"} 1`,
		`fleet_control_api_request_duration_seconds_count{route="/v1/servers/{id}"} 2`)
	if strings.Contains(text, "gpu-1") || strings.Contains(text, "xxxx") {
		t.Errorf("a path reached a label:\n%s", text)
	}
}

func TestTheRuntimeAndTheProcessAreMeasuredToo(t *testing.T) {
	text := scrape(t, metrics.New())
	for _, name := range []string{"go_goroutines ", "process_start_time_seconds "} {
		if !strings.Contains(text, "\n"+name) {
			t.Errorf("the scrape lacks %s", name)
		}
	}
}

// Metrics are served on a listener of their own, so that no address a
// service offers the internet ever answers /metrics.
func TestMetricsAreServedOnTheirOwnListener(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := metrics.New()
	r.Counter("fleet_test_total", "A test's counter.").Add(3)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Serve(ctx, l, slog.New(slog.NewJSONHandler(io.Discard, nil))) }()
	for path, want := range map[string]string{"/metrics": "fleet_test_total 3", "/healthz": ""} {
		resp, err := http.Get("http://" + l.Addr().String() + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), want) {
			t.Errorf("GET %s: %d %s", path, resp.StatusCode, body)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a stopped listener returns nil, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the listener did not stop")
	}
}
