// Package tracing records what a service did for a request as a span, in the
// trace its caller began, and sends spans to a collector over OTLP/HTTP in
// its JSON encoding, which OpenTelemetry's collector and Jaeger take. The
// trace travels between services in the W3C traceparent header.
//
// It is a few hundred lines of our own: OpenTelemetry's exporter would bring
// gRPC and its gateway into every binary to post this JSON. A service with
// no collector has a nil Tracer, which records nothing and passes a caller's
// trace on untouched.
package tracing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Header is where a trace travels between services.
const Header = "Traceparent"

// backlog is the most spans kept for a collector that is not taking them.
const backlog = 2048

// Context is a place in a trace: the trace, the span that is the parent of
// whatever comes next, and whether the trace is recorded.
type Context struct {
	TraceID string // 32 hex digits
	SpanID  string // 16 hex digits
	Sampled bool
}

var traceparent = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$`)

// Parse reads a traceparent header, version 00.
func Parse(header string) (Context, bool) {
	m := traceparent.FindStringSubmatch(header)
	if m == nil || m[1] == strings.Repeat("0", 32) || m[2] == strings.Repeat("0", 16) {
		return Context{}, false
	}
	flags, _ := strconv.ParseUint(m[3], 16, 8)
	return Context{TraceID: m[1], SpanID: m[2], Sampled: flags&1 == 1}, true
}

// String is the context as a traceparent header.
func (c Context) String() string {
	flags := "00"
	if c.Sampled {
		flags = "01"
	}
	return "00-" + c.TraceID + "-" + c.SpanID + "-" + flags
}

type contextKey struct{}

// Inject writes the trace ctx is in to header, for whatever is called next
// to continue; a ctx in no trace leaves header as it is.
func Inject(header http.Header, ctx context.Context) {
	if c, ok := ctx.Value(contextKey{}).(Context); ok {
		header.Set(Header, c.String())
	}
}

// span is one recorded span, as OTLP's JSON has it.
type span struct {
	TraceID    string      `json:"traceId"`
	SpanID     string      `json:"spanId"`
	Parent     string      `json:"parentSpanId,omitempty"`
	Name       string      `json:"name"`
	Kind       int         `json:"kind"`
	Start      string      `json:"startTimeUnixNano"`
	End        string      `json:"endTimeUnixNano"`
	Attributes []attribute `json:"attributes"`
	Status     struct {
		Code int `json:"code,omitempty"`
	} `json:"status"`
}

type attribute struct {
	Key   string `json:"key"`
	Value struct {
		String string `json:"stringValue"`
	} `json:"value"`
}

func attr(key, value string) attribute {
	a := attribute{Key: key}
	a.Value.String = value
	return a
}

// Tracer records a service's spans and sends them to its collector. It is
// safe for concurrent use; a nil Tracer does nothing.
type Tracer struct {
	service, endpoint string
	client            *http.Client
	log               *slog.Logger

	mu      sync.Mutex
	pending []span
	failing bool
}

// New returns a tracer for service that sends to the collector at endpoint,
// such as http://jaeger:4318; with no endpoint it returns nil, which traces
// nothing.
func New(service, endpoint string, log *slog.Logger) *Tracer {
	if endpoint == "" {
		return nil
	}
	return &Tracer{service: service, endpoint: strings.TrimRight(endpoint, "/") + "/v1/traces",
		client: &http.Client{Timeout: 10 * time.Second}, log: log}
}

func newID(bytes int) string {
	b := make([]byte, bytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// status records the status a handler answered with.
type status struct {
	http.ResponseWriter
	code int
}

func (s *status) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets a handler reach the writer's own abilities, such as flushing.
func (s *status) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Handler records a span for each request next serves: in the trace the
// request's traceparent names, as a child of the caller's span, or in a new
// trace when it names none. The request's context then holds the span, for
// Inject to hand on. A span is named by the route that matched, never the
// path, which holds ids and may hold a token; a 5xx marks it an error. A
// trace its caller does not sample is handed on and not recorded.
func (t *Tracer) Handler(next http.Handler) http.Handler {
	if t == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parent, continued := Parse(r.Header.Get(Header))
		here := Context{TraceID: parent.TraceID, SpanID: newID(8), Sampled: parent.Sampled}
		if !continued {
			here.TraceID, here.Sampled = newID(16), true
		}
		started := time.Now()
		answered := &status{ResponseWriter: w, code: http.StatusOK}
		r = r.WithContext(context.WithValue(r.Context(), contextKey{}, here))
		next.ServeHTTP(answered, r)
		if !here.Sampled {
			return
		}
		s := span{TraceID: here.TraceID, SpanID: here.SpanID, Parent: parent.SpanID, Name: r.Method + " unmatched", Kind: 2,
			Start: strconv.FormatInt(started.UnixNano(), 10), End: strconv.FormatInt(time.Now().UnixNano(), 10),
			Attributes: []attribute{attr("http.request.method", r.Method), attr("http.response.status_code", strconv.Itoa(answered.code))}}
		if r.Pattern != "" {
			s.Name = r.Pattern
			if !strings.HasPrefix(r.Pattern, r.Method+" ") {
				s.Name = r.Method + " " + r.Pattern
			}
			s.Attributes = append(s.Attributes, attr("http.route", strings.TrimPrefix(r.Pattern, r.Method+" ")))
		}
		if answered.code >= 500 {
			s.Status.Code = 2
		}
		t.keep(s)
	})
}

// keep holds a span for the next Flush; past the backlog, the oldest go.
func (t *Tracer) keep(s span) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.pending) >= backlog {
		t.pending = t.pending[len(t.pending)-backlog+1:]
	}
	t.pending = append(t.pending, s)
}

// Flush sends the spans gathered so far. Spans a collector does not take
// wait for the next Flush, up to the backlog; the service is told once that
// its traces are not arriving, and once when they arrive again.
func (t *Tracer) Flush(ctx context.Context) {
	if t == nil {
		return
	}
	t.mu.Lock()
	spans := t.pending
	t.pending = nil
	t.mu.Unlock()
	if len(spans) == 0 {
		return
	}
	body, err := json.Marshal(map[string]any{"resourceSpans": []any{map[string]any{
		"resource":   map[string]any{"attributes": []attribute{attr("service.name", t.service)}},
		"scopeSpans": []any{map[string]any{"scope": map[string]string{"name": "livepeer-fleet-management"}, "spans": spans}},
	}}})
	if err == nil {
		err = t.post(ctx, body)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err != nil {
		// Back in front of whatever gathered meanwhile, within the backlog.
		t.pending = append(spans, t.pending...)
		if len(t.pending) > backlog {
			t.pending = t.pending[len(t.pending)-backlog:]
		}
		if !t.failing {
			t.failing = true
			t.log.Warn("traces are not reaching the collector; they wait, up to a bound, and the service goes on", "event", "traces_unsent",
				"error", err.Error())
		}
		return
	}
	if t.failing {
		t.failing = false
		t.log.Info("traces reach the collector again", "event", "traces_sent_again")
	}
}

func (t *Tracer) post(ctx context.Context, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("the collector answered %d", resp.StatusCode)
	}
	return nil
}

// sendWithin is how long one post to the collector may take.
const sendWithin = 5 * time.Second

// Run sends what has gathered every interval until ctx ends, and then what
// is left. A post is bounded by sendWithin and not by ctx: one cut off when
// the service stops may have reached the collector, and its spans would be
// sent again with what is left.
func (t *Tracer) Run(ctx context.Context, every time.Duration) {
	if t == nil {
		return
	}
	send := func() {
		within, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendWithin)
		defer cancel()
		t.Flush(within)
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			send()
			return
		case <-ticker.C:
			send()
		}
	}
}
