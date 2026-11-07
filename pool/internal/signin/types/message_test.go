package types_test

import (
	"crypto/ecdsa"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/types"
)

// wallet is a key that signs as a browser wallet does, with personal_sign.
type wallet struct {
	key     *ecdsa.PrivateKey
	address string
}

func newWallet(t *testing.T) wallet {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return wallet{key: key, address: crypto.PubkeyToAddress(key.PublicKey).Hex()}
}

func (w wallet) sign(t *testing.T, message string) string {
	t.Helper()
	sig, err := crypto.Sign(accounts.TextHash([]byte(message)), w.key)
	if err != nil {
		t.Fatal(err)
	}
	sig[crypto.RecoveryIDOffset] += 27 // as wallets write it
	return hexutil.Encode(sig)
}

func signInMessage(domain, address string, chainID int, nonce string, issued time.Time) string {
	return fmt.Sprintf("%s wants you to sign in with your Ethereum account:\n%s\n\nSign in to Open Pool.\n\n"+
		"URI: https://%s\nVersion: 1\nChain ID: %d\nNonce: %s\nIssued At: %s", domain, address, domain, chainID, nonce,
		issued.UTC().Format(time.RFC3339))
}

func TestReadsASignInMessage(t *testing.T) {
	w := newWallet(t)
	issued := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	m, err := types.ParseMessage(signInMessage("app.open-pool.com", w.address, 42161, "abc123", issued))
	if err != nil {
		t.Fatal(err)
	}
	want := types.Message{Domain: "app.open-pool.com", Address: w.address, Statement: "Sign in to Open Pool.",
		URI: "https://app.open-pool.com", Version: "1", ChainID: 42161, Nonce: "abc123", IssuedAt: issued}
	if m != want {
		t.Fatalf("got  %+v\nwant %+v", m, want)
	}

	// Without a statement, and with the optional fields.
	noStatement := "app.open-pool.com wants you to sign in with your Ethereum account:\n" + w.address +
		"\n\n\nURI: https://app.open-pool.com\nVersion: 1\nChain ID: 42161\nNonce: n1\nIssued At: 2026-11-07T12:00:00Z\n" +
		"Expiration Time: 2026-11-07T13:00:00Z\nResources:\n- https://example.com/a"
	m, err = types.ParseMessage(noStatement)
	if err != nil {
		t.Fatal(err)
	}
	if m.Statement != "" || !m.ExpiresAt.Equal(issued.Add(time.Hour)) {
		t.Fatalf("got %+v", m)
	}

	for name, bad := range map[string]string{
		"not a sign-in message": "hello",
		"no address": "app.open-pool.com wants you to sign in with your Ethereum account:\nnobody\n\n\nURI: x\nVersion: 1\n" +
			"Chain ID: 1\nNonce: n\nIssued At: 2026-11-07T12:00:00Z",
		"no nonce":               strings.Replace(noStatement, "Nonce: n1\n", "", 1),
		"no chain id":            strings.Replace(noStatement, "Chain ID: 42161\n", "", 1),
		"a repeated field":       strings.Replace(noStatement, "Nonce: n1\n", "Nonce: n1\nNonce: n2\n", 1),
		"a scheme in the domain": "https://" + noStatement,
	} {
		if _, err := types.ParseMessage(bad); err == nil {
			t.Errorf("%s: read as a sign-in message", name)
		}
	}
}

func TestRecoversWhoSignedAMessage(t *testing.T) {
	w := newWallet(t)
	sig := w.sign(t, "hello")
	if signer, err := types.RecoverSigner("hello", sig); err != nil || signer != w.address {
		t.Fatalf("got %s, %v; want %s", signer, err, w.address)
	}
	// A signature over other text recovers to some other address.
	if signer, err := types.RecoverSigner("hello!", sig); err != nil || signer == w.address {
		t.Fatalf("got %s, %v", signer, err)
	}
	for _, bad := range []string{"", "0x", "0x1234", "not hex", sig[:len(sig)-2] + "ff"} {
		if _, err := types.RecoverSigner("hello", bad); err == nil {
			t.Errorf("%q: recovered a signer", bad)
		}
	}
}
