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
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tracing"
)

// Handler routes the relay's /d/{deployment}/{path...} to that deployment's
// app at {path...}: the one the config names, if it does, or else the one
// the agent runs from its desired state, which runs finds. The config's apps
// were validated when it was parsed.
func Handler(apps []types.App, runs func(deployment string) (*url.URL, bool), log *slog.Logger) http.Handler {
	configured := make(map[string]http.Handler, len(apps))
	for _, a := range apps {
		target, _ := url.Parse(a.URL)
		configured[a.Deployment] = proxy(a.Deployment, target, log)
	}
	route := func(w http.ResponseWriter, r *http.Request) {
		deployment := r.PathValue("deployment")
		if p, ok := configured[deployment]; ok {
			p.ServeHTTP(w, r)
			return
		}
		if runs != nil {
			if target, ok := runs(deployment); ok {
				proxy(deployment, target, log).ServeHTTP(w, r)
				return
			}
		}
		fail(w, http.StatusNotFound, "this server does not serve that deployment")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/d/{deployment}", route)
	mux.HandleFunc("/d/{deployment}/{path...}", route)
	return mux
}

// idlePerApp is how many idle connections the agent keeps to each app: at
// least as many requests as an app takes at once, so a busy app's requests
// reuse connections rather than closing each one, which holds a port for a
// minute and, many at once, leaves the agent none to dial with.
const idlePerApp = 256

// toApps carries every request to the server's apps.
var toApps = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 0 // no limit across apps; idlePerApp bounds each
	t.MaxIdleConnsPerHost = idlePerApp
	return t
}()

func proxy(deployment string, target *url.URL, log *slog.Logger) http.Handler {
	return &httputil.ReverseProxy{
		Transport:     toApps,
		FlushInterval: -1,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
			req.Out.URL.Path = strings.TrimRight(target.Path, "/") + "/" + req.In.PathValue("path")
			req.Out.URL.RawPath = ""
			req.Out.URL.RawQuery = req.In.URL.RawQuery
			req.Out.Host = target.Host
			// The app is handed the agent's place in the trace.
			tracing.Inject(req.Out.Header, req.In.Context())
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
