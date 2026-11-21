package service

import "time"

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

// drainLimit is how long a hold waits for sessions to finish: longDrain
// when a persistent deployment's are among them.
func drainLimit(persistent bool) time.Duration {
	if persistent {
		return longDrain
	}
	return slowDrain
}
