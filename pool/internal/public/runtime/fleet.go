package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/types"
)

// Fleet reads fleet control's deployments and servers with the pool's own
// operator token, and keeps only what the public view shows.
type Fleet struct {
	API   string // fleet control's Control API
	Token string
	HTTP  *http.Client
}

// Deployments answers fleet control's deployments, without their images or settings.
func (f Fleet) Deployments(ctx context.Context) ([]types.Deployment, error) {
	var list contracts.DeploymentList
	if err := f.get(ctx, "/v1/deployments", &list); err != nil {
		return nil, err
	}
	out := make([]types.Deployment, 0, len(list.Deployments))
	for _, d := range list.Deployments {
		out = append(out, types.Deployment{ID: d.ID, Capability: d.Capability, Mode: d.Mode, GPUs: d.GPUs, PriceUSD: d.PriceUSD,
			PriceUnit: d.PriceUnit})
	}
	return out, nil
}

// Servers answers each server's instances and rotation, and whether it is retiring.
func (f Fleet) Servers(ctx context.Context) ([]types.FleetServer, error) {
	var list contracts.ServerList
	if err := f.get(ctx, "/v1/servers", &list); err != nil {
		return nil, err
	}
	out := make([]types.FleetServer, 0, len(list.Servers))
	for _, s := range list.Servers {
		server := types.FleetServer{Retiring: s.Retiring}
		for _, i := range s.Instances {
			server.Instances = append(server.Instances, types.FleetInstance{DeploymentID: i.DeploymentID, Rotation: i.Rotation})
		}
		out = append(out, server)
	}
	return out, nil
}

func (f Fleet) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(f.API, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+f.Token)
	res, err := f.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s answered %d", path, res.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("GET %s: %w", path, err)
	}
	return nil
}
