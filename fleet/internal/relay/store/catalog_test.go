package store_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

var hash = strings.Repeat("d", 64)

// relayConfig is a catalog, with "%s" for gpu-1's credential hash.
var relayConfig = strings.Replace(relayConfigTemplate, "DESIRED", stateJSON(signedState("gpu-1")), 1)

const relayConfigTemplate = `{"revision":7,
 "deployments":[{"id":"chat","capability":"chat","mode":"single-shot","capacity":4,"price_usd":"0.002","price_unit":"request","events_path":"","envelope":"{\"runner_contract\":1}"},
                {"id":"embed","capability":"embed","mode":"single-shot","capacity":8,"price_usd":"0.001","price_unit":"request","events_path":"","envelope":""}],
 "tests":[{"deployment_id":"chat","test":` + modelsTest + `}],
 "servers":[{"id":"gpu-1","owner_id":"member-42","credential_sha256":"%s","deployments":["chat","embed"],"in_rotation":["chat"],"capacities":[{"deployment_id":"chat","capacity":2},{"deployment_id":"embed","capacity":4}],"desired_state":DESIRED}]}`

// signedState is a server's desired state, signed with a key of zeros.
func signedState(server string) desired.Signed {
	file, err := desired.Generate(desired.Spec{})
	if err != nil {
		panic(err)
	}
	return desired.Sign(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)), server, time.Unix(1_800_000_000, 0), file)
}

func stateJSON(s desired.Signed) string {
	data, _ := json.Marshal(map[string]any{"server_id": s.ServerID, "issued_at": s.IssuedAt, "generation": s.Generation,
		"compose": s.Compose, "signature": s.Signature})
	return string(data)
}

// modelsTest is a test as fleet control keeps it.
const modelsTest = `{"method":"GET","path":"/v1/models","headers":[],"body_kind":"none","body":"","parts":[],"expect_status":200,
 "expect_content_type":"application/json","expect_contains":[],"expect_json":[{"path":"data[0].id","is":"not_empty","value":""}],
 "expect_min_bytes":0,"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`

func TestTheCatalogComesFromFleetControlWithTheRelayToken(t *testing.T) {
	var got string
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path + "?" + r.URL.RawQuery + " " + r.Header.Get("Authorization")
		_, _ = io.WriteString(w, strings.Replace(relayConfig, "%s", hash, 1))
	}))
	defer control.Close()
	c, err := store.NewControl(control.URL, "relay-token", control.Client())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := c.Catalog(context.Background(), 6)
	if err != nil {
		t.Fatal(err)
	}
	if got != "GET /v1/relay/config?after=6 Bearer relay-token" {
		t.Errorf("asked %q", got)
	}
	if cat.Revision != 7 || len(cat.Deployments) != 2 || cat.Deployments[0].PriceUSD != "0.002" ||
		len(cat.Servers) != 1 || cat.Servers[0].CredentialSHA256 != hash || !reflect.DeepEqual(cat.Servers[0].InRotation, []string{"chat"}) {
		t.Fatalf("got %+v", cat)
	}
	if !reflect.DeepEqual(cat.Servers[0].Capacities, map[string]int{"chat": 2, "embed": 4}) {
		t.Fatalf("relays know the sessions each instance takes: %+v", cat.Servers[0].Capacities)
	}
	if cat.Servers[0].OwnerID != "member-42" {
		t.Fatalf("relays know whose server it is: %+v", cat.Servers[0])
	}
	if cat.Servers[0].DesiredState != signedState("gpu-1") {
		t.Fatalf("gpu-1's desired state, as fleet control signed it: %+v", cat.Servers[0].DesiredState)
	}
	chat, embed := cat.Deployments[0], cat.Deployments[1]
	if !chat.Test.Defined() || chat.Test.Path != "/v1/models" || chat.Test.ExpectJSON[0].Path != "data[0].id" || embed.Test.Defined() {
		t.Fatalf("chat has its test and embed none: %+v, %+v", chat.Test, embed.Test)
	}
	if chat.Metadata != `{"runner_contract":1}` || embed.Metadata != "" {
		t.Fatalf("chat's envelope is the metadata the relay registers, and embed has none: %q, %q", chat.Metadata, embed.Metadata)
	}
	if _, err := c.Catalog(context.Background(), -1); err != nil || !strings.HasSuffix(got, "? Bearer relay-token") {
		t.Fatalf("with no revision held, the relay asks without after: %q, %v", got, err)
	}
}

func TestACatalogThatBreaksItsContractIsRefused(t *testing.T) {
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Replace(relayConfig, "%s", "not-a-hash", 1))
	}))
	defer control.Close()
	c, _ := store.NewControl(control.URL, "relay-token", control.Client())
	if _, err := c.Catalog(context.Background(), -1); err == nil || !strings.Contains(err.Error(), "credential_sha256") {
		t.Fatalf("want an error naming the field, got %v", err)
	}
}

func TestACatalogWhoseTestsBreakTheRelaysRulesIsRefused(t *testing.T) {
	brokenJSON := strings.Replace(strings.Replace(modelsTest, `"body_kind":"none"`, `"body_kind":"json"`, 1), `"body":""`, `"body":"{"`, 1)
	for name, c := range map[string]struct{ from, to, reason string }{
		"a test of no deployment":   {`"deployment_id":"chat"`, `"deployment_id":"nope"`, "a test of deployment nope, which the catalog does not have"},
		"two tests of one":          {`"tests":[{"deployment_id":"chat","test":` + modelsTest + `}]`, `"tests":[{"deployment_id":"chat","test":` + modelsTest + `},{"deployment_id":"chat","test":` + modelsTest + `}]`, "two tests of deployment chat"},
		"a test that does not hold": {modelsTest, brokenJSON, "deployment chat: the test does not hold: its body is not valid JSON"},
	} {
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(strings.Replace(relayConfig, "%s", hash, 1), c.from, c.to, 1)
			control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) }))
			defer control.Close()
			cl, _ := store.NewControl(control.URL, "relay-token", control.Client())
			if _, err := cl.Catalog(context.Background(), -1); err == nil || !strings.Contains(err.Error(), c.reason) {
				t.Fatalf("want an error saying %q, got %v", c.reason, err)
			}
		})
	}
}

func TestARefusalCarriesFleetControlsReason(t *testing.T) {
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"this needs the relays' token, as a bearer token"}`)
	}))
	defer control.Close()
	c, _ := store.NewControl(control.URL, "wrong", control.Client())
	if _, err := c.Catalog(context.Background(), -1); err == nil || !strings.Contains(err.Error(), "relays' token") {
		t.Fatalf("got %v", err)
	}
}

func TestTheLastCatalogIsKeptForWhenFleetControlIsDown(t *testing.T) {
	cache := store.NewCatalogCache(t.TempDir())
	if _, ok, err := cache.Load(); ok || err != nil {
		t.Fatalf("an empty cache: %v, %v", ok, err)
	}
	test, err := apptest.Test{Method: "POST", Path: "/v1/chat/completions", BodyKind: apptest.BodyJSON, Body: `{"stream":true}`,
		Headers: []apptest.Header{{Name: "X-Model", Value: "qwen"}}, ExpectStatus: 200,
		ExpectJSON:   []apptest.ValueCheck{{Path: "id", Is: apptest.Present}},
		ExpectStream: apptest.StreamCheck{MinEvents: 2, LastContains: "[DONE]"}, TimeoutMs: 30000}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	want := types.Catalog{Revision: 3,
		Deployments: []types.Deployment{
			{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 4, PriceUSD: "0.002", PriceUnit: types.PerRequest, Test: test,
				Metadata: `{"runner_contract":1}`},
			{ID: "embed", Capability: "embed", Mode: types.SingleShot, Capacity: 8, PriceUSD: "0.001", PriceUnit: types.PerRequest}},
		Servers: []types.Server{{ID: "gpu-1", OwnerID: "member-42", CredentialSHA256: hash, Deployments: []string{"chat"}, InRotation: []string{"chat"},
			DesiredState: signedState("gpu-1")}}}
	if err := cache.Save(want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := cache.Load()
	if err != nil || !ok || got.Revision != 3 || !reflect.DeepEqual(got.Deployments, want.Deployments) || !reflect.DeepEqual(got.Servers, want.Servers) {
		t.Fatalf("got %+v, %v, %v", got, ok, err)
	}
}

func TestResultsAreReportedToFleetControlWithTheRelayToken(t *testing.T) {
	var got string
	status := http.StatusNoContent
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization") + " " + r.Header.Get("Content-Type") + " " + string(body)
		w.WriteHeader(status)
		if status != http.StatusNoContent {
			_, _ = io.WriteString(w, `{"error":"the body does not hold"}`)
		}
	}))
	defer control.Close()
	c, _ := store.NewControl(control.URL, "relay-token", control.Client())
	at := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)
	results := []types.TestResult{{ID: strings.Repeat("1", 32), ServerID: "gpu-1", DeploymentID: "chat", At: at,
		OK: false, LatencyMs: 80, Detail: "answered 500, expected 200: CUDA out of memory"}}
	if err := c.ReportTestResults(context.Background(), results); err != nil {
		t.Fatal(err)
	}
	want := `POST /v1/relay/test-results Bearer relay-token application/json {"results":[{"id":"11111111111111111111111111111111",` +
		`"server_id":"gpu-1","deployment_id":"chat","at":"2026-11-06T20:00:00Z","ok":false,"latency_ms":80,` +
		`"detail":"answered 500, expected 200: CUDA out of memory"}]}`
	if strings.TrimSpace(got) != want {
		t.Fatalf("fleet control got\n  %s\nwant\n  %s", got, want)
	}
	status = http.StatusBadRequest
	if err := c.ReportTestResults(context.Background(), results); err == nil || !strings.Contains(err.Error(), "the body does not hold") {
		t.Fatalf("a refusal carries fleet control's reason: %v", err)
	}
}

func TestAStatusIsReportedToFleetControlWithTheRelayToken(t *testing.T) {
	var got string
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization") + " " + strings.TrimSpace(string(body))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer control.Close()
	c, _ := store.NewControl(control.URL, "relay-token", control.Client())
	if err := c.ReportStatus(context.Background(), "relay-1", 7, []types.ServerStatus{{ServerID: "gpu-1", Sessions: 2,
		Instances: map[string]int{"live": 1, "chat": 1}, AgentImage: "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"}}); err != nil {
		t.Fatal(err)
	}
	want := `POST /v1/relay/status Bearer relay-token {"relay_id":"relay-1","revision":7,"servers":[{"server_id":"gpu-1","sessions":2,` +
		`"instances":[{"deployment_id":"chat","sessions":1},{"deployment_id":"live","sessions":1}],` +
		`"agent_image":"registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"}]}`
	if got != want {
		t.Fatalf("fleet control got\n  %s\nwant\n  %s", got, want)
	}
	if err := c.ReportStatus(context.Background(), "relay-1", -1, nil); err != nil || !strings.HasSuffix(got, `"revision":-1,"servers":[]}`) {
		t.Fatalf("before any catalog, with no server: %q, %v", got, err)
	}
}

func TestUsageIsReportedToFleetControlWithTheRelayToken(t *testing.T) {
	var got string
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization") + " " + strings.TrimSpace(string(body))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer control.Close()
	c, _ := store.NewControl(control.URL, "relay-token", control.Client())
	if err := c.ReportUsage(context.Background(), []types.UsageRecord{usage("relay-1:s1")}); err != nil {
		t.Fatal(err)
	}
	want := `POST /v1/relay/usage Bearer relay-token {"records":[{"record_id":"relay-1:s1","kind":"session","relay_id":"relay-1",` +
		`"server_id":"gpu-1","deployment_id":"live","owner_id":"operator","session_id":"relay-1:s1","started_at":"2026-11-07T10:00:00Z",` +
		`"ended_at":"2026-11-07T10:30:00Z","duration_ms":1800000,"requests":0,"price_usd":"0.60","price_unit":"hour","value_usd":"0.3"}]}`
	if got != want {
		t.Fatalf("fleet control got\n  %s\nwant\n  %s", got, want)
	}
}
