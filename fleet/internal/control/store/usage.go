package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// AppendUsage adds records to the usage log, each once: a record whose id
// the log has is skipped. It returns how many it added.
func (s *Store) AppendUsage(ctx context.Context, records []types.UsageRecord, received time.Time) (int, error) {
	added := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		for _, r := range records {
			data, err := json.Marshal(r)
			if err != nil {
				return err
			}
			// Checked first, not INSERT OR IGNORE: an ignored insert still uses
			// up a number, and the log's numbers would have gaps.
			var kept int
			if err := tx.QueryRow(`SELECT count(*) FROM usage_log WHERE record_id = ?`, r.RecordID).Scan(&kept); err != nil {
				return err
			}
			if kept > 0 {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO usage_log (record_id, record, received_at) VALUES (?, ?, ?)`,
				r.RecordID, string(data), received.UTC().Format(sortable)); err != nil {
				return err
			}
			added++
		}
		return nil
	})
	return added, err
}

// UsageAfter reads at most limit entries of the usage log numbered after
// after, oldest first.
func (s *Store) UsageAfter(ctx context.Context, after int64, limit int) ([]types.UsageEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq, record FROM usage_log WHERE seq > ? ORDER BY seq LIMIT ?`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.UsageEntry{}
	for rows.Next() {
		var e types.UsageEntry
		var data string
		if err := rows.Scan(&e.Seq, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &e.Record); err != nil {
			return nil, fmt.Errorf("usage entry %d: %w", e.Seq, err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
