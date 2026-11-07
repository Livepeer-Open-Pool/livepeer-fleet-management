// Package store is the pool's ledger: the usage records it took from fleet
// control's log, each once and booked in a window, how far it has read the
// log, and which windows have closed. Booking and closing are transactions
// of their own, so nothing is booked in a window while it closes.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	stamp = "2006-01-02T15:04:05.000000000Z" // fixed width: text order is time order
	day   = "2006-01-02"
)

// Store is the ledger's database. It is safe for concurrent use.
type Store struct{ db *sql.DB }

// Open opens the ledger at path, creating it if need be, and applies the
// migrations it has not applied yet, each once, in order.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ledger %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS migrations (name TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		err := s.tx(context.Background(), func(tx *sql.Tx) error {
			var done int
			if err := tx.QueryRow(`SELECT count(*) FROM migrations WHERE name = ?`, name).Scan(&done); err != nil || done > 0 {
				return err
			}
			body, err := migrations.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(string(body)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = tx.Exec(`INSERT INTO migrations (name) VALUES (?)`, name)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Cursor is the number of the last entry of fleet control's usage log the
// ledger booked; 0 before the first.
func (s *Store) Cursor(ctx context.Context) (int64, error) {
	var after int64
	err := s.db.QueryRowContext(ctx, `SELECT after FROM feeds WHERE name = 'usage'`).Scan(&after)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return after, err
}

// Book keeps the records it has not kept yet, each in the window
// types.BookedIn gives it, and moves the cursor to nextAfter, never back, in
// one transaction. It answers how many records were new.
func (s *Store) Book(ctx context.Context, records []types.Usage, nextAfter int64) (int, error) {
	added := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		lastClosed, err := lastClosed(ctx, tx)
		if err != nil {
			return err
		}
		for _, u := range records {
			res, err := tx.ExecContext(ctx, `INSERT INTO usage (record_id, seq, kind, relay_id, server_id, deployment_id,
				owner_id, session_id, started_at, ended_at, duration_ms, requests, price_usd, price_unit, value_usd, window_start)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (record_id) DO NOTHING`,
				u.RecordID, u.Seq, u.Kind, u.RelayID, u.ServerID, u.DeploymentID, u.OwnerID, u.SessionID,
				u.StartedAt.UTC().Format(stamp), u.EndedAt.UTC().Format(stamp), u.DurationMs, u.Requests,
				u.PriceUSD, u.PriceUnit, u.ValueUSD, types.BookedIn(u.EndedAt, lastClosed).Start.Format(day))
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			added += int(n)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO feeds (name, after) VALUES ('usage', ?)
			ON CONFLICT (name) DO UPDATE SET after = max(after, excluded.after)`, nextAfter)
		return err
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// lastClosed is the latest window that has closed, or nil before the first.
func lastClosed(ctx context.Context, tx *sql.Tx) (*types.Window, error) {
	var start sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT max(start) FROM windows`).Scan(&start); err != nil || !start.Valid {
		return nil, err
	}
	t, err := time.Parse(day, start.String)
	if err != nil {
		return nil, err
	}
	w := types.WindowOf(t)
	return &w, nil
}

// Booked are the records booked in w, by the time they ended.
func (s *Store) Booked(ctx context.Context, w types.Window) ([]types.Usage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq, record_id, kind, relay_id, server_id, deployment_id, owner_id, session_id,
		started_at, ended_at, duration_ms, requests, price_usd, price_unit, value_usd
		FROM usage WHERE window_start = ? ORDER BY ended_at, record_id`, w.Start.Format(day))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.Usage
	for rows.Next() {
		var u types.Usage
		var started, ended string
		if err := rows.Scan(&u.Seq, &u.RecordID, &u.Kind, &u.RelayID, &u.ServerID, &u.DeploymentID, &u.OwnerID, &u.SessionID,
			&started, &ended, &u.DurationMs, &u.Requests, &u.PriceUSD, &u.PriceUnit, &u.ValueUSD); err != nil {
			return nil, err
		}
		if u.StartedAt, err = time.Parse(stamp, started); err != nil {
			return nil, err
		}
		if u.EndedAt, err = time.Parse(stamp, ended); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CloseWindow records that w closed at at. Inputs that ended in it, or in an
// earlier window, are booked in the window after it from then on.
func (s *Store) CloseWindow(ctx context.Context, w types.Window, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO windows (start, closed_at) VALUES (?, ?)`,
		w.Start.Format(day), at.UTC().Format(stamp))
	return err
}

// BookRedemptions keeps the redemptions it has not kept yet, by ticket, each
// in the window types.BookedIn gives it, in one transaction. It answers how
// many were new.
func (s *Store) BookRedemptions(ctx context.Context, rs []types.Redemption) (int, error) {
	added := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		lastClosed, err := lastClosed(ctx, tx)
		if err != nil {
			return err
		}
		for _, r := range rs {
			res, err := tx.ExecContext(ctx, `INSERT INTO redemptions (ticket_id, node_id, face_value_wei, sender, recipient,
				tx_hash, settled_at, window_start) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (ticket_id) DO NOTHING`,
				r.TicketID, r.NodeID, r.FaceValueWei, r.Sender, r.Recipient, r.TxHash, r.SettledAt.UTC().Format(stamp),
				types.BookedIn(r.SettledAt, lastClosed).Start.Format(day))
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			added += int(n)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// Redemptions are the redemptions booked in w, by the time they settled.
func (s *Store) Redemptions(ctx context.Context, w types.Window) ([]types.Redemption, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT ticket_id, node_id, face_value_wei, sender, recipient, tx_hash, settled_at
		FROM redemptions WHERE window_start = ? ORDER BY settled_at, ticket_id`, w.Start.Format(day))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.Redemption
	for rows.Next() {
		var r types.Redemption
		var settled string
		if err := rows.Scan(&r.TicketID, &r.NodeID, &r.FaceValueWei, &r.Sender, &r.Recipient, &r.TxHash, &settled); err != nil {
			return nil, err
		}
		if r.SettledAt, err = time.Parse(stamp, settled); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
