// Package service holds the rules for the pool's settings: what the
// operator may set them to, and that each change is audited with it.
package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

// Settings reads and changes the pool's settings.
type Settings struct {
	Store *store.Store
	Now   func() time.Time
}

// Get answers the settings in force.
func (s *Settings) Get(ctx context.Context) (types.Settings, error) { return s.Store.Settings(ctx) }

// Commission answers the commission in force, at which a window closing now
// closes.
func (s *Settings) Commission(ctx context.Context) (string, error) {
	in, err := s.Store.Settings(ctx)
	return in.Commission, err
}

// BatchesNeedApproval answers whether the operator approves each batch
// before it is paid; when not, the pool approves each as it is made.
func (s *Settings) BatchesNeedApproval(ctx context.Context) (bool, error) {
	in, err := s.Store.Settings(ctx)
	return in.BatchesNeedApproval, err
}

// Change puts to in force for by, the operator, and writes the change to
// the audit log with it. Settings that change nothing write nothing; ones
// the pool cannot take are a types.Refusal.
func (s *Settings) Change(ctx context.Context, by string, to types.Settings) (types.Settings, error) {
	if err := types.Check(to); err != nil {
		return types.Settings{}, err
	}
	at := s.Now()
	_, err := s.Store.Change(ctx, to, at, func(tx *sql.Tx, was types.Settings) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "settings.change", Subject: "settings",
			Detail: describe(was, to)})
	})
	if err != nil {
		return types.Settings{}, err
	}
	return s.Store.Settings(ctx)
}

// describe says what changed from was to to, for people to read.
func describe(was, to types.Settings) string {
	yes := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	var changes []string
	if was.Commission != to.Commission {
		changes = append(changes, fmt.Sprintf("commission %s to %s", was.Commission, to.Commission))
	}
	if was.BatchesNeedApproval != to.BatchesNeedApproval {
		changes = append(changes, fmt.Sprintf("batches need approval %s to %s", yes(was.BatchesNeedApproval), yes(to.BatchesNeedApproval)))
	}
	return strings.Join(changes, ", ")
}
