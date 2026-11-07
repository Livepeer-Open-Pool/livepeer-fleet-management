// Package store keeps the pool's people in the pool's database, beside the
// ledger: the terms, and with later work the applications and members. It
// applies its own migrations and tracks them in a table of its own, so it
// shares the file with the ledger without touching the ledger's tables.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

//go:embed migrations/*.sql
var migrations embed.FS

const stamp = "2006-01-02T15:04:05.000000000Z" // fixed width: text order is time order

// Store is the people's part of the pool's database. It is safe for
// concurrent use.
type Store struct{ db *sql.DB }

// Open opens the pool's database at path, creating it if need be, and
// applies the people's migrations it has not applied yet, each once, in
// order.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("people %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS people_migrations (name TEXT PRIMARY KEY)`); err != nil {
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
			if err := tx.QueryRow(`SELECT count(*) FROM people_migrations WHERE name = ?`, name).Scan(&done); err != nil || done > 0 {
				return err
			}
			body, err := migrations.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(string(body)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = tx.Exec(`INSERT INTO people_migrations (name) VALUES (?)`, name)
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

func latest(ctx context.Context, q querier, scope string) (types.Terms, bool, error) {
	t := types.Terms{Scope: scope}
	var published string
	err := q.QueryRowContext(ctx, `SELECT version, body, hash, published_at FROM terms WHERE scope = ? ORDER BY version DESC LIMIT 1`,
		scope).Scan(&t.Version, &t.Body, &t.Hash, &published)
	if errors.Is(err, sql.ErrNoRows) {
		return types.Terms{}, false, nil
	}
	if err != nil {
		return types.Terms{}, false, err
	}
	if t.PublishedAt, err = time.Parse(stamp, published); err != nil {
		return types.Terms{}, false, err
	}
	return t, true, nil
}

// TermsInForce are the latest terms of each scope published so far: the
// global ones first, then the region's own.
func (s *Store) TermsInForce(ctx context.Context) ([]types.Terms, error) {
	out := []types.Terms{}
	for _, scope := range []string{types.Global, types.Regional} {
		t, ok, err := latest(ctx, s.db, scope)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, t)
		}
	}
	return out, nil
}

// PublishTerms publishes body as the next version of the scope's terms, in
// force from at, and answers it. When body is the text already in force it
// changes nothing and answers that version. also, unless nil, runs in the
// same transaction when a version is published, so what it writes, such as
// an audit entry, commits only with it.
func (s *Store) PublishTerms(ctx context.Context, scope, body string, at time.Time,
	also func(*sql.Tx, types.Terms) error) (types.Terms, error) {
	var out types.Terms
	err := s.tx(ctx, func(tx *sql.Tx) error {
		current, ok, err := latest(ctx, tx, scope)
		if err != nil {
			return err
		}
		hash := types.Hash(body)
		if ok && current.Hash == hash {
			out = current
			return nil
		}
		out = types.Terms{Scope: scope, Version: current.Version + 1, Body: body, Hash: hash, PublishedAt: at.UTC()}
		if _, err = tx.ExecContext(ctx, `INSERT INTO terms (scope, version, body, hash, published_at) VALUES (?, ?, ?, ?, ?)`,
			out.Scope, out.Version, out.Body, out.Hash, out.PublishedAt.Format(stamp)); err != nil || also == nil {
			return err
		}
		return also(tx, out)
	})
	return out, err
}
