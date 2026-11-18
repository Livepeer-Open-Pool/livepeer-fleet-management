package runtime

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// by is r's context, saying who makes the change and what it is. The store
// keeps that with the change, in one transaction, so nothing an operator
// changed is without its entry and no entry is without its change. detail
// says what changed, for people to read: never a credential or a token.
func (a *api) by(r *http.Request, action, subject, detail string) context.Context {
	if len(detail) > 500 {
		detail = detail[:500]
	}
	return types.WithAudit(r.Context(), types.AuditEntry{At: a.now(), Actor: actor(r), Action: action, Subject: subject, Detail: detail})
}

// instanceOf names the instance a request is about: its server and its
// deployment.
func instanceOf(r *http.Request) string { return r.PathValue("id") + "/" + r.PathValue("deployment") }

// runs words what a server runs.
func runs(deployments []string) string {
	if len(deployments) == 0 {
		return "runs nothing"
	}
	return "runs " + strings.Join(deployments, ", ")
}

// auditPage answers the changes operators made, newest first.
func (a *api) auditPage(w http.ResponseWriter, r *http.Request) {
	before, limit := int64(0), 50
	q := r.URL.Query()
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			fail(w, http.StatusBadRequest, "before is the next_before of the page before, or 0")
			return
		}
		before = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			fail(w, http.StatusBadRequest, "limit is 1 to 1000")
			return
		}
		limit = n
	}
	entries, next, err := a.c.AuditPage(r.Context(), before, limit)
	if a.failed(w, err, "") {
		return
	}
	page := contracts.AuditPage{Entries: make([]contracts.AuditEntry, 0, len(entries)), NextBefore: next}
	for _, e := range entries {
		page.Entries = append(page.Entries, contracts.AuditEntry{Seq: e.Seq, At: e.At.UTC().Format(time.RFC3339Nano), Actor: e.Actor,
			Action: e.Action, Subject: e.Subject, Detail: e.Detail})
	}
	reply(w, http.StatusOK, page)
}
