package runtime_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// record is a session's usage, as a relay reports it.
func record(session, value string) string {
	return fmt.Sprintf(`{"record_id":"relay-1:%s","kind":"session","relay_id":"relay-1","server_id":"gpu-1","deployment_id":"live",`+
		`"owner_id":"operator","session_id":"%s","started_at":"2026-11-07T10:00:00Z","ended_at":"2026-11-07T10:30:00Z",`+
		`"duration_ms":1800000,"requests":0,"price_usd":"0.60","price_unit":"hour","value_usd":"%s"}`, session, session, value)
}

func (a api) reportUsage(records ...string) {
	a.t.Helper()
	if status, why := a.callAs(relayToken, "POST", "/v1/relay/usage", `{"records":[`+strings.Join(records, ",")+`]}`, nil); status != 204 {
		a.t.Fatalf("report usage: %d %s", status, why)
	}
}

func (a api) feed(query string) contracts.UsageFeedPage {
	a.t.Helper()
	var page contracts.UsageFeedPage
	if status, body := a.call("GET", "/v1/usage"+query, "", &page); status != 200 {
		a.t.Fatalf("usage%s: %d %s", query, status, body)
	}
	return page
}

func sessionsOf(page contracts.UsageFeedPage) string {
	var out []string
	for _, e := range page.Entries {
		out = append(out, fmt.Sprintf("%d:%s", e.Seq, e.Record.SessionID))
	}
	return strings.Join(out, " ")
}

func TestRelaysReportUsageAndReadersFollowTheLogByNumber(t *testing.T) {
	a := controlAPI(t)
	if page := a.feed(""); len(page.Entries) != 0 || page.NextAfter != 0 {
		t.Fatalf("an empty log: %+v", page)
	}
	a.reportUsage(record("s1", "0.3"), record("s2", "0.3"))
	a.reportUsage(record("s2", "0.3"), record("s3", "0.3")) // s2 again, after a relay restarted
	page := a.feed("")
	if got := sessionsOf(page); got != "1:s1 2:s2 3:s3" || page.NextAfter != 3 {
		t.Fatalf("each record once, numbered in arrival order: %s, next after %d", got, page.NextAfter)
	}
	if page.Entries[0].Record.ValueUSD != "0.3" || page.Entries[0].Record.OwnerID != "operator" {
		t.Fatalf("the record as the relay wrote it: %+v", page.Entries[0].Record)
	}
	if got := sessionsOf(a.feed("?after=1&limit=1")); got != "2:s2" {
		t.Fatalf("a page after 1, of one: %s", got)
	}
	if page := a.feed("?after=3"); len(page.Entries) != 0 || page.NextAfter != 3 {
		t.Fatalf("nothing new: %+v", page)
	}
	if status, _ := a.call("GET", "/v1/usage?limit=0", "", nil); status != 400 {
		t.Fatalf("a limit out of range: want 400, got %d", status)
	}
	if status, _ := a.call("POST", "/v1/relay/usage", `{"records":[]}`, nil); status != 401 {
		t.Fatalf("usage comes from relays: the operator's token gets 401, got %d", status)
	}
}

func TestAServerHasAnOwnerRelaysCarry(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	var added contracts.ServerCredential
	if status, body := a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"member-42","deployments":["chat"]}`, &added); status != 201 {
		t.Fatalf("add: %d %s", status, body)
	}
	if added.Server.OwnerID != "member-42" {
		t.Fatalf("got %+v", added.Server)
	}
	var cfg contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &cfg)
	if cfg.Servers[0].OwnerID != "member-42" {
		t.Fatalf("relays know whose server it is: %+v", cfg.Servers[0])
	}
}

func TestADeploymentsModeAndPriceUnitPair(t *testing.T) {
	a := controlAPI(t)
	for _, c := range []struct{ mode, unit, why string }{
		{"single-shot", "hour", "a single-shot deployment is priced per request"},
		{"persistent", "request", "a persistent deployment is priced per hour"},
	} {
		body := strings.Replace(strings.Replace(deployment("chat", "0.002"), `"single-shot"`, `"`+c.mode+`"`, 1), `"request"`, `"`+c.unit+`"`, 1)
		if status, why := a.call("PUT", "/v1/deployments/chat", body, nil); status != 400 || !strings.Contains(why, c.why) {
			t.Errorf("%s per %s: want 400 saying %q, got %d %q", c.mode, c.unit, c.why, status, why)
		}
	}
}
