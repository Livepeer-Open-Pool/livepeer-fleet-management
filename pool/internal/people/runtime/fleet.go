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
	status, data, err := f.do(ctx, http.MethodGet, "/v1/servers/"+url.PathEscape(id), nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", unexpected("server "+id, status, data)
	}
	var s contracts.Server
	if err := json.Unmarshal(data, &s); err != nil {
		return "", fmt.Errorf("fleet control, server %s: %w", id, err)
	}
	return s.OwnerID, nil
}
