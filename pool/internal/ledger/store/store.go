// Package store is the pool's ledger: the usage records it took from fleet
// control's log, each once and booked in a window, how far it has read the
// log, and which windows have closed. Booking and closing are transactions
// of their own, so nothing is booked in a window while it closes.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"sort"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

// Errors the store answers with.
var (
	ErrClosed    = errors.New("the window has already closed")
	ErrNotClosed = errors.New("the window has not closed")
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

// CloseWindow closes w at at, in one transaction: it reads the pot booked in
// w, with the pot carried in from the window before, and the usage booked in
// w; writes the batch types.Settle gives at commission; and marks w closed,
// so what arrives from then on is booked in the next window. Bookings wait
// for it, and it for them, so nothing is booked between its reads and its
// close. It closes only the first window not closed yet, once:
// ErrClosed when w has closed already.
func (s *Store) CloseWindow(ctx context.Context, w types.Window, at time.Time, commission string) (types.Batch, error) {
	var b types.Batch
	err := s.tx(ctx, func(tx *sql.Tx) error {
		last, err := lastClosed(ctx, tx)
		if err != nil {
			return err
		}
		if last != nil && !w.Start.After(last.Start) {
			return fmt.Errorf("%w: %s", ErrClosed, w.Start.Format(day))
		}
		if last != nil && !w.Start.Equal(last.End) {
			return fmt.Errorf("the window from %s must close before the one from %s", last.End.Format(day), w.Start.Format(day))
		}
		redeemed, err := sumWei(ctx, tx, w)
		if err != nil {
			return err
		}
		carriedIn := "0"
		if last != nil {
			if err := tx.QueryRowContext(ctx, `SELECT carried_out_wei FROM batches WHERE window_start = ?`,
				last.Start.Format(day)).Scan(&carriedIn); err != nil && err != sql.ErrNoRows {
				return err
			}
		}
		usage, err := usageByOwner(ctx, tx, w)
		if err != nil {
			return err
		}
		if b, err = types.Settle(redeemed, carriedIn, commission, usage); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO windows (start, closed_at) VALUES (?, ?)`,
			w.Start.Format(day), at.UTC().Format(stamp)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO batches (window_start, pot_wei, carried_in_wei, commission, commission_wei,
			payable_wei, usage_usd, remainder_wei, carried_out_wei) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, w.Start.Format(day),
			b.PotWei, b.CarriedInWei, b.Commission, b.CommissionWei, b.PayableWei, b.UsageUSD, b.RemainderWei, b.CarriedOutWei); err != nil {
			return err
		}
		for _, l := range b.Lines {
			if _, err := tx.ExecContext(ctx, `INSERT INTO batch_lines (window_start, owner_id, usage_usd, payment_wei, paid)
				VALUES (?, ?, ?, ?, ?)`, w.Start.Format(day), l.OwnerID, l.UsageUSD, l.PaymentWei, l.Paid); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return types.Batch{}, err
	}
	return b, nil
}

// sumWei is the face value of the redemptions booked in w, exactly.
func sumWei(ctx context.Context, tx *sql.Tx, w types.Window) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT face_value_wei FROM redemptions WHERE window_start = ?`, w.Start.Format(day))
	if err != nil {
		return "", err
	}
	defer rows.Close()
	total := new(big.Int)
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return "", err
		}
		n, ok := new(big.Int).SetString(v, 10)
		if !ok {
			return "", fmt.Errorf("a redemption's face value %q is not a whole number of wei", v)
		}
		total.Add(total, n)
	}
	return total.String(), rows.Err()
}

// usageByOwner is the usage booked in w, one entry per record; Settle adds
// each owner's up exactly.
func usageByOwner(ctx context.Context, tx *sql.Tx, w types.Window) ([]types.OwnerUsage, error) {
	rows, err := tx.QueryContext(ctx, `SELECT owner_id, value_usd FROM usage WHERE window_start = ?`, w.Start.Format(day))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.OwnerUsage
	for rows.Next() {
		var u types.OwnerUsage
		if err := rows.Scan(&u.OwnerID, &u.ValueUSD); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Batch is the batch a closed window wrote, and when it closed; ErrNotClosed
// when w has not closed.
func (s *Store) Batch(ctx context.Context, w types.Window) (types.Batch, time.Time, error) {
	var b types.Batch
	var closed string
	err := s.db.QueryRowContext(ctx, `SELECT b.pot_wei, b.carried_in_wei, b.commission, b.commission_wei, b.payable_wei,
		b.usage_usd, b.remainder_wei, b.carried_out_wei, w.closed_at FROM batches b JOIN windows w ON w.start = b.window_start
		WHERE b.window_start = ?`, w.Start.Format(day)).Scan(&b.PotWei, &b.CarriedInWei, &b.Commission, &b.CommissionWei,
		&b.PayableWei, &b.UsageUSD, &b.RemainderWei, &b.CarriedOutWei, &closed)
	if err == sql.ErrNoRows {
		return types.Batch{}, time.Time{}, ErrNotClosed
	}
	if err != nil {
		return types.Batch{}, time.Time{}, err
	}
	at, err := time.Parse(stamp, closed)
	if err != nil {
		return types.Batch{}, time.Time{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT owner_id, usage_usd, payment_wei, paid FROM batch_lines
		WHERE window_start = ? ORDER BY owner_id`, w.Start.Format(day))
	if err != nil {
		return types.Batch{}, time.Time{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var l types.Line
		if err := rows.Scan(&l.OwnerID, &l.UsageUSD, &l.PaymentWei, &l.Paid); err != nil {
			return types.Batch{}, time.Time{}, err
		}
		b.Lines = append(b.Lines, l)
	}
	return b, at, rows.Err()
}

// LastClosed is the latest window that has closed; ok is false before the
// first closes.
func (s *Store) LastClosed(ctx context.Context) (w types.Window, ok bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		last, err := lastClosed(ctx, tx)
		if last != nil {
			w, ok = *last, true
		}
		return err
	})
	return w, ok, err
}
