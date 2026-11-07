// Package cors lets the pool's sites call its API from a browser: the
// member, admin and public sites, each from its own origin, which the
// "sites" section of the pool's config lists. Other origins get nothing a
// browser would let them read.
package cors

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Parse reads the "sites" section, which may be absent: then no browser
// calls the pool's API. Each origin is a scheme and a host, with a port if
// any, and nothing more.
func Parse(section []byte) ([]string, error) {
	if len(bytes.TrimSpace(section)) == 0 {
		return nil, nil
	}
	var raw struct {
		Origins []string `json:"origins"`
	}
	dec := json.NewDecoder(bytes.NewReader(section))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("pool config: sites: %w", err)
	}
	for _, o := range raw.Origins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" ||
			u.Fragment != "" || u.User != nil {
			return nil, fmt.Errorf("pool config: sites: %q is not an origin, such as https://app.open-pool.com", o)
		}
	}
	return raw.Origins, nil
}

// Wrap answers preflights from origins and names the origin on every
// answer to them, refusals included, so a site can read why. The redemption
// reader's endpoint is no browser's.
func Wrap(origins []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := origin != "" && slices.Contains(origins, origin) && !strings.HasPrefix(r.URL.Path, "/v1/redemptions")
		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		if r.Method != http.MethodOptions || r.Header.Get("Access-Control-Request-Method") == "" {
			next.ServeHTTP(w, r)
			return
		}
		if !allowed {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"this origin may not call the pool's API from a browser"}` + "\n"))
			return
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
	})
}
