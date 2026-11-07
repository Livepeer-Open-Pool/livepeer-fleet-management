package runtime_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type request struct{ method, path, body string }

// answering is the pool's API answering each "METHOD /path?query" in routes
// with its body, and recording every request it was asked.
func answering(t *testing.T, routes map[string]string) (*httptest.Server, *[]request) {
	t.Helper()
	var asked []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		key := r.Method + " " + r.URL.Path
		if r.URL.RawQuery != "" {
			key += "?" + r.URL.RawQuery
		}
		asked = append(asked, request{r.Method, key[len(r.Method)+1:], string(body)})
		answer, ok := routes[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"no such thing"}`))
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

func example(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(examples + "valid/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustSay(t *testing.T, out string, wants ...string) {
	t.Helper()
	got := lines(out)
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
}

func TestReadsAndPublishesTerms(t *testing.T) {
	srv, asked := answering(t, map[string]string{
		"GET /v1/terms":  example(t, "terms-in-force"),
		"POST /v1/terms": example(t, "terms"),
	})
	code, out, errs := run(t, srv, "operator-pool-token", "terms")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustSay(t, out, "SCOPE VERSION SHA-256 PUBLISHED\n", "global 2 4f6c7e0b", "regional 1 0a1b2c3d")

	file := filepath.Join(t.TempDir(), "terms.md")
	if err := os.WriteFile(file, []byte("Be good.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs = run(t, srv, "operator-pool-token", "publish-terms", "global", file)
	if code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustSay(t, out, "In force: global terms, version 2, sha256 4f6c7e0b")
	if got := (*asked)[1]; got.path != "/v1/terms" || got.body != `{"scope":"global","body":"Be good.\n"}` {
		t.Fatalf("asked %+v", got)
	}
	if code, _, errs := run(t, srv, "operator-pool-token", "publish-terms", "global", "/no/such/file"); code != 1 ||
		!strings.Contains(errs, "/no/such/file") {
		t.Fatalf("a missing file: exit %d: %q", code, errs)
	}
}

func TestDecidesApplications(t *testing.T) {
	app := example(t, "application")
	srv, asked := answering(t, map[string]string{
		"GET /v1/applications?status=pending":        `{"applications":[` + app + `]}`,
		"GET /v1/applications/3f9a2c1b7d4e":          app,
		"POST /v1/applications/3f9a2c1b7d4e/approve": example(t, "member"),
		"POST /v1/applications/3f9a2c1b7d4e/reject":  example(t, "application.rejected"),
	})
	code, out, errs := run(t, srv, "operator-pool-token", "applications", "pending")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustSay(t, out, "ID STATUS NAME ADDRESS SERVERS APPLIED\n",
		"3f9a2c1b7d4e pending Alice 0x8ba1f109551bD432803012645Ac136ddd64DBA72 1 2026-11-07 12:00 UTC\n")

	_, out, _ = run(t, srv, "operator-pool-token", "application", "3f9a2c1b7d4e")
	mustSay(t, out, "Alice (0x8ba1f109551bD432803012645Ac136ddd64DBA72), pending", "big: 2 x NVIDIA RTX 4090",
		"global terms version 1, regional terms version 2")

	code, out, errs = run(t, srv, "operator-pool-token", "approve", "3f9a2c1b7d4e", "chat,transcribe", "-")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustSay(t, out, "member 5b0e7d2a91c4", "5b0e7d2a91c4-1 big chat registered", "5b0e7d2a91c4-2 small registering")
	if got := (*asked)[2].body; got != `{"servers":[{"deployments":["chat","transcribe"]},{"deployments":[]}]}` {
		t.Fatalf("approved with %s", got)
	}
	code, out, _ = run(t, srv, "operator-pool-token", "reject", "3f9a2c1b7d4e", "We", "have", "enough", "4090s.")
	if code != 0 || (*asked)[3].body != `{"reason":"We have enough 4090s."}` {
		t.Fatalf("exit %d, asked %+v", code, (*asked)[3])
	}
	mustSay(t, out, "rejected")
}

func TestDecidesRequestsForServers(t *testing.T) {
	srv, asked := answering(t, map[string]string{
		"GET /v1/server-requests":                       `{"requests":[` + example(t, "server-request") + `]}`,
		"POST /v1/server-requests/9d3c0a7e5f21/approve": example(t, "member-server"),
		"POST /v1/server-requests/9d3c0a7e5f21/decline": example(t, "server-request"),
	})
	_, out, _ := run(t, srv, "operator-pool-token", "requests")
	mustSay(t, out, "ID STATUS MEMBER SERVER ASKED\n", "9d3c0a7e5f21 pending 5b0e7d2a91c4 third: 1 x NVIDIA RTX 4090 2026-11-09 10:00 UTC\n")
	if code, _, errs := run(t, srv, "operator-pool-token", "approve-request", "9d3c0a7e5f21", "chat"); code != 0 ||
		(*asked)[1].body != `{"deployments":["chat"]}` {
		t.Fatalf("exit %d: %s; asked %+v", code, errs, (*asked)[1])
	}
	if code, _, _ := run(t, srv, "operator-pool-token", "decline-request", "9d3c0a7e5f21", "No", "A100s."); code != 0 ||
		(*asked)[2].body != `{"reason":"No A100s."}` {
		t.Fatalf("exit %d; asked %+v", code, (*asked)[2])
	}
}

func TestBansAndUnbansMembers(t *testing.T) {
	member := example(t, "member")
	srv, asked := answering(t, map[string]string{
		"GET /v1/members":                     `{"members":[` + member + `]}`,
		"GET /v1/members/5b0e7d2a91c4":        member,
		"POST /v1/members/5b0e7d2a91c4/ban":   example(t, "member.banned"),
		"POST /v1/members/5b0e7d2a91c4/unban": member,
	})
	_, out, _ := run(t, srv, "operator-pool-token", "members")
	mustSay(t, out, "ID STATUS NAME ADDRESS SERVERS SINCE\n",
		"5b0e7d2a91c4 active Alice 0x8ba1f109551bD432803012645Ac136ddd64DBA72 2 2026-11-08 09:30 UTC\n")
	_, out, _ = run(t, srv, "operator-pool-token", "member", "5b0e7d2a91c4")
	mustSay(t, out, "Alice (0x8ba1f109551bD432803012645Ac136ddd64DBA72), active", "5b0e7d2a91c4-1 big chat registered")
	_, out, _ = run(t, srv, "operator-pool-token", "ban", "5b0e7d2a91c4", "Returned", "empty", "answers.")
	mustSay(t, out, "banned: Returned empty answers to paying customers.", "not yet applied in fleet control")
	run(t, srv, "operator-pool-token", "unban", "5b0e7d2a91c4")
	want := []request{
		{"GET", "/v1/members", ""}, {"GET", "/v1/members/5b0e7d2a91c4", ""},
		{"POST", "/v1/members/5b0e7d2a91c4/ban", `{"reason":"Returned empty answers."}`}, {"POST", "/v1/members/5b0e7d2a91c4/unban", ""},
	}
	if !reflect.DeepEqual(*asked, want) {
		t.Fatalf("asked %+v", *asked)
	}
}

func TestRetiresAMembersServer(t *testing.T) {
	srv, asked := answering(t, map[string]string{
		"POST /v1/members/5b0e7d2a91c4/servers/5b0e7d2a91c4-2/retire": example(t, "member-server.retired"),
	})
	_, out, _ := run(t, srv, "operator-pool-token", "retire-server", "5b0e7d2a91c4", "5b0e7d2a91c4-2")
	mustSay(t, out, "5b0e7d2a91c4-2 small retired")
	if want := []request{{"POST", "/v1/members/5b0e7d2a91c4/servers/5b0e7d2a91c4-2/retire", ""}}; !reflect.DeepEqual(*asked, want) {
		t.Fatalf("asked %+v", *asked)
	}
}

func TestChangesWhatAMembersServerRuns(t *testing.T) {
	srv, asked := answering(t, map[string]string{
		"PUT /v1/members/3f9a2c1b7d4e/servers/3f9a2c1b7d4e-1/deployments": example(t, "member-server"),
	})
	_, out, _ := run(t, srv, "operator-pool-token", "set-server-deployments", "3f9a2c1b7d4e", "3f9a2c1b7d4e-1", "chat:4,image")
	mustSay(t, out, "3f9a2c1b7d4e-1")
	mustSay(t, out, "chat")
	want := []request{{"PUT", "/v1/members/3f9a2c1b7d4e/servers/3f9a2c1b7d4e-1/deployments",
		`{"deployments":["chat","image"],"capacities":[{"deployment_id":"chat","capacity":4}]}`}}
	if !reflect.DeepEqual(*asked, want) {
		t.Fatalf("asked %+v", *asked)
	}
}
