package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
)

// SetServerDeployments changes what a member's server runs, for the
// operator, by, and audits it: fleet control assigns the deployments, then
// the pool records them. The pool keeps what it assigned each member's
// server, so the change is made here, not in fleet control alone.
func (m *Members) SetServerDeployments(ctx context.Context, by, memberID, id string, deployments []string) (types.MemberServer, error) {
	s, err := m.Store.Server(ctx, id)
	if err == nil && s.MemberID != memberID {
		err = types.NotFound{Reason: fmt.Sprintf("member %s has no server %s", memberID, id)}
	}
	if err != nil {
		return types.MemberServer{}, err
	}
	if s.Registration == types.Retired {
		return types.MemberServer{}, types.Conflict{Reason: fmt.Sprintf("the server %s is retired, so it runs nothing", id)}
	}
	known, err := m.Fleet.Deployments(ctx)
	if err != nil {
		m.Log.Warn("fleet control did not answer a change's check", "event", "deployments_unchecked", "server", id, "error", err.Error())
		return types.MemberServer{}, types.Unavailable{Reason: "fleet control did not answer, so nothing was changed; try again"}
	}
	if err := checkAssigned(known, s.Label, deployments); err != nil {
		return types.MemberServer{}, err
	}
	if s.Registration == types.Registered {
		err := m.Fleet.AssignDeployments(ctx, id, deployments)
		switch {
		case errors.As(err, new(types.NotFound)):
			return types.MemberServer{}, types.Conflict{Reason: fmt.Sprintf("fleet control has no server %s, so what it runs was not changed", id)}
		case err != nil:
			m.Log.Warn("fleet control did not change what a server runs", "event", "deployments_not_set", "server", id, "error", err.Error())
			return types.MemberServer{}, types.Unavailable{Reason: "fleet control did not answer, so nothing was changed; try again"}
		}
	}
	at := m.Now()
	changed, err := m.Store.SetServerDeployments(ctx, id, deployments, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "member_server.deployments", Subject: id,
			Detail: strings.Join(deployments, ", ")})
	})
	if err != nil {
		return types.MemberServer{}, err
	}
	m.Log.Info("what a member's server runs changed", "event", "server_deployments_set", "server", id, "member", s.MemberID,
		"deployments", deployments)
	return changed, nil
}
