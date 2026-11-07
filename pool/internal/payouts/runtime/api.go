// Package runtime serves the pool's payouts on the pool's API, read,
// changed line by line and approved by the operator, and makes each week's
// payout on a tick once the ledger has closed the week.
package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	people "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/session"
)

// API is the payouts' part of the pool's API.
type API struct {
	Payouts *service.Payouts
	Sender  *service.Sender // the payout wallet; nil without one
	Gate    session.Gate
	Log     *slog.Logger
}

// Register adds the payouts' endpoints to mux.
func (a API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/payouts", a.list)
	mux.HandleFunc("GET /v1/payouts/{monday}", a.get)
	mux.HandleFunc("PUT /v1/payouts/{monday}/lines/{owner}", a.setLine)
	mux.HandleFunc("POST /v1/payouts/{monday}/approve", a.approve)
	mux.HandleFunc("POST /v1/payouts/{monday}/retry", a.retry)
	mux.HandleFunc("GET /v1/payout-wallet", a.wallet)
	mux.HandleFunc("GET /v1/me/earnings", a.earnings)
}

// Run makes the payout of each week the ledger has closed, and sends
// approved payouts' payments when there is a payout wallet, now and on each
// tick, until ctx ends.
func Run(ctx context.Context, p *service.Payouts, sender *service.Sender, tick <-chan time.Time) {
	for {
		p.MakeDue(ctx)
		if sender != nil {
			sender.Send(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

func (a API) operator(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, ok := a.Gate.Operator(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "only the operator does this; sign in as the operator")
	}
	return id.Subject, ok
}

// monday reads the week from the path, or answers 400.
func monday(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", r.PathValue("monday"))
	if err != nil {
		fail(w, http.StatusBadRequest, "a week is named by its Monday, such as 2026-11-02")
	}
	return t, err == nil
}

func (a API) list(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	payouts, err := a.Payouts.List(r.Context())
	if a.failed(w, err) {
		return
	}
	out := contracts.PayoutList{Payouts: make([]contracts.Payout, len(payouts))}
	for i, p := range payouts {
		out.Payouts[i] = toPayout(p)
	}
	reply(w, out)
}

func (a API) get(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	start, ok := monday(w, r)
	if !ok {
		return
	}
	p, err := a.Payouts.Get(r.Context(), start)
	if a.failed(w, err) {
		return
	}
	reply(w, toPayout(p))
}

func (a API) setLine(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	start, ok := monday(w, r)
	if !ok {
		return
	}
	var body contracts.LineDecision
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err == nil {
		err = json.Unmarshal(data, &body)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "the body is not what this endpoint takes: "+err.Error())
		return
	}
	p, err := a.Payouts.SetLine(r.Context(), by, start, r.PathValue("owner"), body.Included)
	if a.failed(w, err) {
		return
	}
	reply(w, toPayout(p))
}

func (a API) approve(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	start, ok := monday(w, r)
	if !ok {
		return
	}
	p, err := a.Payouts.Approve(r.Context(), by, start)
	if a.failed(w, err) {
		return
	}
	reply(w, toPayout(p))
}

func (a API) retry(w http.ResponseWriter, r *http.Request) {
	by, ok := a.operator(w, r)
	if !ok {
		return
	}
	start, ok := monday(w, r)
	if !ok {
		return
	}
	p, err := a.Payouts.Retry(r.Context(), by, start)
	if a.failed(w, err) {
		return
	}
	reply(w, toPayout(p))
}

func (a API) wallet(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.operator(w, r); !ok {
		return
	}
	var wallet types.Wallet
	var err error
	if a.Sender != nil {
		wallet, err = a.Sender.Wallet(r.Context())
	} else {
		wallet.OwedWei, err = a.Payouts.Store.Owed(r.Context())
	}
	if a.failed(w, err) {
		return
	}
	reply(w, contracts.PayoutWallet{Configured: wallet.Configured, Address: wallet.Address, ChainID: wallet.ChainID,
		BalanceWei: wallet.BalanceWei, OwedWei: wallet.OwedWei, Problem: wallet.Problem})
}

// earnings answers a signed-in member their own earnings, week by week.
func (a API) earnings(w http.ResponseWriter, r *http.Request) {
	id, ok := a.Gate.Wallet(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "sign in with your wallet first")
		return
	}
	weeks, err := a.Payouts.Earnings(r.Context(), id.Subject)
	if a.failed(w, err) {
		return
	}
	out := contracts.MemberWeekList{Weeks: make([]contracts.MemberWeek, len(weeks))}
	for i, wk := range weeks {
		out.Weeks[i] = contracts.MemberWeek{WindowStart: wk.WindowStart.UTC().Format(time.RFC3339), ClosedAt: stamp(wk.ClosedAt),
			UsageUSD: wk.UsageUSD, PaymentWei: wk.PaymentWei, Line: wk.Line, Reason: wk.Reason, Payment: wk.Payment, TxHash: wk.TxHash}
	}
	reply(w, out)
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func toPayout(p types.Payout) contracts.Payout {
	out := contracts.Payout{WindowStart: p.WindowStart.UTC().Format(time.RFC3339), Status: p.Status, PayableWei: p.PayableWei,
		PayingWei: p.PayingWei(), CreatedAt: stamp(p.CreatedAt), ApprovedAt: stamp(p.ApprovedAt), ApprovedBy: p.ApprovedBy,
		PaidAt: stamp(p.PaidAt), Problem: p.Problem, Lines: make([]contracts.PayoutLine, len(p.Lines))}
	for i, l := range p.Lines {
		out.Lines[i] = contracts.PayoutLine{OwnerID: l.OwnerID, MemberID: l.MemberID, DisplayName: l.DisplayName, Address: l.Address,
			AmountWei: l.AmountWei, State: l.State, Reason: l.Reason, SetByOperator: l.SetByOperator, Payment: l.Payment,
			TxHash: l.TxHash, Problem: l.Problem}
	}
	return out
}

// failed answers an error the payouts' rules give with its status: a
// refusal 400, a wallet the people do not let in 403, something missing
// 404 and a conflict 409. Anything else is 500. It says whether there was an error to answer.
func (a API) failed(w http.ResponseWriter, err error) bool {
	var (
		refusal   types.Refusal
		notFound  types.NotFound
		conflict  types.Conflict
		forbidden people.Forbidden
	)
	switch {
	case err == nil:
		return false
	case errors.As(err, &refusal):
		fail(w, http.StatusBadRequest, refusal.Reason)
	case errors.As(err, &notFound):
		fail(w, http.StatusNotFound, notFound.Reason)
	case errors.As(err, &conflict):
		fail(w, http.StatusConflict, conflict.Reason)
	case errors.As(err, &forbidden):
		fail(w, http.StatusForbidden, forbidden.Reason)
	default:
		a.Log.Error("the payouts failed", "event", "payouts_store_failed", "error", err.Error())
		fail(w, http.StatusInternalServerError, "the pool could not do that; try again")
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
