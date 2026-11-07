package runtime_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// twoDeployments puts chat and embed, and gpu-1 assigned chat.
func twoDeployments(a api) {
	a.t.Helper()
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	a.call("PUT", "/v1/deployments/embed", deployment("embed", "0.001"), nil)
	if status, body := a.call("POST", "/v1/servers", `{"id":"gpu-1","owner_id":"operator","deployments":["chat"]}`, nil); status != 201 {
		a.t.Fatalf("add gpu-1: %d %s", status, body)
	}
}

func (a api) instance(server, deployment string) contracts.Instance {
	a.t.Helper()
	var s contracts.Server
	a.call("GET", "/v1/servers/"+server, "", &s)
	for _, in := range s.Instances {
		if in.DeploymentID == deployment {
			return in
		}
	}
	a.t.Fatalf("%s has no instance of %s: %+v", server, deployment, s.Instances)
	return contracts.Instance{}
}

func (a api) inRotation() (int64, []string) {
	a.t.Helper()
	var cfg contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &cfg)
	for _, s := range cfg.Servers {
		if s.ID == "gpu-1" {
			return cfg.Revision, s.InRotation
		}
	}
	a.t.Fatalf("no gpu-1 in %+v", cfg.Servers)
	return 0, nil
}

// report sends results as a relay, each "id:ok" or "id:fail", for gpu-1's chat.
func (a api) report(results ...string) {
	a.t.Helper()
	var items []string
	for _, r := range results {
		id, outcome, _ := strings.Cut(r, ":")
		ok, detail := outcome == "ok", ""
		if !ok {
			detail = "answered 500, expected 200: CUDA out of memory"
		}
		items = append(items, fmt.Sprintf(`{"id":"%032s","server_id":"gpu-1","deployment_id":"chat","at":"2026-11-06T10:00:00Z","ok":%t,"latency_ms":80,"detail":%q}`,
			id, ok, detail))
	}
	if status, body := a.callAs(relayToken, "POST", "/v1/relay/test-results", `{"results":[`+strings.Join(items, ",")+`]}`, nil); status != 204 {
		a.t.Fatalf("report: %d %s", status, body)
	}
}

func TestANewInstanceIsOnProbationAndTakesNoSessions(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	want := contracts.Instance{DeploymentID: "chat", Rotation: "probation", Hold: false, Reason: "", Failures: 0, Passes: 0}
	if got := a.instance("gpu-1", "chat"); got != want {
		t.Fatalf("want %+v, got %+v", want, got)
	}
	if _, in := a.inRotation(); len(in) != 0 {
		t.Fatalf("a relay places no session on probation: %v", in)
	}
}

func TestAPassingTestPutsAnInstanceInRotationForRelays(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	before, _ := a.inRotation()
	a.report("1:fail")
	if got := a.instance("gpu-1", "chat"); got.Rotation != "probation" || got.Failures != 1 {
		t.Fatalf("a failure on probation: %+v", got)
	}
	a.report("2:ok")
	if got := a.instance("gpu-1", "chat"); got.Rotation != "in" || got.Reason != "passed its test" {
		t.Fatalf("a pass: %+v", got)
	}
	after, in := a.inRotation()
	if after <= before || !reflect.DeepEqual(in, []string{"chat"}) {
		t.Fatalf("relays hear of it at a new revision: %d, then %d, %v", before, after, in)
	}

	a.report("3:fail", "4:fail", "5:fail")
	if got := a.instance("gpu-1", "chat"); got.Rotation != "out" || !strings.HasPrefix(got.Reason, "failed 3 tests in a row: answered 500") {
		t.Fatalf("three failures in a row: %+v", got)
	}
	if _, in := a.inRotation(); len(in) != 0 {
		t.Fatalf("out of rotation for relays too: %v", in)
	}
}

func TestAResultReportedTwiceIsCountedOnce(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	a.report("1:fail", "2:fail")
	a.report("1:fail", "2:fail")
	if got := a.instance("gpu-1", "chat"); got.Failures != 2 {
		t.Fatalf("want 2 failures, got %+v", got)
	}
	var history contracts.TestResultList
	if status, body := a.call("GET", "/v1/servers/gpu-1/test-results", "", &history); status != 200 {
		t.Fatalf("history: %d %s", status, body)
	}
	if len(history.Results) != 2 || history.Results[0].ID != fmt.Sprintf("%032s", "2") || history.Results[0].LatencyMs != 80 {
		t.Fatalf("want both results, newest first: %+v", history.Results)
	}
}

func TestAResultForNoInstanceIsIgnored(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	revision, _ := a.inRotation()
	stray := `{"results":[{"id":"%032s","server_id":"%s","deployment_id":"%s","at":"2026-11-06T10:00:00Z","ok":true,"latency_ms":1,"detail":""}]}`
	for i, target := range [][2]string{{"gpu-1", "embed"}, {"gpu-9", "chat"}} {
		body := fmt.Sprintf(stray, fmt.Sprint(i+1), target[0], target[1])
		if status, why := a.callAs(relayToken, "POST", "/v1/relay/test-results", body, nil); status != 204 {
			t.Fatalf("a result for %v: %d %s", target, status, why)
		}
	}
	if now, _ := a.inRotation(); now != revision {
		t.Fatalf("nothing changed, yet the revision went from %d to %d", revision, now)
	}
	if status, _ := a.call("POST", "/v1/relay/test-results", `{"results":[]}`, nil); status != 401 {
		t.Fatalf("results come from relays: the operator's token gets 401, got %d", status)
	}
}

func TestAnOperatorHoldsAnInstanceAndReleasesIt(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	var held contracts.Instance
	if status, body := a.call("PUT", "/v1/servers/gpu-1/instances/chat/hold", `{"rotation":"in","reason":""}`, &held); status != 200 {
		t.Fatalf("hold: %d %s", status, body)
	}
	if held.Rotation != "in" || !held.Hold || held.Reason != "held in rotation by the operator" {
		t.Fatalf("held: %+v", held)
	}
	if _, in := a.inRotation(); !reflect.DeepEqual(in, []string{"chat"}) {
		t.Fatalf("a held instance is in rotation for relays: %v", in)
	}
	a.report("1:fail", "2:fail", "3:fail")
	if got := a.instance("gpu-1", "chat"); got.Rotation != "in" || got.Failures != 3 {
		t.Fatalf("results move a held instance nowhere, but are counted: %+v", got)
	}

	a.call("PUT", "/v1/servers/gpu-1/instances/chat/hold", `{"rotation":"out","reason":"the fan is failing"}`, &held)
	if held.Rotation != "out" || held.Reason != "the fan is failing" {
		t.Fatalf("held out in the operator's words: %+v", held)
	}

	var released contracts.Instance
	if status, body := a.call("DELETE", "/v1/servers/gpu-1/instances/chat/hold", "", &released); status != 200 {
		t.Fatalf("release: %d %s", status, body)
	}
	want := contracts.Instance{DeploymentID: "chat", Rotation: "out", Hold: false, Reason: "released by the operator", Failures: 0, Passes: 0}
	if released != want {
		t.Fatalf("want %+v, got %+v", want, released)
	}
	a.report("4:ok", "5:ok", "6:ok")
	if got := a.instance("gpu-1", "chat"); got.Rotation != "in" {
		t.Fatalf("released, passing tests bring it back: %+v", got)
	}
}

func TestAHoldNeedsAnInstance(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	for _, c := range []struct {
		path, body string
		status     int
		why        string
	}{
		{"/v1/servers/gpu-9/instances/chat/hold", `{"rotation":"in","reason":""}`, 404, "no server has this id"},
		{"/v1/servers/gpu-1/instances/embed/hold", `{"rotation":"in","reason":""}`, 404, "this server is not assigned this deployment"},
		{"/v1/servers/gpu-1/instances/chat/hold", `{"rotation":"paused","reason":""}`, 400, "rotation"},
	} {
		if status, why := a.call("PUT", c.path, c.body, nil); status != c.status || !strings.Contains(why, c.why) {
			t.Errorf("PUT %s %s: want %d %q, got %d %q", c.path, c.body, c.status, c.why, status, why)
		}
	}
	if status, why := a.call("DELETE", "/v1/servers/gpu-1/instances/embed/hold", "", nil); status != 404 || why != "this server is not assigned this deployment" {
		t.Errorf("release of no instance: %d %q", status, why)
	}
}

func TestReassigningAServerKeepsTheRotationOfWhatItKeeps(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	a.call("PUT", "/v1/servers/gpu-1/instances/chat/hold", `{"rotation":"in","reason":""}`, nil)
	a.call("PUT", "/v1/servers/gpu-1/deployments", `{"deployments":["chat","embed"]}`, nil)
	if got := a.instance("gpu-1", "chat"); got.Rotation != "in" || !got.Hold {
		t.Fatalf("a kept assignment keeps its rotation: %+v", got)
	}
	if got := a.instance("gpu-1", "embed"); got.Rotation != "probation" {
		t.Fatalf("a new one starts on probation: %+v", got)
	}
	var moved contracts.Server
	a.call("PUT", "/v1/servers/gpu-1/deployments", `{"deployments":["embed"]}`, &moved)
	if len(moved.Deployments) != 1 || moved.Deployments[0] != "embed" {
		t.Fatalf("it runs %v", moved.Deployments)
	}
	if got := a.instance("gpu-1", "chat"); !got.Leaving || got.Rotation != "out" || !got.Hold {
		t.Fatalf("an assignment ended leaves, finishing its sessions: %+v", got)
	}
	a.call("PUT", "/v1/servers/gpu-1/deployments", `{"deployments":["chat","embed"]}`, nil)
	if got := a.instance("gpu-1", "chat"); got.Rotation != "probation" || got.Hold {
		t.Fatalf("an assignment ended and made again starts over: %+v", got)
	}
}

func TestTheOperatorCapsAnInstanceAndRelaysServeTheCap(t *testing.T) {
	a := controlAPI(t)
	twoDeployments(a)
	var in contracts.Instance
	if status, body := a.call("PUT", "/v1/servers/gpu-1/instances/chat/capacity", `{"capacity":1}`, &in); status != 200 || in.Capacity != 1 {
		t.Fatalf("cap: %d %s %+v", status, body, in)
	}
	if got := a.instance("gpu-1", "chat"); got.Capacity != 1 {
		t.Fatalf("the server shows %+v", got)
	}
	var cfg contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &cfg)
	if caps := cfg.Servers[0].Capacities; len(caps) != 1 || caps[0].DeploymentID != "chat" || caps[0].Capacity != 1 {
		t.Fatalf("relays serve %+v", caps)
	}
	for _, c := range []struct {
		path, body string
		status     int
		why        string
	}{
		{"/v1/servers/gpu-1/instances/chat/capacity", `{"capacity":10001}`, 400, "10001 is more than 10000"},
		{"/v1/servers/gpu-1/instances/embed/capacity", `{"capacity":2}`, 404, "this server is not assigned this deployment"},
		{"/v1/servers/gpu-9/instances/chat/capacity", `{"capacity":2}`, 404, "no server has this id"},
	} {
		if status, why := a.call("PUT", c.path, c.body, nil); status != c.status || !strings.Contains(why, c.why) {
			t.Errorf("PUT %s %s: want %d %q, got %d %q", c.path, c.body, c.status, c.why, status, why)
		}
	}
}
