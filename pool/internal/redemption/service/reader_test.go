package service_test

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"
)

// payments stands in for the node's database: the store's tests hold the
// real one to the same two answers.
type payments struct {
	migrations []types.Migration
	tickets    []types.Redemption
}

func (p *payments) Migrations(context.Context) ([]types.Migration, error) { return p.migrations, nil }

func (p *payments) Settled(_ context.Context, since time.Time) ([]types.Redemption, error) {
	var out []types.Redemption
	for _, r := range p.tickets {
		if !r.SettledAt.Before(since) {
			out = append(out, r)
		}
	}
	return out, nil
}

func at(sec int) time.Time { return time.Date(2026, 11, 7, 10, 0, sec, 0, time.UTC) }

func ticket(sig string, sec int) types.Redemption {
	return types.Redemption{Sig: sig, FaceValueWei: big.NewInt(1), SettledAt: at(sec)}
}

func tested() []types.Migration { return append([]types.Migration(nil), types.TestedMigrations...) }

func sigs(rs []types.Redemption) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Sig)
	}
	return strings.Join(out, " ")
}

func TestAcceptsOnlyTheMigrationsItWasTestedAgainst(t *testing.T) {
	if err := service.CheckMigrations(tested()); err != nil {
		t.Fatalf("the pinned node's migrations: %v", err)
	}
	newer := append(tested(), types.Migration{Version: 4, Filename: "004_more.sql", SHA256: strings.Repeat("0", 64)})
	changed := tested()
	changed[1].SHA256 = strings.Repeat("f", 64)
	for name, applied := range map[string][]types.Migration{"a newer one": newer, "a changed one": changed, "one missing": tested()[:2]} {
		if err := service.CheckMigrations(applied); !errors.Is(err, service.ErrUntestedMigrations) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestReturnsEachRedemptionOnce(t *testing.T) {
	p := &payments{migrations: tested(), tickets: []types.Redemption{ticket("0xa", 1), ticket("0xb", 2)}}
	r := service.NewReader(p)
	ctx := context.Background()
	if got, err := r.Poll(ctx); err != nil || sigs(got) != "0xa 0xb" {
		t.Fatalf("first poll: %q, %v", sigs(got), err)
	}
	if got, err := r.Poll(ctx); err != nil || len(got) != 0 {
		t.Fatalf("second poll: %q, %v", sigs(got), err)
	}
	p.tickets = append(p.tickets, ticket("0xc", 70))
	if got, err := r.Poll(ctx); err != nil || sigs(got) != "0xc" {
		t.Fatalf("third poll: %q, %v", sigs(got), err)
	}
}

func TestReturnsARedemptionTheNodeCommittedAfterALaterOne(t *testing.T) {
	// The node stamps a ticket settled before its transaction commits, so a
	// ticket stamped earlier can appear after one stamped later.
	p := &payments{migrations: tested(), tickets: []types.Redemption{ticket("0xlater", 5)}}
	r := service.NewReader(p)
	ctx := context.Background()
	if got, _ := r.Poll(ctx); sigs(got) != "0xlater" {
		t.Fatalf("first poll: %q", sigs(got))
	}
	p.tickets = append(p.tickets, ticket("0xearlier", 3))
	if got, err := r.Poll(ctx); err != nil || sigs(got) != "0xearlier" {
		t.Fatalf("second poll: %q, %v", sigs(got), err)
	}
}

func TestStopsWhenTheNodesMigrationsChange(t *testing.T) {
	p := &payments{migrations: tested(), tickets: []types.Redemption{ticket("0xa", 1)}}
	r := service.NewReader(p)
	if _, err := r.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.migrations = append(p.migrations, types.Migration{Version: 4, Filename: "004_more.sql", SHA256: strings.Repeat("0", 64)})
	p.tickets = append(p.tickets, ticket("0xb", 2))
	got, err := r.Poll(context.Background())
	if !errors.Is(err, service.ErrUntestedMigrations) || len(got) != 0 {
		t.Fatalf("got %q, %v", sigs(got), err)
	}
}
