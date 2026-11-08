package store_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/node/store"
)

// A relay reads what the node charged for its apps from the node's metrics
// endpoint; one that does not answer is an error.
func TestARelayReadsTheNodesChargesFromItsMetrics(t *testing.T) {
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/metrics" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`livepeer_payment_billed_seconds_total{app="live",app_id="relay-1-live",mode="persistent",runner_id="relay-1"} 42` + "\n"))
	}))
	defer node.Close()

	charges, err := store.Charges(context.Background(), node.Client(), node.URL+"/metrics", "relay-1")
	if err != nil || charges["relay-1-live"].BilledSeconds != 42 {
		t.Fatalf("got %+v, %v", charges, err)
	}
	if _, err := store.Charges(context.Background(), node.Client(), node.URL+"/elsewhere", "relay-1"); err == nil {
		t.Fatal("a 404 is an error, not no charges")
	}
}
