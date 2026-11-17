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

// checkpoints keeps the meter's checkpoints in memory.
type checkpoints struct{ saved []types.MeterCheckpoint }

func (c *checkpoints) Save(m types.MeterCheckpoint) error { c.saved = append(c.saved, m); return nil }

func TestEachPassKeepsWhatTheMeterHoldsBeforeTakingIt(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	meter := &service.Meter{Fleet: f, RelayID: "relay-1"}
	meter.Reserved("live", "open", "gpu-1", t10)
	meter.Reserved("live", "done", "gpu-1", t10)
	meter.Released("done", t10.Add(time.Minute))
	kept := &checkpoints{}
	delivery := &service.UsageDelivery{Meter: meter, Outbox: &outbox{}, Reporter: &usageSink{}, Checkpoints: kept, Log: quiet(),
		Now: func() time.Time { return t10.Add(2 * time.Minute) }}
	delivery.Pass(context.Background())
	if len(kept.saved) != 1 {
		t.Fatalf("kept %d checkpoints", len(kept.saved))
	}
	// Kept before it was taken, the checkpoint holds the released session too:
	// a relay that stops between the two books it from either, once.
	c := kept.saved[0]
	if !c.At.Equal(t10.Add(2*time.Minute)) || len(c.Open) != 1 || c.Open[0].Session != "open" || len(c.Done) != 1 || c.Done[0].RecordID != "relay-1:done" {
		t.Fatalf("checkpoint %+v", c)
	}
}

// kept is a kept checkpoint, as the state directory holds it.
type kept struct {
	c       types.MeterCheckpoint
	found   bool
	cleared bool
}

func (k *kept) Load() (types.MeterCheckpoint, bool, error) { return k.c, k.found, nil }
func (k *kept) Clear() error                               { k.cleared, k.found = true, false; return nil }

func TestARelayStartingBooksTheCheckpointItKeptThenForgetsIt(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	before := &service.Meter{Fleet: f, RelayID: "relay-1"}
	before.Reserved("live", "s1", "gpu-1", t10)
	k := &kept{c: before.Checkpoint(t10.Add(10 * time.Minute)), found: true}

	box := &outbox{}
	after := &service.Meter{Fleet: service.NewFleet(nil, nil), RelayID: "relay-1"}
	booked, _, err := service.BookCheckpoint(after, k, box)
	if err != nil || booked != 1 || len(box.records) != 1 || box.records[0].DurationMs != 10*60*1000 || !k.cleared {
		t.Fatalf("booked %d, %v: %+v, cleared %v", booked, err, box.records, k.cleared)
	}
	if booked, _, err := service.BookCheckpoint(after, k, box); booked != 0 || err != nil || len(box.records) != 1 {
		t.Fatalf("a checkpoint is booked once: %d, %v", booked, err)
	}
}
