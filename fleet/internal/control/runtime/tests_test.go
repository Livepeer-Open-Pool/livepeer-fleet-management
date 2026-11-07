package runtime_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// chatTest is a deployment's test as an operator might write it: names and
// types in any case, and a value given to a check that takes none.
const chatTest = `{"method":"POST","path":"/v1/chat/completions","headers":[{"name":"x-model","value":"qwen"}],
 "body_kind":"json","body":"{\"stream\":true}","parts":[],"expect_status":200,"expect_content_type":"Text/Event-Stream",
 "expect_contains":[],"expect_json":[{"path":"id","is":"present","value":"ignored"}],"expect_min_bytes":0,
 "expect_stream":{"min_events":0,"last_contains":"[DONE]"},"timeout_ms":30000}`

func TestADeploymentsTestIsPutReadAndRemoved(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	if status, why := a.call("GET", "/v1/deployments/chat/test", "", nil); status != 404 || why != "this deployment has no test" {
		t.Fatalf("before any test: %d %q", status, why)
	}

	var put, got contracts.DeploymentTest
	if status, body := a.call("PUT", "/v1/deployments/chat/test", chatTest, &put); status != 200 {
		t.Fatalf("put: %d %s", status, body)
	}
	want := contracts.DeploymentTest{Method: "POST", Path: "/v1/chat/completions",
		Headers:  []contracts.TestHeader{{Name: "X-Model", Value: "qwen"}},
		BodyKind: "json", Body: `{"stream":true}`, Parts: []contracts.TestPart{}, ExpectStatus: 200, ExpectContentType: "text/event-stream",
		ExpectContains: []string{}, ExpectJSON: []contracts.ValueCheck{{Path: "id", Is: "present", Value: ""}},
		ExpectStream: contracts.StreamCheck{MinEvents: 1, LastContains: "[DONE]"}, TimeoutMs: 30000}
	if !reflect.DeepEqual(put, want) {
		t.Fatalf("the test is answered in the form it is kept in:\nwant %+v\n got %+v", want, put)
	}
	a.call("GET", "/v1/deployments/chat/test", "", &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read back:\nwant %+v\n got %+v", want, got)
	}

	if status, _ := a.call("DELETE", "/v1/deployments/chat/test", "", nil); status != 204 {
		t.Fatalf("remove: want 204, got %d", status)
	}
	if status, _ := a.call("GET", "/v1/deployments/chat/test", "", nil); status != 404 {
		t.Fatalf("a removed test: want 404, got %d", status)
	}
	if status, why := a.call("DELETE", "/v1/deployments/chat/test", "", nil); status != 404 || why != "this deployment has no test" {
		t.Fatalf("removing it again: %d %q", status, why)
	}
}

func TestABadTestIsRefusedSayingWhy(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	brokenJSON := strings.Replace(chatTest, `"body":"{\"stream\":true}"`, `"body":"{\"stream\":"`, 1)
	if status, why := a.call("PUT", "/v1/deployments/chat/test", brokenJSON, nil); status != 400 || why != "the test does not hold: its body is not valid JSON" {
		t.Errorf("a JSON body that is not: %d %q", status, why)
	}
	trace := strings.Replace(chatTest, `"POST"`, `"TRACE"`, 1)
	if status, why := a.call("PUT", "/v1/deployments/chat/test", trace, nil); status != 400 || !strings.Contains(why, "method") {
		t.Errorf("a method it does not send: %d %q", status, why)
	}
	if status, why := a.call("PUT", "/v1/deployments/nope/test", chatTest, nil); status != 404 || why != "no deployment has this id" {
		t.Errorf("the test of no deployment: %d %q", status, why)
	}
}

func TestATestGoesWithItsDeployment(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	a.call("PUT", "/v1/deployments/chat/test", chatTest, nil)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.003"), nil)
	if status, _ := a.call("GET", "/v1/deployments/chat/test", "", nil); status != 200 {
		t.Fatalf("a deployment's new price keeps its test: got %d", status)
	}
	a.call("DELETE", "/v1/deployments/chat", "", nil)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	if status, _ := a.call("GET", "/v1/deployments/chat/test", "", nil); status != 404 {
		t.Fatalf("a deployment deleted and made again starts with no test: got %d", status)
	}
}

func TestARelayGetsEachDeploymentsTestAtANewRevision(t *testing.T) {
	a := controlAPI(t)
	a.call("PUT", "/v1/deployments/chat", deployment("chat", "0.002"), nil)
	a.call("PUT", "/v1/deployments/embed", deployment("embed", "0.001"), nil)
	var before, after contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &before)
	if before.Tests == nil || len(before.Tests) != 0 {
		t.Fatalf("with no tests, the relay gets an empty list: %+v", before.Tests)
	}
	var kept contracts.DeploymentTest
	a.call("PUT", "/v1/deployments/chat/test", chatTest, &kept)
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &after)
	if after.Revision <= before.Revision {
		t.Fatalf("a new test raises the revision: %d, then %d", before.Revision, after.Revision)
	}
	if len(after.Tests) != 1 || after.Tests[0].DeploymentID != "chat" || !reflect.DeepEqual(after.Tests[0].Test, kept) {
		t.Fatalf("want chat's test as it is kept, got %+v", after.Tests)
	}
	a.call("DELETE", "/v1/deployments/chat/test", "", nil)
	var removed contracts.RelayConfig
	a.callAs(relayToken, "GET", "/v1/relay/config", "", &removed)
	if removed.Revision <= after.Revision || len(removed.Tests) != 0 {
		t.Fatalf("removing a test raises the revision and drops it: %d, then %d, %+v", after.Revision, removed.Revision, removed.Tests)
	}
}
