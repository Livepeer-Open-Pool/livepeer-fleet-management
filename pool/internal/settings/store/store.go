// Package store keeps the pool's settings in the pool's database, beside
// the ledger and the people, tracking its migrations in a table of its own.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

//go:embed migrations/*.sql
var migrations embed.FS

const stamp = "2006-01-02T15:04:05.000000000Z"

// Store is the settings' part of the pool's database.
type Store struct{ db *sql.DB }

// Open opens the pool's database at path, applies the settings' migrations,
// and seeds the settings with first, at, unless they are there already.
func Open(path string, first types.Settings, at time.Time) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("settings %s: %w", path, err)
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO settings (id, commission, batches_need_approval, changed_at) VALUES (1, ?, ?, ?)`,
		first.Commission, first.BatchesNeedApproval, at.UTC().Format(stamp)); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("settings %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS settings_migrations (name TEXT PRIMARY KEY)`); err != nil {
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
			if err := tx.QueryRow(`SELECT count(*) FROM settings_migrations WHERE name = ?`, name).Scan(&done); err != nil || done > 0 {
				return err
			}
			body, err := migrations.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(string(body)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = tx.Exec(`INSERT INTO settings_migrations (name) VALUES (?)`, name)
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

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func current(ctx context.Context, q querier) (types.Settings, error) {
	var s types.Settings
	err := q.QueryRowContext(ctx, `SELECT commission, batches_need_approval FROM settings WHERE id = 1`).
		Scan(&s.Commission, &s.BatchesNeedApproval)
	return s, err
}

// Settings answers the settings in force.
func (s *Store) Settings(ctx context.Context) (types.Settings, error) { return current(ctx, s.db) }

// Change puts to in force at at, unless it is what is in force already, and
// says whether it changed anything. also runs in the same transaction, with
// the settings in force before, so what it writes, such as an audit entry,
// commits only with the change.
func (s *Store) Change(ctx context.Context, to types.Settings, at time.Time, also func(*sql.Tx, types.Settings) error) (bool, error) {
	changed := false
	err := s.tx(ctx, func(tx *sql.Tx) error {
		was, err := current(ctx, tx)
		if err != nil || was == to {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET commission = ?, batches_need_approval = ?, changed_at = ? WHERE id = 1`,
			to.Commission, to.BatchesNeedApproval, at.UTC().Format(stamp)); err != nil {
			return err
		}
		changed = true
		return also(tx, was)
	})
	return changed && err == nil, err
}
