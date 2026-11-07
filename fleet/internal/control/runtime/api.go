// Package runtime is fleet control's HTTP face: the Control API, as
// contracts/openapi/control-api.yaml describes it.
package runtime

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
	desired "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/desired/types"
)

// bodyLimit bounds a request body.
const bodyLimit = 1 << 20

// HashToken is how an API token is known: its SHA-256, in hex.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// API is the Control API's settings.
type API struct {
	Control        *service.Control
	OperatorSHA256 string        // the operator's API token, hashed
	RelaySHA256    string        // the relays' token, hashed
	RelayWait      time.Duration // how long a relay's request waits for a change
	Log            *slog.Logger
}

// Handler serves the Control API. Every route but /healthz needs a bearer
// token: the relays' for /v1/relay/, the operator's for the rest.
func (x API) Handler() http.Handler {
	a := &api{c: x.Control, log: x.Log, relayWait: x.RelayWait}
	v1 := http.NewServeMux()
	v1.HandleFunc("GET /v1/deployments", a.listDeployments)
	v1.HandleFunc("GET /v1/deployments/{id}", a.getDeployment)
	v1.HandleFunc("PUT /v1/deployments/{id}", a.putDeployment)
	v1.HandleFunc("DELETE /v1/deployments/{id}", a.deleteDeployment)
	v1.HandleFunc("GET /v1/deployments/{id}/test", a.getTest)
	v1.HandleFunc("PUT /v1/deployments/{id}/test", a.putTest)
	v1.HandleFunc("DELETE /v1/deployments/{id}/test", a.deleteTest)
	v1.HandleFunc("GET /v1/signing-key", a.signingKey)
	v1.HandleFunc("GET /v1/usage", a.usage)
	v1.HandleFunc("GET /v1/usage/summary", a.usageSummary)
	v1.HandleFunc("GET /v1/servers", a.listServers)
	v1.HandleFunc("POST /v1/servers", a.addServer)
	v1.HandleFunc("GET /v1/servers/{id}", a.getServer)
	v1.HandleFunc("DELETE /v1/servers/{id}", a.removeServer)
	v1.HandleFunc("PUT /v1/servers/{id}/deployments", a.assignDeployments)
	v1.HandleFunc("POST /v1/servers/{id}/credential", a.replaceCredential)
	v1.HandleFunc("POST /v1/servers/{id}/retire", a.retire)
	v1.HandleFunc("PUT /v1/servers/{id}/instances/{deployment}/hold", a.holdInstance)
	v1.HandleFunc("DELETE /v1/servers/{id}/instances/{deployment}/hold", a.releaseInstance)
	v1.HandleFunc("GET /v1/servers/{id}/test-results", a.testResults)

	relays := http.NewServeMux()
	relays.HandleFunc("GET /v1/relay/config", a.relayConfig)
	relays.HandleFunc("POST /v1/relay/test-results", a.recordTestResults)
	relays.HandleFunc("POST /v1/relay/status", a.recordStatus)
	relays.HandleFunc("POST /v1/relay/usage", a.recordUsage)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("/v1/relay/", only(x.RelaySHA256, "the relays' token", relays))
	mux.Handle("/v1/", only(x.OperatorSHA256, "the operator's API token", v1))
	return mux
}

// only lets through requests whose bearer token has this SHA-256.
func only(tokenSHA256, whose string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(HashToken(token)), []byte(tokenSHA256)) != 1 {
			fail(w, http.StatusUnauthorized, "this needs "+whose+", as a bearer token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type api struct {
	c         *service.Control
	log       *slog.Logger
	relayWait time.Duration
}

// relayConfig answers a relay with what it serves. Asked after a revision,
// it first waits, at most relayWait, for fleet control's state to pass it.
func (a *api) relayConfig(w http.ResponseWriter, r *http.Request) {
	if raw := r.URL.Query().Get("after"); raw != "" {
		after, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || after < 0 {
			fail(w, http.StatusBadRequest, fmt.Sprintf("after %q must be a revision, a number from 0", raw))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), a.relayWait)
		_, _ = a.c.Wait(ctx, after) // with nothing new, answer with the same revision
		cancel()
	}
	view, err := a.c.RelayView(r.Context())
	if a.failed(w, err, "") {
		return
	}
	reply(w, http.StatusOK, toRelayConfig(view))
}

func (a *api) listDeployments(w http.ResponseWriter, r *http.Request) {
	all, err := a.c.Deployments(r.Context())
	if a.failed(w, err, "") {
		return
	}
	out := contracts.DeploymentList{Deployments: make([]contracts.Deployment, 0, len(all))}
	for _, d := range all {
		out.Deployments = append(out.Deployments, toDeployment(d))
	}
	reply(w, http.StatusOK, out)
}

func (a *api) getDeployment(w http.ResponseWriter, r *http.Request) {
	d, err := a.c.Deployment(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "deployment") {
		return
	}
	reply(w, http.StatusOK, toDeployment(d))
}

func (a *api) putDeployment(w http.ResponseWriter, r *http.Request) {
	var body contracts.Deployment
	if !parse(w, r, &body) {
		return
	}
	if body.ID != r.PathValue("id") {
		fail(w, http.StatusBadRequest, fmt.Sprintf("the body's id %q is not the path's %q", body.ID, r.PathValue("id")))
		return
	}
	d := fromDeployment(body)
	if a.failed(w, a.c.PutDeployment(r.Context(), d), "deployment") {
		return
	}
	reply(w, http.StatusOK, toDeployment(d))
}

func (a *api) deleteDeployment(w http.ResponseWriter, r *http.Request) {
	if a.failed(w, a.c.DeleteDeployment(r.Context(), r.PathValue("id")), "deployment") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) getTest(w http.ResponseWriter, r *http.Request) {
	t, err := a.c.Test(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "deployment") {
		return
	}
	reply(w, http.StatusOK, t.Contract())
}

func (a *api) putTest(w http.ResponseWriter, r *http.Request) {
	var body contracts.DeploymentTest
	if !parse(w, r, &body) {
		return
	}
	t, err := a.c.PutTest(r.Context(), r.PathValue("id"), apptest.FromContract(body))
	if a.failed(w, err, "deployment") {
		return
	}
	reply(w, http.StatusOK, t.Contract())
}

func (a *api) deleteTest(w http.ResponseWriter, r *http.Request) {
	if a.failed(w, a.c.DeleteTest(r.Context(), r.PathValue("id")), "deployment") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) signingKey(w http.ResponseWriter, _ *http.Request) {
	reply(w, http.StatusOK, contracts.SigningKey{PublicKey: desired.EncodePublicKey(a.c.PublicKey())})
}

func (a *api) listServers(w http.ResponseWriter, r *http.Request) {
	all, err := a.c.Servers(r.Context())
	if a.failed(w, err, "") {
		return
	}
	out := contracts.ServerList{Servers: make([]contracts.Server, 0, len(all))}
	for _, s := range all {
		out.Servers = append(out.Servers, toServer(s))
	}
	reply(w, http.StatusOK, out)
}

func (a *api) addServer(w http.ResponseWriter, r *http.Request) {
	var body contracts.NewServer
	if !parse(w, r, &body) {
		return
	}
	server, credential, err := a.c.AddServer(r.Context(), body.ID, body.OwnerID, body.Deployments)
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("server added", "event", "server_added", "server_id", server.ID)
	reply(w, http.StatusCreated, contracts.ServerCredential{Server: toServer(server), Credential: credential})
}

func (a *api) getServer(w http.ResponseWriter, r *http.Request) {
	s, err := a.c.Server(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "server") {
		return
	}
	reply(w, http.StatusOK, toServer(s))
}

func (a *api) removeServer(w http.ResponseWriter, r *http.Request) {
	if a.failed(w, a.c.RemoveServer(r.Context(), r.PathValue("id")), "server") {
		return
	}
	a.log.Info("server removed", "event", "server_removed", "server_id", r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) assignDeployments(w http.ResponseWriter, r *http.Request) {
	var body contracts.ServerDeployments
	if !parse(w, r, &body) {
		return
	}
	s, err := a.c.AssignDeployments(r.Context(), r.PathValue("id"), body.Deployments)
	if a.failed(w, err, "server") {
		return
	}
	reply(w, http.StatusOK, toServer(s))
}

func (a *api) replaceCredential(w http.ResponseWriter, r *http.Request) {
	server, credential, err := a.c.ReplaceCredential(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("credential replaced", "event", "credential_replaced", "server_id", server.ID)
	reply(w, http.StatusOK, contracts.ServerCredential{Server: toServer(server), Credential: credential})
}

func (a *api) holdInstance(w http.ResponseWriter, r *http.Request) {
	var body contracts.InstanceHold
	if !parse(w, r, &body) {
		return
	}
	in, err := a.c.HoldInstance(r.Context(), r.PathValue("id"), r.PathValue("deployment"), body.Rotation, body.Reason)
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("instance held", "event", "instance_held", "server_id", r.PathValue("id"),
		"deployment_id", r.PathValue("deployment"), "rotation", in.Rotation)
	reply(w, http.StatusOK, toInstance(in))
}

func (a *api) releaseInstance(w http.ResponseWriter, r *http.Request) {
	in, err := a.c.ReleaseInstance(r.Context(), r.PathValue("id"), r.PathValue("deployment"))
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("instance released", "event", "instance_released", "server_id", r.PathValue("id"),
		"deployment_id", r.PathValue("deployment"), "rotation", in.Rotation)
	reply(w, http.StatusOK, toInstance(in))
}

func (a *api) testResults(w http.ResponseWriter, r *http.Request) {
	results, err := a.c.TestResults(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "server") {
		return
	}
	reply(w, http.StatusOK, toTestResults(results))
}

// recordTestResults takes a relay's report of the tests it ran.
func (a *api) recordTestResults(w http.ResponseWriter, r *http.Request) {
	var body contracts.TestResultList
	if !parse(w, r, &body) {
		return
	}
	if a.failed(w, a.c.RecordTestResults(r.Context(), fromTestResults(body)), "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) retire(w http.ResponseWriter, r *http.Request) {
	s, err := a.c.Retire(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("server retiring", "event", "server_retiring", "server_id", s.ID)
	reply(w, http.StatusOK, toServer(s))
}

// recordStatus takes a relay's report of the servers connected to it.
func (a *api) recordStatus(w http.ResponseWriter, r *http.Request) {
	var body contracts.RelayStatus
	if !parse(w, r, &body) {
		return
	}
	servers := make([]types.ServerStatus, 0, len(body.Servers))
	for _, s := range body.Servers {
		status := types.ServerStatus{ServerID: s.ServerID, Sessions: int(s.Sessions), Instances: map[string]int{}}
		for _, in := range s.Instances {
			status.Instances[in.DeploymentID] = int(in.Sessions)
		}
		servers = append(servers, status)
	}
	removed, err := a.c.RecordStatus(r.Context(), body.RelayID, body.Revision, servers)
	a.logRetired(removed)
	if a.failed(w, err, "") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) logRetired(ids []string) {
	for _, id := range ids {
		a.log.Info("server retired", "event", "server_retired", "server_id", id)
	}
}

// Maintain, every interval until ctx ends, moves rollouts on and removes
// the retiring servers no relay reports any more.
func (x API) Maintain(ctx context.Context, every time.Duration) {
	a := &api{c: x.Control, log: x.Log}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		moved, err := a.c.RunRollouts(ctx)
		for _, m := range moved {
			a.log.Info("a rollout moved an instance", "event", "rollout_"+m.Action, "server_id", m.ServerID, "deployment_id", m.DeploymentID)
		}
		if err != nil && ctx.Err() == nil {
			a.log.Error("a rollout pass failed", "event", "rollout_failed", "error", err)
		}
		removed, err := a.c.FinishRetirements(ctx)
		a.logRetired(removed)
		if err != nil && ctx.Err() == nil {
			a.log.Error("finishing retirements failed", "event", "retirements_failed", "error", err)
		}
	}
}

// recordUsage takes the usage records a relay delivers.
func (a *api) recordUsage(w http.ResponseWriter, r *http.Request) {
	var body contracts.UsageReport
	if !parse(w, r, &body) {
		return
	}
	records := make([]types.UsageRecord, 0, len(body.Records))
	for _, rec := range body.Records {
		records = append(records, fromUsage(rec))
	}
	added, err := a.c.RecordUsage(r.Context(), records)
	if a.failed(w, err, "") {
		return
	}
	if added > 0 {
		a.log.Info("usage recorded", "event", "usage_recorded", "records", added)
	}
	w.WriteHeader(http.StatusNoContent)
}

// usage serves the usage log by number, oldest first.
func (a *api) usage(w http.ResponseWriter, r *http.Request) {
	after, limit := int64(0), 500
	if raw := r.URL.Query().Get("after"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			fail(w, http.StatusBadRequest, fmt.Sprintf("after %q must be an entry's number, from 0", raw))
			return
		}
		after = n
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1000 {
			fail(w, http.StatusBadRequest, fmt.Sprintf("limit %q must be a number from 1 to 1000", raw))
			return
		}
		limit = n
	}
	entries, err := a.c.Usage(r.Context(), after, limit)
	if a.failed(w, err, "") {
		return
	}
	page := contracts.UsageFeedPage{Entries: make([]contracts.UsageFeedEntry, 0, len(entries)), NextAfter: after}
	for _, e := range entries {
		page.Entries = append(page.Entries, contracts.UsageFeedEntry{Seq: e.Seq, Record: toUsage(e.Record)})
		page.NextAfter = e.Seq
	}
	reply(w, http.StatusOK, page)
}

// Summaries reach at most this far: hourly rows for a month, daily for a year.
var summaryReach = map[string]struct {
	span time.Duration
	says string
}{
	service.Hourly: {31 * 24 * time.Hour, "at most 31 days"},
	service.Daily:  {366 * 24 * time.Hour, "at most 366 days"},
}

// usageSummary sums the usage log by server or deployment, by hour or day.
func (a *api) usageSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	group, period := q.Get("group"), q.Get("period")
	if group != service.ByServer && group != service.ByDeployment {
		fail(w, http.StatusBadRequest, fmt.Sprintf("group %q must be server or deployment", group))
		return
	}
	reach, ok := summaryReach[period]
	if !ok {
		fail(w, http.StatusBadRequest, fmt.Sprintf("period %q must be hour or day", period))
		return
	}
	var bounds [2]time.Time
	for i, name := range []string{"from", "to"} {
		t, err := time.Parse(time.RFC3339Nano, q.Get(name))
		if err != nil {
			fail(w, http.StatusBadRequest, fmt.Sprintf("%s %q must be a time, as 2026-11-07T00:00:00Z", name, q.Get(name)))
			return
		}
		bounds[i] = t
	}
	from, to := bounds[0], bounds[1]
	switch {
	case !to.After(from):
		fail(w, http.StatusBadRequest, "to must be after from")
		return
	case to.Sub(from) > reach.span:
		fail(w, http.StatusBadRequest, fmt.Sprintf("a summary by %s reaches %s", period, reach.says))
		return
	}
	rows, err := a.c.UsageSummary(r.Context(), group, period, from, to)
	if a.failed(w, err, "") {
		return
	}
	out := contracts.UsageSummary{Group: group, Period: period, From: from.UTC().Format(time.RFC3339Nano),
		To: to.UTC().Format(time.RFC3339Nano), Rows: make([]contracts.UsageSummaryRow, 0, len(rows))}
	for _, row := range rows {
		out.Rows = append(out.Rows, contracts.UsageSummaryRow{Key: row.Key, StartsAt: row.StartsAt.Format(time.RFC3339),
			ValueUSD: row.Value.String(), Sessions: row.Sessions, SessionMs: row.SessionMs, Requests: row.Requests})
	}
	reply(w, http.StatusOK, out)
}

// parse decodes the body strictly, as its contract says, answering 400 with
// the reason when it does not hold.
func parse(w http.ResponseWriter, r *http.Request, into any) bool {
	data, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit))
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "the body does not hold: "+err.Error())
		return false
	}
	return true
}

// failed answers a store or service error, if there is one. what names the
// thing a 404 is about.
func (a *api) failed(w http.ResponseWriter, err error, what string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "no "+what+" has this id")
	case errors.Is(err, store.ErrExists):
		fail(w, http.StatusConflict, "a "+what+" already has this id")
	case errors.Is(err, store.ErrInUse):
		fail(w, http.StatusConflict, "servers are still assigned this deployment; assign them others first")
	case errors.Is(err, store.ErrUnknownDeployment), errors.Is(err, apptest.ErrInvalid), errors.Is(err, service.ErrInvalidDeployment):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, store.ErrNoTest), errors.Is(err, store.ErrNotAssigned):
		fail(w, http.StatusNotFound, err.Error())
	default:
		a.log.Error("a request failed", "event", "request_failed", "error", err)
		fail(w, http.StatusInternalServerError, "fleet control could not do this; see its log")
	}
	return true
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	if len(message) > 1000 {
		message = message[:1000]
	}
	reply(w, status, contracts.Error{Error: message})
}
