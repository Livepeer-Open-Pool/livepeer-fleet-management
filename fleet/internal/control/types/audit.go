package types

import (
	"context"
	"time"
)

// AuditEntry is one change an operator made, as fleet control records it.
type AuditEntry struct {
	Seq     int64 // counts up from 1; given when it is kept
	At      time.Time
	Actor   string // who: owner, or a named operator
	Action  string // what, such as deployment.put
	Subject string // what it was done to, such as a deployment's id
	Detail  string // what changed, for people to read
}

type auditKey struct{}

// audited is the entry a context carries, and whether it has been kept: an
// action is recorded once, however many transactions it takes.
type audited struct {
	entry AuditEntry
	kept  bool
}

// WithAudit returns a context for the change e describes. The store keeps e
// in the first transaction made with it, so the change and its entry are
// kept together or not at all. A context without one is fleet control acting
// by itself, or for a relay, which is not recorded.
func WithAudit(ctx context.Context, e AuditEntry) context.Context {
	return context.WithValue(ctx, auditKey{}, &audited{entry: e})
}

// AuditToKeep returns the entry ctx carries that has not been kept yet, and
// what marks it kept once its transaction commits.
func AuditToKeep(ctx context.Context) (AuditEntry, func(), bool) {
	a, ok := ctx.Value(auditKey{}).(*audited)
	if !ok || a.kept {
		return AuditEntry{}, nil, false
	}
	return a.entry, func() { a.kept = true }, true
}
