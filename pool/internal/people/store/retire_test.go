package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func TestARetiredServerStaysRetiredAndIsNoLongerRegistered(t *testing.T) {
	ctx := context.Background()
	s, m := withMember(t)
	id := m.Servers[0].ID
	retired, err := s.RetireServer(ctx, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if retired.Registration != types.Retired || retired.ID != id {
		t.Fatalf("got %+v", retired)
	}
	waiting, _ := s.ServersRegistering(ctx)
	for _, w := range waiting {
		if w.ID == id {
			t.Fatalf("a retired server is still being registered: %+v", w)
		}
	}
	// A retired server is not retired again.
	if _, err := s.RetireServer(ctx, id, nil); !is[types.Conflict](err) {
		t.Fatalf("retired twice: %v", err)
	}
	if _, err := s.RetireServer(ctx, "nosuchserver-1", nil); !is[types.NotFound](err) {
		t.Fatalf("got %v", err)
	}
}

func TestARetirementCommitsOnlyWithWhatItAlsoWrites(t *testing.T) {
	ctx := context.Background()
	s, m := withMember(t)
	failed := errors.New("the audit log refused it")
	if _, err := s.RetireServer(ctx, m.Servers[0].ID, func(*sql.Tx) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("got %v", err)
	}
	if got, _ := s.Server(ctx, m.Servers[0].ID); got.Registration == types.Retired {
		t.Fatalf("retired without its audit entry: %+v", got)
	}
}
