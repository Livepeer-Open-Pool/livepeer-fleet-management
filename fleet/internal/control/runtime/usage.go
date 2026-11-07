package runtime

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/control/types"
)

// The usage log: relays deliver to it, and the operator and the pool read it.

// recordUsage takes the usage records a relay delivers.
func (a *api) recordUsage(w http.ResponseWriter, r *http.Request) {
	var body contracts.UsageReport
	if !parse(w, r, &body) {
		return
	}
	records := make([]types.UsageRecord, 0, len(body.Records))
	for _, rec := range body.Records {
		records = append(records, fromUsage(rec))
	}
	added, err := a.c.RecordUsage(r.Context(), records)
	if a.failed(w, err, "") {
		return
	}
	if added > 0 {
		a.log.Info("usage recorded", "event", "usage_recorded", "records", added)
	}
	w.WriteHeader(http.StatusNoContent)
}

// usage serves the usage log by number, oldest first.
func (a *api) usage(w http.ResponseWriter, r *http.Request) {
	after, limit := int64(0), 500
	if raw := r.URL.Query().Get("after"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			fail(w, http.StatusBadRequest, fmt.Sprintf("after %q must be an entry's number, from 0", raw))
			return
		}
		after = n
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1000 {
			fail(w, http.StatusBadRequest, fmt.Sprintf("limit %q must be a number from 1 to 1000", raw))
			return
		}
		limit = n
	}
	entries, err := a.c.Usage(r.Context(), after, limit)
	if a.failed(w, err, "") {
		return
	}
	page := contracts.UsageFeedPage{Entries: make([]contracts.UsageFeedEntry, 0, len(entries)), NextAfter: after}
	for _, e := range entries {
		page.Entries = append(page.Entries, contracts.UsageFeedEntry{Seq: e.Seq, Record: toUsage(e.Record)})
		page.NextAfter = e.Seq
	}
	reply(w, http.StatusOK, page)
}

// Summaries reach at most this far: hourly rows for a month, daily for a year.
var summaryReach = map[string]struct {
	span time.Duration
	says string
}{
	service.Hourly: {31 * 24 * time.Hour, "at most 31 days"},
	service.Daily:  {366 * 24 * time.Hour, "at most 366 days"},
}

// usageSummary sums the usage log by server or deployment, by hour or day.
func (a *api) usageSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	group, period := q.Get("group"), q.Get("period")
	if group != service.ByServer && group != service.ByDeployment {
		fail(w, http.StatusBadRequest, fmt.Sprintf("group %q must be server or deployment", group))
		return
	}
	reach, ok := summaryReach[period]
	if !ok {
		fail(w, http.StatusBadRequest, fmt.Sprintf("period %q must be hour or day", period))
		return
	}
	var bounds [2]time.Time
	for i, name := range []string{"from", "to"} {
		t, err := time.Parse(time.RFC3339Nano, q.Get(name))
		if err != nil {
			fail(w, http.StatusBadRequest, fmt.Sprintf("%s %q must be a time, as 2026-11-07T00:00:00Z", name, q.Get(name)))
			return
		}
		bounds[i] = t
	}
	from, to := bounds[0], bounds[1]
	switch {
	case !to.After(from):
		fail(w, http.StatusBadRequest, "to must be after from")
		return
	case to.Sub(from) > reach.span:
		fail(w, http.StatusBadRequest, fmt.Sprintf("a summary by %s reaches %s", period, reach.says))
		return
	}
	rows, err := a.c.UsageSummary(r.Context(), group, period, from, to)
	if a.failed(w, err, "") {
		return
	}
	out := contracts.UsageSummary{Group: group, Period: period, From: from.UTC().Format(time.RFC3339Nano),
		To: to.UTC().Format(time.RFC3339Nano), Rows: make([]contracts.UsageSummaryRow, 0, len(rows))}
	for _, row := range rows {
		out.Rows = append(out.Rows, contracts.UsageSummaryRow{Key: row.Key, StartsAt: row.StartsAt.Format(time.RFC3339),
			ValueUSD: row.Value.String(), Sessions: row.Sessions, SessionMs: row.SessionMs, Requests: row.Requests})
	}
	reply(w, http.StatusOK, out)
}
