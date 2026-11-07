package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// reportTimeout bounds one report of test results.
const reportTimeout = 15 * time.Second

// ReportTestResults tells fleet control what the relay's tests found. Fleet
// control counts each result once, by its id, so a report may be sent again.
func (c *Control) ReportTestResults(ctx context.Context, results []types.TestResult) error {
	list := contracts.TestResultList{Results: make([]contracts.TestResult, 0, len(results))}
	for _, r := range results {
		list.Results = append(list.Results, contracts.TestResult{ID: r.ID, ServerID: r.ServerID, DeploymentID: r.DeploymentID,
			At: r.At.UTC().Format(time.RFC3339Nano), OK: r.OK, LatencyMs: r.LatencyMs, Detail: r.Detail})
	}
	body, err := json.Marshal(list)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.String()+"/v1/relay/test-results", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return refusal(resp.StatusCode, data)
}

// refusal is fleet control's answer other than success, as an error.
func refusal(status int, data []byte) error {
	var e contracts.Error
	if json.Unmarshal(data, &e) == nil {
		return fmt.Errorf("fleet control refused (%d): %s", status, e.Error)
	}
	return fmt.Errorf("fleet control answered %d", status)
}
