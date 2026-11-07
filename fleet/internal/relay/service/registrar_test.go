package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/config"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

func relayConfig() config.Config {
	return config.Config{RelayID: "relay-1", PublicURL: "http://relay:7000", Version: "fleet-relay/test", BootstrapSecret: "bootstrap"}
}

// echoAndLive is the catalog most tests serve: two deployments, and a server
// serving both.
func echoAndLive() ([]types.Deployment, []types.Server) {
	return []types.Deployment{
			{ID: "echo", Capability: "chat", Mode: types.SingleShot, Capacity: 2, PriceUSD: "0.002", PriceUnit: types.PerRequest, Metadata: `{"v":1}`},
			{ID: "live", Capability: "video", Mode: types.Persistent, Capacity: 1, PriceUSD: "1.50", PriceUnit: types.PerHour},
		},
		[]types.Server{{ID: "gpu-0", Deployments: []string{"echo", "live"}, InRotation: []string{"echo", "live"}}}
}

func TestTheSnapshotRegistersEveryDeploymentAtTheOperatorsPrice(t *testing.T) {
	cfg := relayConfig()
	f := service.NewFleet(echoAndLive())
	f.Connect("gpu-0", link("tunnel"))
	req := service.Snapshot(cfg, f)
	if req.RunnerID != "relay-1" || req.Version != "fleet-relay/test" || len(req.Apps) != 2 {
		t.Fatalf("got %+v", req)
	}
	want := nodetypes.App{
		ID: "relay-1-echo", App: "chat", RunnerURL: "http://relay:7000/d/echo", Mode: "single-shot", Capacity: 2,
		PriceInfo: nodetypes.PriceInfo{Price: json.Number("0.002"), Currency: "usd", Unit: "fixed"},
		Status:    "ready", Metadata: `{"v":1}`, SessionIDs: []string{},
	}
	if got := req.Apps[0]; !sameApp(got, want) {
		t.Errorf("per-request deployment:\n got %+v\nwant %+v", got, want)
	}
	if got := req.Apps[1].PriceInfo; got.Price != "1.50" || got.Unit != "hour" {
		t.Errorf("an hourly price goes to the node per hour, got %+v", got)
	}
}

func TestLaterBeatsUseTheSecretTheNodeGave(t *testing.T) {
	node := newFakeNode(answer{resp: registered("sec", "http://node/ai/trickle/c1")})
	r := registrar(node)
	beat(t, r)
	beat(t, r)
	if got := node.credentialsUsed(); len(got) != 2 || got[0] != "bootstrap" || got[1] != "sec" {
		t.Fatalf("want bootstrap then the runner's secret, got %v", got)
	}
}

func TestARefusedCredentialRegistersAgainWithTheBootstrapSecret(t *testing.T) {
	node := newFakeNode(
		answer{resp: registered("sec", "")},
		answer{err: &nodetypes.Refusal{Status: http.StatusUnauthorized, Message: "invalid runner credential"}},
		answer{resp: registered("sec2", "")},
	)
	r := registrar(node)
	beat(t, r)
	if _, err := r.Beat(context.Background()); err == nil {
		t.Fatal("the refusal should be reported")
	}
	beat(t, r)
	beat(t, r)
	want := []string{"bootstrap", "sec", "bootstrap", "sec2"}
	if got := node.credentialsUsed(); !equal(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
}

func TestOtherFailuresKeepTheRunnersSecret(t *testing.T) {
	node := newFakeNode(
		answer{resp: registered("sec", "")},
		answer{err: errors.New("connection refused")},
		answer{resp: registered("", "")},
	)
	r := registrar(node)
	beat(t, r)
	_, _ = r.Beat(context.Background())
	beat(t, r)
	want := []string{"bootstrap", "sec", "sec"}
	if got := node.credentialsUsed(); !equal(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
}

func TestABeatSaysWhenToBeatAgain(t *testing.T) {
	resp := registered("sec", "")
	resp.HeartbeatInterval = "7s"
	r := registrar(newFakeNode(answer{resp: resp}))
	if got := beat(t, r); got != 7*time.Second {
		t.Fatalf("want the node's interval, got %v", got)
	}
}

func TestTheChannelIsSubscribedOnceAndAgainWhenItChanges(t *testing.T) {
	node := newFakeNode(
		answer{resp: registered("sec", "http://node/ai/trickle/c1")},
		answer{resp: registered("", "http://node/ai/trickle/c1")},
		answer{resp: registered("", "http://node/ai/trickle/c2")},
	)
	r := registrar(node)
	beat(t, r)
	beat(t, r)
	beat(t, r)
	if got := node.subscribedTo(2); !equal(got, []string{"http://node/ai/trickle/c1", "http://node/ai/trickle/c2"}) {
		t.Fatalf("got %v", got)
	}
}

func TestAnEndedSubscriptionIsStartedAgain(t *testing.T) {
	node := newFakeNode(answer{resp: registered("sec", "http://node/ai/trickle/c1")})
	node.subscriptionsEnd = true
	r := registrar(node)
	deadline := time.Now().Add(2 * time.Second)
	for len(node.subscribedTo(0)) < 2 && time.Now().Before(deadline) {
		beat(t, r)
		time.Sleep(5 * time.Millisecond)
	}
	if got := node.subscribedTo(0); len(got) < 2 {
		t.Fatalf("want the channel subscribed again after it ended, got %v", got)
	}
}

func TestRunUnregistersOnShutdown(t *testing.T) {
	resp := registered("sec", "")
	resp.HeartbeatInterval = "1ms"
	node := newFakeNode(answer{resp: resp})
	ctx, cancel := context.WithCancel(context.Background())
	node.onHeartbeat = func(n int) {
		if n == 3 {
			cancel()
		}
	}
	if err := registrar(node).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if got := node.unregisteredWith(); !equal(got, []string{"relay-1 sec"}) {
		t.Fatalf("want one unregister with the runner's secret, got %v", got)
	}
}

func TestASavedCredentialReattachesOnTheFirstBeat(t *testing.T) {
	var out bytes.Buffer
	node := newFakeNode(answer{resp: registered("", "")}) // a known runner gets no new secret
	r := registrarWith(node, &memory{secret: "saved"}, slog.New(slog.NewJSONHandler(&out, nil)))
	beat(t, r)
	if got := node.credentialsUsed(); !equal(got, []string{"saved"}) {
		t.Fatalf("want the saved credential first, got %v", got)
	}
	if !strings.Contains(out.String(), `"event":"reattached"`) {
		t.Errorf("want the reattachment logged, got:\n%s", out.String())
	}
}

func TestASecretTheNodeIssuesIsSaved(t *testing.T) {
	saved := &memory{}
	beat(t, registrarWith(newFakeNode(answer{resp: registered("sec", "")}), saved, quiet()))
	if saved.saved() != "sec" {
		t.Fatalf("want sec saved, got %q", saved.saved())
	}
}

func TestARefusedCredentialIsForgotten(t *testing.T) {
	saved := &memory{secret: "stale"}
	node := newFakeNode(
		answer{err: &nodetypes.Refusal{Status: http.StatusUnauthorized, Message: "invalid runner credential"}},
		answer{resp: registered("fresh", "")},
	)
	r := registrarWith(node, saved, quiet())
	_, _ = r.Beat(context.Background())
	if saved.saved() != "" {
		t.Fatalf("want the refused credential forgotten, got %q", saved.saved())
	}
	beat(t, r)
	if got := node.credentialsUsed(); !equal(got, []string{"stale", "bootstrap"}) || saved.saved() != "fresh" {
		t.Fatalf("want stale then bootstrap and fresh saved, got %v and %q", got, saved.saved())
	}
}

func TestUnregisteringForgetsTheCredential(t *testing.T) {
	resp := registered("sec", "")
	resp.HeartbeatInterval = "1ms"
	node := newFakeNode(answer{resp: resp})
	ctx, cancel := context.WithCancel(context.Background())
	node.onHeartbeat = func(int) { cancel() }
	saved := &memory{}
	if err := registrarWith(node, saved, quiet()).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if saved.saved() != "" {
		t.Fatalf("an unregistered runner's credential is useless; got %q saved", saved.saved())
	}
}

// served is a relay whose deployment "gpu" is served by server gpu-1, two
// sessions at a time, and reached through its tunnel.
func served() (config.Config, *service.Fleet) {
	cfg := relayConfig()
	deployments, _ := echoAndLive()
	deployments = append(deployments, types.Deployment{ID: "gpu", Capability: "llm", Mode: types.SingleShot,
		Capacity: 2, PriceUSD: "0.01", PriceUnit: types.PerRequest})
	return cfg, service.NewFleet(deployments, []types.Server{{ID: "gpu-1", Deployments: []string{"gpu"}, InRotation: []string{"gpu"}}})
}

func TestADeploymentWithNoServerConnectedIsRegisteredButUnavailable(t *testing.T) {
	cfg, f := served()
	app := appOf(t, service.Snapshot(cfg, f), "relay-1-gpu")
	if app.ID != "relay-1-gpu" || app.Status != "unavailable" || app.Capacity != 1 {
		t.Fatalf("want relay-1-gpu unavailable at the node's least capacity, got %+v", app)
	}
	f.Connect("gpu-1", link("tunnel"))
	app = appOf(t, service.Snapshot(cfg, f), "relay-1-gpu")
	if app.Status != "ready" || app.Capacity != 2 {
		t.Fatalf("want ready with the server's 2 sessions, got %+v", app)
	}
}

func TestAServerConnectingIsRegisteredBeforeTheInterval(t *testing.T) {
	cfg, f := served()
	resp := registered("sec", "")
	resp.HeartbeatInterval = "1h"
	node := newFakeNode(answer{resp: resp})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = service.NewRegistrar(cfg, node, f, service.NewSessions(f, cfg.RelayID, quiet()), &memory{}, quiet()).Run(ctx)
	}()
	node.waitForHeartbeats(t, 1)
	f.Connect("gpu-1", link("tunnel"))
	got := node.waitForHeartbeats(t, 2)
	if app := appOf(t, got[1], "relay-1-gpu"); app.Status != "ready" || app.Capacity != 2 {
		t.Fatalf("the early heartbeat should carry the new capacity, got %+v", app)
	}
}

// fakeNode answers heartbeats from a queue, repeating the last answer, and
// records what the relay sent.
type fakeNode struct {
	mu               sync.Mutex
	answers          []answer
	credentials      []string
	requests         []nodetypes.HeartbeatRequest
	subscriptions    []string
	unregistered     []string
	stopped          []string
	subscriptionsEnd bool
	onHeartbeat      func(n int)
}

type answer struct {
	resp nodetypes.HeartbeatResponse
	err  error
}

func newFakeNode(answers ...answer) *fakeNode { return &fakeNode{answers: answers} }

func (n *fakeNode) Heartbeat(_ context.Context, credential string, req nodetypes.HeartbeatRequest) (nodetypes.HeartbeatResponse, error) {
	n.mu.Lock()
	n.credentials = append(n.credentials, credential)
	n.requests = append(n.requests, req)
	a := n.answers[0]
	if len(n.answers) > 1 {
		n.answers = n.answers[1:]
	}
	count, hook := len(n.credentials), n.onHeartbeat
	n.mu.Unlock()
	if hook != nil {
		hook(count)
	}
	return a.resp, a.err
}

func (n *fakeNode) Subscribe(ctx context.Context, url string, _ func(nodetypes.SessionEvent)) error {
	n.mu.Lock()
	n.subscriptions = append(n.subscriptions, url)
	ends := n.subscriptionsEnd
	n.mu.Unlock()
	if ends {
		return errors.New("channel gone")
	}
	<-ctx.Done()
	return ctx.Err()
}

func (n *fakeNode) Unregister(_ context.Context, runnerID, credential string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.unregistered = append(n.unregistered, runnerID+" "+credential)
	return nil
}

// waitForHeartbeats waits up to 3 s for want heartbeats and returns them.
func (n *fakeNode) waitForHeartbeats(t *testing.T, want int) []nodetypes.HeartbeatRequest {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		n.mu.Lock()
		got := append([]nodetypes.HeartbeatRequest{}, n.requests...)
		n.mu.Unlock()
		if len(got) >= want {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("want %d heartbeats, got %d", want, len(got))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (n *fakeNode) StopSession(_ context.Context, appID, session, token string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.stopped = append(n.stopped, appID+" "+session+" "+token)
	return nil
}

func (n *fakeNode) stops() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string{}, n.stopped...)
}

func (n *fakeNode) waitForStops(t *testing.T, want int) []string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for len(n.stops()) < want {
		if time.Now().After(deadline) {
			t.Fatalf("want %d stops, got %v", want, n.stops())
		}
		time.Sleep(time.Millisecond)
	}
	return n.stops()
}

func (n *fakeNode) credentialsUsed() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string{}, n.credentials...)
}

func (n *fakeNode) unregisteredWith() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string{}, n.unregistered...)
}

// subscribedTo waits briefly for at least want subscriptions, which start on
// their own goroutine, then returns them all.
func (n *fakeNode) subscribedTo(want int) []string {
	deadline := time.Now().Add(time.Second)
	for {
		n.mu.Lock()
		got := append([]string{}, n.subscriptions...)
		n.mu.Unlock()
		if len(got) >= want || time.Now().After(deadline) {
			return got
		}
		time.Sleep(time.Millisecond)
	}
}

func registered(secret, channel string) nodetypes.HeartbeatResponse {
	resp := nodetypes.HeartbeatResponse{RunnerID: "relay-1", HeartbeatInterval: "5s", HeartbeatSecret: secret}
	if channel != "" {
		resp.O2R = &nodetypes.Channel{Name: "o2r", URL: channel}
	}
	return resp
}

func registrar(node service.Node) *service.Registrar {
	return registrarWith(node, &memory{}, quiet())
}

func registrarWith(node service.Node, saved *memory, log *slog.Logger) *service.Registrar {
	cfg := relayConfig()
	f := service.NewFleet(echoAndLive())
	return service.NewRegistrar(cfg, node, f, service.NewSessions(f, cfg.RelayID, quiet()), saved, log)
}

// memory keeps a credential in memory, as the relay's store keeps it in a file.
type memory struct {
	mu     sync.Mutex
	secret string
}

func (m *memory) Load() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.secret, nil
}

func (m *memory) Save(secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secret = secret
	return nil
}

func (m *memory) saved() string {
	s, _ := m.Load()
	return s
}

func beat(t *testing.T, r *service.Registrar) time.Duration {
	t.Helper()
	next, err := r.Beat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func sameApp(a, b nodetypes.App) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y) && a.SessionIDs != nil
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// appOf finds an app in a snapshot by its id.
func appOf(t *testing.T, req nodetypes.HeartbeatRequest, id string) nodetypes.App {
	t.Helper()
	for _, a := range req.Apps {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("no app %s in %+v", id, req.Apps)
	return nodetypes.App{}
}

func TestTheSnapshotFollowsTheCatalog(t *testing.T) {
	cfg := relayConfig()
	f := service.NewFleet(nil, nil)
	f.Update(types.Catalog{Revision: 1, Deployments: []types.Deployment{{ID: "fresh", Capability: "chat", Mode: types.SingleShot,
		Capacity: 1, PriceUSD: "0.01", PriceUnit: types.PerRequest}}})
	req := service.Snapshot(cfg, f)
	if len(req.Apps) != 1 || req.Apps[0].ID != "relay-1-fresh" || req.Apps[0].PriceInfo.Price != "0.01" {
		t.Fatalf("the snapshot should hold the catalog's deployments, got %+v", req.Apps)
	}
}

func TestTheRegistrarWaitsForItsFirstCatalog(t *testing.T) {
	cfg := relayConfig()
	f := service.NewFleet(nil, nil)
	node := newFakeNode(answer{resp: registered("sec", "")})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = service.NewRegistrar(cfg, node, f, service.NewSessions(f, cfg.RelayID, quiet()), &memory{}, quiet()).Run(ctx)
	}()
	time.Sleep(100 * time.Millisecond)
	if len(node.credentialsUsed()) != 0 {
		t.Fatal("the relay registered before it knew what it serves")
	}
	deployments, _ := echoAndLive()
	f.Update(types.Catalog{Revision: 1, Deployments: deployments})
	node.waitForHeartbeats(t, 1)
}

func TestANodeThatForgetsTheRunnerEndsEverySessionItHad(t *testing.T) {
	node := newFakeNode(
		answer{resp: registered("sec", "")},
		answer{err: &nodetypes.Refusal{Status: http.StatusUnauthorized, Message: "invalid runner credential"}},
	)
	cfg := relayConfig()
	f := service.NewFleet(echoAndLive())
	f.Connect("gpu-0", link("a"))
	sessions := service.NewSessions(f, cfg.RelayID, quiet())
	meter := &service.Meter{Fleet: f, RelayID: cfg.RelayID}
	sessions.Meter = meter
	r := service.NewRegistrar(cfg, node, f, sessions, &memory{}, quiet())
	beat(t, r)
	started := time.Now().Add(-time.Minute)
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-live", Session: "s1", Token: "tok", At: started})

	// The node restarted: it refuses the runner's secret, and has forgotten
	// its sessions, so it will never release them.
	if _, err := r.Beat(context.Background()); err == nil {
		t.Fatal("the refusal should be reported")
	}
	if sessions.Open() != 0 {
		t.Fatalf("%d sessions still open after the node forgot them", sessions.Open())
	}
	if _, bound := f.ServerOf("s1"); bound {
		t.Fatal("s1 still holds its place on gpu-0")
	}
	records := meter.Take(time.Now().Add(time.Hour))
	if len(records) != 1 || records[0].SessionID != "s1" || records[0].EndedAt == "" || records[0].DurationMs < 60_000 {
		t.Fatalf("s1's usage: %+v", records)
	}
}
