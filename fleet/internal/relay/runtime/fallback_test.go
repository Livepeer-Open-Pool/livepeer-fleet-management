package runtime_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// echo stands in for the node's TLS proxy: it echoes what it receives and
// counts its connections.
func echo(t *testing.T) (addr string, connections *atomic.Int32) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	connections = &atomic.Int32{}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return l.Addr().String(), connections
}

// relayWithFallback runs a relay's tunnel endpoint that passes the node's
// hostname through to nodeTLS, returning the endpoint's address.
func relayWithFallback(t *testing.T, nodeTLS string) string {
	t.Helper()
	deployments := []types.Deployment{{ID: "gpu", Capability: "llm", Mode: types.Persistent, Capacity: 1, PriceUSD: "1", PriceUnit: types.PerHour}}
	servers := []types.Server{{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"gpu"}, InRotation: []string{"gpu"}}}
	tunnels := runtime.Tunnels{Fleet: service.NewFleet(deployments, servers), NodeTLS: nodeTLS,
		Log: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	srv := httptest.NewServer(tunnels.Handler())
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/tunnel"
}

// openToNode opens a stream from the agent's side and asks for target.
func openToNode(t *testing.T, url, target string) net.Conn {
	t.Helper()
	s, _, err := agent(t, url, credential)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := s.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Close() })
	if _, err := io.WriteString(stream, target+"\n"); err != nil {
		t.Fatal(err)
	}
	_ = stream.SetDeadline(time.Now().Add(3 * time.Second))
	return stream
}

func TestAnAgentReachesTheNodesTLSProxyThroughItsTunnel(t *testing.T) {
	proxy, _ := echo(t)
	stream := openToNode(t, relayWithFallback(t, proxy), "node")
	if _, err := io.WriteString(stream, "client hello"); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len("client hello"))
	if _, err := io.ReadFull(stream, got); err != nil || string(got) != "client hello" {
		t.Fatalf("the bytes did not come back from the node's side: %q, %v", got, err)
	}
}

func TestAnAgentCannotReachAnythingElseThroughTheRelay(t *testing.T) {
	proxy, connections := echo(t)
	stream := openToNode(t, relayWithFallback(t, proxy), "db.internal:5432")
	expectClosed(t, stream)
	if connections.Load() != 0 {
		t.Fatal("the relay dialed out for another destination")
	}
}

func TestARelayThatKnowsNoNodeAddressRefusesTheFallback(t *testing.T) {
	stream := openToNode(t, relayWithFallback(t, ""), "node")
	expectClosed(t, stream)
}

// expectClosed wants the relay to close the stream, not leave it waiting.
func expectClosed(t *testing.T, stream net.Conn) {
	t.Helper()
	n, err := stream.Read(make([]byte, 1))
	var timeout net.Error
	if err == nil || (errors.As(err, &timeout) && timeout.Timeout()) {
		t.Fatalf("want the relay to close the stream, got %d bytes and %v", n, err)
	}
}
