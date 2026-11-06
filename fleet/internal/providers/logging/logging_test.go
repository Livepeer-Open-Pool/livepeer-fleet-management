package logging_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/logging"
)

func TestRecordsAreJSONAndNameTheirComponent(t *testing.T) {
	var out bytes.Buffer
	logging.New(&out, "fleet-relay").Info("registered with the node", "event", "registered")
	var record map[string]any
	if err := json.Unmarshal(out.Bytes(), &record); err != nil {
		t.Fatalf("not JSON: %s", out.String())
	}
	if record["component"] != "fleet-relay" || record["event"] != "registered" || record["msg"] != "registered with the node" {
		t.Fatalf("got %v", record)
	}
}
