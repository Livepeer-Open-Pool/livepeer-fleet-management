// Package service signs people in to the pool: members and applicants with
// their Ethereum wallet, the operator with a code mailed to the operator's
// address. Either way the answer is a session token (providers/session).
package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/mail"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/types"
)

const (
	nonceLife = 10 * time.Minute
	// A signed message may be this old, and the signer's clock this far
	// ahead of the pool's.
	messageAge   = 15 * time.Minute
	clockAhead   = 5 * time.Minute
	codeLife     = 10 * time.Minute
	codeInterval = time.Minute // a code is sent at most this often
	codeGuesses  = 5           // wrong guesses that end a code
)

// Wallet signs members and applicants in with Sign-In with Ethereum.
type Wallet struct {
	Store   *store.Memory
	Tokens  *session.Tokens
	Domains []string // the sites a message may be addressed to
	ChainID int
	Now     func() time.Time
}

// Nonce answers a value the wallet puts in the message it signs, good once
// and for ten minutes, so a captured signature cannot be used again.
func (w *Wallet) Nonce(context.Context) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	nonce, now := hex.EncodeToString(b), w.Now()
	w.Store.AddNonce(nonce, now.Add(nonceLife), now)
	return nonce, nil
}

// SignIn checks a signed sign-in message and answers a session for the
// address that signed it. Every refusal is types.ErrRefused.
func (w *Wallet) SignIn(_ context.Context, message, signature string) (string, session.Identity, error) {
	m, err := types.ParseMessage(message)
	if err != nil {
		return "", session.Identity{}, types.ErrRefused
	}
	now := w.Now()
	switch {
	case !slices.Contains(w.Domains, m.Domain), m.Version != "1", m.ChainID != w.ChainID,
		m.IssuedAt.After(now.Add(clockAhead)), now.Sub(m.IssuedAt) > messageAge,
		!m.ExpiresAt.IsZero() && !now.Before(m.ExpiresAt):
		return "", session.Identity{}, types.ErrRefused
	}
	signer, err := types.RecoverSigner(message, signature)
	if err != nil || !strings.EqualFold(signer, m.Address) {
		return "", session.Identity{}, types.ErrRefused
	}
	// The nonce is spent last, so only a message good in every other way
	// uses it up, and only once.
	if !w.Store.SpendNonce(m.Nonce, now) {
		return "", session.Identity{}, types.ErrRefused
	}
	token, id := w.Tokens.Issue(session.Wallet, signer)
	return token, id, nil
}

// Operator signs the operator in with a six-digit code mailed to their
// address.
type Operator struct {
	Store  *store.Memory
	Tokens *session.Tokens
	Mail   mail.Mailer
	Email  string // the operator's address
	Now    func() time.Time
	Log    *slog.Logger
}

func (o *Operator) isOperator(email string) bool {
	want := strings.ToLower(strings.TrimSpace(o.Email))
	return want != "" && hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(email))), []byte(want))
}

// RequestCode mails a new code when email is the operator's and no code was
// sent in the last minute. It answers the same in every case, so asking
// never tells whose address it is; a code that could not be mailed is
// logged.
func (o *Operator) RequestCode(ctx context.Context, email string) error {
	if !o.isOperator(email) {
		return nil
	}
	now := o.Now()
	if sent := o.Store.SentAt(); !sent.IsZero() && now.Sub(sent) < codeInterval {
		return nil // the code already sent still works
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	o.Store.PutCode(store.Code{Code: code, SentAt: now, Expires: now.Add(codeLife)})
	err = o.Mail.Send(ctx, strings.ToLower(strings.TrimSpace(o.Email)), "Your Open Pool sign-in code",
		"Your Open Pool operator sign-in code is "+code+".\n\nIt works once and expires in ten minutes. If you did not ask for it, ignore this email.")
	if err != nil {
		o.Log.Error("could not mail the operator's sign-in code", "event", "operator_code_not_sent", "error", err.Error())
	}
	return nil
}

// SignIn exchanges the mailed code for an operator session. Every refusal is
// types.ErrRefused; five wrong guesses end the code.
func (o *Operator) SignIn(_ context.Context, email, code string) (string, session.Identity, error) {
	if !o.isOperator(email) {
		return "", session.Identity{}, types.ErrRefused
	}
	live := o.Store.Guess()
	switch {
	case live.Code == "", live.Used, o.Now().After(live.Expires), live.Attempts >= codeGuesses,
		!hmac.Equal([]byte(strings.TrimSpace(code)), []byte(live.Code)), !o.Store.Use(live.Code):
		return "", session.Identity{}, types.ErrRefused
	}
	token, id := o.Tokens.Issue(session.Operator, strings.ToLower(strings.TrimSpace(o.Email)))
	return token, id, nil
}
