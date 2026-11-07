//go:build contract

package store_test

import (
	"context"
	"os"
	docker "os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/store"
)

// nodeImage is the pinned node's image, as dev/compose.yaml names it.
func nodeImage(t *testing.T) string {
	t.Helper()
	compose, err := os.ReadFile("../../../../dev/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	image := regexp.MustCompile(`image: (ghcr\.io/livepeer/node:sha-[0-9a-f]{40})`).FindSubmatch(compose)
	if image == nil {
		t.Fatal("dev/compose.yaml names no pinned node image")
	}
	return string(image[1])
}

// TestReadsADatabaseThePinnedNodeCreated has the pinned node create its
// payments database with its own migrations, as `livepeer orchestrator
// redemptions` does, then stores a settled ticket in it as the node does,
// and reads it back.
func TestReadsADatabaseThePinnedNodeCreated(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "payments.sqlite")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// Rootless Docker maps the container's root to this user; rootful
	// Docker runs it as this user directly.
	user := strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
	if info, err := docker.Command("docker", "info", "--format", "{{.SecurityOptions}}").Output(); err == nil && strings.Contains(string(info), "rootless") {
		user = "0:0"
	}
	out, err := docker.Command("docker", "run", "--rm", "--user", user, "-v", dir+":/data", nodeImage(t),
		"orchestrator", "redemptions", "--network", "offchain", "--config", "", "--data-dir", "/data",
		"--redeemer-db", "/data/payments.sqlite").CombinedOutput()
	if err != nil {
		t.Fatalf("the node could not create its database: %v\n%s", err, out)
	}

	win(t, path, 9, "250000000000000000", "2026-11-07T10:00:00.123456789Z")
	p, err := store.OpenPayments(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	applied, err := p.Migrations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := service.CheckMigrations(applied); err != nil {
		t.Fatalf("the pinned node's own migrations: %v", err)
	}
	read, err := service.NewReader(p).Poll(context.Background())
	if err != nil || len(read) != 1 {
		t.Fatalf("got %v, %v", read, err)
	}
	if r := read[0]; r.Sig != sigHex(9) || r.Sender != payer || r.TxHash != txOf(9) || r.FaceValueWei.String() != "250000000000000000" ||
		!r.SettledAt.Equal(time.Date(2026, 11, 7, 10, 0, 0, 123456789, time.UTC)) {
		t.Fatalf("got %+v", r)
	}
}
