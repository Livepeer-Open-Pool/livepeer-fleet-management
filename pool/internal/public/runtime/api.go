// Package runtime serves what the pool tells anyone, without a sign-in:
// the region's terms of payout, the deployments its fleet serves, and the
// leaderboard. The pool's sites read them from browsers on the origins its
// config lists. It also takes the sites' reports of their own errors.
package runtime

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/types"
)

// API is the public part of the pool's API.
type API struct {
	Public *service.Public
	// Now is the clock a minute's error reports are counted by.
	Now func() time.Time
	Log *slog.Logger
}

// Register adds the public endpoints to mux.
func (a API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/public/pool", a.pool)
	mux.HandleFunc("GET /v1/public/deployments", a.deployments)
	mux.HandleFunc("GET /v1/public/leaderboard", a.leaderboard)
	mux.HandleFunc("POST /v1/public/client-errors", a.clientError(&reports{}))
}

func (a API) pool(w http.ResponseWriter, r *http.Request) {
	f, err := a.Public.Facts(r.Context())
	if a.failed(w, err) {
		return
	}
	reply(w, contracts.PublicPool{Region: f.Region, RegionName: f.RegionName, Commission: f.Commission, BatchesNeedApproval: f.BatchesNeedApproval,
		CountsFrom: f.CountsFrom.Format(time.DateOnly), Applying: f.Applying, Members: int64(f.Members)})
}

func (a API) deployments(w http.ResponseWriter, r *http.Request) {
	ds, err := a.Public.Deployments(r.Context())
	if a.failed(w, err) {
		return
	}
	out := contracts.PublicDeploymentList{Deployments: make([]contracts.PublicDeployment, 0, len(ds))}
	for _, d := range ds {
		out.Deployments = append(out.Deployments, contracts.PublicDeployment{ID: d.ID, Capability: d.Capability, Mode: d.Mode, GPUs: d.GPUs,
			PriceUSD: d.PriceUSD, PriceUnit: d.PriceUnit, Servers: int64(d.Servers)})
	}
	reply(w, out)
}

func (a API) leaderboard(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if period == "" {
		period = types.LastWeek
	}
	b, err := a.Public.Leaderboard(r.Context(), period)
	if a.failed(w, err) {
		return
	}
	out := contracts.Leaderboard{Period: b.Period, Leaders: make([]contracts.Leader, 0, len(b.Leaders))}
	if !b.WeekStart.IsZero() {
		out.WeekStart = b.WeekStart.Format(time.DateOnly)
	}
	for _, l := range b.Leaders {
		out.Leaders = append(out.Leaders, contracts.Leader{DisplayName: l.DisplayName, Address: l.Address, EarnedWei: l.EarnedWei,
			UsageUSD: l.UsageUSD, Weeks: int64(l.Weeks)})
	}
	reply(w, out)
}

func (a API) failed(w http.ResponseWriter, err error) bool {
	var refusal types.Refusal
	switch {
	case err == nil:
		return false
	case errors.As(err, &refusal):
		fail(w, http.StatusBadRequest, refusal.Reason)
	case errors.Is(err, service.ErrFleetUnavailable):
		a.Log.Warn("fleet control did not answer the public deployments", "event", "public_fleet_unavailable", "error", err.Error())
		fail(w, http.StatusServiceUnavailable, "the pool's fleet did not answer; try again shortly")
	default:
		a.Log.Error("a public answer failed", "event", "public_failed", "error", err.Error())
		fail(w, http.StatusInternalServerError, "the pool could not answer; try again")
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
