package service_test

import (
	"testing"
)

// A server that holds its tunnel over TCP moves to QUIC only while no
// session is bound to it: a new tunnel in place of the old drops the old
// one's sessions, and a move must drop none (lfm-47y).
func TestAServerMovesToANewTunnelOnlyWhileNoSessionIsBoundToItsOld(t *testing.T) {
	f := fleet(2, "gpu-1")
	d := &drops{}
	f.OnDrop = d.record
	f.Connect("gpu-1", link("tcp"))
	bind(t, f, "s1")

	if !f.Busy("gpu-1") {
		t.Fatal("a server with a session bound: want busy")
	}
	if _, ok := f.Move("gpu-1", "", link("quic")); ok {
		t.Fatal("moved a server with a session bound")
	}
	if _, l, err := f.Bind("echo", "s1", "tok-s1"); err != nil || l != link("tcp") {
		t.Fatalf("the session after a refused move: %v, %v; want it still on the old tunnel", l, err)
	}

	f.Release("s1")
	if f.Busy("gpu-1") {
		t.Fatal("a server with no session bound: want it not busy")
	}
	if _, ok := f.Move("gpu-1", "", link("quic")); !ok {
		t.Fatal("a server with no session bound did not move")
	}
	if _, l, err := f.Bind("echo", "s2", "tok-s2"); err != nil || l != link("quic") {
		t.Fatalf("a session after the move: %v, %v; want the new tunnel", l, err)
	}
	if got := d.all(); len(got) != 0 {
		t.Fatalf("a move dropped %v", got)
	}
}

// A server with no tunnel moves as it would join.
func TestAServerWithNoTunnelMovesAsItJoins(t *testing.T) {
	f := fleet(1, "gpu-1")
	if f.Busy("gpu-1") {
		t.Fatal("a server with no tunnel: want it not busy")
	}
	if _, ok := f.Move("gpu-1", "", link("quic")); !ok {
		t.Fatal("did not take the tunnel")
	}
	if got := f.Capacity("echo"); got != 1 {
		t.Fatalf("want the server's capacity, got %d", got)
	}
}
