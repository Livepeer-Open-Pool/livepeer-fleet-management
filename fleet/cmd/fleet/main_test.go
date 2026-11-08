package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The operator's token comes from FLEET_TOKEN, or from a file: the one
// -token-file names, else fleet/token in the user's config folder. Never from
// a flag, where other users could read it.
func TestTheTokenComesFromTheEnvironmentOrAFile(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("HOME", t.TempDir())

	t.Setenv("FLEET_TOKEN", " from-the-environment\n")
	if got, err := readToken(""); err != nil || got != "from-the-environment" {
		t.Fatalf("FLEET_TOKEN: got %q, %v", got, err)
	}
	named := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(named, []byte("from-the-named-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readToken(named); err != nil || got != "from-the-named-file" {
		t.Fatalf("-token-file wins over FLEET_TOKEN: got %q, %v", got, err)
	}

	t.Setenv("FLEET_TOKEN", "")
	if _, err := readToken(""); err == nil || !strings.Contains(err.Error(), filepath.Join(config, "fleet", "token")) ||
		!strings.Contains(err.Error(), "FLEET_TOKEN") {
		t.Fatalf("no token anywhere: want an error naming where to put one, got %v", err)
	}
	if err := os.MkdirAll(filepath.Join(config, "fleet"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "fleet", "token"), []byte("from-the-config-folder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readToken(""); err != nil || got != "from-the-config-folder" {
		t.Fatalf("the config folder's token: got %q, %v", got, err)
	}
	if err := os.WriteFile(named, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readToken(named); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("an empty token file: %v", err)
	}
}
