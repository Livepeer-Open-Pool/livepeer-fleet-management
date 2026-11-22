package service

import (
	"fmt"
	"time"
)

// How long a server or an instance held out of rotation may take to finish
// its sessions before it is put back, by the mode of what it runs. A
// single-shot deployment's sessions are requests, over in seconds; a
// persistent one's may be live streams of hours, and livepeer/node itself
// ends an app's sessions twelve hours after it stops listing it, by default
// (docs/references/livepeer-node/orchestrator.md). A hold that has not
// emptied after slowDrain is said once, so that a relay that goes on
// counting a session that ended is seen long before the twelve hours.
const (
	slowDrain = 15 * time.Minute
	longDrain = 12 * time.Hour
)

// notEmpty says why a hold, held ago and raising the revision holdRevision,
// was not found empty: its relay has not reported it since, or still
// reports sessions on it.
func notEmpty(held time.Duration, holdRevision, statusRevision int64, sessions int) string {
	held = held.Round(time.Minute)
	if statusRevision < holdRevision {
		return fmt.Sprintf("held %s ago, at revision %d, and its relay has reported it only at revision %d since", held, holdRevision, statusRevision)
	}
	return fmt.Sprintf("held %s ago, and its relay still reports %d sessions on it", held, sessions)
}

// drainLimit is how long a hold waits for sessions to finish: longDrain
// when a persistent deployment's are among them.
func drainLimit(persistent bool) time.Duration {
	if persistent {
		return longDrain
	}
	return slowDrain
}
