package runtime_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

type connected struct{ service.Link }

// A relay's metrics are read from what it already keeps: the servers
// connected, what it offers the node, and what it metered.
func TestTheRelaysMetricsSayWhatItHoldsAndWhatItMetered(t *testing.T) {
	deployments := []types.Deployment{
		{ID: "live", Capability: "live-echo", Mode: types.Persistent, Capacity: 2, PriceUSD: "1", PriceUnit: types.PerHour},
		{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 4, PriceUSD: "0.002", PriceUnit: types.PerRequest},
	}
	servers := []types.Server{
		{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"live", "chat"}, InRotation: []string{"live", "chat"}},
		{ID: "gpu-2", CredentialSHA256: credentialHash, Deployments: []string{"live"}, InRotation: []string{"live"}},
	}
	fleet := service.NewFleet(deployments, servers)
	fleet.Update(types.Catalog{Revision: 7, Deployments: deployments, Servers: servers})
	meter := &service.Meter{Fleet: fleet, RelayID: "relay-1"}
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	reg := metrics.New()
	runtime.Metrics(reg, fleet, meter, func() (int, error) { return 3, nil }, func() time.Time { return now })
	scrape := func() string {
		rec := httptest.NewRecorder()
		reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		return rec.Body.String()
	}
	want := func(lines ...string) {
		t.Helper()
		text := scrape()
		for _, line := range lines {
			if !strings.Contains(text, line+"\n") {
				t.Errorf("the scrape lacks %q; it has:\n%s", line, grep(text, "fleet_relay_"))
			}
		}
	}
	want("fleet_relay_servers_connected 0", `fleet_relay_capacity{deployment="live"} 0`, "fleet_relay_catalog_revision 7",
		"fleet_relay_usage_waiting_records 3")

	fleet.Connect("gpu-1", connected{})
	fleet.Connect("gpu-2", connected{})
	meter.Reserved("live", "s1", "gpu-1", now.Add(-90*time.Second))
	meter.Reserved("live", "s2", "gpu-2", now.Add(-30*time.Second))
	meter.Released("s2", now.Add(-10*time.Second))
	want("fleet_relay_servers_connected 2", `fleet_relay_capacity{deployment="live"} 4`, `fleet_relay_capacity{deployment="chat"} 4`,
		`fleet_relay_sessions_open{deployment="live"} 1`, `fleet_relay_sessions_total{deployment="live"} 2`,
		`fleet_relay_metered_seconds_total{deployment="live"} 110`, `fleet_relay_sessions_open{deployment="chat"} 0`)
	if text := scrape(); strings.Contains(text, "gpu-1") || strings.Contains(text, `"s1"`) {
		t.Errorf("a server or a session reached a label:\n%s", grep(text, "fleet_relay_"))
	}
}

// grep keeps the lines of a scrape that hold what.
func grep(text, what string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, what) && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
