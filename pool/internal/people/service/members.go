package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/mail"
)

// Members serves members their servers, issues credentials for them through
// fleet control, and takes their requests for more servers, which the
// operator decides.
type Members struct {
	Store         *store.Store
	Mail          mail.Mailer
	Fleet         Fleet
	Region        string
	RegionName    string
	AdminSite     string
	OperatorEmail string
	Now           func() time.Time
	NewID         func() string
	Log           *slog.Logger
}

// Member answers the member who signs in with address, or a
// types.Forbidden when the wallet is not one.
func (m *Members) Member(ctx context.Context, address string) (types.Member, error) {
	member, ok, err := m.Store.MemberByAddress(ctx, address)
	if err == nil && !ok {
		err = types.Forbidden{Reason: "this wallet is not a member here"}
	}
	return member, err
}

// Active answers the member who signs in with address: a types.Forbidden
// when the wallet is not one, or the member is banned.
func (m *Members) Active(ctx context.Context, address string) (types.Member, error) {
	member, err := m.Member(ctx, address)
	if err == nil && member.Status == types.Banned {
		err = types.Forbidden{Reason: "this membership is banned: " + member.Reason}
	}
	return member, err
}

// Own answers the member's server with this id, or a types.NotFound when
// it is not theirs.
func (m *Members) Own(ctx context.Context, address, id string) (types.MemberServer, error) {
	member, err := m.Active(ctx, address)
	if err != nil {
		return types.MemberServer{}, err
	}
	for _, s := range member.Servers {
		if s.ID == id {
			return s, nil
		}
	}
	return types.MemberServer{}, types.NotFound{Reason: fmt.Sprintf("you have no server %s", id)}
}

// IssueCredential has fleet control issue the member's server a new
// credential, and answers it to be shown once, with the command that starts
// the fleet agent with it; the pool keeps nothing. The server's previous
// credential stops working.
func (m *Members) IssueCredential(ctx context.Context, address, id string) (credential, command string, err error) {
	s, err := m.Own(ctx, address, id)
	if err != nil {
		return "", "", err
	}
	if s.Registration != types.Registered {
		return "", "", types.Conflict{Reason: fmt.Sprintf("fleet control does not have server %s yet, so it has no credential to give", id)}
	}
	credential, command, err = m.Fleet.ReplaceCredential(ctx, id)
	if err != nil {
		m.Log.Warn("fleet control did not issue a credential", "event", "credential_not_issued", "server", id, "error", err.Error())
		return "", "", types.Unavailable{Reason: "fleet control did not answer, so no credential was issued; try again"}
	}
	m.Log.Info("credential issued", "event", "credential_issued", "server", id, "member", s.MemberID)
	return credential, command, nil
}

// RequestServer records the member's request to add a server, and mails the
// operator. The server reaches fleet control only once the operator
// approves it.
func (m *Members) RequestServer(ctx context.Context, address string, spec types.ServerSpec) (types.ServerRequest, error) {
	member, err := m.Active(ctx, address)
	if err != nil {
		return types.ServerRequest{}, err
	}
	if spec, err = types.CheckServer(spec); err != nil {
		return types.ServerRequest{}, err
	}
	for _, s := range member.Servers {
		if s.Label == spec.Label {
			return types.ServerRequest{}, types.Conflict{Reason: fmt.Sprintf("you have a server labelled %q already", spec.Label)}
		}
	}
	waiting, err := m.Store.ServerRequests(ctx, types.Pending, member.ID)
	if err != nil {
		return types.ServerRequest{}, err
	}
	if len(waiting) >= types.MaxServers {
		return types.ServerRequest{}, types.Conflict{Reason: fmt.Sprintf("you have %d requests waiting already; wait for the operator to decide them", len(waiting))}
	}
	r := types.ServerRequest{ID: m.NewID(), MemberID: member.ID, Server: spec, Status: types.Pending, CreatedAt: m.Now().UTC()}
	if err := m.Store.AddServerRequest(ctx, r); err != nil {
		return types.ServerRequest{}, err
	}
	m.Log.Info("server requested", "event", "server_requested", "request", r.ID, "member", member.ID)
	subject := fmt.Sprintf("Open Pool %s: %s asks to add a server", m.RegionName, member.DisplayName)
	text := fmt.Sprintf("%s (%s) asks to add a server to Open Pool in %s:\n- %s\n\nReview it: %s/server-requests/%s?region=%s\n",
		member.DisplayName, member.Address, m.RegionName, describe(spec), strings.TrimRight(m.AdminSite, "/"), r.ID, m.Region)
	tellOperator(ctx, m.Mail, m.OperatorEmail, subject, text, m.Log, "request", r.ID)
	return m.Store.ServerRequest(ctx, r.ID)
}

// MyRequests answers the member's requests for servers, newest first.
func (m *Members) MyRequests(ctx context.Context, address string) ([]types.ServerRequest, error) {
	member, err := m.Active(ctx, address)
	if err != nil {
		return nil, err
	}
	return m.Store.ServerRequests(ctx, "", member.ID)
}

// Requests answers members' requests for servers, newest first, of status,
// or of every status when it is empty.
func (m *Members) Requests(ctx context.Context, status string) ([]types.ServerRequest, error) {
	switch status {
	case "", types.Pending, types.Approved, types.Declined:
		return m.Store.ServerRequests(ctx, status, "")
	}
	return nil, types.Refusal{Reason: fmt.Sprintf("a request for a server is %s, %s or %s, not %s", types.Pending, types.Approved,
		types.Declined, status)}
}

// ApproveRequest adds the server a pending request asks for to the member's
// servers, with deployments assigned, for by, the operator, writing the
// decision to the audit log with it, and registers it with fleet control
// as an application's servers are. The deployments are checked with fleet
// control first, so a refused approval changes nothing.
func (m *Members) ApproveRequest(ctx context.Context, by, id string, deployments []string) (types.MemberServer, error) {
	r, err := m.Store.ServerRequest(ctx, id)
	if err != nil {
		return types.MemberServer{}, err
	}
	if r.Status != types.Pending {
		return types.MemberServer{}, types.Conflict{Reason: fmt.Sprintf("request %s was %s already", id, r.Status)}
	}
	if member, err := m.Store.Member(ctx, r.MemberID); err != nil || member.Status == types.Banned {
		if err != nil {
			return types.MemberServer{}, err
		}
		return types.MemberServer{}, types.Conflict{Reason: fmt.Sprintf("member %s is banned; lift the ban to approve their request", r.MemberID)}
	}
	known, err := knownDeployments(ctx, m.Fleet, m.Log)
	if err != nil {
		return types.MemberServer{}, err
	}
	if err := checkAssigned(known, r.Server.Label, deployments); err != nil {
		return types.MemberServer{}, err
	}
	at := m.Now()
	s, err := m.Store.ApproveServerRequest(ctx, id, append([]string{}, deployments...), at, func(tx *sql.Tx, server string) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "server_request.approve", Subject: id, Detail: "server " + server})
	})
	if err != nil {
		return types.MemberServer{}, err
	}
	m.Log.Info("server request approved", "event", "server_request_approved", "request", id, "server", s.ID, "member", s.MemberID)
	register(ctx, m.Store, m.Fleet, m.Log, []types.MemberServer{s})
	return m.Store.Server(ctx, s.ID)
}

// DeclineRequest turns a pending request down for by, the operator,
// writing the decision to the audit log with it; the member reads the
// reason and may ask again.
func (m *Members) DeclineRequest(ctx context.Context, by, id, reason string) (types.ServerRequest, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > types.MaxReason {
		return types.ServerRequest{}, types.Refusal{Reason: fmt.Sprintf("declining needs a reason, of at most %d characters, which the member reads", types.MaxReason)}
	}
	at := m.Now()
	r, err := m.Store.DeclineServerRequest(ctx, id, reason, at, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "server_request.decline", Subject: id, Detail: reason})
	})
	if err == nil {
		m.Log.Info("server request declined", "event", "server_request_declined", "request", id)
	}
	return r, err
}

// banHold is the reason a ban holds a member's instances out, as fleet
// control shows it: on one line, as fleet control takes it.
const banHold = "member banned: "

func holdReason(reason string) string {
	line := strings.Join(strings.Fields(reason), " ")
	if r := []rune(banHold + line); len(r) > types.MaxReason {
		return string(r[:types.MaxReason])
	}
	return banHold + line
}

// Members answers every member, newest first, for the operator.
func (m *Members) Members(ctx context.Context) ([]types.Member, error) { return m.Store.Members(ctx) }

// Get answers one member, for the operator.
func (m *Members) Get(ctx context.Context, id string) (types.Member, error) {
	return m.Store.Member(ctx, id)
}

// Ban bans a member for by, the operator, writing it to the audit log with
// it, and takes their servers out of service in fleet control: every
// instance held out of rotation and every credential replaced, so their
// servers disconnect at once. The ban stands in the pool whether or not
// fleet control answers; ApplyStandings applies it later if it did not.
func (m *Members) Ban(ctx context.Context, by, id, reason string) (types.Member, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > types.MaxReason {
		return types.Member{}, types.Refusal{Reason: fmt.Sprintf("a ban needs a reason, of at most %d characters, which the member reads", types.MaxReason)}
	}
	return m.setStanding(ctx, by, id, types.Banned, reason, "member.ban")
}

// Unban lifts a member's ban for by, the operator, writing it to the audit
// log with it, and releases the holds the ban made; holds the operator made
// stay. The member takes new credentials for their servers.
func (m *Members) Unban(ctx context.Context, by, id string) (types.Member, error) {
	return m.setStanding(ctx, by, id, types.Active, "", "member.unban")
}

func (m *Members) setStanding(ctx context.Context, by, id, status, reason, action string) (types.Member, error) {
	at := m.Now()
	member, err := m.Store.SetStanding(ctx, id, status, reason, at, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: action, Subject: id, Detail: reason})
	})
	if err != nil {
		return types.Member{}, err
	}
	m.Log.Info("member's standing changed", "event", "member_"+status, "member", id)
	m.apply(ctx, member)
	return m.Store.Member(ctx, id)
}

// ApplyStandings applies in fleet control each ban, or its lifting, that it
// did not answer for when it was made.
func (m *Members) ApplyStandings(ctx context.Context) {
	todo, err := m.Store.StandingsToApply(ctx)
	if err != nil {
		m.Log.Error("could not read the standings to apply", "event", "people_store_failed", "error", err.Error())
		return
	}
	for _, member := range todo {
		m.apply(ctx, member)
	}
}

// apply makes fleet control hold what the member's standing says, for each
// of their servers it has: for a ban, every instance held out and every
// credential replaced; for an active member, the ban's holds released. It
// is safe to repeat, so a pass that fails part way is simply run again.
func (m *Members) apply(ctx context.Context, member types.Member) {
	hold := holdReason(member.Reason)
	for _, s := range member.Servers {
		if s.Registration != types.Registered {
			continue
		}
		instances, err := m.Fleet.Instances(ctx, s.ID)
		var missing types.NotFound
		if errors.As(err, &missing) {
			continue
		}
		for _, in := range instances {
			switch {
			case err != nil:
			case member.Status == types.Banned && !(in.Held && in.Reason == hold):
				err = m.Fleet.HoldOut(ctx, s.ID, in.Deployment, hold)
			case member.Status == types.Active && in.Held && strings.HasPrefix(in.Reason, banHold):
				err = m.Fleet.Release(ctx, s.ID, in.Deployment)
			}
		}
		if err == nil && member.Status == types.Banned {
			_, _, err = m.Fleet.ReplaceCredential(ctx, s.ID)
		}
		if err != nil {
			m.Log.Warn("fleet control did not apply a member's standing; trying again later", "event", "member_standing_waiting",
				"member", member.ID, "status", member.Status, "server", s.ID, "error", err.Error())
			return
		}
	}
	if err := m.Store.StandingApplied(ctx, member.ID, member.Status); err != nil {
		m.Log.Error("could not record a member's standing as applied", "event", "people_store_failed", "member", member.ID,
			"error", err.Error())
		return
	}
	m.Log.Info("member's standing applied in fleet control", "event", "member_standing_applied", "member", member.ID,
		"status", member.Status)
}
