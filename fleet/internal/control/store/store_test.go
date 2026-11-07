package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

var (
	ctx   = context.Background()
	added = time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)
)

func open(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fleet.db")
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func chat(price string) types.Deployment {
	return types.Deployment{ID: "chat", Capability: "chat", Image: "ghcr.io/x/vllm@sha256:" + strings.Repeat("a", 64),
		Command: []string{"--model", "Qwen/Qwen2.5-7B-Instruct"}, Env: []types.EnvVar{{Name: "HF_HOME", Value: "/cache"}},
		Port: 8000, GPUs: "1", ShmSize: "8g", CachePath: "/cache",
		Mode: types.SingleShot, Capacity: 4, PriceUSD: price, PriceUnit: types.PerRequest}
}

func TestADeploymentIsStoredAndReplaced(t *testing.T) {
	s, _ := open(t)
	if err := s.PutDeployment(ctx, chat("0.002")); err != nil {
		t.Fatal(err)
	}
	if err := s.PutDeployment(ctx, chat("0.003")); err != nil {
		t.Fatal(err)
	}
	got, err := s.Deployment(ctx, "chat")
	if err != nil || !reflect.DeepEqual(got, chat("0.003")) {
		t.Fatalf("got %+v, %v", got, err)
	}
	all, _ := s.Deployments(ctx)
	if len(all) != 1 {
		t.Fatalf("want one deployment, got %d", len(all))
	}
	if _, err := s.Deployment(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestAServerIsAddedWithItsAssignmentsAndKnownByItsCredential(t *testing.T) {
	s, _ := open(t)
	_ = s.PutDeployment(ctx, chat("0.002"))
	if err := s.AddServer(ctx, "gpu-1", "operator", []string{"chat"}, "hash-1", added); err != nil {
		t.Fatal(err)
	}
	got, err := s.Server(ctx, "gpu-1")
	if err != nil || len(got.Instances) != 1 || got.Instances[0].Rotation != types.Probation || len(got.Deployments) != 1 || !got.CreatedAt.Equal(added) {
		t.Fatalf("got %+v, %v; a new server's instances start on probation", got, err)
	}
	if id, err := s.ServerByCredential(ctx, "hash-1"); err != nil || id != "gpu-1" {
		t.Fatalf("got %q, %v", id, err)
	}
	if err := s.AddServer(ctx, "gpu-1", "operator", nil, "hash-2", added); !errors.Is(err, store.ErrExists) {
		t.Fatalf("a second gpu-1: want ErrExists, got %v", err)
	}
	if err := s.AddServer(ctx, "gpu-2", "operator", []string{"nope"}, "hash-3", added); !errors.Is(err, store.ErrUnknownDeployment) {
		t.Fatalf("an unknown deployment: want ErrUnknownDeployment, got %v", err)
	}
	if _, err := s.Server(ctx, "gpu-2"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a refused server must not be half added: %v", err)
	}
}

func TestAReplacedCredentialStopsWorking(t *testing.T) {
	s, _ := open(t)
	_ = s.AddServer(ctx, "gpu-1", "operator", []string{}, "old", added)
	if err := s.ReplaceCredential(ctx, "gpu-1", "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ServerByCredential(ctx, "old"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the old credential still works: %v", err)
	}
	if id, _ := s.ServerByCredential(ctx, "new"); id != "gpu-1" {
		t.Fatal("the new credential does not work")
	}
}

func TestAssignmentsAreReplacedAndHoldTheirDeployments(t *testing.T) {
	s, _ := open(t)
	_ = s.PutDeployment(ctx, chat("0.002"))
	live := chat("1")
	live.ID = "live"
	_ = s.PutDeployment(ctx, live)
	_ = s.AddServer(ctx, "gpu-1", "operator", []string{"chat"}, "h", added)
	if err := s.AssignDeployments(ctx, "gpu-1", []string{"live", "chat"}, added); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Server(ctx, "gpu-1")
	if len(got.Deployments) != 2 || got.Deployments[0] != "chat" || got.Deployments[1] != "live" {
		t.Fatalf("want [chat live], got %v", got.Deployments)
	}
	if err := s.DeleteDeployment(ctx, "chat"); !errors.Is(err, store.ErrInUse) {
		t.Fatalf("an assigned deployment: want ErrInUse, got %v", err)
	}
	if err := s.RemoveServer(ctx, "gpu-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteDeployment(ctx, "chat"); err != nil {
		t.Fatalf("once unassigned, a deployment can go: %v", err)
	}
	if err := s.RemoveServer(ctx, "gpu-1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

// Relays ask whether anything changed by the revision.
func TestEveryChangeRaisesTheRevision(t *testing.T) {
	s, _ := open(t)
	last, _ := s.Revision(ctx)
	changes := []func() error{
		func() error { return s.PutDeployment(ctx, chat("0.002")) },
		func() error { return s.AddServer(ctx, "gpu-1", "operator", []string{"chat"}, "h", added) },
		func() error { return s.AssignDeployments(ctx, "gpu-1", []string{}, added) },
		func() error { return s.RemoveInstance(ctx, "gpu-1", "chat") },
		func() error { return s.ReplaceCredential(ctx, "gpu-1", "h2") },
		func() error { return s.RemoveServer(ctx, "gpu-1") },
		func() error { return s.DeleteDeployment(ctx, "chat") },
	}
	for i, change := range changes {
		if err := change(); err != nil {
			t.Fatalf("change %d: %v", i, err)
		}
		now, _ := s.Revision(ctx)
		if now <= last {
			t.Fatalf("change %d left the revision at %d", i, now)
		}
		last = now
	}
	if err := s.AddServer(ctx, "gpu-9", "operator", []string{"nope"}, "h9", added); err == nil {
		t.Fatal("expected a refusal")
	}
	if now, _ := s.Revision(ctx); now != last {
		t.Fatal("a refused change raised the revision")
	}
}

func TestTheDatabaseOpensAgainWithWhatItHeld(t *testing.T) {
	s, path := open(t)
	_ = s.PutDeployment(ctx, chat("0.002"))
	s.Close()
	again, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if _, err := again.Deployment(ctx, "chat"); err != nil {
		t.Fatalf("reopened: %v", err)
	}
}

// A relay reads everything it serves, and the revision it is as of, at once.
func TestARelaysViewIsOneConsistentRead(t *testing.T) {
	s, _ := open(t)
	_ = s.PutDeployment(ctx, chat("0.002"))
	_ = s.AddServer(ctx, "gpu-2", "operator", []string{"chat"}, "hash-2", added)
	_ = s.AddServer(ctx, "gpu-1", "operator", []string{}, "hash-1", added)
	view, err := s.RelayView(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rev, _ := s.Revision(ctx)
	if view.Revision != rev || len(view.Deployments) != 1 || len(view.Servers) != 2 {
		t.Fatalf("got %+v at revision %d", view, rev)
	}
	if v := view.Servers[0]; v.ID != "gpu-1" || v.CredentialSHA256 != "hash-1" || len(v.Deployments) != 0 {
		t.Fatalf("first server: %+v", v)
	}
	if v := view.Servers[1]; v.ID != "gpu-2" || v.CredentialSHA256 != "hash-2" || len(v.Deployments) != 1 {
		t.Fatalf("second server: %+v", v)
	}
}

func TestTheSigningKeyIsCreatedOnceAndReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "signing.key")
	first, err := store.LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("the key file is private: %v", info.Mode())
	}
	second, err := store.LoadOrCreateKey(path)
	if err != nil || !first.Equal(second) {
		t.Fatalf("the same key comes back: %v", err)
	}
	_ = os.WriteFile(path, []byte("not a key\n"), 0o600)
	if _, err := store.LoadOrCreateKey(path); err == nil || !strings.Contains(err.Error(), "does not hold a signing key") {
		t.Fatalf("a file holding something else is refused: %v", err)
	}
}
