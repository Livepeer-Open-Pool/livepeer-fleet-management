package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

var auditedAt = time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)

// by is a context saying who is making a change, and what it is.
func by(actor, action, subject, detail string) context.Context {
	return types.WithAudit(context.Background(), types.AuditEntry{At: auditedAt, Actor: actor, Action: action, Subject: subject, Detail: detail})
}

func entries(t *testing.T, s *store.Store) []types.AuditEntry {
	t.Helper()
	page, _, err := s.AuditPage(context.Background(), 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

// A change an operator makes and the entry that records it are one
// transaction: both are kept, or neither.
func TestAChangeAndItsAuditEntryAreKeptTogether(t *testing.T) {
	s, _ := open(t)
	if err := s.AddOperator(by("owner", "operator.add", "alice", ""), "alice", "aa", auditedAt); err != nil {
		t.Fatal(err)
	}
	got := entries(t, s)
	if len(got) != 1 || got[0] != (types.AuditEntry{Seq: 1, At: auditedAt, Actor: "owner", Action: "operator.add", Subject: "alice"}) {
		t.Fatalf("the entry: %+v", got)
	}

	// A change refused leaves no entry.
	if err := s.AddOperator(by("owner", "operator.add", "alice", ""), "alice", "bb", auditedAt); err != store.ErrExists {
		t.Fatalf("a second alice: %v", err)
	}
	if got := entries(t, s); len(got) != 1 {
		t.Fatalf("a refused change was recorded: %+v", got)
	}

	// An entry that cannot be written takes its change with it.
	if err := s.AddOperator(by("", "operator.add", "bob", ""), "bob", "cc", auditedAt); err == nil {
		t.Fatal("a change with an entry naming nobody was kept")
	}
	if _, err := s.OperatorByToken(context.Background(), "cc"); err != store.ErrNotFound {
		t.Fatalf("bob was kept without his entry: %v", err)
	}
}

// What fleet control does by itself, on a timer or for a relay, has no
// operator behind it and leaves no entry.
func TestAChangeNobodyAskedForLeavesNoEntry(t *testing.T) {
	s, _ := open(t)
	if err := s.AddOperator(context.Background(), "alice", "aa", auditedAt); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, s); len(got) != 0 {
		t.Fatalf("entries: %+v", got)
	}
}

// An action that takes two transactions is one action: it is recorded once.
func TestAnActionIsRecordedOnce(t *testing.T) {
	s, _ := open(t)
	ctx := by("alice", "operator.add", "bob", "")
	if err := s.AddOperator(ctx, "bob", "bb", auditedAt); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveOperator(ctx, "bob"); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, s); len(got) != 1 {
		t.Fatalf("entries: %+v", got)
	}
}

func TestTheAuditLogIsReadNewestFirstAPageAtATime(t *testing.T) {
	s, _ := open(t)
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		if err := s.AddOperator(by("owner", "operator.add", name, "the "+name), name, name, auditedAt); err != nil {
			t.Fatal(err)
		}
	}
	first, next, err := s.AuditPage(context.Background(), 0, 2)
	if err != nil || len(first) != 2 || first[0].Subject != "e" || first[1].Subject != "d" || first[1].Detail != "the d" || next != 4 {
		t.Fatalf("the newest two: %+v, next %d, %v", first, next, err)
	}
	second, next, _ := s.AuditPage(context.Background(), next, 2)
	if len(second) != 2 || second[0].Subject != "c" || second[1].Subject != "b" || next != 2 {
		t.Fatalf("the next two: %+v, next %d", second, next)
	}
	last, next, _ := s.AuditPage(context.Background(), next, 2)
	if len(last) != 1 || last[0].Subject != "a" || next != 0 {
		t.Fatalf("the last: %+v, next %d", last, next)
	}
}
