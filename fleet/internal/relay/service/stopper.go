package service

import (
	"context"
	"log/slog"
	"time"
)

// stopTimeout bounds one call to the node's stop callback, and stopsAtOnce
// how many the relay makes at once: a burst of dropped sessions waits its
// turn rather than opening a connection to the node for each.
const (
	stopTimeout = 10 * time.Second
	stopsAtOnce = 16
)

// Stopper returns what to call with each session the fleet drops: it releases
// the session on the node with the runner stop callback, so the customer
// stops paying for a session nothing can serve. Each call returns at once;
// the node is called on its own goroutine, stopsAtOnce at a time.
func Stopper(node Node, relayID string, log *slog.Logger) func(deployment, session, token string) {
	turns := make(chan struct{}, stopsAtOnce)
	return func(deployment, session, token string) {
		appID := relayID + "-" + deployment
		if token == "" {
			log.Warn("a dropped session cannot be stopped: its token never arrived", "event", "session_not_stopped",
				"app_id", appID, "session_id", session)
			return
		}
		go func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
			defer cancel()
			if err := node.StopSession(ctx, appID, session, token); err != nil {
				log.Warn("the node did not stop a dropped session", "event", "session_stop_failed",
					"app_id", appID, "session_id", session, "error", err)
				return
			}
			log.Info("stopped a session no server can serve", "event", "session_stopped", "app_id", appID, "session_id", session)
		}()
	}
}
