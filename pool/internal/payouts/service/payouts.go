// Package service holds the rules for the pool's payouts: a payout is made
// from each closed week's batch, its lines go to members' sign-in
// addresses, and the operator approves it, or the pool does when batches
// need no approval.
package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	ledger "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	people "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/mail"
)

// Ledger is the pool's ledger, as payouts read it: the batch each closed
// week wrote, or ledger.ErrNotClosed.
type Ledger interface {
	Batch(ctx context.Context, w ledger.Window) (ledger.Batch, time.Time, error)
}

// Members is the pool's people, as payouts read them: a member by id, or a
// people.NotFound.
type Members interface {
	Member(ctx context.Context, id string) (people.Member, error)
}

// Payouts makes and approves the pool's payouts.
type Payouts struct {
	Store        *store.Store
	Ledger       Ledger
	Members      Members
	NeedApproval func(context.Context) (bool, error) // the setting in force
	Mail         mail.Mailer
	// OperatorEmail, Region, RegionName and AdminSite address the mail that
	// asks the operator to approve a payout.
	OperatorEmail, Region, RegionName, AdminSite string
	CountsFrom                                   time.Time // the ledger's first day; its week is the first payout
	Now                                          func() time.Time
	Log                                          *slog.Logger
	// Weeks answers every week the ledger counts, with each owner's usage:
	// the ledger's windows.
	Weeks func(context.Context) ([]ledger.WindowSummary, error)
	// MemberOf answers the member who signs in with an address, or a
	// people.Forbidden when the wallet is not a member or is banned.
	MemberOf func(ctx context.Context, address string) (people.Member, error)
}

const (
	poolActor   = "pool" // who approves when batches need no approval
	ownerPrefix = "member:"
	day         = "2006-01-02"
)

// MakeDue makes a payout of each week the ledger has closed since the last
// payout, in order, and approves each itself when batches need no approval.
// A ledger it cannot read is logged and tried again on the next pass.
func (p *Payouts) MakeDue(ctx context.Context) {
	next := ledger.WindowOf(p.CountsFrom)
	last, ok, err := p.Store.LastPayout(ctx)
	if err != nil {
		p.Log.Error("could not read the payouts", "event", "payouts_store_failed", "error", err.Error())
		return
	}
	if ok {
		next = ledger.WindowOf(last.AddDate(0, 0, 7))
	}
	for ctx.Err() == nil {
		batch, _, err := p.Ledger.Batch(ctx, next)
		switch {
		case errors.Is(err, ledger.ErrNotClosed):
			return
		case err != nil:
			p.Log.Error("could not read a closed week's batch", "event", "payout_not_made", "week", next.Start.Format(day),
				"error", err.Error())
			return
		}
		if err := p.make(ctx, next, batch); err != nil {
			p.Log.Error("could not make a payout", "event", "payout_not_made", "week", next.Start.Format(day), "error", err.Error())
			return
		}
		next = ledger.WindowOf(next.End)
	}
}

// line is the payout line of an owner the batch pays: to the member's
// address, excluded when the member is banned or there is no such member.
func (p *Payouts) line(ctx context.Context, l ledger.Line, banned string) (types.Line, error) {
	out := types.Line{OwnerID: l.OwnerID, AmountWei: l.PaymentWei, State: types.Included}
	id, isMember := strings.CutPrefix(l.OwnerID, ownerPrefix)
	if !isMember {
		out.State, out.Reason = types.Excluded, "no member has this reference"
		return out, nil
	}
	m, err := p.Members.Member(ctx, id)
	var missing people.NotFound
	switch {
	case errors.As(err, &missing):
		out.State, out.Reason = types.Excluded, "no member has this reference"
		return out, nil
	case err != nil:
		return out, err
	}
	out.MemberID, out.DisplayName, out.Address = m.ID, m.DisplayName, m.Address
	if m.Status == people.Banned {
		out.State, out.Reason = types.Excluded, banned
	}
	return out, nil
}

func (p *Payouts) make(ctx context.Context, w ledger.Window, batch ledger.Batch) error {
	payout := types.Payout{WindowStart: w.Start, Status: types.Waiting, PayableWei: batch.PayableWei, CreatedAt: p.Now().UTC()}
	for _, l := range batch.Lines {
		if !l.Paid {
			continue // the operator's own line is kept, not paid
		}
		line, err := p.line(ctx, l, "banned when the payout was made")
		if err != nil {
			return err
		}
		payout.Lines = append(payout.Lines, line)
	}
	if len(payout.Lines) == 0 {
		payout.Status = types.Empty
	}
	if err := p.Store.AddPayout(ctx, payout); err != nil {
		return err
	}
	p.Log.Info("payout made", "event", "payout_made", "week", w.Start.Format(day), "status", payout.Status,
		"lines", len(payout.Lines), "paying_wei", payout.PayingWei())
	if payout.Status != types.Waiting {
		return nil
	}
	need, err := p.NeedApproval(ctx)
	switch {
	case err != nil:
		p.Log.Error("could not read whether batches need approval; the payout waits for it", "event", "settings_unread",
			"error", err.Error())
	case !need:
		if _, err := p.Approve(ctx, poolActor, w.Start); err != nil {
			return err
		}
	default:
		p.askOperator(ctx, payout)
	}
	return nil
}

func (p *Payouts) askOperator(ctx context.Context, payout types.Payout) {
	week := payout.WindowStart.Format(day)
	included := 0
	for _, l := range payout.Lines {
		if l.State == types.Included {
			included++
		}
	}
	subject := fmt.Sprintf("Open Pool %s: the payout for the week of %s needs approval", p.RegionName, week)
	text := fmt.Sprintf("The week of %s has closed in %s. Its payout pays %d of %d member line(s), %s wei in all.\n\n"+
		"Review it: %s/payouts/%s?region=%s\n", week, p.RegionName, included, len(payout.Lines), payout.PayingWei(),
		strings.TrimRight(p.AdminSite, "/"), week, p.Region)
	if err := p.Mail.Send(ctx, p.OperatorEmail, subject, text); err != nil && !errors.Is(err, mail.ErrNotSetUp) {
		p.Log.Warn("could not mail the operator", "event", "payout_notice_not_sent", "week", week, "error", err.Error())
	}
}

// List answers every payout, newest first.
func (p *Payouts) List(ctx context.Context) ([]types.Payout, error) { return p.Store.Payouts(ctx) }

// Get answers the payout of the week starting start.
func (p *Payouts) Get(ctx context.Context, start time.Time) (types.Payout, error) {
	return p.Store.Payout(ctx, start)
}

// SetLine includes or excludes an owner's line in a payout waiting for
// approval, for by, the operator, writing it to the audit log with it.
// Approval keeps the choice. A line with no member to pay cannot be
// included.
func (p *Payouts) SetLine(ctx context.Context, by string, start time.Time, owner string, include bool) (types.Payout, error) {
	state, reason, detail := types.Excluded, "excluded by the operator", owner+" excluded"
	if include {
		payout, err := p.Store.Payout(ctx, start)
		if err != nil {
			return types.Payout{}, err
		}
		for _, l := range payout.Lines {
			if l.OwnerID == owner && l.Address == "" {
				return types.Payout{}, types.Refusal{Reason: fmt.Sprintf("%s has no address to pay: no member has this reference", owner)}
			}
		}
		state, reason, detail = types.Included, "included by the operator", owner+" included"
	}
	at := p.Now()
	return p.Store.SetLine(ctx, start, owner, state, reason, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "payout.line", Subject: start.Format(day), Detail: detail})
	})
}

// Approve approves the payout of the week starting start for by, the
// operator, or the pool, writing it to the audit log with it. Approval
// fixes every line: an included line the operator did not choose is
// excluded if its member is banned now. An excluded line stays excluded,
// even if the ban was lifted since, unless the operator included it.
func (p *Payouts) Approve(ctx context.Context, by string, start time.Time) (types.Payout, error) {
	payout, err := p.Store.Payout(ctx, start)
	if err != nil {
		return types.Payout{}, err
	}
	decisions := map[string]types.Line{}
	for _, l := range payout.Lines {
		if l.SetByOperator || l.State != types.Included {
			continue
		}
		d, err := p.line(ctx, ledger.Line{OwnerID: l.OwnerID, PaymentWei: l.AmountWei}, "banned when the payout was approved")
		if err != nil {
			return types.Payout{}, err
		}
		decisions[l.OwnerID] = d
	}
	at := p.Now()
	approved, err := p.Store.Approve(ctx, start, decisions, by, at, func(tx *sql.Tx) error {
		return audit.Write(ctx, tx, audit.Entry{At: at, Actor: by, Action: "payout.approve", Subject: start.Format(day)})
	})
	if err != nil {
		return types.Payout{}, err
	}
	p.Log.Info("payout approved", "event", "payout_approved", "week", start.Format(day), "paying_wei", approved.PayingWei(), "by", by)
	return approved, nil
}

// Earnings answers the member who signs in with address their earnings,
// newest week first: each week their servers served something, or the
// pool owes or paid them. A wallet that is not a member, or a banned one,
// is a people.Forbidden.
func (p *Payouts) Earnings(ctx context.Context, address string) ([]types.Week, error) {
	m, err := p.MemberOf(ctx, address)
	if err != nil {
		return nil, err
	}
	owner := ownerPrefix + m.ID
	weeks, err := p.Weeks(ctx)
	if err != nil {
		return nil, err
	}
	lines, err := p.Store.OwnerLines(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := []types.Week{}
	for i := len(weeks) - 1; i >= 0; i-- {
		w := weeks[i]
		week := types.Week{WindowStart: w.Window.Start, ClosedAt: w.ClosedAt, UsageUSD: "0", Line: types.NoPayment,
			Payment: types.NoPayment}
		for _, u := range w.Owners {
			if u.OwnerID == owner {
				week.UsageUSD = u.ValueUSD
			}
		}
		if !w.ClosedAt.IsZero() {
			batch, _, err := p.Ledger.Batch(ctx, w.Window)
			if err != nil {
				return nil, err
			}
			week.PaymentWei = "0"
			for _, l := range batch.Lines {
				if l.OwnerID == owner {
					week.PaymentWei = l.PaymentWei
				}
			}
		}
		line, inPayout := lines[w.Window.Start]
		if inPayout {
			week.Line, week.Reason, week.Payment = line.State, line.Reason, line.Payment
			if line.Payment == types.Paid {
				week.TxHash = line.TxHash
			}
		}
		if week.UsageUSD == "0" && !inPayout && (week.PaymentWei == "" || week.PaymentWei == "0") {
			continue // a week they took no part in
		}
		out = append(out, week)
	}
	return out, nil
}
