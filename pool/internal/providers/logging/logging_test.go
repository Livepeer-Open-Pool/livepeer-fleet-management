package logging_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/pool/internal/providers/logging"
)

func TestRecordsAreJSONAndNameTheirComponent(t *testing.T) {
	var out bytes.Buffer
	logging.New(&out, "pool-redemption-reader").Info("registered with the node", "event", "registered")
	var record map[string]any
	if err := json.Unmarshal(out.Bytes(), &record); err != nil {
		t.Fatalf("not JSON: %s", out.String())
	}
	if record["component"] != "pool-redemption-reader" || record["event"] != "registered" || record["msg"] != "registered with the node" {
		t.Fatalf("got %v", record)
	}
}
