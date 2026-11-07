package runtime_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// used is a record of server and deployment ending at ended: a session of
// ms milliseconds when requests is 0, or that many requests.
func used(id, server, deployment, ended string, ms, requests int64, value string) string {
	kind, session, price, unit := "session", id, "0.60", "hour"
	if requests > 0 {
		kind, session, price, unit = "requests", "", "0.001", "request"
	}
	return fmt.Sprintf(`{"record_id":"%s","kind":"%s","relay_id":"relay-1","server_id":"%s","deployment_id":"%s","owner_id":"operator",`+
		`"session_id":"%s","started_at":"2026-11-07T00:00:00Z","ended_at":"%s","duration_ms":%d,"requests":%d,`+
		`"price_usd":"%s","price_unit":"%s","value_usd":"%s"}`, id, kind, server, deployment, session, ended, ms, requests, price, unit, value)
}

func (a api) summary(query string) contracts.UsageSummary {
	a.t.Helper()
	var s contracts.UsageSummary
	if status, body := a.call("GET", "/v1/usage/summary?"+query, "", &s); status != 200 {
		a.t.Fatalf("summary %s: %d %s", query, status, body)
	}
	return s
}

func rows(s contracts.UsageSummary) string {
	var out []string
	for _, r := range s.Rows {
		out = append(out, fmt.Sprintf("%s %s %s s%d/%dms r%d", r.StartsAt, r.Key, r.ValueUSD, r.Sessions, r.SessionMs, r.Requests))
	}
	return strings.Join(out, "\n")
}

func TestTheOperatorReadsUsageByServerOrDeploymentByHourOrDay(t *testing.T) {
	a := controlAPI(t)
	a.reportUsage(
		used("relay-1:s1", "gpu-1", "live", "2026-11-07T10:30:00Z", 1800000, 0, "0.3"),
		used("relay-1:s2", "gpu-1", "live", "2026-11-07T11:10:00.25Z", 1800000, 0, "0.3"),
		used("relay-1:r1", "gpu-2", "echo", "2026-11-07T10:06:00Z", 0, 2, "0.002"),
		used("relay-1:r2", "gpu-1", "echo", "2026-11-08T09:01:00Z", 0, 1, "0.001"),
	)
	byServer := a.summary("group=server&period=hour&from=2026-11-07T00:00:00Z&to=2026-11-08T00:00:00Z")
	want := strings.Join([]string{
		"2026-11-07T10:00:00Z gpu-1 0.3 s1/1800000ms r0",
		"2026-11-07T10:00:00Z gpu-2 0.002 s0/0ms r2",
		"2026-11-07T11:00:00Z gpu-1 0.3 s1/1800000ms r0",
	}, "\n")
	if got := rows(byServer); got != want || byServer.Group != "server" || byServer.Period != "hour" {
		t.Fatalf("by server, by hour, on the 7th:\nwant\n%s\n got\n%s", want, got)
	}
	byDeployment := a.summary("group=deployment&period=day&from=2026-11-07T00:00:00Z&to=2026-11-09T00:00:00Z")
	want = strings.Join([]string{
		"2026-11-07T00:00:00Z echo 0.002 s0/0ms r2",
		"2026-11-07T00:00:00Z live 0.6 s2/3600000ms r0",
		"2026-11-08T00:00:00Z echo 0.001 s0/0ms r1",
	}, "\n")
	if got := rows(byDeployment); got != want {
		t.Fatalf("by deployment, by day:\nwant\n%s\n got\n%s", want, got)
	}
	if got := rows(a.summary("group=server&period=day&from=2026-11-07T10:30:00Z&to=2026-11-07T10:30:00.5Z")); got != "2026-11-07T00:00:00Z gpu-1 0.3 s1/1800000ms r0" {
		t.Fatalf("from counts, to does not: %s", got)
	}
}

func TestASummaryOutOfBoundsIsRefusedSayingWhy(t *testing.T) {
	a := controlAPI(t)
	for query, why := range map[string]string{
		"group=owner&period=hour&from=2026-11-07T00:00:00Z&to=2026-11-08T00:00:00Z":  "group",
		"group=server&period=week&from=2026-11-07T00:00:00Z&to=2026-11-08T00:00:00Z": "period",
		"group=server&period=hour&to=2026-11-08T00:00:00Z":                           "from",
		"group=server&period=hour&from=2026-11-08T00:00:00Z&to=2026-11-07T00:00:00Z": "after from",
		"group=server&period=hour&from=2026-10-01T00:00:00Z&to=2026-11-08T00:00:00Z": "at most 31 days",
		"group=server&period=day&from=2025-01-01T00:00:00Z&to=2026-11-08T00:00:00Z":  "at most 366 days",
	} {
		if status, got := a.call("GET", "/v1/usage/summary?"+query, "", nil); status != 400 || !strings.Contains(got, why) {
			t.Errorf("%s: want 400 saying %q, got %d %q", query, why, status, got)
		}
	}
}
