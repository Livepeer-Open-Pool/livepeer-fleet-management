package main

import (
	"context"
	"time"

	payoutstypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/types"
	peopletypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/metrics"
)

// poolMetrics gives reg the pool's metrics, each read from the pool's own
// database when it is scraped: its members by status, the applications
// waiting for the operator, and its payouts and their payments by state.
// What cannot be read is left out of that scrape. No label is a member or a
// week.
func poolMetrics(reg *metrics.Registry, members func(context.Context) ([]peopletypes.Member, error),
	waiting func(context.Context) (int, error), payouts func(context.Context) ([]payoutstypes.Payout, error)) {
	within := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 5*time.Second)
	}
	reg.Gauge("pool_members", "Members, by status.", []string{"status"}, func(emit metrics.Emit) {
		ctx, cancel := within()
		defer cancel()
		all, err := members(ctx)
		if err != nil {
			return
		}
		count := map[string]int{peopletypes.Active: 0, peopletypes.Banned: 0}
		for _, m := range all {
			count[m.Status]++
		}
		for status, n := range count {
			emit(float64(n), status)
		}
	})
	reg.Gauge("pool_applications_waiting", "Applications waiting for the operator.", nil, func(emit metrics.Emit) {
		ctx, cancel := within()
		defer cancel()
		if n, err := waiting(ctx); err == nil {
			emit(float64(n))
		}
	})
	// One reading of the payouts serves both metrics of a scrape.
	weeks := func() ([]payoutstypes.Payout, bool) {
		ctx, cancel := within()
		defer cancel()
		all, err := payouts(ctx)
		return all, err == nil
	}
	reg.Gauge("pool_payouts", "Weeks' payouts, by status.", []string{"status"}, func(emit metrics.Emit) {
		all, ok := weeks()
		if !ok {
			return
		}
		count := map[string]int{payoutstypes.Waiting: 0, payoutstypes.Approved: 0, payoutstypes.Paid: 0, payoutstypes.Empty: 0}
		for _, p := range all {
			count[p.Status]++
		}
		for status, n := range count {
			emit(float64(n), status)
		}
	})
	reg.Gauge("pool_payments", "Payments of payouts' lines, by state; failed ones wait for the operator to retry them.", []string{"state"},
		func(emit metrics.Emit) {
			all, ok := weeks()
			if !ok {
				return
			}
			count := map[string]int{payoutstypes.ToPay: 0, payoutstypes.Sending: 0, payoutstypes.Paid: 0, payoutstypes.Failed: 0}
			for _, p := range all {
				for _, line := range p.Lines {
					if line.Payment != payoutstypes.NoPayment {
						count[line.Payment]++
					}
				}
			}
			for state, n := range count {
				emit(float64(n), state)
			}
		})
}
