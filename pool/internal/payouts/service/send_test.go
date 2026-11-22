package service_test

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"log/slog"
	"math/big"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient/simulated"
	"github.com/ethereum/go-ethereum/params"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
)

// chain is go-ethereum's simulated chain, which mines a block when the test
// says so, with the faults a real node and network bring.
type chain struct {
	simulated.Client
	mu           sync.Mutex
	hideReceipts bool                    // the node's receipt index lags behind its blocks
	indexing     bool                    // the node is still indexing transactions, and says so for every receipt
	dropSends    bool                    // a broadcast never leaves: the pool stopped before it, or the network lost it
	lost         map[common.Hash]bool    // these transactions vanish when sent: never mined
	price        *big.Int                // when set, the price the node suggests
	refuse       map[common.Address]bool // transfers to these fail, as to a contract that takes no ETH
	id           *big.Int                // when set, the chain the node says it is
	sent         int                     // broadcasts that reached the chain
}

func (c *chain) ChainID(ctx context.Context) (*big.Int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id != nil {
		return c.id, nil
	}
	return c.Client.ChainID(ctx)
}

func (c *chain) SuggestGasPrice(ctx context.Context) (*big.Int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.price != nil {
		return c.price, nil
	}
	return c.Client.SuggestGasPrice(ctx)
}

func (c *chain) EstimateGas(ctx context.Context, msg ethereum.CallMsg) (uint64, error) {
	c.mu.Lock()
	refused := msg.To != nil && c.refuse[*msg.To]
	c.mu.Unlock()
	if refused {
		return 0, errors.New("execution reverted")
	}
	return c.Client.EstimateGas(ctx, msg)
}

func (c *chain) SendTransaction(ctx context.Context, tx *ethtypes.Transaction) error {
	c.mu.Lock()
	drop, lost := c.dropSends, c.lost[tx.Hash()]
	c.mu.Unlock()
	switch {
	case drop:
		return errors.New("connection refused")
	case lost:
		return nil
	}
	err := c.Client.SendTransaction(ctx, tx)
	if err == nil {
		c.mu.Lock()
		c.sent++
		c.mu.Unlock()
	}
	return err
}

func (c *chain) TransactionReceipt(ctx context.Context, hash common.Hash) (*ethtypes.Receipt, error) {
	c.mu.Lock()
	hide, indexing := c.hideReceipts, c.indexing
	c.mu.Unlock()
	switch {
	case indexing:
		return nil, errors.New("transaction indexing is in progress")
	case hide:
		return nil, ethereum.NotFound
	}
	return c.Client.TransactionReceipt(ctx, hash)
}

func (c *chain) set(change func(*chain)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change(c)
}

var ether = big.NewInt(params.Ether)

func eth(milli int64) *big.Int {
	return new(big.Int).Div(new(big.Int).Mul(ether, big.NewInt(milli)), big.NewInt(1000))
}

type paying struct {
	ctx      context.Context
	backend  *simulated.Backend
	chain    *chain
	store    *store.Store
	payouts  *service.Payouts
	sender   *service.Sender
	audit    *audit.Log
	key      *ecdsa.PrivateKey
	funder   *ecdsa.PrivateKey
	alice    common.Address
	carol    common.Address
	mu       sync.Mutex
	now      time.Time
	newChain func() *service.Sender
}

func (p *paying) clock() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now
}

func (p *paying) later(d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now = p.now.Add(d)
}

// newPaying funds a payout wallet with walletMilli thousandths of an ether
// and approves the week's payout: 85 thousandths to Alice and 20 to Carol,
// Bob's line excluded.
func newPaying(t *testing.T, walletMilli int64) *paying {
	t.Helper()
	key, _ := crypto.GenerateKey()
	funder, _ := crypto.GenerateKey()
	backend := simulated.NewBackend(ethtypes.GenesisAlloc{
		crypto.PubkeyToAddress(key.PublicKey):    {Balance: eth(walletMilli)},
		crypto.PubkeyToAddress(funder.PublicKey): {Balance: eth(100_000)},
	})
	t.Cleanup(func() { _ = backend.Close() })
	path := filepath.Join(t.TempDir(), "pool.sqlite")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	log, err := audit.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db.Write, db.Read)
	if err != nil {
		t.Fatal(err)
	}
	alice, _ := crypto.GenerateKey()
	carol, _ := crypto.GenerateKey()
	p := &paying{ctx: context.Background(), backend: backend, store: s, audit: log, key: key, funder: funder, now: made,
		alice: crypto.PubkeyToAddress(alice.PublicKey), carol: crypto.PubkeyToAddress(carol.PublicKey),
		chain: &chain{Client: backend.Client(), lost: map[common.Hash]bool{}, refuse: map[common.Address]bool{}}}
	payout := types.Payout{WindowStart: monday, Status: types.Waiting, PayableWei: eth(425).String(), CreatedAt: made, Lines: []types.Line{
		{OwnerID: "member:aaaaaaaaaaaa", MemberID: "aaaaaaaaaaaa", DisplayName: "Alice", Address: p.alice.Hex(), AmountWei: eth(85).String(),
			State: types.Included},
		{OwnerID: "member:bbbbbbbbbbbb", MemberID: "bbbbbbbbbbbb", DisplayName: "Bob", Address: bob, AmountWei: eth(40).String(),
			State: types.Excluded, Reason: "banned when the payout was made"},
		{OwnerID: "member:cccccccccccc", MemberID: "cccccccccccc", DisplayName: "Carol", Address: p.carol.Hex(), AmountWei: eth(20).String(),
			State: types.Included},
	}}
	if err := s.AddPayout(p.ctx, payout); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Approve(p.ctx, monday, nil, "ops@open-pool.com", made, nil); err != nil {
		t.Fatal(err)
	}
	p.newChain = func() *service.Sender {
		return &service.Sender{Store: s, Chain: p.chain, Key: key, ChainID: 1337, ReplaceAfter: 5 * time.Minute, Now: p.clock,
			Log: slog.New(slog.DiscardHandler)}
	}
	p.sender = p.newChain()
	p.payouts = &service.Payouts{Store: s, Now: p.clock, Log: slog.New(slog.DiscardHandler)}
	return p
}

func (p *paying) balance(t *testing.T, a common.Address) *big.Int {
	t.Helper()
	b, err := p.backend.Client().BalanceAt(p.ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (p *paying) payment(t *testing.T, owner string) types.Line {
	t.Helper()
	payout, err := p.store.Payout(p.ctx, monday)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range payout.Lines {
		if l.OwnerID == owner {
			return l
		}
	}
	t.Fatalf("no line for %s", owner)
	return types.Line{}
}

// pass runs a sending pass and mines a block, as the chain would between
// passes.
func (p *paying) pass() {
	p.sender.Send(p.ctx)
	p.backend.Commit()
}

// until runs sending passes, mining a block after each when mine is set,
// until the owner's payment is in state. A node can answer a receipt a pass
// late, while it indexes it ("transaction indexing is in progress"), and the
// pool's passes simply try again.
func (p *paying) until(t *testing.T, owner, state string, mine bool) {
	t.Helper()
	for range 20 {
		if p.payment(t, owner).Payment == state {
			return
		}
		p.sender.Send(p.ctx)
		if mine {
			p.backend.Commit()
		}
	}
	t.Fatalf("%s's payment never became %s: %+v", owner, state, p.payment(t, owner))
}

// mine mines blocks until the transaction with this hash is in one.
func (p *paying) mine(t *testing.T, hash string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		p.backend.Commit()
		if _, err := p.backend.Client().TransactionReceipt(p.ctx, common.HexToHash(hash)); err == nil {
			return
		}
	}
	t.Fatalf("%s was never mined", hash)
}

func TestEachIncludedLineIsPaidOnceInOrder(t *testing.T) {
	p := newPaying(t, 1000)
	p.pass() // Alice's payment is signed, sent and mined
	if got := p.payment(t, "member:aaaaaaaaaaaa"); got.Payment != types.Sending || got.TxHash == "" {
		t.Fatalf("alice: %+v", got)
	}
	if got := p.payment(t, "member:cccccccccccc"); got.Payment != types.ToPay {
		t.Fatalf("carol waits her turn: %+v", got)
	}
	p.until(t, "member:aaaaaaaaaaaa", types.Paid, true) // its receipt; Carol's payment is sent and mined
	p.until(t, "member:cccccccccccc", types.Paid, true)
	if got := p.payment(t, "member:bbbbbbbbbbbb"); got.Payment != types.NoPayment {
		t.Fatalf("bob was excluded: %+v", got)
	}
	payout, _ := p.store.Payout(p.ctx, monday)
	if payout.Status != types.Paid || payout.PaidAt.IsZero() {
		t.Fatalf("%+v", payout)
	}
	p.pass()
	p.pass()
	if p.balance(t, p.alice).Cmp(eth(85)) != 0 || p.balance(t, p.carol).Cmp(eth(20)) != 0 {
		t.Fatalf("alice holds %s, carol %s", p.balance(t, p.alice), p.balance(t, p.carol))
	}
	if p.chain.sent != 2 {
		t.Fatalf("%d transactions reached the chain, want 2", p.chain.sent)
	}
}

func TestARestartBeforeOrAfterTheBroadcastPaysOnce(t *testing.T) {
	p := newPaying(t, 1000)

	// The pool stops after storing Alice's transaction and before it leaves.
	p.chain.set(func(c *chain) { c.dropSends = true })
	p.pass()
	if got := p.payment(t, "member:aaaaaaaaaaaa"); got.Payment != types.Sending {
		t.Fatalf("%+v", got)
	}
	p.chain.set(func(c *chain) { c.dropSends = false })
	p.sender = p.newChain() // a restart
	p.sender.Send(p.ctx)    // the stored transaction is sent again
	p.mine(t, p.payment(t, "member:aaaaaaaaaaaa").TxHash)
	// Its receipt is read, and the same pass sends Carol's transaction.
	p.until(t, "member:aaaaaaaaaaaa", types.Paid, false)
	if got := p.payment(t, "member:cccccccccccc"); got.Payment != types.Sending {
		t.Fatalf("carol's transaction is not out: %+v", got)
	}

	// Then the node restarts and loses its pending transactions, Carol's
	// among them, and so does the pool.
	p.backend.Rollback()
	p.sender = p.newChain()
	p.until(t, "member:cccccccccccc", types.Paid, true) // the stored transaction, sent again, is mined
	if p.balance(t, p.alice).Cmp(eth(85)) != 0 || p.balance(t, p.carol).Cmp(eth(20)) != 0 {
		t.Fatalf("alice holds %s, carol %s", p.balance(t, p.alice), p.balance(t, p.carol))
	}
}

func TestANodeStillIndexingIsSentTheKeptTransactionAgain(t *testing.T) {
	p := newPaying(t, 1000)
	p.chain.set(func(c *chain) { c.dropSends = true })
	p.pass() // kept, and never left
	// The node restarts and indexes its transactions for a while, answering
	// so for every receipt asked.
	p.chain.set(func(c *chain) { c.dropSends, c.indexing = false, true })
	p.sender = p.newChain()
	p.sender.Send(p.ctx)
	if p.chain.sent != 1 {
		t.Fatalf("the kept transaction was not sent again while the node indexes: %d sent", p.chain.sent)
	}
	p.mine(t, p.payment(t, "member:aaaaaaaaaaaa").TxHash)
	p.sender.Send(p.ctx)
	if got := p.payment(t, "member:aaaaaaaaaaaa"); got.Payment != types.Sending || !strings.Contains(got.Problem, "waiting") {
		t.Fatalf("mined while the node indexes: %+v", got)
	}
	p.chain.set(func(c *chain) { c.indexing = false })
	p.until(t, "member:aaaaaaaaaaaa", types.Paid, true)
	if p.balance(t, p.alice).Cmp(eth(85)) != 0 {
		t.Fatalf("alice holds %s", p.balance(t, p.alice))
	}
}

func TestALaggingReceiptIndexNeverMakesAPaymentFail(t *testing.T) {
	p := newPaying(t, 1000)
	p.chain.set(func(c *chain) { c.hideReceipts = true })
	p.pass() // sent and mined
	p.pass() // the wallet's nonce has moved past it, and no receipt shows
	p.pass()
	got := p.payment(t, "member:aaaaaaaaaaaa")
	if got.Payment != types.Sending || !strings.Contains(got.Problem, "waiting") {
		t.Fatalf("a payment whose receipt lags: %+v", got)
	}
	if _, err := p.payouts.Retry(p.ctx, "ops@open-pool.com", monday); !is[types.Conflict](err) {
		t.Fatalf("retried a payment that may be paid: %v", err)
	}
	if got := p.payment(t, "member:cccccccccccc"); got.Payment != types.ToPay {
		t.Fatalf("carol was signed while alice's payment was unsettled: %+v", got)
	}
	p.chain.set(func(c *chain) { c.hideReceipts = false })
	p.until(t, "member:aaaaaaaaaaaa", types.Paid, true)
	if p.balance(t, p.alice).Cmp(eth(85)) != 0 {
		t.Fatalf("alice holds %s", p.balance(t, p.alice))
	}
}

func TestAStuckTransactionIsReplacedAtItsNonceAndPaysOnce(t *testing.T) {
	p := newPaying(t, 1000)
	// The first transaction never reaches a block, as one priced below the
	// market sits unmined.
	p.chain.set(func(c *chain) { c.dropSends = true })
	p.sender.Send(p.ctx)
	first := p.payment(t, "member:aaaaaaaaaaaa").TxHash
	p.chain.set(func(c *chain) { c.dropSends, c.lost[common.HexToHash(first)] = false, true })
	p.pass()
	p.pass()
	if got := p.payment(t, "member:aaaaaaaaaaaa"); got.Payment != types.Sending || got.TxHash != first {
		t.Fatalf("replaced too soon: %+v", got)
	}

	p.later(5 * time.Minute)
	p.pass() // replaced, at the same nonce, with a higher fee, and mined
	p.until(t, "member:aaaaaaaaaaaa", types.Paid, true)
	got := p.payment(t, "member:aaaaaaaaaaaa")
	if got.Payment != types.Paid || got.TxHash == first {
		t.Fatalf("%+v", got)
	}
	due, _ := p.store.Due(p.ctx)
	// The first transaction, if it turned up now, could not be mined: its
	// nonce is spent.
	raw := lostTx(t, p, first)
	if err := p.backend.Client().SendTransaction(p.ctx, raw); err == nil {
		t.Fatal("the stuck transaction was taken after its replacement was mined")
	}
	if p.balance(t, p.alice).Cmp(eth(85)) != 0 {
		t.Fatalf("alice holds %s", p.balance(t, p.alice))
	}
	if len(due) != 1 || due[0].OwnerID != "member:cccccccccccc" {
		t.Fatalf("the next payment waits behind the stuck one: %+v", due)
	}
}

// lostTx is the stored transaction with this hash.
func lostTx(t *testing.T, p *paying, hash string) *ethtypes.Transaction {
	t.Helper()
	all, err := p.store.Payments(p.ctx, monday)
	if err != nil {
		t.Fatal(err)
	}
	for _, payment := range all {
		for _, stored := range payment.Txs {
			if stored.Hash == hash {
				tx := new(ethtypes.Transaction)
				if err := tx.UnmarshalBinary(stored.Raw); err != nil {
					t.Fatal(err)
				}
				return tx
			}
		}
	}
	t.Fatalf("no stored transaction %s", hash)
	return nil
}

func TestAnUnfundedWalletWaitsUntilItIsFunded(t *testing.T) {
	p := newPaying(t, 50) // less than Alice's 85
	p.pass()
	payout, _ := p.store.Payout(p.ctx, monday)
	if !strings.Contains(payout.Problem, "add at least") || p.payment(t, "member:aaaaaaaaaaaa").Payment != types.ToPay {
		t.Fatalf("%+v", payout)
	}
	wallet := crypto.PubkeyToAddress(p.key.PublicKey)
	fund := ethtypes.MustSignNewTx(p.funder, ethtypes.LatestSignerForChainID(big.NewInt(1337)), &ethtypes.LegacyTx{
		Nonce: 0, To: &wallet, Value: eth(1000), Gas: 21000, GasPrice: big.NewInt(params.GWei * 10)})
	if err := p.backend.Client().SendTransaction(p.ctx, fund); err != nil {
		t.Fatal(err)
	}
	p.backend.Commit()
	p.until(t, "member:aaaaaaaaaaaa", types.Paid, true)
	if payout, _ := p.store.Payout(p.ctx, monday); payout.Problem != "" {
		t.Fatalf("the problem stayed: %q", payout.Problem)
	}
}

func TestARefusedTransferFailsAndIsPaidWhenTriedAgain(t *testing.T) {
	p := newPaying(t, 1000)
	p.chain.set(func(c *chain) { c.refuse[p.alice] = true })
	p.pass()
	got := p.payment(t, "member:aaaaaaaaaaaa")
	if got.Payment != types.Failed || !strings.Contains(got.Problem, "refused") {
		t.Fatalf("%+v", got)
	}
	p.until(t, "member:cccccccccccc", types.Paid, true) // Carol is paid meanwhile
	p.chain.set(func(c *chain) { c.refuse[p.alice] = false })
	if _, err := p.payouts.Retry(p.ctx, "ops@open-pool.com", monday); err != nil {
		t.Fatal(err)
	}
	p.until(t, "member:aaaaaaaaaaaa", types.Paid, true)
	entries, _, _ := p.audit.Page(p.ctx, 0, 1)
	if len(entries) != 1 || entries[0].Action != "payout.retry" || entries[0].Detail != "1 payment(s)" {
		t.Fatalf("audited %+v", entries)
	}
}

func TestNothingIsSentOnTheWrongChain(t *testing.T) {
	p := newPaying(t, 1000)
	p.chain.set(func(c *chain) { c.id = big.NewInt(42161) })
	p.pass()
	if got := p.payment(t, "member:aaaaaaaaaaaa"); got.Payment != types.ToPay {
		t.Fatalf("%+v", got)
	}
	if p.chain.sent != 0 {
		t.Fatalf("%d sent", p.chain.sent)
	}
	w, err := p.sender.Wallet(p.ctx)
	if err != nil || !w.Configured || w.ChainID != 1337 || !strings.Contains(w.Problem, "42161") || w.OwedWei != eth(105).String() {
		t.Fatalf("%+v, %v", w, err)
	}
}
