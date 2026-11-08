package load_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/load"
)

func TestPercentilesAreByNearestRank(t *testing.T) {
	var r load.Result
	for i := 100; i >= 1; i-- {
		r.Latencies = append(r.Latencies, time.Duration(i)*time.Millisecond)
	}
	for p, want := range map[float64]time.Duration{50: 50 * time.Millisecond, 95: 95 * time.Millisecond, 99: 99 * time.Millisecond, 100: 100 * time.Millisecond} {
		if got := r.Percentile(p); got != want {
			t.Errorf("p%v: got %s, want %s", p, got, want)
		}
	}
	if got := (load.Result{}).Percentile(50); got != 0 {
		t.Errorf("no latencies: got %s", got)
	}
	one := load.Result{Latencies: []time.Duration{7 * time.Millisecond}}
	if one.Percentile(1) != 7*time.Millisecond || one.Percentile(99) != 7*time.Millisecond {
		t.Errorf("one latency is every percentile")
	}
}

func TestTheRateIsAnsweredRequestsPerSecond(t *testing.T) {
	r := load.Result{OK: 250, Refused: 40, Failed: 3, Elapsed: 10 * time.Second}
	if got := r.PerSecond(); got != 25 {
		t.Fatalf("got %v, want 25", got)
	}
	if got := (load.Result{OK: 5}).PerSecond(); got != 0 {
		t.Fatalf("no time elapsed: got %v", got)
	}
}

// The driver keeps exactly as many requests in flight as asked, and counts
// what each got: answered, refused for want of capacity, or failed.
func TestHammerKeepsConcurrencyRequestsInFlight(t *testing.T) {
	var inFlight, most atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			m := most.Load()
			if n <= m || most.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
	}))
	defer srv.Close()

	r := load.Hammer(context.Background(), srv.Client(), srv.URL, 4, 300*time.Millisecond)
	if r.OK == 0 || r.Refused != 0 || r.Failed != 0 || len(r.Latencies) != r.OK {
		t.Fatalf("got %+v", r)
	}
	if got := most.Load(); got != 4 {
		t.Fatalf("at most %d requests in flight, want 4", got)
	}
	if r.Elapsed < 300*time.Millisecond || r.Percentile(50) < 5*time.Millisecond {
		t.Fatalf("elapsed %s, p50 %s", r.Elapsed, r.Percentile(50))
	}
}

func TestHammerCountsRefusalsAndFailuresApart(t *testing.T) {
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch n.Add(1) % 3 {
		case 0:
			w.WriteHeader(http.StatusServiceUnavailable) // the node has no capacity left
		case 1:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	r := load.Hammer(context.Background(), srv.Client(), srv.URL, 1, 100*time.Millisecond)
	if r.OK == 0 || r.Refused == 0 || r.Failed == 0 {
		t.Fatalf("got %+v", r)
	}
	if r.Failures["HTTP 502"] != r.Failed || r.MostFailures() != "HTTP 502" {
		t.Fatalf("failures by reason: %v, most %q", r.Failures, r.MostFailures())
	}
	// The request in flight when the run ends is cut off, not counted.
	if total, sent := r.OK+r.Refused+r.Failed, int(n.Load()); total != sent && total != sent-1 {
		t.Fatalf("counted %d of %d requests", total, sent)
	}
}

func TestDockerStatsAreRead(t *testing.T) {
	s, err := load.ParseStats("12.34% 45.5MiB / 31.2GiB 1.5MB / 3.25kB")
	if err != nil {
		t.Fatal(err)
	}
	if s.CPUPercent != 12.34 || s.MemoryBytes != 47_710_208 || s.NetInBytes != 1_500_000 || s.NetOutBytes != 3_250 {
		t.Fatalf("got %+v", s)
	}
	for _, bad := range []string{"", "12% 4MiB / 8GiB", "x% 4MiB / 8GiB 1B / 2B", "1% 4XB / 8GiB 1B / 2B"} {
		if _, err := load.ParseStats(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestAFailureWithNoAnswerIsCountedByWhatWentWrong(t *testing.T) {
	r := load.Hammer(context.Background(), http.DefaultClient, "http://127.0.0.1:1/", 1, 50*time.Millisecond)
	if r.Failed == 0 || r.MostFailures() != "connection refused" {
		t.Fatalf("got %+v, most %q", r, r.MostFailures())
	}
	if (load.Result{}).MostFailures() != "" {
		t.Fatal("no failures, no reason")
	}
}
