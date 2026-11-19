package service_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// An agent handing its server to its successor lets go of its tunnel first,
// and opens no other until it is told to: the two never take the relay's
// tunnel from each other.
func TestAPausedAgentLetsGoOfItsTunnelAndOpensNoOtherUntilResumed(t *testing.T) {
	url, tunnels := relay(t)
	answer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "served "+r.URL.Path) })
	a := service.New(websocket(func(ctx context.Context) (tunnel.Session, error) {
		return tunnel.Dial(ctx, url, nil, tunnel.Options{})
	}), answer, quiet())
	a.Sleep = func(context.Context, time.Duration) bool { return true }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = a.Run(ctx) }()

	first := next(t, tunnels)
	a.Pause()
	select {
	case <-first.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the paused agent kept its tunnel")
	}
	select {
	case <-tunnels:
		t.Fatal("the paused agent dialed again")
	case <-time.After(200 * time.Millisecond):
	}
	a.Resume()
	if got := get(t, next(t, tunnels), "/d/gpu/x"); got != "served /d/gpu/x" {
		t.Fatalf("resumed, got %q", got)
	}
}

const (
	oldImage = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0"
	newImage = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"
)

// self is the agent's own container, as a test's Docker has it: it records
// what the agent did, in order, and fails where the test says.
type self struct {
	did      []string
	pull     error
	replace  error
	stays    int // how many checks the new container is found running for; -1 for always
	checks   int
	tunnelOn bool
}

func (s *self) Pull(_ context.Context, image string) error {
	s.did = append(s.did, "pull "+image)
	return s.pull
}

func (s *self) Replace(_ context.Context, container, aside, image string) error {
	s.did = append(s.did, "replace "+container+" aside "+aside+" with "+image)
	return s.replace
}

func (s *self) Running(_ context.Context, container string) (bool, error) {
	s.checks++
	return s.stays < 0 || s.checks <= s.stays, nil
}

func (s *self) Remove(_ context.Context, container string) error {
	s.did = append(s.did, "remove "+container)
	return nil
}

func (s *self) Rename(_ context.Context, from, to string) error {
	s.did = append(s.did, "rename "+from+" to "+to)
	return nil
}

func (s *self) Pause()  { s.tunnelOn = false; s.did = append(s.did, "let go of the tunnel") }
func (s *self) Resume() { s.tunnelOn = true; s.did = append(s.did, "took the tunnel again") }

func upgrader(s *self) (*service.Upgrader, *bytes.Buffer) {
	log := &bytes.Buffer{}
	s.tunnelOn = true
	return &service.Upgrader{Docker: s, Tunnel: s, Container: "fleet-agent", Image: oldImage, Settle: 3 * time.Second,
		Sleep: func(context.Context, time.Duration) bool { return true }, Log: slog.New(slog.NewJSONHandler(log, nil))}, log
}

// The signed state names another image: the agent pulls it, lets go of its
// tunnel, starts it in its own place, and, once the new one has stayed up,
// removes itself.
func TestAnAgentReplacesItselfWithTheImageItsStateNames(t *testing.T) {
	s := &self{stays: -1}
	u, log := upgrader(s)
	if err := u.Upgrade(context.Background(), newImage); err != nil {
		t.Fatal(err)
	}
	want := []string{"pull " + newImage, "let go of the tunnel", "replace fleet-agent aside fleet-agent-old with " + newImage,
		"remove fleet-agent-old"}
	if !slices.Equal(s.did, want) {
		t.Fatalf("the agent did\n  %s\nwant\n  %s", strings.Join(s.did, "\n  "), strings.Join(want, "\n  "))
	}
	if s.checks < 3 {
		t.Errorf("it watched the new agent %d times before going; want each second of the 3 it gives it", s.checks)
	}
	if !strings.Contains(log.String(), `"event":"agent_upgraded"`) || !strings.Contains(log.String(), newImage) {
		t.Errorf("the log: %s", log)
	}
}

func TestAnAgentThatRunsTheImageNamedDoesNothing(t *testing.T) {
	for _, image := range []string{oldImage, ""} {
		s := &self{stays: -1}
		u, _ := upgrader(s)
		if err := u.Upgrade(context.Background(), image); err != nil || len(s.did) != 0 {
			t.Errorf("told %q, the agent did %v, %v", image, s.did, err)
		}
	}
}

// An image that cannot be pulled changes nothing: the agent keeps its
// tunnel and its place.
func TestAnImageThatCannotBePulledLeavesTheAgentAsItIs(t *testing.T) {
	s := &self{pull: errors.New("manifest unknown"), stays: -1}
	u, log := upgrader(s)
	if err := u.Upgrade(context.Background(), newImage); err == nil {
		t.Fatal("the upgrade went on without its image")
	}
	if !slices.Equal(s.did, []string{"pull " + newImage}) || !s.tunnelOn {
		t.Fatalf("the agent did %v; its tunnel is on: %t", s.did, s.tunnelOn)
	}
	if !strings.Contains(log.String(), `"event":"agent_upgrade_failed"`) || !strings.Contains(log.String(), "manifest unknown") {
		t.Errorf("the log: %s", log)
	}
}

// A new agent that does not stay up is removed, and the old one takes its
// name and its tunnel back.
func TestANewAgentThatDoesNotStayUpIsRemovedAndTheOldOneGoesOn(t *testing.T) {
	s := &self{stays: 1}
	u, log := upgrader(s)
	if err := u.Upgrade(context.Background(), newImage); err == nil {
		t.Fatal("the upgrade was called done")
	}
	want := []string{"pull " + newImage, "let go of the tunnel", "replace fleet-agent aside fleet-agent-old with " + newImage,
		"remove fleet-agent", "rename fleet-agent-old to fleet-agent", "took the tunnel again"}
	if !slices.Equal(s.did, want) {
		t.Fatalf("the agent did\n  %s\nwant\n  %s", strings.Join(s.did, "\n  "), strings.Join(want, "\n  "))
	}
	if !strings.Contains(log.String(), `"event":"agent_upgrade_failed"`) {
		t.Errorf("the log: %s", log)
	}
}

// Docker would not start the new one: the store has put the old one's name
// back, and the agent takes its tunnel again.
func TestAnAgentDockerWouldNotReplaceTakesItsTunnelAgain(t *testing.T) {
	s := &self{replace: errors.New("no such image"), stays: -1}
	u, _ := upgrader(s)
	if err := u.Upgrade(context.Background(), newImage); err == nil {
		t.Fatal("the upgrade was called done")
	}
	if got := s.did[len(s.did)-1]; got != "took the tunnel again" || !s.tunnelOn {
		t.Fatalf("the agent did %v", s.did)
	}
}

// The state is told to the upgrader as it is to the applier; it tries again,
// after a while, an upgrade that failed, and stops once it runs the image.
func TestAnUpgradeThatFailedIsTriedAgain(t *testing.T) {
	s := &self{pull: errors.New("registry unreachable"), stays: -1}
	u, _ := upgrader(s)
	tried := make(chan struct{}, 8)
	u.Sleep = func(ctx context.Context, d time.Duration) bool {
		if d >= time.Minute { // the wait between tries
			tried <- struct{}{}
		}
		return ctx.Err() == nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u.Want(newImage)
	go u.Run(ctx)
	for range 2 {
		select {
		case <-tried:
		case <-time.After(5 * time.Second):
			t.Fatal("the upgrade was not tried again")
		}
	}
}

// The agent keeps count of its tunnels, for its metrics to read: whether one
// is open now, and how many it has opened over each transport.
func TestTheAgentKeepsCountOfItsTunnels(t *testing.T) {
	url, tunnels := relay(t)
	a := service.New(websocket(func(ctx context.Context) (tunnel.Session, error) {
		return tunnel.Dial(ctx, url, nil, tunnel.Options{})
	}), http.NotFoundHandler(), quiet())
	a.Sleep = func(context.Context, time.Duration) bool { return true }
	if open, opens := a.Tunnels(); open || len(opens) != 0 {
		t.Fatalf("before it dials: %t, %v", open, opens)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = a.Run(ctx) }()
	first := next(t, tunnels)
	waitUntil(t, "the first tunnel to be counted", func() bool {
		open, opens := a.Tunnels()
		return open && opens["websocket"] == 1
	})
	first.Close()
	next(t, tunnels)
	waitUntil(t, "the second tunnel to be counted", func() bool {
		open, opens := a.Tunnels()
		return open && opens["websocket"] == 2
	})
	a.Pause()
	waitUntil(t, "the paused agent to have no tunnel", func() bool {
		open, _ := a.Tunnels()
		return !open
	})
}

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("gave up waiting for %s", what)
		}
	}
}
