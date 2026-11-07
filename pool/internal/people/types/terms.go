// Package types holds the pool's people: the terms they accept, the
// applications they make and the members they become.
package types

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Scopes of the terms.
const (
	Global   = "global"   // the whole pool
	Regional = "regional" // this region, on top of the global terms
)

// MaxTermsBody is the longest terms the pool takes, in bytes.
const MaxTermsBody = 256 << 10

// Terms is one published version of the terms of service for a scope.
type Terms struct {
	Scope       string
	Version     int
	Body        string
	Hash        string // the body's SHA-256, as hex: what an applicant signs
	PublishedAt time.Time
}

// Hash is the SHA-256 of a terms body, as hex.
func Hash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// CheckTerms says why terms with this scope and body cannot be published.
func CheckTerms(scope, body string) error {
	switch {
	case scope != Global && scope != Regional:
		return Refusal{fmt.Sprintf("the scope of terms is %q or %q, not %q", Global, Regional, scope)}
	case strings.TrimSpace(body) == "":
		return Refusal{"the terms are empty"}
	case len(body) > MaxTermsBody:
		return Refusal{fmt.Sprintf("the terms are longer than %d KiB", MaxTermsBody>>10)}
	}
	return nil
}

// Refusal is a request the pool refuses, with a reason a person can act on.
type Refusal struct{ Reason string }

func (r Refusal) Error() string { return r.Reason }
