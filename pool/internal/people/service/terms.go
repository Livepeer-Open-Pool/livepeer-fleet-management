// Package service holds the rules for the pool's people: the terms in
// force, and with later work applications, approval and members.
package service

import (
	"context"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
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

// Publish makes body the scope's terms from now, unless it is the text in
// force already; a scope or body the pool cannot take is a types.Refusal.
func (t *Terms) Publish(ctx context.Context, scope, body string) (types.Terms, error) {
	if err := types.CheckTerms(scope, body); err != nil {
		return types.Terms{}, err
	}
	return t.Store.PublishTerms(ctx, scope, body, t.Now())
}
