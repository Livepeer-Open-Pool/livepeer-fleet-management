package session_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

const secret = "a-session-signing-secret-of-enough-length"

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func tokens(t *testing.T, c *clock, secret string, ttl time.Duration) *session.Tokens {
	t.Helper()
	tokens, err := session.NewTokens([]byte(secret), ttl, c.Now)
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

func TestASessionLastsItsTimeAndNoLonger(t *testing.T) {
	c := &clock{now: time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)}
	issuer := tokens(t, c, secret, 12*time.Hour)
	token, id := issuer.Issue(session.Wallet, "0xAbC")
	want := session.Identity{Role: session.Wallet, Subject: "0xAbC", ExpiresAt: c.now.Add(12 * time.Hour)}
	if id != want {
		t.Fatalf("issued %+v; want %+v", id, want)
	}
	if got, err := issuer.Verify(token); err != nil || got != want {
		t.Fatalf("verified %+v, %v", got, err)
	}
	c.now = c.now.Add(12*time.Hour - time.Second)
	if _, err := issuer.Verify(token); err != nil {
		t.Fatalf("a second before it ends: %v", err)
	}
	c.now = c.now.Add(time.Second)
	if _, err := issuer.Verify(token); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("once it ends: %v", err)
	}
}

func TestOnlyTheSecretMakesASession(t *testing.T) {
	c := &clock{now: time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)}
	issuer := tokens(t, c, secret, time.Hour)
	token, _ := issuer.Issue(session.Wallet, "0xAbC")

	// A member's session cannot be edited into the operator's.
	payload, sig, _ := strings.Cut(token, ".")
	operator, _ := issuer.Issue(session.Operator, "ops@open-pool.com")
	operatorPayload, _, _ := strings.Cut(operator, ".")
	for _, forged := range []string{"", "garbage", payload, payload + ".", operatorPayload + "." + sig, token + "x", "." + sig} {
		if _, err := issuer.Verify(forged); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%q: %v", forged, err)
		}
	}

	// Another region with the same secret accepts it; one with another does not.
	if _, err := tokens(t, c, secret, time.Minute).Verify(token); err != nil {
		t.Fatalf("the same secret: %v", err)
	}
	if _, err := tokens(t, c, strings.Repeat("z", 40), time.Hour).Verify(token); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("another secret: %v", err)
	}
	if _, err := session.NewTokens([]byte("short"), time.Hour, c.Now); err == nil {
		t.Fatal("took a secret shorter than 32 bytes")
	}
}
