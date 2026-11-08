package store

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

// Charges reads what the node charged for runnerID's apps from its metrics
// endpoint at metricsURL.
func Charges(ctx context.Context, client *http.Client, metricsURL, runnerID string) (types.Charges, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metricsURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the node's metrics at %s answered %d", metricsURL, resp.StatusCode)
	}
	return types.ParseCharges(io.LimitReader(resp.Body, 64<<20), runnerID)
}
