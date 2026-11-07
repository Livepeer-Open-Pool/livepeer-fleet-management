// Package store keeps the pool's payouts in the pool's database, beside the
// ledger whose batches they pay, tracking its migrations in a table of its
// own.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
)

//go:embed migrations/*.sql
var migrations embed.FS

const (
	stamp = "2006-01-02T15:04:05.000000000Z" // fixed width: text order is time order
	day   = "2006-01-02"
)

// Store is the payouts' part of the pool's database.
type Store struct{ db *sql.DB }

// Open opens the pool's database at path and applies the payouts'
// migrations it has not applied yet.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("payouts %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS payouts_migrations (name TEXT PRIMARY KEY)`); err != nil {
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
			if err := tx.QueryRow(`SELECT count(*) FROM payouts_migrations WHERE name = ?`, name).Scan(&done); err != nil || done > 0 {
				return err
			}
			body, err := migrations.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(string(body)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = tx.Exec(`INSERT INTO payouts_migrations (name) VALUES (?)`, name)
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

// LastPayout answers the Monday of the latest week with a payout; ok is
// false before the first.
func (s *Store) LastPayout(ctx context.Context) (time.Time, bool, error) {
	var start sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT MAX(window_start) FROM payouts`).Scan(&start); err != nil || !start.Valid {
		return time.Time{}, false, err
	}
	t, err := time.Parse(day, start.String)
	return t, err == nil, err
}

// AddPayout keeps a week's payout and its lines. A second payout for the
// same week is a types.Conflict.
func (s *Store) AddPayout(ctx context.Context, p types.Payout) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO payouts (window_start, status, payable_wei, created_at) VALUES (?, ?, ?, ?)`,
			p.WindowStart.UTC().Format(day), p.Status, p.PayableWei, p.CreatedAt.UTC().Format(stamp))
		var e *sqlite.Error
		if errors.As(err, &e) && (e.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY || e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE) {
			return types.Conflict{Reason: fmt.Sprintf("the week of %s has a payout already", p.WindowStart.Format(day))}
		}
		if err != nil {
			return err
		}
		for _, l := range p.Lines {
			if _, err := tx.ExecContext(ctx, `INSERT INTO payout_lines (window_start, owner_id, member_id, display_name, address,
				amount_wei, state, reason, set_by_operator) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, p.WindowStart.UTC().Format(day),
				l.OwnerID, l.MemberID, l.DisplayName, l.Address, l.AmountWei, l.State, l.Reason, l.SetByOperator); err != nil {
				return err
			}
		}
		return nil
	})
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func read(ctx context.Context, q querier, start string) (types.Payout, error) {
	var p types.Payout
	var created string
	var approved, paid sql.NullString
	err := q.QueryRowContext(ctx, `SELECT window_start, status, payable_wei, created_at, approved_at, approved_by, paid_at, problem
		FROM payouts WHERE window_start = ?`, start).Scan(&start, &p.Status, &p.PayableWei, &created, &approved, &p.ApprovedBy, &paid,
		&p.Problem)
	if errors.Is(err, sql.ErrNoRows) {
		return p, types.NotFound{Reason: fmt.Sprintf("the week of %s has no payout", start)}
	}
	if err != nil {
		return p, err
	}
	if p.WindowStart, err = time.Parse(day, start); err != nil {
		return p, err
	}
	if p.CreatedAt, err = time.Parse(stamp, created); err != nil {
		return p, err
	}
	for _, t := range []struct {
		text sql.NullString
		to   *time.Time
	}{{approved, &p.ApprovedAt}, {paid, &p.PaidAt}} {
		if t.text.Valid {
			if *t.to, err = time.Parse(stamp, t.text.String); err != nil {
				return p, err
			}
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT l.owner_id, l.member_id, l.display_name, l.address, l.amount_wei, l.state, l.reason,
		l.set_by_operator, COALESCE(p.state, 'none'),
		COALESCE(NULLIF(p.tx_hash, ''), (SELECT t.hash FROM payment_txs t WHERE t.window_start = l.window_start
			AND t.owner_id = l.owner_id ORDER BY t.signed_at DESC, t.rowid DESC LIMIT 1), ''), COALESCE(p.problem, '')
		FROM payout_lines l LEFT JOIN payments p ON p.window_start = l.window_start AND p.owner_id = l.owner_id
		WHERE l.window_start = ? ORDER BY l.owner_id`, start)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var l types.Line
		if err := rows.Scan(&l.OwnerID, &l.MemberID, &l.DisplayName, &l.Address, &l.AmountWei, &l.State, &l.Reason,
			&l.SetByOperator, &l.Payment, &l.TxHash, &l.Problem); err != nil {
			return p, err
		}
		p.Lines = append(p.Lines, l)
	}
	return p, rows.Err()
}

// Payout answers the payout of the week starting start, or a
// types.NotFound.
func (s *Store) Payout(ctx context.Context, start time.Time) (types.Payout, error) {
	return read(ctx, s.db, start.UTC().Format(day))
}

// Payouts answers every payout, newest first.
func (s *Store) Payouts(ctx context.Context) ([]types.Payout, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT window_start FROM payouts ORDER BY window_start DESC`)
	if err != nil {
		return nil, err
	}
	var starts []string
	for rows.Next() {
		var start string
		if err := rows.Scan(&start); err != nil {
			rows.Close()
			return nil, err
		}
		starts = append(starts, start)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []types.Payout{}
	for _, start := range starts {
		p, err := read(ctx, s.db, start)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// waiting checks, within tx, that the payout of the week starting start
// waits for approval: a types.NotFound or a types.Conflict otherwise.
func waiting(ctx context.Context, tx *sql.Tx, start string) error {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM payouts WHERE window_start = ?`, start).Scan(&status)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return types.NotFound{Reason: fmt.Sprintf("the week of %s has no payout", start)}
	case err != nil:
		return err
	case status == types.Approved:
		return types.Conflict{Reason: fmt.Sprintf("the payout of the week of %s is approved, so its lines are fixed", start)}
	case status != types.Waiting:
		return types.Conflict{Reason: fmt.Sprintf("the payout of the week of %s pays no one", start)}
	}
	return nil
}

// SetLine sets an owner's line in a payout waiting for approval to state,
// as the operator's choice, which approval keeps. also, unless nil, runs in
// the same transaction.
func (s *Store) SetLine(ctx context.Context, start time.Time, owner, state, reason string, also func(*sql.Tx) error) (types.Payout, error) {
	var out types.Payout
	week := start.UTC().Format(day)
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := waiting(ctx, tx, week); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE payout_lines SET state = ?, reason = ?, set_by_operator = 1
			WHERE window_start = ? AND owner_id = ?`, state, reason, week, owner)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			return types.NotFound{Reason: fmt.Sprintf("the payout of the week of %s has no line for %s", week, owner)}
		}
		if also != nil {
			if err := also(tx); err != nil {
				return err
			}
		}
		out, err = read(ctx, tx, week)
		return err
	})
	return out, err
}

// Approve approves a payout waiting for approval, for by, at at. Each line
// the operator did not choose takes its state and reason from decisions, by
// owner; the operator's choices are kept. also, unless nil, runs in the
// same transaction.
func (s *Store) Approve(ctx context.Context, start time.Time, decisions map[string]types.Line, by string, at time.Time,
	also func(*sql.Tx) error) (types.Payout, error) {
	var out types.Payout
	week := start.UTC().Format(day)
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := waiting(ctx, tx, week); err != nil {
			return err
		}
		for owner, d := range decisions {
			if _, err := tx.ExecContext(ctx, `UPDATE payout_lines SET state = ?, reason = ?
				WHERE window_start = ? AND owner_id = ? AND set_by_operator = 0`, d.State, d.Reason, week, owner); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payouts SET status = ?, approved_at = ?, approved_by = ? WHERE window_start = ?`,
			types.Approved, at.UTC().Format(stamp), strings.TrimSpace(by), week); err != nil {
			return err
		}
		// Each included line is now a payment, in line to be paid.
		if _, err := tx.ExecContext(ctx, `INSERT INTO payments (window_start, owner_id, state)
			SELECT window_start, owner_id, ? FROM payout_lines WHERE window_start = ? AND state = ?`,
			types.ToPay, week, types.Included); err != nil {
			return err
		}
		if also != nil {
			if err := also(tx); err != nil {
				return err
			}
		}
		var err error
		out, err = read(ctx, tx, week)
		return err
	})
	return out, err
}
