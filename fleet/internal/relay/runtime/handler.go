// Package runtime is the relay's HTTP face: the runner endpoint the node
// proxies sessions into.
package runtime

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// paymentHeaders carry the gateway's payment to the node. The node forwards
// every request header, but payment is the node's business alone, so these
// stop here and never reach a server.
var paymentHeaders = []string{"Livepeer-Payment", "Livepeer-Segment"}

// Handler serves each deployment under /d/{deployment}/, the runner_url the
// relay registers. A deployment its servers serve goes over a server's
// tunnel; one with an app_url goes to that app, where the node's path
// /d/echo/v1/chat arrives as /v1/chat. Session headers pass through untouched.
func Handler(deployments []types.Deployment, fleet *service.Fleet, log *slog.Logger) (http.Handler, error) {
	proxies := make(map[string]http.Handler, len(deployments))
	for _, d := range deployments {
		if d.AppURL == "" {
			proxies[d.ID] = tunneled(d.ID, fleet, log)
			continue
		}
		target, err := url.Parse(d.AppURL)
		if err != nil {
			return nil, fmt.Errorf("deployment %s: app_url: %w", d.ID, err)
		}
		proxies[d.ID] = proxy(d.ID, target, log)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	route := func(w http.ResponseWriter, r *http.Request) {
		p, ok := proxies[r.PathValue("deployment")]
		if !ok {
			fail(w, http.StatusNotFound, "no such deployment on this relay")
			return
		}
		p.ServeHTTP(w, r)
	}
	mux.HandleFunc("/d/{deployment}", route)
	mux.HandleFunc("/d/{deployment}/{path...}", route)
	return mux, nil
}

func proxy(deployment string, target *url.URL, log *slog.Logger) http.Handler {
	return &httputil.ReverseProxy{
		FlushInterval: -1, // stream: server-sent events and long responses flush as they come
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
			req.Out.URL.Path = strings.TrimRight(target.Path, "/") + "/" + req.In.PathValue("path")
			req.Out.URL.RawPath = ""
			req.Out.URL.RawQuery = req.In.URL.RawQuery
			req.Out.Host = target.Host
			for _, name := range paymentHeaders {
				req.Out.Header.Del(name)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Warn("the deployment's app did not answer", "event", "proxy_failed", "deployment_id", deployment,
				"session_id", r.Header.Get("Livepeer-Session-Id"), "error", err)
			fail(w, http.StatusBadGateway, "the deployment's app did not answer")
		},
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
