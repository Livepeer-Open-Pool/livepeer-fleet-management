package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
)

// eventTimeout bounds one delivery of a session event to an app.
const eventTimeout = 5 * time.Second

// sessionEvent is what an app receives at its events_path.
type sessionEvent struct {
	Event     string `json:"event"`
	AppID     string `json:"app_id"`
	Session   string `json:"session"`
	Timestamp string `json:"timestamp"`
}

// EventRetry is how the relay sends again a session event its app did not
// take. The zero value is DefaultEventRetry.
type EventRetry struct {
	// First is the wait before an event is sent a second time; each wait
	// after it is twice the last, up to Max.
	First, Max time.Duration
	// For is how long the relay goes on sending one event.
	For time.Duration
	// Waiting is how many events may wait to be sent again at once. Sessions
	// come and go while an app is down, each leaving events behind; past
	// this many, an event is tried once.
	Waiting int
}

// DefaultEventRetry sends an event again after a second, then at waits that
// double up to half a minute, for ten minutes: long enough for an app to
// start again, and as long as the relay remembers a session that ended.
var DefaultEventRetry = EventRetry{First: time.Second, Max: 30 * time.Second, For: 10 * time.Minute, Waiting: 10_000}

// linkKey carries, in a delivery's context, the tunnel it goes over.
type linkKey struct{}

// SessionEvents returns what tells an app of its sessions' events: for a
// deployment with an events_path, each event the node sends about one of its
// sessions is POSTed, as JSON, to that path on the session's server, over the
// server's tunnel, with the session's headers. Apps live behind the relay, so
// they cannot follow the node's o2r channel themselves. A session's events are
// delivered one after another, in the order the node sent them, so an app never
// hears that a session was released before it hears it was reserved; sessions
// do not wait on each other.
//
// An event its app did not take (a 5xx, 408 or 429, no answer in five
// seconds, or no connection) is sent again as retry says, the session's
// later events waiting behind it, so an app may hear an event twice when its
// answer was lost. The relay stops when the app refuses the event (any other
// status of 300 or more), when the tunnel the session was on is gone, since
// the session went with it, or when retry's time is up; it then logs
// session_event_undelivered. Events wait in memory: a relay that stops takes
// them with it.
func SessionEvents(fleet *service.Fleet, log *slog.Logger, retry EventRetry) func(deployment, server string, e nodetypes.SessionEvent) {
	if retry == (EventRetry{}) {
		retry = DefaultEventRetry
	}
	client := &http.Client{Timeout: eventTimeout, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			link, ok := ctx.Value(linkKey{}).(service.Link)
			if !ok {
				return nil, service.ErrNoServer
			}
			return link.Open(ctx)
		},
		DisableKeepAlives: true,
	}}
	queues := &sessionQueues{pending: map[string][]func(){}}
	return func(deployment, server string, e nodetypes.SessionEvent) {
		d, ok := fleet.Deployment(deployment)
		if !ok || d.EventsPath == "" {
			return
		}
		// The tunnel the session is on now. A server that connects again
		// has lost its sessions, so an event is never sent over a later one.
		link, _ := fleet.Link(server)
		url := "http://" + server + "/d/" + deployment + d.EventsPath
		body, _ := json.Marshal(sessionEvent{Event: e.Kind, AppID: e.AppID, Session: e.Session, Timestamp: e.At.UTC().Format(time.RFC3339Nano)})
		fields := []any{"deployment_id", deployment, "server_id", server, "session_id", e.Session, "session_event", e.Kind}
		undelivered := func(reason string, more ...any) {
			log.Warn("an app was not told of a session event", append(append([]any{"event", "session_event_undelivered", "reason", reason}, fields...), more...)...)
		}
		post := func() (int, error) {
			req, err := http.NewRequestWithContext(context.WithValue(context.Background(), linkKey{}, link),
				http.MethodPost, url, bytes.NewReader(body))
			if err != nil {
				return 0, err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Livepeer-Session-Id", e.Session)
			if e.Token != "" {
				req.Header.Set("Livepeer-Session-Token", e.Token)
			}
			resp, err := client.Do(req)
			if err != nil {
				return 0, err
			}
			resp.Body.Close()
			return resp.StatusCode, nil
		}
		queues.add(e.Session, func() {
			began, wait, waiting := time.Now(), retry.First, false
			defer func() {
				if waiting {
					queues.stopWaiting()
				}
			}()
			for attempts := 1; ; attempts++ {
				if now, ok := fleet.Link(server); !ok || now != link {
					undelivered("server_gone", "attempts", attempts-1)
					return
				}
				status, err := post()
				switch {
				case err == nil && status < 300:
					if attempts > 1 {
						log.Info("an app took a session event sent again", append([]any{"event", "session_event_delivered", "attempts", attempts}, fields...)...)
					}
					return
				case err == nil && status != http.StatusRequestTimeout && status != http.StatusTooManyRequests && status < 500:
					undelivered("refused", "status", status, "attempts", attempts)
					return
				case time.Since(began)+wait > retry.For:
					undelivered("gave_up", "status", status, "error", errText(err), "attempts", attempts)
					return
				}
				if !waiting {
					if waiting = queues.startWaiting(retry.Waiting); !waiting {
						undelivered("too_many_waiting", "status", status, "error", errText(err), "attempts", attempts)
						return
					}
					log.Warn("an app did not take a session event; sending it again", append([]any{"event", "session_event_retrying",
						"status", status, "error", errText(err)}, fields...)...)
				}
				time.Sleep(wait)
				wait = min(2*wait, retry.Max)
			}
		})
	}
}

// errText is an error's text, or nothing for none.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// sessionQueues runs each session's deliveries one at a time, in the order
// they were added, on a goroutine of the session's own that ends when its
// queue is empty.
type sessionQueues struct {
	mu      sync.Mutex
	pending map[string][]func() // by session; present while its goroutine runs
	waiting int                 // deliveries waiting to be sent again
}

// startWaiting counts one more delivery waiting to be sent again, unless
// limit already wait.
func (q *sessionQueues) startWaiting(limit int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.waiting >= limit {
		return false
	}
	q.waiting++
	return true
}

func (q *sessionQueues) stopWaiting() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.waiting--
}

func (q *sessionQueues) add(session string, deliver func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, running := q.pending[session]
	q.pending[session] = append(q.pending[session], deliver)
	if !running {
		go q.drain(session)
	}
}

func (q *sessionQueues) drain(session string) {
	for {
		q.mu.Lock()
		next := q.pending[session]
		if len(next) == 0 {
			delete(q.pending, session)
			q.mu.Unlock()
			return
		}
		q.pending[session] = next[1:]
		q.mu.Unlock()
		next[0]()
	}
}
