package cors_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/cors"
)

func TestReadsTheSitesOrigins(t *testing.T) {
	got, err := cors.Parse([]byte(`{"origins":["https://app.open-pool.com","http://localhost:5173"]}`))
	if err != nil || !reflect.DeepEqual(got, []string{"https://app.open-pool.com", "http://localhost:5173"}) {
		t.Fatalf("%v, %v", got, err)
	}
	if got, err := cors.Parse(nil); err != nil || len(got) != 0 {
		t.Fatalf("no section: %v, %v", got, err)
	}
	for _, bad := range []string{`{"origins":["app.open-pool.com"]}`, `{"origins":["https://app.open-pool.com/"]}`,
		`{"origins":["https://app.open-pool.com/members"]}`, `{"origin":["https://app.open-pool.com"]}`} {
		if _, err := cors.Parse([]byte(bad)); err == nil {
			t.Errorf("%s: took it", bad)
		}
	}
}

func TestOnlyTheSitesOriginsCallFromABrowser(t *testing.T) {
	handler := cors.Wrap([]string{"https://admin.open-pool.com"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	send := func(method, path, origin string, preflight bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if preflight {
			r.Header.Set("Access-Control-Request-Method", "POST")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	w := send(http.MethodOptions, "/v1/applications", "https://admin.open-pool.com", true)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "https://admin.open-pool.com" ||
		w.Header().Get("Access-Control-Allow-Headers") != "Authorization, Content-Type" {
		t.Fatalf("a preflight from the admin site: %d %v", w.Code, w.Header())
	}
	if w := send(http.MethodGet, "/v1/applications", "https://admin.open-pool.com", false); w.Code != http.StatusTeapot ||
		w.Header().Get("Access-Control-Allow-Origin") != "https://admin.open-pool.com" {
		t.Fatalf("a call from the admin site: %d %v", w.Code, w.Header())
	}
	if w := send(http.MethodOptions, "/v1/applications", "https://evil.example", true); w.Code != http.StatusForbidden ||
		w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("a preflight from elsewhere: %d %v", w.Code, w.Header())
	}
	if w := send(http.MethodGet, "/v1/applications", "https://evil.example", false); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("a call from elsewhere: %v", w.Header())
	}
	// The redemption reader's endpoint is no browser's.
	if w := send(http.MethodOptions, "/v1/redemptions", "https://admin.open-pool.com", true); w.Code != http.StatusForbidden {
		t.Fatalf("a preflight for the reader's endpoint: %d", w.Code)
	}
	if w := send(http.MethodGet, "/v1/terms", "", false); w.Code != http.StatusTeapot {
		t.Fatalf("a call with no origin: %d", w.Code)
	}
}
