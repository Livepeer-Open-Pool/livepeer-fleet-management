//go:build contract

package contracttest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

// The relay in dev/compose.yaml registers deployment "echo" as this app.
const appID = "relay-1-echo"

// TestARelayWithThePinnedNode boots the pinned node, a relay, a fleet agent
// and the fake app, which sits on a network only the agent reaches. It checks
// the whole path: the relay registers, the node lists its app once the agent
// connects, a request through the node reaches the app over the agent's
// tunnel with session headers and without payment headers, and the relay logs
// the session the node opened and closed. Then it checks what happens when
// the agent leaves and when the relay is killed.
func TestARelayWithThePinnedNode(t *testing.T) {
	stack := start(t, "node", "nodeproxy", "relay", "agent", "fakeapp", "agent2", "fakeapp2", "agent3", "registry")

	t.Run("serves the node", func(t *testing.T) {
		waitForDiscovery(t, stack, true, 90*time.Second)
		session := request(t, stack)
		waitFor(t, "the relay to log the session", 15*time.Second, func() bool {
			logs := stack.logs("relay", time.Time{})
			return hasRecord(logs, "session_reserved", session) && hasRecord(logs, "session_released", session)
		})
	})

	t.Run("the node shows gateways a deployment's envelope as the operator wrote it", func(t *testing.T) {
		// As tools/devseed gives echo: the live runner standard counts the
		// envelope's bytes as registered, so nothing on the way may change one.
		const envelope = `{"runner_contract":1,"deployment_revision":"sha256:` +
			"0000000000000000000000000000000000000000000000000000000000000000" + `","endpoints":{"echo":{"profile":"livepeer.echo.v1"}}}`
		body, err := get(stack.node + "/discovery")
		if err != nil {
			t.Fatal(err)
		}
		var listed any
		if err := json.Unmarshal([]byte(body), &listed); err != nil {
			t.Fatalf("the node's discovery: %v\n%s", err, body)
		}
		echo, live := metadataOf(listed, "/apps/relay-1-echo"), metadataOf(listed, "/apps/relay-1-live/")
		if echo == nil || *echo != envelope {
			t.Errorf("echo's metadata in discovery: %v, want %s\n%s", echo, envelope, body)
		}
		if live != nil && *live != "" {
			t.Errorf("live has no envelope, so no metadata: %q", *live)
		}
	})

	t.Run("each agent accepts the desired state fleet control signed for it", func(t *testing.T) {
		for _, a := range []struct{ service, server string }{{"agent", "gpu-1"}, {"agent2", "gpu-2"}} {
			var generation string
			waitFor(t, "the relay to hand "+a.server+" its desired state", 15*time.Second, func() bool {
				generation = fieldOf(stack.logs("relay", time.Time{}), "desired_state_delivered", "server_id", a.server, "generation")
				return generation != ""
			})
			waitFor(t, a.service+" to accept it, verified by the operator's key", 15*time.Second, func() bool {
				return hasField(stack.logs(a.service, time.Time{}), "desired_state_accepted", "generation", generation)
			})
		}
	})

	t.Run("an agent runs the apps its desired state names, and they serve", func(t *testing.T) {
		waitFor(t, "gpu-3's agent to start the fake app and the node to offer it", 3*time.Minute, func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && strings.Contains(body, "/apps/relay-1-applied/app")
		})
		resp, err := http.Get(stack.node + "/apps/relay-1-applied/app/v1/echo")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var echo struct {
			App  string `json:"app"`
			Path string `json:"path"`
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &echo) != nil || echo.App != "applied" || echo.Path != "/v1/echo" {
			t.Fatalf("want the fake app named applied, at /v1/echo: %d %s", resp.StatusCode, body)
		}
		if !hasEvent(stack.logs("agent3", time.Time{}), "desired_state_applied") {
			t.Error("agent3 logged no applied state")
		}
	})

	t.Run("a new spec reaches the instance through a rollout", func(t *testing.T) {
		changed := time.Now()
		stack.operator(t, http.MethodPut, "/v1/deployments/applied", `{"id":"applied","capability":"echo","image":"`+stack.fakeappImage+
			`","command":["-name","applied-2"],"env":[],"port":9000,"gpus":"none","shm_size":"","cache_path":"","mode":"single-shot",`+
			`"capacity":2,"price_usd":"0.001","price_unit":"request","events_path":"","envelope":""}`, nil)
		waitFor(t, "gpu-3 to move to the new spec and serve again", 3*time.Minute, func() bool {
			resp, err := http.Get(stack.node + "/apps/relay-1-applied/app/v1/echo")
			if err != nil {
				return false
			}
			defer resp.Body.Close()
			var echo struct {
				App string `json:"app"`
			}
			return resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&echo) == nil && echo.App == "applied-2"
		})
		// The rollout ends on fleet control's next pass, within 5 s.
		waitFor(t, "fleet control to log the rollout's steps for gpu-3", 15*time.Second, func() bool {
			logs := stack.logs("fleet-control", changed)
			return hasField(logs, "rollout_hold", "server_id", "gpu-3") && hasField(logs, "rollout_deploy", "server_id", "gpu-3") &&
				hasField(logs, "rollout_done", "server_id", "gpu-3")
		})
	})

	t.Run("a live session sends its media straight to the node", func(t *testing.T) {
		session, appURL := reserve(t, stack, "relay-1-live")
		defer stop(t, stack, "relay-1-live", session)
		if segment := startLive(t, appURL); segment != "hello from "+session {
			t.Fatalf("reading the app's segment from the node: %q", segment)
		}
		if hasField(stack.logs("relay", time.Time{}), "node_passthrough", "server_id", "gpu-1") {
			t.Error("gpu-1 reaches the node directly; nothing of it should pass through the relay")
		}
	})

	t.Run("a server with no route to the node sends its media through its tunnel", func(t *testing.T) {
		waitFor(t, "the node to list the far server's app", 30*time.Second, func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && strings.Contains(body, "/apps/relay-1-live-far/session")
		})
		session, appURL := reserve(t, stack, "relay-1-live-far")
		defer stop(t, stack, "relay-1-live-far", session)
		segment := startLive(t, appURL)
		if segment != "hello from "+session {
			t.Fatalf("reading the far app's segment from the node: %q", segment)
		}
		if !hasField(stack.logs("relay", time.Time{}), "node_passthrough", "server_id", "gpu-2") {
			t.Error("the far app's connection to the node did not pass through the relay")
		}
	})

	t.Run("an app its agent started, on a server with no route to the node, sends its media through its agent's tunnel", func(t *testing.T) {
		// gpu-3's agent runs what fleet control signs for it, and is on no
		// network that resolves the node's name. Fleet control's states name
		// the node's address, so the agent answers for it on its apps'
		// networks. The app is told to trust the stack's own certificate as
		// text, since nothing mounts a file into it.
		ca, err := os.ReadFile(filepath.Join(stack.state, "node-public-tls.crt"))
		if err != nil {
			t.Fatal(err)
		}
		command, _ := json.Marshal([]string{"-name", "live-applied", "-ca-pem", string(ca)})
		stack.operator(t, http.MethodPut, "/v1/deployments/live-applied", `{"id":"live-applied","capability":"live-echo","image":"`+stack.fakeappImage+
			`","command":`+string(command)+`,"env":[],"port":9000,"gpus":"none","shm_size":"","cache_path":"","mode":"persistent",`+
			`"capacity":2,"price_usd":"0.60","price_unit":"hour","events_path":"","envelope":""}`, nil)
		stack.operator(t, http.MethodPut, "/v1/deployments/live-applied/test", `{"method":"GET","path":"/healthz","headers":[],"body_kind":"none",`+
			`"body":"","parts":[],"expect_status":200,"expect_content_type":"","expect_contains":[],"expect_json":[],"expect_min_bytes":0,`+
			`"expect_stream":{"min_events":0,"last_contains":""},"timeout_ms":5000}`, nil)
		stack.operator(t, http.MethodPut, "/v1/servers/gpu-3/deployments", `{"deployments":["applied","live-applied"]}`, nil)
		waitFor(t, "gpu-3's agent to start the live app and the node to offer it", 3*time.Minute, func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && strings.Contains(body, "/apps/relay-1-live-applied/session")
		})
		session, appURL := reserve(t, stack, "relay-1-live-applied")
		defer stop(t, stack, "relay-1-live-applied", session)
		if segment := startLive(t, appURL); segment != "hello from "+session {
			t.Fatalf("reading the app's segment from the node: %q", segment)
		}
		// The agent has run several states by now, and with each it looked
		// again whether it reaches the node. It must not take its own
		// answer for the node's, and stop.
		agent := stack.logs("agent3", time.Time{})
		if !hasField(agent, "node_fallback_on", "node_address", "node-public:8443") || hasEvent(agent, "node_fallback_off") {
			t.Error("gpu-3's agent did not say it answers for the node, or stopped answering for it")
		}
		if !hasField(stack.logs("relay", time.Time{}), "node_passthrough", "server_id", "gpu-3") {
			t.Error("the app's connection to the node did not pass through the relay")
		}
	})

	t.Run("the relay and fleet control serve their metrics on listeners of their own", func(t *testing.T) {
		for service, c := range map[string]struct{ port, has string }{
			"relay":         {"9101", `(?m)^fleet_relay_servers_connected [1-9]`},
			"fleet-control": {"9100", `(?m)^fleet_control_servers\{state="connected"\} [1-9]`},
		} {
			// Each image has wget, which its health check uses.
			var out string
			waitFor(t, service+"'s metrics", 30*time.Second, func() bool {
				var err error
				out, err = stack.run(time.Minute, "exec", "-T", service, "wget", "-qO-", "http://127.0.0.1:"+c.port+"/metrics")
				return err == nil && regexp.MustCompile(c.has).MatchString(out)
			})
			if !strings.Contains(out, "_requests_total{") {
				t.Errorf("%s counts no requests:\n%s", service, out)
			}
		}
		// The address the node reaches the relay at answers no metrics.
		if out, err := stack.run(time.Minute, "exec", "-T", "relay", "wget", "-qO-", "http://127.0.0.1:7000/metrics"); err == nil {
			t.Errorf("the relay's runner address served metrics: %s", out)
		}
	})

	t.Run("an app is told when its session is reserved and released", func(t *testing.T) {
		session, _ := reserve(t, stack, "relay-1-live")
		stop(t, stack, "relay-1-live", session)
		waitFor(t, "the app to be told of both events", 15*time.Second, func() bool {
			told, err := get(stack.fakeapp + "/v1/live/events?session=" + session)
			return err == nil && strings.TrimSpace(told) == `["reserved","released"]`
		})
	})

	t.Run("an app that turned an event away is sent it again, before the session's next", func(t *testing.T) {
		resp, err := http.Post(stack.fakeapp+"/v1/live/events/refuse?next=1", "", nil)
		if err != nil || resp.StatusCode != http.StatusNoContent {
			t.Fatalf("asking the app to turn its next event away: %v %v", resp, err)
		}
		resp.Body.Close()
		session, _ := reserve(t, stack, "relay-1-live")
		stop(t, stack, "relay-1-live", session)
		waitFor(t, "the app to be told of both events, in order", 20*time.Second, func() bool {
			told, err := get(stack.fakeapp + "/v1/live/events?session=" + session)
			return err == nil && strings.TrimSpace(told) == `["reserved","released"]`
		})
		logs := stack.logs("relay", time.Time{})
		if !hasRecord(logs, "session_event_retrying", session) || !hasRecord(logs, "session_event_delivered", session) {
			t.Error("the relay did not log that it sent the session's event again")
		}
	})

	t.Run("a session through the node becomes usage in fleet control", func(t *testing.T) {
		session, _ := reserve(t, stack, "relay-1-live")
		waitFor(t, "the relay to bind the session", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", session)
		})
		stop(t, stack, "relay-1-live", session)
		var record contracts.UsageRecord
		waitFor(t, "fleet control to have the session's usage", 15*time.Second, func() bool {
			var page contracts.UsageFeedPage
			stack.operator(t, http.MethodGet, "/v1/usage?limit=1000", "", &page)
			for _, e := range page.Entries {
				if e.Record.SessionID == session {
					record = e.Record
					return true
				}
			}
			return false
		})
		if record.RecordID != "relay-1:"+session || record.Kind != "session" || record.DeploymentID != "live" ||
			record.ServerID != "gpu-1" || record.OwnerID != "operator" || record.PriceUSD != "0.60" || record.PriceUnit != "hour" ||
			record.DurationMs <= 0 || record.ValueUSD == "0" {
			t.Fatalf("want the session at 0.60 an hour, worth its time on gpu-1: %+v", record)
		}
	})

	// The node's o2r channel holds its four newest events, and tells a reader
	// that asks for an older one which event is yet to be written. A relay
	// that fell further behind reads what the node still holds: it loses the
	// events the node dropped, and never the newest.
	t.Run("a relay that falls behind on the node's events reads those the node still holds", func(t *testing.T) {
		stack.must("pause", "relay")
		paused := true
		defer func() { // even on failure, so the next subtest has its relay
			if paused {
				_, _ = stack.run(time.Minute, "unpause", "relay")
			}
		}()
		// Seven events while the relay reads none: three sessions reserved
		// and released, and a fourth reserved.
		for range 3 {
			session, _ := reserve(t, stack, "relay-1-live")
			stop(t, stack, "relay-1-live", session)
		}
		newest, _ := reserve(t, stack, "relay-1-live")
		defer stop(t, stack, "relay-1-live", newest)
		stack.must("unpause", "relay")
		paused = false
		waitFor(t, "the relay to bind the newest session, from its reserved event", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", newest)
		})
	})

	t.Run("tunnels over QUIC", func(t *testing.T) {
		if !hasField(stack.logs("agent", time.Time{}), "tunnel_open", "transport", "quic") {
			t.Fatalf("the agent did not tunnel over QUIC:\n%s", stack.logs("agent", time.Time{}))
		}
	})

	t.Run("falls back to TCP when QUIC leads nowhere", func(t *testing.T) {
		stack.must("stop", "agent")
		defer func() { // even on failure, so the next subtest has its agent
			_, _ = stack.run(time.Minute, "stop", "agent-tcp")
			back := time.Now()
			_, _ = stack.run(time.Minute, "start", "agent")
			waitForServer(t, stack, back, 30*time.Second)
		}()
		stack.must("up", "--detach", "--no-deps", "agent-tcp")
		waitFor(t, "the agent to fall back to a WebSocket", 30*time.Second, func() bool {
			return hasField(stack.logs("agent-tcp", time.Time{}), "tunnel_open", "transport", "websocket")
		})
		waitForDiscovery(t, stack, true, 15*time.Second)
		request(t, stack)
	})

	t.Run("reaches the app only through the tunnel", func(t *testing.T) {
		if out, err := stack.run(time.Minute, "exec", "-T", "relay", "wget", "-q", "-T", "2", "-O-", "http://fakeapp:9000/healthz"); err == nil {
			t.Fatalf("the relay reached the app directly:\n%s", out)
		}
	})

	t.Run("an agent that leaves takes its capacity", func(t *testing.T) {
		stack.must("stop", "agent")
		waitForDiscovery(t, stack, false, 15*time.Second)
		back := time.Now()
		stack.must("start", "agent")
		waitForServer(t, stack, back, 15*time.Second)
	})

	t.Run("a session whose server leaves is released on the node", func(t *testing.T) {
		session, _ := reserve(t, stack, "relay-1-live")
		waitFor(t, "the relay to bind the session", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", session)
		})
		stack.must("stop", "agent")
		defer func() { // even on failure, so the next subtest has its agent
			back := time.Now()
			_, _ = stack.run(time.Minute, "start", "agent")
			waitForServer(t, stack, back, 15*time.Second)
		}()
		waitFor(t, "the relay to stop the session and the node to release it", 15*time.Second, func() bool {
			logs := stack.logs("relay", time.Time{})
			return hasRecord(logs, "session_stopped", session) && hasRecord(logs, "session_released", session)
		})
	})

	// A server whose network fails says nothing as it goes: the relay learns
	// it from its tunnel's silence, at QUIC's idle timeout (15 s), and then
	// releases its session and takes its capacity off the node.
	t.Run("a server that loses its network has its session released and its capacity taken off once its tunnel goes quiet", func(t *testing.T) {
		session, _ := reserve(t, stack, "relay-1-live")
		waitFor(t, "the relay to bind the session", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", session)
		})
		out, err := stack.run(time.Minute, "ps", "--quiet", "agent")
		container := strings.TrimSpace(out)
		if err != nil || container == "" {
			t.Fatalf("gpu-1's agent's container: %v %q", err, out)
		}
		wan := stack.project + "_wan"
		cut := time.Now()
		if out, err := exec.Command("docker", "network", "disconnect", wan, container).CombinedOutput(); err != nil {
			t.Fatalf("cutting gpu-1 off: %v\n%s", err, out)
		}
		defer func() { // even on failure, so the next subtest has its agent
			back := time.Now()
			_ = exec.Command("docker", "network", "connect", wan, container).Run()
			waitForServer(t, stack, back, 45*time.Second)
		}()
		waitFor(t, "the relay to stop the session and the node to release it", 30*time.Second, func() bool {
			logs := stack.logs("relay", time.Time{})
			return hasRecord(logs, "session_stopped", session) && hasRecord(logs, "session_released", session)
		})
		released := time.Since(cut)
		waitForDiscovery(t, stack, false, 15*time.Second)
		t.Logf("the relay released the session %v after the server's network was cut", released.Round(time.Second))
	})

	// Only relays register apps, with the node's bootstrap secret, which no
	// server holds; so nothing a server sends can offer an app, or a price, to
	// the node.
	t.Run("a heartbeat without the bootstrap secret is refused", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, stack.node+"/runners/heartbeat",
			strings.NewReader(`{"runner_id":"intruder","version":"intruder/1","apps":[]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "not-the-bootstrap-secret")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("a heartbeat with a made-up secret: %d, want 401", resp.StatusCode)
		}
	})

	t.Run("re-attaches after a crash", func(t *testing.T) {
		restarted, inTime := stack.crashRelay(t)
		if !inTime {
			waitForDiscovery(t, stack, true, 45*time.Second)
			t.Skip("the relay came back too late to re-attach; see the log above")
		}
		if hasEvent(stack.logs("relay", restarted), "heartbeat_failed") {
			t.Errorf("the restarted relay's heartbeat failed:\n%s", stack.logs("relay", restarted))
		}
		// The agent dials the new relay once it notices the old one died: over
		// QUIC, at the restarted relay's stateless reset or the 15 s idle timeout.
		waitForDiscovery(t, stack, true, 45*time.Second)
		session := request(t, stack)
		waitFor(t, "the restarted relay to log a session", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", restarted), "session_released", session)
		})
	})

	t.Run("a relay killed mid-session comes back, books the session it lost, ends it on the node, and serves", func(t *testing.T) {
		lost, _ := reserve(t, stack, "relay-1-live")
		waitFor(t, "the relay to bind the session", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", lost)
		})
		// The relay keeps its meter's checkpoint every second: a session
		// younger than that is not in one yet, as in a real crash. Two seconds
		// see it kept.
		time.Sleep(2 * time.Second)
		restarted, inTime := stack.crashRelay(t)
		if !inTime {
			// The node forgot the session with the relay: there is nothing
			// left to release, and live takes its sessions again.
			waitForDiscovery(t, stack, true, 45*time.Second)
			t.Skip("the relay came back too late to re-attach; see the log above")
		}
		// The session's usage, ended at the relay's last checkpoint before it
		// was killed, reaches fleet control.
		waitFor(t, "fleet control to have the lost session's usage", 30*time.Second, func() bool {
			var page contracts.UsageFeedPage
			stack.operator(t, http.MethodGet, "/v1/usage?limit=1000", "", &page)
			for _, e := range page.Entries {
				if e.Record.SessionID == lost && e.Record.DurationMs > 0 {
					return true
				}
			}
			return false
		})
		waitFor(t, "the node to offer live again", 45*time.Second, func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && strings.Contains(body, "/apps/relay-1-live/session")
		})
		// The node went on holding the lost session, which the relay can no
		// longer place; the relay releases it there, so the customer stops
		// paying, and live takes its two sessions again.
		waitFor(t, "the restarted relay to stop the lost session on the node", 30*time.Second, func() bool {
			return hasRecord(stack.logs("relay", restarted), "session_stopped", lost)
		})
		tryReserve := func(app string) (string, bool) {
			resp, err := http.Post(stack.node+"/apps/"+app+"/session", "application/json", nil)
			if err != nil {
				return "", false
			}
			defer resp.Body.Close()
			var body struct {
				SessionID string `json:"session_id"`
			}
			if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&body) != nil || body.SessionID == "" {
				return "", false
			}
			return body.SessionID, true
		}
		var first, second string
		waitFor(t, "live to take two sessions again", 30*time.Second, func() bool {
			var ok bool
			if first == "" {
				if first, ok = tryReserve("relay-1-live"); !ok {
					return false
				}
			}
			second, ok = tryReserve("relay-1-live")
			return ok
		})
		stop(t, stack, "relay-1-live", first)
		stop(t, stack, "relay-1-live", second)
	})

	t.Run("a node killed mid-session ends the session's usage, and the relay registers again", func(t *testing.T) {
		session, _ := reserve(t, stack, "relay-1-live")
		waitFor(t, "the relay to bind the session", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", session)
		})
		// Stopped, the node releases its sessions itself; killed, as a crash
		// would, it forgets them and its runners without a word.
		stack.must("kill", "node")
		restarted := time.Now()
		stack.startKilledUntil("node", restarted, func(logs string) bool { return strings.Contains(logs, "event=started") })
		// The relay ends the session's usage, registers again, and its apps are
		// listed again.
		waitFor(t, "the relay to end the sessions the node forgot", 60*time.Second, func() bool {
			return hasEvent(stack.logs("relay", restarted), "sessions_ended_by_node")
		})
		waitFor(t, "the relay to register again", 60*time.Second, func() bool {
			return hasEvent(stack.logs("relay", restarted), "registered")
		})
		waitForDiscovery(t, stack, true, 30*time.Second)
		waitFor(t, "fleet control to have the session's usage", 30*time.Second, func() bool {
			var page contracts.UsageFeedPage
			stack.operator(t, http.MethodGet, "/v1/usage?limit=1000", "", &page)
			for _, e := range page.Entries {
				if e.Record.SessionID == session && e.Record.DurationMs > 0 {
					return true
				}
			}
			return false
		})
		// A new session goes as before.
		waitFor(t, "the node to offer live again", 45*time.Second, func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && strings.Contains(body, "/apps/relay-1-live/session")
		})
		again, _ := reserve(t, stack, "relay-1-live")
		stop(t, stack, "relay-1-live", again)
	})

	t.Run("an instance enters rotation once its test passes, and one that fails never does", func(t *testing.T) {
		var gpu1 contracts.Server
		waitFor(t, "echo to pass its test and broken to fail its own", 15*time.Second, func() bool {
			stack.operator(t, http.MethodGet, "/v1/servers/gpu-1", "", &gpu1)
			echo, broken := instanceOf(gpu1, "echo"), instanceOf(gpu1, "broken")
			return echo.Rotation == "in" && broken.Failures > 0
		})
		if echo := instanceOf(gpu1, "echo"); echo.Reason != "passed its test" || echo.Hold {
			t.Errorf("echo is in rotation by its test: %+v", echo)
		}
		if broken := instanceOf(gpu1, "broken"); broken.Rotation != "probation" {
			t.Errorf("broken stays on probation: %+v", broken)
		}
		var results contracts.TestResultList
		stack.operator(t, http.MethodGet, "/v1/servers/gpu-1/test-results", "", &results)
		found := false
		for _, r := range results.Results {
			found = found || (r.DeploymentID == "broken" && !r.OK && strings.HasPrefix(r.Detail, "answer has no data[0].id"))
		}
		if !found {
			t.Errorf("want broken's failure, saying why, among %+v", results.Results)
		}
		if body, err := get(stack.node + "/discovery"); err != nil || strings.Contains(body, "/apps/relay-1-broken/") {
			t.Errorf("the node lists broken, which has no instance in rotation: %v\n%s", err, body)
		}
	})

	t.Run("an instance held out of rotation takes its capacity off the node", func(t *testing.T) {
		stack.operator(t, http.MethodPut, "/v1/servers/gpu-1/instances/echo/hold", `{"rotation":"out","reason":""}`, nil)
		waitForDiscovery(t, stack, false, 15*time.Second)
		stack.operator(t, http.MethodPut, "/v1/servers/gpu-1/instances/echo/hold", `{"rotation":"in","reason":""}`, nil)
		waitForDiscovery(t, stack, true, 15*time.Second)
	})

	t.Run("an instance capped takes only as many sessions as its cap", func(t *testing.T) {
		// live takes 2 sessions an instance; gpu-1's, capped at 1, takes 1.
		var in contracts.Instance
		stack.operator(t, http.MethodPut, "/v1/servers/gpu-1/instances/live/capacity", `{"capacity":1}`, &in)
		if in.Capacity != 1 {
			t.Fatalf("capped: %+v", in)
		}
		first, _ := reserve(t, stack, "relay-1-live")
		defer stop(t, stack, "relay-1-live", first)
		waitFor(t, "the node to refuse a second session on live", 15*time.Second, func() bool {
			second, ok := tryReserve(stack, "relay-1-live")
			if ok { // the relay has not registered the cap yet
				stop(t, stack, "relay-1-live", second)
			}
			return !ok
		})

		// Uncapped, it takes its deployment's 2 again.
		stack.operator(t, http.MethodPut, "/v1/servers/gpu-1/instances/live/capacity", `{"capacity":0}`, &in)
		var second string
		waitFor(t, "the node to take a second session on live", 15*time.Second, func() bool {
			var ok bool
			second, ok = tryReserve(stack, "relay-1-live")
			return ok
		})
		stop(t, stack, "relay-1-live", second)
	})

	t.Run("a credential replaced in fleet control disconnects its server at once", func(t *testing.T) {
		replaced := time.Now()
		stack.operator(t, http.MethodPost, "/v1/servers/gpu-1/credential", "", nil)
		waitFor(t, "the relay to disconnect gpu-1", 10*time.Second, func() bool {
			return hasField(stack.logs("relay", replaced), "server_disconnected", "server_id", "gpu-1")
		})
		waitFor(t, "gpu-1's old credential to be refused", 30*time.Second, func() bool {
			return hasEvent(stack.logs("agent", replaced), "tunnel_refused")
		})
		waitForDiscovery(t, stack, false, 15*time.Second)
	})

	t.Run("an instance taken off its server finishes its session, then goes", func(t *testing.T) {
		offersLiveFar := func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && strings.Contains(body, "/apps/relay-1-live-far/session")
		}
		// gpu-2's agent may still be finding the relay restarted above: over
		// QUIC that takes up to its 15 s idle timeout.
		waitFor(t, "the node to offer live-far", 45*time.Second, offersLiveFar)
		session, _ := reserve(t, stack, "relay-1-live-far")
		waitFor(t, "the relay to bind the session to gpu-2", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", session)
		})
		var gpu2 contracts.Server
		stack.operator(t, http.MethodPut, "/v1/servers/gpu-2/deployments", `{"deployments":[]}`, &gpu2)
		if leaving := instanceOf(gpu2, "live-far"); len(gpu2.Deployments) != 0 || !leaving.Leaving || leaving.Rotation != "out" {
			t.Fatalf("gpu-2's live-far leaves, out of rotation: %+v", gpu2)
		}
		// The node no longer offering it, the relay has served the change. The
		// relay reports every 5 s and fleet control sweeps every 5 s: for
		// longer than both, live-far stays, with its session running.
		waitFor(t, "the node to stop offering live-far", 15*time.Second, func() bool { return !offersLiveFar() })
		waitFor(t, "the relay to report gpu-2 with its session", 15*time.Second, func() bool {
			stack.operator(t, http.MethodGet, "/v1/servers/gpu-2", "", &gpu2)
			return gpu2.RelayID == "relay-1" && gpu2.Sessions == 1
		})
		throughout(t, "gpu-2's live-far staying while its session runs", 15*time.Second, func() string {
			stack.operator(t, http.MethodGet, "/v1/servers/gpu-2", "", &gpu2)
			switch {
			case !instanceOf(gpu2, "live-far").Leaving:
				return fmt.Sprintf("live-far is no longer leaving gpu-2: %+v", gpu2.Instances)
			case gpu2.Sessions != 1:
				return fmt.Sprintf("gpu-2 reports %d sessions", gpu2.Sessions)
			case hasRecord(stack.logs("relay", time.Time{}), "session_stopped", session):
				return "the relay stopped the session"
			}
			return ""
		})

		resp, err := http.Post(stack.node+"/apps/relay-1-live-far/session/"+session+"/stop", "application/json", nil)
		if err != nil || resp.StatusCode/100 != 2 {
			t.Fatalf("stopping the session through the node: %v, %v", resp, err)
		}
		resp.Body.Close()
		waitFor(t, "fleet control to remove gpu-2's live-far", 30*time.Second, func() bool {
			stack.operator(t, http.MethodGet, "/v1/servers/gpu-2", "", &gpu2)
			return instanceOf(gpu2, "live-far").DeploymentID == ""
		})

		// Assigned again, it starts over on probation and enters rotation once
		// its test passes, as the retirement below needs.
		stack.operator(t, http.MethodPut, "/v1/servers/gpu-2/deployments", `{"deployments":["live-far"]}`, &gpu2)
		waitFor(t, "the node to offer live-far again", 45*time.Second, offersLiveFar)
	})

	t.Run("a retired server finishes its session and is then refused", func(t *testing.T) {
		// gpu-2's agent may still be finding the relay restarted above: over
		// QUIC that takes up to its 15 s idle timeout.
		waitFor(t, "the node to offer live-far", 45*time.Second, func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && strings.Contains(body, "/apps/relay-1-live-far/session")
		})
		session, _ := reserve(t, stack, "relay-1-live-far")
		waitFor(t, "the relay to bind the session to gpu-2", 15*time.Second, func() bool {
			return hasRecord(stack.logs("relay", time.Time{}), "session_reserved", session)
		})
		retired := time.Now()
		var gpu2 contracts.Server
		stack.operator(t, http.MethodPost, "/v1/servers/gpu-2/retire", "", &gpu2)
		if !gpu2.Retiring || instanceOf(gpu2, "live-far").Rotation != "out" {
			t.Fatalf("gpu-2 retires out of rotation: %+v", gpu2)
		}
		waitFor(t, "the node to stop offering live-far", 15*time.Second, func() bool {
			body, err := get(stack.node + "/discovery")
			return err == nil && !strings.Contains(body, "/apps/relay-1-live-far/")
		})
		waitFor(t, "the relay to report gpu-2 with its session", 15*time.Second, func() bool {
			stack.operator(t, http.MethodGet, "/v1/servers/gpu-2", "", &gpu2)
			return gpu2.RelayID == "relay-1" && gpu2.Sessions == 1
		})
		if hasField(stack.logs("relay", retired), "server_disconnected", "server_id", "gpu-2") {
			t.Fatal("gpu-2 was disconnected with its session still running")
		}

		resp, err := http.Post(stack.node+"/apps/relay-1-live-far/session/"+session+"/stop", "application/json", nil)
		if err != nil || resp.StatusCode/100 != 2 {
			t.Fatalf("stopping the session through the node: %v, %v", resp, err)
		}
		resp.Body.Close()
		waitFor(t, "fleet control to remove gpu-2 and the relay to disconnect it", 30*time.Second, func() bool {
			return hasField(stack.logs("relay", retired), "server_disconnected", "server_id", "gpu-2")
		})
		waitFor(t, "gpu-2's credential to be refused", 30*time.Second, func() bool {
			return hasEvent(stack.logs("agent2", retired), "tunnel_refused")
		})
	})

}

// waitForDiscovery waits until the node lists the relay's app, or until it
// no longer does.
func waitForDiscovery(t *testing.T, stack *stack, listed bool, limit time.Duration) {
	t.Helper()
	what := "the node to list the relay's app"
	if !listed {
		what = "the node to stop listing the relay's app"
	}
	waitFor(t, what, limit, func() bool {
		body, err := get(stack.node + "/discovery")
		return err == nil && strings.Contains(body, "/apps/"+appID+"/app") == listed
	})
}

// waitForServer waits until gpu-1, whose agent came back after since, serves
// again: the relay has its tunnel, and the node lists the app. The listing
// alone does not say so. When an agent leaves and returns within a heartbeat,
// the node still lists the app from before it left; a session reserved then
// finds no server at the relay, which stops it at once (lfm-vve).
func waitForServer(t *testing.T, stack *stack, since time.Time, limit time.Duration) {
	t.Helper()
	waitFor(t, "the relay to have gpu-1's tunnel again", limit, func() bool {
		return hasField(stack.logs("relay", since), "server_connected", "server_id", "gpu-1")
	})
	waitForDiscovery(t, stack, true, limit)
}

// reserve opens a persistent session on app through the node, as a gateway
// would, and returns its id and the URL its requests go to.
func reserve(t *testing.T, stack *stack, app string) (session, appURL string) {
	t.Helper()
	resp, err := http.Post(stack.node+"/apps/"+app+"/session", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		SessionID string `json:"session_id"`
		AppURL    string `json:"app_url"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&body) != nil || body.SessionID == "" {
		t.Fatalf("reserving a session on %s: %d", app, resp.StatusCode)
	}
	return body.SessionID, body.AppURL
}

// startLive starts a live session at appURL, checks the app publishes at the
// node's public address, and returns the segment the app published, read back
// from the node.
func startLive(t *testing.T, appURL string) string {
	t.Helper()
	resp, err := http.Post(appURL+"/v1/live/start", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var started struct {
		Channels []struct {
			URL         string `json:"url"`
			InternalURL string `json:"internal_url"`
		} `json:"channels"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &started) != nil || len(started.Channels) != 1 {
		t.Fatalf("starting the live session: %d %s", resp.StatusCode, body)
	}
	if !strings.HasPrefix(started.Channels[0].InternalURL, "https://node-public:8443/") {
		t.Errorf("the app should publish at the node's public address, not %s", started.Channels[0].InternalURL)
	}
	segment, err := get(started.Channels[0].URL + "/0")
	if err != nil {
		t.Fatalf("reading the app's segment from the node: %v", err)
	}
	return segment
}

// stop ends a persistent session through the node, as its gateway would.
// tryReserve asks the node for a session on app, and reports whether it gave one.
func tryReserve(stack *stack, app string) (string, bool) {
	resp, err := http.Post(stack.node+"/apps/"+app+"/session", "application/json", nil)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var body struct {
		SessionID string `json:"session_id"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&body) != nil || body.SessionID == "" {
		return "", false
	}
	return body.SessionID, true
}

func stop(t *testing.T, stack *stack, app, session string) {
	t.Helper()
	resp, err := http.Post(stack.node+"/apps/"+app+"/session/"+session+"/stop", "application/json", nil)
	if err != nil {
		t.Errorf("stopping %s: %v", session, err)
		return
	}
	resp.Body.Close()
}

// request sends one request through the node to the relay's app, checks what
// the app saw, and returns the session the node opened for it.
func request(t *testing.T, stack *stack) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, stack.node+"/apps/"+appID+"/app/v1/echo?x=1", nil)
	req.Header.Set("Livepeer-Payment", "a-ticket")
	req.Header.Set("Livepeer-Segment", "a-segment")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("request through the node: %d %s", resp.StatusCode, body)
	}
	var echo struct {
		Path    string              `json:"path"`
		Query   string              `json:"query"`
		Headers map[string][]string `json:"headers"`
	}
	if err := json.Unmarshal(body, &echo); err != nil {
		t.Fatalf("the app's echo is not JSON: %s", body)
	}
	if echo.Path != "/v1/echo" || echo.Query != "x=1" {
		t.Errorf("the app saw %s?%s; want /v1/echo?x=1", echo.Path, echo.Query)
	}
	for _, name := range []string{"Livepeer-Payment", "Livepeer-Segment"} {
		if _, ok := echo.Headers[name]; ok {
			t.Errorf("%s reached the app", name)
		}
	}
	session := first(echo.Headers["Livepeer-Session-Id"])
	if session == "" || first(echo.Headers["Livepeer-Runner-Route"]) != appID {
		t.Fatalf("session headers did not reach the app: %v", echo.Headers)
	}
	return session
}

// stack is one Compose project of the local stack, on its own free ports.
type stack struct {
	t       *testing.T
	project string
	envFile string
	file    string
	// overrides are Compose files laid over file, as the devnet's is.
	overrides []string
	node      string // the node's base URL
	// nodeMetrics is the node's metrics address, where its payment and
	// redemption counters are.
	nodeMetrics string
	signer      string // the devnet signer's payment API, where customers ask it to pay
	pool        string // the pool's API
	poolToken   string // the operator's token for the pool's API
	fakeapp     string // gpu-1's fake app, on the port the stack publishes for poking it
	control     string // fleet control's API
	registry    string // the stack's registry, host:port
	// fakeappImage is the fake app as gpu-3 runs it, pinned by digest.
	fakeappImage string
	apiToken     string
	state        string // the state folder: certificates and credentials
	dockerSocket string // the Docker socket on the host, which agents drive
	root         string // the repository
}

func start(t *testing.T, services ...string) *stack {
	t.Helper()
	return startWith(t, nil, services...)
}

// startWith starts services as start does, with Compose files laid over
// dev/compose.yaml, named from the repository's root.
func startWith(t *testing.T, overrides []string, services ...string) *stack {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("the contract tests need Docker with Compose; make test runs the others")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	s := &stack{t: t, project: "lfm-ct-" + randomHex(t, 4), file: filepath.Join(root, "dev", "compose.yaml")}
	for _, o := range overrides {
		s.overrides = append(s.overrides, filepath.Join(root, o))
	}
	ports := map[string]int{}
	var env strings.Builder
	s.apiToken = randomHex(t, 32)
	fmt.Fprintf(&env, "LFM_PROJECT=%s\nLFM_BOOTSTRAP_SECRET=%s\nLFM_API_TOKEN=%s\nLFM_RELAY_TOKEN=%s\n",
		s.project, randomHex(t, 32), s.apiToken, randomHex(t, 32))
	// The pool's settings, for the tests that run it: it counts from today.
	s.poolToken = randomHex(t, 32)
	fmt.Fprintf(&env, "LFM_POOL_API_TOKEN=%s\nLFM_READER_TOKEN=%s\nLFM_SESSION_SECRET=%s\nLFM_COUNTS_FROM=%s\n",
		s.poolToken, randomHex(t, 32), randomHex(t, 32), time.Now().UTC().Format(time.DateOnly))
	for _, key := range []string{"NODE", "NODE_METRICS", "FAKEAPP", "RELAY", "METRICS", "LOGS", "TRACES", "OTLP", "CONTROL", "REGISTRY", "POOL", "SIGNER"} {
		ports[key] = freePort(t)
		fmt.Fprintf(&env, "LFM_%s_PORT=%d\n", key, ports[key])
	}
	s.state = filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(s.state, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"relay", "node-public"} {
		selfSigned(t, s.state, name)
	}
	for _, server := range []string{"gpu-1", "gpu-2", "gpu-3"} { // devseed writes them; Compose wants them at once
		if err := os.WriteFile(filepath.Join(s.state, server+".credential"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fmt.Fprintf(&env, "LFM_STATE_DIR=%s\n", s.state)
	// gpu-3's agent drives this Docker: rootless Docker names its socket in
	// DOCKER_HOST, as dev/lib.sh reads it.
	socket := "/var/run/docker.sock"
	if host, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		socket = host
	}
	fmt.Fprintf(&env, "LFM_DOCKER_SOCKET=%s\n", socket)
	s.dockerSocket = socket
	s.envFile = filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(s.envFile, []byte(env.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	s.node = fmt.Sprintf("http://127.0.0.1:%d", ports["NODE"])
	s.fakeapp = fmt.Sprintf("http://127.0.0.1:%d", ports["FAKEAPP"])
	s.control = fmt.Sprintf("http://127.0.0.1:%d", ports["CONTROL"])
	s.registry = fmt.Sprintf("127.0.0.1:%d", ports["REGISTRY"])
	s.nodeMetrics = fmt.Sprintf("http://127.0.0.1:%d", ports["NODE_METRICS"])
	s.signer = fmt.Sprintf("http://127.0.0.1:%d", ports["SIGNER"])
	s.pool = fmt.Sprintf("http://127.0.0.1:%d", ports["POOL"])
	s.root = root

	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("logs of %s:\n%s", s.project, s.compose(time.Minute, "logs", "--no-color"))
		}
		s.compose(3*time.Minute, "down", "--volumes", "--remove-orphans", "--rmi", "local")
		// What gpu-3's agent ran from its desired state, and the fake app pushed for it.
		_ = exec.Command("docker", "compose", "-p", s.project+"-gpu-3", "down", "--volumes", "--remove-orphans").Run()
		_ = exec.Command("docker", "image", "rm", s.registry+"/fakeapp:dev").Run()
		for _, project := range []string{s.project, s.project + "-gpu-3"} {
			if left, _ := exec.Command("docker", "ps", "--all", "--quiet", "--filter", "label=com.docker.compose.project="+project).Output(); len(left) > 0 {
				t.Errorf("compose down left containers of %s behind: %s", project, left)
				_ = exec.Command("docker", append([]string{"rm", "--force"}, strings.Fields(string(left))...)...).Run()
			}
		}
	})
	// The agents read the credentials fleet control issues: start everything
	// else, seed fleet control as dev/up.sh does, then the agents.
	var agents, others []string
	for _, service := range services {
		if strings.HasPrefix(service, "agent") {
			agents = append(agents, service)
		} else {
			others = append(others, service)
		}
	}
	s.up(others...)
	s.fakeappImage = s.pushFakeApp()
	s.seed(s.fakeappImage)
	s.up(agents...)
	return s
}

// pushFakeApp pushes the stack's fake app to its registry, as dev/up.sh
// does, and returns its reference pinned by digest, which gpu-3's desired
// state runs.
func (s *stack) pushFakeApp() string {
	s.t.Helper()
	ref := s.registry + "/fakeapp:dev"
	for _, args := range [][]string{{"tag", s.project + "-fakeapp", ref}, {"push", "--quiet", ref}} {
		if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
			s.t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	out, err := exec.Command("docker", "image", "inspect", "--format", `{{range .RepoDigests}}{{println .}}{{end}}`, ref).Output()
	if err != nil {
		s.t.Fatal(err)
	}
	for _, digest := range strings.Fields(string(out)) {
		if strings.HasPrefix(digest, s.registry+"/fakeapp@") {
			return digest
		}
	}
	s.t.Fatalf("the pushed fake app has no digest from %s: %s", s.registry, out)
	return ""
}

func (s *stack) up(services ...string) {
	s.t.Helper()
	if len(services) == 0 {
		return // Compose would start every service
	}
	args := append([]string{"up", "--detach", "--build", "--wait", "--wait-timeout", "180"}, services...)
	if out, err := s.run(10*time.Minute, args...); err != nil {
		s.t.Fatalf("compose up: %v\n%s", err, out)
	}
}

// seed puts the stack's deployments and servers into fleet control with
// tools/cmd/devseed, which writes each server's credential for its agent.
func (s *stack) seed(fakeappImage string) {
	s.t.Helper()
	cmd := exec.Command("go", "run", "./tools/cmd/devseed", "-control", s.control, "-state", s.state, "-fakeapp-image", fakeappImage)
	cmd.Dir = s.root
	cmd.Env = append(os.Environ(), "LFM_API_TOKEN="+s.apiToken)
	if out, err := cmd.CombinedOutput(); err != nil {
		s.t.Fatalf("devseed: %v\n%s", err, out)
	}
}

// logs returns a service's logs, from since on unless since is zero.
// operator calls the Control API with the operator's token, fails the test
// unless fleet control answers 200, and decodes the answer into out, if any.
func (s *stack) operator(t *testing.T, method, path, body string, out any) {
	t.Helper()
	req, _ := http.NewRequest(method, s.control+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.apiToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		t.Fatalf("%s %s: fleet control answered %d: %s", method, path, resp.StatusCode, answer)
	}
	if out != nil {
		if err := json.Unmarshal(answer, out); err != nil {
			t.Fatalf("%s %s: the answer breaks its contract: %v", method, path, err)
		}
	}
}

// instanceOf is a server's instance of a deployment.
func instanceOf(s contracts.Server, deployment string) contracts.Instance {
	for _, in := range s.Instances {
		if in.DeploymentID == deployment {
			return in
		}
	}
	return contracts.Instance{}
}

func (s *stack) logs(service string, since time.Time) string {
	args := []string{"logs", "--no-color", "--no-log-prefix"}
	if !since.IsZero() {
		args = append(args, "--since", since.UTC().Format(time.RFC3339Nano))
	}
	return s.compose(time.Minute, append(args, service)...)
}

// The node keeps a runner's registration for its HeartbeatTTL, 30 s by
// default, after the runner's last heartbeat, which a relay sends every 5 s.
const (
	nodeKeeps      = 30 * time.Second
	heartbeatEvery = 5 * time.Second
)

// crashRelay kills the relay, as a crash would, with no chance to
// unregister, and starts it again. It answers when it killed it, and whether
// the relay came back in time to re-attach to its registration on the node.
// A relay back within nodeKeeps of its last heartbeat must re-attach: one
// that registers afresh then fails the test. One that Docker brought back
// later finds that the node may have forgotten it, and rightly registers
// afresh: that says nothing of the relay, and is said, so the caller can
// skip what counts on the registration (lfm-eg1).
func (s *stack) crashRelay(t *testing.T) (killed time.Time, inTime bool) {
	t.Helper()
	s.must("kill", "relay")
	killed = time.Now()
	s.startKilled("relay", killed)
	var logs string
	waitFor(t, "the restarted relay to re-attach, or register afresh", 15*time.Second, func() bool {
		logs = s.logs("relay", killed)
		return hasEvent(logs, "reattached") || hasEvent(logs, "registered")
	})
	if hasEvent(logs, "reattached") {
		return killed, true
	}
	back := eventAt(logs, "registered").Sub(killed)
	if back < nodeKeeps-heartbeatEvery {
		t.Fatalf("the relay registered afresh %v after it was killed, while the node still kept its registration: it did not re-attach\n%s",
			back.Round(100*time.Millisecond), logs)
	}
	t.Logf("Docker took %v from the kill to the relay's first heartbeat, past the %v from its last that the node is sure to keep it, "+
		"heartbeats being %v apart; it registered afresh, as it should (lfm-eg1)", back.Round(100*time.Millisecond), nodeKeeps-heartbeatEvery, heartbeatEvery)
	return killed, false
}

// startKilled starts a service Compose killed, and waits until it has
// started. Docker can take a start that comes just after a kill and leave the
// container exited, with the start reported as done (lfm-kfz). That happened
// outside the relay too: a bare container that publishes a port and is on
// two networks, under rootless Docker, stayed exited 6 times in 40. So this
// waits for Docker to see the kill through, then starts the service until it
// logs its start, three times at most, saying each time what Docker saw.
// Our services log a JSON start event; the node logs event=started.
func (s *stack) startKilled(service string, killed time.Time) {
	s.t.Helper()
	s.startKilledUntil(service, killed, func(logs string) bool { return hasEvent(logs, "start") })
}

func (s *stack) startKilledUntil(service string, killed time.Time, started func(logs string) bool) {
	s.t.Helper()
	waitFor(s.t, "Docker to stop the killed "+service, 30*time.Second, func() bool {
		out, _ := s.run(time.Minute, "ps", "--all", "--format", "{{.State}}", service)
		return !strings.Contains(out, "running")
	})
	for attempt := 1; ; attempt++ {
		s.must("start", service)
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if started(s.logs(service, killed)) {
				return
			}
		}
		out, _ := s.run(time.Minute, "ps", "--all", "--format", "{{.Service}} {{.State}} {{.Status}}", service)
		if attempt == 3 {
			s.t.Fatalf("%s did not start again after %d starts; Docker says: %s", service, attempt, out)
		}
		s.t.Logf("%s did not start; Docker says %q; starting it again (lfm-kfz)", service, strings.TrimSpace(out))
	}
}

// must runs a Compose command and fails the test if it fails.
func (s *stack) must(args ...string) {
	s.t.Helper()
	if out, err := s.run(time.Minute, args...); err != nil {
		s.t.Fatalf("compose %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func (s *stack) compose(timeout time.Duration, args ...string) string {
	out, err := s.run(timeout, args...)
	if err != nil {
		s.t.Logf("compose %s: %v", args[0], err)
	}
	return out
}

func (s *stack) run(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// The fallback profile, so that down also removes agent-tcp, which only
	// some subtests start; up starts only the services it names.
	full := []string{"compose", "--env-file", s.envFile, "-f", s.file}
	for _, o := range s.overrides {
		full = append(full, "-f", o)
	}
	full = append(append(full, "-p", s.project, "--profile", "fallback"), args...)
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", full...)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func hasEvent(logs, event string) bool { return hasRecord(logs, event, "") }

// eventAt is when a service's log first says event, by the time its line
// gives; zero if it does not say it.
func eventAt(logs, event string) time.Time {
	for _, line := range strings.Split(logs, "\n") {
		var r struct {
			Time  time.Time `json:"time"`
			Event string    `json:"event"`
		}
		if json.Unmarshal([]byte(line), &r) == nil && r.Event == event {
			return r.Time
		}
	}
	return time.Time{}
}

// metadataOf is the metadata of the discovery entry whose url holds path:
// nil when no entry does, empty when the entry has none.
func metadataOf(listed any, path string) *string {
	switch v := listed.(type) {
	case []any:
		for _, item := range v {
			if found := metadataOf(item, path); found != nil {
				return found
			}
		}
	case map[string]any:
		if url, _ := v["url"].(string); strings.Contains(url, path) {
			metadata, _ := v["metadata"].(string)
			return &metadata
		}
		for _, item := range v {
			if found := metadataOf(item, path); found != nil {
				return found
			}
		}
	}
	return nil
}

// hasField reports a JSON log record with this event and key set to value.
func hasField(logs, event, key, value string) bool {
	for _, line := range strings.Split(logs, "\n") {
		var r map[string]any
		if json.Unmarshal([]byte(line), &r) == nil && r["event"] == event && r[key] == value {
			return true
		}
	}
	return false
}

// fieldOf is key's value in the last JSON log record with this event and
// with match set to value; empty when there is none.
func fieldOf(logs, event, match, value, key string) string {
	found := ""
	for _, line := range strings.Split(logs, "\n") {
		var r map[string]any
		if json.Unmarshal([]byte(line), &r) == nil && r["event"] == event && r[match] == value {
			found, _ = r[key].(string)
		}
	}
	return found
}

// hasRecord reports a JSON log record with this event, and this session when
// session is not empty.
func hasRecord(logs, event, session string) bool {
	for _, line := range strings.Split(logs, "\n") {
		var r map[string]any
		if json.Unmarshal([]byte(line), &r) == nil && r["event"] == event && (session == "" || r["session_id"] == session) {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, what string, limit time.Duration, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("gave up after %v waiting for %s", limit, what)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// throughout fails the test once broken says why what no longer holds,
// checking it until limit: for what must stay so for a while, where waitFor
// waits for what comes. broken answers "" while it holds.
func throughout(t *testing.T, what string, limit time.Duration, broken func() string) {
	t.Helper()
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(time.Second) {
		if why := broken(); why != "" {
			t.Fatalf("%s stopped holding: %s", what, why)
		}
	}
}

func get(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: %d", url, resp.StatusCode)
	}
	return string(body), err
}

// selfSigned writes a self-signed certificate for name and its key into dir,
// as tools/devenv does for the local stack. The key is readable, since
// Compose mounts it with its own mode; the directory keeps it private.
func selfSigned(t *testing.T, dir, name string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, _ := x509.MarshalECPrivateKey(key)
	for file, block := range map[string]*pem.Block{
		name + "-tls.crt": {Type: "CERTIFICATE", Bytes: der},
		name + "-tls.key": {Type: "EC PRIVATE KEY", Bytes: keyDER},
	} {
		if err := os.WriteFile(filepath.Join(dir, file), pem.EncodeToMemory(block), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Tests choose their ports from testPorts up to kernelPortsFrom: above the
// dev stacks' (tools/devenv, from 20000 for 4,000), and below the range the
// kernel hands out itself, from 32768 unless set otherwise.
const (
	testPorts       = 24000
	kernelPortsFrom = 32768
)

// freePort answers a port nothing on this host holds, for TCP or UDP, for a
// container to publish or a process to listen on. Not one of the kernel's
// own: it gives those to Docker publishing a port it chooses, and to every
// client's socket, and one could take it before what it is for binds it
// (lfm-519).
func freePort(t *testing.T) int {
	t.Helper()
	for range 100 {
		port := testPorts + mathrand.IntN(kernelPortsFrom-testPorts)
		tcp, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err != nil {
			continue
		}
		udp, err := net.ListenPacket("udp", fmt.Sprintf(":%d", port))
		_ = tcp.Close()
		if err != nil {
			continue
		}
		_ = udp.Close()
		return port
	}
	t.Fatalf("no free port from %d to %d", testPorts, kernelPortsFrom)
	return 0
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
