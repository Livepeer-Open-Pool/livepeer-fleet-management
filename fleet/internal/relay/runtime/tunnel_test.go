package runtime_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// credential is server gpu-1's; credentialHash is its SHA-256.
const (
	credential     = "test"
	credentialHash = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

// relayWithServers runs a relay whose deployment "gpu" is served by server
// gpu-1, returning its runner endpoint, its tunnel endpoint and its fleet.
func relayWithServers(t *testing.T) (runner, tunnels string, fleet *service.Fleet) {
	t.Helper()
	runner, tunnels, fleet, _ = relayWithSessions(t)
	return runner, tunnels, fleet
}

// relayWithSessions is relayWithServers, with the sessions the relay follows.
func relayWithSessions(t *testing.T) (runner, tunnels string, fleet *service.Fleet, sessions *service.Sessions) {
	t.Helper()
	deployments := []types.Deployment{{ID: "gpu", Capability: "llm", Mode: types.SingleShot, Capacity: 2, PriceUSD: "0.01", PriceUnit: types.PerRequest}}
	servers := []types.Server{{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"gpu"}, InRotation: []string{"gpu"}}}
	fleet = service.NewFleet(deployments, servers)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	sessions = service.NewSessions(fleet, "relay-1", log)
	r := httptest.NewServer(runtime.Handler(fleet, sessions, log))
	t.Cleanup(r.Close)
	tn := httptest.NewServer(runtime.Tunnels{Fleet: fleet, Log: log}.Handler())
	t.Cleanup(tn.Close)
	return r.URL, "ws" + strings.TrimPrefix(tn.URL, "http") + "/tunnel", fleet, sessions
}

// agent dials the relay as a server would and serves every stream as HTTP,
// reporting what it received.
func agent(t *testing.T, url, credential string) (tunnel.Session, chan seen, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := tunnel.Dial(ctx, url, http.Header{"Authorization": {"Bearer " + credential}}, tunnel.Options{})
	if err != nil {
		return nil, nil, err
	}
	got := make(chan seen, 4)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- seen{r.Method, r.URL.Path, r.URL.RawQuery, string(body), r.Header.Clone()}
		_, _ = io.WriteString(w, "from the server")
	})}
	go func() { _ = srv.Serve(s) }()
	t.Cleanup(func() { srv.Close(); s.Close() })
	return s, got, nil
}

func waitForCapacity(t *testing.T, fleet *service.Fleet, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for fleet.Capacity("gpu") != want {
		if time.Now().After(deadline) {
			t.Fatalf("want capacity %d, have %d", want, fleet.Capacity("gpu"))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAnUnknownCredentialCannotOpenATunnel(t *testing.T) {
	_, tunnels, fleet := relayWithServers(t)
	_, _, err := agent(t, tunnels, "not-the-credential")
	var refused *tunnel.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized {
		t.Fatalf("want a 401 refusal, got %v", err)
	}
	if fleet.Capacity("gpu") != 0 {
		t.Fatal("a refused server added capacity")
	}
}

func TestARequestReachesItsServerOverTheTunnel(t *testing.T) {
	runner, tunnels, fleet := relayWithServers(t)
	_, got, err := agent(t, tunnels, credential)
	if err != nil {
		t.Fatal(err)
	}
	waitForCapacity(t, fleet, 2)

	req, _ := http.NewRequest(http.MethodPost, runner+"/d/gpu/v1/chat?x=1", strings.NewReader("hello"))
	req.Header.Set("Livepeer-Session-Id", "s1")
	req.Header.Set("Livepeer-Session-Token", "tok")
	req.Header.Set("Livepeer-Payment", "ticket")
	req.Header.Set("Livepeer-Segment", "seg")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "from the server" {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
	s := received(t, got)
	if s.Method != http.MethodPost || s.Path != "/d/gpu/v1/chat" || s.Query != "x=1" || s.Body != "hello" {
		t.Fatalf("the server saw %+v", s)
	}
	if s.Header.Get("Livepeer-Payment") != "" || s.Header.Get("Livepeer-Segment") != "" {
		t.Error("payment headers reached the server")
	}
	if s.Header.Get("Livepeer-Session-Id") != "s1" || s.Header.Get("Livepeer-Session-Token") != "tok" {
		t.Error("session headers did not reach the server")
	}
}

// The node's reserved and released can be late or lost: a single-shot request
// opens its session, so it is metered, and ends it once answered, so its
// server's place is free.
func TestASingleShotRequestOpensItsSessionAndEndsItWhenAnswered(t *testing.T) {
	runner, tunnels, fleet, sessions := relayWithSessions(t)
	meter := &service.Meter{Fleet: fleet, RelayID: "relay-1"}
	sessions.Meter = meter
	if _, _, err := agent(t, tunnels, credential); err != nil {
		t.Fatal(err)
	}
	waitForCapacity(t, fleet, 2)
	for _, session := range []string{"s1", "s2", "s3"} { // more than gpu-1 takes at once
		req, _ := http.NewRequest(http.MethodGet, runner+"/d/gpu/v1/chat", nil)
		req.Header.Set("Livepeer-Session-Id", session)
		req.Header.Set("Livepeer-Session-Token", "tok")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: got %d", session, resp.StatusCode)
		}
		// The relay ends the session after it has written the answer, which
		// the client can read first.
		deadline := time.Now().Add(3 * time.Second)
		for sessions.Open() != 0 {
			if time.Now().After(deadline) {
				t.Fatalf("%s is still open after its answer", session)
			}
			time.Sleep(time.Millisecond)
		}
	}
	if records := meter.Take(time.Now().Add(time.Hour)); len(records) != 1 || records[0].Requests != 3 {
		t.Fatalf("three requests booked: %+v", records)
	}
}

func TestWithNoServerConnectedADeploymentIsUnavailable(t *testing.T) {
	runner, _, _ := relayWithServers(t)
	req, _ := http.NewRequest(http.MethodGet, runner+"/d/gpu/x", nil)
	req.Header.Set("Livepeer-Session-Id", "s1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	assertError(t, resp, http.StatusServiceUnavailable)
}

func TestARequestWithoutASessionIsRefused(t *testing.T) {
	runner, tunnels, fleet := relayWithServers(t)
	if _, _, err := agent(t, tunnels, credential); err != nil {
		t.Fatal(err)
	}
	waitForCapacity(t, fleet, 2)
	resp, err := http.Get(runner + "/d/gpu/x")
	if err != nil {
		t.Fatal(err)
	}
	assertError(t, resp, http.StatusBadRequest)
}

func TestAServerWhoseTunnelEndsLeavesTheFleet(t *testing.T) {
	_, tunnels, fleet := relayWithServers(t)
	s, _, err := agent(t, tunnels, credential)
	if err != nil {
		t.Fatal(err)
	}
	waitForCapacity(t, fleet, 2)
	s.Close()
	waitForCapacity(t, fleet, 0)
}
