package service_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// prober records the tests it is asked to send, and fails those whose
// server it is told to.
type prober struct {
	mu      sync.Mutex
	sent    []string // "server/deployment"
	failing map[string]string
}

func (p *prober) Probe(_ context.Context, _ service.Link, server, deployment string, test apptest.Test) service.Outcome {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, server+"/"+deployment+test.Path)
	if detail, ok := p.failing[server]; ok {
		return service.Outcome{LatencyMs: 40, Detail: detail}
	}
	return service.Outcome{OK: true, LatencyMs: 40}
}

func (p *prober) took() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.sent
	p.sent = nil
	slices.Sort(out)
	return out
}

// reporter keeps the results it is given, refusing them while down.
type reporter struct {
	mu      sync.Mutex
	got     []types.TestResult
	down    bool
	refused int
}

func (r *reporter) ReportTestResults(_ context.Context, results []types.TestResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.down {
		r.refused++
		return errors.New("fleet control is down")
	}
	r.got = append(r.got, results...)
	return nil
}

func (r *reporter) took() []types.TestResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.got
	r.got = nil
	return out
}

type testerRig struct {
	fleet    *service.Fleet
	tester   *service.Tester
	prober   *prober
	reporter *reporter
	now      time.Time
}

// newTesterRig serves "echo", which has a test, and "plain", which has none,
// on gpu-1 and gpu-2.
func newTesterRig() *testerRig {
	test := apptest.Test{Method: "GET", Path: "/healthz", BodyKind: apptest.BodyNone, ExpectStatus: 200, TimeoutMs: 1000}
	f := service.NewFleet([]types.Deployment{{ID: "echo", Capacity: 1, Test: test}, {ID: "plain", Capacity: 1}},
		[]types.Server{
			{ID: "gpu-1", Deployments: []string{"echo", "plain"}},
			{ID: "gpu-2", Deployments: []string{"echo"}},
		})
	rig := &testerRig{fleet: f, prober: &prober{failing: map[string]string{}}, reporter: &reporter{},
		now: time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)}
	n := 0
	rig.tester = &service.Tester{Fleet: f, Prober: rig.prober, Reporter: rig.reporter, Log: quiet(),
		Interval: 10 * time.Minute, Now: func() time.Time { return rig.now },
		NewID: func() string { n++; return fmt.Sprintf("%032d", n) }}
	return rig
}

// pass runs one pass and waits for the tests it started.
func (r *testerRig) pass() {
	r.tester.Pass(context.Background())
	r.tester.Wait()
}

func TestAServerIsTestedWhenItConnectsAndThenEveryInterval(t *testing.T) {
	r := newTesterRig()
	r.pass()
	if sent := r.prober.took(); len(sent) != 0 {
		t.Fatalf("no server is connected, yet tests went to %v", sent)
	}
	r.fleet.Connect("gpu-1", link("a"))
	r.pass()
	if sent := r.prober.took(); !slices.Equal(sent, []string{"gpu-1/echo/healthz"}) {
		t.Fatalf("gpu-1 is tested for echo, which has a test, at once: %v", sent)
	}
	r.now = r.now.Add(10*time.Minute - time.Second)
	r.pass()
	if sent := r.prober.took(); len(sent) != 0 {
		t.Fatalf("not again before the interval: %v", sent)
	}
	r.now = r.now.Add(time.Second)
	r.pass()
	if sent := r.prober.took(); !slices.Equal(sent, []string{"gpu-1/echo/healthz"}) {
		t.Fatalf("again once the interval passed: %v", sent)
	}
}

func TestAServerThatReconnectsIsTestedAgainAtOnce(t *testing.T) {
	r := newTesterRig()
	disconnect := r.fleet.Connect("gpu-1", link("a"))
	r.pass()
	r.prober.took()
	disconnect()
	r.fleet.Connect("gpu-1", link("b"))
	r.fleet.Connect("gpu-2", link("c"))
	r.pass()
	if sent := r.prober.took(); !slices.Equal(sent, []string{"gpu-1/echo/healthz", "gpu-2/echo/healthz"}) {
		t.Fatalf("a new tunnel is tested at once: %v", sent)
	}
}

func TestResultsAreReportedAndRetriedUntilFleetControlTakesThem(t *testing.T) {
	r := newTesterRig()
	r.prober.failing["gpu-2"] = "answered 500, expected 200: CUDA out of memory"
	r.reporter.down = true
	r.fleet.Connect("gpu-1", link("a"))
	r.fleet.Connect("gpu-2", link("b"))
	r.pass()
	r.pass()
	if r.reporter.refused == 0 || len(r.reporter.took()) != 0 {
		t.Fatalf("fleet control is down: the report is tried and refused")
	}
	r.reporter.down = false
	r.pass()
	got := r.reporter.took()
	slices.SortFunc(got, func(a, b types.TestResult) int { return cmp.Compare(a.ServerID, b.ServerID) })
	want := []types.TestResult{
		{ServerID: "gpu-1", DeploymentID: "echo", At: r.now, OK: true, LatencyMs: 40},
		{ServerID: "gpu-2", DeploymentID: "echo", At: r.now, LatencyMs: 40, Detail: "answered 500, expected 200: CUDA out of memory"},
	}
	if len(got) != 2 {
		t.Fatalf("want both results once fleet control is back, got %+v", got)
	}
	for i := range got {
		if got[i].ID == "" || got[i].ID == got[1-i].ID {
			t.Fatalf("each result has its own id: %+v", got)
		}
		want[i].ID = got[i].ID
		if got[i] != want[i] {
			t.Fatalf("want %+v\n got %+v", want[i], got[i])
		}
	}
	r.pass()
	if again := r.reporter.took(); len(again) != 0 {
		t.Fatalf("a result taken is not sent again: %+v", again)
	}
}

func TestAnInstanceOutOfRotationIsTestedAgainSooner(t *testing.T) {
	r := newTesterRig()
	r.tester.Retry = 30 * time.Second
	r.fleet.Update(types.Catalog{Revision: 2, Deployments: r.fleet.Deployments(), Servers: []types.Server{
		{ID: "gpu-1", Deployments: []string{"echo"}, InRotation: []string{"echo"}},
		{ID: "gpu-2", Deployments: []string{"echo"}}, // on probation: its app may still be starting
	}})
	r.fleet.Connect("gpu-1", link("a"))
	r.fleet.Connect("gpu-2", link("b"))
	r.pass()
	r.prober.took()
	r.now = r.now.Add(30 * time.Second)
	r.pass()
	if sent := r.prober.took(); !slices.Equal(sent, []string{"gpu-2/echo/healthz"}) {
		t.Fatalf("after 30 s, only the instance out of rotation: %v", sent)
	}
}
