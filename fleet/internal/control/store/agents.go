package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// AgentMoves are the moves of servers' agents to a new image, under way or
// given up on, by server.
func (s *Store) AgentMoves(ctx context.Context) (map[string]types.AgentMove, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT server_id, image, since, revision, offered, released, gave_up_at, warned FROM agent_moves`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	moves := map[string]types.AgentMove{}
	for rows.Next() {
		var m types.AgentMove
		var since, gaveUp string
		if err := rows.Scan(&m.ServerID, &m.Image, &since, &m.Revision, &m.Offered, &m.Released, &gaveUp, &m.Warned); err != nil {
			return nil, err
		}
		if m.Since, err = parseOptional(since); err != nil {
			return nil, err
		}
		if m.GaveUpAt, err = parseOptional(gaveUp); err != nil {
			return nil, err
		}
		moves[m.ServerID] = m
	}
	return moves, rows.Err()
}

// HoldForAgent takes every instance of a server out of rotation and holds
// it there, saying why, so that the server empties before its agent moves
// to image; and remembers the move, with the revision this raises. An
// instance someone already holds, or one leaving, is left as it is.
func (s *Store) HoldForAgent(ctx context.Context, serverID, image, reason string, at time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE assignments SET rotation = ?, hold = 1, reason = ?
			WHERE server_id = ? AND hold = 0 AND leaving_revision = 0`, types.OutOfIt, reason, serverID); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT OR REPLACE INTO agent_moves (server_id, image, since, revision, offered, released, gave_up_at, warned)
			VALUES (?, ?, ?, (SELECT number + 1 FROM revision WHERE id = 1), 0, 0, '', 0)`, serverID, image, at.UTC().Format(sortable))
		return err
	})
}

// WarnAgentMove remembers that a server's move was said to be slow. Relays
// need not hear of it, so the revision stays.
func (s *Store) WarnAgentMove(ctx context.Context, serverID string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`UPDATE agent_moves SET warned = 1 WHERE server_id = ?`, serverID))
	})
}

// OfferAgent has a server's signed desired state name the image its agent
// is to run, from at.
func (s *Store) OfferAgent(ctx context.Context, serverID string, at time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`UPDATE agent_moves SET offered = 1, since = ? WHERE server_id = ?`, at.UTC().Format(sortable), serverID))
	})
}

// release lets go the instances a move holds, which are those still held for
// held's reason: they go on probation, for their tests to put them back,
// saying after.
func release(tx *sql.Tx, serverID, held, after string) error {
	_, err := tx.Exec(`UPDATE assignments SET rotation = ?, hold = 0, reason = ?, failures = 0, passes = 0
		WHERE server_id = ? AND hold = 1 AND reason = ?`, types.Probation, after, serverID, held)
	return err
}

// ReleaseForAgent lets go, at at, the instances of a server whose agent
// came back with its image; the move goes on until they are back in
// rotation, and its state no longer names the image.
func (s *Store) ReleaseForAgent(ctx context.Context, serverID, held, after string, at time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		if err := release(tx, serverID, held, after); err != nil {
			return err
		}
		return affected(tx.Exec(`UPDATE agent_moves SET released = 1, offered = 0, since = ? WHERE server_id = ?`,
			at.UTC().Format(sortable), serverID))
	})
}

// FinishAgentMove ends a server's agent's move, letting go any instance it
// still holds. The move is forgotten, or, given up on at gaveUp, kept so
// that it is not tried again at once.
func (s *Store) FinishAgentMove(ctx context.Context, serverID, held, after string, gaveUp time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		if err := release(tx, serverID, held, after); err != nil {
			return err
		}
		if gaveUp.IsZero() {
			return affected(tx.Exec(`DELETE FROM agent_moves WHERE server_id = ?`, serverID))
		}
		return affected(tx.Exec(`UPDATE agent_moves SET offered = 0, gave_up_at = ? WHERE server_id = ?`,
			gaveUp.UTC().Format(sortable), serverID))
	})
}
