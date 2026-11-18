package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// ErrInvalidOperator is the error every operator's name that does not hold
// wraps.
var ErrInvalidOperator = errors.New("the operator's name does not hold")

var operatorName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// AddOperator makes a named operator and their token, which is returned this
// once: fleet control keeps only its SHA-256. The owner's name is the
// owner's alone.
func (c *Control) AddOperator(ctx context.Context, name string) (types.OperatorAccount, string, error) {
	if !operatorName.MatchString(name) {
		return types.OperatorAccount{}, "", fmt.Errorf("%w: lower-case letters, digits, - and _, such as alice", ErrInvalidOperator)
	}
	if name == types.Owner {
		return types.OperatorAccount{}, "", fmt.Errorf("%w: the owner is whoever holds the token in fleet control's config", ErrInvalidOperator)
	}
	token, sha, err := newCredential()
	if err != nil {
		return types.OperatorAccount{}, "", err
	}
	at := c.Now()
	if err := c.store.AddOperator(ctx, name, sha, at); err != nil {
		return types.OperatorAccount{}, "", err
	}
	return types.OperatorAccount{Name: name, CreatedAt: at}, token, nil
}

// RemoveOperator withdraws an operator's token at once.
func (c *Control) RemoveOperator(ctx context.Context, name string) error {
	return c.store.RemoveOperator(ctx, name)
}

// Operators lists the named operators, by name. The owner is not among
// them.
func (c *Control) Operators(ctx context.Context) ([]types.OperatorAccount, error) {
	return c.store.Operators(ctx)
}

// OperatorByToken names the operator whose token has this SHA-256.
func (c *Control) OperatorByToken(ctx context.Context, tokenSHA256 string) (string, error) {
	return c.store.OperatorByToken(ctx, tokenSHA256)
}

// AuditPage answers up to limit of the changes operators made, newest first,
// older than before, or the newest when before is 0; and the before that
// reads the next page, or 0 when there is none.
func (c *Control) AuditPage(ctx context.Context, before int64, limit int) ([]types.AuditEntry, int64, error) {
	return c.store.AuditPage(ctx, before, limit)
}
