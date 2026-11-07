// Package runtime serves signing in on the pool's API: a nonce for a
// wallet, a wallet's signed message exchanged for a session, a code mailed
// to the operator and that code exchanged for a session. Each body is
// decoded with its contract.
package runtime

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/signin/types"
)

// API is signing in's part of the pool's API.
type API struct {
	Wallet   *service.Wallet
	Operator *service.Operator
	Log      *slog.Logger
}

// Register adds signing in's endpoints to mux.
func (a API) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/sign-in/wallet/nonce", a.nonce)
	mux.HandleFunc("POST /v1/sign-in/wallet", a.wallet)
	mux.HandleFunc("POST /v1/sign-in/operator/code", a.operatorCode)
	mux.HandleFunc("POST /v1/sign-in/operator", a.operator)
}

func (a API) nonce(w http.ResponseWriter, r *http.Request) {
	nonce, err := a.Wallet.Nonce(r.Context())
	if err != nil {
		a.Log.Error("could not make a nonce", "event", "nonce_failed", "error", err.Error())
		fail(w, http.StatusInternalServerError, "the pool could not make a nonce; try again")
		return
	}
	reply(w, contracts.WalletNonce{Nonce: nonce, ChainID: int64(a.Wallet.ChainID)})
}

func (a API) wallet(w http.ResponseWriter, r *http.Request) {
	var body contracts.WalletSignIn
	if !parse(w, r, &body) {
		return
	}
	token, id, err := a.Wallet.SignIn(r.Context(), body.Message, body.Signature)
	a.answer(w, token, id, err)
}

func (a API) operatorCode(w http.ResponseWriter, r *http.Request) {
	var body contracts.OperatorCodeRequest
	if !parse(w, r, &body) {
		return
	}
	if err := a.Operator.RequestCode(r.Context(), body.Email); err != nil {
		a.Log.Error("could not make a sign-in code", "event", "operator_code_failed", "error", err.Error())
	}
	// The same answer whatever happened, so it never tells whose address it is.
	w.WriteHeader(http.StatusNoContent)
}

func (a API) operator(w http.ResponseWriter, r *http.Request) {
	var body contracts.OperatorSignIn
	if !parse(w, r, &body) {
		return
	}
	token, id, err := a.Operator.SignIn(r.Context(), body.Email, body.Code)
	a.answer(w, token, id, err)
}

func (a API) answer(w http.ResponseWriter, token string, id session.Identity, err error) {
	switch {
	case errors.Is(err, types.ErrRefused):
		fail(w, http.StatusUnauthorized, err.Error())
	case err != nil:
		a.Log.Error("could not sign in", "event", "sign_in_failed", "error", err.Error())
		fail(w, http.StatusInternalServerError, "the pool could not sign you in; try again")
	default:
		a.Log.Info("signed in", "event", "signed_in", "role", id.Role)
		reply(w, contracts.Session{Token: token, Role: id.Role, Subject: id.Subject,
			ExpiresAt: id.ExpiresAt.UTC().Format(time.RFC3339)})
	}
}

// parse decodes the request's body into v with its contract, or answers 400.
func parse(w http.ResponseWriter, r *http.Request, v any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "the body is not what this endpoint takes: "+err.Error())
		return false
	}
	return true
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(contracts.Error{Error: message})
}
