package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

// What the store keeps as JSON, with names of its own so renaming a Go field
// never changes what is stored.
type (
	storedGPU struct {
		Model string `json:"model"`
		Count int    `json:"count"`
	}
	storedServer struct {
		Label string      `json:"label"`
		GPUs  []storedGPU `json:"gpus"`
	}
	storedTerms struct {
		Scope   string `json:"scope"`
		Version int    `json:"version"`
		Hash    string `json:"hash"`
	}
)

func toStoredGPUs(gpus []types.GPU) []storedGPU {
	out := make([]storedGPU, len(gpus))
	for i, g := range gpus {
		out[i] = storedGPU(g)
	}
	return out
}

func fromStoredGPUs(gpus []storedGPU) []types.GPU {
	out := make([]types.GPU, len(gpus))
	for i, g := range gpus {
		out[i] = types.GPU(g)
	}
	return out
}

// unique says whether err is a uniqueness constraint failing on column, as
// table.column.
func unique(err error, column string) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE && strings.Contains(e.Error(), column)
}

func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err) // only the store's own types are marshalled
	}
	return string(data)
}

// AddApplication keeps a pending application. A second pending application
// from the same address is a types.Conflict, refused by the database.
func (s *Store) AddApplication(ctx context.Context, a types.Application) error {
	servers := make([]storedServer, len(a.Servers))
	for i, sv := range a.Servers {
		servers[i] = storedServer{Label: sv.Label, GPUs: toStoredGPUs(sv.GPUs)}
	}
	terms := make([]storedTerms, len(a.Terms))
	for i, t := range a.Terms {
		terms[i] = storedTerms{Scope: t.Scope, Version: t.Version, Hash: t.Hash}
	}
	_, err := s.write.ExecContext(ctx, `INSERT INTO applications (id, address, display_name, servers, terms, message, signature,
		status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, a.Address, a.DisplayName, mustJSON(servers),
		mustJSON(terms), a.Message, a.Signature, types.Pending, a.CreatedAt.UTC().Format(stamp))
	if unique(err, "applications.address") {
		return types.Conflict{Reason: "this address already has an application waiting for a decision"}
	}
	return err
}

const applicationColumns = `id, address, display_name, servers, terms, message, signature, status, reason, created_at, decided_at`

type scanner interface{ Scan(...any) error }

func scanApplication(row scanner) (types.Application, error) {
	var a types.Application
	var servers, terms, created string
	var decided sql.NullString
	if err := row.Scan(&a.ID, &a.Address, &a.DisplayName, &servers, &terms, &a.Message, &a.Signature, &a.Status, &a.Reason,
		&created, &decided); err != nil {
		return a, err
	}
	var stored []storedServer
	if err := json.Unmarshal([]byte(servers), &stored); err != nil {
		return a, err
	}
	a.Servers = make([]types.ServerSpec, len(stored))
	for i, sv := range stored {
		a.Servers[i] = types.ServerSpec{Label: sv.Label, GPUs: fromStoredGPUs(sv.GPUs)}
	}
	var signed []storedTerms
	if err := json.Unmarshal([]byte(terms), &signed); err != nil {
		return a, err
	}
	a.Terms = make([]types.Terms, len(signed))
	for i, t := range signed {
		a.Terms[i] = types.Terms{Scope: t.Scope, Version: t.Version, Hash: t.Hash}
	}
	var err error
	if a.CreatedAt, err = time.Parse(stamp, created); err != nil {
		return a, err
	}
	if decided.Valid {
		a.DecidedAt, err = time.Parse(stamp, decided.String)
	}
	return a, err
}

// Application answers one application, or a types.NotFound.
func (s *Store) Application(ctx context.Context, id string) (types.Application, error) {
	a, err := scanApplication(s.read.QueryRowContext(ctx, `SELECT `+applicationColumns+` FROM applications WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, types.NotFound{Reason: fmt.Sprintf("no application has the id %s", id)}
	}
	return a, err
}

// Applications answers applications, newest first, of a status and from an
// address when they are not empty.
func (s *Store) Applications(ctx context.Context, status, address string) ([]types.Application, error) {
	query, args := `SELECT `+applicationColumns+` FROM applications WHERE 1 = 1`, []any{}
	if status != "" {
		query, args = query+` AND status = ?`, append(args, status)
	}
	if address != "" {
		query, args = query+` AND address = ?`, append(args, address)
	}
	rows, err := s.read.QueryContext(ctx, query+` ORDER BY created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.Application{}
	for rows.Next() {
		a, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// decide moves a pending application, or request for a server, to status
// within tx, or says why it cannot: a types.NotFound, or a types.Conflict
// once it is decided. table is applications or server_requests, and what
// names one of its rows for people.
func decide(ctx context.Context, tx *sql.Tx, table, what, id, status, reason string, at time.Time) error {
	res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET status = ?, reason = ?, decided_at = ? WHERE id = ? AND status = ?`,
		status, reason, at.UTC().Format(stamp), id, types.Pending)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return err
	}
	var was string
	err = tx.QueryRowContext(ctx, `SELECT status FROM `+table+` WHERE id = ?`, id).Scan(&was)
	if errors.Is(err, sql.ErrNoRows) {
		return types.NotFound{Reason: fmt.Sprintf("no %s has the id %s", what, id)}
	}
	if err != nil {
		return err
	}
	return types.Conflict{Reason: fmt.Sprintf("%s %s was %s already", what, id, was)}
}

// Reject turns a pending application down for reason. also, unless nil,
// runs in the same transaction, so what it writes commits only with it.
func (s *Store) Reject(ctx context.Context, id, reason string, at time.Time, also func(*sql.Tx) error) (types.Application, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := decide(ctx, tx, "applications", "application", id, types.Rejected, reason, at); err != nil || also == nil {
			return err
		}
		return also(tx)
	})
	if err != nil {
		return types.Application{}, err
	}
	return s.Application(ctx, id)
}

// Approve approves a pending application and makes m, its member, with
// their servers registering, all at once. The database refuses a second
// member for an address, as a types.Conflict, and then nothing changes.
// also, unless nil, runs in the same transaction.
func (s *Store) Approve(ctx context.Context, id string, m types.Member, at time.Time, also func(*sql.Tx) error) (types.Member, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := decide(ctx, tx, "applications", "application", id, types.Approved, "", at); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO members (id, address, display_name, status, application_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`, m.ID, m.Address, m.DisplayName, types.Active, id, at.UTC().Format(stamp))
		if unique(err, "members.address") {
			return types.Conflict{Reason: "this wallet is a member already"}
		}
		if err != nil {
			return err
		}
		for i, sv := range m.Servers {
			if _, err := tx.ExecContext(ctx, `INSERT INTO member_servers (id, member_id, position, label, gpus, deployments,
				registration) VALUES (?, ?, ?, ?, ?, ?, ?)`, sv.ID, m.ID, i+1, sv.Label, mustJSON(toStoredGPUs(sv.GPUs)),
				mustJSON(sv.Deployments), types.Registering); err != nil {
				return err
			}
		}
		if also == nil {
			return nil
		}
		return also(tx)
	})
	if err != nil {
		return types.Member{}, err
	}
	return s.Member(ctx, m.ID)
}

const serverColumns = `id, member_id, label, gpus, deployments, registration, problem, capacities`

func scanServer(row scanner) (types.MemberServer, error) {
	var sv types.MemberServer
	var gpus, deployments, capacities string
	if err := row.Scan(&sv.ID, &sv.MemberID, &sv.Label, &gpus, &deployments, &sv.Registration, &sv.Problem, &capacities); err != nil {
		return sv, err
	}
	if err := json.Unmarshal([]byte(capacities), &sv.Capacities); err != nil {
		return sv, err
	}
	if len(sv.Capacities) == 0 {
		sv.Capacities = nil // none capped
	}
	var stored []storedGPU
	if err := json.Unmarshal([]byte(gpus), &stored); err != nil {
		return sv, err
	}
	sv.GPUs = fromStoredGPUs(stored)
	return sv, json.Unmarshal([]byte(deployments), &sv.Deployments)
}

func (s *Store) servers(ctx context.Context, where string, args ...any) ([]types.MemberServer, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT `+serverColumns+` FROM member_servers WHERE `+where+
		` ORDER BY member_id, position`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.MemberServer{}
	for rows.Next() {
		sv, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sv)
	}
	return out, rows.Err()
}

// Member answers a member with their servers, or a types.NotFound.
func (s *Store) Member(ctx context.Context, id string) (types.Member, error) {
	m := types.Member{ID: id}
	var created string
	err := s.read.QueryRowContext(ctx, `SELECT address, display_name, status, reason, standing_applied, created_at FROM members
		WHERE id = ?`, id).Scan(&m.Address, &m.DisplayName, &m.Status, &m.Reason, &m.StandingApplied, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return m, types.NotFound{Reason: fmt.Sprintf("no member has the id %s", id)}
	}
	if err != nil {
		return m, err
	}
	if m.CreatedAt, err = time.Parse(stamp, created); err != nil {
		return m, err
	}
	m.Servers, err = s.servers(ctx, `member_id = ?`, id)
	return m, err
}

// MemberByAddress answers the member who signs in with address, and whether
// there is one.
func (s *Store) MemberByAddress(ctx context.Context, address string) (types.Member, bool, error) {
	var id string
	err := s.read.QueryRowContext(ctx, `SELECT id FROM members WHERE address = ?`, address).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return types.Member{}, false, nil
	}
	if err != nil {
		return types.Member{}, false, err
	}
	m, err := s.Member(ctx, id)
	return m, err == nil, err
}

// ServersRegistering answers the members' servers fleet control has not
// taken yet, nor refused, but for those of members who are banned: those
// wait until the ban is lifted.
func (s *Store) ServersRegistering(ctx context.Context) ([]types.MemberServer, error) {
	return s.servers(ctx, `registration = ? AND member_id IN (SELECT id FROM members WHERE status = ?)`, types.Registering,
		types.Active)
}

// SetStanding bans a member, for reason, or lifts their ban, when status is
// types.Active, and marks the change not yet applied in fleet control. A
// member banned already, or not banned, is a types.Conflict. also, unless
// nil, runs in the same transaction.
func (s *Store) SetStanding(ctx context.Context, id, status, reason string, at time.Time, also func(*sql.Tx) error) (types.Member, error) {
	was := types.Active
	if status == types.Active {
		was = types.Banned
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE members SET status = ?, reason = ?, standing_applied = 0 WHERE id = ? AND status = ?`,
			status, reason, id, was)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			var is string
			err := tx.QueryRowContext(ctx, `SELECT status FROM members WHERE id = ?`, id).Scan(&is)
			if errors.Is(err, sql.ErrNoRows) {
				return types.NotFound{Reason: fmt.Sprintf("no member has the id %s", id)}
			}
			if err != nil {
				return err
			}
			if is == types.Banned {
				return types.Conflict{Reason: fmt.Sprintf("member %s is banned already", id)}
			}
			return types.Conflict{Reason: fmt.Sprintf("member %s is not banned", id)}
		}
		if also == nil {
			return nil
		}
		return also(tx)
	})
	if err != nil {
		return types.Member{}, err
	}
	return s.Member(ctx, id)
}

// members answers the members whose rows match where, newest first.
func (s *Store) members(ctx context.Context, where string, args ...any) ([]types.Member, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT id FROM members WHERE `+where+` ORDER BY created_at DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []types.Member{}
	for _, id := range ids {
		m, err := s.Member(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// Members answers every member, newest first.
func (s *Store) Members(ctx context.Context) ([]types.Member, error) { return s.members(ctx, `1 = 1`) }

// StandingsToApply answers the members whose standing fleet control has not
// applied yet.
func (s *Store) StandingsToApply(ctx context.Context) ([]types.Member, error) {
	return s.members(ctx, `standing_applied = 0`)
}

// StandingApplied records that fleet control has applied the member's
// standing as status. When the member's status has changed since, it
// records nothing: the new standing still waits.
func (s *Store) StandingApplied(ctx context.Context, id, status string) error {
	_, err := s.write.ExecContext(ctx, `UPDATE members SET standing_applied = 1 WHERE id = ? AND status = ?`, id, status)
	return err
}

// SetRegistration records what fleet control did with a member's server.
func (s *Store) SetRegistration(ctx context.Context, id, registration, problem string) error {
	res, err := s.write.ExecContext(ctx, `UPDATE member_servers SET registration = ?, problem = ? WHERE id = ?`,
		registration, problem, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return err
	}
	return types.NotFound{Reason: fmt.Sprintf("no member's server has the id %s", id)}
}

// RetireServer marks a member's server retired, with what also writes in the
// same transaction. A server retired already is a types.Conflict.
func (s *Store) RetireServer(ctx context.Context, id string, also func(*sql.Tx) error) (types.MemberServer, error) {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var registration string
		err := tx.QueryRowContext(ctx, `SELECT registration FROM member_servers WHERE id = ?`, id).Scan(&registration)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return types.NotFound{Reason: fmt.Sprintf("no member's server has the id %s", id)}
		case err != nil:
			return err
		case registration == types.Retired:
			return types.Conflict{Reason: fmt.Sprintf("the server %s is retired already", id)}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE member_servers SET registration = ?, problem = '' WHERE id = ?`, types.Retired, id); err != nil {
			return err
		}
		if also != nil {
			return also(tx)
		}
		return nil
	})
	if err != nil {
		return types.MemberServer{}, err
	}
	return s.Server(ctx, id)
}

// SetServerDeployments records the deployments a member's server runs now,
// and the caps on them, running also in the same transaction: types.Conflict
// for a retired server.
func (s *Store) SetServerDeployments(ctx context.Context, id string, deployments []string, caps map[string]int,
	also func(*sql.Tx) error) (types.MemberServer, error) {
	assigned, err := json.Marshal(deployments)
	if err != nil {
		return types.MemberServer{}, err
	}
	if caps == nil {
		caps = map[string]int{}
	}
	capped, err := json.Marshal(caps)
	if err != nil {
		return types.MemberServer{}, err
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var registration string
		err := tx.QueryRowContext(ctx, `SELECT registration FROM member_servers WHERE id = ?`, id).Scan(&registration)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return types.NotFound{Reason: fmt.Sprintf("no member's server has the id %s", id)}
		case err != nil:
			return err
		case registration == types.Retired:
			return types.Conflict{Reason: fmt.Sprintf("the server %s is retired, so it runs nothing", id)}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE member_servers SET deployments = ?, capacities = ? WHERE id = ?`,
			string(assigned), string(capped), id); err != nil {
			return err
		}
		if also != nil {
			return also(tx)
		}
		return nil
	})
	if err != nil {
		return types.MemberServer{}, err
	}
	return s.Server(ctx, id)
}
