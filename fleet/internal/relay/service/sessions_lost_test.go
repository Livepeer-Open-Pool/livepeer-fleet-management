package service_test

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
)

// The node publishes session events as trickle segments, and a reader that
// falls behind skips some, so a relay can miss a reserved or a released.

// lossy is a relay's sessions on gpu-1, which takes 2 sessions of deployment
// gpu, metered, with a clock the test moves.
func lossy() (*service.Fleet, *service.Sessions, *service.Meter, *time.Time) {
	_, f := served()
	f.Connect("gpu-1", link("tunnel"))
	sessions := service.NewSessions(f, "relay-1", quiet())
	meter := &service.Meter{Fleet: f, RelayID: "relay-1"}
	sessions.Meter = meter
	now := time.Date(2026, 11, 8, 1, 0, 0, 0, time.UTC)
	sessions.Now = func() time.Time { return now }
	return f, sessions, meter, &now
}

func TestASessionWhoseReleaseWasLostEndsWhenTheNodeNoLongerListsIt(t *testing.T) {
	f, sessions, meter, now := lossy()
	at := *now
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s1", At: at})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s2", At: at})
	// s1's released is lost; the next heartbeat's answer lists only s2.
	*now = now.Add(time.Second)
	sent := *now
	*now = now.Add(100 * time.Millisecond)
	if ended := sessions.Reconcile(map[string][]string{"relay-1-gpu": {"s2"}}, sent); ended != 1 {
		t.Fatalf("ended %d sessions, want s1", ended)
	}
	if _, _, err := f.Bind("gpu", "s3", "tok"); err != nil {
		t.Fatalf("s1's place should be free: %v", err)
	}
	if server, ok := f.ServerOf("s2"); !ok || server != "gpu-1" {
		t.Fatal("s2, which the node still lists, stays bound")
	}
	records := meter.Take(now.Add(time.Hour))
	if len(records) != 1 || records[0].Requests != 1 || records[0].DeploymentID != "gpu" {
		t.Fatalf("s1's request is booked once: %+v", records)
	}
}

func TestReconcilingKeepsSessionsTheNodeMayNotHaveListedYet(t *testing.T) {
	_, sessions, _, now := lossy()
	sent := *now
	*now = now.Add(time.Millisecond) // reserved after the heartbeat went out
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s1", At: *now})
	if ended := sessions.Reconcile(map[string][]string{"relay-1-gpu": {}}, sent); ended != 0 || sessions.Open() != 1 {
		t.Fatalf("ended %d, open %d: a session seen after the heartbeat was sent is kept", ended, sessions.Open())
	}
	*now = now.Add(time.Second)
	if ended := sessions.Reconcile(map[string][]string{}, *now); ended != 0 || sessions.Open() != 1 {
		t.Fatalf("ended %d, open %d: an app the answer leaves out is not touched", ended, sessions.Open())
	}
}

func TestARequestBeforeItsReservationIsMeteredThoughTheReservationIsLost(t *testing.T) {
	_, sessions, meter, now := lossy()
	server, _, err := sessions.Bind("gpu", "s1", "tok") // the request comes first
	if err != nil || server != "gpu-1" {
		t.Fatalf("got %s, %v", server, err)
	}
	// Its reserved is lost; its released comes.
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-gpu", Session: "s1", At: now.Add(time.Second)})
	records := meter.Take(now.Add(time.Hour))
	if len(records) != 1 || records[0].Requests != 1 || records[0].ServerID != "gpu-1" {
		t.Fatalf("the request is booked: %+v", records)
	}
	if sessions.Open() != 0 {
		t.Fatalf("open %d", sessions.Open())
	}
}

// A reader that lags can deliver a session's events after the heartbeat that
// ended it: they change nothing.
func TestALateReservationOfAnEndedSessionIsIgnored(t *testing.T) {
	f, sessions, meter, now := lossy()
	if _, _, err := sessions.Bind("gpu", "s1", "tok"); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Second)
	sessions.Reconcile(map[string][]string{"relay-1-gpu": {}}, *now)
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s1", At: *now})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-gpu", Session: "s1", At: *now})
	if _, _, err := f.Bind("gpu", "s2", "tok"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Bind("gpu", "s3", "tok"); err != nil {
		t.Fatalf("s1 must not hold a place again: %v", err)
	}
	if _, _, err := f.Bind("gpu", "s4", "tok"); !errors.Is(err, service.ErrFull) {
		t.Fatalf("gpu-1 takes two: %v", err)
	}
	if records := meter.Take(now.Add(time.Hour)); len(records) != 1 || records[0].Requests != 1 {
		t.Fatalf("s1 is booked once: %+v", records)
	}
}

// Each heartbeat's answer lists the node's live sessions per app; the
// registrar ends the sessions the node no longer lists.
func TestEachHeartbeatEndsTheSessionsTheNodeNoLongerLists(t *testing.T) {
	cfg, f := served()
	f.Connect("gpu-1", link("tunnel"))
	sessions := service.NewSessions(f, cfg.RelayID, quiet())
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s1", At: time.Now()})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s2", At: time.Now()})
	resp := registered("sec", "")
	resp.Apps = []nodetypes.AppStatus{{ID: "relay-1-gpu", Status: "ready", SessionIDs: []string{"s2"}}}
	r := service.NewRegistrar(cfg, newFakeNode(answer{resp: resp}), f, sessions, &memory{}, quiet())
	beat(t, r)
	if sessions.Open() != 1 {
		t.Fatalf("want s2 alone open, got %d", sessions.Open())
	}
	if _, ok := f.ServerOf("s1"); ok {
		t.Fatal("s1, which the node no longer lists, is still bound")
	}
}

// A single-shot session is one request: it ends when the relay has answered
// it, without waiting for the node's released, which may never come.
func TestASingleShotSessionEndsWhenItsRequestIsAnswered(t *testing.T) {
	f, sessions, meter, now := lossy()
	for _, id := range []string{"s1", "s2"} {
		if _, _, err := sessions.Bind("gpu", id, "tok"); err != nil {
			t.Fatal(err)
		}
		sessions.Answered("gpu", id)
	}
	if sessions.Open() != 0 {
		t.Fatalf("open %d", sessions.Open())
	}
	if _, _, err := f.Bind("gpu", "s3", "tok"); err != nil {
		t.Fatalf("gpu-1's places are free: %v", err)
	}
	// The node's released for s1 comes after all, and changes nothing.
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-gpu", Session: "s1", At: *now})
	if records := meter.Take(now.Add(time.Hour)); len(records) != 1 || records[0].Requests != 2 {
		t.Fatalf("two requests, booked once each: %+v", records)
	}
}

func TestEachSessionIsLoggedReservedOnceWhicheverWayItOpens(t *testing.T) {
	var out bytes.Buffer
	_, f := served()
	f.Connect("gpu-1", link("tunnel"))
	sessions := service.NewSessions(f, "relay-1", slog.New(slog.NewJSONHandler(&out, nil)))
	if _, _, err := sessions.Bind("gpu", "s1", "tok"); err != nil { // the request first
		t.Fatal(err)
	}
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s1", At: time.Now()})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-gpu", Session: "s2", At: time.Now()})
	if _, _, err := sessions.Bind("gpu", "s2", "tok"); err != nil { // the reservation first
		t.Fatal(err)
	}
	reserved := map[any]int{}
	for _, r := range logRecords(t, &out) {
		if r["event"] == "session_reserved" {
			reserved[r["session_id"]]++
		}
	}
	if reserved["s1"] != 1 || reserved["s2"] != 1 {
		t.Fatalf("want each session logged reserved once: %v\n%s", reserved, out.String())
	}
}
