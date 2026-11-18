package runtime_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// status reports, as relay-1 holding revision, gpu-1 with sessions.
func (a api) status(revision int64, sessions int) {
	a.t.Helper()
	body := fmt.Sprintf(`{"relay_id":"relay-1","revision":%d,"servers":[{"server_id":"gpu-1","sessions":%d,`+
		`"instances":[{"deployment_id":"chat","sessions":%d}],"agent_image":""}]}`, revision, sessions, sessions)
	if status, why := a.callAs(relayToken, "POST", "/v1/relay/status", body, nil); status != 204 {
		a.t.Fatalf("status: %d %s", status, why)
	}
}

func (a api) server(id string) (int, contracts.Server) {
	a.t.Helper()
	var s contracts.Server
	status, _ := a.call("GET", "/v1/servers/"+id, "", &s)
	return status, s
}

func TestAServerShowsTheRelayHoldingItAndItsSessions(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	if _, s := a.server("gpu-1"); s.RelayID != "" || s.Sessions != 0 || s.Retiring {
		t.Fatalf("no relay has reported gpu-1: %+v", s)
	}
	revision, _ := a.inRotation()
	a.status(revision, 3)
	if _, s := a.server("gpu-1"); s.RelayID != "relay-1" || s.Sessions != 3 {
		t.Fatalf("relay-1 holds gpu-1 with 3 sessions: %+v", s)
	}
	if now, _ := a.inRotation(); now != revision {
		t.Fatalf("a status changes nothing relays serve, yet the revision went from %d to %d", revision, now)
	}
	if status, why := a.callAs(relayToken, "POST", "/v1/relay/status", `{"relay_id":"relay-1","revision":1,"servers":[]}`, nil); status != 204 {
		t.Fatalf("an empty status: %d %s", status, why)
	}
	if _, s := a.server("gpu-1"); s.RelayID != "" {
		t.Fatalf("relay-1 no longer holds gpu-1: %+v", s)
	}
}

func TestARetiringServerFinishesItsSessionsAndIsThenRemoved(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	a.call("PUT", "/v1/servers/gpu-1/instances/chat/hold", `{"rotation":"in","reason":""}`, nil)
	before, _ := a.inRotation()
	a.status(before, 2)

	var retiring contracts.Server
	if status, body := a.call("POST", "/v1/servers/gpu-1/retire", "", &retiring); status != 200 {
		t.Fatalf("retire: %d %s", status, body)
	}
	chat := instanceOf(retiring, "chat")
	if !retiring.Retiring || chat.Rotation != "out" || !chat.Hold || chat.Reason != "retiring: finishing its sessions" {
		t.Fatalf("a retiring server's instances leave rotation and stay out: %+v", retiring)
	}
	after, in := a.inRotation()
	if after <= before || len(in) != 0 {
		t.Fatalf("relays hear of it at once: revision %d, then %d, in rotation %v", before, after, in)
	}

	a.status(before, 0) // a relay that has not yet heard of the retirement
	if status, _ := a.server("gpu-1"); status != 200 {
		t.Fatal("removed on the word of a relay that did not know it was retiring")
	}
	a.status(after, 1)
	if status, _ := a.server("gpu-1"); status != 200 {
		t.Fatal("removed with a session still running")
	}
	a.status(after, 0)
	if status, _ := a.server("gpu-1"); status != 404 {
		t.Fatalf("its sessions finished, it is removed: got %d", status)
	}
	var cfg contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &cfg)
	if len(cfg.Servers) != 0 {
		t.Fatalf("and relays no longer accept it: %+v", cfg.Servers)
	}
}

func TestRetiringNeedsAServer(t *testing.T) {
	a := controlAPI(t)
	if status, why := a.call("POST", "/v1/servers/gpu-9/retire", "", nil); status != 404 || why != "no server has this id" {
		t.Fatalf("got %d %q", status, why)
	}
	bad := `{"relay_id":"Relay 1","revision":1,"servers":[]}`
	if status, why := a.callAs(relayToken, "POST", "/v1/relay/status", bad, nil); status != 400 || !strings.Contains(why, "relay_id") {
		t.Fatalf("a status from no relay: %d %q", status, why)
	}
}

func instanceOf(s contracts.Server, deployment string) contracts.Instance {
	for _, in := range s.Instances {
		if in.DeploymentID == deployment {
			return in
		}
	}
	return contracts.Instance{}
}
