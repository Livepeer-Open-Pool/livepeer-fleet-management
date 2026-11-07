package service_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// link stands in for a server's tunnel.
type link string

func (l link) Open(context.Context) (net.Conn, error) { return nil, errors.New("not a real tunnel") }

func fleet(perServer int, servers ...string) *service.Fleet {
	deployments := []types.Deployment{{ID: "echo", Capacity: perServer}, {ID: "other", Capacity: 1}}
	var known []types.Server
	for _, id := range servers {
		known = append(known, types.Server{ID: id, Deployments: []string{"echo"}, InRotation: []string{"echo"}})
	}
	f := service.NewFleet(deployments, known)
	f.Pick = func(n int) int { return n - 1 } // ties go to the last candidate
	return f
}

func TestCapacityComesFromConnectedServers(t *testing.T) {
	f := fleet(2, "gpu-1", "gpu-2")
	if got := f.Capacity("echo"); got != 0 {
		t.Fatalf("no server connected: want 0, got %d", got)
	}
	f.Connect("gpu-1", link("a"))
	f.Connect("gpu-2", link("b"))
	if got := f.Capacity("echo"); got != 4 {
		t.Fatalf("two servers of 2: want 4, got %d", got)
	}
	if got := f.Capacity("other"); got != 0 {
		t.Fatalf("no server serves other: want 0, got %d", got)
	}
}

func TestASessionGoesToTheServerWithFewestSessionsAndStaysThere(t *testing.T) {
	f := fleet(2, "gpu-1", "gpu-2")
	f.Connect("gpu-1", link("a"))
	f.Connect("gpu-2", link("b"))
	first := bind(t, f, "s1") // a tie: the last candidate
	second := bind(t, f, "s2")
	if first == second {
		t.Fatalf("both sessions went to %s; the second should go to the emptier server", first)
	}
	if again := bind(t, f, "s1"); again != first {
		t.Fatalf("s1 moved from %s to %s", first, again)
	}
}

func TestAFullDeploymentTakesNoMoreSessionsUntilOneIsReleased(t *testing.T) {
	f := fleet(1, "gpu-1")
	f.Connect("gpu-1", link("a"))
	bind(t, f, "s1")
	if _, _, err := f.Bind("echo", "s2", "tok-s2"); !errors.Is(err, service.ErrFull) {
		t.Fatalf("want ErrFull, got %v", err)
	}
	f.Release("s1")
	bind(t, f, "s2")
}

func TestNoConnectedServerIsItsOwnError(t *testing.T) {
	f := fleet(1, "gpu-1")
	if _, _, err := f.Bind("echo", "s1", "tok-s1"); !errors.Is(err, service.ErrNoServer) {
		t.Fatalf("want ErrNoServer, got %v", err)
	}
}

func TestADisconnectedServerTakesItsSessionsAndCapacityWithIt(t *testing.T) {
	f := fleet(1, "gpu-1", "gpu-2")
	disconnect := f.Connect("gpu-1", link("a"))
	f.Connect("gpu-2", link("b"))
	f.Pick = func(int) int { return 0 }
	if got := bind(t, f, "s1"); got != "gpu-1" {
		t.Fatalf("want gpu-1, got %s", got)
	}
	disconnect()
	if got := f.Capacity("echo"); got != 1 {
		t.Fatalf("want 1 left, got %d", got)
	}
	if got := bind(t, f, "s1"); got != "gpu-2" {
		t.Fatalf("a session whose server left binds afresh; want gpu-2, got %s", got)
	}
}

func TestAReconnectReplacesTheOldTunnel(t *testing.T) {
	f := fleet(1, "gpu-1")
	stale := f.Connect("gpu-1", link("old"))
	f.Connect("gpu-1", link("new"))
	stale() // the old tunnel's end must not disconnect the new one
	if got := f.Capacity("echo"); got != 1 {
		t.Fatalf("want the reconnected server's capacity, got %d", got)
	}
	_, l, err := f.Bind("echo", "s1", "tok-s1")
	if err != nil || l != link("new") {
		t.Fatalf("want the new tunnel, got %v, %v", l, err)
	}
}

func TestConnectingAndDisconnectingAreSignalled(t *testing.T) {
	f := fleet(1, "gpu-1")
	disconnect := f.Connect("gpu-1", link("a"))
	expectSignal(t, f)
	bind(t, f, "s1")
	select {
	case <-f.Changed():
		t.Fatal("binding a session does not change what is registered")
	default:
	}
	disconnect()
	expectSignal(t, f)
}

func expectSignal(t *testing.T, f *service.Fleet) {
	t.Helper()
	select {
	case <-f.Changed():
	default:
		t.Fatal("want a change signalled")
	}
}

func bind(t *testing.T, f *service.Fleet, session string) string {
	t.Helper()
	server, _, err := f.Bind("echo", session, "tok-"+session)
	if err != nil {
		t.Fatal(err)
	}
	return server
}

// drops records what a fleet reports dropping.
type drops struct {
	mu  sync.Mutex
	got []string
}

func (d *drops) record(deployment, session, token string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.got = append(d.got, deployment+" "+session+" "+token)
}

func (d *drops) all() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	got := slices.Clone(d.got)
	slices.Sort(got)
	return got
}

func TestTheSessionsOfAServerThatLeavesAreDropped(t *testing.T) {
	f := fleet(2, "gpu-1")
	d := &drops{}
	f.OnDrop = d.record
	disconnect := f.Connect("gpu-1", link("a"))
	bind(t, f, "s1")
	bind(t, f, "s2")
	disconnect()
	if got := d.all(); !slices.Equal(got, []string{"echo s1 tok-s1", "echo s2 tok-s2"}) {
		t.Fatalf("got %v", got)
	}
}

func TestTheSessionsOfAReplacedTunnelAreDropped(t *testing.T) {
	f := fleet(1, "gpu-1")
	d := &drops{}
	f.OnDrop = d.record
	f.Connect("gpu-1", link("old"))
	bind(t, f, "s1")
	f.Connect("gpu-1", link("new"))
	if got := d.all(); !slices.Equal(got, []string{"echo s1 tok-s1"}) {
		t.Fatalf("got %v", got)
	}
}

func TestASessionNoServerCanTakeIsDroppedOnce(t *testing.T) {
	f := fleet(1, "gpu-1")
	d := &drops{}
	f.OnDrop = d.record
	_, _, _ = f.Bind("echo", "s1", "tok-s1") // reserved, with no server connected
	_, _, _ = f.Bind("echo", "s1", "tok-s1") // its first request
	if got := d.all(); !slices.Equal(got, []string{"echo s1 tok-s1"}) {
		t.Fatalf("want one drop, got %v", got)
	}
	f.Connect("gpu-1", link("a"))
	bind(t, f, "s2")
	_, _, _ = f.Bind("echo", "s3", "tok-s3") // full
	if got := d.all(); !slices.Equal(got, []string{"echo s1 tok-s1", "echo s3 tok-s3"}) {
		t.Fatalf("got %v", got)
	}
}

func TestAnInstanceTakesTheCapacityFleetControlCapsItAt(t *testing.T) {
	f := service.NewFleet([]types.Deployment{{ID: "echo", Capacity: 4}}, []types.Server{
		{ID: "gpu-1", Deployments: []string{"echo"}, InRotation: []string{"echo"}, Capacities: map[string]int{"echo": 1}},
		{ID: "gpu-2", Deployments: []string{"echo"}, InRotation: []string{"echo"}, Capacities: map[string]int{"echo": 4}},
	})
	f.Pick = func(n int) int { return n - 1 }
	f.Connect("gpu-1", link("a"))
	if got := f.Capacity("echo"); got != 1 {
		t.Fatalf("gpu-1 capped at 1: want 1, got %d", got)
	}
	bind(t, f, "s1")
	if _, _, err := f.Bind("echo", "s2", "tok-s2"); !errors.Is(err, service.ErrFull) {
		t.Fatalf("a second session on an instance capped at 1: want ErrFull, got %v", err)
	}
	f.Connect("gpu-2", link("b"))
	if got := f.Capacity("echo"); got != 5 {
		t.Fatalf("with gpu-2's 4: want 5, got %d", got)
	}
	if server := bind(t, f, "s2"); server != "gpu-2" {
		t.Fatalf("s2 went to %s", server)
	}
}
