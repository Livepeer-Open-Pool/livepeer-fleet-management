// Package runtime is what the fleet agent serves on its tunnel: the relay's
// requests, routed to the apps on this server.
package runtime

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/types"
)

// Handler routes the relay's /d/{deployment}/{path...} to that deployment's
// app at {path...}. Apps were validated when the config was parsed.
func Handler(apps []types.App, log *slog.Logger) http.Handler {
	proxies := make(map[string]http.Handler, len(apps))
	for _, a := range apps {
		target, _ := url.Parse(a.URL)
		proxies[a.Deployment] = proxy(a.Deployment, target, log)
	}
	route := func(w http.ResponseWriter, r *http.Request) {
		p, ok := proxies[r.PathValue("deployment")]
		if !ok {
			fail(w, http.StatusNotFound, "this server does not serve that deployment")
			return
		}
		p.ServeHTTP(w, r)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/d/{deployment}", route)
	mux.HandleFunc("/d/{deployment}/{path...}", route)
	return mux
}

func proxy(deployment string, target *url.URL, log *slog.Logger) http.Handler {
	return &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
			req.Out.URL.Path = strings.TrimRight(target.Path, "/") + "/" + req.In.PathValue("path")
			req.Out.URL.RawPath = ""
			req.Out.URL.RawQuery = req.In.URL.RawQuery
			req.Out.Host = target.Host
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Warn("the app did not answer", "event", "app_failed", "deployment_id", deployment,
				"session_id", r.Header.Get("Livepeer-Session-Id"), "error", err)
			fail(w, http.StatusBadGateway, "the app did not answer")
		},
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
