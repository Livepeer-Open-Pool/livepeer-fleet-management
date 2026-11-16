package service_test

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	ethtypes "github.com/ethereum/go-ethereum/core/types"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/service"
)

// failing is a chain whose every call fails with err.
type failing struct{ err error }

func (f failing) ChainID(context.Context) (*big.Int, error) { return nil, f.err }
func (f failing) BalanceAt(context.Context, common.Address, *big.Int) (*big.Int, error) {
	return nil, f.err
}
func (f failing) NonceAt(context.Context, common.Address, *big.Int) (uint64, error) {
	return 0, f.err
}
func (f failing) PendingNonceAt(context.Context, common.Address) (uint64, error) { return 0, f.err }
func (f failing) SuggestGasPrice(context.Context) (*big.Int, error)              { return nil, f.err }
func (f failing) EstimateGas(context.Context, ethereum.CallMsg) (uint64, error)  { return 0, f.err }
func (f failing) SendTransaction(context.Context, *ethtypes.Transaction) error   { return f.err }
func (f failing) TransactionReceipt(context.Context, common.Hash) (*ethtypes.Receipt, error) {
	return nil, f.err
}

// An RPC address often holds its provider's key, and a failed request names
// the address it was sent to. The pool logs such failures, and keeps them
// as a payment's problem, which the admin site shows: so no error of the
// chain's says the address.
func TestAChainsErrorsNeverSayItsRPCAddress(t *testing.T) {
	const address = "https://arb.example.com/v2/its-key"
	refused := &url.Error{Op: "Post", URL: address, Err: errors.New("dial tcp 10.0.0.1:443: connect: connection refused")}
	quiet := service.WithoutAddress(failing{err: refused}, address)
	ctx := context.Background()
	calls := map[string]func() error{
		"ChainID":            func() error { _, err := quiet.ChainID(ctx); return err },
		"BalanceAt":          func() error { _, err := quiet.BalanceAt(ctx, common.Address{}, nil); return err },
		"NonceAt":            func() error { _, err := quiet.NonceAt(ctx, common.Address{}, nil); return err },
		"PendingNonceAt":     func() error { _, err := quiet.PendingNonceAt(ctx, common.Address{}); return err },
		"SuggestGasPrice":    func() error { _, err := quiet.SuggestGasPrice(ctx); return err },
		"EstimateGas":        func() error { _, err := quiet.EstimateGas(ctx, ethereum.CallMsg{}); return err },
		"SendTransaction":    func() error { return quiet.SendTransaction(ctx, nil) },
		"TransactionReceipt": func() error { _, err := quiet.TransactionReceipt(ctx, common.Hash{}); return err },
	}
	for name, call := range calls {
		err := call()
		if err == nil {
			t.Fatalf("%s: the chain's failure was lost", name)
		}
		for _, text := range []string{err.Error(), fmt.Sprintf("the payout chain: %v", err), fmt.Sprintf("%+v", err)} {
			if strings.Contains(text, "its-key") || strings.Contains(text, "arb.example.com") {
				t.Errorf("%s: the error says the RPC address: %s", name, text)
			}
		}
		if !strings.Contains(err.Error(), "connection refused") {
			t.Errorf("%s: the error no longer says what failed: %v", name, err)
		}
		if !errors.Is(err, refused) {
			t.Errorf("%s: the error is no longer the chain's own, for the sender to tell apart", name)
		}
	}

	// What the sender tells apart by kind or by its words stays so.
	notFound := service.WithoutAddress(failing{err: ethereum.NotFound}, address)
	if _, err := notFound.TransactionReceipt(ctx, common.Hash{}); !errors.Is(err, ethereum.NotFound) || err.Error() != ethereum.NotFound.Error() {
		t.Errorf("a receipt not found: got %v", err)
	}
	if err := service.WithoutAddress(failing{}, address).SendTransaction(ctx, nil); err != nil {
		t.Errorf("no failure: got %v", err)
	}
}

// The address is also kept from what opening the chain says, before there
// is a chain to wrap.
func TestQuietKeepsTheAddressOutOfAnyError(t *testing.T) {
	const address = "wss://arb.example.com/v2/its-key"
	err := service.Quiet(fmt.Errorf("dial %s: bad handshake", address), address)
	if strings.Contains(err.Error(), "its-key") || !strings.Contains(err.Error(), "bad handshake") {
		t.Fatalf("got %v", err)
	}
	if service.Quiet(nil, address) != nil {
		t.Fatal("no error became one")
	}
}
