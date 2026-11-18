package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// RecordStatus keeps what a relay reported at seen: the servers connected to
// it now. A server it reported before and lists no longer has left it. A
// server fleet control does not have is ignored. It changes nothing relays
// serve, so the revision stays.
func (s *Store) RecordStatus(ctx context.Context, relayID string, revision int64, servers []types.ServerStatus, seen time.Time) error {
	listed := make([]string, 0, len(servers))
	for _, srv := range servers {
		listed = append(listed, srv.ServerID)
	}
	keep, err := json.Marshal(listed)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM server_status WHERE relay_id = ? AND server_id NOT IN (SELECT value FROM json_each(?))`,
			relayID, string(keep)); err != nil {
			return err
		}
		for _, srv := range servers {
			instances, err := json.Marshal(srv.Instances)
			if err != nil {
				return err
			}
			if srv.Instances == nil {
				instances = []byte("{}")
			}
			if _, err := tx.Exec(`INSERT INTO server_status (server_id, relay_id, sessions, revision, seen_at, instances, agent_image)
				SELECT ?, ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM servers WHERE id = ?)
				ON CONFLICT (server_id) DO UPDATE SET relay_id = excluded.relay_id, sessions = excluded.sessions,
				  revision = excluded.revision, seen_at = excluded.seen_at, instances = excluded.instances,
				  agent_image = excluded.agent_image`,
				srv.ServerID, relayID, srv.Sessions, revision, seen.UTC().Format(sortable), string(instances), srv.AgentImage, srv.ServerID); err != nil {
				return err
			}
		}
		return nil
	})
}

// Retire starts retiring a server at at: each of its instances is held out
// of rotation with reason, and the server remembers the revision this
// raises. A server already retiring is left as it is.
func (s *Store) Retire(ctx context.Context, id, reason string, at time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		var since int64
		err := tx.QueryRow(`SELECT retiring_revision FROM servers WHERE id = ?`, id).Scan(&since)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil || since > 0 {
			return err
		}
		if _, err := tx.Exec(`UPDATE assignments SET rotation = ?, hold = 1, reason = ? WHERE server_id = ?`,
			types.OutOfIt, reason, id); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE servers SET retiring_revision = (SELECT number + 1 FROM revision WHERE id = 1), retiring_at = ?
			WHERE id = ?`, at.UTC().Format(sortable), id)
		return err
	})
}

// RetiringServers reads the servers being retired.
func (s *Store) RetiringServers(ctx context.Context) ([]types.Server, error) {
	return s.servers(ctx, `WHERE s.retiring_revision > 0`)
}
