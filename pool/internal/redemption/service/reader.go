// Package service reads the node's settled tickets, each once, and refuses a
// payments database whose migrations it was not tested against.
package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/redemption/types"
)

// ErrUntestedMigrations means the node's payments database has migrations
// the reader was not tested against: a node upgrade, which the reader must
// be tested against before it reads that database again.
var ErrUntestedMigrations = errors.New("the node's payments database has migrations the reader was not tested against")

// Overlap is how far before the latest settled time each poll reads again.
// The node stamps a ticket settled before its transaction commits, so a
// ticket stamped earlier can appear after one stamped later; it waits at
// most its busy timeout, 5 seconds, to commit.
const Overlap = time.Minute

// Payments is what the reader needs of the node's payments database.
type Payments interface {
	Migrations(ctx context.Context) ([]types.Migration, error)
	Settled(ctx context.Context, since time.Time) ([]types.Redemption, error)
}

// CheckMigrations accepts only the tested set: the same versions, files and
// checksums, no more and no fewer.
func CheckMigrations(applied []types.Migration) error {
	tested := types.TestedMigrations
	for i := range max(len(applied), len(tested)) {
		switch {
		case i >= len(applied):
			return fmt.Errorf("%w: %s is missing", ErrUntestedMigrations, tested[i].Filename)
		case i >= len(tested):
			return fmt.Errorf("%w: %s (version %d)", ErrUntestedMigrations, applied[i].Filename, applied[i].Version)
		case applied[i] != tested[i]:
			return fmt.Errorf("%w: %s (version %d) has checksum %s, not %s", ErrUntestedMigrations,
				applied[i].Filename, applied[i].Version, applied[i].SHA256, tested[i].SHA256)
		}
	}
	return nil
}

// Reader returns the node's settled tickets, each once while it runs. After
// a restart it reads them all again; whoever takes them keeps one per
// signature.
type Reader struct {
	payments Payments
	latest   time.Time            // the latest settled time read
	seen     map[string]time.Time // signatures read within Overlap of latest
}

// NewReader returns a reader of p.
func NewReader(p Payments) *Reader {
	return &Reader{payments: p, seen: map[string]time.Time{}}
}

// Poll checks the node's migrations, then returns the tickets settled since
// the last poll, oldest first.
func (r *Reader) Poll(ctx context.Context) ([]types.Redemption, error) {
	applied, err := r.payments.Migrations(ctx)
	if err != nil {
		return nil, err
	}
	if err := CheckMigrations(applied); err != nil {
		return nil, err
	}
	var since time.Time
	if !r.latest.IsZero() {
		since = r.latest.Add(-Overlap)
	}
	settled, err := r.payments.Settled(ctx, since)
	if err != nil {
		return nil, err
	}
	var out []types.Redemption
	for _, t := range settled {
		if _, ok := r.seen[t.Sig]; ok {
			continue
		}
		r.seen[t.Sig] = t.SettledAt
		out = append(out, t)
		if t.SettledAt.After(r.latest) {
			r.latest = t.SettledAt
		}
	}
	for sig, at := range r.seen {
		if at.Before(r.latest.Add(-Overlap)) {
			delete(r.seen, sig)
		}
	}
	return out, nil
}
