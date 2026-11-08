// Package load measures what the local stack carries, for make load: a
// driver that keeps a number of requests in flight and counts what each got,
// and a reader of what docker stats says a container uses.
package load

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Result is what a run of requests got.
type Result struct {
	OK      int // answered 2xx
	Refused int // answered 503 or 429: no capacity left
	Failed  int // any other answer, or none
	// Latencies are the answered requests', in the order they ended.
	Latencies []time.Duration
	Elapsed   time.Duration
	// Failures counts the failed requests by reason: "HTTP 502", or what
	// went wrong when there was no answer, such as "connection refused".
	Failures map[string]int
}

// MostFailures is the commonest reason requests failed; empty when none did.
func (r Result) MostFailures() string {
	most, reason := 0, ""
	for k, n := range r.Failures {
		if n > most || (n == most && k < reason) {
			most, reason = n, k
		}
	}
	return reason
}

// why names what went wrong with a request that got no answer: the last
// part of its error, as "connection refused" or "i/o timeout".
func why(err error) string {
	text := err.Error()
	if i := strings.LastIndex(text, ": "); i >= 0 {
		text = text[i+2:]
	}
	return text
}

// PerSecond is the rate of answered requests.
func (r Result) PerSecond() float64 {
	if r.Elapsed <= 0 {
		return 0
	}
	return float64(r.OK) / r.Elapsed.Seconds()
}

// Percentile is the answered requests' latency at p, from 0 to 100, by
// nearest rank; zero when none was answered.
func (r Result) Percentile(p float64) time.Duration {
	if len(r.Latencies) == 0 {
		return 0
	}
	sorted := slices.Clone(r.Latencies)
	slices.Sort(sorted)
	rank := int(math.Ceil(p / 100 * float64(len(sorted))))
	return sorted[min(max(rank, 1), len(sorted))-1]
}

// Hammer sends GET url from concurrency workers until d has passed, each
// worker sending its next request when the last is answered.
func Hammer(ctx context.Context, client *http.Client, url string, concurrency int, d time.Duration) Result {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	var (
		mu  sync.Mutex
		out Result
		wg  sync.WaitGroup
	)
	started := time.Now()
	for range concurrency {
		wg.Go(func() {
			for ctx.Err() == nil {
				begun := time.Now()
				status, err := get(ctx, client, url)
				took := time.Since(begun)
				if ctx.Err() != nil && err != nil {
					return // cut off at the end of the run, not failed
				}
				mu.Lock()
				switch {
				case err == nil && status/100 == 2:
					out.OK++
					out.Latencies = append(out.Latencies, took)
				case err == nil && (status == http.StatusServiceUnavailable || status == http.StatusTooManyRequests):
					out.Refused++
				default:
					out.Failed++
					if out.Failures == nil {
						out.Failures = map[string]int{}
					}
					if err != nil {
						out.Failures[why(err)]++
					} else {
						out.Failures[fmt.Sprintf("HTTP %d", status)]++
					}
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	out.Elapsed = time.Since(started)
	return out
}

func get(ctx context.Context, client *http.Client, url string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

// Stats is what docker stats says a container uses.
type Stats struct {
	CPUPercent  float64
	MemoryBytes int64
	NetInBytes  int64
	NetOutBytes int64
}

// ParseStats reads one line of docker stats --no-stream with the format
// "{{.CPUPerc}} {{.MemUsage}} {{.NetIO}}", such as
// "12.34% 45.5MiB / 31.2GiB 1.5MB / 3.25kB".
func ParseStats(line string) (Stats, error) {
	f := strings.Fields(line)
	if len(f) != 7 || f[2] != "/" || f[5] != "/" {
		return Stats{}, fmt.Errorf("docker stats line %q is not CPU, memory and network I/O", line)
	}
	cpu, err := strconv.ParseFloat(strings.TrimSuffix(f[0], "%"), 64)
	if err != nil || !strings.HasSuffix(f[0], "%") {
		return Stats{}, fmt.Errorf("docker stats line %q: no CPU percentage", line)
	}
	var s Stats
	s.CPUPercent = cpu
	for _, v := range []struct {
		text string
		into *int64
	}{{f[1], &s.MemoryBytes}, {f[4], &s.NetInBytes}, {f[6], &s.NetOutBytes}} {
		n, err := size(v.text)
		if err != nil {
			return Stats{}, fmt.Errorf("docker stats line %q: %w", line, err)
		}
		*v.into = n
	}
	return s, nil
}

// units are docker's size suffixes, longest first so that "kB" is not read
// as "B".
var units = []struct {
	suffix string
	bytes  float64
}{
	{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40},
	{"kB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"TB", 1e12}, {"B", 1},
}

func size(text string) (int64, error) {
	for _, u := range units {
		if number, ok := strings.CutSuffix(text, u.suffix); ok {
			v, err := strconv.ParseFloat(number, 64)
			if err != nil || v < 0 {
				return 0, fmt.Errorf("%q is not a size", text)
			}
			return int64(math.Round(v * u.bytes)), nil
		}
	}
	return 0, fmt.Errorf("%q is not a size", text)
}
