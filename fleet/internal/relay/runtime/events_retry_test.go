package runtime_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// quickRetry is the relay's retry of session events, at a test's pace.
var quickRetry = runtime.EventRetry{First: 5 * time.Millisecond, Max: 20 * time.Millisecond, For: 2 * time.Second, Waiting: 100}

// answeringApp connects an app to a relay's tunnels as server gpu-1, serving
// deployment live. It answers each session event with the status answer
// gives for it, counting deliveries from 1. It returns what sends events,
// each delivery the app saw as "session event status", the relay's log, and
// what takes the server's tunnel away.
func answeringApp(t *testing.T, retry runtime.EventRetry, answer func(delivery int, session, event string) int) (
	send func(session, kind string), deliveries chan string, log *syncBuffer, disconnect func()) {
	t.Helper()
	deployments := []types.Deployment{{ID: "live", Capability: "live-echo", Mode: types.Persistent, Capacity: 2, PriceUSD: "1",
		PriceUnit: types.PerHour, EventsPath: "/v1/live/events"}}
	servers := []types.Server{{ID: "gpu-1", CredentialSHA256: credentialHash, Deployments: []string{"live"}, InRotation: []string{"live"}}}
	fleet := service.NewFleet(deployments, servers)
	log = &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(log, nil))
	tn := httptest.NewServer(runtime.Tunnels{Fleet: fleet, Log: logger}.Handler())
	t.Cleanup(tn.Close)
	s, err := tunnel.Dial(context.Background(), "ws"+strings.TrimPrefix(tn.URL, "http")+"/tunnel",
		http.Header{"Authorization": {"Bearer " + credential}}, tunnel.Options{})
	if err != nil {
		t.Fatal(err)
	}
	deliveries = make(chan string, 64)
	var mu sync.Mutex
	n := 0
	app := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e map[string]string
		_ = json.NewDecoder(r.Body).Decode(&e)
		mu.Lock()
		n++
		status := answer(n, e["session"], e["event"])
		mu.Unlock()
		deliveries <- e["session"] + " " + e["event"] + " " + http.StatusText(status)
		w.WriteHeader(status)
	})}
	go func() { _ = app.Serve(s) }()
	t.Cleanup(func() { app.Close(); s.Close() })
	for deadline := time.Now().Add(3 * time.Second); fleet.Capacity("live") == 0 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	deliver := runtime.SessionEvents(fleet, logger, retry)
	at := time.Date(2026, 11, 6, 20, 0, 0, 0, time.UTC)
	send = func(session, kind string) {
		deliver("live", "gpu-1", nodetypes.SessionEvent{Kind: kind, AppID: "relay-1-live", Session: session, At: at})
	}
	disconnect = func() {
		app.Close()
		s.Close()
		for deadline := time.Now().Add(3 * time.Second); fleet.Capacity("live") != 0 && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
	}
	return send, deliveries, log, disconnect
}

// syncBuffer is a log a test reads while the relay writes it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// logged waits for the relay to log an event, and returns its line.
func logged(t *testing.T, log *syncBuffer, event string) string {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		for _, line := range strings.Split(log.String(), "\n") {
			if strings.Contains(line, `"event":"`+event+`"`) {
				return line
			}
		}
	}
	t.Fatalf("the relay never logged %s:\n%s", event, log.String())
	return ""
}

// noMoreDeliveries fails the test if the app sees another delivery within a while.
func noMoreDeliveries(t *testing.T, deliveries chan string) {
	t.Helper()
	select {
	case d := <-deliveries:
		t.Fatalf("the app was sent %q again", d)
	case <-time.After(150 * time.Millisecond):
	}
}

// An app that is restarting answers 503, or nothing: the event is sent
// again until the app takes it.
func TestAnEventAnAppCouldNotTakeIsSentAgain(t *testing.T) {
	send, deliveries, log, _ := answeringApp(t, quickRetry, func(delivery int, _, _ string) int {
		if delivery <= 2 {
			return http.StatusServiceUnavailable
		}
		return http.StatusNoContent
	})
	send("s1", nodetypes.Reserved)
	if got := handledInOrder(t, deliveries, 3); got != "s1 reserved Service Unavailable, s1 reserved Service Unavailable, s1 reserved No Content" {
		t.Fatalf("the app saw %s; want the event again until it took it", got)
	}
	noMoreDeliveries(t, deliveries)
	if line := logged(t, log, "session_event_delivered"); !strings.Contains(line, `"attempts":3`) || !strings.Contains(line, `"session_id":"s1"`) {
		t.Errorf("the relay's log of the late delivery: %s", line)
	}
	if n := strings.Count(log.String(), `"event":"session_event_retrying"`); n != 1 {
		t.Errorf("the relay warned %d times that it is sending the event again; want once an event", n)
	}
}

// A session's released event waits behind its reserved event while that is
// sent again: an app never hears of the end before the beginning.
func TestAnEventSentAgainKeepsItsPlaceBeforeTheNext(t *testing.T) {
	send, deliveries, _, _ := answeringApp(t, quickRetry, func(delivery int, _, _ string) int {
		if delivery == 1 {
			return http.StatusBadGateway
		}
		return http.StatusNoContent
	})
	send("s1", nodetypes.Reserved)
	send("s1", nodetypes.Released)
	if got := handledInOrder(t, deliveries, 3); got != "s1 reserved Bad Gateway, s1 reserved No Content, s1 released No Content" {
		t.Fatalf("the app saw %s; want reserved again, then released", got)
	}
}

// An app that refuses an event as wrong (a 4xx) would refuse it again: it
// is not sent again, and the session's next event still goes.
func TestAnEventAnAppRefusesIsNotSentAgain(t *testing.T) {
	send, deliveries, log, _ := answeringApp(t, quickRetry, func(_ int, _, event string) int {
		if event == nodetypes.Reserved {
			return http.StatusBadRequest
		}
		return http.StatusNoContent
	})
	send("s1", nodetypes.Reserved)
	send("s1", nodetypes.Released)
	if got := handledInOrder(t, deliveries, 2); got != "s1 reserved Bad Request, s1 released No Content" {
		t.Fatalf("the app saw %s; want the refused event once, then the next", got)
	}
	noMoreDeliveries(t, deliveries)
	if line := logged(t, log, "session_event_undelivered"); !strings.Contains(line, `"reason":"refused"`) || !strings.Contains(line, `"status":400`) {
		t.Errorf("the relay's log of the refused event: %s", line)
	}
}

// An app too busy to answer (429) or too slow (408) is asked again, as for a
// 5xx.
func TestAnAppThatAsksForLaterIsAskedAgain(t *testing.T) {
	send, deliveries, _, _ := answeringApp(t, quickRetry, func(delivery int, _, _ string) int {
		switch delivery {
		case 1:
			return http.StatusTooManyRequests
		case 2:
			return http.StatusRequestTimeout
		}
		return http.StatusNoContent
	})
	send("s1", nodetypes.Reserved)
	if got := handledInOrder(t, deliveries, 3); got != "s1 reserved Too Many Requests, s1 reserved Request Timeout, s1 reserved No Content" {
		t.Fatalf("the app saw %s; want the event again until it took it", got)
	}
}

// The session's server is gone, and its session with it: nothing is left to
// tell the app, so the relay stops.
func TestAnEventIsNotSentAgainOnceItsServerIsGone(t *testing.T) {
	send, deliveries, log, disconnect := answeringApp(t, runtime.EventRetry{First: 100 * time.Millisecond, Max: 100 * time.Millisecond, For: time.Minute, Waiting: 100},
		func(int, string, string) int { return http.StatusServiceUnavailable })
	send("s1", nodetypes.Reserved)
	send("s1", nodetypes.Released)
	if got := handledInOrder(t, deliveries, 1); got != "s1 reserved Service Unavailable" {
		t.Fatalf("the app saw %s", got)
	}
	disconnect()
	if line := logged(t, log, "session_event_undelivered"); !strings.Contains(line, `"reason":"server_gone"`) {
		t.Errorf("the relay's log of the event it could not deliver: %s", line)
	}
	undelivered := func() int { return strings.Count(log.String(), `"event":"session_event_undelivered"`) }
	for deadline := time.Now().Add(2 * time.Second); undelivered() < 2 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if n := undelivered(); n != 2 {
		t.Errorf("the relay gave up on %d events; want both of the session's", n)
	}
	noMoreDeliveries(t, deliveries)
}

// An app that stays down is not asked for ever.
func TestAnEventIsGivenUpAfterAWhile(t *testing.T) {
	send, deliveries, log, _ := answeringApp(t, runtime.EventRetry{First: 5 * time.Millisecond, Max: 10 * time.Millisecond, For: 60 * time.Millisecond, Waiting: 100},
		func(_ int, _, event string) int {
			if event == nodetypes.Reserved {
				return http.StatusServiceUnavailable
			}
			return http.StatusNoContent
		})
	send("s1", nodetypes.Reserved)
	send("s1", nodetypes.Released)
	line := logged(t, log, "session_event_undelivered")
	if !strings.Contains(line, `"reason":"gave_up"`) || !strings.Contains(line, `"session_event":"reserved"`) {
		t.Errorf("the relay's log of the event it gave up on: %s", line)
	}
	// The session's next event still goes, with a while of its own.
	for d := range deliveries {
		if d == "s1 released No Content" {
			return
		}
		if !strings.HasPrefix(d, "s1 reserved") {
			t.Fatalf("the app saw %q", d)
		}
	}
}

// Sessions come and go while an app is down. The relay keeps a bounded
// number waiting to be sent again; past that, an event is tried once.
func TestOnlySoManySessionsWaitToBeSentAgain(t *testing.T) {
	// A minute between tries, so that none comes while the test runs.
	send, _, log, _ := answeringApp(t, runtime.EventRetry{First: time.Minute, Max: time.Minute, For: time.Hour, Waiting: 2},
		func(int, string, string) int { return http.StatusServiceUnavailable })
	retrying := func() int { return strings.Count(log.String(), `"event":"session_event_retrying"`) }
	for n, session := range []string{"s1", "s2"} {
		send(session, nodetypes.Reserved)
		// The relay has the app's answer, and keeps the event, before the next is sent.
		for deadline := time.Now().Add(5 * time.Second); retrying() <= n; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("the relay never kept %s's event to send again:\n%s", session, log.String())
			}
		}
	}
	send("s3", nodetypes.Reserved)
	line := logged(t, log, "session_event_undelivered")
	if !strings.Contains(line, `"reason":"too_many_waiting"`) || !strings.Contains(line, `"session_id":"s3"`) {
		t.Errorf("the relay's log of the event it would not keep: %s", line)
	}
}
