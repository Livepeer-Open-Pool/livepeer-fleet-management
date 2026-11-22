package store

import (
	"context"
	"database/sql"
)

// tx runs fn in a transaction, committing if it returns nil.
func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	// An operator's change and the entry that records it are kept together.
	kept, err := keepAudit(ctx, tx)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	kept()
	return nil
}

// change runs fn in a transaction and raises the revision with it.
func (s *Store) change(ctx context.Context, fn func(*sql.Tx) error) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE revision SET number = number + 1 WHERE id = 1`)
		return err
	})
}

// Revision is raised by every change.
func (s *Store) Revision(ctx context.Context) (int64, error) {
	var n int64
	err := s.read.QueryRowContext(ctx, `SELECT number FROM revision WHERE id = 1`).Scan(&n)
	return n, err
}
