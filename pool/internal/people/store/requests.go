package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

// AddServerRequest keeps a member's pending request for a server. A second
// waiting request for one of the member's labels is a types.Conflict,
// refused by the database.
func (s *Store) AddServerRequest(ctx context.Context, r types.ServerRequest) error {
	_, err := s.write.ExecContext(ctx, `INSERT INTO server_requests (id, member_id, label, gpus, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, r.ID, r.MemberID, r.Server.Label, mustJSON(toStoredGPUs(r.Server.GPUs)), types.Pending,
		r.CreatedAt.UTC().Format(stamp))
	if unique(err, "server_requests.label") {
		return types.Conflict{Reason: fmt.Sprintf("you have asked for a server labelled %q already", r.Server.Label)}
	}
	return err
}

const requestColumns = `id, member_id, label, gpus, status, reason, server_id, created_at, decided_at`

func scanRequest(row scanner) (types.ServerRequest, error) {
	var r types.ServerRequest
	var gpus, created string
	var serverID, decided sql.NullString
	if err := row.Scan(&r.ID, &r.MemberID, &r.Server.Label, &gpus, &r.Status, &r.Reason, &serverID, &created, &decided); err != nil {
		return r, err
	}
	var stored []storedGPU
	if err := json.Unmarshal([]byte(gpus), &stored); err != nil {
		return r, err
	}
	r.Server.GPUs, r.ServerID = fromStoredGPUs(stored), serverID.String
	var err error
	if r.CreatedAt, err = time.Parse(stamp, created); err != nil {
		return r, err
	}
	if decided.Valid {
		r.DecidedAt, err = time.Parse(stamp, decided.String)
	}
	return r, err
}

// ServerRequest answers one request for a server, or a types.NotFound.
func (s *Store) ServerRequest(ctx context.Context, id string) (types.ServerRequest, error) {
	r, err := scanRequest(s.read.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM server_requests WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, types.NotFound{Reason: fmt.Sprintf("no request for a server has the id %s", id)}
	}
	return r, err
}

// ServerRequests answers requests for servers, newest first, of a status and
// from a member when they are not empty.
func (s *Store) ServerRequests(ctx context.Context, status, memberID string) ([]types.ServerRequest, error) {
	query, args := `SELECT `+requestColumns+` FROM server_requests WHERE 1 = 1`, []any{}
	if status != "" {
		query, args = query+` AND status = ?`, append(args, status)
	}
	if memberID != "" {
		query, args = query+` AND member_id = ?`, append(args, memberID)
	}
	rows, err := s.read.QueryContext(ctx, query+` ORDER BY created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.ServerRequest{}
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ApproveServerRequest approves a pending request and adds the server it
// asks for as the member's next, registering, with deployments assigned,
// all at once. A label the member has a server for already is a
// types.Conflict, refused by the database, and then nothing changes.
//
// also, unless nil, runs in the same transaction, given the new server's id.
func (s *Store) ApproveServerRequest(ctx context.Context, id string, deployments []string, at time.Time,
	also func(*sql.Tx, string) error) (types.MemberServer, error) {
	var serverID string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := decide(ctx, tx, "server_requests", "request for a server", id, types.Approved, "", at); err != nil {
			return err
		}
		var memberID, label, gpus string
		var next int
		if err := tx.QueryRowContext(ctx, `SELECT r.member_id, r.label, r.gpus,
			(SELECT COALESCE(MAX(position), 0) + 1 FROM member_servers WHERE member_id = r.member_id)
			FROM server_requests r WHERE r.id = ?`, id).Scan(&memberID, &label, &gpus, &next); err != nil {
			return err
		}
		if deployments == nil {
			deployments = []string{}
		}
		serverID = types.ServerID(memberID, next)
		_, err := tx.ExecContext(ctx, `INSERT INTO member_servers (id, member_id, position, label, gpus, deployments, registration)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, serverID, memberID, next, label, gpus, mustJSON(deployments), types.Registering)
		if unique(err, "member_servers.label") {
			return types.Conflict{Reason: fmt.Sprintf("the member has a server labelled %q already", label)}
		}
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE server_requests SET server_id = ? WHERE id = ?`, serverID, id); err != nil || also == nil {
			return err
		}
		return also(tx, serverID)
	})
	if err != nil {
		return types.MemberServer{}, err
	}
	return s.Server(ctx, serverID)
}

// DeclineServerRequest turns a pending request down for reason.
//
// also, unless nil, runs in the same transaction.
func (s *Store) DeclineServerRequest(ctx context.Context, id, reason string, at time.Time, also func(*sql.Tx) error) (types.ServerRequest, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := decide(ctx, tx, "server_requests", "request for a server", id, types.Declined, reason, at); err != nil || also == nil {
			return err
		}
		return also(tx)
	})
	if err != nil {
		return types.ServerRequest{}, err
	}
	return s.ServerRequest(ctx, id)
}

// Server answers one member's server, or a types.NotFound.
func (s *Store) Server(ctx context.Context, id string) (types.MemberServer, error) {
	servers, err := s.servers(ctx, `id = ?`, id)
	if err != nil {
		return types.MemberServer{}, err
	}
	if len(servers) == 0 {
		return types.MemberServer{}, types.NotFound{Reason: fmt.Sprintf("no member's server has the id %s", id)}
	}
	return servers[0], nil
}
