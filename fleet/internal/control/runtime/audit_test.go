package runtime_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// audit reads the newest entries of fleet control's audit log.
func (a api) audit() []contracts.AuditEntry {
	a.t.Helper()
	var page contracts.AuditPage
	if status, body := a.call("GET", "/v1/audit?limit=100", "", &page); status != 200 {
		a.t.Fatalf("GET /v1/audit: %d %s", status, body)
	}
	return page.Entries
}

// Every change made through the Control API leaves one entry: who, what and
// to what. Reading leaves none.
func TestEachChangeAnOperatorMakesIsRecordedWithTheirName(t *testing.T) {
	a := controlAPI(t)
	var alice contracts.OperatorToken
	a.call("POST", "/v1/operators", `{"name":"alice"}`, &alice)
	if got := a.audit(); len(got) != 1 || got[0].Actor != "owner" || got[0].Action != "operator.add" || got[0].Subject != "alice" {
		t.Fatalf("the owner added alice: %+v", got)
	}

	hold := "/v1/servers/gpu-1/instances/chat/hold"
	for i, c := range []struct {
		as, method, path, body  string
		action, subject, detail string
	}{
		{alice.Token, "PUT", "/v1/deployments/chat", deployment("chat", "0.002"), "deployment.put", "chat", "0.002 USD a request"},
		{alice.Token, "PUT", "/v1/deployments/chat/test", chatTest, "test.put", "chat", "POST /v1/chat/completions"},
		{token, "POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":["chat"]}`, "server.add", "gpu-1", "runs chat"},
		{alice.Token, "PUT", hold, `{"rotation":"out","reason":"checking it"}`, "instance.hold", "gpu-1/chat", "out: checking it"},
		{alice.Token, "DELETE", hold, "", "instance.release", "gpu-1/chat", ""},
		{alice.Token, "PUT", "/v1/servers/gpu-1/instances/chat/capacity", `{"capacity":2}`, "instance.cap", "gpu-1/chat", "takes 2"},
		{alice.Token, "POST", "/v1/servers/gpu-1/credential", "", "server.credential", "gpu-1", ""},
		{alice.Token, "PUT", "/v1/servers/gpu-1/deployments", `{"deployments":[]}`, "server.assign", "gpu-1", "runs nothing"},
		{alice.Token, "POST", "/v1/servers/gpu-1/retire", "", "server.retire", "gpu-1", ""},
		{token, "DELETE", "/v1/servers/gpu-1", "", "server.remove", "gpu-1", ""},
		{alice.Token, "DELETE", "/v1/deployments/chat/test", "", "test.delete", "chat", ""},
		{alice.Token, "DELETE", "/v1/deployments/chat", "", "deployment.delete", "chat", ""},
		{token, "DELETE", "/v1/operators/alice", "", "operator.remove", "alice", ""},
	} {
		who := "alice"
		if c.as == token {
			who = "owner"
		}
		if status, body := a.callAs(c.as, c.method, c.path, c.body, nil); status >= 300 {
			t.Fatalf("%s %s: %d %s", c.method, c.path, status, body)
		}
		got := a.audit()
		if len(got) != i+2 {
			t.Fatalf("after %s %s: %d entries, want %d: %+v", c.method, c.path, len(got), i+2, got[0])
		}
		if e := got[0]; e.Actor != who || e.Action != c.action || e.Subject != c.subject || !strings.Contains(e.Detail, c.detail) {
			t.Errorf("%s %s: recorded %+v; want %s %s %s, with %q", c.method, c.path, e, who, c.action, c.subject, c.detail)
		}
	}
}

func TestAFileATestUploadsIsRecorded(t *testing.T) {
	a := controlAPI(t)
	if status, body := upload(t, a, "clip.mp3", "audio/mpeg", []byte("ID3 a clip")); status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	if got := a.audit(); len(got) != 1 || got[0].Actor != "owner" || got[0].Action != "test_file.upload" ||
		!strings.HasPrefix(got[0].Subject, "sha256:") || !strings.Contains(got[0].Detail, "clip.mp3") {
		t.Fatalf("the upload: %+v", got)
	}
}

// What reads, what is refused, and what relays report, changes nothing an
// operator did, and leaves no entry. No entry holds a credential or a token.
func TestOnlyChangesAreRecordedAndNeverASecret(t *testing.T) {
	a := controlAPI(t)
	var issued contracts.ServerCredential
	var alice contracts.OperatorToken
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":["chat"]}`, &issued)
	a.call("POST", "/v1/operators", `{"name":"alice"}`, &alice)
	before := len(a.audit())

	a.call("GET", "/v1/servers", "", nil)
	a.call("GET", "/v1/deployments/chat", "", nil)
	a.call("PUT", "/v1/deployments/chat", strings.Replace(deployment("chat", "0.002"), `"capacity":4`, `"capacity":0`, 1), nil)
	a.call("DELETE", "/v1/deployments/chat", "", nil) // refused: gpu-1 runs it
	a.call("DELETE", "/v1/servers/no-such", "", nil)
	a.callAs(alice.Token, "POST", "/v1/operators", `{"name":"bob"}`, nil) // refused: not the owner
	a.report("1:ok")
	a.callAs(relayToken, "POST", "/v1/relay/status", `{"relay_id":"relay-1","revision":1,"servers":[]}`, nil)

	_, body := a.call("GET", "/v1/audit?limit=100", "", nil)
	if got := len(a.audit()); got != before {
		t.Fatalf("%d entries after reads, refusals and a relay's reports; want %d:\n%s", got, before, body)
	}
	if strings.Contains(body, issued.Credential) || strings.Contains(body, alice.Token) {
		t.Fatalf("the log holds a secret:\n%s", body)
	}
}

func TestTheAuditLogIsReadAPageAtATimeByOperatorsOnly(t *testing.T) {
	a := controlAPI(t)
	for _, name := range []string{"a", "b", "c"} {
		a.call("POST", "/v1/operators", `{"name":"`+name+`"}`, nil)
	}
	var page contracts.AuditPage
	if status, body := a.call("GET", "/v1/audit?limit=2", "", &page); status != 200 || len(page.Entries) != 2 ||
		page.Entries[0].Subject != "c" || page.NextBefore != 2 {
		t.Fatalf("the newest two: %d %s", status, body)
	}
	if a.call("GET", "/v1/audit?limit=2&before=2", "", &page); len(page.Entries) != 1 || page.Entries[0].Subject != "a" || page.NextBefore != 0 {
		t.Fatalf("the rest: %+v", page)
	}
	for _, q := range []string{"limit=0", "limit=1001", "limit=x", "before=-1"} {
		if status, _ := a.call("GET", "/v1/audit?"+q, "", nil); status != http.StatusBadRequest {
			t.Errorf("?%s: %d, want 400", q, status)
		}
	}
	if status, _ := a.callAs(relayToken, "GET", "/v1/audit", "", nil); status != http.StatusUnauthorized {
		t.Errorf("a relay's token reads no audit log: %d", status)
	}
}
