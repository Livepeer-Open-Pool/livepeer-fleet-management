package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
)

// RetireServer retires a member's server for the operator, by, and audits
// it: fleet control retires it, then the pool records it. The pool owns
// members' servers, so they are retired here, not in fleet control alone.
func (m *Members) RetireServer(ctx context.Context, by, memberID, id string) (types.MemberServer, error) {
	s, err := m.Store.Server(ctx, id)
	if err == nil && s.MemberID != memberID {
		err = types.NotFound{Reason: fmt.Sprintf("member %s has no server %s", memberID, id)}
	}
	if err != nil {
		return types.MemberServer{}, err
	}
	at := m.Now()
	return m.retire(ctx, s, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "member_server.retire", Subject: id, Detail: s.Label})
	})
}

// RetireMine retires a server for the member whose wallet it is.
func (m *Members) RetireMine(ctx context.Context, address, id string) (types.MemberServer, error) {
	s, err := m.Own(ctx, address, id)
	if err != nil {
		return types.MemberServer{}, err
	}
	return m.retire(ctx, s, nil)
}

// retire has fleet control retire a server it has, then records the server
// retired. Fleet control having no such server, because it was removed
// there or never taken, is no reason to keep it.
func (m *Members) retire(ctx context.Context, s types.MemberServer, also func(*sql.Tx) error) (types.MemberServer, error) {
	if s.Registration == types.Retired {
		return types.MemberServer{}, types.Conflict{Reason: fmt.Sprintf("the server %s is retired already", s.ID)}
	}
	if s.Registration == types.Registered {
		if err := m.Fleet.Retire(ctx, s.ID); err != nil && !errors.As(err, new(types.NotFound)) {
			m.Log.Warn("fleet control did not retire a server", "event", "server_not_retired", "server", s.ID, "error", err.Error())
			return types.MemberServer{}, types.Unavailable{Reason: "fleet control did not answer, so the server was not retired; try again"}
		}
	}
	retired, err := m.Store.RetireServer(ctx, s.ID, also)
	if err != nil {
		return types.MemberServer{}, err
	}
	m.Log.Info("member's server retired", "event", "server_retired", "server", s.ID, "member", s.MemberID)
	return retired, nil
}
