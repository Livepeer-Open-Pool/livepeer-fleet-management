package service_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
)

func TestADroppedSessionIsStoppedOnTheNodeWithItsToken(t *testing.T) {
	node := newFakeNode(answer{})
	stop := service.Stopper(node, "relay-1", quiet())
	stop("live", "s1", "tok")
	if got := node.waitForStops(t, 1); got[0] != "relay-1-live s1 tok" {
		t.Fatalf("got %v", got)
	}
}

func TestADroppedSessionWithoutATokenCannotBeStopped(t *testing.T) {
	var out bytes.Buffer
	node := newFakeNode(answer{})
	stop := service.Stopper(node, "relay-1", slog.New(slog.NewJSONHandler(&out, nil)))
	stop("live", "s1", "")
	time.Sleep(20 * time.Millisecond)
	if got := node.stops(); len(got) != 0 {
		t.Fatalf("the node needs the session's token; got %v", got)
	}
	if !strings.Contains(out.String(), `"event":"session_not_stopped"`) {
		t.Fatalf("want it logged, got:\n%s", out.String())
	}
}
