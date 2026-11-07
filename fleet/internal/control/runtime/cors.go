package runtime

import (
	"net/http"
	"slices"
	"strings"
)

// consoleCORS lets the fleet console, served from one of origins, call the
// operator's API from a browser: it answers preflights and names the origin
// on every answer, refusals included, so the console can read why. Relays'
// endpoints and other origins get nothing: a browser there reads nothing.
func consoleCORS(origins []string, next http.Handler) http.Handler {
	if len(origins) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := origin != "" && slices.Contains(origins, origin) && !strings.HasPrefix(r.URL.Path, "/v1/relay/")
		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		if r.Method != http.MethodOptions || r.Header.Get("Access-Control-Request-Method") == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !allowed {
			fail(w, http.StatusForbidden, "this origin may not call the Control API from a browser")
			return
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
	})
}
