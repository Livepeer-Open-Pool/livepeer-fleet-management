// Package runtime is the relay's HTTP face: the runner endpoint the node
// proxies sessions into, and the tunnel endpoint servers dial.
package runtime

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// paymentHeaders carry the gateway's payment to the node. The node forwards
// every request header, but payment is the node's business alone, so these
// stop here and never reach a server.
var paymentHeaders = []string{"Livepeer-Payment", "Livepeer-Segment"}

// Handler serves each deployment under /d/{deployment}/, the runner_url the
// relay registers: each request goes to its session's server, over that
// server's tunnel. Session headers pass through untouched.
func Handler(deployments []types.Deployment, fleet *service.Fleet, log *slog.Logger) http.Handler {
	routes := make(map[string]http.Handler, len(deployments))
	for _, d := range deployments {
		routes[d.ID] = tunneled(d.ID, fleet, log)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	route := func(w http.ResponseWriter, r *http.Request) {
		h, ok := routes[r.PathValue("deployment")]
		if !ok {
			fail(w, http.StatusNotFound, "no such deployment on this relay")
			return
		}
		h.ServeHTTP(w, r)
	}
	mux.HandleFunc("/d/{deployment}", route)
	mux.HandleFunc("/d/{deployment}/{path...}", route)
	return mux
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
