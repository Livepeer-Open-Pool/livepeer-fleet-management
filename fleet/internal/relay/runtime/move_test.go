package runtime_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	agentservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
)

// A fleet agent whose QUIC handshake was too slow serves over TCP, and moves
// to QUIC through a real relay once no session is bound to its tunnel: the
// relay turns the move away while one is, and the agent asks again (lfm-47y).
func TestAnAgentOnTCPMovesToQUICOnceNoSessionIsBoundToItsTunnel(t *testing.T) {
	runner, quicAddr, trust, fleet := relayOverQUIC(t)
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ws := httptest.NewServer(runtime.Tunnels{Fleet: fleet, Log: log}.Handler())
	t.Cleanup(ws.Close)
	wsURL := "ws" + strings.TrimPrefix(ws.URL, "http") + "/tunnel"

	a := agentservice.New([]agentservice.Dialer{
		{Transport: "quic", Dial: func(context.Context) (tunnel.Session, error) {
			return nil, context.DeadlineExceeded // a handshake slower than the agent waits
		}, Move: func(ctx context.Context) (tunnel.Session, error) {
			return tunnel.DialQUIC(ctx, quicAddr, trust, credential, tunnel.Options{Switch: true})
		}},
		{Transport: "websocket", Dial: func(ctx context.Context) (tunnel.Session, error) {
			return tunnel.Dial(ctx, wsURL, http.Header{"Authorization": {"Bearer " + credential}}, tunnel.Options{})
		}},
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "served "+r.URL.Path) }), log)
	a.MoveEvery = 50 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = a.Run(ctx) }()
	waitForCapacity(t, fleet, 2)

	request := func(session string) string {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, runner+"/d/gpu/x", nil)
		req.Header.Set("Livepeer-Session-Id", session)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return string(body)
	}
	// A single-shot session ends once its request is answered; a live one,
	// such as s1, stays bound to the tunnel until the node releases it.
	if got := request("s0"); got != "served /d/gpu/x" {
		t.Fatalf("over TCP: got %q", got)
	}
	if _, _, err := fleet.Bind("gpu", "s1", "tok-s1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // ten asks, each turned away
	if _, opens := a.Tunnels(); opens["quic"] != 0 {
		t.Fatalf("moved with session s1 bound: opened %v", opens)
	}
	if got := request("s2"); got != "served /d/gpu/x" {
		t.Fatalf("while the relay turns the moves away: got %q", got)
	}

	fleet.Release("s1")
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, opens := a.Tunnels(); opens["quic"] == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the agent did not move to QUIC once no session was bound")
		}
	}
	waitForCapacity(t, fleet, 2)
	if got := request("s3"); got != "served /d/gpu/x" {
		t.Fatalf("over QUIC, after the move: got %q", got)
	}
}
