// Package store keeps fleet control's state in SQLite: the system of record
// for deployments, servers, their credentials' hashes and their assignments.
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the SQLite driver, in pure Go

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// Errors the store answers with.
var (
	ErrNotFound          = errors.New("not found")
	ErrExists            = errors.New("already exists")
	ErrInUse             = errors.New("still assigned to servers")
	ErrUnknownDeployment = errors.New("no such deployment")
)

//go:embed migrations/*.sql
var migrations embed.FS

// busyWait is how long SQLite waits for a lock another connection holds.
const busyWait = 5 * time.Second

// Store is fleet control's database. It is safe for concurrent use.
//
// It writes through one connection, so that writers take their turns in Go,
// each for as long as its context allows. SQLite takes one writer at a time
// anyway, and its own wait for the lock is not fair: on a busy disk it left
// some writers waiting out the whole of busyWait, and failing, while others
// came and went. Reads have connections of their own, which WAL lets go on
// while a write commits, and which refuse to write.
type Store struct{ write, read *sql.DB }

// Open opens the database at path, creating it if need be, and applies the
// migrations it has not applied yet, each once, in order.
func Open(path string) (*Store, error) {
	dsn := "file:" + path + fmt.Sprintf("?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(%d)", busyWait.Milliseconds())
	write, err := sql.Open("sqlite", dsn+"&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	write.SetMaxOpenConns(1)
	read, err := sql.Open("sqlite", dsn+"&_pragma=query_only(1)")
	if err != nil {
		write.Close()
		return nil, err
	}
	s := &Store{write: write, read: read}
	if err := s.migrate(); err != nil {
		s.Close()
		return nil, fmt.Errorf("store %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) migrate() error {
	if _, err := s.write.Exec(`CREATE TABLE IF NOT EXISTS migrations (name TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		err := s.tx(context.Background(), func(tx *sql.Tx) error {
			var done int
			if err := tx.QueryRow(`SELECT count(*) FROM migrations WHERE name = ?`, name).Scan(&done); err != nil || done > 0 {
				return err
			}
			body, err := migrations.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(string(body)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			_, err = tx.Exec(`INSERT INTO migrations (name) VALUES (?)`, name)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return errors.Join(s.write.Close(), s.read.Close()) }

// PutDeployment creates a deployment, or replaces the one with its id.
func (s *Store) PutDeployment(ctx context.Context, d types.Deployment) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		command, err := json.Marshal(orEmpty(d.Command))
		if err != nil {
			return err
		}
		env, err := json.Marshal(append([]types.EnvVar{}, d.Env...))
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO deployments (id, capability, image, port, mode, capacity, price_usd, price_unit, events_path,
			  command, env, gpus, shm_size, cache_path, envelope)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET capability = excluded.capability, image = excluded.image, port = excluded.port,
			  mode = excluded.mode, capacity = excluded.capacity, price_usd = excluded.price_usd,
			  price_unit = excluded.price_unit, events_path = excluded.events_path, command = excluded.command,
			  env = excluded.env, gpus = excluded.gpus, shm_size = excluded.shm_size, cache_path = excluded.cache_path,
			  envelope = excluded.envelope`,
			d.ID, d.Capability, d.Image, d.Port, d.Mode, d.Capacity, d.PriceUSD, d.PriceUnit, d.EventsPath,
			string(command), string(env), d.GPUs, d.ShmSize, d.CachePath, d.Envelope)
		return err
	})
}

const deploymentColumns = `id, capability, image, port, mode, capacity, price_usd, price_unit, events_path,
	command, env, gpus, shm_size, cache_path, envelope`

func scanDeployment(row interface{ Scan(...any) error }) (types.Deployment, error) {
	var d types.Deployment
	var command, env string
	err := row.Scan(&d.ID, &d.Capability, &d.Image, &d.Port, &d.Mode, &d.Capacity, &d.PriceUSD, &d.PriceUnit, &d.EventsPath,
		&command, &env, &d.GPUs, &d.ShmSize, &d.CachePath, &d.Envelope)
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal([]byte(command), &d.Command); err != nil {
		return d, fmt.Errorf("deployment %s's command: %w", d.ID, err)
	}
	if err := json.Unmarshal([]byte(env), &d.Env); err != nil {
		return d, fmt.Errorf("deployment %s's environment: %w", d.ID, err)
	}
	return d, nil
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// Deployment reads one deployment.
func (s *Store) Deployment(ctx context.Context, id string) (types.Deployment, error) {
	d, err := scanDeployment(s.read.QueryRowContext(ctx, `SELECT `+deploymentColumns+` FROM deployments WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// Deployments reads every deployment, in id order.
func (s *Store) Deployments(ctx context.Context) ([]types.Deployment, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT `+deploymentColumns+` FROM deployments ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.Deployment{}
	for rows.Next() {
		d, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DeleteDeployment removes a deployment no server is assigned.
func (s *Store) DeleteDeployment(ctx context.Context, id string) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		var assigned int
		if err := tx.QueryRow(`SELECT count(*) FROM assignments WHERE deployment_id = ?`, id).Scan(&assigned); err != nil {
			return err
		}
		if assigned > 0 {
			return ErrInUse
		}
		return affected(tx.Exec(`DELETE FROM deployments WHERE id = ?`, id))
	})
}

// AddServer adds a server, with its assignments, each on probation, and its
// credential's SHA-256.
func (s *Store) AddServer(ctx context.Context, id, owner string, deployments []string, credentialSHA256 string, at time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRow(`SELECT count(*) FROM servers WHERE id = ?`, id).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			return ErrExists
		}
		if _, err := tx.Exec(`INSERT INTO servers (id, owner_id, credential_sha256, created_at) VALUES (?, ?, ?, ?)`,
			id, owner, credentialSHA256, at.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		return assign(tx, id, deployments, at)
	})
}

// leavingReason is what a leaving instance says, for people to read.
const leavingReason = "taken off this server: it goes once its sessions finish"

// assign replaces a server's assignments at at. One it keeps keeps its
// rotation; a new one starts on probation. One it no longer has leaves: out
// of rotation and held, so it takes no new session, but still served to the
// relays, so its sessions finish, until it is removed. One assigned again
// while leaving stays, on probation, released.
func assign(tx *sql.Tx, id string, deployments []string, at time.Time) error {
	keep, err := json.Marshal(deployments)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE assignments SET rotation = ?, hold = 1, reason = ?, leaving_since = ?,
		  leaving_revision = (SELECT number + 1 FROM revision WHERE id = 1)
		WHERE server_id = ? AND leaving_revision = 0 AND deployment_id NOT IN (SELECT value FROM json_each(?))`,
		types.OutOfIt, leavingReason, at.UTC().Format(sortable), id, string(keep)); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE assignments SET rotation = ?, hold = 0, reason = '', failures = 0, passes = 0, leaving_since = '',
		  leaving_revision = 0
		WHERE server_id = ? AND leaving_revision > 0 AND deployment_id IN (SELECT value FROM json_each(?))`,
		types.Probation, id, string(keep)); err != nil {
		return err
	}
	for _, d := range deployments {
		deployment, err := scanDeployment(tx.QueryRow(`SELECT `+deploymentColumns+` FROM deployments WHERE id = ?`, d))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrUnknownDeployment, d)
		}
		if err != nil {
			return err
		}
		// A new instance runs the deployment's current spec from the start.
		if _, err := tx.Exec(`INSERT OR IGNORE INTO assignments (server_id, deployment_id, deployed) VALUES (?, ?, ?)`,
			id, d, deployment.Spec().Key()); err != nil {
			return err
		}
	}
	return nil
}

// AssignDeployments replaces a server's assignments at at.
func (s *Store) AssignDeployments(ctx context.Context, id string, deployments []string, at time.Time) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		if err := serverExists(tx, id); err != nil {
			return err
		}
		return assign(tx, id, deployments, at)
	})
}

// RemoveInstance removes a server's instance of a deployment.
func (s *Store) RemoveInstance(ctx context.Context, serverID, deploymentID string) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`DELETE FROM assignments WHERE server_id = ? AND deployment_id = ?`, serverID, deploymentID))
	})
}

// ReplaceCredential gives a server a new credential's SHA-256; the old one
// stops working.
func (s *Store) ReplaceCredential(ctx context.Context, id, credentialSHA256 string) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`UPDATE servers SET credential_sha256 = ? WHERE id = ?`, credentialSHA256, id))
	})
}

// RemoveServer removes a server and its assignments.
func (s *Store) RemoveServer(ctx context.Context, id string) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		return affected(tx.Exec(`DELETE FROM servers WHERE id = ?`, id))
	})
}

// Server reads one server.
func (s *Store) Server(ctx context.Context, id string) (types.Server, error) {
	all, err := s.servers(ctx, `WHERE s.id = ?`, id)
	if err != nil {
		return types.Server{}, err
	}
	if len(all) == 0 {
		return types.Server{}, ErrNotFound
	}
	return all[0], nil
}

// Servers reads every server, in id order.
func (s *Store) Servers(ctx context.Context) ([]types.Server, error) { return s.servers(ctx, "") }

// ServerByCredential finds the server whose credential has this SHA-256.
func (s *Store) ServerByCredential(ctx context.Context, credentialSHA256 string) (string, error) {
	var id string
	err := s.read.QueryRowContext(ctx, `SELECT id FROM servers WHERE credential_sha256 = ?`, credentialSHA256).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// servers reads the servers a WHERE clause on "s" picks, with their
// instances and their last status.
func (s *Store) servers(ctx context.Context, where string, args ...any) ([]types.Server, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT s.id, s.owner_id, s.created_at, s.retiring_revision, s.retiring_at,
		  coalesce(st.relay_id, ''), coalesce(st.sessions, 0), coalesce(st.revision, 0), coalesce(st.seen_at, ''),
		  coalesce(st.instances, '{}'), coalesce(st.agent_image, ''), coalesce(st.seen_at, s.last_seen_at),
		  a.deployment_id, a.rotation, a.hold, a.reason, a.failures, a.passes, a.deployed, a.upgrading_since, a.upgrade_revision,
		  a.leaving_since, a.leaving_revision, a.capacity, a.drain_warned, a.rollout_gave_up_at
		FROM servers s LEFT JOIN assignments a ON a.server_id = s.id LEFT JOIN server_status st ON st.server_id = s.id `+where+`
		ORDER BY s.id, a.deployment_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.Server{}
	for rows.Next() {
		var srv types.Server
		var created, retiringAt, seenAt, lastSeen, instances string
		var deployment, rotation, reason, deployed, since, leavingSince, gaveUp sql.NullString
		var hold, warned sql.NullBool
		var failures, passes, upgradeRevision, leavingRevision, capacity sql.NullInt64
		if err := rows.Scan(&srv.ID, &srv.OwnerID, &created, &srv.RetiringRevision, &retiringAt,
			&srv.Status.RelayID, &srv.Status.Sessions, &srv.Status.Revision, &seenAt, &instances, &srv.Status.AgentImage, &lastSeen,
			&deployment, &rotation, &hold, &reason, &failures, &passes, &deployed, &since, &upgradeRevision,
			&leavingSince, &leavingRevision, &capacity, &warned, &gaveUp); err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].ID != srv.ID {
			if srv.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
				return nil, err
			}
			srv.Retiring = srv.RetiringRevision > 0
			if srv.RetiringAt, err = parseOptional(retiringAt); err != nil {
				return nil, err
			}
			if srv.Status.SeenAt, err = parseOptional(seenAt); err != nil {
				return nil, err
			}
			if srv.LastSeenAt, err = parseOptional(lastSeen); err != nil {
				return nil, err
			}
			if err := json.Unmarshal([]byte(instances), &srv.Status.Instances); err != nil {
				return nil, fmt.Errorf("server %s's status: %w", srv.ID, err)
			}
			srv.Deployments, srv.Instances = []string{}, []types.Instance{}
			out = append(out, srv)
		}
		if deployment.Valid {
			last := &out[len(out)-1]
			upgrading, err := parseOptional(since.String)
			if err != nil {
				return nil, err
			}
			leaving, err := parseOptional(leavingSince.String)
			if err != nil {
				return nil, err
			}
			putBack, err := parseOptional(gaveUp.String)
			if err != nil {
				return nil, err
			}
			// A leaving instance is still the server's, but no longer what it runs.
			if leavingRevision.Int64 == 0 {
				last.Deployments = append(last.Deployments, deployment.String)
			}
			last.Instances = append(last.Instances, types.Instance{DeploymentID: deployment.String, Rotation: rotation.String,
				Hold: hold.Bool, Reason: reason.String, Failures: int(failures.Int64), Passes: int(passes.Int64),
				Deployed: deployed.String, UpgradingSince: upgrading, UpgradeRevision: upgradeRevision.Int64,
				DrainWarned: warned.Bool, RolloutGaveUpAt: putBack,
				LeavingSince: leaving, LeavingRevision: leavingRevision.Int64, Capacity: int(capacity.Int64)})
		}
	}
	return out, rows.Err()
}

// parseOptional reads a time kept as text, empty when there is none.
func parseOptional(text string) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, text)
}

func serverExists(tx *sql.Tx, id string) error {
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM servers WHERE id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// affected turns an UPDATE or DELETE that touched no row into ErrNotFound.
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return err
		}
		return ErrNotFound
	}
	return nil
}

// RelayView reads what relays serve, and the revision it is as of, in one
// transaction, so a relay never sees half of a change.
func (s *Store) RelayView(ctx context.Context) (types.RelayView, error) {
	var view types.RelayView
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT number FROM revision WHERE id = 1`).Scan(&view.Revision); err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT ` + deploymentColumns + ` FROM deployments ORDER BY id`)
		if err != nil {
			return err
		}
		view.Deployments = []types.Deployment{}
		for rows.Next() {
			d, err := scanDeployment(rows)
			if err != nil {
				rows.Close()
				return err
			}
			view.Deployments = append(view.Deployments, d)
		}
		rows.Close()
		if view.Tests, err = tests(tx); err != nil {
			return err
		}
		rows, err = tx.Query(`SELECT s.id, s.owner_id, s.credential_sha256, coalesce(group_concat(a.deployment_id, ','), ''),
			  coalesce(group_concat(CASE WHEN a.rotation = 'in' THEN a.deployment_id END, ','), ''),
			  coalesce(json_group_object(a.deployment_id, a.deployed) FILTER (WHERE a.deployment_id IS NOT NULL), '{}'),
			  coalesce(json_group_object(a.deployment_id, CASE WHEN a.capacity > 0 THEN a.capacity ELSE d.capacity END)
			    FILTER (WHERE a.deployment_id IS NOT NULL), '{}')
			FROM servers s LEFT JOIN assignments a ON a.server_id = s.id LEFT JOIN deployments d ON d.id = a.deployment_id
			GROUP BY s.id ORDER BY s.id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		view.Servers = []types.RelayServer{}
		for rows.Next() {
			var srv types.RelayServer
			var deployments, inRotation, deployed, capacities string
			if err := rows.Scan(&srv.ID, &srv.OwnerID, &srv.CredentialSHA256, &deployments, &inRotation, &deployed, &capacities); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(deployed), &srv.Deployed); err != nil {
				return fmt.Errorf("server %s's specs: %w", srv.ID, err)
			}
			if err := json.Unmarshal([]byte(capacities), &srv.Capacities); err != nil {
				return fmt.Errorf("server %s's capacities: %w", srv.ID, err)
			}
			srv.Deployments, srv.InRotation = splitSorted(deployments), splitSorted(inRotation)
			view.Servers = append(view.Servers, srv)
		}
		return rows.Err()
	})
	return view, err
}

// splitSorted splits a group_concat of ids into a sorted list.
func splitSorted(joined string) []string {
	out := []string{}
	if joined != "" {
		out = strings.Split(joined, ",")
		sort.Strings(out)
	}
	return out
}
