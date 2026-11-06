package types_test

import (
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/types"
)

func TestParsesAReservedEvent(t *testing.T) {
	event, ok, err := types.ParseSessionEvent([]byte(`{"event":"reserved","app_id":"relay-1-echo","session":"s-1","session_token":"tok","timestamp":"2026-11-06T20:00:00.123Z"}`))
	if err != nil || !ok {
		t.Fatalf("want an event, got ok=%v err=%v", ok, err)
	}
	want := types.SessionEvent{
		Kind: types.Reserved, AppID: "relay-1-echo", Session: "s-1", Token: "tok",
		At: time.Date(2026, 11, 6, 20, 0, 0, 123_000_000, time.UTC),
	}
	if event != want {
		t.Fatalf("want %+v, got %+v", want, event)
	}
}

func TestParsesAReleasedEventWithoutAToken(t *testing.T) {
	event, ok, err := types.ParseSessionEvent([]byte(`{"event":"released","app_id":"a","session":"s-1","timestamp":"2026-11-06T20:00:01Z"}`))
	if err != nil || !ok || event.Kind != types.Released || event.Token != "" {
		t.Fatalf("want a released event without token, got %+v ok=%v err=%v", event, ok, err)
	}
}

// The node publishes {"keep":"alive"} on the channel to keep it open.
func TestKeepaliveIsNoEvent(t *testing.T) {
	_, ok, err := types.ParseSessionEvent([]byte(`{"keep":"alive"}`))
	if ok || err != nil {
		t.Fatalf("a keepalive is neither an event nor an error, got ok=%v err=%v", ok, err)
	}
}

func TestMalformedEventsAreErrors(t *testing.T) {
	for _, input := range []string{
		`not json`,
		`{"event":"reserved","session":"s-1","timestamp":"2026-11-06T20:00:00Z"}`,   // no app
		`{"event":"reserved","app_id":"a","timestamp":"2026-11-06T20:00:00Z"}`,      // no session
		`{"event":"reserved","app_id":"a","session":"s-1","timestamp":"yesterday"}`, // bad time
	} {
		if _, _, err := types.ParseSessionEvent([]byte(input)); err == nil {
			t.Errorf("want an error for %s", input)
		}
	}
}
