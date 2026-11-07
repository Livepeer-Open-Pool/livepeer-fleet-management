package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// outbox keeps records in memory.
type outbox struct{ records []types.UsageRecord }

func (o *outbox) Append(r []types.UsageRecord) error { o.records = append(o.records, r...); return nil }
func (o *outbox) Pending(max int) ([]types.UsageRecord, error) {
	return o.records[:min(max, len(o.records))], nil
}
func (o *outbox) Remove(ids []string) error {
	taken := map[string]bool{}
	for _, id := range ids {
		taken[id] = true
	}
	var kept []types.UsageRecord
	for _, r := range o.records {
		if !taken[r.RecordID] {
			kept = append(kept, r)
		}
	}
	o.records = kept
	return nil
}

// usageSink is fleet control's usage log, refusing while down.
type usageSink struct {
	got  []types.UsageRecord
	down bool
}

func (u *usageSink) ReportUsage(_ context.Context, r []types.UsageRecord) error {
	if u.down {
		return errors.New("fleet control is down")
	}
	u.got = append(u.got, r...)
	return nil
}

func TestASessionTheRelayServedBecomesUsageInFleetControl(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	f.Connect("gpu-1", link("a"))
	meter := &service.Meter{Fleet: f, RelayID: "relay-1"}
	sessions := service.NewSessions(f, "relay-1", quiet())
	sessions.Meter = meter
	box, sink := &outbox{}, &usageSink{down: true}
	delivery := &service.UsageDelivery{Meter: meter, Outbox: box, Reporter: sink, Log: quiet(),
		Now: func() time.Time { return t10.Add(time.Hour) }}

	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-live", Session: "s1", At: t10})
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-live", Session: "s1", At: t10.Add(30 * time.Minute)})
	delivery.Pass(context.Background())
	if len(sink.got) != 0 || len(box.records) != 1 || box.records[0].ValueUSD != "0.3" {
		t.Fatalf("fleet control is down: the record waits in the outbox: %+v", box.records)
	}
	sink.down = false
	delivery.Pass(context.Background())
	if len(sink.got) != 1 || sink.got[0].RecordID != "relay-1:s1" || len(box.records) != 0 {
		t.Fatalf("delivered, and gone from the outbox: %+v, %+v", sink.got, box.records)
	}
	delivery.Pass(context.Background())
	if len(sink.got) != 1 {
		t.Fatalf("delivered once: %+v", sink.got)
	}
}
