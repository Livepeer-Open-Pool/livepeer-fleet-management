// Package session issues and checks the pool's session tokens: who signed
// in, as a member's wallet or as the operator, and until when. A token is
// its claims and an HMAC-SHA256 of them under the session secret, so any
// region that holds the same secret accepts it, and nothing is stored.
package session

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Roles a session can have.
const (
	Wallet   = "wallet"   // an applicant or a member, named by their address
	Operator = "operator" // the operator, named by the operator's email
)

// ErrInvalid means a token signs no one in. It says no more, on purpose.
var ErrInvalid = errors.New("not signed in")

// Identity is who a session says the caller is.
type Identity struct {
	Role      string
	Subject   string // the wallet's address, or the operator's email
	ExpiresAt time.Time
}

// Tokens issues and checks session tokens.
type Tokens struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewTokens answers an issuer whose sessions last ttl. The secret is at least
// 32 bytes, and the same in every region for a session to work in each.
func NewTokens(secret []byte, ttl time.Duration, now func() time.Time) (*Tokens, error) {
	if len(secret) < 32 {
		return nil, errors.New("the session secret must be at least 32 bytes")
	}
	if ttl <= 0 {
		return nil, errors.New("a session must last some time")
	}
	return &Tokens{secret: secret, ttl: ttl, now: now}, nil
}

type claims struct {
	Version int    `json:"v"`
	Role    string `json:"role"`
	Subject string `json:"sub"`
	Expires int64  `json:"exp"`
}

var encoding = base64.RawURLEncoding

func (t *Tokens) mac(payload []byte) []byte {
	m := hmac.New(sha256.New, t.secret)
	m.Write(payload)
	return m.Sum(nil)
}

// Issue answers a session token for subject in role, and who it names.
func (t *Tokens) Issue(role, subject string) (string, Identity) {
	expires := t.now().Add(t.ttl).UTC().Truncate(time.Second)
	payload, _ := json.Marshal(claims{Version: 1, Role: role, Subject: subject, Expires: expires.Unix()})
	return encoding.EncodeToString(payload) + "." + encoding.EncodeToString(t.mac(payload)),
		Identity{Role: role, Subject: subject, ExpiresAt: expires}
}

// Verify answers who a token names, or ErrInvalid.
func (t *Tokens) Verify(token string) (Identity, error) {
	encodedPayload, encodedMAC, ok := strings.Cut(token, ".")
	if !ok {
		return Identity{}, ErrInvalid
	}
	payload, err := encoding.DecodeString(encodedPayload)
	if err != nil {
		return Identity{}, ErrInvalid
	}
	mac, err := encoding.DecodeString(encodedMAC)
	if err != nil || !hmac.Equal(mac, t.mac(payload)) {
		return Identity{}, ErrInvalid
	}
	var c claims
	if err := json.Unmarshal(payload, &c); err != nil || c.Version != 1 {
		return Identity{}, ErrInvalid
	}
	expires := time.Unix(c.Expires, 0).UTC()
	if !t.now().Before(expires) || (c.Role != Wallet && c.Role != Operator) || c.Subject == "" {
		return Identity{}, ErrInvalid
	}
	return Identity{Role: c.Role, Subject: c.Subject, ExpiresAt: expires}, nil
}
