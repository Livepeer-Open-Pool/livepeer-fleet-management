package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
)

// Due answers the payments of approved payouts still to be paid or being
// sent, the oldest week first and by owner within a week, each with every
// transaction signed for it.
func (s *Store) Due(ctx context.Context) ([]types.Payment, error) {
	return s.payments(ctx, `o.status = ? AND p.state IN (?, ?)`, types.Approved, types.ToPay, types.Sending)
}

// Payments answers every payment of the week starting start, each with
// every transaction signed for it.
func (s *Store) Payments(ctx context.Context, start time.Time) ([]types.Payment, error) {
	return s.payments(ctx, `p.window_start = ?`, start.Format(day))
}

func (s *Store) payments(ctx context.Context, where string, args ...any) ([]types.Payment, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT p.window_start, p.owner_id, l.address, l.amount_wei, p.state, COALESCE(p.nonce, 0),
		p.problem FROM payments p
		JOIN payout_lines l ON l.window_start = p.window_start AND l.owner_id = p.owner_id
		JOIN payouts o ON o.window_start = p.window_start
		WHERE `+where+` ORDER BY p.window_start, p.owner_id`, args...)
	if err != nil {
		return nil, err
	}
	var out []types.Payment
	for rows.Next() {
		var p types.Payment
		var start string
		var nonce int64
		if err := rows.Scan(&start, &p.OwnerID, &p.Address, &p.AmountWei, &p.State, &nonce, &p.Problem); err != nil {
			rows.Close()
			return nil, err
		}
		if p.WindowStart, err = time.Parse(day, start); err != nil {
			rows.Close()
			return nil, err
		}
		p.Nonce = uint64(nonce)
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Txs, err = s.txs(ctx, out[i].WindowStart, out[i].OwnerID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) txs(ctx context.Context, start time.Time, owner string) ([]types.Tx, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT hash, raw, gas_price_wei, signed_at FROM payment_txs WHERE window_start = ? AND owner_id = ?
		ORDER BY signed_at, rowid`, start.Format(day), owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.Tx
	for rows.Next() {
		var t types.Tx
		var raw, signed string
		if err := rows.Scan(&t.Hash, &raw, &t.GasPriceWei, &signed); err != nil {
			return nil, err
		}
		if t.Raw, err = hex.DecodeString(raw); err != nil {
			return nil, err
		}
		if t.SignedAt, err = time.Parse(stamp, signed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func addTx(ctx context.Context, tx *sql.Tx, start, owner string, t types.Tx) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO payment_txs (hash, window_start, owner_id, raw, gas_price_wei, signed_at)
		VALUES (?, ?, ?, ?, ?, ?)`, t.Hash, start, owner, hex.EncodeToString(t.Raw), t.GasPriceWei, t.SignedAt.UTC().Format(stamp))
	return err
}

// Sign keeps a payment's first transaction, at nonce, before it is
// broadcast: from then on the payment is sending. A payment already signed,
// or a nonce another payment holds, is a types.Conflict, refused by the
// database.
func (s *Store) Sign(ctx context.Context, start time.Time, owner string, nonce uint64, t types.Tx) error {
	week := start.Format(day)
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE payments SET state = ?, nonce = ?, problem = '' WHERE window_start = ? AND owner_id = ?
			AND state = ?`, types.Sending, int64(nonce), week, owner, types.ToPay)
		var e *sqlite.Error
		if errors.As(err, &e) && e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
			return types.Conflict{Reason: fmt.Sprintf("another payment holds the wallet's nonce %d", nonce)}
		}
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			return types.Conflict{Reason: fmt.Sprintf("%s's payment of the week of %s is not waiting to be signed", owner, week)}
		}
		return addTx(ctx, tx, week, owner, t)
	})
}

// Replace keeps another transaction for a payment being sent, at the
// payment's nonce, before it is broadcast.
func (s *Store) Replace(ctx context.Context, start time.Time, owner string, t types.Tx) error {
	week := start.Format(day)
	return s.tx(ctx, func(tx *sql.Tx) error {
		var state string
		err := tx.QueryRowContext(ctx, `SELECT state FROM payments WHERE window_start = ? AND owner_id = ?`, week, owner).Scan(&state)
		if err != nil || state != types.Sending {
			if err == nil {
				err = types.Conflict{Reason: fmt.Sprintf("%s's payment of the week of %s is %s, not sending", owner, week, state)}
			}
			return err
		}
		return addTx(ctx, tx, week, owner, t)
	})
}

// MaxNonce answers the highest nonce any payment has used; ok is false
// before the first is signed.
func (s *Store) MaxNonce(ctx context.Context) (uint64, bool, error) {
	var n sql.NullInt64
	if err := s.read.QueryRowContext(ctx, `SELECT MAX(nonce) FROM payments`).Scan(&n); err != nil || !n.Valid {
		return 0, false, err
	}
	return uint64(n.Int64), true, nil
}

// Paid records that the transaction hash paid a payment being sent, and
// the payout as paid once every included line is. A payment not being sent
// is a types.Conflict: a payment is paid once.
func (s *Store) Paid(ctx context.Context, start time.Time, owner, hash string, at time.Time) error {
	week := start.Format(day)
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE payments SET state = ?, tx_hash = ?, problem = '' WHERE window_start = ? AND owner_id = ?
			AND state = ?`, types.Paid, hash, week, owner, types.Sending)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			return types.Conflict{Reason: fmt.Sprintf("%s's payment of the week of %s is not being sent", owner, week)}
		}
		var left int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM payments WHERE window_start = ? AND state != ?`, week,
			types.Paid).Scan(&left); err != nil || left > 0 {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE payouts SET status = ?, paid_at = ?, problem = '' WHERE window_start = ? AND status = ?`,
			types.Paid, at.UTC().Format(stamp), week, types.Approved)
		return err
	})
}

// Fail records that a payment can never be paid by what was signed for it,
// saying why.
func (s *Store) Fail(ctx context.Context, start time.Time, owner, problem string) error {
	_, err := s.write.ExecContext(ctx, `UPDATE payments SET state = ?, problem = ? WHERE window_start = ? AND owner_id = ?
		AND state IN (?, ?)`, types.Failed, problem, start.Format(day), owner, types.ToPay, types.Sending)
	return err
}

// Note records what a payment waits for.
func (s *Store) Note(ctx context.Context, start time.Time, owner, problem string) error {
	_, err := s.write.ExecContext(ctx, `UPDATE payments SET problem = ? WHERE window_start = ? AND owner_id = ?`, problem,
		start.Format(day), owner)
	return err
}

// Retry puts an approved payout's failed payments back in line to be paid,
// their transactions, which can never be mined, forgotten. A payout with no
// failed payment is a types.Conflict. also, unless nil, runs in the same
// transaction, given how many were put back.
func (s *Store) Retry(ctx context.Context, start time.Time, also func(*sql.Tx, int) error) (int, error) {
	week := start.Format(day)
	var n int64
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var status string
		err := tx.QueryRowContext(ctx, `SELECT status FROM payouts WHERE window_start = ?`, week).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return types.NotFound{Reason: fmt.Sprintf("the week of %s has no payout", week)}
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM payment_txs WHERE (window_start, owner_id) IN
			(SELECT window_start, owner_id FROM payments WHERE window_start = ? AND state = ?)`, week, types.Failed); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE payments SET state = ?, nonce = NULL, problem = '' WHERE window_start = ? AND state = ?`,
			types.ToPay, week, types.Failed)
		if err != nil {
			return err
		}
		if n, err = res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			return types.Conflict{Reason: fmt.Sprintf("the payout of the week of %s has no failed payment", week)}
		}
		if also != nil {
			return also(tx, int(n))
		}
		return nil
	})
	return int(n), err
}

// SetPayoutProblem records what holds a payout's payments up; empty clears
// it.
func (s *Store) SetPayoutProblem(ctx context.Context, start time.Time, problem string) error {
	_, err := s.write.ExecContext(ctx, `UPDATE payouts SET problem = ? WHERE window_start = ?`, problem, start.Format(day))
	return err
}

// Owed answers what approved payouts still have to pay: every payment not
// paid yet.
func (s *Store) Owed(ctx context.Context) (string, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT l.amount_wei FROM payments p
		JOIN payout_lines l ON l.window_start = p.window_start AND l.owner_id = p.owner_id WHERE p.state != ?`, types.Paid)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	sum := new(big.Int)
	for rows.Next() {
		var amount string
		if err := rows.Scan(&amount); err != nil {
			return "", err
		}
		n, ok := new(big.Int).SetString(amount, 10)
		if !ok {
			return "", fmt.Errorf("a stored amount %q is not a number", amount)
		}
		sum.Add(sum, n)
	}
	return sum.String(), rows.Err()
}

// OwnerLines answers an owner's line in each week's payout, by the week's
// Monday, with its payment.
func (s *Store) OwnerLines(ctx context.Context, owner string) (map[time.Time]types.Line, error) {
	rows, err := s.read.QueryContext(ctx, `SELECT l.window_start, l.state, l.reason, COALESCE(p.state, 'none'), COALESCE(p.tx_hash, '')
		FROM payout_lines l LEFT JOIN payments p ON p.window_start = l.window_start AND p.owner_id = l.owner_id
		WHERE l.owner_id = ?`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[time.Time]types.Line{}
	for rows.Next() {
		var start string
		l := types.Line{OwnerID: owner}
		if err := rows.Scan(&start, &l.State, &l.Reason, &l.Payment, &l.TxHash); err != nil {
			return nil, err
		}
		week, err := time.Parse(day, start)
		if err != nil {
			return nil, err
		}
		out[week] = l
	}
	return out, rows.Err()
}
