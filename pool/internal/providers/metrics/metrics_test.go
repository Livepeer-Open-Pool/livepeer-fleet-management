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

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/metrics"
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
	undelivered := r.Counter("pool_mail_failures_total", "Mails the pool could not send.", "kind")
	undelivered.Add(1, "refused")
	undelivered.Add(2, "gave_up")
	undelivered.Add(1, "refused")
	has(t, scrape(t, r),
		"# HELP pool_mail_failures_total Mails the pool could not send.",
		"# TYPE pool_mail_failures_total counter",
		`pool_mail_failures_total{kind="refused"} 2`,
		`pool_mail_failures_total{kind="gave_up"} 2`)
}

// Most of what a service knows it already keeps: a gauge or a counter read
// when it is scraped needs no second copy of it.
func TestWhatAServiceKeepsIsReadWhenItIsScraped(t *testing.T) {
	r := metrics.New()
	sessions := map[string]float64{"chat": 2}
	r.Gauge("pool_payouts", "Payouts, by state.", []string{"state"}, func(emit metrics.Emit) {
		for d, n := range sessions {
			emit(n, d)
		}
	})
	seconds := 60.0
	r.Total("pool_reader_redemptions_delivered_total", "Redemptions delivered.", nil, func(emit metrics.Emit) { emit(seconds) })
	has(t, scrape(t, r), `pool_payouts{state="chat"} 2`, "# TYPE pool_payouts gauge",
		"pool_reader_redemptions_delivered_total 60", "# TYPE pool_reader_redemptions_delivered_total counter")
	sessions["chat"], sessions["live"], seconds = 0, 1, 61.5
	has(t, scrape(t, r), `pool_payouts{state="chat"} 0`, `pool_payouts{state="live"} 1`,
		"pool_reader_redemptions_delivered_total 61.5")
}

// Requests are counted by the route that served them, never by their path:
// a path holds ids, and a label's values must stay few.
func TestRequestsAreCountedByRouteMethodAndStatus(t *testing.T) {
	r := metrics.New()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/servers/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	mux.HandleFunc("POST /v1/servers", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	h := r.HTTP("pool_api", mux)
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/v1/servers/gpu-1", nil), httptest.NewRequest(http.MethodGet, "/v1/servers/gpu-2", nil),
		httptest.NewRequest(http.MethodPost, "/v1/servers", nil), httptest.NewRequest(http.MethodGet, "/nowhere/"+strings.Repeat("x", 50), nil),
	} {
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	text := scrape(t, r)
	has(t, text,
		`pool_api_requests_total{code="404",method="GET",route="/v1/servers/{id}"} 2`,
		`pool_api_requests_total{code="200",method="POST",route="/v1/servers"} 1`,
		`pool_api_requests_total{code="404",method="GET",route="none"} 1`,
		`pool_api_request_duration_seconds_count{route="/v1/servers/{id}"} 2`)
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
	r.Counter("pool_test_total", "A test's counter.").Add(3)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Serve(ctx, l, slog.New(slog.NewJSONHandler(io.Discard, nil))) }()
	for path, want := range map[string]string{"/metrics": "pool_test_total 3", "/healthz": ""} {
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
