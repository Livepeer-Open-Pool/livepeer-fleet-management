// Package service is what fleet control does with its state: it keeps
// deployments and servers, and issues the credentials servers present to
// their relays.
package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// ErrInvalidDeployment is the error every deployment that does not hold
// wraps.
var ErrInvalidDeployment = errors.New("the deployment does not hold")

// Control is fleet control's service. It is safe for concurrent use.
type Control struct {
	Now   func() time.Time
	Rules Rules              // decide rotation from test results
	Key   ed25519.PrivateKey // signs each server's desired state
	// NodeAddress is the node's public address, host:port, which every
	// server's desired state names; empty to name none.
	NodeAddress string
	store       *store.Store

	mu      sync.Mutex
	changed chan struct{} // closed, and replaced, at every change
}

// New returns the service over s.
func New(s *store.Store) *Control {
	return &Control{Now: time.Now, Rules: Rules{FailuresToSuspend: 3, PassesToReinstate: 3}, store: s, changed: make(chan struct{})}
}

// notify wakes everyone waiting for a change, after a write succeeded.
func (c *Control) notify(err error) error {
	if err == nil {
		c.mu.Lock()
		close(c.changed)
		c.changed = make(chan struct{})
		c.mu.Unlock()
	}
	return err
}

// Wait returns once fleet control's state is past revision after, with the
// current revision; or, when ctx ends first, with the current revision and
// ctx's error.
func (c *Control) Wait(ctx context.Context, after int64) (int64, error) {
	for {
		c.mu.Lock()
		changed := c.changed
		c.mu.Unlock()
		rev, err := c.store.Revision(ctx)
		if err != nil || rev > after {
			return rev, err
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return rev, ctx.Err()
		}
	}
}

// RelayView is what relays serve, as of one revision, with each server's
// desired state signed for it.
func (c *Control) RelayView(ctx context.Context) (types.RelayView, error) {
	view, err := c.store.RelayView(ctx)
	if err != nil {
		return view, err
	}
	return view, c.signDesiredStates(ctx, &view)
}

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
func (c *Control) AddServer(ctx context.Context, id, owner string, deployments []string) (types.Server, string, error) {
	credential, sha, err := newCredential()
	if err != nil {
		return types.Server{}, "", err
	}
	if err := c.notify(c.store.AddServer(ctx, id, owner, deployments, sha, c.Now())); err != nil {
		return types.Server{}, "", err
	}
	server, err := c.Server(ctx, id)
	return server, credential, err
}

// ReplaceCredential issues a server a new credential; the old one stops
// working at once.
func (c *Control) ReplaceCredential(ctx context.Context, id string) (types.Server, string, error) {
	credential, sha, err := newCredential()
	if err != nil {
		return types.Server{}, "", err
	}
	if err := c.notify(c.store.ReplaceCredential(ctx, id, sha)); err != nil {
		return types.Server{}, "", err
	}
	server, err := c.Server(ctx, id)
	return server, credential, err
}

// PutTest gives a deployment its test, in the form it is kept in, which it
// returns. A test that does not hold is refused with an error wrapping
// apptest.ErrInvalid.
func (c *Control) PutTest(ctx context.Context, deploymentID string, t apptest.Test) (apptest.Test, error) {
	t, err := t.Normalize()
	if err != nil {
		return t, err
	}
	if err := c.testFilesExist(ctx, t); err != nil {
		return t, err
	}
	return t, c.notify(c.store.PutTest(ctx, deploymentID, t))
}

// The rest passes to the store, so the runtime depends on the service alone.

// PutDeployment creates a deployment or replaces it. Its mode and price unit
// pair as usage values them: a single-shot deployment is priced per request,
// a persistent one per hour.
func (c *Control) PutDeployment(ctx context.Context, d types.Deployment) error {
	switch {
	case d.Mode == types.SingleShot && d.PriceUnit != types.PerRequest:
		return fmt.Errorf("%w: a single-shot deployment is priced per request", ErrInvalidDeployment)
	case d.Mode == types.Persistent && d.PriceUnit != types.PerHour:
		return fmt.Errorf("%w: a persistent deployment is priced per hour", ErrInvalidDeployment)
	}
	if err := types.CheckEnvelope(d.Envelope); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidDeployment, err)
	}
	return c.notify(c.store.PutDeployment(ctx, d))
}
func (c *Control) Deployment(ctx context.Context, id string) (types.Deployment, error) {
	return c.store.Deployment(ctx, id)
}
func (c *Control) Deployments(ctx context.Context) ([]types.Deployment, error) {
	return c.store.Deployments(ctx)
}
func (c *Control) DeleteDeployment(ctx context.Context, id string) error {
	return c.notify(c.store.DeleteDeployment(ctx, id))
}
func (c *Control) Server(ctx context.Context, id string) (types.Server, error) {
	s, err := c.store.Server(ctx, id)
	return c.withFreshStatus(s), err
}
func (c *Control) Servers(ctx context.Context) ([]types.Server, error) {
	all, err := c.store.Servers(ctx)
	for i := range all {
		all[i] = c.withFreshStatus(all[i])
	}
	return all, err
}
func (c *Control) AssignDeployments(ctx context.Context, id string, deployments []string) (types.Server, error) {
	if err := c.notify(c.store.AssignDeployments(ctx, id, deployments, c.Now())); err != nil {
		return types.Server{}, err
	}
	return c.Server(ctx, id)
}
func (c *Control) RemoveServer(ctx context.Context, id string) error {
	return c.notify(c.store.RemoveServer(ctx, id))
}
func (c *Control) Test(ctx context.Context, deploymentID string) (apptest.Test, error) {
	return c.store.Test(ctx, deploymentID)
}
func (c *Control) DeleteTest(ctx context.Context, deploymentID string) error {
	return c.notify(c.store.DeleteTest(ctx, deploymentID))
}

// Revision is the revision of fleet control's state, raised by every change
// relays serve.
func (c *Control) Revision(ctx context.Context) (int64, error) { return c.store.Revision(ctx) }
