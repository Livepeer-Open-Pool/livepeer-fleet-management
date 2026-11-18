// Package metrics serves a service's metrics in Prometheus's text format,
// as the node serves its own, on a listener of the service's own: no address
// a service offers anyone else ever answers /metrics. Labels take few
// values: a deployment, a route, a state; never a session, a server or a
// request.
package metrics

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry holds one service's metrics.
type Registry struct{ reg *prometheus.Registry }

// New returns a registry that already measures the Go runtime and the
// process.
func New() *Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return &Registry{reg: reg}
}

// Counter counts what happens, under its labels' values.
type Counter struct{ vec *prometheus.CounterVec }

// Add counts n more, under these values of the counter's labels.
func (c Counter) Add(n float64, values ...string) { c.vec.WithLabelValues(values...).Add(n) }

// Counter makes a counter. A name ends in _total.
func (r *Registry) Counter(name, help string, labels ...string) Counter {
	vec := prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: help}, labels)
	r.reg.MustRegister(vec)
	return Counter{vec}
}

// Emit gives one value of a metric read at scrape time, under these values
// of its labels.
type Emit func(value float64, values ...string)

// Gauge is read when the service is scraped: read emits what is so now. Most
// of what a service knows it already keeps, and this reads it where it is.
func (r *Registry) Gauge(name, help string, labels []string, read func(Emit)) {
	r.reg.MustRegister(&reading{prometheus.NewDesc(name, help, labels, nil), prometheus.GaugeValue, read})
}

// Total is a counter read when the service is scraped, from a count the
// service keeps itself; it must never go down while the service runs.
func (r *Registry) Total(name, help string, labels []string, read func(Emit)) {
	r.reg.MustRegister(&reading{prometheus.NewDesc(name, help, labels, nil), prometheus.CounterValue, read})
}

// reading collects one metric by asking the service.
type reading struct {
	desc *prometheus.Desc
	kind prometheus.ValueType
	read func(Emit)
}

func (g *reading) Describe(ch chan<- *prometheus.Desc) { ch <- g.desc }

func (g *reading) Collect(ch chan<- prometheus.Metric) {
	g.read(func(value float64, values ...string) {
		// A value under the wrong number of labels is dropped, not served wrong.
		if m, err := prometheus.NewConstMetric(g.desc, g.kind, value, values...); err == nil {
			ch <- m
		}
	})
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

// HTTP counts the requests next serves, as <name>_requests_total by route,
// method and status, and times them, as <name>_request_duration_seconds by
// route. The route is the pattern that matched, such as "GET
// /v1/servers/{id}" without its method, and "none" when none did: never the
// path, which holds ids.
func (r *Registry) HTTP(name string, next http.Handler) http.Handler {
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{Name: name + "_requests_total", Help: "Requests served."},
		[]string{"route", "method", "code"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: name + "_request_duration_seconds",
		Help: "How long requests took to serve.", Buckets: prometheus.ExponentialBuckets(0.001, 4, 8)}, []string{"route"})
	r.reg.MustRegister(requests, duration)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		started := time.Now()
		answered := &status{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(answered, req)
		route := "none"
		if req.Pattern != "" {
			route = req.Pattern
			// A pattern may begin with its method, which has a label of its own.
			if method := req.Method + " "; len(route) > len(method) && route[:len(method)] == method {
				route = route[len(method):]
			}
		}
		requests.WithLabelValues(route, req.Method, strconv.Itoa(answered.code)).Inc()
		duration.WithLabelValues(route).Observe(time.Since(started).Seconds())
	})
}

// Handler serves the metrics at /metrics, and /healthz for whoever checks
// the listener.
func (r *Registry) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{}))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}

// Serve serves the metrics on l until ctx ends.
func (r *Registry) Serve(ctx context.Context, l net.Listener, log *slog.Logger) error {
	server := &http.Server{Handler: r.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	log.Info("serving metrics", "event", "metrics_start", "listen", l.Addr().String())
	if err := server.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
