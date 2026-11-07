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

// SessionEvents returns what tells an app of its sessions' events: for a
// deployment with an events_path, each event the node sends about one of its
// sessions is POSTed, as JSON, to that path on the session's server, over the
// server's tunnel, with the session's headers. Apps live behind the relay, so
// they cannot follow the node's o2r channel themselves. A session's events are
// delivered one after another, in the order the node sent them, so an app never
// hears that a session was released before it hears it was reserved; sessions
// do not wait on each other. Each delivery is tried once; a failure is logged.
func SessionEvents(fleet *service.Fleet, log *slog.Logger) func(deployment, server string, e nodetypes.SessionEvent) {
	client := &http.Client{Timeout: eventTimeout, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			link, ok := fleet.Link(host)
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
		path := d.EventsPath
		body, _ := json.Marshal(sessionEvent{Event: e.Kind, AppID: e.AppID, Session: e.Session, Timestamp: e.At.UTC().Format(time.RFC3339Nano)})
		queues.add(e.Session, func() {
			req, err := http.NewRequest(http.MethodPost, "http://"+server+"/d/"+deployment+path, bytes.NewReader(body))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Livepeer-Session-Id", e.Session)
			if e.Token != "" {
				req.Header.Set("Livepeer-Session-Token", e.Token)
			}
			resp, err := client.Do(req)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode < 300 {
					return
				}
				log.Warn("an app refused a session event", "event", "session_event_failed", "deployment_id", deployment,
					"server_id", server, "session_id", e.Session, "status", resp.StatusCode)
				return
			}
			log.Warn("could not tell an app of a session event", "event", "session_event_failed", "deployment_id", deployment,
				"server_id", server, "session_id", e.Session, "error", err)
		})
	}
}

// sessionQueues runs each session's deliveries one at a time, in the order
// they were added, on a goroutine of the session's own that ends when its
// queue is empty.
type sessionQueues struct {
	mu      sync.Mutex
	pending map[string][]func() // by session; present while its goroutine runs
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
