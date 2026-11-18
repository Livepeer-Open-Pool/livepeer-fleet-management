package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Self is what an agent does to its own container, through the docker
// command: it replaces it with another image, started with the settings the
// container was started with.
type Self struct {
	// PullTimeout bounds fetching the agent's image; zero means half an hour.
	PullTimeout time.Duration
}

// quick bounds a call that only asks the daemon something, or renames.
const quick = time.Minute

// inspected is what docker inspect says of a container that matters to
// starting another like it.
type inspected struct {
	Name   string
	Config struct {
		Image      string
		Env        []string
		User       string
		Cmd        []string
		Entrypoint []string
	}
	HostConfig struct {
		Binds         []string
		NetworkMode   string
		ExtraHosts    []string
		RestartPolicy struct {
			Name              string
			MaximumRetryCount int
		}
	}
}

// imageDefaults is what an image gives a container that names nothing else.
type imageDefaults struct {
	Config struct {
		Env        []string
		Cmd        []string
		Entrypoint []string
	}
}

func inspect[T any](ctx context.Context, kind, name string) (T, error) {
	var of []T
	out, err := docker(ctx, "docker inspect", nil, "inspect", "--type", kind, name)
	if err == nil {
		err = json.Unmarshal(out, &of)
	}
	if err == nil && len(of) != 1 {
		err = fmt.Errorf("docker inspect %s: %d answers", name, len(of))
	}
	if err != nil {
		var none T
		return none, err
	}
	return of[0], nil
}

// NameOf is a container's name, given its id: an agent finds its own by its
// hostname, which Docker sets to the id.
func (Self) NameOf(ctx context.Context, id string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, quick)
	defer cancel()
	c, err := inspect[inspected](ctx, "container", id)
	return strings.TrimPrefix(c.Name, "/"), err
}

// Pull fetches an image the server does not have yet, as docker run does:
// one already there is used as it is.
func (s Self) Pull(ctx context.Context, image string) error {
	if _, err := inspect[imageDefaults](ctx, "image", image); err == nil {
		return nil
	}
	timeout := s.PullTimeout
	if timeout == 0 {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, err := docker(ctx, "docker pull", nil, "pull", "--quiet", image)
	return err
}

// Replace moves container aside under the name aside, and starts image
// under container's name with what container was started with: its
// environment, mounts, user, restart policy, network, added hosts and
// command. What the old image itself set is left for the new image to set.
// If the new one cannot be started, container gets its name back.
func (Self) Replace(ctx context.Context, container, aside, image string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	c, err := inspect[inspected](ctx, "container", container)
	if err != nil {
		return err
	}
	// Without the old image to compare with, everything the container has
	// is taken as asked for.
	defaults, _ := inspect[imageDefaults](ctx, "image", c.Config.Image)
	args := []string{"run", "--detach", "--name", container}
	if policy := c.HostConfig.RestartPolicy; policy.Name != "" && policy.Name != "no" {
		restart := policy.Name
		if policy.Name == "on-failure" && policy.MaximumRetryCount > 0 {
			restart += ":" + strconv.Itoa(policy.MaximumRetryCount)
		}
		args = append(args, "--restart", restart)
	}
	if c.Config.User != "" {
		args = append(args, "--user", c.Config.User)
	}
	if mode := c.HostConfig.NetworkMode; mode != "" && mode != "default" && mode != "bridge" {
		args = append(args, "--network", mode)
	}
	for _, bind := range c.HostConfig.Binds {
		args = append(args, "--volume", bind)
	}
	for _, host := range c.HostConfig.ExtraHosts {
		args = append(args, "--add-host", host)
	}
	for _, env := range c.Config.Env {
		if !slices.Contains(defaults.Config.Env, env) {
			args = append(args, "--env", env)
		}
	}
	command := c.Config.Cmd
	if slices.Equal(command, defaults.Config.Cmd) {
		command = nil // the image's own: the new image has its own
	}
	if entry := c.Config.Entrypoint; len(entry) > 0 && !slices.Equal(entry, defaults.Config.Entrypoint) {
		args = append(args, "--entrypoint", entry[0])
		command = append(slices.Clone(entry[1:]), c.Config.Cmd...)
	}
	args = append(append(args, image), command...)

	if _, err := docker(ctx, "docker rename", nil, "rename", container, aside); err != nil {
		return err
	}
	if _, err := docker(ctx, "docker run", nil, args...); err != nil {
		// Docker may have made the container before it failed to start it.
		back := context.WithoutCancel(ctx)
		_, _ = docker(back, "docker rm", nil, "rm", "--force", container)
		if _, undo := docker(back, "docker rename", nil, "rename", aside, container); undo != nil {
			return errors.Join(err, undo)
		}
		return err
	}
	return nil
}

// Running says a container is up, and has not had to be started again.
func (Self) Running(ctx context.Context, container string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, quick)
	defer cancel()
	out, err := docker(ctx, "docker inspect", nil, "inspect", "--type", "container",
		"--format", "{{.State.Running}} {{.State.Restarting}} {{.RestartCount}}", container)
	return strings.TrimSpace(string(out)) == "true false 0", err
}

// Remove stops and removes a container; one that is not there is no error.
func (Self) Remove(ctx context.Context, container string) error {
	ctx, cancel := context.WithTimeout(ctx, quick)
	defer cancel()
	_, err := docker(ctx, "docker rm", nil, "rm", "--force", container)
	return err
}

// Rename gives a container another name.
func (Self) Rename(ctx context.Context, from, to string) error {
	ctx, cancel := context.WithTimeout(ctx, quick)
	defer cancel()
	_, err := docker(ctx, "docker rename", nil, "rename", from, to)
	return err
}
