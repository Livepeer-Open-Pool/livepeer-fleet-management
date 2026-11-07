package runtime_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/store"
)

type mailbox struct {
	mu   sync.Mutex
	sent []string
}

func (m *mailbox) Send(_ context.Context, to, _, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, to+": "+text)
	return nil
}

func serve(t *testing.T) (*httptest.Server, *mailbox, time.Time) {
	t.Helper()
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	tokens, err := session.NewTokens([]byte(strings.Repeat("s", 40)), 12*time.Hour, clock)
	if err != nil {
		t.Fatal(err)
	}
	box := &mailbox{}
	memory := store.NewMemory()
	api := runtime.API{
		Wallet: &service.Wallet{Store: memory, Tokens: tokens, Domains: []string{"app.open-pool.com"}, ChainID: 42161, Now: clock},
		Operator: &service.Operator{Store: memory, Tokens: tokens, Mail: box, Email: "ops@open-pool.com", Now: clock,
			Log: slog.New(slog.DiscardHandler)},
		Log: slog.New(slog.DiscardHandler),
	}
	mux := http.NewServeMux()
	api.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, box, now
}

// post sends body and decodes the answer into out, when there is one.
func post(t *testing.T, url, body string, out any) int {
	t.Helper()
	res, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s answered %d %s: %v", url, res.StatusCode, data, err)
		}
	}
	return res.StatusCode
}

func TestAWalletSignsIn(t *testing.T) {
	srv, _, now := serve(t)
	key, _ := crypto.GenerateKey()
	address := crypto.PubkeyToAddress(key.PublicKey).Hex()

	var nonce contracts.WalletNonce
	if code := post(t, srv.URL+"/v1/sign-in/wallet/nonce", ``, &nonce); code != http.StatusOK || nonce.ChainID != 42161 {
		t.Fatalf("%d %+v", code, nonce)
	}
	message := fmt.Sprintf("app.open-pool.com wants you to sign in with your Ethereum account:\n%s\n\nSign in to Open Pool.\n\n"+
		"URI: https://app.open-pool.com\nVersion: 1\nChain ID: 42161\nNonce: %s\nIssued At: %s", address, nonce.Nonce,
		now.Format(time.RFC3339))
	sig, _ := crypto.Sign(accounts.TextHash([]byte(message)), key)
	sig[crypto.RecoveryIDOffset] += 27
	body, _ := json.Marshal(contracts.WalletSignIn{Message: message, Signature: hexutil.Encode(sig)})

	var s contracts.Session
	if code := post(t, srv.URL+"/v1/sign-in/wallet", string(body), &s); code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	if s.Role != "wallet" || s.Subject != address || s.ExpiresAt != "2026-11-08T00:00:00Z" || s.Token == "" {
		t.Fatalf("%+v", s)
	}
	var refusal contracts.Error
	if code := post(t, srv.URL+"/v1/sign-in/wallet", string(body), &refusal); code != http.StatusUnauthorized ||
		refusal.Error != "the sign-in was refused" {
		t.Fatalf("again: %d %+v", code, refusal)
	}
	if code := post(t, srv.URL+"/v1/sign-in/wallet", `{"message":"hello"}`, &refusal); code != http.StatusBadRequest {
		t.Fatalf("a body that is not a sign-in: %d %+v", code, refusal)
	}
}

func TestTheOperatorSignsIn(t *testing.T) {
	srv, box, _ := serve(t)
	for _, email := range []string{"someone@example.com", "ops@open-pool.com"} {
		if code := post(t, srv.URL+"/v1/sign-in/operator/code", `{"email":"`+email+`"}`, nil); code != http.StatusNoContent {
			t.Fatalf("%s: %d", email, code)
		}
	}
	if len(box.sent) != 1 {
		t.Fatalf("mailed %q", box.sent)
	}
	code := regexp.MustCompile(`\b\d{6}\b`).FindString(box.sent[0])
	var refusal contracts.Error
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if status := post(t, srv.URL+"/v1/sign-in/operator", `{"email":"ops@open-pool.com","code":"`+wrong+`"}`, &refusal); status !=
		http.StatusUnauthorized {
		t.Fatalf("a wrong code: %d %+v", status, refusal)
	}
	var s contracts.Session
	if status := post(t, srv.URL+"/v1/sign-in/operator", `{"email":"ops@open-pool.com","code":"`+code+`"}`, &s); status !=
		http.StatusOK || s.Role != "operator" || s.Subject != "ops@open-pool.com" {
		t.Fatalf("%d %+v", status, s)
	}
	if status := post(t, srv.URL+"/v1/sign-in/operator/code", `{"email":"ops"}`, &refusal); status != http.StatusBadRequest {
		t.Fatalf("not an address: %d", status)
	}
}
