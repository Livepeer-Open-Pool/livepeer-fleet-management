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
	OperatorSHA256 string        // the owner's API token, which is the config's, hashed
	RelaySHA256    string        // the relays' token, hashed
	RelayWait      time.Duration // how long a relay's request waits for a change
	ConsoleOrigins []string      // where the fleet console is served from, for CORS; none by default
	// Agent is how servers' owners start the fleet agent; each credential
	// then comes with the command that does. None by default.
	Agent types.AgentSetup
	Log   *slog.Logger
	// Now is the clock the API counts a minute's error reports by; the
	// system's when nil.
	Now func() time.Time
}

// Handler serves the Control API. Every route but /healthz and the console's
// error reports needs a bearer token: the relays' for /v1/relay/, an
// operator's for the rest.
func (x API) Handler() http.Handler {
	a := &api{c: x.Control, log: x.Log, relayWait: x.RelayWait, agent: x.Agent, now: x.Now, reports: &reports{}}
	if a.now == nil {
		a.now = time.Now
	}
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
	v1.HandleFunc("PUT /v1/servers/{id}/instances/{deployment}/capacity", a.capInstance)
	v1.HandleFunc("GET /v1/servers/{id}/test-results", a.testResults)
	v1.HandleFunc("GET /v1/rollouts", a.rollouts)
	v1.HandleFunc("GET /v1/whoami", a.whoami)
	v1.HandleFunc("GET /v1/audit", a.auditPage)
	v1.HandleFunc("GET /v1/agents", a.agents)
	v1.HandleFunc("GET /v1/operators", a.listOperators)
	v1.HandleFunc("POST /v1/operators", a.addOperator)
	v1.HandleFunc("DELETE /v1/operators/{name}", a.removeOperator)
	v1.HandleFunc("GET /v1/test-files", a.listTestFiles)
	v1.HandleFunc("POST /v1/test-files", a.uploadTestFile)
	v1.HandleFunc("GET /v1/test-files/{id}", a.testFileContent)

	relays := http.NewServeMux()
	relays.HandleFunc("GET /v1/relay/config", a.relayConfig)
	relays.HandleFunc("POST /v1/relay/test-results", a.recordTestResults)
	relays.HandleFunc("POST /v1/relay/status", a.recordStatus)
	relays.HandleFunc("POST /v1/relay/usage", a.recordUsage)
	relays.HandleFunc("GET /v1/relay/test-files/{id}", a.testFileContent)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /v1/client-errors", a.clientError) // no token: see clientError
	mux.Handle("/v1/relay/", only(x.RelaySHA256, "the relays' token", relays))
	mux.Handle("/v1/", a.operators(x.OperatorSHA256, v1))
	return consoleCORS(x.ConsoleOrigins, mux)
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
	agent     types.AgentSetup
	now       func() time.Time
	reports   *reports // the minute's error reports from the console
}

// credential is a server's new credential, with the command that starts
// the fleet agent with it.
func (a *api) credential(s types.Server, credential string) contracts.ServerCredential {
	return contracts.ServerCredential{Server: toServer(s), Credential: credential,
		AgentCommand: types.AgentCommand(a.agent, s.ID, credential, desired.EncodePublicKey(a.c.PublicKey()))}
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
	ctx := a.by(r, "deployment.put", d.ID, fmt.Sprintf("%s, %s USD a %s, %d at once", d.Image, d.PriceUSD, d.PriceUnit, d.Capacity))
	if a.failed(w, a.c.PutDeployment(ctx, d), "deployment") {
		return
	}
	reply(w, http.StatusOK, toDeployment(d))
}

func (a *api) deleteDeployment(w http.ResponseWriter, r *http.Request) {
	if a.failed(w, a.c.DeleteDeployment(a.by(r, "deployment.delete", r.PathValue("id"), ""), r.PathValue("id")), "deployment") {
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
	t, err := a.c.PutTest(a.by(r, "test.put", r.PathValue("id"), body.Method+" "+body.Path), r.PathValue("id"), apptest.FromContract(body))
	if a.failed(w, err, "deployment") {
		return
	}
	reply(w, http.StatusOK, t.Contract())
}

func (a *api) deleteTest(w http.ResponseWriter, r *http.Request) {
	if a.failed(w, a.c.DeleteTest(a.by(r, "test.delete", r.PathValue("id"), ""), r.PathValue("id")), "deployment") {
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
	ctx := a.by(r, "server.add", body.ID, "owner "+body.OwnerID+"; "+runs(body.Deployments))
	server, credential, err := a.c.AddServer(ctx, body.ID, body.OwnerID, body.Deployments)
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("server added", "event", "server_added", "server_id", server.ID)
	reply(w, http.StatusCreated, a.credential(server, credential))
}

func (a *api) getServer(w http.ResponseWriter, r *http.Request) {
	s, err := a.c.Server(r.Context(), r.PathValue("id"))
	if a.failed(w, err, "server") {
		return
	}
	reply(w, http.StatusOK, toServer(s))
}

func (a *api) removeServer(w http.ResponseWriter, r *http.Request) {
	if a.failed(w, a.c.RemoveServer(a.by(r, "server.remove", r.PathValue("id"), ""), r.PathValue("id")), "server") {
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
	s, err := a.c.AssignDeployments(a.by(r, "server.assign", r.PathValue("id"), runs(body.Deployments)), r.PathValue("id"), body.Deployments)
	if a.failed(w, err, "server") {
		return
	}
	reply(w, http.StatusOK, toServer(s))
}

func (a *api) replaceCredential(w http.ResponseWriter, r *http.Request) {
	server, credential, err := a.c.ReplaceCredential(a.by(r, "server.credential", r.PathValue("id"), "a new credential; the old one stops"), r.PathValue("id"))
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("credential replaced", "event", "credential_replaced", "server_id", server.ID)
	reply(w, http.StatusOK, a.credential(server, credential))
}

func (a *api) holdInstance(w http.ResponseWriter, r *http.Request) {
	var body contracts.InstanceHold
	if !parse(w, r, &body) {
		return
	}
	held := body.Rotation
	if body.Reason != "" {
		held += ": " + body.Reason
	}
	in, err := a.c.HoldInstance(a.by(r, "instance.hold", instanceOf(r), held), r.PathValue("id"), r.PathValue("deployment"), body.Rotation, body.Reason)
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("instance held", "event", "instance_held", "server_id", r.PathValue("id"),
		"deployment_id", r.PathValue("deployment"), "rotation", in.Rotation)
	reply(w, http.StatusOK, toInstance(in))
}

func (a *api) capInstance(w http.ResponseWriter, r *http.Request) {
	var body contracts.InstanceCapacity
	if !parse(w, r, &body) {
		return
	}
	takes := fmt.Sprintf("takes %d", body.Capacity)
	if body.Capacity == 0 {
		takes = "takes its deployment's capacity"
	}
	in, err := a.c.CapInstance(a.by(r, "instance.cap", instanceOf(r), takes), r.PathValue("id"), r.PathValue("deployment"), int(body.Capacity))
	if a.failed(w, err, "server") {
		return
	}
	a.log.Info("instance capped", "event", "instance_capped", "server_id", r.PathValue("id"),
		"deployment_id", r.PathValue("deployment"), "capacity", in.Capacity)
	reply(w, http.StatusOK, toInstance(in))
}

func (a *api) releaseInstance(w http.ResponseWriter, r *http.Request) {
	in, err := a.c.ReleaseInstance(a.by(r, "instance.release", instanceOf(r), ""), r.PathValue("id"), r.PathValue("deployment"))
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

// rollouts says how far each deployment's instances have got towards its
// current spec.
func (a *api) rollouts(w http.ResponseWriter, r *http.Request) {
	rollouts, err := a.c.Rollouts(r.Context())
	if a.failed(w, err, "") {
		return
	}
	reply(w, http.StatusOK, toRollouts(rollouts))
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
	s, err := a.c.Retire(a.by(r, "server.retire", r.PathValue("id"), "it leaves once its sessions finish"), r.PathValue("id"))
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
		status := types.ServerStatus{ServerID: s.ServerID, Sessions: int(s.Sessions), Instances: map[string]int{}, AgentImage: s.AgentImage}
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

// Maintain, every interval until ctx ends, moves rollouts on, and removes
// the retiring servers and the instances taken off their servers once they
// have finished their sessions.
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
		left, err := a.c.FinishLeaving(ctx)
		for _, instance := range left {
			a.log.Info("an instance taken off its server left it", "event", "instance_left", "instance", instance)
		}
		if err != nil && ctx.Err() == nil {
			a.log.Error("finishing instances leaving failed", "event", "leaving_failed", "error", err)
		}
	}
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
	case errors.Is(err, store.ErrUnknownDeployment), errors.Is(err, apptest.ErrInvalid), errors.Is(err, service.ErrInvalidDeployment),
		errors.Is(err, service.ErrInvalidFile), errors.Is(err, service.ErrInvalidCapacity):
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
