// Package store keeps what signing in needs for a few minutes: the nonces
// handed to wallets and the operator's code. It keeps them in memory: each
// lives ten minutes, and a restart only asks the person to sign in again.
package store

import (
	"sync"
	"time"
)

// Memory holds the nonces and the operator's one live code. It is safe for
// concurrent use; each method is atomic.
type Memory struct {
	mu     sync.Mutex
	nonces map[string]time.Time // each nonce and when it expires
	code   Code
}

// Code is the operator's live sign-in code.
type Code struct {
	Code     string
	SentAt   time.Time
	Expires  time.Time
	Attempts int  // guesses taken against it so far
	Used     bool // it signed the operator in
}

// NewMemory answers an empty store.
func NewMemory() *Memory { return &Memory{nonces: map[string]time.Time{}} }

// AddNonce keeps nonce until expires, and forgets those expired by now.
func (m *Memory) AddNonce(nonce string, expires, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for n, e := range m.nonces {
		if e.Before(now) {
			delete(m.nonces, n)
		}
	}
	m.nonces[nonce] = expires
}

// SpendNonce forgets nonce, and answers whether it was there and had not
// expired by now.
func (m *Memory) SpendNonce(nonce string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	expires, ok := m.nonces[nonce]
	delete(m.nonces, nonce)
	return ok && !expires.Before(now)
}

// SentAt answers when the live code was sent; zero if none was.
func (m *Memory) SentAt() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.code.SentAt
}

// PutCode makes c the live code, retiring the one before.
func (m *Memory) PutCode(c Code) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.code = c
}

// Guess counts a guess against the live code and answers the code as it was
// before the guess. Guesses are counted one at a time, so however many
// arrive at once, each sees the count the ones before it left.
func (m *Memory) Guess() Code {
	m.mu.Lock()
	defer m.mu.Unlock()
	before := m.code
	m.code.Attempts++
	return before
}

// Use marks the live code used, and answers whether it was the code given
// and not used yet, so a code signs in once however many use it at once.
func (m *Memory) Use(code string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.code.Code != code || m.code.Used {
		return false
	}
	m.code.Used = true
	return true
}
