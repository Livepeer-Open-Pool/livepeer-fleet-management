// Package service holds the rules for the pool's people: the terms in
// force, and with later work applications, approval and members.
package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
)

// Terms publishes the terms of service and answers those in force.
type Terms struct {
	Store *store.Store
	Now   func() time.Time
}

// InForce answers the latest terms of each scope published so far.
func (t *Terms) InForce(ctx context.Context) ([]types.Terms, error) {
	return t.Store.TermsInForce(ctx)
}

// Publish makes body the scope's terms from now, for by, the operator,
// unless it is the text in force already; a new version is written to the
// audit log with it. A scope or body the pool cannot take is a
// types.Refusal.
func (t *Terms) Publish(ctx context.Context, by, scope, body string) (types.Terms, error) {
	if err := types.CheckTerms(scope, body); err != nil {
		return types.Terms{}, err
	}
	at := t.Now()
	return t.Store.PublishTerms(ctx, scope, body, at, func(tx *sql.Tx, published types.Terms) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "terms.publish", Subject: published.Scope,
			Detail: fmt.Sprintf("version %d", published.Version)})
	})
}
