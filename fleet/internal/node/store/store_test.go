package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

func TestHeartbeatSendsTheCredentialAndTheApps(t *testing.T) {
	var gotAuth, gotBody string
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/runners/heartbeat" {
			t.Errorf("want POST /runners/heartbeat, got %s %s", r.Method, r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		_, _ = io.WriteString(w, `{"runner_id":"relay-1","heartbeat_interval":"5s","heartbeat_ttl":"30s","heartbeat_secret":"sec","apps":[{"id":"relay-1-echo","status":"ready","session_ids":[]}],"o2r":{"name":"o2r","channel_name":"c1","url":"http://node/ai/trickle/c1"}}`)
	}))
	defer node.Close()

	resp, err := client(t, node.URL).Heartbeat(context.Background(), "bootstrap", types.HeartbeatRequest{
		RunnerID: "relay-1", Version: "fleet-relay/dev",
		Apps: []types.App{{ID: "relay-1-echo", App: "chat", RunnerURL: "http://relay:7000/d/echo", Mode: "single-shot", Capacity: 2,
			PriceInfo: types.PriceInfo{Price: json.Number("0.002"), Currency: "usd", Unit: "fixed"}, Status: "ready", SessionIDs: []string{}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "bootstrap" {
		t.Errorf("the credential goes in Authorization as it is, got %q", gotAuth)
	}
	for _, want := range []string{`"runner_id":"relay-1"`, `"runner_url":"http://relay:7000/d/echo"`, `"price":0.002`, `"unit":"fixed"`} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("heartbeat body lacks %s:\n%s", want, gotBody)
		}
	}
	if resp.HeartbeatSecret != "sec" || resp.O2R == nil || resp.O2R.URL != "http://node/ai/trickle/c1" {
		t.Errorf("response not parsed: %+v", resp)
	}
}

func TestARefusalCarriesTheNodesReasonAndStatus(t *testing.T) {
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"invalid runner credential"}`)
	}))
	defer node.Close()
	_, err := client(t, node.URL).Heartbeat(context.Background(), "stale", types.HeartbeatRequest{RunnerID: "relay-1"})
	var refusal *types.Refusal
	if !errors.As(err, &refusal) || refusal.Status != http.StatusUnauthorized || refusal.Message != "invalid runner credential" {
		t.Fatalf("want a 401 refusal with the node's message, got %v", err)
	}
}

func TestUnregister(t *testing.T) {
	var got string
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer node.Close()
	if err := client(t, node.URL).Unregister(context.Background(), "relay-1", "sec"); err != nil {
		t.Fatal(err)
	}
	if got != "POST /runners/relay-1/unregister sec" {
		t.Fatalf("got %q", got)
	}
}

// trickle serves a channel as the pinned node does. It answers with the
// segments it holds; for one it no longer holds, with 470 and, as
// Lp-Trickle-Latest, the number of the segment yet to be written; and it
// waits on a segment not yet published.
type trickle struct {
	next     string            // /next's answer
	segments map[string]string // the segments the channel holds
	latest   int               // the segment yet to be written; 0 when the channel has dropped none
	asked    *atomic.Int32     // counts requests, when set
}

func (tr trickle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if tr.asked != nil {
		tr.asked.Add(1)
	}
	seq := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	n, err := strconv.Atoi(seq)
	switch {
	case seq == "next":
		_, _ = io.WriteString(w, tr.next)
	case tr.segments[seq] != "":
		_, _ = io.WriteString(w, tr.segments[seq])
	case err == nil && n < tr.latest:
		w.Header().Set("Lp-Trickle-Latest", strconv.Itoa(tr.latest))
		w.WriteHeader(470)
	default:
		<-r.Context().Done() // a segment not yet published: wait
	}
}

func TestSubscribeDeliversEventsInOrderAndSkipsKeepalives(t *testing.T) {
	node := httptest.NewServer(trickle{next: "3", segments: map[string]string{
		"3": `{"keep":"alive"}`,
		"4": `{"event":"reserved","app_id":"a","session":"s1","session_token":"t","timestamp":"2026-11-06T20:00:00Z"}`,
		"5": `{"event":"released","app_id":"a","session":"s1","timestamp":"2026-11-06T20:00:02Z"}`,
	}})
	defer node.Close()
	events := subscribe(t, node.URL+"/ai/trickle/c1", 2)
	if len(events) != 2 || events[0].Kind != types.Reserved || events[1].Kind != types.Released {
		t.Fatalf("want reserved then released, got %+v", events)
	}
}

// The pinned node's channel holds its four newest published segments, and
// says on a 470 which segment is yet to be written, not which is newest. A
// relay that fell behind reads what the node still holds: resuming at the
// segment yet to be written would lose those too, the newest event among them.
func TestSubscribeReadsWhatTheNodeStillHoldsAfterFallingBehind(t *testing.T) {
	held := map[string]string{
		"201": `{"event":"released","app_id":"a","session":"s1","timestamp":"2026-11-06T20:00:01Z"}`,
		"202": `{"keep":"alive"}`,
		"203": `{"event":"reserved","app_id":"a","session":"s2","timestamp":"2026-11-06T20:00:02Z"}`,
		"204": `{"event":"reserved","app_id":"a","session":"s3","timestamp":"2026-11-06T20:00:03Z"}`,
	}
	for _, c := range []struct {
		name, next string
		segments   map[string]string
		want       string
		atMost     int32 // requests
	}{
		{"one segment behind", "200", held, "s1 released, s2 reserved, s3 reserved", 7},
		{"far behind", "3", held, "s1 released, s2 reserved, s3 reserved", 7},
		{"the node holds fewer than it did", "200", map[string]string{"203": held["203"], "204": held["204"]}, "s2 reserved, s3 reserved", 7},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked atomic.Int32
			node := httptest.NewServer(trickle{next: c.next, latest: 205, segments: c.segments, asked: &asked})
			defer node.Close()
			var got []string
			for _, e := range subscribe(t, node.URL+"/ai/trickle/c1", strings.Count(c.want, ",")+1) {
				got = append(got, e.Session+" "+e.Kind)
			}
			if strings.Join(got, ", ") != c.want {
				t.Fatalf("want %s, got %s", c.want, strings.Join(got, ", "))
			}
			if n := asked.Load(); n > c.atMost {
				t.Fatalf("the subscriber asked the node %d times; want it to go straight to what the node holds", n)
			}
		})
	}
}

func TestSubscribeEndsWhenTheChannelIsGone(t *testing.T) {
	node := httptest.NewServer(http.NotFoundHandler())
	defer node.Close()
	err := client(t, node.URL).Subscribe(context.Background(), node.URL+"/ai/trickle/gone", func(types.SessionEvent) {})
	if !errors.Is(err, store.ErrChannelGone) {
		t.Fatalf("want ErrChannelGone, got %v", err)
	}
}

func subscribe(t *testing.T, url string, want int) []types.SessionEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var mu sync.Mutex
	var events []types.SessionEvent
	err := client(t, url).Subscribe(ctx, url, func(e types.SessionEvent) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
		if len(events) == want {
			cancel()
		}
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("subscribe: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	return events
}

func client(t *testing.T, baseURL string) *store.Client {
	t.Helper()
	c, err := store.New(baseURL, &http.Client{})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestStopSessionSendsTheSessionsToken(t *testing.T) {
	var got string
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path + " " + r.Header.Get("Livepeer-Session-Token")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer node.Close()
	if err := client(t, node.URL).StopSession(context.Background(), "relay-1-live", "session_1", "tok"); err != nil {
		t.Fatal(err)
	}
	if got != "POST /runner/relay-1-live/session/session_1/stop tok" {
		t.Fatalf("got %q", got)
	}
}

// A relay calls the node often and many at once, stopping sessions it cannot
// serve among other things: the client reuses its connections, so a burst
// leaves no trail of closed ones holding the relay's ports.
func TestTheNodeClientReusesItsConnections(t *testing.T) {
	var opened sync.Map
	var count int
	var mu sync.Mutex
	node := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Millisecond)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	node.Config.ConnState = func(c net.Conn, s http.ConnState) {
		if s == http.StateNew {
			if _, seen := opened.LoadOrStore(c, true); !seen {
				mu.Lock()
				count++
				mu.Unlock()
			}
		}
	}
	node.Start()
	defer node.Close()
	c, err := store.New(node.URL, store.HTTPClient(nil))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 20 {
				if err := c.StopSession(context.Background(), "relay-1-echo", "s", "tok"); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	// A call can dial just before another's connection goes back to the
	// pool, so a few more than 16 may open; without reuse, about half do.
	if count > 32 {
		t.Fatalf("320 calls, 16 at a time, opened %d connections; want at most 32", count)
	}
}
