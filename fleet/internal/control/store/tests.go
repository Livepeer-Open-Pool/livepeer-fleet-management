package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// ErrNoTest is the answer about the test of a deployment that has none.
var ErrNoTest = errors.New("this deployment has no test")

// PutTest gives a deployment its test, replacing any it had.
func (s *Store) PutTest(ctx context.Context, deploymentID string, t apptest.Test) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return s.change(ctx, func(tx *sql.Tx) error {
		if err := deploymentExists(tx, deploymentID); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO deployment_tests (deployment_id, test) VALUES (?, ?)
			ON CONFLICT (deployment_id) DO UPDATE SET test = excluded.test`, deploymentID, string(data))
		return err
	})
}

// Test reads a deployment's test.
func (s *Store) Test(ctx context.Context, deploymentID string) (apptest.Test, error) {
	var t apptest.Test
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := deploymentExists(tx, deploymentID); err != nil {
			return err
		}
		var data string
		err := tx.QueryRow(`SELECT test FROM deployment_tests WHERE deployment_id = ?`, deploymentID).Scan(&data)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoTest
		}
		if err != nil {
			return err
		}
		t, err = decodeTest(deploymentID, data)
		return err
	})
	return t, err
}

// DeleteTest removes a deployment's test.
func (s *Store) DeleteTest(ctx context.Context, deploymentID string) error {
	return s.change(ctx, func(tx *sql.Tx) error {
		if err := deploymentExists(tx, deploymentID); err != nil {
			return err
		}
		err := affected(tx.Exec(`DELETE FROM deployment_tests WHERE deployment_id = ?`, deploymentID))
		if errors.Is(err, ErrNotFound) {
			return ErrNoTest
		}
		return err
	})
}

// tests reads every deployment's test, in deployment id order.
func tests(tx *sql.Tx) ([]types.DeploymentTest, error) {
	rows, err := tx.Query(`SELECT deployment_id, test FROM deployment_tests ORDER BY deployment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.DeploymentTest{}
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		t, err := decodeTest(id, data)
		if err != nil {
			return nil, err
		}
		out = append(out, types.DeploymentTest{DeploymentID: id, Test: t})
	}
	return out, rows.Err()
}

func decodeTest(deploymentID, data string) (apptest.Test, error) {
	var t apptest.Test
	if err := json.Unmarshal([]byte(data), &t); err != nil {
		return t, fmt.Errorf("the test of deployment %s: %w", deploymentID, err)
	}
	return t, nil
}

func deploymentExists(tx *sql.Tx, id string) error {
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM deployments WHERE id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
