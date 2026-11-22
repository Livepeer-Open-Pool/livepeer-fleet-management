package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// sortable is how received_at is written: fixed width in UTC, so that text
// order is time order and pruning can compare text.
const sortable = "2006-01-02T15:04:05.000000000Z"

// ErrNotAssigned is the answer about an instance a server does not have.
var ErrNotAssigned = errors.New("this server is not assigned this deployment")

// instance reads one instance in tx: ErrNotFound when there is no such
// server, ErrNotAssigned when it is not assigned the deployment.
func instance(tx *sql.Tx, serverID, deploymentID string) (types.Instance, error) {
	in := types.Instance{DeploymentID: deploymentID}
	var since, leaving string
	err := tx.QueryRow(`SELECT rotation, hold, reason, failures, passes, deployed, upgrading_since, upgrade_revision,
		  leaving_since, leaving_revision, capacity
		FROM assignments WHERE server_id = ? AND deployment_id = ?`, serverID, deploymentID).Scan(
		&in.Rotation, &in.Hold, &in.Reason, &in.Failures, &in.Passes, &in.Deployed, &since, &in.UpgradeRevision,
		&leaving, &in.LeavingRevision, &in.Capacity)
	if errors.Is(err, sql.ErrNoRows) {
		if err := serverExists(tx, serverID); err != nil {
			return in, err
		}
		return in, ErrNotAssigned
	}
	if err != nil {
		return in, err
	}
	if in.UpgradingSince, err = parseOptional(since); err != nil {
		return in, err
	}
	in.LeavingSince, err = parseOptional(leaving)
	return in, err
}

func saveInstance(tx *sql.Tx, serverID string, in types.Instance) error {
	since := ""
	if in.Moving() {
		since = in.UpgradingSince.UTC().Format(sortable)
	}
	_, err := tx.Exec(`UPDATE assignments SET rotation = ?, hold = ?, reason = ?, failures = ?, passes = ?,
		  deployed = ?, upgrading_since = ?, upgrade_revision = ?, capacity = ?
		WHERE server_id = ? AND deployment_id = ?`, in.Rotation, in.Hold, in.Reason, in.Failures, in.Passes,
		in.Deployed, since, in.UpgradeRevision, in.Capacity, serverID, in.DeploymentID)
	return err
}

// ChangeInstance changes one instance with change, and raises the revision.
func (s *Store) ChangeInstance(ctx context.Context, serverID, deploymentID string, change func(types.Instance) types.Instance) (types.Instance, error) {
	var in types.Instance
	err := s.change(ctx, func(tx *sql.Tx) error {
		var err error
		if in, err = instance(tx, serverID, deploymentID); err != nil {
			return err
		}
		in = change(in)
		return saveInstance(tx, serverID, in)
	})
	return in, err
}

// RecordTestResult keeps a test result received at received, and moves its
// instance as count says. A result for an instance no server has, or one
// already kept, is not kept and moves nothing. The revision is raised when
// the instance's rotation changes, which is all relays need to hear of.
func (s *Store) RecordTestResult(ctx context.Context, r types.TestResult, received time.Time,
	count func(types.Instance) types.Instance) (moved bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		in, err := instance(tx, r.ServerID, r.DeploymentID)
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotAssigned) {
			return nil
		}
		if err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT OR IGNORE INTO test_results (id, server_id, deployment_id, at, ok, latency_ms, detail, received_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.ServerID, r.DeploymentID, r.At.UTC().Format(time.RFC3339Nano), r.OK,
			r.LatencyMs, r.Detail, received.UTC().Format(sortable))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err // already kept
		}
		after := count(in)
		if err := saveInstance(tx, r.ServerID, after); err != nil {
			return err
		}
		if moved = after.Rotation != in.Rotation; moved {
			_, err = tx.Exec(`UPDATE revision SET number = number + 1 WHERE id = 1`)
		}
		return err
	})
	return moved, err
}

// TestResults reads a server's latest test results, newest first.
func (s *Store) TestResults(ctx context.Context, serverID string, limit int) ([]types.TestResult, error) {
	out := []types.TestResult{}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := serverExists(tx, serverID); err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT id, server_id, deployment_id, at, ok, latency_ms, detail FROM test_results
			WHERE server_id = ? ORDER BY rowid DESC LIMIT ?`, serverID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r types.TestResult
			var at string
			if err := rows.Scan(&r.ID, &r.ServerID, &r.DeploymentID, &at, &r.OK, &r.LatencyMs, &r.Detail); err != nil {
				return err
			}
			if r.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// PruneTestResults removes the results received before a time.
func (s *Store) PruneTestResults(ctx context.Context, before time.Time) error {
	_, err := s.write.ExecContext(ctx, `DELETE FROM test_results WHERE received_at < ?`, before.UTC().Format(sortable))
	return err
}
