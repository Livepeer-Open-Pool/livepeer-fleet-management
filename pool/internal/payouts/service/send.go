package service

import (
	"context"
	"crypto/ecdsa"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
)

// Paying must never pay twice. Each payment's transactions are kept before
// they are broadcast, and they all use the payment's one nonce, so at most
// one of them can be mined. After a restart the kept transactions are sent
// again, never signed anew. A payment fails only when nothing signed for it
// can ever be mined: its transaction was mined and reverted, or the
// transfer was refused before anything was signed. One whose nonce was
// spent with no receipt to show for it waits for the receipt, however long
// the chain's index lags, because the payout wallet is the pool's alone and
// only one of the payment's own transactions can have spent it. Payments go
// out one at a time, so nonces never leave a gap or meet.

// Chain is the Ethereum node the payout wallet sends through; go-ethereum's
// ethclient is one.
type Chain interface {
	ChainID(ctx context.Context) (*big.Int, error)
	BalanceAt(ctx context.Context, account common.Address, block *big.Int) (*big.Int, error)
	NonceAt(ctx context.Context, account common.Address, block *big.Int) (uint64, error)
	PendingNonceAt(ctx context.Context, account common.Address) (uint64, error)
	SuggestGasPrice(ctx context.Context) (*big.Int, error)
	EstimateGas(ctx context.Context, msg ethereum.CallMsg) (uint64, error)
	SendTransaction(ctx context.Context, tx *ethtypes.Transaction) error
	TransactionReceipt(ctx context.Context, hash common.Hash) (*ethtypes.Receipt, error)
}

// Sender is the region's payout wallet, sending approved payouts.
type Sender struct {
	Store        *store.Store
	Chain        Chain
	Key          *ecdsa.PrivateKey
	ChainID      int64         // the chain it pays on; nothing is sent through a node on another
	ReplaceAfter time.Duration // how long a transaction may wait unmined before it is replaced with a higher fee
	Now          func() time.Time
	Log          *slog.Logger
}

func (s *Sender) address() common.Address { return crypto.PubkeyToAddress(s.Key.PublicKey) }

// checkChain refuses a node on another chain: a payment signed for one
// chain must not be sent on another.
func (s *Sender) checkChain(ctx context.Context) error {
	id, err := s.Chain.ChainID(ctx)
	if err != nil {
		return fmt.Errorf("the chain did not say which it is: %w", err)
	}
	if id.Cmp(big.NewInt(s.ChainID)) != 0 {
		return fmt.Errorf("the chain's node answers as chain %s; the payout wallet pays on chain %d", id, s.ChainID)
	}
	return nil
}

// Send moves approved payouts' payments forward, the oldest week first:
// it sees the payment in flight through, then signs, keeps and broadcasts
// the next. It stops at a payment still in flight, or a wallet that cannot
// cover the next, and picks up there on the next pass.
func (s *Sender) Send(ctx context.Context) {
	if err := s.checkChain(ctx); err != nil {
		s.Log.Error("payouts not sent", "event", "payout_chain_refused", "error", err.Error())
		return
	}
	due, err := s.Store.Due(ctx)
	if err != nil {
		s.Log.Error("could not read the payments due", "event", "payouts_store_failed", "error", err.Error())
		return
	}
	for _, p := range due {
		var settled bool
		if p.State == types.Sending {
			settled, err = s.settle(ctx, p)
		} else {
			settled, err = s.sign(ctx, p)
		}
		if err != nil {
			s.Log.Warn("a payment did not move; trying again on the next pass", "event", "payment_waiting",
				"week", p.WindowStart.Format(day), "owner", p.OwnerID, "error", err.Error())
			return
		}
		if !settled {
			return
		}
	}
}

// settle sees a payment's kept transactions through, and says whether the
// payment is settled, paid or failed, so the next may go.
func (s *Sender) settle(ctx context.Context, p types.Payment) (bool, error) {
	for _, t := range p.Txs {
		receipt, err := s.Chain.TransactionReceipt(ctx, common.HexToHash(t.Hash))
		if errors.Is(err, ethereum.NotFound) || indexing(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if receipt.Status == ethtypes.ReceiptStatusSuccessful {
			if err := s.Store.Paid(ctx, p.WindowStart, p.OwnerID, t.Hash, s.Now()); err != nil {
				return false, err
			}
			s.Log.Info("payment made", "event", "payment_paid", "week", p.WindowStart.Format(day), "owner", p.OwnerID,
				"to", p.Address, "amount_wei", p.AmountWei, "tx_hash", t.Hash)
			return true, nil
		}
		problem := fmt.Sprintf("its transaction %s was mined and reverted; nothing was paid", t.Hash)
		s.Log.Error("payment failed", "event", "payment_failed", "week", p.WindowStart.Format(day), "owner", p.OwnerID,
			"problem", problem)
		return true, s.Store.Fail(ctx, p.WindowStart, p.OwnerID, problem)
	}

	// None of its transactions shows a receipt. If the wallet's nonce has
	// passed the payment's, one of them was mined: wait for its receipt.
	spent, err := s.Chain.NonceAt(ctx, s.address(), nil)
	if err != nil {
		return false, err
	}
	if spent > p.Nonce {
		problem := fmt.Sprintf("the wallet's nonce %d is spent; waiting for the chain to show the receipt of the transaction that spent it",
			p.Nonce)
		if p.Problem != problem {
			s.Log.Warn("a payment's receipt is late", "event", "payment_receipt_late", "week", p.WindowStart.Format(day),
				"owner", p.OwnerID, "nonce", p.Nonce)
		}
		return false, s.Store.Note(ctx, p.WindowStart, p.OwnerID, problem)
	}

	// Not mined. Replace the newest transaction if it has waited long
	// enough, else send it again: a node that lost it, or was never
	// reached, takes it now.
	newest := p.Txs[len(p.Txs)-1]
	tx := new(ethtypes.Transaction)
	if err := tx.UnmarshalBinary(newest.Raw); err != nil {
		return false, fmt.Errorf("a kept transaction: %w", err)
	}
	if s.Now().Sub(newest.SignedAt) >= s.ReplaceAfter {
		return false, s.replace(ctx, p, tx)
	}
	if err := s.Chain.SendTransaction(ctx, tx); err != nil && !known(err) {
		return false, err
	}
	return false, nil
}

// replace signs, keeps and broadcasts a transaction at the payment's nonce
// with a higher fee: the market's, with headroom, and at least an eighth
// above the one it replaces, so the network takes it in its place.
func (s *Sender) replace(ctx context.Context, p types.Payment, old *ethtypes.Transaction) error {
	price, err := s.price(ctx)
	if err != nil {
		return err
	}
	bumped := new(big.Int).Add(new(big.Int).Div(new(big.Int).Mul(old.GasPrice(), big.NewInt(9)), big.NewInt(8)), big.NewInt(1))
	if price.Cmp(bumped) < 0 {
		price = bumped
	}
	tx, err := s.signTx(p.Nonce, *old.To(), old.Value(), old.Gas(), price)
	if err != nil {
		return err
	}
	kept, err := keep(tx, s.Now())
	if err != nil {
		return err
	}
	if err := s.Store.Replace(ctx, p.WindowStart, p.OwnerID, kept); err != nil {
		return err
	}
	s.Log.Warn("a payment's transaction waited too long; replaced with a higher fee", "event", "payment_replaced",
		"week", p.WindowStart.Format(day), "owner", p.OwnerID, "nonce", p.Nonce, "old", old.Hash().Hex(), "new", kept.Hash,
		"gas_price_wei", kept.GasPriceWei)
	if err := s.Chain.SendTransaction(ctx, tx); err != nil && !known(err) {
		return err
	}
	return nil
}

// price is the market's gas price with a quarter's headroom, so a small rise
// between signing and mining does not strand the payment.
func (s *Sender) price(ctx context.Context) (*big.Int, error) {
	suggested, err := s.Chain.SuggestGasPrice(ctx)
	if err != nil {
		return nil, err
	}
	return new(big.Int).Div(new(big.Int).Mul(suggested, big.NewInt(5)), big.NewInt(4)), nil
}

func (s *Sender) signTx(nonce uint64, to common.Address, value *big.Int, gas uint64, price *big.Int) (*ethtypes.Transaction, error) {
	return ethtypes.SignTx(ethtypes.NewTx(&ethtypes.LegacyTx{Nonce: nonce, To: &to, Value: value, Gas: gas, GasPrice: price}),
		ethtypes.LatestSignerForChainID(big.NewInt(s.ChainID)), s.Key)
}

func keep(tx *ethtypes.Transaction, at time.Time) (types.Tx, error) {
	raw, err := tx.MarshalBinary()
	return types.Tx{Hash: tx.Hash().Hex(), Raw: raw, GasPriceWei: tx.GasPrice().String(), SignedAt: at}, err
}

// sign signs, keeps and broadcasts a payment's first transaction. It says
// whether the payment is settled, as it is when the transfer is refused
// before anything is signed; a wallet that cannot cover it is a problem on
// its payout, and the payment waits.
func (s *Sender) sign(ctx context.Context, p types.Payment) (bool, error) {
	amount, ok := new(big.Int).SetString(p.AmountWei, 10)
	if !ok {
		return false, fmt.Errorf("a kept amount %q is not a number", p.AmountWei)
	}
	from, to := s.address(), common.HexToAddress(p.Address)
	price, err := s.price(ctx)
	if err != nil {
		return false, err
	}
	gas, err := s.Chain.EstimateGas(ctx, ethereum.CallMsg{From: from, To: &to, Value: amount})
	switch {
	case err != nil && strings.Contains(strings.ToLower(err.Error()), "insufficient funds"):
		return false, s.short(ctx, p, amount, price, 21000)
	case err != nil:
		problem := "the transfer was refused before anything was signed: " + err.Error()
		s.Log.Error("payment failed", "event", "payment_failed", "week", p.WindowStart.Format(day), "owner", p.OwnerID,
			"problem", problem)
		return true, s.Store.Fail(ctx, p.WindowStart, p.OwnerID, problem)
	}
	balance, err := s.Chain.BalanceAt(ctx, from, nil)
	if err != nil {
		return false, err
	}
	if balance.Cmp(cost(amount, price, gas)) < 0 {
		return false, s.short(ctx, p, amount, price, gas)
	}
	nonce, err := s.Chain.PendingNonceAt(ctx, from)
	if err != nil {
		return false, err
	}
	if kept, ok, err := s.Store.MaxNonce(ctx); err != nil {
		return false, err
	} else if ok && kept+1 > nonce {
		nonce = kept + 1
	}
	tx, err := s.signTx(nonce, to, amount, gas, price)
	if err != nil {
		return false, err
	}
	t, err := keep(tx, s.Now())
	if err != nil {
		return false, err
	}
	// Kept before it is broadcast: from here on this is the payment's
	// transaction, and its nonce the payment's.
	if err := s.Store.Sign(ctx, p.WindowStart, p.OwnerID, nonce, t); err != nil {
		return false, err
	}
	if err := s.Store.SetPayoutProblem(ctx, p.WindowStart, ""); err != nil {
		return false, err
	}
	s.Log.Info("payment signed", "event", "payment_signed", "week", p.WindowStart.Format(day), "owner", p.OwnerID,
		"to", p.Address, "amount_wei", p.AmountWei, "nonce", nonce, "tx_hash", t.Hash)
	if err := s.Chain.SendTransaction(ctx, tx); err != nil && !known(err) {
		s.Log.Warn("a payment's transaction was not broadcast; it is sent again on the next pass", "event", "payment_not_broadcast",
			"week", p.WindowStart.Format(day), "owner", p.OwnerID, "tx_hash", t.Hash, "error", err.Error())
	}
	return false, nil
}

func cost(amount, price *big.Int, gas uint64) *big.Int {
	return new(big.Int).Add(amount, new(big.Int).Mul(price, new(big.Int).SetUint64(gas)))
}

// short records on the payment's payout that the wallet cannot cover it, and
// by how much.
func (s *Sender) short(ctx context.Context, p types.Payment, amount, price *big.Int, gas uint64) error {
	balance, err := s.Chain.BalanceAt(ctx, s.address(), nil)
	if err != nil {
		return err
	}
	need := cost(amount, price, gas)
	problem := fmt.Sprintf("the payout wallet %s holds %s wei and the next payment needs %s wei with gas; add at least %s wei",
		s.address().Hex(), balance, need, new(big.Int).Sub(need, balance))
	s.Log.Warn("the payout wallet cannot cover the next payment", "event", "payout_wallet_short", "week", p.WindowStart.Format(day),
		"balance_wei", balance.String(), "needs_wei", need.String())
	return s.Store.SetPayoutProblem(ctx, p.WindowStart, problem)
}

// indexing says whether a node could not answer for a receipt because it
// is still indexing its transactions, as a node does for a while after it
// starts. That is no receipt yet: sending the kept transaction again, or
// replacing it at its nonce, cannot pay twice, and a spent nonce still waits
// for the receipt.
func indexing(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "indexing is in progress")
}

// known says whether a node refused a transaction because it has it
// already, or has mined it or another at its nonce: sending it again is
// then done.
func known(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "already known") || strings.Contains(text, "known transaction") || strings.Contains(text, "nonce too low")
}

// Wallet answers the payout wallet: where it pays from, on which chain,
// what it holds and what approved payouts owe.
func (s *Sender) Wallet(ctx context.Context) (types.Wallet, error) {
	owed, err := s.Store.Owed(ctx)
	if err != nil {
		return types.Wallet{}, err
	}
	w := types.Wallet{Configured: true, Address: s.address().Hex(), ChainID: s.ChainID, OwedWei: owed}
	if err := s.checkChain(ctx); err != nil {
		w.Problem = err.Error()
		return w, nil
	}
	balance, err := s.Chain.BalanceAt(ctx, s.address(), nil)
	if err != nil {
		w.Problem = "the chain did not answer: " + err.Error()
		return w, nil
	}
	w.BalanceWei = balance.String()
	return w, nil
}

// Retry puts an approved payout's failed payments back in line, for by,
// the operator, writing it to the audit log with it. Only a payment that
// nothing signed for can pay fails, so trying again cannot pay twice.
func (p *Payouts) Retry(ctx context.Context, by string, start time.Time) (types.Payout, error) {
	at := p.Now()
	var n int
	var err error
	n, err = p.Store.Retry(ctx, start, func(tx *sql.Tx, n int) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "payout.retry", Subject: start.Format(day),
			Detail: fmt.Sprintf("%d payment(s)", n)})
	})
	if err != nil {
		return types.Payout{}, err
	}
	p.Log.Info("failed payments put back in line", "event", "payout_retried", "week", start.Format(day), "payments", n, "by", by)
	return p.Store.Payout(ctx, start)
}
