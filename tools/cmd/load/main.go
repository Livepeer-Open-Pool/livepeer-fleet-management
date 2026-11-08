// Command load measures what the local stack carries, for make load:
//
//   - requests through one relay, at rising concurrency, against the same
//     requests straight to the app;
//   - sessions held through one relay;
//   - requests over QUIC against TCP, under packet loss on the agent's link;
//   - media a live app publishes to the node, straight to it against through
//     the agent's tunnel.
//
// It prints each measure with the machine it ran on. It needs the stack up
// (make up). While it runs it raises the deployments' capacities, so the
// node does not refuse what it measures, swaps gpu-1's agent for its TCP-only
// twin and back, and puts everything back when it ends.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/load"
)

func main() {
	each := flag.Duration("each", 10*time.Second, "how long each measure runs")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *each, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "load:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, each time.Duration, out io.Writer) error {
	s, err := open()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "make load: stack %s, %s\n", s.env["LFM_PROJECT"], time.Now().UTC().Format("2006-01-02 15:04 UTC"))
	fmt.Fprintf(out, "Machine: %s\n\n", machine())

	// The node refuses what a deployment's capacity does not cover, so the
	// measures run with capacities far above what they ask for.
	restore, err := s.raiseCapacities(ctx, map[string]int64{"echo": 1000, "live": 1000, "live-far": 100})
	defer restore()
	if err != nil {
		return err
	}
	if err := s.requests(ctx, each, out); err != nil {
		return err
	}
	if err := s.sessions(ctx, out); err != nil {
		return err
	}
	if err := s.transports(ctx, each, out); err != nil {
		return err
	}
	return s.media(ctx, out)
}

// machine names the CPU, the cores, the memory, the kernel and Docker.
func machine() string {
	cpu := "an unknown CPU"
	if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
				cpu = strings.TrimSpace(v)
				break
			}
		}
	}
	memory := ""
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		var kb int64
		if _, err := fmt.Sscanf(string(data), "MemTotal: %d kB", &kb); err == nil {
			memory = fmt.Sprintf(", %.1f GiB", float64(kb)/(1<<20))
		}
	}
	kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	docker, _ := exec.Command("docker", "version", "--format", "{{.Server.Version}}").Output()
	rootless := ""
	if info, _ := exec.Command("docker", "info", "--format", "{{.SecurityOptions}}").Output(); strings.Contains(string(info), "rootless") {
		rootless = ", rootless"
	}
	return fmt.Sprintf("%s, %d CPUs%s; %s %s; Docker %s%s", cpu, runtime.NumCPU(), memory, runtime.GOOS,
		strings.TrimSpace(string(kernel)), strings.TrimSpace(string(docker)), rootless)
}

// requests drives single-shot requests through the node and one relay to
// gpu-1's app, at rising concurrency, and the same straight to the app.
func (s *stack) requests(ctx context.Context, each time.Duration, out io.Writer) error {
	fmt.Fprintf(out, "Requests through one relay: deployment echo on gpu-1, over QUIC; %s at each concurrency\n", each)
	w := table(out, "concurrency", "path", "answered/s", "p50", "p95", "p99", "refused", "failed", "commonest failure", "relay CPU", "relay memory")
	for _, c := range []int{1, 8, 32, 128} {
		for _, path := range []struct{ name, url string }{
			{"node, relay, tunnel", s.node + "/apps/relay-1-echo/app/v1/echo"},
			{"straight to the app", s.fakeapp + "/v1/echo"},
		} {
			r, stats, err := s.measure(ctx, path.url, c, each)
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "%d\t%s\t%.0f\t%s\t%s\t%s\t%d\t%d\t%s\t%s\t%s\n", c, path.name, r.PerSecond(), ms(r.Percentile(50)),
				ms(r.Percentile(95)), ms(r.Percentile(99)), r.Refused, r.Failed, reason(r), cpu(stats, path.name), memory(stats, path.name))
		}
	}
	return end(w, out)
}

// measure hammers url, and samples the relay's use halfway through.
func (s *stack) measure(ctx context.Context, url string, concurrency int, d time.Duration) (load.Result, load.Stats, error) {
	var (
		stats load.Stats
		err   error
		wg    sync.WaitGroup
	)
	wg.Go(func() {
		select {
		case <-ctx.Done():
		case <-time.After(d / 2):
			stats, err = s.stats("relay")
		}
	})
	r := load.Hammer(ctx, s.client, url, concurrency, d)
	wg.Wait()
	if ctx.Err() != nil {
		return r, stats, ctx.Err()
	}
	return r, stats, err
}

// sessions holds persistent sessions open through the relay, many at once,
// and reads the relay's use while they are held.
func (s *stack) sessions(ctx context.Context, out io.Writer) error {
	fmt.Fprintln(out, "Sessions held through one relay: deployment live on gpu-1, reserved at 32 at a time")
	w := table(out, "sessions", "opened", "refused", "opened/s", "relay CPU", "relay memory")
	for _, k := range []int{10, 100, 500} {
		begun := time.Now()
		opened, refused := s.reserveMany(ctx, "relay-1-live", k)
		took := time.Since(begun)
		stats, err := s.stats("relay")
		s.stopAll(ctx, "relay-1-live", opened)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%d\t%d\t%d\t%.0f\t%.1f%%\t%s\n", k, len(opened), refused, float64(len(opened))/took.Seconds(),
			stats.CPUPercent, mib(stats.MemoryBytes))
	}
	return end(w, out)
}

func (s *stack) reserveMany(ctx context.Context, app string, k int) (opened []string, refused int) {
	var mu sync.Mutex
	gate := make(chan struct{}, 32)
	var wg sync.WaitGroup
	for range k {
		gate <- struct{}{}
		wg.Go(func() {
			defer func() { <-gate }()
			session, _, err := s.reserve(ctx, app)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				refused++
				return
			}
			opened = append(opened, session)
		})
	}
	wg.Wait()
	return opened, refused
}

func (s *stack) reserve(ctx context.Context, app string) (session, appURL string, err error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, s.node+"/apps/"+app+"/session", nil)
	resp, err := s.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	var body struct {
		SessionID string `json:"session_id"`
		AppURL    string `json:"app_url"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&body) != nil || body.SessionID == "" {
		return "", "", fmt.Errorf("reserving a session on %s: %d", app, resp.StatusCode)
	}
	return body.SessionID, body.AppURL, nil
}

func (s *stack) stopAll(ctx context.Context, app string, sessions []string) {
	gate := make(chan struct{}, 32)
	var wg sync.WaitGroup
	for _, session := range sessions {
		gate <- struct{}{}
		wg.Go(func() {
			defer func() { <-gate }()
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, s.node+"/apps/"+app+"/session/"+session+"/stop", nil)
			if resp, err := s.client.Do(req); err == nil {
				resp.Body.Close()
			}
		})
	}
	wg.Wait()
}

// transports measures requests through gpu-1 over QUIC, then over TCP, with
// its agent's link to the relay losing packets, and leaves QUIC in place.
func (s *stack) transports(ctx context.Context, each time.Duration, out io.Writer) error {
	fmt.Fprintf(out, "QUIC against TCP under packet loss: deployment echo on gpu-1, 8 at a time, %s each\n", each)
	if err := s.compose(ctx, "build", "--quiet", "netem"); err != nil {
		return err
	}
	w := table(out, "loss", "transport", "answered/s", "p50", "p99", "refused", "failed", "commonest failure")
	defer func() { _ = s.useAgent(context.WithoutCancel(ctx), "agent", "agent-tcp") }()
	for _, t := range []struct{ name, agent, other string }{{"QUIC", "agent", "agent-tcp"}, {"TCP", "agent-tcp", "agent"}} {
		if err := s.useAgent(ctx, t.agent, t.other); err != nil {
			return err
		}
		for _, loss := range []string{"0%", "1%", "5%"} {
			if err := s.netem(ctx, t.agent, loss); err != nil {
				return err
			}
			r := load.Hammer(ctx, s.client, s.node+"/apps/relay-1-echo/app/v1/echo", 8, each)
			if err := s.netem(context.WithoutCancel(ctx), t.agent, ""); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintf(w, "%s\t%s\t%.0f\t%s\t%s\t%d\t%d\t%s\n", loss, t.name, r.PerSecond(), ms(r.Percentile(50)), ms(r.Percentile(99)),
				r.Refused, r.Failed, reason(r))
		}
	}
	return end(w, out)
}

// useAgent stops gpu-1's other agent and starts this one, then waits until
// the node offers gpu-1's echo again.
func (s *stack) useAgent(ctx context.Context, agent, other string) error {
	if err := s.compose(ctx, "stop", other); err != nil {
		return err
	}
	if err := s.compose(ctx, "up", "--detach", "--no-deps", agent); err != nil {
		return err
	}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if status, err := s.get(s.node + "/apps/relay-1-echo/app/v1/echo"); err == nil && status == http.StatusOK {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("gpu-1 did not serve echo through %s within 90 s", agent)
}

// netem makes the agent's link to the relay lose loss of its packets, from a
// sidecar in the agent's network namespace; no loss removes the rule.
func (s *stack) netem(ctx context.Context, agent, loss string) error {
	relay, err := output(ctx, "docker", "inspect", "--format",
		`{{(index .NetworkSettings.Networks "`+s.env["LFM_PROJECT"]+`_wan").IPAddress}}`, s.container("relay"))
	if err != nil {
		return err
	}
	script := `dev=$(ip -o route get ` + strings.TrimSpace(relay) + ` | sed -n 's/.* dev \([^ ]*\).*/\1/p') && tc qdisc del dev "$dev" root 2>/dev/null; `
	if loss != "" && loss != "0%" {
		script += `tc qdisc add dev "$dev" root netem loss ` + loss
	} else {
		script += `true`
	}
	_, err = output(ctx, "docker", "run", "--rm", "--network", "container:"+s.container(agent), "--cap-add", "NET_ADMIN",
		s.env["LFM_PROJECT"]+"-netem", "sh", "-c", script)
	return err
}

// media has a live app publish 64 MiB to the node: gpu-1's straight to the
// node's public address, gpu-2's through its agent's tunnel and the relay.
func (s *stack) media(ctx context.Context, out io.Writer) error {
	const size = 64 << 20
	fmt.Fprintln(out, "Media: a live app publishing 64 MiB to the node, in 1 MiB segments")
	w := table(out, "path", "MiB/s", "relay network in", "relay network out")
	for _, path := range []struct{ name, app string }{
		{"straight to the node (gpu-1)", "relay-1-live"},
		{"through the tunnel and relay (gpu-2)", "relay-1-live-far"},
	} {
		session, appURL, err := s.reserve(ctx, path.app)
		if err != nil {
			return err
		}
		before, err := s.stats("relay")
		if err != nil {
			return err
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/v1/live/start?bytes=%d", appURL, size), nil)
		resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
		if err != nil {
			s.stopAll(ctx, path.app, []string{session})
			return err
		}
		var started struct {
			PublishedBytes int64 `json:"published_bytes"`
			PublishMs      int64 `json:"publish_ms"`
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&started)
		resp.Body.Close()
		after, err := s.stats("relay")
		s.stopAll(ctx, path.app, []string{session})
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK || decodeErr != nil || started.PublishedBytes != size || started.PublishMs <= 0 {
			return fmt.Errorf("publishing media on %s: %d, %+v", path.app, resp.StatusCode, started)
		}
		fmt.Fprintf(w, "%s\t%.0f\t%s\t%s\n", path.name, float64(size)/(1<<20)/(float64(started.PublishMs)/1000),
			mib(after.NetInBytes-before.NetInBytes), mib(after.NetOutBytes-before.NetOutBytes))
	}
	return end(w, out)
}

func table(out io.Writer, headers ...string) *tabwriter.Writer {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	return w
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }

func mib(b int64) string { return fmt.Sprintf("%.1f MiB", float64(b)/(1<<20)) }

// cpu and memory show the relay's use, only for the path that crosses it.
func cpu(s load.Stats, path string) string {
	if strings.HasPrefix(path, "straight") {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", s.CPUPercent)
}

func memory(s load.Stats, path string) string {
	if strings.HasPrefix(path, "straight") {
		return "—"
	}
	return mib(s.MemoryBytes)
}

// end writes the table, then a blank line before the next one.
func end(w *tabwriter.Writer, out io.Writer) error {
	if err := w.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out)
	return err
}

// reason is the commonest failure, or a dash when nothing failed.
func reason(r load.Result) string {
	if most := r.MostFailures(); most != "" {
		return most
	}
	return "—"
}
