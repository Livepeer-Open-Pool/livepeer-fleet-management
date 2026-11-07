package service_test

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/types"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newClock() *clock { return &clock{now: time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)} }

func newTokens(t *testing.T, c *clock) *session.Tokens {
	t.Helper()
	tokens, err := session.NewTokens([]byte("a-session-signing-secret-of-enough-length"), 12*time.Hour, c.Now)
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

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
	sig[crypto.RecoveryIDOffset] += 27
	return hexutil.Encode(sig)
}

func (w wallet) message(domain string, chainID int, nonce string, issued time.Time) string {
	return fmt.Sprintf("%s wants you to sign in with your Ethereum account:\n%s\n\nSign in to Open Pool.\n\n"+
		"URI: https://%s\nVersion: 1\nChain ID: %d\nNonce: %s\nIssued At: %s", domain, w.address, domain, chainID, nonce,
		issued.UTC().Format(time.RFC3339))
}

func newWalletSignIn(t *testing.T) (*service.Wallet, *session.Tokens, *clock) {
	t.Helper()
	c := newClock()
	tokens := newTokens(t, c)
	return &service.Wallet{Store: store.NewMemory(), Tokens: tokens, Domains: []string{"app.open-pool.com"}, ChainID: 42161,
		Now: c.Now}, tokens, c
}

func TestAWalletSignsInOncePerNonce(t *testing.T) {
	signIn, tokens, c := newWalletSignIn(t)
	w := newWallet(t)
	ctx := context.Background()
	nonce, err := signIn.Nonce(ctx)
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(nonce) {
		t.Fatalf("nonce %q, %v", nonce, err)
	}
	message := w.message("app.open-pool.com", 42161, nonce, c.now)
	token, id, err := signIn.SignIn(ctx, message, w.sign(t, message))
	if err != nil {
		t.Fatal(err)
	}
	want := session.Identity{Role: session.Wallet, Subject: w.address, ExpiresAt: c.now.Add(12 * time.Hour)}
	if verified, err := tokens.Verify(token); err != nil || verified != want || id != want {
		t.Fatalf("issued %+v, verified %+v, %v; want %+v", id, verified, err, want)
	}
	// The same signed message cannot sign in again: its nonce is spent.
	if _, _, err := signIn.SignIn(ctx, message, w.sign(t, message)); !errors.Is(err, types.ErrRefused) {
		t.Fatalf("again: %v", err)
	}
}

func TestAWalletSignInIsRefused(t *testing.T) {
	signIn, _, c := newWalletSignIn(t)
	w, other := newWallet(t), newWallet(t)
	ctx := context.Background()
	fresh := func() string {
		t.Helper()
		nonce, err := signIn.Nonce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return nonce
	}
	refused := func(why, message, signature string) {
		t.Helper()
		if _, _, err := signIn.SignIn(ctx, message, signature); !errors.Is(err, types.ErrRefused) {
			t.Errorf("%s: %v", why, err)
		}
	}
	m := w.message("evil.example", 42161, fresh(), c.now)
	refused("a message for another site", m, w.sign(t, m))
	m = w.message("app.open-pool.com", 1, fresh(), c.now)
	refused("another chain", m, w.sign(t, m))
	m = w.message("app.open-pool.com", 42161, "never-issued", c.now)
	refused("a nonce the pool never issued", m, w.sign(t, m))
	m = w.message("app.open-pool.com", 42161, fresh(), c.now)
	refused("signed by someone else", m, other.sign(t, m))
	refused("not a signature", m, "0x1234")
	m = w.message("app.open-pool.com", 42161, fresh(), c.now.Add(-16*time.Minute))
	refused("signed too long ago", m, w.sign(t, m))
	m = w.message("app.open-pool.com", 42161, fresh(), c.now.Add(10*time.Minute))
	refused("dated in the future", m, w.sign(t, m))
	m = w.message("app.open-pool.com", 42161, fresh(), c.now.Add(-time.Minute)) + "\nExpiration Time: " +
		c.now.Format(time.RFC3339)
	refused("past its expiration time", m, w.sign(t, m))
	refused("not a sign-in message", "hello", w.sign(t, "hello"))

	// A nonce expires unused.
	m = w.message("app.open-pool.com", 42161, fresh(), c.now)
	signature := w.sign(t, m)
	c.now = c.now.Add(11 * time.Minute)
	refused("an expired nonce", m, signature)

	// A wrong signature does not spend the nonce: the rightful signer can still use it.
	m = w.message("app.open-pool.com", 42161, fresh(), c.now)
	refused("someone else's signature", m, other.sign(t, m))
	if _, _, err := signIn.SignIn(ctx, m, w.sign(t, m)); err != nil {
		t.Fatalf("the rightful signer: %v", err)
	}
}

// mailbox keeps what was mailed.
type mailbox struct {
	mu   sync.Mutex
	sent []string // "to: text"
}

func (m *mailbox) Send(_ context.Context, to, _, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, to+": "+text)
	return nil
}

func (m *mailbox) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

// code is the last code mailed.
func (m *mailbox) code(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		t.Fatal("no code was mailed")
	}
	code := regexp.MustCompile(`\b\d{6}\b`).FindString(m.sent[len(m.sent)-1])
	if code == "" {
		t.Fatalf("no code in %q", m.sent[len(m.sent)-1])
	}
	return code
}

func newOperatorSignIn(t *testing.T) (*service.Operator, *session.Tokens, *mailbox, *clock) {
	t.Helper()
	c := newClock()
	tokens := newTokens(t, c)
	box := &mailbox{}
	return &service.Operator{Store: store.NewMemory(), Tokens: tokens, Mail: box, Email: "Ops@Open-Pool.com", Now: c.Now,
		Log: slog.New(slog.DiscardHandler)}, tokens, box, c
}

func TestTheOperatorSignsInWithAMailedCode(t *testing.T) {
	signIn, tokens, box, c := newOperatorSignIn(t)
	ctx := context.Background()

	// Asking with any other address sends nothing, and says nothing.
	if err := signIn.RequestCode(ctx, "someone@example.com"); err != nil || box.count() != 0 {
		t.Fatalf("%v, %d sent", err, box.count())
	}
	if err := signIn.RequestCode(ctx, " ops@open-pool.com "); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(box.sent[0], "ops@open-pool.com: ") {
		t.Fatalf("mailed %q", box.sent[0])
	}
	code := box.code(t)
	token, id, err := signIn.SignIn(ctx, "ops@open-pool.com", code)
	want := session.Identity{Role: session.Operator, Subject: "ops@open-pool.com", ExpiresAt: c.now.Add(12 * time.Hour)}
	if err != nil || id != want {
		t.Fatalf("%+v, %v", id, err)
	}
	if verified, err := tokens.Verify(token); err != nil || verified != want {
		t.Fatalf("verified %+v, %v", verified, err)
	}
	// A code works once.
	if _, _, err := signIn.SignIn(ctx, "ops@open-pool.com", code); !errors.Is(err, types.ErrRefused) {
		t.Fatalf("again: %v", err)
	}
}

func TestAnOperatorSignInIsRefused(t *testing.T) {
	signIn, _, box, c := newOperatorSignIn(t)
	ctx := context.Background()
	refused := func(why, email, code string) {
		t.Helper()
		if _, _, err := signIn.SignIn(ctx, email, code); !errors.Is(err, types.ErrRefused) {
			t.Errorf("%s: %v", why, err)
		}
	}
	refused("no code was ever sent", "ops@open-pool.com", "000000")

	if err := signIn.RequestCode(ctx, "ops@open-pool.com"); err != nil {
		t.Fatal(err)
	}
	code := box.code(t)
	refused("the right code from the wrong address", "someone@example.com", code)

	// Five wrong guesses end the code, even for the right guess after them.
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range 5 {
		refused("a wrong guess", "ops@open-pool.com", wrong)
	}
	refused("the right code after five wrong guesses", "ops@open-pool.com", code)

	// A new code after the wait works; an old one expires.
	c.now = c.now.Add(time.Minute)
	if err := signIn.RequestCode(ctx, "ops@open-pool.com"); err != nil {
		t.Fatal(err)
	}
	second := box.code(t)
	c.now = c.now.Add(10*time.Minute + time.Second)
	refused("an expired code", "ops@open-pool.com", second)
	if err := signIn.RequestCode(ctx, "ops@open-pool.com"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := signIn.SignIn(ctx, "ops@open-pool.com", box.code(t)); err != nil {
		t.Fatal(err)
	}
}

// Asking again within a minute sends nothing, and answers as asking with any
// other address does, so the answer never tells whose address it is. The
// code already sent still works.
func TestAskingAgainSoonSendsNothingAndSaysNothing(t *testing.T) {
	signIn, _, box, c := newOperatorSignIn(t)
	ctx := context.Background()
	if err := signIn.RequestCode(ctx, "ops@open-pool.com"); err != nil {
		t.Fatal(err)
	}
	first := box.code(t)
	c.now = c.now.Add(59 * time.Second)
	if err := signIn.RequestCode(ctx, "ops@open-pool.com"); err != nil || box.count() != 1 {
		t.Fatalf("asked again soon: %v, %d sent", err, box.count())
	}
	if _, _, err := signIn.SignIn(ctx, "ops@open-pool.com", first); err != nil {
		t.Fatalf("the code already sent: %v", err)
	}
}
