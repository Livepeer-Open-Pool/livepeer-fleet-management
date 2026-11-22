package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// AddOperator keeps a new operator, with their token's SHA-256.
func (s *Store) AddOperator(ctx context.Context, name, tokenSHA256 string, at time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRow(`SELECT count(*) FROM operators WHERE name = ?`, name).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			return ErrExists
		}
		_, err := tx.Exec(`INSERT INTO operators (name, token_sha256, created_at) VALUES (?, ?, ?)`,
			name, tokenSHA256, at.UTC().Format(time.RFC3339Nano))
		return err
	})
}

// RemoveOperator forgets an operator, and their token with them.
func (s *Store) RemoveOperator(ctx context.Context, name string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`DELETE FROM operators WHERE name = ?`, name))
	})
}

// Operators lists the operators, by name.
func (s *Store) Operators(ctx context.Context) ([]types.OperatorAccount, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT name, created_at FROM operators ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	operators := []types.OperatorAccount{}
	for rows.Next() {
		var o types.OperatorAccount
		var at string
		if err := rows.Scan(&o.Name, &at); err != nil {
			return nil, err
		}
		if o.CreatedAt, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, err
		}
		operators = append(operators, o)
	}
	return operators, rows.Err()
}

// OperatorByToken names the operator whose token has this SHA-256.
func (s *Store) OperatorByToken(ctx context.Context, tokenSHA256 string) (string, error) {
	var name string
	err := s.read.QueryRowContext(ctx, `SELECT name FROM operators WHERE token_sha256 = ?`, tokenSHA256).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}
