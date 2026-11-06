package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/store"
)

func TestNothingSavedIsAnEmptyCredential(t *testing.T) {
	got, err := store.NewCredential(t.TempDir()).Load()
	if err != nil || got != "" {
		t.Fatalf("want an empty credential and no error, got %q, %v", got, err)
	}
}

func TestASavedCredentialIsLoadedAndOnlyItsOwnerCanReadIt(t *testing.T) {
	dir := t.TempDir()
	if err := store.NewCredential(dir).Save("sec"); err != nil {
		t.Fatal(err)
	}
	got, err := store.NewCredential(dir).Load()
	if err != nil || got != "sec" {
		t.Fatalf("want sec, got %q, %v", got, err)
	}
	info, err := os.Stat(filepath.Join(dir, store.CredentialFile))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("the credential file has mode %o; want 600", mode)
	}
}

func TestSavingAnEmptyCredentialForgetsIt(t *testing.T) {
	dir := t.TempDir()
	c := store.NewCredential(dir)
	if err := c.Save("sec"); err != nil {
		t.Fatal(err)
	}
	if err := c.Save(""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, store.CredentialFile)); !os.IsNotExist(err) {
		t.Fatalf("want the file gone, got %v", err)
	}
	if err := c.Save(""); err != nil {
		t.Fatalf("forgetting twice is not an error: %v", err)
	}
}
