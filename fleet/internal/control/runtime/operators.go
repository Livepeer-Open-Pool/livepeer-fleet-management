package runtime

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// actorKey holds, in a request's context, the operator whose token it
// carried.
type actorKey struct{}

// actor names the operator a request came from: owner, or a named
// operator.
func actor(r *http.Request) string {
	name, _ := r.Context().Value(actorKey{}).(string)
	return name
}

// operators lets through requests that carry an operator's token: the
// owner's, which is the one in fleet control's config, or one fleet control
// made for a named operator. Either is known only by its SHA-256.
func (a *api) operators(ownerSHA256 string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := ""
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			sum := HashToken(token)
			if subtle.ConstantTimeCompare([]byte(sum), []byte(ownerSHA256)) == 1 {
				name = types.Owner
			} else if named, err := a.c.OperatorByToken(r.Context(), sum); err == nil {
				name = named
			} else if !errors.Is(err, store.ErrNotFound) {
				a.failed(w, err, "")
				return
			}
		}
		if name == "" {
			fail(w, http.StatusUnauthorized, "this needs an operator's API token, as a bearer token")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, name)))
	})
}

// ownerOnly refuses a named operator what only the owner does.
func ownerOnly(w http.ResponseWriter, r *http.Request) bool {
	if actor(r) == types.Owner {
		return true
	}
	fail(w, http.StatusForbidden, "only the owner, who holds the token in fleet control's config, adds and removes operators")
	return false
}

func (a *api) whoami(w http.ResponseWriter, r *http.Request) {
	reply(w, http.StatusOK, contracts.SignedIn{Name: actor(r), Owner: actor(r) == types.Owner})
}

func toOperator(o types.OperatorAccount) contracts.OperatorAccount {
	return contracts.OperatorAccount{Name: o.Name, CreatedAt: o.CreatedAt.UTC().Format(time.RFC3339Nano)}
}

func (a *api) listOperators(w http.ResponseWriter, r *http.Request) {
	operators, err := a.c.Operators(r.Context())
	if a.failed(w, err, "") {
		return
	}
	out := contracts.OperatorAccountList{Operators: make([]contracts.OperatorAccount, 0, len(operators))}
	for _, o := range operators {
		out.Operators = append(out.Operators, toOperator(o))
	}
	reply(w, http.StatusOK, out)
}

// addOperator makes a named operator and shows their token, this once.
func (a *api) addOperator(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	var body contracts.NewOperator
	if !parse(w, r, &body) {
		return
	}
	operator, token, err := a.c.AddOperator(a.by(r, "operator.add", body.Name, "a token of their own"), body.Name)
	switch {
	case errors.Is(err, service.ErrInvalidOperator):
		fail(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, store.ErrExists):
		fail(w, http.StatusConflict, "an operator already has this name")
		return
	case a.failed(w, err, ""):
		return
	}
	a.log.Info("operator added", "event", "operator_added", "operator", operator.Name)
	reply(w, http.StatusCreated, contracts.OperatorToken{Operator: toOperator(operator), Token: token})
}

// removeOperator withdraws a named operator's token.
func (a *api) removeOperator(w http.ResponseWriter, r *http.Request) {
	if !ownerOnly(w, r) {
		return
	}
	name := r.PathValue("name")
	err := a.c.RemoveOperator(a.by(r, "operator.remove", name, "their token no longer works"), name)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "no operator has this name")
		return
	}
	if a.failed(w, err, "") {
		return
	}
	a.log.Info("operator removed", "event", "operator_removed", "operator", name)
	w.WriteHeader(http.StatusNoContent)
}
