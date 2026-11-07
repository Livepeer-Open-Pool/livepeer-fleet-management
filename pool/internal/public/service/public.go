// Package service answers what the pool tells anyone: the region's terms of
// payout, the deployments its fleet serves, and the leaderboard. It reads the
// other domains through the ports the pool wires in, and changes nothing.
package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"

	ledgertypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	peopletypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/public/types"
)

// ErrFleetUnavailable means fleet control did not answer.
var ErrFleetUnavailable = errors.New("fleet control did not answer")

// Fleet is what the public view reads of fleet control.
type Fleet interface {
	Deployments(ctx context.Context) ([]types.Deployment, error)
	Servers(ctx context.Context) ([]types.FleetServer, error)
}

// Public answers the pool's public questions.
type Public struct {
	Region     string
	RegionName string
	CountsFrom time.Time
	// Settings answers the commission in force and whether batches need approval.
	Settings func(ctx context.Context) (string, bool, error)
	Terms    func(ctx context.Context) ([]peopletypes.Terms, error)
	Members  func(ctx context.Context) ([]peopletypes.Member, error)
	Weeks    func(ctx context.Context) ([]ledgertypes.WindowSummary, error)
	Batch    func(ctx context.Context, w ledgertypes.Window) (ledgertypes.Batch, error)
	Fleet    Fleet
}

// Facts answers the region's terms of payout.
func (p *Public) Facts(ctx context.Context) (types.Facts, error) {
	commission, approval, err := p.Settings(ctx)
	if err != nil {
		return types.Facts{}, err
	}
	terms, err := p.Terms(ctx)
	if err != nil {
		return types.Facts{}, err
	}
	members, err := p.Members(ctx)
	if err != nil {
		return types.Facts{}, err
	}
	active := 0
	for _, m := range members {
		if m.Status == peopletypes.Active {
			active++
		}
	}
	return types.Facts{
		Region: p.Region, RegionName: p.RegionName, Commission: commission, BatchesNeedApproval: approval, CountsFrom: p.CountsFrom,
		Applying: slices.ContainsFunc(terms, func(t peopletypes.Terms) bool { return t.Scope == peopletypes.Global }), Members: active,
	}, nil
}

// Deployments answers fleet control's deployments, by id, each with the
// number of servers that serve it in rotation and are not retiring.
func (p *Public) Deployments(ctx context.Context) ([]types.Deployment, error) {
	deployments, err := p.Fleet.Deployments(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFleetUnavailable, err)
	}
	servers, err := p.Fleet.Servers(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFleetUnavailable, err)
	}
	serving := map[string]int{}
	for _, s := range servers {
		if s.Retiring {
			continue
		}
		for _, i := range s.Instances {
			if i.Rotation == "in" {
				serving[i.DeploymentID]++
			}
		}
	}
	out := make([]types.Deployment, 0, len(deployments))
	for _, d := range deployments {
		d.Servers = serving[d.ID]
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b types.Deployment) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

// Leaderboard ranks the active members by what the period's closed weeks
// pay them, then by what their servers served, then by name.
func (p *Public) Leaderboard(ctx context.Context, period string) (types.Leaderboard, error) {
	if period != types.LastWeek && period != types.AllTime {
		return types.Leaderboard{}, types.Refusal{Reason: fmt.Sprintf("the period must be %s or %s", types.LastWeek, types.AllTime)}
	}
	weeks, err := p.Weeks(ctx)
	if err != nil {
		return types.Leaderboard{}, err
	}
	var closed []ledgertypes.Window
	for _, w := range weeks {
		if !w.ClosedAt.IsZero() {
			closed = append(closed, w.Window)
		}
	}
	board := types.Leaderboard{Period: period, Leaders: []types.Leader{}}
	if len(closed) == 0 {
		return board, nil
	}
	if period == types.LastWeek {
		closed = closed[len(closed)-1:]
		board.WeekStart = closed[0].Start
	}
	members, err := p.Members(ctx)
	if err != nil {
		return types.Leaderboard{}, err
	}
	byOwner := map[string]peopletypes.Member{}
	for _, m := range members {
		if m.Status == peopletypes.Active {
			byOwner[peopletypes.Owner(m.ID)] = m
		}
	}
	type tally struct {
		earned *big.Int
		usage  []ledgertypes.OwnerUsage
		weeks  int
	}
	tallies := map[string]*tally{}
	for _, w := range closed {
		batch, err := p.Batch(ctx, w)
		if err != nil {
			return types.Leaderboard{}, err
		}
		for _, l := range batch.Lines {
			if _, ok := byOwner[l.OwnerID]; !ok {
				continue
			}
			paid, ok := new(big.Int).SetString(l.PaymentWei, 10)
			if !ok {
				return types.Leaderboard{}, fmt.Errorf("week of %s: %s's payment %q is not wei", w.Start.Format(time.DateOnly), l.OwnerID, l.PaymentWei)
			}
			t := tallies[l.OwnerID]
			if t == nil {
				t = &tally{earned: new(big.Int)}
				tallies[l.OwnerID] = t
			}
			t.earned.Add(t.earned, paid)
			t.usage = append(t.usage, ledgertypes.OwnerUsage{OwnerID: l.OwnerID, ValueUSD: l.UsageUSD})
			t.weeks++
		}
	}
	for owner, t := range tallies {
		_, usage, err := ledgertypes.Tally(t.usage)
		if err != nil {
			return types.Leaderboard{}, err
		}
		m := byOwner[owner]
		board.Leaders = append(board.Leaders, types.Leader{DisplayName: m.DisplayName, Address: m.Address, EarnedWei: t.earned.String(),
			UsageUSD: usage, Weeks: t.weeks})
	}
	slices.SortFunc(board.Leaders, func(a, b types.Leader) int {
		ea, _ := new(big.Int).SetString(a.EarnedWei, 10)
		eb, _ := new(big.Int).SetString(b.EarnedWei, 10)
		ua, _ := new(big.Rat).SetString(a.UsageUSD)
		ub, _ := new(big.Rat).SetString(b.UsageUSD)
		return cmp.Or(eb.Cmp(ea), ub.Cmp(ua), cmp.Compare(a.DisplayName, b.DisplayName))
	})
	return board, nil
}
