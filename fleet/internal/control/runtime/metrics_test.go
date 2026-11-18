package runtime_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
)

// Fleet control's metrics are read from its own state when it is scraped:
// its servers, their instances' rotation, and how far its agents are.
func TestFleetControlsMetricsSayWhatItsFleetIs(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	a.call("POST", "/v1/servers", `{"id":"gpu-2","owner_id":"operator","deployments":["chat","embed"]}`, nil)
	a.call("PUT", "/v1/servers/gpu-1/instances/chat/hold", `{"rotation":"in","reason":""}`, nil)
	report := `{"relay_id":"relay-1","revision":1,"servers":[{"server_id":"gpu-1","sessions":3,` +
		`"instances":[{"deployment_id":"chat","sessions":3}],"agent_image":"` + agentV1 + `"}]}`
	a.callAs(relayToken, "POST", "/v1/relay/status", report, nil)

	reg := metrics.New()
	runtime.Metrics(reg, a.control, agentV2)
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	text := rec.Body.String()
	for _, line := range []string{
		`fleet_control_servers{state="connected"} 1`, `fleet_control_servers{state="not_connected"} 1`, `fleet_control_servers{state="retiring"} 0`,
		`fleet_control_instances{deployment="chat",rotation="in"} 1`, `fleet_control_instances{deployment="chat",rotation="probation"} 1`,
		`fleet_control_instances{deployment="embed",rotation="probation"} 1`,
		`fleet_control_sessions{deployment="chat"} 3`,
		`fleet_control_agents{state="behind"} 1`, `fleet_control_agents{state="not_connected"} 1`,
	} {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("the scrape lacks %q", line)
		}
	}
	if !strings.Contains(text, "\nfleet_control_revision ") {
		t.Errorf("the scrape lacks the revision")
	}
	if strings.Contains(text, "gpu-1") {
		t.Errorf("a server reached a label")
	}
}
