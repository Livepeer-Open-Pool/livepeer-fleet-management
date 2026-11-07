// Package audit keeps the pool's audit log: every operator action that
// changed something, with who made it and when. It owns one table in the
// pool's database. Each domain writes its entry with Write, inside the
// transaction that makes the change, so an action and its entry commit or
// roll back together; the operator reads the log with Page.
package audit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go
)

const stamp = "2006-01-02T15:04:05.000000000Z" // fixed width: text order is time order

// Entry is one operator action.
type Entry struct {
	Seq     int64 // counts up from 1; given by Write
	At      time.Time
	Actor   string // the operator's address for a session, or "api token"
	Action  string // such as application.approve
	Subject string // what it was done to
	Detail  string // what changed, for people to read
}

var action = regexp.MustCompile(`^[a-z_]+\.[a-z_]+$`)

// Log reads the audit log.
type Log struct{ db *sql.DB }

// Open opens the pool's database at path, creating the log's table if need
// be.
func Open(path string) (*Log, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS audit_log (
		seq     INTEGER PRIMARY KEY AUTOINCREMENT,
		at      TEXT NOT NULL,
		actor   TEXT NOT NULL CHECK (actor <> ''),
		action  TEXT NOT NULL,
		subject TEXT NOT NULL,
		detail  TEXT NOT NULL
	)`)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("audit log %s: %w", path, err)
	}
	return &Log{db: db}, nil
}

// Close closes the database.
func (l *Log) Close() error { return l.db.Close() }

// Write adds e to the log within tx, the transaction that makes the change
// e records.
func Write(ctx context.Context, tx *sql.Tx, e Entry) error {
	switch {
	case strings.TrimSpace(e.Actor) == "":
		return errors.New("audit: an entry needs an actor")
	case !action.MatchString(e.Action):
		return fmt.Errorf("audit: %q is not an action, such as application.approve", e.Action)
	case e.At.IsZero():
		return errors.New("audit: an entry needs its time")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_log (at, actor, action, subject, detail) VALUES (?, ?, ?, ?, ?)`,
		e.At.UTC().Format(stamp), e.Actor, e.Action, e.Subject, e.Detail)
	return err
}

// Record adds e to the log on its own, for an action whose change is made
// elsewhere, such as in fleet control, once that change is made.
func (l *Log) Record(ctx context.Context, e Entry) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := Write(ctx, tx, e); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Page answers up to limit entries, newest first, older than before, or the
// newest when before is 0; and the before that reads the next page, or 0
// when there is none.
func (l *Log) Page(ctx context.Context, before int64, limit int) ([]Entry, int64, error) {
	if before <= 0 {
		before = 1 << 62
	}
	rows, err := l.db.QueryContext(ctx, `SELECT seq, at, actor, action, subject, detail FROM audit_log WHERE seq < ?
		ORDER BY seq DESC LIMIT ?`, before, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var at string
		if err := rows.Scan(&e.Seq, &at, &e.Actor, &e.Action, &e.Subject, &e.Detail); err != nil {
			return nil, 0, err
		}
		if e.At, err = time.Parse(stamp, at); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(out) == limit && out[len(out)-1].Seq > 1 {
		next = out[len(out)-1].Seq
	}
	return out, next, nil
}
