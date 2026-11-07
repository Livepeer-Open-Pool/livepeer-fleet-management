package runtime_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/cli/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/cli/store"
)

const examples = "../../../../contracts/examples/"

// pool serves the contract examples as the pool's API would, for the
// operator's token, and records the paths it was asked.
func pool(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer operator-pool-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"the operator's token is missing or wrong"}`))
			return
		}
		files := map[string]string{"/v1/windows": "valid/window-list.json", "/v1/windows/2026-11-02/batch": "valid/batch.json"}
		file, ok := files[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"the window has not closed: the window from 2026-11-09"}`))
			return
		}
		body, err := os.ReadFile(examples + file)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

func run(t *testing.T, srv *httptest.Server, token string, args ...string) (int, string, string) {
	t.Helper()
	client, err := store.NewClient(srv.URL, token, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	code := runtime.Run(context.Background(), args, runtime.Env{Out: &out, Err: &errs, Client: client})
	return code, out.String(), errs.String()
}

// lines collapses each line's runs of spaces, so a test reads the table as
// words.
func lines(s string) string {
	return regexp.MustCompile(` +`).ReplaceAllString(s, " ")
}

func TestListsTheWindows(t *testing.T) {
	srv, asked := pool(t)
	code, out, errs := run(t, srv, "operator-pool-token", "windows")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	got := lines(out)
	for _, want := range []string{
		"WEEK STATE REDEEMED (ETH) USAGE (USD) OWNERS CLOSED\n",
		"2026-11-02 closed 1 100 3 2026-11-09 00:10 UTC\n",
		"2026-11-09 open 0 0.003 1 \n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
	if strings.Join(*asked, ",") != "GET /v1/windows" {
		t.Fatalf("asked %v", *asked)
	}
}

func TestPrintsABatchInEther(t *testing.T) {
	srv, _ := pool(t)
	code, out, errs := run(t, srv, "operator-pool-token", "batch", "2026-11-02")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	got := lines(out)
	for _, want := range []string{
		"The week of 2026-11-02, closed 2026-11-09 00:10 UTC\n",
		"Pot 1 ETH, 0 ETH of it carried in\n",
		"Commission 0.15 ETH (0.15)\n",
		"Payable 0.85 ETH\n",
		"Remainder 0 ETH\n",
		"Carried out 0 ETH\n",
		"OWNER USAGE (USD) PAYMENT (ETH) PAID\n",
		"member:alice 20 0.17 yes\n",
		"operator 60 0.51 kept\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
}

func TestPrintsThePoolsAnswerAsJSON(t *testing.T) {
	srv, _ := pool(t)
	code, out, _ := run(t, srv, "operator-pool-token", "--json", "batch", "2026-11-02")
	if code != 0 || !strings.Contains(out, `"payment_wei": "170000000000000000"`) {
		t.Fatalf("exit %d:\n%s", code, out)
	}
}

func TestSaysWhyThePoolRefused(t *testing.T) {
	srv, _ := pool(t)
	if code, _, errs := run(t, srv, "operator-pool-token", "batch", "2026-11-09"); code != 1 ||
		errs != "openpool: the window has not closed: the window from 2026-11-09\n" {
		t.Fatalf("exit %d: %q", code, errs)
	}
	if code, _, errs := run(t, srv, "wrong", "windows"); code != 1 || !strings.Contains(errs, "token is missing or wrong") {
		t.Fatalf("exit %d: %q", code, errs)
	}
}

func TestSaysHowToUseItWhenUsedWrongly(t *testing.T) {
	srv, asked := pool(t)
	for _, args := range [][]string{{}, {"payouts"}, {"batch"}, {"batch", "2026-11-02", "extra"}} {
		if code, _, errs := run(t, srv, "operator-pool-token", args...); code != 2 || !strings.Contains(errs, "usage: openpool") {
			t.Errorf("%v: exit %d: %q", args, code, errs)
		}
	}
	if len(*asked) != 0 {
		t.Fatalf("asked the pool %v", *asked)
	}
}
