package main

import (
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/ledger/store"
	payoutsstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/payouts/store"
	peoplestore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/audit"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/database"
	settingsstore "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/store"
	settingstypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/settings/types"
)

// stores are the pool's stores. Each keeps its domain's tables in the one
// database the config names, and all write through its one connection.
type stores struct {
	db       *database.DB
	audit    *audit.Log
	ledger   *store.Store
	settings *settingsstore.Store
	payouts  *payoutsstore.Store
	people   *peoplestore.Store
}

// openStores opens the pool's database at path, creating it if need be,
// applies each store's migrations, and seeds the settings with first, at,
// unless they are there already.
func openStores(path string, first settingstypes.Settings, at time.Time) (s *stores, err error) {
	db, err := database.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()
	s = &stores{db: db}
	// The audit log's table comes first: every domain writes its entries
	// into it, in the transactions that make the changes.
	if s.audit, err = audit.Open(db.Write, db.Read); err != nil {
		return nil, err
	}
	if s.ledger, err = store.Open(db.Write, db.Read); err != nil {
		return nil, err
	}
	if s.settings, err = settingsstore.Open(db.Write, db.Read, first, at); err != nil {
		return nil, err
	}
	if s.payouts, err = payoutsstore.Open(db.Write, db.Read); err != nil {
		return nil, err
	}
	if s.people, err = peoplestore.Open(db.Write, db.Read); err != nil {
		return nil, err
	}
	return s, nil
}

// Close closes the pool's database.
func (s *stores) Close() error { return s.db.Close() }
