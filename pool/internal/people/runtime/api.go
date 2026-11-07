// Package runtime serves the pool's people on the pool's API: the terms,
// read by anyone and published by the operator; applications, made by a
// signed-in wallet and decided by the operator; members' servers, read from
// fleet control, their credentials and their requests for more; and fleet
// control's Control API, where approval registers a member's servers. Each body is decoded
// with its contract.
package runtime

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

// API is the people's part of the pool's API.
type API struct {
	Terms        *service.Terms
	Applications *service.Applications
	Members      *service.Members
	Fleet        Fleet // fleet control, where members' servers are read
	Gate         session.Gate
	Log          *slog.Logger
}

// Register adds the people's endpoints to mux.
func (a API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/terms", a.termsInForce)
	mux.HandleFunc("POST /v1/terms", a.publishTerms)
	mux.HandleFunc("POST /v1/applications/message", a.applicationMessage)
	mux.HandleFunc("POST /v1/applications", a.submitApplication)
	mux.HandleFunc("GET /v1/applications", a.listApplications)
	mux.HandleFunc("GET /v1/applications/{id}", a.getApplication)
	mux.HandleFunc("POST /v1/applications/{id}/reject", a.rejectApplication)
	mux.HandleFunc("POST /v1/applications/{id}/approve", a.approveApplication)
	mux.HandleFunc("GET /v1/me/applications", a.myApplications)
	mux.HandleFunc("GET /v1/me/member", a.myMembership)
	mux.HandleFunc("GET /v1/me/servers", a.myServers)
	mux.HandleFunc("POST /v1/me/servers", a.requestServer)
	mux.HandleFunc("GET /v1/me/servers/{id}/test-results", a.myServerTestResults)
	mux.HandleFunc("POST /v1/me/servers/{id}/credential", a.issueMyCredential)
	mux.HandleFunc("POST /v1/me/servers/{id}/retire", a.retireMyServer)
	mux.HandleFunc("GET /v1/me/server-requests", a.myServerRequests)
	mux.HandleFunc("GET /v1/server-requests", a.listServerRequests)
	mux.HandleFunc("POST /v1/server-requests/{id}/approve", a.approveServerRequest)
	mux.HandleFunc("POST /v1/server-requests/{id}/decline", a.declineServerRequest)
	mux.HandleFunc("GET /v1/members", a.listMembers)
	mux.HandleFunc("GET /v1/members/{id}", a.getMember)
	mux.HandleFunc("POST /v1/members/{id}/ban", a.banMember)
	mux.HandleFunc("POST /v1/members/{id}/unban", a.unbanMember)
	mux.HandleFunc("POST /v1/members/{id}/servers/{server}/retire", a.retireMemberServer)
	mux.HandleFunc("PUT /v1/members/{id}/servers/{server}/deployments", a.setMemberServerDeployments)
}

func (a API) termsInForce(w http.ResponseWriter, r *http.Request) {
	inForce, err := a.Terms.InForce(r.Context())
	if a.failed(w, err) {
		return
	}
	out := contracts.TermsInForce{Terms: make([]contracts.Terms, 0, len(inForce))}
	for _, t := range inForce {
		out.Terms = append(out.Terms, toTerms(t))
	}
	reply(w, out)
}

func (a API) publishTerms(w http.ResponseWriter, r *http.Request) {
	operator, ok := a.Gate.Operator(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "only the operator publishes terms; sign in as the operator")
		return
	}
	var body contracts.NewTerms
	if !parse(w, r, &body, types.MaxTermsBody+4<<10) {
		return
	}
	t, err := a.Terms.Publish(r.Context(), operator.Subject, body.Scope, body.Body)
	if a.failed(w, err) {
		return
	}
	a.Log.Info("terms published", "event", "terms_published", "scope", t.Scope, "version", t.Version, "hash", t.Hash,
		"by", operator.Subject)
	reply(w, toTerms(t))
}

func toTerms(t types.Terms) contracts.Terms {
	return contracts.Terms{Scope: t.Scope, Version: int64(t.Version), Body: t.Body, Hash: t.Hash,
		PublishedAt: t.PublishedAt.UTC().Format(time.RFC3339Nano)}
}

// failed answers an error the people's rules give with its status: a
// refusal 400, someone not allowed 403, something missing 404, a conflict
// 409, and fleet control not answering 503. Anything else is 500. It says
// whether there was an error to answer.
func (a API) failed(w http.ResponseWriter, err error) bool {
	var (
		refusal     types.Refusal
		conflict    types.Conflict
		notFound    types.NotFound
		unavailable types.Unavailable
		forbidden   types.Forbidden
	)
	switch {
	case err == nil:
		return false
	case errors.As(err, &refusal):
		fail(w, http.StatusBadRequest, refusal.Reason)
	case errors.As(err, &conflict):
		fail(w, http.StatusConflict, conflict.Reason)
	case errors.As(err, &notFound):
		fail(w, http.StatusNotFound, notFound.Reason)
	case errors.As(err, &forbidden):
		fail(w, http.StatusForbidden, forbidden.Reason)
	case errors.As(err, &unavailable):
		fail(w, http.StatusServiceUnavailable, unavailable.Reason)
	default:
		a.Log.Error("the people's store failed", "event", "people_store_failed", "error", err.Error())
		fail(w, http.StatusInternalServerError, "the pool could not do that; try again")
	}
	return true
}

// parse decodes the request's body, at most limit bytes, into v with its
// contract, or answers 400.
func parse(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "the body is not what this endpoint takes: "+err.Error())
		return false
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
