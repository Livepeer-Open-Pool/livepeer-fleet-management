package tlsproxy_test

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/tlsproxy"
)

func TestRequestsReachTheUpstreamWithTheirPathQueryAndBody(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, _ = io.WriteString(w, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+string(body))
	}))
	defer upstream.Close()
	proxy := httptest.NewTLSServer(tlsproxy.Handler(mustParse(t, upstream.URL)))
	defer proxy.Close()

	resp, err := proxy.Client().Post(proxy.URL+"/ai/trickle/c1/0?x=1", "text/plain", strings.NewReader("segment"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "POST /ai/trickle/c1/0?x=1 segment" {
		t.Fatalf("got %q", body)
	}
}

// Trickle readers wait on a segment as it is written; the proxy must pass
// each part on as it comes, not when the upstream finishes.
func TestAStreamedAnswerArrivesAsItIsWritten(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "first\n")
		w.(http.Flusher).Flush()
		<-release
		_, _ = io.WriteString(w, "second\n")
	}))
	defer upstream.Close()
	defer close(release)
	proxy := httptest.NewTLSServer(tlsproxy.Handler(mustParse(t, upstream.URL)))
	defer proxy.Close()

	resp, err := proxy.Client().Get(proxy.URL + "/ai/trickle/c1/0")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	line := make(chan string, 1)
	go func() {
		l, _ := bufio.NewReader(resp.Body).ReadString('\n')
		line <- l
	}()
	select {
	case got := <-line:
		if got != "first\n" {
			t.Fatalf("got %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the first part waited for the whole answer")
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
