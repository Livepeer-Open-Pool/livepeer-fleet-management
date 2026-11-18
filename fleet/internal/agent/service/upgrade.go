package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const (
	// retryUpgrade is how long an upgrade that failed waits to be tried
	// again: an image a registry does not have yet takes a while to appear.
	retryUpgrade = 5 * time.Minute
	// settle is how long a new agent must stay up before the old one goes.
	settle = 20 * time.Second
)

// SelfDocker is what an agent does to its own container.
type SelfDocker interface {
	// Pull fetches an image.
	Pull(ctx context.Context, image string) error
	// Replace moves container aside under the name aside, and starts image
	// under container's name with container's own settings. If the new one
	// cannot be started, it gives container its name back.
	Replace(ctx context.Context, container, aside, image string) error
	// Running says a container is up, and has not had to be started again.
	Running(ctx context.Context, container string) (bool, error)
	// Remove stops and removes a container; one that is not there is no error.
	Remove(ctx context.Context, container string) error
	Rename(ctx context.Context, from, to string) error
}

// Tunnel is the agent's tunnel to its relay, which only one agent of a
// server may hold.
type Tunnel interface {
	Pause()
	Resume()
}

// Upgrader replaces the agent with the image its signed desired state names:
// an agent that runs another pulls it, lets go of its tunnel, starts it in
// its own place with its own settings, and, once the new one has stayed up
// for a while, removes itself. Until then the old agent can take its place
// back, and does if the new one does not stay up. The apps the agent runs
// are other containers, and keep running throughout.
type Upgrader struct {
	Docker    SelfDocker
	Tunnel    Tunnel
	Container string // the agent's own container
	Image     string // the image it runs
	// Settle is how long the new agent must stay up; twenty seconds when zero.
	Settle time.Duration
	Sleep  func(ctx context.Context, d time.Duration) bool // waits d; false if ctx ended first
	Log    *slog.Logger

	mu   sync.Mutex
	want string
	wake chan struct{}
}

// Aside is the name an agent's container takes while its successor settles.
func Aside(container string) string { return container + "-old" }

// Want asks for the agent to run image; the latest asked for wins. Empty
// leaves the agent as it is.
func (u *Upgrader) Want(image string) {
	u.mu.Lock()
	u.want = image
	wake := u.wakeLocked()
	u.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (u *Upgrader) wakeLocked() chan struct{} {
	if u.wake == nil {
		u.wake = make(chan struct{}, 1)
	}
	return u.wake
}

// Run makes each upgrade asked for until ctx ends, trying one that failed
// again every retryUpgrade.
func (u *Upgrader) Run(ctx context.Context) {
	if u.Sleep == nil {
		u.Sleep = sleep
	}
	u.mu.Lock()
	wake := u.wakeLocked()
	u.mu.Unlock()
	for {
		u.mu.Lock()
		want := u.want
		u.mu.Unlock()
		if err := u.Upgrade(ctx, want); err != nil {
			retried := make(chan bool, 1)
			go func() { retried <- u.Sleep(ctx, retryUpgrade) }()
			select {
			case <-wake:
			case ok := <-retried:
				if !ok {
					return
				}
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		}
	}
}

// Upgrade replaces the agent with image, unless it runs it already or none
// is named. When it returns nil after replacing itself, this agent's
// container is being removed.
func (u *Upgrader) Upgrade(ctx context.Context, image string) error {
	if image == "" || image == u.Image {
		return nil
	}
	failed := func(step string, err error) error {
		u.Log.Warn("the agent could not move to the image its state names; it goes on as it is", "event", "agent_upgrade_failed",
			"image", image, "step", step, "error", err.Error())
		return err
	}
	u.Log.Info("moving to the image the desired state names", "event", "agent_upgrading", "from", u.Image, "image", image)
	if err := u.Docker.Pull(ctx, image); err != nil {
		return failed("pull", err)
	}
	// Only one agent of a server may hold its tunnel: this one lets go
	// before the next can take it.
	u.Tunnel.Pause()
	aside := Aside(u.Container)
	if err := u.Docker.Replace(ctx, u.Container, aside, image); err != nil {
		u.Tunnel.Resume()
		return failed("start", err)
	}
	wait := u.Settle
	if wait == 0 {
		wait = settle
	}
	for waited := time.Duration(0); waited < wait; waited += time.Second {
		up, err := u.Docker.Running(ctx, u.Container)
		if err == nil && !up {
			err = errors.New("the new agent did not stay up")
		}
		if err == nil && !u.Sleep(ctx, time.Second) {
			err = ctx.Err()
		}
		if err != nil {
			// Take the place back: this agent still has everything it had.
			_ = u.Docker.Remove(context.WithoutCancel(ctx), u.Container)
			_ = u.Docker.Rename(context.WithoutCancel(ctx), aside, u.Container)
			u.Tunnel.Resume()
			return failed("settle", err)
		}
	}
	u.Log.Info("the new agent is up; this one goes", "event", "agent_upgraded", "from", u.Image, "image", image)
	// This container: Docker stops it, and nothing after this line runs.
	if err := u.Docker.Remove(ctx, aside); err != nil {
		u.Log.Warn("the old agent could not remove itself", "event", "agent_not_removed", "container", aside, "error", err.Error())
	}
	return nil
}
