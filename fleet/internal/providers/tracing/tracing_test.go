package tracing_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tracing"
)

const caller = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

func TestATraceparentIsReadAndWrittenAsW3CSaysIt(t *testing.T) {
	c, ok := tracing.Parse(caller)
	if !ok || c.String() != caller || !c.Sampled {
		t.Fatalf("read %+v, %t; written %q", c, ok, c.String())
	}
	if c, ok := tracing.Parse("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00"); !ok || c.Sampled {
		t.Fatalf("a trace its caller does not sample: %+v, %t", c, ok)
	}
	for _, bad := range []string{"", "garbage", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7", "ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01", "00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01",
		"00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-zz"} {
		if _, ok := tracing.Parse(bad); ok {
			t.Errorf("read %q as a traceparent", bad)
		}
	}
}

// collector stands in for an OTLP collector: it keeps the spans it is sent.
type collector struct {
	mu    sync.Mutex
	spans []span
	down  bool
	url   string
}

type span struct {
	Service, Name, TraceID, SpanID, Parent string
	Kind, Status                           int
	Attributes                             map[string]string
}

func collect(t *testing.T) *collector {
	t.Helper()
	c := &collector{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/traces" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("the collector got %s %s as %s", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		var body struct {
			ResourceSpans []struct {
				Resource struct {
					Attributes []struct {
						Key   string
						Value struct{ StringValue string }
					}
				}
				ScopeSpans []struct {
					Spans []struct {
						TraceID, SpanID, ParentSpanID, Name string
						Kind                                int
						StartTimeUnixNano, EndTimeUnixNano  string
						Attributes                          []struct {
							Key   string
							Value struct{ StringValue string }
						}
						Status struct{ Code int }
					}
				}
			}
		}
		data, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(data, &body); err != nil {
			t.Errorf("what the collector was sent is not OTLP's JSON: %v\n%s", err, data)
		}
		for _, rs := range body.ResourceSpans {
			service := ""
			for _, a := range rs.Resource.Attributes {
				if a.Key == "service.name" {
					service = a.Value.StringValue
				}
			}
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					if s.StartTimeUnixNano == "" || s.EndTimeUnixNano < s.StartTimeUnixNano {
						t.Errorf("span %s ran from %s to %s", s.Name, s.StartTimeUnixNano, s.EndTimeUnixNano)
					}
					got := span{Service: service, Name: s.Name, TraceID: s.TraceID, SpanID: s.SpanID, Parent: s.ParentSpanID, Kind: s.Kind,
						Status: s.Status.Code, Attributes: map[string]string{}}
					for _, a := range s.Attributes {
						got.Attributes[a.Key] = a.Value.StringValue
					}
					c.spans = append(c.spans, got)
				}
			}
		}
	}))
	t.Cleanup(srv.Close)
	c.url = srv.URL
	return c
}

func (c *collector) got() []span {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]span{}, c.spans...)
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

// A service continues the trace its caller began: its span is in the same
// trace, a child of the caller's, and what it calls next is a child of its.
func TestAServiceContinuesItsCallersTraceAndHandsItOn(t *testing.T) {
	c := collect(t)
	tr := tracing.New("fleet-relay", c.url, quiet())
	var handedOn string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /d/{deployment}/", func(w http.ResponseWriter, r *http.Request) {
		out := http.Header{}
		tracing.Inject(out, r.Context())
		handedOn = out.Get("Traceparent")
		w.WriteHeader(http.StatusBadGateway)
	})
	req := httptest.NewRequest(http.MethodGet, "/d/chat/v1/x?token=secret", nil)
	req.Header.Set("Traceparent", caller)
	tr.Handler(mux).ServeHTTP(httptest.NewRecorder(), req)
	tr.Flush(context.Background())

	spans := c.got()
	if len(spans) != 1 {
		t.Fatalf("the collector has %d spans: %+v", len(spans), spans)
	}
	s := spans[0]
	if s.Service != "fleet-relay" || s.TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" || s.Parent != "00f067aa0ba902b7" || s.Kind != 2 ||
		s.Name != "GET /d/{deployment}/" || s.Status != 2 || s.Attributes["http.response.status_code"] != "502" {
		t.Fatalf("the span: %+v", s)
	}
	if next, ok := tracing.Parse(handedOn); !ok || next.String() != "00-4bf92f3577b34da6a3ce929d0e0e4736-"+s.SpanID+"-01" {
		t.Fatalf("what it hands on: %q; want its own span in the caller's trace", handedOn)
	}
	// A span is named by its route: a path holds ids, and a query may hold a token.
	for key, value := range s.Attributes {
		if strings.Contains(value, "secret") || strings.Contains(value, "chat") {
			t.Errorf("attribute %s holds %q", key, value)
		}
	}
}

func TestAServiceStartsATraceWhenItsCallerBeganNone(t *testing.T) {
	c := collect(t)
	tr := tracing.New("fleet-control", c.url, quiet())
	h := tr.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/x", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/x", nil))
	tr.Flush(context.Background())
	spans := c.got()
	if len(spans) != 2 || spans[0].Parent != "" || len(spans[0].TraceID) != 32 || spans[0].TraceID == spans[1].TraceID || spans[0].Status != 0 {
		t.Fatalf("two requests, two traces of their own: %+v", spans)
	}
}

// A trace its caller does not sample is not recorded, and still handed on,
// unsampled, so that nothing further records it either.
func TestATraceItsCallerDoesNotSampleIsHandedOnAndNotRecorded(t *testing.T) {
	c := collect(t)
	tr := tracing.New("fleet-relay", c.url, quiet())
	var handedOn string
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00")
	tr.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		out := http.Header{}
		tracing.Inject(out, r.Context())
		handedOn = out.Get("Traceparent")
	})).ServeHTTP(httptest.NewRecorder(), req)
	tr.Flush(context.Background())
	if len(c.got()) != 0 || !strings.HasPrefix(handedOn, "00-4bf92f3577b34da6a3ce929d0e0e4736-") || !strings.HasSuffix(handedOn, "-00") {
		t.Fatalf("recorded %d spans, handed on %q", len(c.got()), handedOn)
	}
}

// A service with no collector records nothing, and passes a caller's trace
// on untouched: what is downstream may record it.
func TestAServiceWithNoCollectorPassesATraceOnUntouched(t *testing.T) {
	var tr *tracing.Tracer // as tracing.New returns for no endpoint
	if got := tracing.New("fleet-relay", "", quiet()); got != nil {
		t.Fatalf("a tracer with nowhere to send: %+v", got)
	}
	var handedOn string
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Traceparent", caller)
	tr.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		out := http.Header{"Traceparent": {r.Header.Get("Traceparent")}}
		tracing.Inject(out, r.Context())
		handedOn = out.Get("Traceparent")
	})).ServeHTTP(httptest.NewRecorder(), req)
	tr.Flush(context.Background())
	if handedOn != caller {
		t.Fatalf("handed on %q", handedOn)
	}
}

// A collector that is down costs the service nothing but the spans: they are
// dropped past a bound, the service is told once, and once more when it is back.
func TestACollectorThatIsDownLosesSpansAndNothingElse(t *testing.T) {
	c := collect(t)
	var log strings.Builder
	tr := tracing.New("fleet-relay", c.url, slog.New(slog.NewJSONHandler(&log, nil)))
	h := tr.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	c.mu.Lock()
	c.down = true
	c.mu.Unlock()
	for range 5000 {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}
	tr.Flush(context.Background())
	tr.Flush(context.Background())
	if n := strings.Count(log.String(), `"event":"traces_unsent"`); n != 1 {
		t.Fatalf("said %d times that traces are not reaching the collector:\n%s", n, log.String())
	}
	c.mu.Lock()
	c.down = false
	c.mu.Unlock()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	tr.Flush(context.Background())
	if n := len(c.got()); n == 0 || n > 2049 {
		t.Fatalf("the collector got %d spans once back; want the bounded backlog and the new one", n)
	}
	if !strings.Contains(log.String(), `"event":"traces_sent_again"`) {
		t.Fatalf("nothing says traces reach the collector again:\n%s", log.String())
	}
}

// Run sends what has gathered every interval, and what is left when it ends.
func TestSpansAreSentAsTheServiceRunsAndWhenItStops(t *testing.T) {
	c := collect(t)
	tr := tracing.New("fleet-agent", c.url, quiet())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { tr.Run(ctx, 10*time.Millisecond); close(done) }()
	h := tr.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	for deadline := time.Now().Add(5 * time.Second); len(c.got()) < 1; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the span was never sent")
		}
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	cancel()
	<-done
	if n := len(c.got()); n != 2 {
		t.Fatalf("the collector has %d spans after the service stopped; want both", n)
	}
}

// A service that stops while spans are on their way to the collector lets
// that post finish. Cut off, it would not know the collector took them, and
// would send them again.
func TestAServiceThatStopsWhileSpansAreOnTheirWaySendsThemOnce(t *testing.T) {
	var posts atomic.Int32
	arrived, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if posts.Add(1) == 1 {
			close(arrived)
			<-release // the collector has the span, and has not answered yet
		}
	}))
	defer srv.Close()
	tr := tracing.New("fleet-agent", srv.URL, quiet())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { tr.Run(ctx, 10*time.Millisecond); close(done) }()
	h := tr.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	<-arrived
	cancel()
	// Long enough for a post cut off by the stop to be sent again.
	time.Sleep(200 * time.Millisecond)
	close(release)
	<-done
	if n := posts.Load(); n != 1 {
		t.Fatalf("the collector was sent the span %d times", n)
	}
}
