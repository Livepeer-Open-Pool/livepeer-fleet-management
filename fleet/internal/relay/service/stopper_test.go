package service_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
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

// slowNode answers each stop once released, and counts how many it holds at
// once.
type slowNode struct {
	service.Node
	release       chan struct{}
	mu            sync.Mutex
	holding, most int
	stopped       int
}

func (n *slowNode) StopSession(context.Context, string, string, string) error {
	n.mu.Lock()
	n.holding++
	n.most = max(n.most, n.holding)
	n.mu.Unlock()
	<-n.release
	n.mu.Lock()
	n.holding--
	n.stopped++
	n.mu.Unlock()
	return nil
}

// A burst of dropped sessions calls the node a few at a time, not all at
// once: the stops wait their turn, and every one is made.
func TestABurstOfStopsCallsTheNodeAFewAtATime(t *testing.T) {
	node := &slowNode{release: make(chan struct{})}
	stop := service.Stopper(node, "relay-1", quiet())
	for i := range 100 {
		stop("echo", fmt.Sprint("s", i), "tok")
	}
	time.Sleep(50 * time.Millisecond)
	node.mu.Lock()
	holding := node.holding
	node.mu.Unlock()
	if holding != 16 {
		t.Fatalf("%d stops at the node at once, want 16", holding)
	}
	close(node.release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		node.mu.Lock()
		stopped, most := node.stopped, node.most
		node.mu.Unlock()
		if stopped == 100 {
			if most != 16 {
				t.Fatalf("at most %d at once, want 16", most)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d of 100 stops made", stopped)
		}
		time.Sleep(time.Millisecond)
	}
}

// goneNode has let every session go already.
type goneNode struct{ service.Node }

func (goneNode) StopSession(context.Context, string, string, string) error {
	return &nodetypes.Refusal{Status: 404, Message: "session not found"}
}

// A session the node no longer holds needs no stop: a relay that stopped
// cleanly unregistered, which ended its sessions, and a customer may stop one
// first. That is not a failure to alert on.
func TestStoppingASessionTheNodeHasLetGoIsNotAFailure(t *testing.T) {
	var out bytes.Buffer
	var mu sync.Mutex
	log := slog.New(slog.NewJSONHandler(lockedWriter{&mu, &out}, nil))
	service.Stopper(goneNode{}, "relay-1", log)("live", "s1", "tok")
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		logged := out.String()
		mu.Unlock()
		if strings.Contains(logged, `"event":"session_gone"`) {
			return
		}
		if strings.Contains(logged, `"event":"session_stop_failed"`) || time.Now().After(deadline) {
			t.Fatalf("want session_gone, got:\n%s", logged)
		}
		time.Sleep(time.Millisecond)
	}
}

// lockedWriter writes under a lock, so a test reads what a goroutine logs.
type lockedWriter struct {
	mu  *sync.Mutex
	out *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.out.Write(p)
}
