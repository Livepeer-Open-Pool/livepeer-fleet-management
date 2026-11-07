package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// tunnel is a link that knows whether the fleet closed it.
type tunnel struct{ closed atomic.Bool }

func (t *tunnel) Open(context.Context) (net.Conn, error) { return nil, errors.New("not a real tunnel") }
func (t *tunnel) Close() error                           { t.closed.Store(true); return nil }

func hashOf(credential string) string {
	sum := sha256.Sum256([]byte(credential))
	return hex.EncodeToString(sum[:])
}

func catalog(revision int64, price string, servers ...types.Server) types.Catalog {
	return types.Catalog{Revision: revision,
		Deployments: []types.Deployment{{ID: "echo", Capability: "chat", Mode: types.SingleShot, Capacity: 2, PriceUSD: price, PriceUnit: types.PerRequest}},
		Servers:     servers}
}

func gpu(id, credential string) types.Server {
	return types.Server{ID: id, CredentialSHA256: hashOf(credential), Deployments: []string{"echo"}, InRotation: []string{"echo"}}
}

func TestAnUpdateChangesWhatTheRelayServes(t *testing.T) {
	f := service.NewFleet(nil, nil)
	if _, ok := f.Deployment("echo"); ok || f.Revision() != -1 {
		t.Fatal("a new fleet serves nothing, at no revision")
	}
	f.Update(catalog(3, "0.002", gpu("gpu-1", "c1")))
	expectSignal(t, f)
	d, ok := f.Deployment("echo")
	if !ok || d.PriceUSD != "0.002" || f.Revision() != 3 || len(f.Deployments()) != 1 {
		t.Fatalf("got %+v, %v at revision %d", d, ok, f.Revision())
	}
	f.Update(catalog(4, "0.003", gpu("gpu-1", "c1")))
	if d, _ := f.Deployment("echo"); d.PriceUSD != "0.003" {
		t.Fatalf("a new price: got %s", d.PriceUSD)
	}
}

func TestAServersCredentialIsCheckedAgainstTheCatalog(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", gpu("gpu-1", "c1")))
	server, hash, ok := f.Authorize("c1")
	if !ok || server != "gpu-1" || hash != hashOf("c1") {
		t.Fatalf("got %q %q %v", server, hash, ok)
	}
	if _, _, ok := f.Authorize("not-c1"); ok {
		t.Fatal("another credential was accepted")
	}
}

func TestARemovedServerIsDisconnectedAndItsSessionsDropped(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", gpu("gpu-1", "c1")))
	d := &drops{}
	f.OnDrop = d.record
	link := &tunnel{}
	if _, ok := f.Join("gpu-1", hashOf("c1"), link); !ok {
		t.Fatal("the server could not join")
	}
	_, _, _ = f.Bind("echo", "s1", "tok-s1")
	f.Update(catalog(2, "0.002"))
	if !link.closed.Load() || f.Capacity("echo") != 0 {
		t.Fatal("a removed server's tunnel must close at once")
	}
	if got := d.all(); len(got) != 1 || got[0] != "echo s1 tok-s1" {
		t.Fatalf("its session should be dropped: %v", got)
	}
}

// The fork's known defect: revoking a credential did not remove servers
// already connected with it.
func TestANewCredentialDisconnectsTheServerAtOnce(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", gpu("gpu-1", "old")))
	link := &tunnel{}
	f.Join("gpu-1", hashOf("old"), link)
	f.Update(catalog(2, "0.002", gpu("gpu-1", "new")))
	if !link.closed.Load() || f.Capacity("echo") != 0 {
		t.Fatal("a server whose credential was replaced must be disconnected")
	}
	if _, ok := f.Join("gpu-1", hashOf("old"), &tunnel{}); ok {
		t.Fatal("the old credential joined again")
	}
}

func TestAnUnchangedServerKeepsItsTunnel(t *testing.T) {
	f := service.NewFleet(nil, nil)
	f.Update(catalog(1, "0.002", gpu("gpu-1", "c1")))
	link := &tunnel{}
	f.Join("gpu-1", hashOf("c1"), link)
	f.Update(catalog(2, "0.003", gpu("gpu-1", "c1")))
	if link.closed.Load() || f.Capacity("echo") != 2 {
		t.Fatal("a price change must not disconnect anyone")
	}
}
