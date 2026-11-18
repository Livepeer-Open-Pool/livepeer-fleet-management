package runtime

import (
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/metrics"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
)

// Metrics gives reg the relay's metrics, each read from what the relay
// already keeps when it is scraped: the servers connected to it, what it
// offers the node and what it metered, by deployment, the catalog it serves,
// and the usage it has not delivered yet. waiting counts the records in its
// outbox. No label is a server or a session.
func Metrics(reg *metrics.Registry, fleet *service.Fleet, meter *service.Meter, waiting func() (int, error), now func() time.Time) {
	reg.Gauge("fleet_relay_servers_connected", "Servers whose tunnels this relay holds.", nil, func(emit metrics.Emit) {
		emit(float64(len(fleet.Statuses())))
	})
	reg.Gauge("fleet_relay_catalog_revision", "The revision of fleet control's state this relay serves; -1 before its first.", nil,
		func(emit metrics.Emit) { emit(float64(fleet.Revision())) })
	reg.Gauge("fleet_relay_capacity", "Sessions the relay tells the node a deployment takes: its instances in rotation on connected servers.",
		[]string{"deployment"}, func(emit metrics.Emit) {
			for _, d := range fleet.Deployments() {
				emit(float64(fleet.Capacity(d.ID)), d.ID)
			}
		})
	// What was metered, for every deployment the relay serves, so that one
	// with nothing yet reads 0 and not nothing.
	metered := func(value func(service.Metered) float64) func(metrics.Emit) {
		return func(emit metrics.Emit) {
			totals := meter.Totals(now())
			for _, d := range fleet.Deployments() {
				emit(value(totals[d.ID]), d.ID)
			}
		}
	}
	reg.Gauge("fleet_relay_sessions_open", "Sessions open now.", []string{"deployment"},
		metered(func(m service.Metered) float64 { return float64(m.Open) }))
	reg.Total("fleet_relay_sessions_total", "Sessions opened since the relay started.", []string{"deployment"},
		metered(func(m service.Metered) float64 { return float64(m.Sessions) }))
	reg.Total("fleet_relay_metered_seconds_total", "Seconds of sessions metered since the relay started, open sessions' so far included.",
		[]string{"deployment"}, metered(func(m service.Metered) float64 { return m.Seconds }))
	reg.Total("fleet_relay_metered_requests_total", "Single-shot requests metered since the relay started.", []string{"deployment"},
		metered(func(m service.Metered) float64 { return float64(m.Requests) }))
	reg.Gauge("fleet_relay_usage_waiting_records", "Usage records kept and not yet delivered to fleet control.", nil,
		func(emit metrics.Emit) {
			if n, err := waiting(); err == nil {
				emit(float64(n))
			}
		})
}
