// Package service is what fleet control does with its state: it keeps
// deployments and servers, and issues the credentials servers present to
// their relays.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// Control is fleet control's service. It is safe for concurrent use.
type Control struct {
	Now   func() time.Time
	store *store.Store
}

// New returns the service over s.
func New(s *store.Store) *Control { return &Control{Now: time.Now, store: s} }

// newCredential makes a credential and its SHA-256, the only form kept.
func newCredential() (credential, sha string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	credential = hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(credential))
	return credential, hex.EncodeToString(sum[:]), nil
}

// AddServer adds a server, out of rotation, and issues its credential, which
// is returned this once.
func (c *Control) AddServer(ctx context.Context, id string, deployments []string) (types.Server, string, error) {
	credential, sha, err := newCredential()
	if err != nil {
		return types.Server{}, "", err
	}
	if err := c.store.AddServer(ctx, id, deployments, sha, c.Now()); err != nil {
		return types.Server{}, "", err
	}
	server, err := c.store.Server(ctx, id)
	return server, credential, err
}

// ReplaceCredential issues a server a new credential; the old one stops
// working at once.
func (c *Control) ReplaceCredential(ctx context.Context, id string) (types.Server, string, error) {
	credential, sha, err := newCredential()
	if err != nil {
		return types.Server{}, "", err
	}
	if err := c.store.ReplaceCredential(ctx, id, sha); err != nil {
		return types.Server{}, "", err
	}
	server, err := c.store.Server(ctx, id)
	return server, credential, err
}

// The rest passes to the store, so the runtime depends on the service alone.

func (c *Control) PutDeployment(ctx context.Context, d types.Deployment) error {
	return c.store.PutDeployment(ctx, d)
}
func (c *Control) Deployment(ctx context.Context, id string) (types.Deployment, error) {
	return c.store.Deployment(ctx, id)
}
func (c *Control) Deployments(ctx context.Context) ([]types.Deployment, error) {
	return c.store.Deployments(ctx)
}
func (c *Control) DeleteDeployment(ctx context.Context, id string) error {
	return c.store.DeleteDeployment(ctx, id)
}
func (c *Control) Server(ctx context.Context, id string) (types.Server, error) {
	return c.store.Server(ctx, id)
}
func (c *Control) Servers(ctx context.Context) ([]types.Server, error) { return c.store.Servers(ctx) }
func (c *Control) AssignDeployments(ctx context.Context, id string, deployments []string) (types.Server, error) {
	if err := c.store.AssignDeployments(ctx, id, deployments); err != nil {
		return types.Server{}, err
	}
	return c.store.Server(ctx, id)
}
func (c *Control) RemoveServer(ctx context.Context, id string) error {
	return c.store.RemoveServer(ctx, id)
}
