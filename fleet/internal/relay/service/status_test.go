package service_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

type statusSink struct {
	relayID  string
	revision int64
	servers  []types.ServerStatus
	fail     bool
}

func (s *statusSink) ReportStatus(_ context.Context, relayID string, revision int64, servers []types.ServerStatus) error {
	if s.fail {
		return errors.New("fleet control is down")
	}
	s.relayID, s.revision, s.servers = relayID, revision, servers
	return nil
}

func TestARelayReportsTheServersConnectedToItAndTheirSessions(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(5, "0.002", gpu("gpu-2", "c2"), gpu("gpu-1", "c1"), gpu("gpu-3", "c3")))
	f.Connect("gpu-2", link("b"))
	f.Connect("gpu-1", link("a"))
	f.Pick = func(n int) int { return n - 1 } // the tie goes to gpu-2
	bind(t, f, "s1")
	sink := &statusSink{}
	status := service.Status{Fleet: f, Reporter: sink, RelayID: "relay-1", Log: quiet()}
	status.Report(context.Background())
	want := []types.ServerStatus{{ServerID: "gpu-1", Sessions: 0, Instances: map[string]int{}},
		{ServerID: "gpu-2", Sessions: 1, Instances: map[string]int{"echo": 1}}}
	if sink.relayID != "relay-1" || sink.revision != 5 || !reflect.DeepEqual(sink.servers, want) {
		t.Fatalf("want relay-1 at revision 5 with %+v, got %+v", want, sink)
	}
	sink.fail = true
	status.Report(context.Background()) // logged, and tried again at the next tick
}
