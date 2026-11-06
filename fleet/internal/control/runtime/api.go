// Package runtime is fleet control's HTTP face: the Control API, as
// contracts/openapi/control-api.yaml describes it.
package runtime

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
)

// bodyLimit bounds a request body.
const bodyLimit = 1 << 20

// HashToken is how an API token is known: its SHA-256, in hex.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Handler serves the Control API. Every route but /healthz needs the
// operator's token as a bearer token.
func Handler(c *service.Control, tokenSHA256 string, log *slog.Logger) http.Handler {
	a := &api{c: c, log: log}
	v1 := http.NewServeMux()
	v1.HandleFunc("GET /v1/deployments", a.listDeployments)
	v1.HandleFunc("GET /v1/deployments/{id}", a.getDeployment)
	v1.HandleFunc("PUT /v1/deployments/{id}", a.putDeployment)
	v1.HandleFunc("DELETE /v1/deployments/{id}", a.deleteDeployment)
	v1.HandleFunc("GET /v1/servers", a.listServers)
	v1.HandleFunc("POST /v1/servers", a.addServer)
	v1.HandleFunc("GET /v1/servers/{id}", a.getServer)
	v1.HandleFunc("DELETE /v1/servers/{id}", a.removeServer)
	v1.HandleFunc("PUT /v1/servers/{id}/deployments", a.assignDeployments)
	v1.HandleFunc("POST /v1/servers/{id}/credential", a.replaceCredential)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("/v1/", operatorOnly(tokenSHA256, v1))
	return mux
}

// operatorOnly lets through requests that carry the operator's token.
func operatorOnly(tokenSHA256 string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(HashToken(token)), []byte(tokenSHA256)) != 1 {
			fail(w, http.StatusUnauthorized, "this needs the operator's API token, as a bearer token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type api struct {
	c   *service.Control
	log *slog.Logger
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
	server, credential, err := a.c.AddServer(r.Context(), body.ID, body.Deployments)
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
	case errors.Is(err, store.ErrUnknownDeployment):
		fail(w, http.StatusBadRequest, err.Error())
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
