// Package devseed puts the local stack's fixture into fleet control, through
// the Control API, as an operator would: the deployments the fake apps serve;
// the servers gpu-1 (which reaches the node directly), gpu-2 (which reaches it
// only through its tunnel) and gpu-3 (whose agent runs the fake app from its
// desired state); and a test for each deployment, which relays send to its
// instances. The fake apps pass every test but broken's, whose instance
// therefore never enters rotation. Each server's credential is written to the
// state folder, where its agent's container reads it, and so is the
// operator's public key, which agents verify their desired state by. Seeding
// again changes nothing, and issues a credential only for a server whose file
// is gone.
package devseed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// image stands in for the apps' images until servers run what fleet control
// assigns them (lfm-6sx.3): the local stack's agents still start no
// containers.
const image = "registry.livepeer.tools/livepeer-open-pool/fakeapp@sha256:0000000000000000000000000000000000000000000000000000000000000000"

// echoEnvelope is echo's envelope, in the live runner standard's form, for the
// node to show in discovery as the relay registered it. The others have none.
const echoEnvelope = `{"runner_contract":1,"deployment_revision":"sha256:` +
	"0000000000000000000000000000000000000000000000000000000000000000" + `","endpoints":{"echo":{"profile":"livepeer.echo.v1"}}}`

// deployments are the stack's deployments, as the Control API takes them.
var deployments = []map[string]any{
	{"id": "echo", "capability": "echo", "image": image, "command": []string{}, "env": []any{}, "port": 9000, "gpus": "none", "shm_size": "", "cache_path": "", "mode": "single-shot", "capacity": 4,
		"price_usd": "0.001", "price_unit": "request", "events_path": "", "envelope": echoEnvelope},
	{"id": "live", "capability": "live-echo", "image": image, "command": []string{}, "env": []any{}, "port": 9000, "gpus": "none", "shm_size": "", "cache_path": "", "mode": "persistent", "capacity": 2,
		"price_usd": "0.60", "price_unit": "hour", "events_path": "/v1/live/events", "envelope": ""},
	{"id": "live-far", "capability": "live-echo", "image": image, "command": []string{}, "env": []any{}, "port": 9000, "gpus": "none", "shm_size": "", "cache_path": "", "mode": "persistent", "capacity": 2,
		"price_usd": "0.60", "price_unit": "hour", "events_path": "", "envelope": ""},
	{"id": "broken", "capability": "echo", "image": image, "command": []string{}, "env": []any{}, "port": 9000, "gpus": "none", "shm_size": "", "cache_path": "", "mode": "single-shot", "capacity": 1,
		"price_usd": "0.001", "price_unit": "request", "events_path": "", "envelope": ""},
}

// healthy is a test every fake app passes.
var healthy = test("/healthz")

// tests are the deployments' tests. broken asks for a list of models, which
// the fake app does not have.
var tests = map[string]map[string]any{
	"echo":     healthy,
	"live":     healthy,
	"live-far": healthy,
	"broken":   test("/v1/models", map[string]any{"path": "data[0].id", "is": "not_empty", "value": ""}),
	"applied":  healthy,
}

// test is a GET of path that wants a 200 and passes the JSON value checks.
func test(path string, checks ...map[string]any) map[string]any {
	if checks == nil {
		checks = []map[string]any{}
	}
	return map[string]any{"method": "GET", "path": path, "headers": []any{}, "body_kind": "none", "body": "", "parts": []any{},
		"expect_status": 200, "expect_content_type": "", "expect_contains": []any{}, "expect_json": checks,
		"expect_min_bytes": 0, "expect_stream": map[string]any{"min_events": 0, "last_contains": ""}, "timeout_ms": 5000}
}

// server is one of the stack's servers and what it serves.
type server struct {
	id          string
	deployments []string
}

// fixture is the stack's deployments and servers. gpu-3's agent runs the
// fake app from its desired state, so with the fake app's image, pinned, the
// stack gains deployment "applied", which gpu-3 serves; without it, gpu-3
// serves nothing.
func fixture(fakeappImage string) ([]map[string]any, []server) {
	all := append([]map[string]any{}, deployments...)
	gpu3 := []string{}
	if fakeappImage != "" {
		all = append(all, map[string]any{"id": "applied", "capability": "echo", "image": fakeappImage,
			"command": []string{"-name", "applied"}, "env": []any{}, "port": 9000, "gpus": "none", "shm_size": "", "cache_path": "",
			"mode": "single-shot", "capacity": 2, "price_usd": "0.001", "price_unit": "request", "events_path": "", "envelope": ""})
		gpu3 = []string{"applied"}
	}
	return all, []server{
		{"gpu-1", []string{"broken", "echo", "live"}},
		{"gpu-2", []string{"live-far"}},
		{"gpu-3", gpu3},
	}
}

// OperatorKeyFile is where the operator's public key, which agents verify
// their desired state by, is written in the state folder.
func OperatorKeyFile(stateDir string) string { return filepath.Join(stateDir, "operator.key") }

// CredentialFile is where a server's credential is written in the state
// folder.
func CredentialFile(stateDir, server string) string {
	return filepath.Join(stateDir, server+".credential")
}

// Seed puts the fixture into fleet control at controlURL, as the operator
// whose API token is given. fakeappImage is the fake app's image, pinned by
// digest, for gpu-3 to run; empty, gpu-3 runs nothing.
func Seed(ctx context.Context, client *http.Client, controlURL, token, stateDir, fakeappImage string) error {
	api := api{client: client, base: strings.TrimRight(controlURL, "/"), token: token}
	deployments, servers := fixture(fakeappImage)
	for _, d := range deployments {
		if _, err := api.call(ctx, http.MethodPut, "/v1/deployments/"+d["id"].(string), d, http.StatusOK); err != nil {
			return err
		}
	}
	for _, d := range deployments {
		id := d["id"].(string)
		if _, err := api.call(ctx, http.MethodPut, "/v1/deployments/"+id+"/test", tests[id], http.StatusOK); err != nil {
			return err
		}
	}
	for _, s := range servers {
		status, err := api.call(ctx, http.MethodGet, "/v1/servers/"+s.id, nil, http.StatusOK, http.StatusNotFound)
		if err != nil {
			return err
		}
		var answer []byte
		switch {
		case status == http.StatusNotFound:
			if answer, err = api.body(ctx, http.MethodPost, "/v1/servers", map[string]any{"id": s.id, "owner_id": "operator", "deployments": s.deployments}, http.StatusCreated); err != nil {
				return err
			}
		default:
			if _, err := api.call(ctx, http.MethodPut, "/v1/servers/"+s.id+"/deployments", map[string]any{"deployments": s.deployments}, http.StatusOK); err != nil {
				return err
			}
			if held, _ := os.ReadFile(CredentialFile(stateDir, s.id)); strings.TrimSpace(string(held)) != "" {
				continue
			}
			if answer, err = api.body(ctx, http.MethodPost, "/v1/servers/"+s.id+"/credential", nil, http.StatusOK); err != nil {
				return err
			}
		}
		if err := writeCredential(stateDir, s.id, answer); err != nil {
			return err
		}
	}
	return writeOperatorKey(ctx, api, stateDir)
}

// writeOperatorKey keeps fleet control's public key for the agents.
func writeOperatorKey(ctx context.Context, api api, stateDir string) error {
	answer, err := api.body(ctx, http.MethodGet, "/v1/signing-key", nil, http.StatusOK)
	if err != nil {
		return err
	}
	var key struct {
		PublicKey string `json:"public_key"`
	}
	if err := json.Unmarshal(answer, &key); err != nil || key.PublicKey == "" {
		return fmt.Errorf("devseed: fleet control showed no signing key: %s", answer)
	}
	return os.WriteFile(OperatorKeyFile(stateDir), []byte(key.PublicKey+"\n"), 0o644)
}

// writeCredential keeps the credential from a ServerCredential answer. The
// file is readable, since Compose mounts it into the agent's container with
// its own mode; the state folder keeps it private on the host.
func writeCredential(stateDir, server string, answer []byte) error {
	var issued struct {
		Credential string `json:"credential"`
	}
	if err := json.Unmarshal(answer, &issued); err != nil || issued.Credential == "" {
		return fmt.Errorf("devseed: fleet control issued %s no credential: %s", server, answer)
	}
	return os.WriteFile(CredentialFile(stateDir, server), []byte(issued.Credential+"\n"), 0o644)
}

type api struct {
	client *http.Client
	base   string
	token  string
}

func (a api) call(ctx context.Context, method, path string, body any, want ...int) (int, error) {
	status, _, err := a.do(ctx, method, path, body, want...)
	return status, err
}

func (a api) body(ctx context.Context, method, path string, body any, want ...int) ([]byte, error) {
	_, answer, err := a.do(ctx, method, path, body, want...)
	return answer, err
}

func (a api) do(ctx context.Context, method, path string, body any, want ...int) (int, []byte, error) {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, payload)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	for _, w := range want {
		if resp.StatusCode == w {
			return resp.StatusCode, answer, nil
		}
	}
	return resp.StatusCode, answer, fmt.Errorf("devseed: %s %s answered %d: %s", method, path, resp.StatusCode, answer)
}
