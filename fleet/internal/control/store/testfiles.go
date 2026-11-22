package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// SaveTestFile keeps an uploaded file. A file kept already, by its content,
// stays as it was, with the name it was first uploaded with; it answers
// the file as kept.
func (s *Store) SaveTestFile(ctx context.Context, f types.TestFile, data []byte) (types.TestFile, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO test_files (id, name, content_type, size, data, created_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO NOTHING`, f.ID, f.Name, f.ContentType, f.Size, data, f.CreatedAt.UTC().Format(fileTime))
		return err
	})
	if err != nil {
		return types.TestFile{}, err
	}
	return s.TestFile(ctx, f.ID)
}

const testFileColumns = `id, name, content_type, size, created_at`

// fileTime is how a file's time is kept: fixed width in UTC, so that text
// order is time order.
const fileTime = "2006-01-02T15:04:05.000000000Z"

func scanTestFile(scan func(...any) error) (types.TestFile, error) {
	var f types.TestFile
	var created string
	if err := scan(&f.ID, &f.Name, &f.ContentType, &f.Size, &created); err != nil {
		return f, err
	}
	at, err := time.Parse(fileTime, created)
	f.CreatedAt = at
	return f, err
}

// TestFiles answers the uploaded files, newest first.
func (s *Store) TestFiles(ctx context.Context) ([]types.TestFile, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT `+testFileColumns+` FROM test_files ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.TestFile{}
	for rows.Next() {
		f, err := scanTestFile(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// TestFile answers an uploaded file: ErrNotFound when there is none.
func (s *Store) TestFile(ctx context.Context, id string) (types.TestFile, error) {
	f, err := scanTestFile(s.read.QueryRowContext(ctx, `SELECT `+testFileColumns+` FROM test_files WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	return f, err
}

// TestFileContent answers an uploaded file and what is in it.
func (s *Store) TestFileContent(ctx context.Context, id string) (types.TestFileContent, error) {
	f, err := s.TestFile(ctx, id)
	if err != nil {
		return types.TestFileContent{}, err
	}
	content := types.TestFileContent{TestFile: f}
	err = s.read.QueryRowContext(ctx, `SELECT data FROM test_files WHERE id = ?`, id).Scan(&content.Data)
	return content, err
}

// DropUnusedTestFiles removes the files uploaded before then that no
// deployment's test names.
func (s *Store) DropUnusedTestFiles(ctx context.Context, before time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		ts, err := tests(tx)
		if err != nil {
			return err
		}
		var named []string
		for _, t := range ts {
			named = append(named, t.Test.Files()...)
		}
		rows, err := tx.Query(`SELECT id FROM test_files WHERE created_at < ?`, before.UTC().Format(fileTime))
		if err != nil {
			return err
		}
		var old []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if !slices.Contains(named, id) {
				old = append(old, id)
			}
		}
		rows.Close()
		for _, id := range old {
			if _, err := tx.Exec(`DELETE FROM test_files WHERE id = ?`, id); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}
