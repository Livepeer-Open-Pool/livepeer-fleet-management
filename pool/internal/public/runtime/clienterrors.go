package runtime

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
)

const (
	// reportLimit bounds an error report's body: its contract's fields come
	// to under 2 KiB, and JSON's escapes can double them.
	reportLimit = 8 << 10
	// reportsAMinute is how many reports are logged in a minute. The
	// endpoint faces the internet: a page that fails in a loop, or someone
	// writing to the log on purpose, gets no more of it than this.
	reportsAMinute = 30
)

// reports counts a minute's error reports.
type reports struct {
	mu     sync.Mutex
	since  time.Time
	taken  int
	warned bool // said, this minute, that reports are being dropped
}

// take counts one report, and says whether it is within the minute's limit,
// and whether it is the first over it.
func (r *reports) take(now time.Time) (ok, firstOver bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if now.Sub(r.since) >= time.Minute {
		r.since, r.taken, r.warned = now, 0, false
	}
	if r.taken < reportsAMinute {
		r.taken++
		return true, false
	}
	firstOver, r.warned = !r.warned, true
	return false, firstOver
}

// clientError takes an error one of the pool's sites reports about itself
// and logs it, where the operator already reads. It asks for no token: a
// page fails before sign-in as well as after, and the public site has no
// sign-in. So it trusts nothing it is sent: a report is held to its
// contract, which has no field longer than a thousand characters and keeps
// the message to one line, and only so many are logged a minute. Nothing
// reads a report back.
func (a API) clientError(counted *reports) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, reportLimit+1))
		var report contracts.ClientError
		if err == nil && len(data) > reportLimit {
			fail(w, http.StatusBadRequest, "an error report is at most 8 KiB")
			return
		}
		if err == nil {
			err = json.Unmarshal(data, &report)
		}
		if err != nil {
			fail(w, http.StatusBadRequest, "the body is not an error report")
			return
		}
		ok, firstOver := counted.take(a.Now())
		if !ok {
			if firstOver {
				a.Log.Warn("more error reports than are logged in a minute; dropping the rest", "event", "client_errors_limited",
					"limit", reportsAMinute)
			}
			fail(w, http.StatusTooManyRequests, "too many error reports this minute")
			return
		}
		a.Log.Warn("a site reported an error", "event", "client_error", "app", report.App, "page", report.Page,
			"message", report.Message, "stack", report.Stack, "client_component", report.Component, "phase", report.Phase)
		w.WriteHeader(http.StatusNoContent)
	}
}
