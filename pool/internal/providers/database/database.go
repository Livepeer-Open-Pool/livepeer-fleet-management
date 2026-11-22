// Package database opens the pool's database: the one SQLite file where
// each domain's store keeps its tables, and the audit log its own. It opens
// the file once, for them all, so that they write through one connection.
//
// SQLite lets one connection write at a time. A connection that finds the
// file locked sleeps and tries again for up to BusyWait, and its wait is not
// fair: another connection takes the lock the moment it is free. With a
// pool of connections for each store, some writers on a busy disk waited
// out all of BusyWait and failed, while others came and went (lfm-0rj).
// Through one connection, writers wait their turns in Go instead, each for
// as long as its own context allows.
package database

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

// BusyWait is how long SQLite waits for a lock another connection holds.
// With one connection for writes, only a process other than the pool, such
// as a backup, takes the write lock from the pool's writers.
const BusyWait = 5 * time.Second

// DB is the pool's database, open. Each store takes both handles.
type DB struct {
	// Write is the one connection every store writes through: its
	// transactions, which take the write lock as they begin, its migrations
	// and any write outside a transaction. A store must not begin a
	// transaction, or write, from inside another of its transactions: on one
	// connection, that waits for itself until its context ends.
	Write *sql.DB
	// Read is a pool of connections that only read; a write sent to one fails
	// at once. In WAL mode, reads go on while a write commits.
	Read *sql.DB
}

// Open opens the pool's database at path, creating it if need be.
func Open(path string) (*DB, error) {
	dsn := "file:" + path + fmt.Sprintf("?_pragma=journal_mode(WAL)&_pragma=busy_timeout(%d)", BusyWait.Milliseconds())
	write, err := sql.Open("sqlite", dsn+"&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	write.SetMaxOpenConns(1)
	// The first connection creates the file and puts it in WAL mode before a
	// reader opens it.
	if err := write.Ping(); err != nil {
		_ = write.Close()
		return nil, fmt.Errorf("the pool's database %s: %w", path, err)
	}
	read, err := sql.Open("sqlite", dsn+"&_pragma=query_only(1)")
	if err != nil {
		_ = write.Close()
		return nil, err
	}
	return &DB{Write: write, Read: read}, nil
}

// Close closes both handles.
func (db *DB) Close() error { return errors.Join(db.Write.Close(), db.Read.Close()) }
