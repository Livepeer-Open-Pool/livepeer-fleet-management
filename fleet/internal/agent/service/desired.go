package service

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// Errors a desired state can be refused with.
var (
	ErrRefused = errors.New("the agent refuses this desired state")
	ErrOlder   = errors.New("the desired state is older than the one it runs")
)

// StateStore keeps the last desired state accepted.
type StateStore interface {
	Save(desired.Signed) error
	Load() (desired.Signed, bool, error)
}

// Keeper holds the desired state the agent runs. It accepts only a state
// signed by the operator's key, for this server, no older than the one it
// runs, whose file the allowlist accepts; and keeps it, so a restarted
// agent runs it again. It is safe for concurrent use.
type Keeper struct {
	Key      ed25519.PublicKey
	ServerID string
	Store    StateStore
	Log      *slog.Logger
	// OnChange is told of each new file the agent runs, and of the kept one
	// after a restart; it is called outside the keeper's lock.
	OnChange func(desired.Signed, *desired.File)

	mu      sync.Mutex
	current desired.Signed
	file    *desired.File
}

// Accept checks s and, if it holds, runs it from now on.
func (k *Keeper) Accept(s desired.Signed) error {
	file, err := k.check(s)
	if err != nil {
		return err
	}
	k.mu.Lock()
	if k.file != nil && s.IssuedAt < k.current.IssuedAt {
		k.mu.Unlock()
		return fmt.Errorf("%w: issued at %d, while it runs one issued at %d", ErrOlder, s.IssuedAt, k.current.IssuedAt)
	}
	if err := k.Store.Save(s); err != nil {
		k.mu.Unlock()
		return err
	}
	changed := s.Generation != k.current.Generation
	k.current, k.file = s, file
	k.mu.Unlock()
	if changed {
		k.Log.Info("accepted a desired state", "event", "desired_state_accepted", "generation", s.Generation,
			"issued_at", s.IssuedAt, "apps", len(file.Services))
		k.changed(s, file)
	}
	return nil
}

func (k *Keeper) changed(s desired.Signed, file *desired.File) {
	if k.OnChange != nil {
		k.OnChange(s, file)
	}
}

// Load runs the state kept before a restart, if it still holds.
func (k *Keeper) Load() error {
	s, ok, err := k.Store.Load()
	if err != nil || !ok {
		return err
	}
	file, err := k.check(s)
	if err != nil {
		return err
	}
	k.mu.Lock()
	k.current, k.file = s, file
	k.mu.Unlock()
	k.changed(s, file)
	return nil
}

// check verifies s against the operator's key and this server.
func (k *Keeper) check(s desired.Signed) (*desired.File, error) {
	if s.ServerID != k.ServerID {
		return nil, fmt.Errorf("%w: it is for %s, not %s", ErrRefused, s.ServerID, k.ServerID)
	}
	file, err := desired.Verify(k.Key, s)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRefused, err)
	}
	return file, nil
}

// Current is the state the agent runs, with its file, if it has one.
func (k *Keeper) Current() (desired.Signed, *desired.File, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.current, k.file, k.file != nil
}
