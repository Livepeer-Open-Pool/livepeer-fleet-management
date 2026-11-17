package service_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	nodetypes "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// restarted is a relay started on the state another left: gpu-1 connected
// again, serving the metered catalog.
func restarted() (*service.Sessions, *service.Meter) {
	f := service.NewFleet(nil, nil)
	f.Update(meteredCatalog("0.60"))
	f.Connect("gpu-1", link("tunnel"))
	sessions := service.NewSessions(f, "relay-1", quiet())
	meter := &service.Meter{Fleet: f, RelayID: "relay-1"}
	sessions.Meter = meter
	return sessions, meter
}

// A relay that stops forgets which server held each session, while the node
// goes on holding them. Starting again, it books each up to its last
// checkpoint and ends it on the node, as it ends a session whose server left.
// Until the node has ended it, a request for it is refused: bound afresh, it
// would be metered again under the record id already booked, and fleet
// control keeps one record of an id.
func TestASessionARelayHeldWhenItStoppedIsEndedAndNeverMeteredAgain(t *testing.T) {
	before, meter := restarted()
	before.Observe(nodetypes.SessionEvent{Kind: nodetypes.Reserved, AppID: "relay-1-live", Session: "s1", Token: "tok", At: t10})
	k := &kept{c: meter.Checkpoint(t10.Add(10 * time.Minute)), found: true}

	sessions, after := restarted()
	box := &outbox{}
	booked, lost, err := service.BookCheckpoint(after, k, box)
	if err != nil || booked != 1 {
		t.Fatalf("booked %d, %v", booked, err)
	}
	var stopped []string
	service.EndLost(sessions, lost, func(deployment, session, token string) {
		stopped = append(stopped, deployment+" "+session+" "+token)
	})
	if want := []string{"live s1 tok"}; !reflect.DeepEqual(stopped, want) {
		t.Errorf("stopped on the node %v, want %v", stopped, want)
	}

	// The stop is on its way; the customer's next request gets here first.
	if _, _, err := sessions.Bind("live", "s1", "tok"); !errors.Is(err, service.ErrEnded) {
		t.Errorf("a request for the session the relay ended: %v, want ErrEnded", err)
	}
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-live", Session: "s1", At: t10.Add(30 * time.Minute)})
	records := append(append([]types.UsageRecord{}, box.records...), after.Take(t10.Add(2*time.Hour))...)
	if len(records) != 1 || records[0].RecordID != "relay-1:s1" || records[0].DurationMs != 10*60*1000 {
		t.Fatalf("the session is booked once, up to the checkpoint: %+v", records)
	}
}

// A single-shot session was one request, which ended with the relay: the
// node releases it itself, and there is nothing to stop.
func TestOnlyPersistentSessionsAreStoppedOnTheNode(t *testing.T) {
	sessions, _ := restarted()
	d := func(id, mode string) types.Deployment { return types.Deployment{ID: id, Mode: mode} }
	var stopped []string
	service.EndLost(sessions, []types.OpenSession{
		{Session: "s1", Token: "tok-1", Deployment: d("live", types.Persistent)},
		{Session: "r1", Token: "tok-2", Deployment: d("echo", types.SingleShot)},
	}, func(deployment, session, token string) { stopped = append(stopped, deployment+" "+session+" "+token) })
	if want := []string{"live s1 tok-1"}; !reflect.DeepEqual(stopped, want) {
		t.Fatalf("stopped on the node %v, want %v", stopped, want)
	}
	for _, session := range []string{"s1", "r1"} {
		if _, _, err := sessions.Bind("live", session, ""); !errors.Is(err, service.ErrEnded) {
			t.Errorf("a request for %s: %v, want ErrEnded", session, err)
		}
	}
}

// The relay refuses a lost session only while the node may still send
// requests for it: until the node releases it, or a heartbeat's answer, sent
// after the relay started refusing it, no longer lists it.
func TestALostSessionIsForgottenOnceTheNodeHasLetItGo(t *testing.T) {
	refused := func(sessions *service.Sessions, session string) bool {
		_, _, err := sessions.Bind("live", session, "")
		return errors.Is(err, service.ErrEnded)
	}
	sessions, _ := restarted()
	now := t10
	sessions.Now = func() time.Time { return now }
	sessions.Lose("live", "s1")
	sessions.Lose("live", "s2")

	// A heartbeat sent before the relay lost them says nothing of them.
	sessions.Reconcile(map[string][]string{"relay-1-live": {}}, now.Add(-time.Second))
	now = now.Add(5 * time.Second)
	// The node still holds both.
	sessions.Reconcile(map[string][]string{"relay-1-live": {"s1", "s2"}}, now)
	if !refused(sessions, "s1") || !refused(sessions, "s2") {
		t.Fatal("a session the node still holds stays refused")
	}
	// It releases s1, and the next answer no longer lists s2.
	sessions.Observe(nodetypes.SessionEvent{Kind: nodetypes.Released, AppID: "relay-1-live", Session: "s1", At: now})
	now = now.Add(5 * time.Second)
	sessions.Reconcile(map[string][]string{"relay-1-live": {}}, now)
	if refused(sessions, "s1") || refused(sessions, "s2") {
		t.Fatal("a session the node has let go is forgotten")
	}
}
