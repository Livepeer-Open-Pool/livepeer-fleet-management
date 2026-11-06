package store_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/store"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

var hash = strings.Repeat("d", 64)

const relayConfig = `{"revision":7,
 "deployments":[{"id":"chat","capability":"chat","mode":"single-shot","capacity":4,"price_usd":"0.002","price_unit":"request","events_path":""}],
 "servers":[{"id":"gpu-1","credential_sha256":"%s","deployments":["chat"]}]}`

func TestTheCatalogComesFromFleetControlWithTheRelayToken(t *testing.T) {
	var got string
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path + "?" + r.URL.RawQuery + " " + r.Header.Get("Authorization")
		_, _ = io.WriteString(w, strings.Replace(relayConfig, "%s", hash, 1))
	}))
	defer control.Close()
	c, err := store.NewControl(control.URL, "relay-token", control.Client())
	if err != nil {
		t.Fatal(err)
	}
	cat, err := c.Catalog(context.Background(), 6)
	if err != nil {
		t.Fatal(err)
	}
	if got != "GET /v1/relay/config?after=6 Bearer relay-token" {
		t.Errorf("asked %q", got)
	}
	if cat.Revision != 7 || len(cat.Deployments) != 1 || cat.Deployments[0].PriceUSD != "0.002" ||
		len(cat.Servers) != 1 || cat.Servers[0].CredentialSHA256 != hash {
		t.Fatalf("got %+v", cat)
	}
	if _, err := c.Catalog(context.Background(), -1); err != nil || !strings.HasSuffix(got, "? Bearer relay-token") {
		t.Fatalf("with no revision held, the relay asks without after: %q, %v", got, err)
	}
}

func TestACatalogThatBreaksItsContractIsRefused(t *testing.T) {
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Replace(relayConfig, "%s", "not-a-hash", 1))
	}))
	defer control.Close()
	c, _ := store.NewControl(control.URL, "relay-token", control.Client())
	if _, err := c.Catalog(context.Background(), -1); err == nil || !strings.Contains(err.Error(), "credential_sha256") {
		t.Fatalf("want an error naming the field, got %v", err)
	}
}

func TestARefusalCarriesFleetControlsReason(t *testing.T) {
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"this needs the relays' token, as a bearer token"}`)
	}))
	defer control.Close()
	c, _ := store.NewControl(control.URL, "wrong", control.Client())
	if _, err := c.Catalog(context.Background(), -1); err == nil || !strings.Contains(err.Error(), "relays' token") {
		t.Fatalf("got %v", err)
	}
}

func TestTheLastCatalogIsKeptForWhenFleetControlIsDown(t *testing.T) {
	cache := store.NewCatalogCache(t.TempDir())
	if _, ok, err := cache.Load(); ok || err != nil {
		t.Fatalf("an empty cache: %v, %v", ok, err)
	}
	want := types.Catalog{Revision: 3,
		Deployments: []types.Deployment{{ID: "chat", Capability: "chat", Mode: types.SingleShot, Capacity: 4, PriceUSD: "0.002", PriceUnit: types.PerRequest}},
		Servers:     []types.Server{{ID: "gpu-1", CredentialSHA256: hash, Deployments: []string{"chat"}}}}
	if err := cache.Save(want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := cache.Load()
	if err != nil || !ok || got.Revision != 3 || got.Deployments[0] != want.Deployments[0] || got.Servers[0].ID != "gpu-1" {
		t.Fatalf("got %+v, %v, %v", got, ok, err)
	}
}
