package service_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// sender records the states it hands to agents, refusing while down. Each
// agent that answers says it runs image.
type sender struct {
	mu    sync.Mutex
	sent  []string // "server generation"
	down  bool
	image string
}

func (s *sender) SendDesiredState(_ context.Context, _ service.Link, server string, state desired.Signed) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down {
		return "", errors.New("the agent did not answer")
	}
	s.sent = append(s.sent, server+" "+state.Generation)
	return s.image, nil
}

func (s *sender) took() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.sent
	s.sent = nil
	slices.Sort(out)
	return out
}

func withState(s types.Server, generation string) types.Server {
	s.DesiredState = desired.Signed{ServerID: s.ID, Generation: generation}
	return s
}

func TestEachAgentIsHandedItsDesiredStateWhenItConnectsAndWhenItChanges(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", withState(gpu("gpu-1", "c1"), "g1"), withState(gpu("gpu-2", "c2"), "g2")))
	s := &sender{}
	now := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)
	d := &service.Deliverer{Fleet: f, Sender: s, Log: quiet(), Now: func() time.Time { return now }}
	d.Pass(context.Background())
	if sent := s.took(); len(sent) != 0 {
		t.Fatalf("no agent is connected: %v", sent)
	}
	disconnect := f.Connect("gpu-1", link("a"))
	f.Connect("gpu-2", link("b"))
	d.Pass(context.Background())
	if sent := s.took(); !slices.Equal(sent, []string{"gpu-1 g1", "gpu-2 g2"}) {
		t.Fatalf("each agent gets its state when it connects: %v", sent)
	}
	d.Pass(context.Background())
	if sent := s.took(); len(sent) != 0 {
		t.Fatalf("not again while nothing changes: %v", sent)
	}
	f.Update(catalog(2, "0.002", withState(gpu("gpu-1", "c1"), "g1-new"), withState(gpu("gpu-2", "c2"), "g2")))
	d.Pass(context.Background())
	if sent := s.took(); !slices.Equal(sent, []string{"gpu-1 g1-new"}) {
		t.Fatalf("a changed state goes to its agent: %v", sent)
	}
	disconnect()
	f.Connect("gpu-1", link("c"))
	d.Pass(context.Background())
	if sent := s.took(); !slices.Equal(sent, []string{"gpu-1 g1-new"}) {
		t.Fatalf("an agent that reconnects gets its state again: %v", sent)
	}
}

func TestAStateTheAgentDidNotTakeIsSentAgainAfterAWhile(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", withState(gpu("gpu-1", "c1"), "g1")))
	f.Connect("gpu-1", link("a"))
	s := &sender{down: true}
	now := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)
	d := &service.Deliverer{Fleet: f, Sender: s, Log: quiet(), Now: func() time.Time { return now }}
	d.Pass(context.Background())
	s.down = false
	d.Pass(context.Background())
	if sent := s.took(); len(sent) != 0 {
		t.Fatalf("not at once: %v", sent)
	}
	now = now.Add(5 * time.Second)
	d.Pass(context.Background())
	if sent := s.took(); !slices.Equal(sent, []string{"gpu-1 g1"}) {
		t.Fatalf("5 s later, again: %v", sent)
	}
}

// An agent says what image it runs when it answers its desired state. The
// relay reports that with the server's status, for as long as that tunnel
// lasts: an agent that connects again may be another image.
func TestTheRelayReportsWhatImageEachAgentSaysItRuns(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", withState(gpu("gpu-1", "c1"), "g1")))
	s := &sender{image: "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0"}
	d := &service.Deliverer{Fleet: f, Sender: s, Log: quiet(), Now: time.Now}
	disconnect := f.Connect("gpu-1", link("a"))
	if got := f.Statuses(); len(got) != 1 || got[0].AgentImage != "" {
		t.Fatalf("before the agent has answered: %+v", got)
	}
	d.Pass(context.Background())
	if got := f.Statuses(); got[0].AgentImage != "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0" {
		t.Fatalf("once it has: %+v", got)
	}

	disconnect()
	f.Connect("gpu-1", link("b"))
	if got := f.Statuses(); got[0].AgentImage != "" {
		t.Fatalf("a new tunnel's agent has not said yet: %+v", got)
	}
	s.image = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"
	d.Pass(context.Background())
	if got := f.Statuses(); got[0].AgentImage != "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1" {
		t.Fatalf("the agent that came back: %+v", got)
	}
}
