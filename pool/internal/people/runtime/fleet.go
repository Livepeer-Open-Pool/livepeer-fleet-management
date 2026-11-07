package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

// Fleet registers members' servers with fleet control through its Control
// API, with the operator's token the pool holds. Each answer is decoded with
// its contract. The credential fleet control issues a new server is never
// kept or logged: the member takes their own later, which replaces it.
type Fleet struct {
	API   string // such as https://fleet.example.com
	Token string
	HTTP  *http.Client
}

// do sends body, when there is one, and answers fleet control's status and
// answer, or an error when it could not be reached.
func (f Fleet) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var in io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		in = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(f.API, "/")+path, in)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+f.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := f.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("fleet control: %w", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return 0, nil, fmt.Errorf("fleet control: %w", err)
	}
	return res.StatusCode, data, nil
}

// unexpected describes an answer fleet control should not have given.
func unexpected(what string, status int, data []byte) error {
	var refusal contracts.Error
	if json.Unmarshal(data, &refusal) == nil {
		return fmt.Errorf("fleet control, %s: %d: %s", what, status, refusal.Error)
	}
	return fmt.Errorf("fleet control, %s: %d", what, status)
}

// Deployments answers the ids of the deployments fleet control has.
func (f Fleet) Deployments(ctx context.Context) ([]string, error) {
	status, data, err := f.do(ctx, http.MethodGet, "/v1/deployments", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, unexpected("its deployments", status, data)
	}
	var list contracts.DeploymentList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("fleet control, its deployments: %w", err)
	}
	ids := make([]string, len(list.Deployments))
	for i, d := range list.Deployments {
		ids[i] = d.ID
	}
	return ids, nil
}

// AddServer registers a server, owned by owner, with deployments assigned:
// types.ErrServerExists when fleet control has one with this id, and a
// types.Refusal, with fleet control's reason, when it will not take it.
func (f Fleet) AddServer(ctx context.Context, id, owner string, deployments []string) error {
	if deployments == nil {
		deployments = []string{}
	}
	status, data, err := f.do(ctx, http.MethodPost, "/v1/servers",
		contracts.NewServer{ID: id, OwnerID: owner, Deployments: deployments})
	if err != nil {
		return err
	}
	switch status {
	case http.StatusCreated:
		return nil // the credential in data is dropped here, unread
	case http.StatusConflict:
		return types.ErrServerExists
	case http.StatusBadRequest:
		var refusal contracts.Error
		if json.Unmarshal(data, &refusal) == nil {
			return types.Refusal{Reason: refusal.Error}
		}
	}
	return unexpected("adding server "+id, status, data)
}

// ServerOwner answers who owns the server with this id.
func (f Fleet) ServerOwner(ctx context.Context, id string) (string, error) {
	s, err := f.Server(ctx, id)
	return s.OwnerID, err
}

// serverCall sends a request, with body unless it is nil, about the server
// with this id and decodes fleet control's 200 answer into out: a
// types.NotFound when it has no such server, or no such instance.
func (f Fleet) serverCall(ctx context.Context, method, id, path, what string, body, out any) error {
	status, data, err := f.do(ctx, method, "/v1/servers/"+url.PathEscape(id)+path, body)
	if err != nil {
		return err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		return types.NotFound{Reason: fmt.Sprintf("fleet control has no server %s", id)}
	default:
		return unexpected(what+" of server "+id, status, data)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("fleet control, %s of server %s: %w", what, id, err)
	}
	return nil
}

// Server answers the server with this id as fleet control sees it now.
func (f Fleet) Server(ctx context.Context, id string) (contracts.Server, error) {
	var s contracts.Server
	err := f.serverCall(ctx, http.MethodGet, id, "", "the state", nil, &s)
	return s, err
}

// TestResults answers the server's latest test results, newest first.
func (f Fleet) TestResults(ctx context.Context, id string) (contracts.TestResultList, error) {
	var list contracts.TestResultList
	err := f.serverCall(ctx, http.MethodGet, id, "/test-results", "the test results", nil, &list)
	return list, err
}

// ReplaceCredential has fleet control issue the server a new credential and
// answers it, with the command that starts the fleet agent with it; the old
// one stops working, and a server connected with it is disconnected.
func (f Fleet) ReplaceCredential(ctx context.Context, id string) (credential, command string, err error) {
	var c contracts.ServerCredential
	err = f.serverCall(ctx, http.MethodPost, id, "/credential", "a new credential", nil, &c)
	return c.Credential, c.AgentCommand, err
}

// Instances answers the server's instances, and whether each is held, and
// why.
func (f Fleet) Instances(ctx context.Context, id string) ([]types.Instance, error) {
	s, err := f.Server(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]types.Instance, len(s.Instances))
	for i, in := range s.Instances {
		out[i] = types.Instance{Deployment: in.DeploymentID, Held: in.Hold, Reason: in.Reason}
	}
	return out, nil
}

// HoldOut holds the instance out of rotation, giving reason as why.
func (f Fleet) HoldOut(ctx context.Context, id, deployment, reason string) error {
	var in contracts.Instance
	return f.serverCall(ctx, http.MethodPut, id, "/instances/"+url.PathEscape(deployment)+"/hold", "holding an instance",
		contracts.InstanceHold{Rotation: "out", Reason: reason}, &in)
}

// Release releases the instance's hold, so that its tests move it again.
func (f Fleet) Release(ctx context.Context, id, deployment string) error {
	var in contracts.Instance
	return f.serverCall(ctx, http.MethodDelete, id, "/instances/"+url.PathEscape(deployment)+"/hold", "releasing an instance",
		nil, &in)
}

// Retire retires the server: it finishes its sessions, then fleet control
// removes it.
func (f Fleet) Retire(ctx context.Context, id string) error {
	var s contracts.Server
	return f.serverCall(ctx, http.MethodPost, id, "/retire", "retiring", struct{}{}, &s)
}

// AssignDeployments replaces the deployments the server runs.
func (f Fleet) AssignDeployments(ctx context.Context, id string, deployments []string) error {
	var s contracts.Server
	return f.serverCall(ctx, http.MethodPut, id, "/deployments", "assigning deployments", contracts.ServerDeployments{Deployments: deployments}, &s)
}

// CapInstance caps the sessions the server's instance of a deployment takes;
// 0 gives it its deployment's capacity.
func (f Fleet) CapInstance(ctx context.Context, id, deployment string, capacity int) error {
	var in contracts.Instance
	return f.serverCall(ctx, http.MethodPut, id, "/instances/"+url.PathEscape(deployment)+"/capacity", "capping an instance",
		contracts.InstanceCapacity{Capacity: int64(capacity)}, &in)
}
