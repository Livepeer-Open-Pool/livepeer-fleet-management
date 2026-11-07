package session

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

// Gate says who a request comes from, by its bearer token: a session, or
// the operator's API token, which the operator's CLI uses.
type Gate struct {
	Tokens              *Tokens
	OperatorTokenSHA256 string // the operator's API token, kept only as its SHA-256; empty for none
}

// Operator answers the operator, when the request carries an operator
// session or the operator's API token.
func (g Gate) Operator(r *http.Request) (Identity, bool) {
	token, ok := bearer(r)
	if !ok {
		return Identity{}, false
	}
	if id, err := g.Tokens.Verify(token); err == nil {
		return id, id.Role == Operator
	}
	sum := sha256.Sum256([]byte(token))
	if g.OperatorTokenSHA256 != "" && subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(g.OperatorTokenSHA256)) == 1 {
		return Identity{Role: Operator, Subject: "api token"}, true
	}
	return Identity{}, false
}

// Wallet answers the wallet, when the request carries a wallet's session.
func (g Gate) Wallet(r *http.Request) (Identity, bool) {
	token, ok := bearer(r)
	if !ok {
		return Identity{}, false
	}
	id, err := g.Tokens.Verify(token)
	return id, err == nil && id.Role == Wallet
}

func bearer(r *http.Request) (string, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token, ok && token != ""
}
