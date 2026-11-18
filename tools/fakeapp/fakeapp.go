// Package fakeapp is a stand-in for the app container a deployment runs on a
// GPU server. It answers health checks, starts live sessions the way a live
// runner does, and echoes every other request, headers included, so tests can
// see exactly what reached the server.
package fakeapp

import (
	"encoding/json"
	"io"
	"net/http"
)

// Echo is the answer to every request but /healthz.
type Echo struct {
	App       string              `json:"app"`
	Method    string              `json:"method"`
	Path      string              `json:"path"`
	Query     string              `json:"query"`
	Headers   map[string][]string `json:"headers"`
	BodyBytes int64               `json:"body_bytes"`
}

// Handler serves the fake app named name.
func Handler(name string) http.Handler { return NewHandler(name, http.DefaultClient) }

// NewHandler serves the fake app named name, calling the node with client.
func NewHandler(name string, client *http.Client) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("POST /v1/live/start", liveStart(client))
	ev := &events{seen: map[string][]string{}}
	mux.HandleFunc("POST /v1/live/events", ev.tell)
	mux.HandleFunc("GET /v1/live/events", ev.list)
	mux.HandleFunc("POST /v1/live/events/refuse", ev.turnAway)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		n, _ := io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(Echo{
			App: name, Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
			Headers: r.Header, BodyBytes: n,
		})
	})
	return mux
}
