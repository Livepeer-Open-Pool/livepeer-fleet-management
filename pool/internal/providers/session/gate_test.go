package session_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

func TestTheGateLetsTheOperatorThrough(t *testing.T) {
	c := &clock{now: time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)}
	issuer := tokens(t, c, secret, time.Hour)
	sum := sha256.Sum256([]byte("the-operators-api-token"))
	gate := session.Gate{Tokens: issuer, OperatorTokenSHA256: hex.EncodeToString(sum[:])}
	ask := func(authorization string) *http.Request {
		r, _ := http.NewRequest(http.MethodGet, "/", nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return r
	}
	operator, _ := issuer.Issue(session.Operator, "ops@open-pool.com")
	wallet, _ := issuer.Issue(session.Wallet, "0xAbC")

	if id, ok := gate.Operator(ask("Bearer " + operator)); !ok || id.Subject != "ops@open-pool.com" {
		t.Fatalf("an operator session: %+v, %v", id, ok)
	}
	if id, ok := gate.Operator(ask("Bearer the-operators-api-token")); !ok || id.Role != session.Operator || id.Subject != "api token" {
		t.Fatalf("the operator's API token: %+v, %v", id, ok)
	}
	for _, refused := range []string{"", "Bearer " + wallet, "Bearer nonsense", "Basic the-operators-api-token",
		"Bearer the-operators-api-token-not"} {
		if _, ok := gate.Operator(ask(refused)); ok {
			t.Errorf("%q: let through", refused)
		}
	}
	if id, ok := gate.Wallet(ask("Bearer " + wallet)); !ok || id.Subject != "0xAbC" {
		t.Fatalf("a wallet session: %+v, %v", id, ok)
	}
	if _, ok := gate.Wallet(ask("Bearer " + operator)); ok {
		t.Fatal("an operator session passed as a wallet's")
	}
	// Without an API token configured, no token matches it.
	if _, ok := (session.Gate{Tokens: issuer}).Operator(ask("Bearer ")); ok {
		t.Fatal("an empty token let through")
	}
}
