package runtime_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	agentruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/runtime"
	agenttypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tracing"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// spansOf is a collector that keeps each span it is sent as "service name
// trace span parent".
func spansOf(t *testing.T) (endpoint string, got func() [][5]string) {
	t.Helper()
	var mu sync.Mutex
	var spans [][5]string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body struct {
			ResourceSpans []struct {
				Resource struct {
					Attributes []struct {
						Value struct{ StringValue string }
					}
				}
				ScopeSpans []struct {
					Spans []struct{ Name, TraceID, SpanID, ParentSpanID string }
				}
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		for _, rs := range body.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					spans = append(spans, [5]string{rs.Resource.Attributes[0].Value.StringValue, s.Name, s.TraceID, s.SpanID, s.ParentSpanID})
				}
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() [][5]string {
		mu.Lock()
		defer mu.Unlock()
		return append([][5]string{}, spans...)
	}
}

// A customer's trace, which the node passes through, crosses the relay and
// the tunnel: the relay's span is a child of the customer's, the agent's a
// child of the relay's, and the app is handed the agent's.
func TestARequestsTraceCrossesTheRelayAndTheTunnel(t *testing.T) {
	const customer = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	collector, spans := spansOf(t)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))

	// The app, behind the agent, says what trace it was handed.
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("Traceparent"))
	}))
	defer app.Close()

	deployments := []types.Deployment{{ID: "gpu", Capability: "llm", Mode: types.SingleShot, Capacity: 2, PriceUSD: "0.01", PriceUnit: types.PerRequest}}
	servers := []types.Server{{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"gpu"}, InRotation: []string{"gpu"}}}
	fleet := service.NewFleet(deployments, servers)
	relayTracer := tracing.New("fleet-relay", collector, log)
	runner := httptest.NewServer(relayTracer.Handler(runtime.Handler(fleet, service.NewSessions(fleet, "relay-1", log), log)))
	defer runner.Close()
	tn := httptest.NewServer(runtime.Tunnels{Fleet: fleet, Log: log}.Handler())
	defer tn.Close()

	// The agent, at the far end of a real tunnel, with its own handler.
	agentTracer := tracing.New("fleet-agent", collector, log)
	s, err := tunnel.Dial(context.Background(), "ws"+strings.TrimPrefix(tn.URL, "http")+"/tunnel",
		http.Header{"Authorization": {"Bearer " + credential}}, tunnel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	agent := &http.Server{Handler: agentTracer.Handler(agentruntime.Handler([]agenttypes.App{{Deployment: "gpu", URL: app.URL}}, nil, log))}
	go func() { _ = agent.Serve(s) }()
	defer func() { agent.Close(); s.Close() }()
	waitForCapacity(t, fleet, 2)

	req, _ := http.NewRequest(http.MethodGet, runner.URL+"/d/gpu/v1/chat", nil)
	req.Header.Set("Traceparent", customer)
	req.Header.Set("Livepeer-Session-Id", "s1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	handed, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the request through the relay: %d %s", resp.StatusCode, handed)
	}
	// A span is kept when its handler returns, which may be after the
	// customer has its answer.
	var relaySpan, agentSpan [5]string
	for deadline := time.Now().Add(5 * time.Second); (relaySpan[0] == "" || agentSpan[0] == "") && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		relayTracer.Flush(context.Background())
		agentTracer.Flush(context.Background())
		for _, sp := range spans() {
			switch sp[0] {
			case "fleet-relay":
				relaySpan = sp
			case "fleet-agent":
				agentSpan = sp
			}
		}
	}
	const trace = "4bf92f3577b34da6a3ce929d0e0e4736"
	if relaySpan[2] != trace || relaySpan[4] != "00f067aa0ba902b7" {
		t.Fatalf("the relay's span: %v; want it in the customer's trace, a child of the customer's span", relaySpan)
	}
	if agentSpan[2] != trace || agentSpan[4] != relaySpan[3] {
		t.Fatalf("the agent's span: %v; want it a child of the relay's %s", agentSpan, relaySpan[3])
	}
	if want := "00-" + trace + "-" + agentSpan[3] + "-01"; string(handed) != want {
		t.Fatalf("the app was handed %q; want the agent's span, %s", handed, want)
	}
	if strings.Contains(relaySpan[1], "chat") || strings.Contains(agentSpan[1], "chat") {
		t.Errorf("a span is named by its path: %q, %q", relaySpan[1], agentSpan[1])
	}
}
