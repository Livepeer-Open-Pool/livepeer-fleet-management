package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
)

// maxCapacity is the most sessions the node takes for one app.
const maxCapacity = 10000

// SetServerDeployments changes what a member's server runs, and the most
// sessions each of its instances takes where caps names one, for the
// operator, by, and audits it: fleet control assigns the deployments and the
// caps, then the pool records them. The pool keeps what it assigned each
// member's server, so the change is made here, not in fleet control alone.
func (m *Members) SetServerDeployments(ctx context.Context, by, memberID, id string, deployments []string,
	caps map[string]int) (types.MemberServer, error) {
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
	if err := checkCaps(deployments, caps); err != nil {
		return types.MemberServer{}, err
	}
	if s.Registration == types.Registered {
		err := m.Fleet.AssignDeployments(ctx, id, deployments)
		for _, d := range deployments {
			if err == nil {
				err = m.Fleet.CapInstance(ctx, id, d, caps[d]) // 0 lifts a cap it had
			}
		}
		switch {
		case errors.As(err, new(types.NotFound)):
			return types.MemberServer{}, types.Conflict{Reason: fmt.Sprintf("fleet control has no server %s, so what it runs was not changed", id)}
		case err != nil:
			m.Log.Warn("fleet control did not change what a server runs", "event", "deployments_not_set", "server", id, "error", err.Error())
			return types.MemberServer{}, types.Unavailable{Reason: "fleet control did not answer, so nothing was changed; try again"}
		}
	}
	at := m.Now()
	changed, err := m.Store.SetServerDeployments(ctx, id, deployments, caps, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "member_server.deployments", Subject: id,
			Detail: runs(deployments, caps)})
	})
	if err != nil {
		return types.MemberServer{}, err
	}
	m.Log.Info("what a member's server runs changed", "event", "server_deployments_set", "server", id, "member", s.MemberID,
		"deployments", deployments)
	return changed, nil
}

// checkCaps refuses, as a types.Refusal, a cap on a deployment the server is
// not given, or one of no sessions or more than the node takes.
func checkCaps(deployments []string, caps map[string]int) error {
	for d, capacity := range caps {
		switch {
		case !slices.Contains(deployments, d):
			return types.Refusal{Reason: fmt.Sprintf("a cap names %s, which the server is not given", d)}
		case capacity < 1 || capacity > maxCapacity:
			return types.Refusal{Reason: fmt.Sprintf("a cap is 1 to %d sessions; leave %s uncapped for its deployment's capacity", maxCapacity, d)}
		}
	}
	return nil
}

// runs says what a server runs, with its caps, for the audit log.
func runs(deployments []string, caps map[string]int) string {
	parts := make([]string, 0, len(deployments))
	for _, d := range deployments {
		if capacity, ok := caps[d]; ok {
			parts = append(parts, fmt.Sprintf("%s, at most %d sessions", d, capacity))
			continue
		}
		parts = append(parts, d)
	}
	return strings.Join(parts, "; ")
}
