package service_test

import (
	"errors"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

func outOfRotation(id, credential string) types.Server {
	s := gpu(id, credential)
	s.InRotation = []string{}
	return s
}

func TestOnlyInstancesInRotationCountOrTakeSessions(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Pick = func(n int) int { return 0 }
	f.Update(catalog(1, "0.002", gpu("gpu-1", "c1"), outOfRotation("gpu-2", "c2")))
	f.Connect("gpu-1", link("a"))
	f.Connect("gpu-2", link("b"))
	if got := f.Capacity("echo"); got != 2 {
		t.Fatalf("gpu-2 is connected but out of rotation: want 2, got %d", got)
	}
	for _, s := range []string{"s1", "s2"} {
		if server := bind(t, f, s); server != "gpu-1" {
			t.Fatalf("%s went to %s, which is out of rotation", s, server)
		}
	}
	if _, _, err := f.Bind("echo", "s3", "tok-s3"); !errors.Is(err, service.ErrFull) {
		t.Fatalf("gpu-1 is full and gpu-2 takes nothing: want ErrFull, got %v", err)
	}
}

func TestOnlyOutOfRotationIsNoServer(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", outOfRotation("gpu-1", "c1")))
	f.Connect("gpu-1", link("a"))
	if _, _, err := f.Bind("echo", "s1", "tok-s1"); !errors.Is(err, service.ErrNoServer) {
		t.Fatalf("want ErrNoServer, got %v", err)
	}
}

func TestAnInstanceLeavingRotationKeepsItsSessions(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", gpu("gpu-1", "c1")))
	f.Connect("gpu-1", link("a"))
	bind(t, f, "s1")
	f.Update(catalog(2, "0.002", outOfRotation("gpu-1", "c1")))
	expectSignal(t, f)
	if got := f.Capacity("echo"); got != 0 {
		t.Fatalf("out of rotation, it offers nothing: got %d", got)
	}
	if server := bind(t, f, "s1"); server != "gpu-1" {
		t.Fatalf("its session stays where it is: got %s", server)
	}
	if _, _, err := f.Bind("echo", "s2", "tok-s2"); !errors.Is(err, service.ErrNoServer) {
		t.Fatalf("a new session finds no server: got %v", err)
	}
}
