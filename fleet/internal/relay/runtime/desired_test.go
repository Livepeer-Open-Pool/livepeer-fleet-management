package runtime_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	agentruntime "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/runtime"
	agentservice "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	agentstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/store"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
)

// TestAnAgentTakesTheStateTheRelayHandsIt runs the agent's own handler at the
// far end of the tunnel, so the two ends agree on the wire.
func TestAnAgentTakesTheStateTheRelayHandsIt(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	keeper := &agentservice.Keeper{Key: public, ServerID: "gpu-1", Store: agentstore.NewStateFile(t.TempDir()), Log: quiet()}
	link := app(t, agentruntime.DesiredState(keeper, quiet()).ServeHTTP)
	file, _ := desired.Generate(desired.Spec{})
	t0 := time.Unix(1_800_000_000, 0)

	state := desired.Sign(key, "gpu-1", t0, file)
	if err := (runtime.StateSender{}).SendDesiredState(context.Background(), link, "gpu-1", state); err != nil {
		t.Fatal(err)
	}
	if current, _, ok := keeper.Current(); !ok || current != state {
		t.Fatalf("the agent runs what it was handed: %+v", current)
	}

	older := desired.Sign(key, "gpu-1", t0.Add(-time.Minute), file)
	if err := (runtime.StateSender{}).SendDesiredState(context.Background(), link, "gpu-1", older); err == nil ||
		!strings.Contains(err.Error(), "older than the one it runs") {
		t.Fatalf("the agent's refusal reaches the relay: %v", err)
	}
	forged := desired.Sign(key, "gpu-2", t0.Add(time.Minute), file)
	if err := (runtime.StateSender{}).SendDesiredState(context.Background(), link, "gpu-1", forged); err == nil ||
		!strings.Contains(err.Error(), "for gpu-2, not gpu-1") {
		t.Fatalf("another server's state is refused: %v", err)
	}
}

func quiet() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }
