package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

const node = "node.example.com:443"

// nodePath stands for the server's way to the node: whether it reaches the
// node's address, and the listener that carries to the node otherwise. It
// records what is asked of it in the docker it is given, in order.
type nodePath struct {
	d       *docker
	reaches bool
	taken   bool // the node's port is not free to listen on
}

func (n *nodePath) Reaches(_ context.Context, address string) bool {
	n.d.calls = append(n.d.calls, "reach "+address)
	return n.reaches
}
func (n *nodePath) Carry(port int) error {
	if n.taken {
		return errors.New("listen tcp :443: bind: address already in use")
	}
	n.d.calls = append(n.d.calls, "carry "+itoa(port))
	return nil
}
func (n *nodePath) Stop() { n.d.calls = append(n.d.calls, "stop carrying") }

func itoa(n int) string {
	return string(rune('0'+n/100)) + string(rune('0'+n/10%10)) + string(rune('0'+n%10))
}

// withNode is a state that runs deployments and names the node's address.
func withNode(t *testing.T, key ed25519.PrivateKey, at int64, address string, deployments ...string) (desired.Signed, *desired.File) {
	t.Helper()
	spec := desired.Spec{NodeAddress: address}
	for _, d := range deployments {
		spec.Apps = append(spec.Apps, desired.App{Deployment: d, CacheID: d, Image: echoImage, Port: 9000, NoGPU: true})
	}
	data, err := desired.Generate(spec)
	if err != nil {
		t.Fatal(err)
	}
	file, err := desired.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return desired.Sign(key, "gpu-1", time.Unix(at, 0), data), file
}

// A live app makes its session's channels at the node's public address. On a
// server that cannot reach it, the agent answers for the node's name on each
// app's network, and carries what arrives through its tunnel: the app's
// connection to the node is the agent's fallback listener.
func TestAnAgentThatCannotReachTheNodeAnswersForItOnItsAppsNetworks(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	d := &docker{}
	a := &service.Applier{Docker: d, Container: "fleet-agent", Node: &nodePath{d: d}, Log: quiet()}
	a.Want(withNode(t, key, 1, node, "live"))
	if err := a.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"reach " + node, "carry 443", "up app-live", "join net-live fleet-agent as node.example.com"}
	if calls := d.took(); !slices.Equal(calls, want) {
		t.Fatalf("got %v, want %v", calls, want)
	}
}

// Where the server reaches the node, its apps go there themselves: media
// straight to the node, and nothing of it through a relay.
func TestAnAgentThatReachesTheNodeLeavesItsAppsToGoThere(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	d := &docker{}
	a := &service.Applier{Docker: d, Container: "fleet-agent", Node: &nodePath{d: d, reaches: true}, Log: quiet()}
	a.Want(withNode(t, key, 1, node, "live"))
	if err := a.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls := d.took(); !slices.Equal(calls, []string{"reach " + node, "up app-live", "join net-live fleet-agent"}) {
		t.Fatalf("got %v", calls)
	}
}

// Each state is a new look: a server whose network changed stops answering
// for the node, and joins its apps' networks again under its own name alone.
func TestTheNextStateLooksAgainWhetherTheNodeIsReached(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	d := &docker{}
	path := &nodePath{d: d}
	a := &service.Applier{Docker: d, Container: "fleet-agent", Node: path, Log: quiet()}
	ctx := context.Background()
	a.Want(withNode(t, key, 1, node, "live"))
	if err := a.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	d.took()

	path.reaches = true
	a.Want(withNode(t, key, 2, node, "live", "echo"))
	if err := a.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{"reach " + node, "stop carrying", "up app-echo,app-live", "join net-echo fleet-agent", "join net-live fleet-agent"}
	if calls := d.took(); !slices.Equal(sorted(calls[3:]), want[3:]) || !slices.Equal(calls[:3], want[:3]) {
		t.Fatalf("got %v, want %v", calls, want)
	}

	// A state that names no address: fleet control has none to give.
	a.Want(accepted(t, key, 3, "live"))
	if err := a.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if calls := d.took(); !slices.Equal(calls, []string{"leave net-echo fleet-agent", "up app-live", "join net-live fleet-agent"}) {
		t.Fatalf("with no address the agent asks nothing about the node: %v", calls)
	}
}

// An agent that cannot listen where the node's name will lead does not send
// its apps there: the state is tried again, as one Docker refused is.
func TestAnAgentThatCannotListenForTheNodeTriesTheStateAgain(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	d := &docker{}
	path := &nodePath{d: d, taken: true}
	a := &service.Applier{Docker: d, Container: "fleet-agent", Node: path, Log: quiet()}
	ctx := context.Background()
	a.Want(withNode(t, key, 1, node, "live"))
	if err := a.Apply(ctx); err == nil {
		t.Fatal("want the listener's refusal")
	}
	if calls := d.took(); !slices.Equal(calls, []string{"reach " + node}) {
		t.Fatalf("nothing is started that would be sent nowhere: %v", calls)
	}
	path.taken = false
	if err := a.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Route("live"); !ok {
		t.Fatal("applied the second time")
	}
}

func sorted(s []string) []string { out := slices.Clone(s); slices.Sort(out); return out }
