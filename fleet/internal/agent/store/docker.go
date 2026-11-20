package store

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// Compose drives Docker through the docker command and its compose plugin,
// for one Compose project: the containers this agent runs. Ported from the
// go-livepeer pool's agent.
type Compose struct {
	Project string
	// UpTimeout bounds one up, which includes pulling images that can be
	// tens of gigabytes; zero means two hours.
	UpTimeout time.Duration
}

// docker runs the docker command; verb names the call in errors. Only what
// Docker itself needs is passed on from the agent's environment.
func docker(ctx context.Context, verb string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	for _, name := range []string{"PATH", "HOME", "DOCKER_HOST", "DOCKER_CONFIG", "DOCKER_CERT_PATH", "DOCKER_TLS_VERIFY"} {
		if v, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w: %s", verb, err, lastLines(stderr.String(), 5))
	}
	return stdout.Bytes(), nil
}

// lastLines keeps the end of a command's output, where the error is.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

// ImageOf is the image a container was started from, as whoever started it
// named it: the agent asks about its own container, to say what it runs.
func ImageOf(ctx context.Context, container string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := docker(ctx, "docker inspect", nil, "inspect", "--type", "container", "--format", "{{.Config.Image}}", container)
	return strings.TrimSpace(string(out)), err
}

// Up makes the project run file: it starts what is new or changed, leaves
// alone what is not, and removes what the file no longer has, networks
// included.
func (c Compose) Up(ctx context.Context, file []byte) error {
	timeout := c.UpTimeout
	if timeout == 0 {
		timeout = 2 * time.Hour
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if _, err := docker(ctx, "docker compose up", file,
		"compose", "-p", c.Project, "-f", "-", "up", "--detach", "--remove-orphans", "--quiet-pull"); err != nil {
		return err
	}
	return c.removeNetworksBut(ctx, file)
}

// removeNetworksBut removes the project's networks file does not declare:
// Compose removes the containers of a service no longer in the file, but
// not its network.
func (c Compose) removeNetworksBut(ctx context.Context, file []byte) error {
	parsed, err := desired.Parse(file)
	if err != nil {
		return err
	}
	out, err := docker(ctx, "docker network ls", nil, "network", "ls", "--filter", "label=com.docker.compose.project="+c.Project,
		"--format", `{{.Name}}`)
	if err != nil {
		return err
	}
	for _, name := range strings.Fields(string(out)) {
		if _, kept := parsed.Networks[strings.TrimPrefix(name, c.Project+"_")]; kept {
			continue
		}
		if _, err := docker(ctx, "docker network rm", nil, "network", "rm", name); err != nil {
			return err
		}
	}
	return nil
}

// Down removes the project's containers and networks.
func (c Compose) Down(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	_, err := docker(ctx, "docker compose down", nil, "compose", "-p", c.Project, "down", "--remove-orphans")
	return err
}

// Join connects container, the agent's own, to one of the project's
// networks, so the agent reaches the apps on it by their service names. With
// alias, the container is known there by that name too, which is how an app
// finds the agent under the node's name; with none, by its own name alone.
// A container already on the network as asked stays on it; one known there
// by other names is taken off and put on again, since Docker names a
// container on a network only as it connects.
func (c Compose) Join(ctx context.Context, network, container, alias string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	full := c.Project + "_" + network
	out, err := docker(ctx, "docker network inspect", nil, "network", "inspect", "--format",
		`{{range .Containers}}{{.Name}} {{end}}`, full)
	if err != nil {
		return err
	}
	if slices.Contains(strings.Fields(string(out)), container) {
		given, err := c.aliases(ctx, full, container)
		if err != nil {
			return err
		}
		if (alias == "" && len(given) == 0) || (alias != "" && slices.Equal(given, []string{alias})) {
			return nil
		}
		if _, err := docker(ctx, "docker network disconnect", nil, "network", "disconnect", "--force", full, container); err != nil {
			return err
		}
	}
	args := []string{"network", "connect"}
	if alias != "" {
		args = append(args, "--alias", alias)
	}
	_, err = docker(ctx, "docker network connect", nil, append(args, full, container)...)
	return err
}

// aliases are the names container was given on network when it connected,
// beyond those Docker gives every container: its id and its hostname.
func (c Compose) aliases(ctx context.Context, network, container string) ([]string, error) {
	out, err := docker(ctx, "docker inspect", nil, "inspect", "--type", "container", "--format",
		`{{.Id}} {{.Config.Hostname}}{{with index .NetworkSettings.Networks "`+network+`"}}{{range .Aliases}} {{.}}{{end}}{{end}}`, container)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(out))
	if len(fields) < 2 {
		return nil, fmt.Errorf("docker inspect %s: %q", container, out)
	}
	id, hostname := fields[0], fields[1]
	var given []string
	for _, name := range fields[2:] {
		if name != hostname && !strings.HasPrefix(id, name) {
			given = append(given, name)
		}
	}
	return given, nil
}

// Leave disconnects container from one of the project's networks, so the
// network can go with its app. A network already gone, or that container is
// not on, is fine.
func (c Compose) Leave(ctx context.Context, network, container string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	full := c.Project + "_" + network
	out, err := docker(ctx, "docker network ls", nil, "network", "ls", "--quiet", "--filter", "name=^"+full+"$")
	if err != nil || strings.TrimSpace(string(out)) == "" {
		return err
	}
	_, err = docker(ctx, "docker network disconnect", nil, "network", "disconnect", "--force", full, container)
	if err != nil && strings.Contains(err.Error(), "is not connected") {
		return nil
	}
	return err
}
