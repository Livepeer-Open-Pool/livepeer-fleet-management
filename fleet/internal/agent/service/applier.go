package service

import (
	"context"
	"log/slog"
	"net/url"
	"strconv"
	"sync"
	"time"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// retryApply is how long a state Docker refused waits to be applied again.
const retryApply = 30 * time.Second

// Docker runs the agent's Compose project.
type Docker interface {
	Up(ctx context.Context, file []byte) error
	Join(ctx context.Context, network, container string) error
	Leave(ctx context.Context, network, container string) error
}

// Applier runs the desired state the agent accepted: it brings its apps up
// with Docker Compose, puts the agent's own container on each app's network,
// and routes each deployment to its app by its service name. It is safe for
// concurrent use.
type Applier struct {
	Docker    Docker
	Container string // the agent's own container
	Log       *slog.Logger

	mu      sync.Mutex
	want    desired.Signed
	file    *desired.File
	applied string              // the generation running
	routes  map[string]*url.URL // by deployment
	joined  map[string]bool     // networks the agent is on
	wake    chan struct{}
}

// Want asks for state to run; the latest asked for wins.
func (a *Applier) Want(state desired.Signed, file *desired.File) {
	a.mu.Lock()
	a.want, a.file = state, file
	wake := a.wakeLocked()
	a.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (a *Applier) wakeLocked() chan struct{} {
	if a.wake == nil {
		a.wake = make(chan struct{}, 1)
	}
	return a.wake
}

// Run applies each state asked for until ctx ends, trying a refused one
// again every retryApply.
func (a *Applier) Run(ctx context.Context) {
	a.mu.Lock()
	wake := a.wakeLocked()
	a.mu.Unlock()
	for {
		var retry <-chan time.Time
		if err := a.Apply(ctx); err != nil {
			retry = time.After(retryApply)
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-retry:
		}
	}
}

// Apply runs the latest state asked for, if it is not running yet.
func (a *Applier) Apply(ctx context.Context) error {
	a.mu.Lock()
	state, file, applied := a.want, a.file, a.applied
	a.mu.Unlock()
	if file == nil || state.Generation == applied {
		return nil
	}
	routes := file.Routes()
	for network := range a.joined {
		if !hasNetwork(routes, network) {
			if err := a.Docker.Leave(ctx, network, a.Container); err != nil {
				return a.refused(state, err)
			}
			a.mu.Lock()
			delete(a.joined, network)
			a.mu.Unlock()
		}
	}
	if err := a.Docker.Up(ctx, []byte(state.Compose)); err != nil {
		return a.refused(state, err)
	}
	next := make(map[string]*url.URL, len(routes))
	for deployment, r := range routes {
		if a.Container != "" {
			if err := a.Docker.Join(ctx, r.Network, a.Container); err != nil {
				return a.refused(state, err)
			}
			a.mu.Lock()
			if a.joined == nil {
				a.joined = map[string]bool{}
			}
			a.joined[r.Network] = true
			a.mu.Unlock()
		}
		next[deployment] = &url.URL{Scheme: "http", Host: r.Service + ":" + strconv.Itoa(r.Port)}
	}
	a.mu.Lock()
	a.routes, a.applied = next, state.Generation
	a.mu.Unlock()
	a.Log.Info("applied the desired state", "event", "desired_state_applied", "generation", state.Generation, "apps", len(routes))
	return nil
}

func (a *Applier) refused(state desired.Signed, err error) error {
	a.Log.Warn("could not apply the desired state; trying again soon", "event", "desired_state_unapplied",
		"generation", state.Generation, "error", err)
	return err
}

func hasNetwork(routes map[string]desired.Route, network string) bool {
	for _, r := range routes {
		if r.Network == network {
			return true
		}
	}
	return false
}

// Route is where a deployment's requests go, if the agent runs its app.
func (a *Applier) Route(deployment string) (*url.URL, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	u, ok := a.routes[deployment]
	return u, ok
}
