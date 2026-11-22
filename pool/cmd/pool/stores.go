package main

import (
	"errors"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	payoutsstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	peoplestore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	settingsstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/store"
	settingstypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

// stores are the pool's stores. Each keeps its domain's tables in the one
// database the config names.
type stores struct {
	audit    *audit.Log
	ledger   *store.Store
	settings *settingsstore.Store
	payouts  *payoutsstore.Store
	people   *peoplestore.Store
}

// openStores opens the pool's database at path for each store, creating it
// if need be, and seeds the settings with first, at, unless they are there
// already.
func openStores(path string, first settingstypes.Settings, at time.Time) (s *stores, err error) {
	s = &stores{}
	defer func() {
		if err != nil {
			_ = s.Close()
			s = nil
		}
	}()
	// The audit log's table comes first: every domain writes its entries
	// into it, in the transactions that make the changes.
	if s.audit, err = audit.Open(path); err != nil {
		return s, err
	}
	if s.ledger, err = store.Open(path); err != nil {
		return s, err
	}
	if s.settings, err = settingsstore.Open(path, first, at); err != nil {
		return s, err
	}
	if s.payouts, err = payoutsstore.Open(path); err != nil {
		return s, err
	}
	if s.people, err = peoplestore.Open(path); err != nil {
		return s, err
	}
	return s, nil
}

// Close closes each store that opened.
func (s *stores) Close() error {
	var errs []error
	if s.people != nil {
		errs = append(errs, s.people.Close())
	}
	if s.payouts != nil {
		errs = append(errs, s.payouts.Close())
	}
	if s.settings != nil {
		errs = append(errs, s.settings.Close())
	}
	if s.ledger != nil {
		errs = append(errs, s.ledger.Close())
	}
	if s.audit != nil {
		errs = append(errs, s.audit.Close())
	}
	return errors.Join(errs...)
}
