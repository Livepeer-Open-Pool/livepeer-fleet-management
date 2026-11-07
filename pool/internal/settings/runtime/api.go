// Package runtime serves the pool's settings on the pool's API, read and
// changed by the operator, and the audit log of every operator action.
package runtime

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

// API is the settings' part of the pool's API.
type API struct {
	Settings *service.Settings
	Audit    *audit.Log
	Gate     session.Gate
	Log      *slog.Logger
}

// Register adds the settings' endpoints, and the audit log's, to mux.
func (a API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/settings", a.get)
	mux.HandleFunc("PUT /v1/settings", a.change)
	mux.HandleFunc("GET /v1/audit", a.audit)
}

func (a API) operator(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := a.Gate.Operator(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "only the operator does this; sign in as the operator")
	}
	return id.Subject, ok
}

func (a API) get(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	s, err := a.Settings.Get(r.Context())
	if a.failed(w, err) {
		return
	}
	reply(w, contracts.Settings{Commission: s.Commission, BatchesNeedApproval: s.BatchesNeedApproval})
}

func (a API) change(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	var body contracts.Settings
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err == nil {
		err = json.Unmarshal(data, &body)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "the body is not what this endpoint takes: "+err.Error())
		return
	}
	s, err := a.Settings.Change(r.Context(), by, types.Settings{Commission: body.Commission, BatchesNeedApproval: body.BatchesNeedApproval})
	if a.failed(w, err) {
		return
	}
	a.Log.Info("settings changed", "event", "settings_changed", "commission", s.Commission,
		"batches_need_approval", s.BatchesNeedApproval, "by", by)
	reply(w, contracts.Settings{Commission: s.Commission, BatchesNeedApproval: s.BatchesNeedApproval})
}

func (a API) audit(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	before, limit := int64(0), 100
	q := r.URL.Query()
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			fail(w, http.StatusBadRequest, "before is the seq of an entry, from 1")
			return
		}
		before = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			fail(w, http.StatusBadRequest, "limit is 1 to 500")
			return
		}
		limit = n
	}
	entries, next, err := a.Audit.Page(r.Context(), before, limit)
	if a.failed(w, err) {
		return
	}
	page := contracts.AuditPage{Entries: make([]contracts.AuditEntry, len(entries)), NextBefore: next}
	for i, e := range entries {
		page.Entries[i] = contracts.AuditEntry{Seq: e.Seq, At: e.At.UTC().Format(time.RFC3339Nano), Actor: e.Actor, Action: e.Action,
			Subject: e.Subject, Detail: e.Detail}
	}
	reply(w, page)
}

// failed answers a refusal with 400 and anything else with 500, and says
// whether there was an error to answer.
func (a API) failed(w http.ResponseWriter, err error) bool {
	var refusal types.Refusal
	switch {
	case err == nil:
		return false
	case errors.As(err, &refusal):
		fail(w, http.StatusBadRequest, refusal.Reason)
	default:
		a.Log.Error("the settings' store failed", "event", "settings_store_failed", "error", err.Error())
		fail(w, http.StatusInternalServerError, "the pool could not do that; try again")
	}
	return true
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(contracts.Error{Error: message})
}
