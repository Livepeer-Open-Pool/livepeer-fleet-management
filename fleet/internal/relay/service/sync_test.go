package service_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// control answers catalog requests from a script, then holds the next one
// until the test ends.
type control struct {
	mu      sync.Mutex
	answers []func() (types.Catalog, error)
	asked   []int64
}

func (c *control) Catalog(ctx context.Context, after int64) (types.Catalog, error) {
	c.mu.Lock()
	c.asked = append(c.asked, after)
	if len(c.answers) == 0 {
		c.mu.Unlock()
		<-ctx.Done()
		return types.Catalog{}, ctx.Err()
	}
	next := c.answers[0]
	c.answers = c.answers[1:]
	c.mu.Unlock()
	return next()
}

func (c *control) askedAfter() []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int64{}, c.asked...)
}

type cache struct {
	mu    sync.Mutex
	saved []int64
}

func (c *cache) Save(cat types.Catalog) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saved = append(c.saved, cat.Revision)
	return nil
}

func (c *cache) revisions() []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]int64{}, c.saved...)
}

func at(revision int64) func() (types.Catalog, error) {
	return func() (types.Catalog, error) { return catalog(revision, "0.002"), nil }
}

func TestTheFleetFollowsFleetControlAndKeepsEachCatalog(t *testing.T) {
	ctl := &control{answers: []func() (types.Catalog, error){at(1), at(2)}}
	kept := &cache{}
	f := service.NewFleet(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = (&service.Sync{Control: ctl, Cache: kept, Fleet: f, Log: quiet()}).Run(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for f.Revision() != 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if f.Revision() != 2 {
		t.Fatalf("the fleet is at revision %d", f.Revision())
	}
	if got := ctl.askedAfter(); len(got) < 3 || got[0] != -1 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("the relay should ask after the revision it holds: %v", got)
	}
	if got := kept.revisions(); len(got) != 2 || got[1] != 2 {
		t.Fatalf("each catalog should be kept: %v", got)
	}
}

func TestWhileFleetControlIsDownTheFleetKeepsWhatItHas(t *testing.T) {
	down := func() (types.Catalog, error) { return types.Catalog{}, errors.New("connection refused") }
	ctl := &control{answers: []func() (types.Catalog, error){down, down, at(5)}}
	f := service.NewFleet(nil, nil)
	f.Update(catalog(4, "0.002"))
	var waits []time.Duration
	s := &service.Sync{Control: ctl, Cache: &cache{}, Fleet: f, Log: quiet(),
		Sleep: func(_ context.Context, d time.Duration) bool { waits = append(waits, d); return true }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = s.Run(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for f.Revision() != 5 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if f.Revision() != 5 {
		t.Fatalf("the fleet is at revision %d", f.Revision())
	}
	if got := ctl.askedAfter(); got[0] != 4 || got[1] != 4 {
		t.Fatalf("while down, the fleet keeps revision 4: %v", got)
	}
	cancel()
	if len(waits) < 2 || waits[1] <= waits[0] {
		t.Fatalf("want a growing wait between failures, got %v", waits)
	}
}
