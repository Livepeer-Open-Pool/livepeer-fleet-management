package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func TestABanWaitsToBeAppliedAndHoldsBackTheMembersServers(t *testing.T) {
	ctx := context.Background()
	s, m := withMember(t)
	if waiting, _ := s.ServersRegistering(ctx); len(waiting) != 2 {
		t.Fatalf("before the ban: %d waiting", len(waiting))
	}

	banned, err := s.SetStanding(ctx, m.ID, types.Banned, "Returned garbage.", noon.Add(time.Hour), nil)
	if err != nil || banned.Status != types.Banned || banned.Reason != "Returned garbage." || banned.StandingApplied {
		t.Fatalf("%+v, %v", banned, err)
	}
	if _, err := s.SetStanding(ctx, m.ID, types.Banned, "Again.", noon, nil); !is[types.Conflict](err) {
		t.Fatalf("banned twice: %v", err)
	}
	if todo, err := s.StandingsToApply(ctx); err != nil || len(todo) != 1 || todo[0].ID != m.ID {
		t.Fatalf("to apply: %+v, %v", todo, err)
	}
	// A banned member's servers are not registered while the ban stands.
	if waiting, _ := s.ServersRegistering(ctx); len(waiting) != 0 {
		t.Fatalf("while banned: %+v", waiting)
	}
	if err := s.StandingApplied(ctx, m.ID, types.Banned); err != nil {
		t.Fatal(err)
	}
	if todo, _ := s.StandingsToApply(ctx); len(todo) != 0 {
		t.Fatalf("applied, still to apply: %+v", todo)
	}

	unbanned, err := s.SetStanding(ctx, m.ID, types.Active, "", noon.Add(2*time.Hour), nil)
	if err != nil || unbanned.Status != types.Active || unbanned.Reason != "" || unbanned.StandingApplied {
		t.Fatalf("%+v, %v", unbanned, err)
	}
	// Applying the ban, finished late, does not mark the unban applied.
	if err := s.StandingApplied(ctx, m.ID, types.Banned); err != nil {
		t.Fatal(err)
	}
	if todo, _ := s.StandingsToApply(ctx); len(todo) != 1 {
		t.Fatalf("the unban was marked applied: %+v", todo)
	}
	if waiting, _ := s.ServersRegistering(ctx); len(waiting) != 2 {
		t.Fatalf("after the unban: %d waiting", len(waiting))
	}
	if _, err := s.SetStanding(ctx, m.ID, types.Active, "", noon, nil); !is[types.Conflict](err) {
		t.Fatalf("unbanned while active: %v", err)
	}
	if _, err := s.SetStanding(ctx, "000000000000", types.Banned, "Why.", noon, nil); !is[types.NotFound](err) {
		t.Fatalf("an unknown member: %v", err)
	}
	if all, err := s.Members(ctx); err != nil || len(all) != 1 || all[0].ID != m.ID || len(all[0].Servers) != 2 {
		t.Fatalf("members: %+v, %v", all, err)
	}
}

func TestABanCommitsOnlyWithWhatItAlsoWrites(t *testing.T) {
	ctx := context.Background()
	s, m := withMember(t)
	failed := errors.New("the audit log refused it")
	if _, err := s.SetStanding(ctx, m.ID, types.Banned, "No.", noon, func(*sql.Tx) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("got %v", err)
	}
	if got, _ := s.Member(ctx, m.ID); got.Status != types.Active {
		t.Fatalf("banned without its audit entry: %+v", got)
	}
}
