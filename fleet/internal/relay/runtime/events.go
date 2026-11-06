package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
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
// they cannot follow the node's o2r channel themselves. Delivery is tried once,
// on its own goroutine; a failure is logged.
func SessionEvents(deployments []types.Deployment, fleet *service.Fleet, log *slog.Logger) func(deployment, server string, e nodetypes.SessionEvent) {
	paths := map[string]string{}
	for _, d := range deployments {
		if d.EventsPath != "" {
			paths[d.ID] = d.EventsPath
		}
	}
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
	return func(deployment, server string, e nodetypes.SessionEvent) {
		path, ok := paths[deployment]
		if !ok {
			return
		}
		body, _ := json.Marshal(sessionEvent{Event: e.Kind, AppID: e.AppID, Session: e.Session, Timestamp: e.At.UTC().Format(time.RFC3339Nano)})
		go func() {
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
		}()
	}
}
