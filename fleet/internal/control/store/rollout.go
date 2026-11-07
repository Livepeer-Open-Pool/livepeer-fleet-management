package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// HoldForRollout takes an instance out of rotation and holds it there while
// a rollout moves it, remembering when, and the revision this raises.
func (s *Store) HoldForRollout(ctx context.Context, serverID, deploymentID, reason string, at time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`UPDATE assignments SET rotation = ?, hold = 1, reason = ?, upgrading_since = ?,
			  upgrade_revision = (SELECT number + 1 FROM revision WHERE id = 1)
			WHERE server_id = ? AND deployment_id = ?`, types.OutOfIt, reason, at.UTC().Format(sortable), serverID, deploymentID))
	})
}

// DeploySpec gives an instance's server spec, the deployment's current one.
// One a rollout is moving goes on probation, released, so that its test
// puts it back in rotation.
func (s *Store) DeploySpec(ctx context.Context, serverID, deploymentID, spec string, moving bool, reason string) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		if !moving {
			return affected(tx.Exec(`UPDATE assignments SET deployed = ? WHERE server_id = ? AND deployment_id = ?`,
				spec, serverID, deploymentID))
		}
		return affected(tx.Exec(`UPDATE assignments SET deployed = ?, rotation = ?, hold = 0, reason = ?, failures = 0, passes = 0
			WHERE server_id = ? AND deployment_id = ?`, spec, types.Probation, reason, serverID, deploymentID))
	})
}

// FinishMove ends a rollout's move of an instance. Relays need not hear of
// it, so the revision stays.
func (s *Store) FinishMove(ctx context.Context, serverID, deploymentID string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`UPDATE assignments SET upgrading_since = '', upgrade_revision = 0
			WHERE server_id = ? AND deployment_id = ?`, serverID, deploymentID))
	})
}
