package runtime_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/runtime"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/people/types"
)

func TestWaitingServersAreRegisteredOnTheNextTick(t *testing.T) {
	p := serve(t)
	publishTerms(t, p)
	app := apply(t, p, newApplicant(t, p))
	p.control.set(func(c *control) { c.addsDown = true })
	var m contracts.Member
	if code := call(t, http.MethodPost, p.url+"/v1/applications/"+app.ID+"/approve", p.operator,
		`{"servers":[{"deployments":["chat"]},{"deployments":[]}]}`, &m); code != http.StatusOK || m.Servers[0].Registration != "registering" {
		t.Fatalf("%d %+v", code, m)
	}

	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() { runtime.Repeat(ctx, tick, p.apps.RegisterWaiting); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	p.control.set(func(c *control) { c.addsDown = false })
	select {
	case tick <- time.Now():
	case <-time.After(5 * time.Second):
		t.Fatal("the loop took no tick")
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		got, err := p.apps.Store.Member(ctx, m.ID)
		if err == nil && got.Servers[0].Registration == types.Registered && got.Servers[1].Registration == types.Registered {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("still %+v, %v", got.Servers, err)
		}
	}
}
