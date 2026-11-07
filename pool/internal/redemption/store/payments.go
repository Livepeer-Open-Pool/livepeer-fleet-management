// Package store reads the node's payments database: the migrations it
// applied and the tickets it settled. It opens the file only to read, never
// creates it, and keeps each read to one short query, so the node's own
// writes and checkpoints go on undisturbed.
package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"
	"sort"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

// Payments is the node's payments database, opened to read.
type Payments struct {
	db *sql.DB
}

// OpenPayments opens the database at path to read. The file must exist: the
// node creates it, the reader never does.
func OpenPayments(path string) (*Payments, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("the node's payments database: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("the node's payments database %s is not a file", path)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("the node's payments database: %w", err)
	}
	return &Payments{db: db}, nil
}

// Close closes the database.
func (p *Payments) Close() error { return p.db.Close() }

// Migrations are the migrations the node applied, in version order.
func (p *Payments) Migrations(ctx context.Context) ([]types.Migration, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT version, filename, sha256 FROM migrations ORDER BY version`)
	if err != nil {
		return nil, fmt.Errorf("reading the node's migrations: %w", err)
	}
	defer rows.Close()
	var out []types.Migration
	for rows.Next() {
		var m types.Migration
		if err := rows.Scan(&m.Version, &m.Filename, &m.SHA256); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Settled are the tickets settled at or after since, oldest first. The node
// writes settled times as RFC 3339 text in UTC, whose text order is not time
// order within a second, so the query starts a second early and the times are
// compared once parsed.
func (p *Payments) Settled(ctx context.Context, since time.Time) ([]types.Redemption, error) {
	from := since.UTC().Truncate(time.Second).Add(-time.Second).Format("2006-01-02T15:04:05Z")
	rows, err := p.db.QueryContext(ctx,
		`SELECT sig, face_value, payer_address, recipient, COALESCE(tx_hash, ''), redeemed_at
		FROM winning_tickets WHERE redeemed_at IS NOT NULL AND redeemed_at >= ?`, from)
	if err != nil {
		return nil, fmt.Errorf("reading settled tickets: %w", err)
	}
	defer rows.Close()
	var out []types.Redemption
	for rows.Next() {
		var sig, face []byte
		var sender, recipient, tx, settled string
		if err := rows.Scan(&sig, &face, &sender, &recipient, &tx, &settled); err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339Nano, settled)
		if err != nil {
			return nil, fmt.Errorf("ticket 0x%x has a settled time the reader cannot read: %w", sig, err)
		}
		if at.Before(since) {
			continue
		}
		out = append(out, types.Redemption{Sig: "0x" + hex.EncodeToString(sig), FaceValueWei: new(big.Int).SetBytes(face),
			Sender: sender, Recipient: recipient, TxHash: tx, SettledAt: at.UTC()})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].SettledAt.Equal(out[j].SettledAt) {
			return out[i].SettledAt.Before(out[j].SettledAt)
		}
		return out[i].Sig < out[j].Sig
	})
	return out, nil
}
