package runtime

import (
	"errors"
	"net/http"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func (a API) myMembership(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	m, err := a.Members.Member(r.Context(), address)
	if a.failed(w, err) {
		return
	}
	reply(w, toMember(m))
}

// myServers answers the member's servers as fleet control sees them now. A
// server fleet control does not have, yet or any more, shows no instances.
func (a API) myServers(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	m, err := a.Members.Active(r.Context(), address)
	if a.failed(w, err) {
		return
	}
	out := contracts.MemberServerStateList{Servers: make([]contracts.MemberServerState, len(m.Servers))}
	for i, s := range m.Servers {
		state := contracts.MemberServerState{Server: toMemberServer(s),
			Instances: []contracts.Instance{}}
		if s.Registration == types.Registered {
			fleet, err := a.Fleet.Server(r.Context(), s.ID)
			var missing types.NotFound
			switch {
			case errors.As(err, &missing):
			case err != nil:
				a.unavailable(w, "fleet_read_failed", err)
				return
			default:
				state.Connected, state.Sessions, state.Retiring, state.Instances = fleet.RelayID != "", fleet.Sessions, fleet.Retiring,
					fleet.Instances
			}
		}
		out.Servers[i] = state
	}
	reply(w, out)
}

func (a API) myServerTestResults(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	s, err := a.Members.Own(r.Context(), address, r.PathValue("id"))
	if a.failed(w, err) {
		return
	}
	out := contracts.TestResultList{Results: []contracts.TestResult{}}
	if s.Registration == types.Registered {
		list, err := a.Fleet.TestResults(r.Context(), s.ID)
		var missing types.NotFound
		switch {
		case errors.As(err, &missing):
		case err != nil:
			a.unavailable(w, "fleet_read_failed", err)
			return
		default:
			out = list
		}
	}
	reply(w, out)
}

func (a API) issueMyCredential(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	credential, command, err := a.Members.IssueCredential(r.Context(), address, r.PathValue("id"))
	if a.failed(w, err) {
		return
	}
	reply(w, contracts.MemberCredential{ServerID: r.PathValue("id"), Credential: credential, AgentCommand: command})
}

func (a API) requestServer(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	var body contracts.DeclaredServer
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	req, err := a.Members.RequestServer(r.Context(), address, fromServers("", []contracts.DeclaredServer{body}).Servers[0])
	if a.failed(w, err) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	reply(w, toRequest(req))
}

func (a API) myServerRequests(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	reqs, err := a.Members.MyRequests(r.Context(), address)
	if a.failed(w, err) {
		return
	}
	reply(w, toRequestList(reqs))
}

func (a API) listServerRequests(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	reqs, err := a.Members.Requests(r.Context(), r.URL.Query().Get("status"))
	if a.failed(w, err) {
		return
	}
	reply(w, toRequestList(reqs))
}

func (a API) approveServerRequest(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	var body contracts.ServerDeployments
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	s, err := a.Members.ApproveRequest(r.Context(), by, r.PathValue("id"), body.Deployments)
	if a.failed(w, err) {
		return
	}
	a.Log.Info("server request decided", "event", "server_request_decided", "request", r.PathValue("id"), "status", types.Approved,
		"server", s.ID, "by", by)
	reply(w, toMemberServer(s))
}

func (a API) declineServerRequest(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	var body contracts.Rejection
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	req, err := a.Members.DeclineRequest(r.Context(), by, r.PathValue("id"), body.Reason)
	if a.failed(w, err) {
		return
	}
	a.Log.Info("server request decided", "event", "server_request_decided", "request", req.ID, "status", req.Status, "by", by)
	reply(w, toRequest(req))
}

// unavailable answers 503 when fleet control did not answer a read.
func (a API) unavailable(w http.ResponseWriter, event string, err error) {
	a.Log.Warn("fleet control did not answer", "event", event, "error", err.Error())
	fail(w, http.StatusServiceUnavailable, "fleet control did not answer; try again")
}

func toRequest(r types.ServerRequest) contracts.ServerRequest {
	return contracts.ServerRequest{ID: r.ID, MemberID: r.MemberID,
		Server: contracts.DeclaredServer{Label: r.Server.Label, GPUs: toGPUs(r.Server.GPUs)}, Status: r.Status, Reason: r.Reason,
		ServerID: r.ServerID, CreatedAt: stamp(r.CreatedAt), DecidedAt: stamp(r.DecidedAt)}
}

func toRequestList(reqs []types.ServerRequest) contracts.ServerRequestList {
	out := contracts.ServerRequestList{Requests: make([]contracts.ServerRequest, len(reqs))}
	for i, r := range reqs {
		out.Requests[i] = toRequest(r)
	}
	return out
}

func (a API) listMembers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	members, err := a.Members.Members(r.Context())
	if a.failed(w, err) {
		return
	}
	out := contracts.MemberList{Members: make([]contracts.Member, len(members))}
	for i, m := range members {
		out.Members[i] = toMember(m)
	}
	reply(w, out)
}

func (a API) getMember(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	m, err := a.Members.Get(r.Context(), r.PathValue("id"))
	if a.failed(w, err) {
		return
	}
	reply(w, toMember(m))
}

func (a API) banMember(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	var body contracts.Ban
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	m, err := a.Members.Ban(r.Context(), by, r.PathValue("id"), body.Reason)
	if a.failed(w, err) {
		return
	}
	a.Log.Info("member banned", "event", "member_banned_by", "member", m.ID, "applied", m.StandingApplied, "by", by)
	reply(w, toMember(m))
}

func (a API) unbanMember(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	m, err := a.Members.Unban(r.Context(), by, r.PathValue("id"))
	if a.failed(w, err) {
		return
	}
	a.Log.Info("member unbanned", "event", "member_unbanned_by", "member", m.ID, "applied", m.StandingApplied, "by", by)
	reply(w, toMember(m))
}

// retireMyServer retires one of the signed-in member's servers.
func (a API) retireMyServer(w http.ResponseWriter, r *http.Request) {
	address, ok := a.wallet(w, r)
	if !ok {
		return
	}
	s, err := a.Members.RetireMine(r.Context(), address, r.PathValue("id"))
	if a.failed(w, err) {
		return
	}
	reply(w, toMemberServer(s))
}

// retireMemberServer retires a member's server for the operator.
func (a API) retireMemberServer(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	s, err := a.Members.RetireServer(r.Context(), by, r.PathValue("id"), r.PathValue("server"))
	if a.failed(w, err) {
		return
	}
	reply(w, toMemberServer(s))
}

// setMemberServerDeployments changes what a member's server runs, for the operator.
func (a API) setMemberServerDeployments(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	var body contracts.MemberServerAssignment
	if !parse(w, r, &body, bodyLimit) {
		return
	}
	var caps map[string]int
	for _, c := range body.Capacities {
		if caps == nil {
			caps = map[string]int{}
		}
		caps[c.DeploymentID] = int(c.Capacity)
	}
	s, err := a.Members.SetServerDeployments(r.Context(), by, r.PathValue("id"), r.PathValue("server"), body.Deployments, caps)
	if a.failed(w, err) {
		return
	}
	reply(w, toMemberServer(s))
}
