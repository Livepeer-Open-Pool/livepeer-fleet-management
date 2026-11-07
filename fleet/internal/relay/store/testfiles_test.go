package store_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/store"
)

func TestARelayFetchesATestsFileFromFleetControl(t *testing.T) {
	var asked string
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization")
		if r.URL.Path != "/v1/relay/test-files/sample:speech.wav" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no file has this id"}`)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Content-Disposition", `attachment; filename="speech.wav"`)
		_, _ = io.WriteString(w, "RIFF a sound")
	}))
	defer control.Close()
	c, err := store.NewControl(control.URL, "relay-token", control.Client())
	if err != nil {
		t.Fatal(err)
	}
	f, err := c.TestFile(context.Background(), "sample:speech.wav")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "GET /v1/relay/test-files/sample:speech.wav Bearer relay-token" || f.Name != "speech.wav" || f.ContentType != "audio/wav" ||
		string(f.Data) != "RIFF a sound" {
		t.Fatalf("asked %q, got %+v", asked, f)
	}
	if _, err := c.TestFile(context.Background(), "sha256:00"); err == nil {
		t.Fatal("a file fleet control does not have")
	}
}
