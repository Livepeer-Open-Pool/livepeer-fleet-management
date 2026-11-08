package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/load"
)

// stack is the worktree's local stack, as dev/.state/env describes it.
type stack struct {
	root    string
	env     map[string]string
	node    string // the node's base URL
	control string // fleet control's API
	fakeapp string // gpu-1's fake app, straight
	token   string // the operator's token for fleet control
	client  *http.Client
}

// open reads the worktree's stack settings, and checks the node answers.
func open() (*stack, error) {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil, errors.New("run make load from the repository")
	}
	root := strings.TrimSpace(string(top))
	data, err := os.ReadFile(filepath.Join(root, "dev", ".state", "env"))
	if err != nil {
		return nil, errors.New("no local stack settings; start the stack with make up first")
	}
	env := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		if k, v, ok := strings.Cut(strings.TrimSpace(scanner.Text()), "="); ok && !strings.HasPrefix(k, "#") {
			env[k] = v
		}
	}
	s := &stack{root: root, env: env, client: &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 512}},
		node: "http://127.0.0.1:" + env["LFM_NODE_PORT"], control: "http://127.0.0.1:" + env["LFM_CONTROL_PORT"],
		fakeapp: "http://127.0.0.1:" + env["LFM_FAKEAPP_PORT"], token: env["LFM_API_TOKEN"]}
	if _, err := s.get(s.node + "/discovery"); err != nil {
		return nil, fmt.Errorf("the node does not answer at %s; start the stack with make up first", s.node)
	}
	return s, nil
}

// raiseCapacities sets each deployment's capacity, and answers how to put
// back what they were.
func (s *stack) raiseCapacities(ctx context.Context, capacities map[string]int64) (func(), error) {
	var originals [][]byte
	restore := func() {
		for _, d := range originals {
			var id struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(d, &id)
			_ = s.operator(context.WithoutCancel(ctx), http.MethodPut, "/v1/deployments/"+id.ID, d, nil)
		}
	}
	for id, capacity := range capacities {
		var d map[string]any
		var raw json.RawMessage
		if err := s.operator(ctx, http.MethodGet, "/v1/deployments/"+id, nil, &raw); err != nil {
			return restore, err
		}
		originals = append(originals, raw)
		if err := json.Unmarshal(raw, &d); err != nil {
			return restore, err
		}
		d["capacity"] = capacity
		body, _ := json.Marshal(d)
		if err := s.operator(ctx, http.MethodPut, "/v1/deployments/"+id, body, nil); err != nil {
			return restore, err
		}
	}
	// The relay registers the new capacities with the node on its next pass.
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		var discovery []struct {
			Runners []struct {
				URL      string `json:"url"`
				Capacity int64  `json:"capacity"`
			} `json:"runners"`
		}
		body, err := s.read(s.node + "/discovery")
		if err == nil && json.Unmarshal(body, &discovery) == nil {
			for _, d := range discovery {
				for _, r := range d.Runners {
					if strings.Contains(r.URL, "/apps/relay-1-echo/") && r.Capacity >= capacities["echo"] {
						return restore, nil
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return restore, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return restore, errors.New("the node did not take the raised capacities within 60 s")
}

func (s *stack) operator(ctx context.Context, method, path string, body []byte, out any) error {
	req, _ := http.NewRequestWithContext(ctx, method, s.control+path, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: fleet control answered %d: %s", method, path, resp.StatusCode, answer)
	}
	if out != nil {
		return json.Unmarshal(answer, out)
	}
	return nil
}

func (s *stack) get(url string) (int, error) {
	resp, err := s.client.Get(url)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func (s *stack) read(url string) ([]byte, error) {
	resp, err := s.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// stats reads what docker stats says the service's container uses.
func (s *stack) stats(service string) (load.Stats, error) {
	line, err := output(context.Background(), "docker", "stats", "--no-stream", "--format", "{{.CPUPerc}} {{.MemUsage}} {{.NetIO}}",
		s.container(service))
	if err != nil {
		return load.Stats{}, err
	}
	return load.ParseStats(strings.TrimSpace(line))
}

func (s *stack) container(service string) string { return s.env["LFM_PROJECT"] + "-" + service + "-1" }

// compose runs docker compose on the stack, as dev/lib.sh does, with the
// profiles of the services this command uses.
func (s *stack) compose(ctx context.Context, args ...string) error {
	full := append([]string{"compose", "--env-file", filepath.Join(s.root, "dev", ".state", "env"), "-f",
		filepath.Join(s.root, "dev", "compose.yaml"), "--profile", "fallback", "--profile", "load"}, args...)
	cmd := exec.CommandContext(ctx, "docker", full...)
	socket := "/var/run/docker.sock"
	if host, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		socket = host
	}
	cmd.Env = append(os.Environ(), "LFM_STATE_DIR="+filepath.Join(s.root, "dev", ".state"), "LFM_DOCKER_SOCKET="+socket)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("docker %s: %v\n%s", strings.Join(full, " "), err, out)
	}
	return nil
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out), nil
}
