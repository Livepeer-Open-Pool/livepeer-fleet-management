package service

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Limits on testing, as in the go-livepeer pool's prober.
const (
	testsAtOnce   = 8    // tests in flight at once
	resultsKept   = 1000 // results waiting for fleet control; the oldest go first
	resultsAtOnce = 100  // results in one report
)

// Outcome is what one test found.
type Outcome struct {
	OK        bool
	LatencyMs int64
	Detail    string // what was wrong, for people to read; empty when it passed
}

// Prober sends a deployment's test to one server, over its tunnel, and holds
// the answer against it.
type Prober interface {
	Probe(ctx context.Context, link Link, server, deployment string, test apptest.Test) Outcome
}

// Reporter tells fleet control what the tests found.
type Reporter interface {
	ReportTestResults(ctx context.Context, results []types.TestResult) error
}

// Tester sends each deployment's test to every server connected here that
// is assigned it: when the server connects, and every Interval after that,
// or every Retry while the instance is not in rotation. It reports what it finds to fleet control, which
// decides rotation, and keeps reporting a result until fleet control takes
// it. It is safe for concurrent use.
type Tester struct {
	Fleet    *Fleet
	Prober   Prober
	Reporter Reporter
	Log      *slog.Logger
	Interval time.Duration
	// Retry, when set, is how often an instance not in rotation is tested
	// instead: a new instance's app may still be starting.
	Retry time.Duration
	Now   func() time.Time
	NewID func() string // a result's id, unique; called by Pass only

	mu       sync.Mutex
	last     map[instanceKey]*lastTest
	pending  []types.TestResult
	slots    chan struct{}
	inFlight sync.WaitGroup
}

type instanceKey struct{ server, deployment string }

// lastTest is when an instance was last sent its test, over which tunnel.
type lastTest struct {
	tunnel  uint64
	at      time.Time
	running bool
}

// Run makes a pass every tick until ctx ends.
func (t *Tester) Run(ctx context.Context, tick time.Duration) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		t.Pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Pass reports the results of tests that finished, and starts the tests that
// are due.
func (t *Tester) Pass(ctx context.Context) {
	t.report(ctx)
	now := t.Now()
	t.mu.Lock()
	if t.last == nil {
		t.last, t.slots = map[instanceKey]*lastTest{}, make(chan struct{}, testsAtOnce)
	}
	present := map[instanceKey]bool{}
	var due []Testable
	for _, x := range t.Fleet.Testables() {
		key := instanceKey{x.Server, x.Deployment}
		present[key] = true
		last, every := t.last[key], t.Interval
		if !x.InRotation && t.Retry > 0 {
			every = t.Retry
		}
		if last != nil && (last.running || (last.tunnel == x.Tunnel && now.Sub(last.at) < every)) {
			continue
		}
		t.last[key] = &lastTest{tunnel: x.Tunnel, at: now, running: true}
		due = append(due, x)
	}
	for key, last := range t.last {
		if !present[key] && !last.running {
			delete(t.last, key) // the server left, or no longer serves it
		}
	}
	t.mu.Unlock()
	for _, x := range due {
		t.inFlight.Add(1)
		go t.probe(ctx, x, t.NewID(), now)
	}
}

func (t *Tester) probe(ctx context.Context, x Testable, id string, at time.Time) {
	defer t.inFlight.Done()
	t.slots <- struct{}{}
	outcome := t.Prober.Probe(ctx, x.Link, x.Server, x.Deployment, x.Test)
	<-t.slots
	result := types.TestResult{ID: id, ServerID: x.Server, DeploymentID: x.Deployment, At: at,
		OK: outcome.OK, LatencyMs: outcome.LatencyMs, Detail: outcome.Detail}
	t.Log.Info("tested an instance", "event", "instance_tested", "server_id", x.Server, "deployment_id", x.Deployment,
		"outcome", map[bool]string{true: "passed", false: "failed"}[outcome.OK], "latency_ms", outcome.LatencyMs, "detail", outcome.Detail)
	t.mu.Lock()
	defer t.mu.Unlock()
	if last := t.last[instanceKey{x.Server, x.Deployment}]; last != nil {
		last.running = false
	}
	t.pending = append(t.pending, result)
	if over := len(t.pending) - resultsKept; over > 0 {
		t.Log.Warn("dropped test results fleet control has not taken", "event", "test_results_dropped", "count", over)
		t.pending = t.pending[over:]
	}
}

// report sends the waiting results to fleet control, a batch at a time,
// keeping them for the next pass if it does not take them.
func (t *Tester) report(ctx context.Context) {
	for {
		t.mu.Lock()
		batch := slices.Clone(t.pending[:min(len(t.pending), resultsAtOnce)])
		t.mu.Unlock()
		if len(batch) == 0 {
			return
		}
		if err := t.Reporter.ReportTestResults(ctx, batch); err != nil {
			t.Log.Warn("fleet control did not take test results", "event", "test_results_unreported", "count", len(batch), "error", err)
			return
		}
		taken := make(map[string]bool, len(batch))
		for _, r := range batch {
			taken[r.ID] = true
		}
		t.mu.Lock() // results may have come, or the oldest gone, meanwhile
		t.pending = slices.DeleteFunc(t.pending, func(r types.TestResult) bool { return taken[r.ID] })
		t.mu.Unlock()
	}
}

// Wait waits for the tests in flight.
func (t *Tester) Wait() { t.inFlight.Wait() }
