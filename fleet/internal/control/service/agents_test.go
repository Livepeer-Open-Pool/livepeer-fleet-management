package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

const (
	agentV1 = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0"
	agentV2 = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1"
)

// behind is gpu-<n>, connected, its agent running v1, with sessions, as a
// relay reported at revision 10; it runs one instance, in rotation.
func behind(n string, sessions int) service.AgentOf {
	return service.AgentOf{ServerID: "gpu-" + n, Image: agentV1, Connected: true, Sessions: sessions, StatusRevision: 10, Movable: true}
}

func agentSteps(plan []service.AgentStep) []string {
	var out []string
	for _, s := range plan {
		out = append(out, s.Action+" "+s.ServerID)
	}
	slices.Sort(out)
	return out
}

// As a deployment's rollout moves instances: a quarter of the connected
// servers at once, at least one, idle ones first.
func TestAgentsMoveAFewServersAtATimeIdleFirst(t *testing.T) {
	five := []service.AgentOf{behind("1", 1), behind("2", 1), behind("3", 1), behind("4", 1), behind("5", 0)}
	if got := agentSteps(service.PlanAgents(agentV2, five, t0)); !slices.Equal(got, []string{"hold gpu-1", "hold gpu-5"}) {
		t.Fatalf("got %v", got)
	}
	// One already on its way counts towards the quarter.
	five[4].Moving, five[4].Wanted, five[4].Since, five[4].MoveRevision = true, agentV2, t0, 11
	if got := agentSteps(service.PlanAgents(agentV2, five, t0)); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("with one moving: %v", got)
	}
}

// A server is not taken out while it is all that serves a deployment others
// could serve: after a relay starts again, its servers come back one by one,
// and the first back is not the first to go.
func TestAServerThatAloneServesADeploymentWaitsForAnother(t *testing.T) {
	// A server not connected was last reported a minute ago: on its way back.
	serving := func(n string, connected bool) service.AgentOf {
		a := behind(n, 0)
		a.Connected, a.Runs = connected, []string{"chat"}
		if connected {
			a.Serves = []string{"chat"}
		} else {
			a.LastSeen = t0.Add(-time.Minute)
		}
		return a
	}
	if got := service.PlanAgents(agentV2, []service.AgentOf{serving("1", true), serving("2", false)}, t0); len(got) != 0 {
		t.Fatalf("the other server is not back yet: %v", agentSteps(got))
	}
	// One gone fifteen minutes, or never seen, is not waited for: a dead
	// server listed beside the last live one must not keep its agent behind
	// for good, as it would a deployment's rollout.
	gone, never := serving("2", false), serving("3", false)
	gone.LastSeen, never.LastSeen = t0.Add(-15*time.Minute), time.Time{}
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{serving("1", true), gone, never}, t0)); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("the others are long gone: %v", got)
	}
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{serving("1", true), serving("2", true)}, t0)); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("with another serving: %v", got)
	}
	// Two that serve the same deployment are not both taken at once, whatever the quarter allows.
	eight := []service.AgentOf{serving("1", true), serving("2", true)}
	for _, n := range []string{"3", "4", "5", "6", "7", "8"} {
		other := behind(n, 1)
		other.Runs, other.Serves = []string{"live"}, []string{"live"}
		eight = append(eight, other)
	}
	if got := agentSteps(service.PlanAgents(agentV2, eight, t0)); !slices.Equal(got, []string{"hold gpu-1", "hold gpu-3"}) {
		t.Fatalf("of eight, two at once, and never both of chat's: %v", got)
	}
	// A deployment's only server has no other to wait for.
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{serving("1", true)}, t0)); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("a lone server: %v", got)
	}
}

func TestOnlyAnAgentThatCanMoveIsMoved(t *testing.T) {
	current := behind("1", 0)
	current.Image = agentV2
	silent := behind("2", 0)
	silent.Image = "" // it does not say what it runs, so it cannot be seen to move
	gone := behind("3", 0)
	gone.Connected = false
	held := behind("4", 0)
	held.Movable = false // the operator holds an instance, a rollout is moving one, or the server is retiring
	if got := service.PlanAgents(agentV2, []service.AgentOf{current, silent, gone, held}, t0); len(got) != 0 {
		t.Fatalf("got %v", agentSteps(got))
	}
	// And none moves when fleet control wants no image.
	if got := service.PlanAgents("", []service.AgentOf{behind("1", 0)}, t0); len(got) != 0 {
		t.Fatalf("with no image wanted: %v", agentSteps(got))
	}
}

// A server out of rotation is told the new image only once a relay that knew
// it was held reports no session left on it: replacing an agent drops its
// tunnel, and the sessions on it.
func TestAnAgentIsToldItsNewImageOnceItsServerIsIdle(t *testing.T) {
	moving := behind("1", 1)
	moving.Moving, moving.Wanted, moving.Since, moving.MoveRevision = true, agentV2, t0, 11
	plan := func(a service.AgentOf, at time.Time) []string {
		return agentSteps(service.PlanAgents(agentV2, []service.AgentOf{a}, at))
	}

	stale := moving
	stale.Sessions = 0 // a report from before it was held out
	if got := plan(stale, t0); len(got) != 0 {
		t.Fatalf("a relay that had not heard of the move is not believed: %v", got)
	}
	busy := moving
	busy.StatusRevision = 11
	if got := plan(busy, t0); len(got) != 0 {
		t.Fatalf("it still has a session: %v", got)
	}
	idle := busy
	idle.Sessions = 0
	if got := plan(idle, t0); !slices.Equal(got, []string{"offer gpu-1"}) {
		t.Fatalf("idle, it is told the image: %v", got)
	}

	// Told, it goes away to replace itself, and is done when it says it runs the image.
	told := idle
	told.Offered, told.Connected = true, false
	if got := plan(told, t0.Add(time.Minute)); len(got) != 0 {
		t.Fatalf("while it replaces itself: %v", got)
	}
	back := told
	back.Connected, back.Image = true, agentV2
	if got := plan(back, t0.Add(time.Minute)); !slices.Equal(got, []string{"release gpu-1"}) {
		t.Fatalf("back with the image, its instances are let go to be tested: %v", got)
	}
	// It still counts as moving until they are back in rotation: the next
	// server is not taken out while this one takes no sessions yet.
	testing := back
	testing.Released, testing.Since = true, t0.Add(time.Minute)
	next := behind("2", 0)
	both := func(a service.AgentOf, at time.Time) []string {
		return agentSteps(service.PlanAgents(agentV2, []service.AgentOf{a, next}, at))
	}
	if got := both(testing, t0.Add(2*time.Minute)); len(got) != 0 {
		t.Fatalf("while its instances are tested: %v", got)
	}
	serving := testing
	serving.InRotation = true
	if got := both(serving, t0.Add(2*time.Minute)); !slices.Equal(got, []string{"done gpu-1", "hold gpu-2"}) {
		t.Fatalf("back in rotation: %v", got)
	}
	// An instance that does not pass its test does not hold the others up for ever.
	if got := both(testing, t0.Add(16*time.Minute)); !slices.Equal(got, []string{"done gpu-1", "hold gpu-2"}) {
		t.Fatalf("fifteen minutes after it was let go: %v", got)
	}
}

// An agent that does not come back with the image in fifteen minutes is
// left as it is, its server put back to work, and the next goes; it is
// tried again an hour later.
func TestAnAgentThatDoesNotMoveIsLeftAndTriedAgainLater(t *testing.T) {
	stuck := behind("1", 0)
	stuck.Moving, stuck.Offered, stuck.Wanted, stuck.Since, stuck.MoveRevision, stuck.StatusRevision = true, true, agentV2, t0, 11, 11
	other := behind("2", 0)
	both := func(a service.AgentOf, at time.Time) []string {
		return agentSteps(service.PlanAgents(agentV2, []service.AgentOf{a, other}, at))
	}
	if got := both(stuck, t0.Add(14*time.Minute)); len(got) != 0 {
		t.Fatalf("within its time: %v", got)
	}
	if got := both(stuck, t0.Add(15*time.Minute)); !slices.Equal(got, []string{"give_up gpu-1", "hold gpu-2"}) {
		t.Fatalf("out of time: %v", got)
	}
	left := behind("1", 0)
	left.GaveUpAt = t0.Add(15 * time.Minute)
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{left}, t0.Add(74*time.Minute))); len(got) != 0 {
		t.Fatalf("within the hour after: %v", got)
	}
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{left}, t0.Add(75*time.Minute))); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("an hour after: %v", got)
	}
	// The image wanted changed while it moved: it is let go, to start over.
	changed := stuck
	changed.Wanted = "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.2-rc1"
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{changed}, t0)); !slices.Equal(got, []string{"done gpu-1"}) {
		t.Fatalf("the wanted image changed: %v", got)
	}
}

// A server held for its agent's move that does not empty in fifteen
// minutes is put back to work and tried again an hour later, as one whose
// agent did not come back is: its sessions may be long, or the count of them
// wrong (lfm-42n), and either way it must not stay out of rotation for good.
// The pass says why it gave up, so that what it waited on can be seen.
func TestAServerThatDoesNotEmptyIsPutBackAndTriedAgainLater(t *testing.T) {
	busy := behind("1", 2)
	busy.Moving, busy.Wanted, busy.Since, busy.MoveRevision, busy.StatusRevision = true, agentV2, t0, 11, 11
	if got := service.PlanAgents(agentV2, []service.AgentOf{busy}, t0.Add(14*time.Minute)); len(got) != 0 {
		t.Fatalf("within its time: %v", got)
	}
	for _, c := range []struct {
		name string
		was  func(service.AgentOf) service.AgentOf
		why  string
	}{
		{"still busy", func(a service.AgentOf) service.AgentOf { return a }, "2 sessions"},
		{"its relay has not reported it since the hold", func(a service.AgentOf) service.AgentOf {
			a.Sessions, a.StatusRevision = 0, 10
			return a
		}, "revision 11"},
		{"not connected", func(a service.AgentOf) service.AgentOf {
			a.Connected, a.Sessions = false, 0
			return a
		}, "not connected"},
	} {
		got := service.PlanAgents(agentV2, []service.AgentOf{c.was(busy)}, t0.Add(15*time.Minute))
		if steps := agentSteps(got); !slices.Equal(steps, []string{"give_up gpu-1"}) || !strings.Contains(got[0].Why, c.why) {
			t.Errorf("%s: got %v, %+v; want it given up, saying %q", c.name, steps, got, c.why)
		}
	}
	// One that empties at the last moment is told its image, not given up.
	emptied := busy
	emptied.Sessions = 0
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{emptied}, t0.Add(15*time.Minute))); !slices.Equal(got, []string{"offer gpu-1"}) {
		t.Errorf("empty at fifteen minutes: %v", got)
	}
	// One whose agent was told and did not come back says so.
	offered := busy
	offered.Offered, offered.Sessions = true, 0
	if got := service.PlanAgents(agentV2, []service.AgentOf{offered}, t0.Add(15*time.Minute)); len(got) != 1 ||
		!strings.Contains(got[0].Why, "not come back") {
		t.Errorf("an agent that did not come back: %+v", got)
	}
}

// A server that runs a persistent deployment may be serving live streams,
// which last hours: it is waited for up to twelve, livepeer/node's own
// default drain, and said once to be slow at fifteen minutes, when one of
// requests alone would be given up.
func TestAServerWithLongSessionsIsWaitedForLongerAndSaidOnceToBeSlow(t *testing.T) {
	live := behind("1", 2)
	live.Moving, live.Wanted, live.Since, live.MoveRevision, live.StatusRevision, live.Persistent = true, agentV2, t0, 11, 11, true
	got := service.PlanAgents(agentV2, []service.AgentOf{live}, t0.Add(15*time.Minute))
	if steps := agentSteps(got); !slices.Equal(steps, []string{"slow gpu-1"}) || !strings.Contains(got[0].Why, "2 sessions") {
		t.Fatalf("at fifteen minutes: %v, %+v; want it said to be slow, with its 2 sessions", steps, got)
	}
	// Still moving: no other server is held while it drains.
	if got := agentSteps(service.PlanAgents(agentV2, []service.AgentOf{live, behind("2", 0)}, t0.Add(15*time.Minute))); !slices.Equal(got, []string{"slow gpu-1"}) {
		t.Errorf("another server while it drains: %v", got)
	}
	live.Warned = true
	if got := service.PlanAgents(agentV2, []service.AgentOf{live}, t0.Add(12*time.Hour-time.Minute)); len(got) != 0 {
		t.Errorf("said once, within twelve hours: %v", got)
	}
	got = service.PlanAgents(agentV2, []service.AgentOf{live}, t0.Add(12*time.Hour))
	if steps := agentSteps(got); !slices.Equal(steps, []string{"give_up gpu-1"}) || !strings.Contains(got[0].Why, "2 sessions") {
		t.Errorf("at twelve hours: %v, %+v; want it given up, saying its 2 sessions", steps, got)
	}
}

// agentImageIn is the image gpu-1's signed desired state names for its agent.
func agentImageIn(t *testing.T, c *service.Control) string {
	t.Helper()
	view, err := c.RelayView(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file, err := desired.Parse([]byte(view.Servers[0].DesiredState.Compose))
	if err != nil {
		t.Fatal(err)
	}
	return file.AgentImage
}

func TestFleetControlMovesAnAgentOnceItsServerIsIdleAndPutsTheServerBack(t *testing.T) {
	c, s := control(t)
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	ctx := context.Background()
	_ = c.PutDeployment(ctx, echoDeployment("v1"))
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"echo"})
	_, _ = c.HoldInstance(ctx, "gpu-1", "echo", types.InRotation, "")
	_, _ = c.ReleaseInstance(ctx, "gpu-1", "echo")
	report := func(image string, sessions int) {
		revision, _ := s.Revision(ctx)
		_, _ = c.RecordStatus(ctx, "relay-1", revision, []types.ServerStatus{{ServerID: "gpu-1", Sessions: sessions,
			Instances: map[string]int{"echo": sessions}, AgentImage: image}})
	}
	pass := func() []string {
		t.Helper()
		moved, err := c.RunAgentMoves(ctx, agentV2)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range moved {
			out = append(out, m.Action+" "+m.ServerID)
		}
		return out
	}
	state := func() string {
		t.Helper()
		agents, err := c.Agents(ctx, agentV2)
		if err != nil || len(agents) != 1 {
			t.Fatalf("the agents: %+v, %v", agents, err)
		}
		return agents[0].State
	}
	instance := func() types.Instance {
		server, _ := c.Server(ctx, "gpu-1")
		return server.Instances[0]
	}

	report(agentV1, 1)
	if got := state(); got != types.AgentBehind {
		t.Fatalf("before: %s", got)
	}
	if got := pass(); !slices.Equal(got, []string{"hold gpu-1"}) {
		t.Fatalf("its server stops taking sessions first: %v", got)
	}
	if in := instance(); in.Rotation != types.OutOfIt || !in.Hold || state() != types.AgentDraining || agentImageIn(t, c) != "" {
		t.Fatalf("out of rotation, draining, and not told yet: %+v, %s, %q", in, state(), agentImageIn(t, c))
	}
	report(agentV1, 1)
	if got := pass(); len(got) != 0 {
		t.Fatalf("a session is still running: %v", got)
	}
	report(agentV1, 0)
	if got := pass(); !slices.Equal(got, []string{"offer gpu-1"}) {
		t.Fatalf("idle, its agent is told: %v", got)
	}
	if state() != types.AgentUpgrading || agentImageIn(t, c) != agentV2 {
		t.Fatalf("upgrading, with the image in its signed state: %s, %q", state(), agentImageIn(t, c))
	}

	now = now.Add(time.Minute)
	report(agentV2, 0)
	if got := pass(); !slices.Equal(got, []string{"release gpu-1"}) {
		t.Fatalf("back with the image: %v", got)
	}
	if in := instance(); in.Rotation != types.Probation || in.Hold || state() != types.AgentCurrent || agentImageIn(t, c) != "" {
		t.Fatalf("on probation, released, current, and its state names no image: %+v, %s, %q", in, state(), agentImageIn(t, c))
	}
	if got := pass(); len(got) != 0 {
		t.Fatalf("until its test puts it back: %v", got)
	}
	_ = c.RecordTestResults(ctx, []types.TestResult{{ID: "00000000000000000000000000000001", ServerID: "gpu-1",
		DeploymentID: "echo", At: time.Now(), OK: true}})
	if got := pass(); !slices.Equal(got, []string{"done gpu-1"}) || instance().Rotation != types.InRotation {
		t.Fatalf("its test passed: %v, %+v", got, instance())
	}
	if got := pass(); len(got) != 0 {
		t.Fatalf("nothing more to do: %v", got)
	}
}

// Fleet control knows a server's sessions may be long from its deployments:
// one running a persistent deployment, held for its agent's move, is said
// once to be slow at fifteen minutes and put back at twelve hours; and its
// next hold, an hour on, is said to be slow again.
func TestFleetControlWaitsLongerForAServerThatRunsALiveDeployment(t *testing.T) {
	c, s := control(t)
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	ctx := context.Background()
	live := echoDeployment("v1")
	live.Mode, live.PriceUnit = types.Persistent, types.PerHour
	if err := c.PutDeployment(ctx, live); err != nil {
		t.Fatal(err)
	}
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"echo"})
	_, _ = c.HoldInstance(ctx, "gpu-1", "echo", types.InRotation, "")
	_, _ = c.ReleaseInstance(ctx, "gpu-1", "echo")
	report := func() {
		revision, _ := s.Revision(ctx)
		_, _ = c.RecordStatus(ctx, "relay-1", revision, []types.ServerStatus{{ServerID: "gpu-1", Sessions: 1,
			Instances: map[string]int{"echo": 1}, AgentImage: agentV1}})
	}
	pass := func() []string {
		t.Helper()
		moved, err := c.RunAgentMoves(ctx, agentV2)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range moved {
			out = append(out, m.Action+" "+m.ServerID)
		}
		return out
	}
	at := func(d time.Duration, want ...string) {
		t.Helper()
		now = now.Add(d)
		report()
		if got := pass(); !slices.Equal(got, want) {
			t.Fatalf("%v on: %v, want %v", d, got, want)
		}
	}

	at(0, "hold gpu-1")
	at(15*time.Minute, "slow gpu-1")
	at(time.Minute)
	at(12*time.Hour-16*time.Minute, "give_up gpu-1")
	if server, _ := c.Server(ctx, "gpu-1"); server.Instances[0].Hold || server.Instances[0].Rotation != types.Probation {
		t.Fatalf("given up, its instance is back: %+v", server.Instances[0])
	}
	at(time.Hour, "hold gpu-1")
	at(15*time.Minute, "slow gpu-1")
}

// What the operator holds stays where they put it: a server with a held
// instance is not moved, and a hold placed while its agent moves is kept.
func TestAnOperatorsHoldOutlastsAnAgentsMove(t *testing.T) {
	c, s := control(t)
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	ctx := context.Background()
	_ = c.PutDeployment(ctx, echoDeployment("v1"))
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"echo"})
	report := func(image string) {
		revision, _ := s.Revision(ctx)
		_, _ = c.RecordStatus(ctx, "relay-1", revision, []types.ServerStatus{{ServerID: "gpu-1", Instances: map[string]int{}, AgentImage: image}})
	}
	_, _ = c.HoldInstance(ctx, "gpu-1", "echo", types.InRotation, "the operator's own")
	report(agentV1)
	if moved, _ := c.RunAgentMoves(ctx, agentV2); len(moved) != 0 {
		t.Fatalf("a server with an instance the operator holds was moved: %+v", moved)
	}
	server, _ := c.Server(ctx, "gpu-1")
	if in := server.Instances[0]; in.Rotation != types.InRotation || !in.Hold || in.Reason != "the operator's own" {
		t.Fatalf("the operator's hold: %+v", in)
	}
}

// Every server's signed state names the node's public address, when fleet
// control is told it: an agent that cannot reach it carries its apps there.
func TestEveryServersStateNamesTheNodesAddress(t *testing.T) {
	c, _ := control(t)
	_, c.Key, _ = ed25519.GenerateKey(rand.Reader)
	ctx := context.Background()
	_ = c.PutDeployment(ctx, echoDeployment("v1"))
	_, _, _ = c.AddServer(ctx, "gpu-1", "operator", []string{"echo"})
	names := func() string {
		t.Helper()
		view, err := c.RelayView(ctx)
		if err != nil {
			t.Fatal(err)
		}
		file, err := desired.Parse([]byte(view.Servers[0].DesiredState.Compose))
		if err != nil {
			t.Fatal(err)
		}
		return file.NodeAddress
	}
	if got := names(); got != "" {
		t.Fatalf("told no address, it names none: %q", got)
	}
	c.NodeAddress = "node.example.com:443"
	if got := names(); got != "node.example.com:443" {
		t.Fatalf("got %q", got)
	}
}
