package runtime

import (
	"net/http"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

const bodyLimit = 64 << 10 // far more than an application of twenty servers takes

// wallet answers the signed-in wallet's address, or answers 401.
func (a API) wallet(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := a.Gate.Wallet(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "sign in with your wallet first")
	}
	return id.Subject, ok
}

// operator says whether the operator is calling, or answers 401.
func (a API) operator(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := a.Gate.Operator(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "only the operator does this; sign in as the operator")
	}
	return id.Subject, ok
}

func (a API) applicationMessage(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	var body contracts.ApplicationDraft
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	message, err := a.Applications.Message(r.Context(), address, fromServers(body.DisplayName, body.Servers))
	if a.failed(w, err) {
		return
	}
	reply(w, contracts.ApplicationMessage{Message: message})
}

func (a API) submitApplication(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	var body contracts.NewApplication
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	app, err := a.Applications.Submit(r.Context(), address, fromServers(body.DisplayName, body.Servers), body.Signature)
	if a.failed(w, err) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	reply(w, toApplication(app))
}

func (a API) myApplications(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	apps, err := a.Applications.Mine(r.Context(), address)
	if a.failed(w, err) {
		return
	}
	reply(w, toApplicationList(apps))
}

func (a API) listApplications(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	apps, err := a.Applications.List(r.Context(), r.URL.Query().Get("status"))
	if a.failed(w, err) {
		return
	}
	reply(w, toApplicationList(apps))
}

func (a API) getApplication(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	app, err := a.Applications.Get(r.Context(), r.PathValue("id"))
	if a.failed(w, err) {
		return
	}
	reply(w, toApplication(app))
}

func (a API) rejectApplication(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	var body contracts.Rejection
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	app, err := a.Applications.Reject(r.Context(), by, r.PathValue("id"), body.Reason)
	if a.failed(w, err) {
		return
	}
	a.Log.Info("application decided", "event", "application_decided", "application", app.ID, "status", app.Status, "by", by)
	reply(w, toApplication(app))
}

func (a API) approveApplication(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	var body contracts.Approval
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	deployments := make([][]string, len(body.Servers))
	for i, s := range body.Servers {
		deployments[i] = s.Deployments
	}
	m, err := a.Applications.Approve(r.Context(), by, r.PathValue("id"), deployments)
	if a.failed(w, err) {
		return
	}
	a.Log.Info("application decided", "event", "application_decided", "application", r.PathValue("id"), "status", types.Approved,
		"member", m.ID, "by", by)
	reply(w, toMember(m))
}

func fromServers(name string, servers []contracts.DeclaredServer) types.Draft {
	d := types.Draft{DisplayName: name, Servers: make([]types.ServerSpec, len(servers))}
	for i, s := range servers {
		gpus := make([]types.GPU, len(s.GPUs))
		for j, g := range s.GPUs {
			gpus[j] = types.GPU{Model: g.Model, Count: int(g.Count)}
		}
		d.Servers[i] = types.ServerSpec{Label: s.Label, GPUs: gpus}
	}
	return d
}

func toGPUs(gpus []types.GPU) []contracts.DeclaredGpu {
	out := make([]contracts.DeclaredGpu, len(gpus))
	for i, g := range gpus {
		out[i] = contracts.DeclaredGpu{Model: g.Model, Count: int64(g.Count)}
	}
	return out
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func toApplication(a types.Application) contracts.Application {
	out := contracts.Application{ID: a.ID, Address: a.Address, DisplayName: a.DisplayName,
		Servers: make([]contracts.DeclaredServer, len(a.Servers)), Terms: make([]contracts.SignedTerms, len(a.Terms)),
		Message: a.Message, Signature: a.Signature, Status: a.Status, Reason: a.Reason, CreatedAt: stamp(a.CreatedAt),
		DecidedAt: stamp(a.DecidedAt)}
	for i, s := range a.Servers {
		out.Servers[i] = contracts.DeclaredServer{Label: s.Label, GPUs: toGPUs(s.GPUs)}
	}
	for i, t := range a.Terms {
		out.Terms[i] = contracts.SignedTerms{Scope: t.Scope, Version: int64(t.Version), Hash: t.Hash}
	}
	return out
}

func toApplicationList(apps []types.Application) contracts.ApplicationList {
	out := contracts.ApplicationList{Applications: make([]contracts.Application, len(apps))}
	for i, a := range apps {
		out.Applications[i] = toApplication(a)
	}
	return out
}

func toMember(m types.Member) contracts.Member {
	out := contracts.Member{ID: m.ID, Address: m.Address, DisplayName: m.DisplayName, Status: m.Status, Reason: m.Reason,
		StandingApplied: m.StandingApplied, CreatedAt: stamp(m.CreatedAt), Servers: make([]contracts.MemberServer, len(m.Servers))}
	for i, s := range m.Servers {
		out.Servers[i] = toMemberServer(s)
	}
	return out
}

func toMemberServer(s types.MemberServer) contracts.MemberServer {
	capacities := []contracts.DeploymentCap{}
	for _, d := range s.Deployments { // in the order it runs them
		if capacity, ok := s.Capacities[d]; ok {
			capacities = append(capacities, contracts.DeploymentCap{DeploymentID: d, Capacity: int64(capacity)})
		}
	}
	return contracts.MemberServer{ID: s.ID, Label: s.Label, GPUs: toGPUs(s.GPUs), Deployments: append([]string{}, s.Deployments...),
		Capacities: capacities, Registration: s.Registration, Problem: s.Problem}
}
