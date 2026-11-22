package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// auditStamp is fixed in width, so that text order is time order.
const auditStamp = "2006-01-02T15:04:05.000000000Z"

// keepAudit writes the entry ctx carries, if it carries one not yet kept,
// within tx: the transaction that makes the change it records. It returns
// what to call once tx has committed.
func keepAudit(ctx context.Context, tx *sql.Tx) (kept func(), err error) {
	e, kept, ok := types.AuditToKeep(ctx)
	if !ok {
		return func() {}, nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_log (at, actor, action, subject, detail) VALUES (?, ?, ?, ?, ?)`,
		e.At.UTC().Format(auditStamp), e.Actor, e.Action, e.Subject, e.Detail)
	return kept, err
}

// AuditPage answers up to limit entries, newest first, older than before,
// or the newest when before is 0; and the before that reads the next page,
// or 0 when there is none.
func (s *Store) AuditPage(ctx context.Context, before int64, limit int) ([]types.AuditEntry, int64, error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := s.read.QueryContext(ctx, `SELECT seq, at, actor, action, subject, detail FROM audit_log WHERE seq < ?
		ORDER BY seq DESC LIMIT ?`, before, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []types.AuditEntry{}
	for rows.Next() {
		var e types.AuditEntry
		var at string
		if err := rows.Scan(&e.Seq, &at, &e.Actor, &e.Action, &e.Subject, &e.Detail); err != nil {
			return nil, 0, err
		}
		if e.At, err = time.Parse(auditStamp, at); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(out) == limit && out[len(out)-1].Seq > 1 {
		next = out[len(out)-1].Seq
	}
	return out, next, nil
}
