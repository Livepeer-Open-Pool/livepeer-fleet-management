package service

import (
	"context"
	"math/big"
	"net/url"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
)

// An RPC address often holds its provider's key in its path, and a request
// that fails names the address it was sent to. The pool logs such failures
// and keeps them as a payment's problem, which the admin site shows. So the
// chain the sender uses is wrapped: none of its errors says the address.

// rpcName stands where an error named the address.
const rpcName = "the payout chain's RPC"

// WithoutAddress is chain, with address kept out of every error it returns.
// Each error is still the chain's own to errors.Is and errors.As, and one
// that never named the address is returned as it was.
func WithoutAddress(chain Chain, address string) Chain {
	return quietChain{chain: chain, address: address}
}

// Quiet is err with address kept out of what it says: err itself when it
// never named it, and nil when err is nil.
func Quiet(err error, address string) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	said := text
	for _, part := range addressParts(address) {
		said = strings.ReplaceAll(said, part, rpcName)
	}
	if said == text {
		return err
	}
	return quietError{said: said, err: err}
}

// addressParts are the forms an error may name address in, longest first:
// the whole of it, then what follows its scheme, then its path and query,
// where a key is.
func addressParts(address string) []string {
	parts := []string{address}
	u, err := url.Parse(address)
	if err != nil {
		return parts
	}
	if _, rest, ok := strings.Cut(address, "://"); ok {
		parts = append(parts, rest)
	}
	if path := u.RequestURI(); len(path) > 1 {
		parts = append(parts, path)
	}
	return parts
}

// quietError says an error without the address, and is still that error.
type quietError struct {
	said string
	err  error
}

func (e quietError) Error() string { return e.said }
func (e quietError) Unwrap() error { return e.err }

type quietChain struct {
	chain   Chain
	address string
}

func (q quietChain) ChainID(ctx context.Context) (*big.Int, error) {
	v, err := q.chain.ChainID(ctx)
	return v, Quiet(err, q.address)
}

func (q quietChain) BalanceAt(ctx context.Context, account common.Address, block *big.Int) (*big.Int, error) {
	v, err := q.chain.BalanceAt(ctx, account, block)
	return v, Quiet(err, q.address)
}

func (q quietChain) NonceAt(ctx context.Context, account common.Address, block *big.Int) (uint64, error) {
	v, err := q.chain.NonceAt(ctx, account, block)
	return v, Quiet(err, q.address)
}

func (q quietChain) PendingNonceAt(ctx context.Context, account common.Address) (uint64, error) {
	v, err := q.chain.PendingNonceAt(ctx, account)
	return v, Quiet(err, q.address)
}

func (q quietChain) SuggestGasPrice(ctx context.Context) (*big.Int, error) {
	v, err := q.chain.SuggestGasPrice(ctx)
	return v, Quiet(err, q.address)
}

func (q quietChain) EstimateGas(ctx context.Context, msg ethereum.CallMsg) (uint64, error) {
	v, err := q.chain.EstimateGas(ctx, msg)
	return v, Quiet(err, q.address)
}

func (q quietChain) SendTransaction(ctx context.Context, tx *ethtypes.Transaction) error {
	return Quiet(q.chain.SendTransaction(ctx, tx), q.address)
}

func (q quietChain) TransactionReceipt(ctx context.Context, hash common.Hash) (*ethtypes.Receipt, error) {
	v, err := q.chain.TransactionReceipt(ctx, hash)
	return v, Quiet(err, q.address)
}
