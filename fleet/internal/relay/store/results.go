package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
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
	return c.post(ctx, "/v1/relay/test-results", list)
}

// ReportStatus tells fleet control which servers are connected to this
// relay, with their sessions, as of the catalog revision it serves.
func (c *Control) ReportStatus(ctx context.Context, relayID string, revision int64, servers []types.ServerStatus) error {
	status := contracts.RelayStatus{RelayID: relayID, Revision: revision, Servers: make([]contracts.ServerStatus, 0, len(servers))}
	for _, s := range servers {
		server := contracts.ServerStatus{ServerID: s.ServerID, Sessions: int64(s.Sessions), Instances: []contracts.InstanceStatus{},
			AgentImage: s.AgentImage}
		for deployment, sessions := range s.Instances {
			server.Instances = append(server.Instances, contracts.InstanceStatus{DeploymentID: deployment, Sessions: int64(sessions)})
		}
		slices.SortFunc(server.Instances, func(a, b contracts.InstanceStatus) int { return strings.Compare(a.DeploymentID, b.DeploymentID) })
		status.Servers = append(status.Servers, server)
	}
	return c.post(ctx, "/v1/relay/status", status)
}

// ReportUsage delivers usage records to fleet control's usage log, which
// keeps a record delivered twice once.
func (c *Control) ReportUsage(ctx context.Context, records []types.UsageRecord) error {
	report := contracts.UsageReport{Records: make([]contracts.UsageRecord, 0, len(records))}
	for _, r := range records {
		report.Records = append(report.Records, contracts.UsageRecord{RecordID: r.RecordID, Kind: r.Kind, RelayID: r.RelayID,
			ServerID: r.ServerID, DeploymentID: r.DeploymentID, OwnerID: r.OwnerID, SessionID: r.SessionID, StartedAt: r.StartedAt,
			EndedAt: r.EndedAt, DurationMs: r.DurationMs, Requests: r.Requests, PriceUSD: r.PriceUSD, PriceUnit: r.PriceUnit,
			ValueUSD: r.ValueUSD})
	}
	return c.post(ctx, "/v1/relay/usage", report)
}

// post sends body to fleet control as JSON, with the relays' token, and
// wants 204 back.
func (c *Control) post(ctx context.Context, path string, body any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.String()+path, bytes.NewReader(data))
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
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return refusal(resp.StatusCode, answer)
}

// refusal is fleet control's answer other than success, as an error.
func refusal(status int, data []byte) error {
	var e contracts.Error
	if json.Unmarshal(data, &e) == nil {
		return fmt.Errorf("fleet control refused (%d): %s", status, e.Error)
	}
	return fmt.Errorf("fleet control answered %d", status)
}
