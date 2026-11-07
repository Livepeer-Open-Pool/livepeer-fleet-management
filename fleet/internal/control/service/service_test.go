package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
)

func control(t *testing.T) (*service.Control, *store.Store) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "fleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c := service.New(s)
	c.Now = func() time.Time { return time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC) }
	return c, s
}

func hash(credential string) string {
	sum := sha256.Sum256([]byte(credential))
	return hex.EncodeToString(sum[:])
}

func TestANewServersCredentialIsShownOnceAndKnownByItsHash(t *testing.T) {
	c, s := control(t)
	server, credential, err := c.AddServer(context.Background(), "gpu-1", "operator", []string{})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(credential) || server.ID != "gpu-1" {
		t.Fatalf("got %+v and %q", server, credential)
	}
	if id, err := s.ServerByCredential(context.Background(), hash(credential)); err != nil || id != "gpu-1" {
		t.Fatalf("the store should know the credential by its hash: %q, %v", id, err)
	}
}

func TestANewCredentialEndsTheOldOne(t *testing.T) {
	c, s := control(t)
	_, old, _ := c.AddServer(context.Background(), "gpu-1", "operator", []string{})
	_, fresh, err := c.ReplaceCredential(context.Background(), "gpu-1")
	if err != nil || fresh == old {
		t.Fatalf("got %q, %v", fresh, err)
	}
	if _, err := s.ServerByCredential(context.Background(), hash(old)); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the old credential still works: %v", err)
	}
	if _, _, err := c.ReplaceCredential(context.Background(), "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestWaitingAnswersAtOnceWhenTheStateIsAlreadyPast(t *testing.T) {
	c, _ := control(t)
	_, _, _ = c.AddServer(context.Background(), "gpu-1", "operator", []string{})
	rev, err := c.Wait(context.Background(), 0)
	if err != nil || rev < 1 {
		t.Fatalf("got %d, %v", rev, err)
	}
}

func TestWaitingEndsWithTheNextChange(t *testing.T) {
	c, _ := control(t)
	now, _ := c.Wait(context.Background(), -1) // the current revision
	go func() {
		time.Sleep(50 * time.Millisecond)
		_, _, _ = c.AddServer(context.Background(), "gpu-1", "operator", []string{})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rev, err := c.Wait(ctx, now)
	if err != nil || rev <= now {
		t.Fatalf("want a revision past %d, got %d, %v", now, rev, err)
	}
}

func TestWaitingGivesUpWithItsContext(t *testing.T) {
	c, _ := control(t)
	now, _ := c.Wait(context.Background(), -1) // the current revision
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	rev, err := c.Wait(ctx, now)
	if !errors.Is(err, context.DeadlineExceeded) || rev != now {
		t.Fatalf("want the same revision and the context's error, got %d, %v", rev, err)
	}
}
