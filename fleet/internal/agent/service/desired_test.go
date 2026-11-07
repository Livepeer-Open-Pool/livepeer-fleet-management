package service_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/agent/service"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// memory keeps the last state in memory.
type memory struct {
	state desired.Signed
	saved bool
}

func (m *memory) Save(s desired.Signed) error         { m.state, m.saved = s, true; return nil }
func (m *memory) Load() (desired.Signed, bool, error) { return m.state, m.saved, nil }

const echoImage = "ghcr.io/example/echo@sha256:" + "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

func stateFor(t *testing.T, key ed25519.PrivateKey, server string, at time.Time, deployments ...string) desired.Signed {
	t.Helper()
	var spec desired.Spec
	for _, d := range deployments {
		spec.Apps = append(spec.Apps, desired.App{Deployment: d, CacheID: d, Image: echoImage, Port: 9000, NoGPU: true})
	}
	file, err := desired.Generate(spec)
	if err != nil {
		t.Fatal(err)
	}
	return desired.Sign(key, server, at, file)
}

func TestTheAgentRunsOnlyAStateSignedForItThatIsNewerThanItsOwn(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	kept := &memory{}
	k := &service.Keeper{Key: public, ServerID: "gpu-1", Store: kept, Log: quiet()}
	t0 := time.Unix(1_800_000_000, 0)

	first := stateFor(t, key, "gpu-1", t0, "echo")
	if err := k.Accept(first); err != nil {
		t.Fatal(err)
	}
	if current, file, ok := k.Current(); !ok || current != first || file.Routes()["echo"].Port != 9000 || kept.state != first {
		t.Fatalf("it runs the state and keeps it: %+v, %v", current, ok)
	}

	for name, c := range map[string]struct {
		state desired.Signed
		want  error
		says  string
	}{
		"another server's": {stateFor(t, key, "gpu-2", t0.Add(time.Minute), "echo"), service.ErrRefused, "for gpu-2, not gpu-1"},
		"another key's":    {stateFor(t, otherKey, "gpu-1", t0.Add(time.Minute), "echo"), service.ErrRefused, "not signed by the operator's key"},
		"an older state":   {stateFor(t, key, "gpu-1", t0.Add(-time.Minute)), service.ErrOlder, "older than the one it runs"},
	} {
		t.Run(name, func(t *testing.T) {
			err := k.Accept(c.state)
			if !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("want %v saying %q, got %v", c.want, c.says, err)
			}
			if current, _, _ := k.Current(); current != first {
				t.Fatal("a refused state replaced the one it runs")
			}
		})
	}

	second := stateFor(t, key, "gpu-1", t0.Add(time.Minute), "echo", "live")
	if err := k.Accept(second); err != nil {
		t.Fatal(err)
	}
	if _, file, _ := k.Current(); len(file.Routes()) != 2 {
		t.Fatalf("a newer state replaces it: %v", file.Routes())
	}
}

func TestAnAgentThatRestartsRunsTheStateItKept(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	kept := &memory{}
	_ = (&service.Keeper{Key: public, ServerID: "gpu-1", Store: kept, Log: quiet()}).Accept(stateFor(t, key, "gpu-1", time.Unix(1_800_000_000, 0), "echo"))

	restarted := &service.Keeper{Key: public, ServerID: "gpu-1", Store: kept, Log: quiet()}
	if err := restarted.Load(); err != nil {
		t.Fatal(err)
	}
	if _, file, ok := restarted.Current(); !ok || len(file.Routes()) != 1 {
		t.Fatalf("it runs what it kept: %v", ok)
	}

	other, _, _ := ed25519.GenerateKey(rand.Reader)
	reinstalled := &service.Keeper{Key: other, ServerID: "gpu-1", Store: kept, Log: quiet()}
	if err := reinstalled.Load(); !errors.Is(err, service.ErrRefused) {
		t.Fatalf("a kept state the key no longer verifies is not run: %v", err)
	}
	if _, _, ok := reinstalled.Current(); ok {
		t.Fatal("it runs nothing until fleet control sends a state")
	}
}

func TestEachStateTheAgentRunsIsHandedOnToBeApplied(t *testing.T) {
	public, key, _ := ed25519.GenerateKey(rand.Reader)
	var handed []string
	kept := &memory{}
	k := &service.Keeper{Key: public, ServerID: "gpu-1", Store: kept, Log: quiet(),
		OnChange: func(s desired.Signed, f *desired.File) { handed = append(handed, s.Generation) }}
	first := stateFor(t, key, "gpu-1", time.Unix(1_800_000_000, 0), "echo")
	_ = k.Accept(first)
	_ = k.Accept(stateFor(t, key, "gpu-1", time.Unix(1_800_000_060, 0), "echo")) // the same file, signed again
	if len(handed) != 1 || handed[0] != first.Generation {
		t.Fatalf("each new file once: %v", handed)
	}
	restarted := &service.Keeper{Key: public, ServerID: "gpu-1", Store: kept, Log: quiet(),
		OnChange: func(s desired.Signed, f *desired.File) { handed = append(handed, "loaded "+s.Generation) }}
	_ = restarted.Load()
	if len(handed) != 2 || handed[1] != "loaded "+first.Generation {
		t.Fatalf("and the kept one after a restart: %v", handed)
	}
}
