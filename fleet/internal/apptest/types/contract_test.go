package types_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/contracts"
	apptest "github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/apptest/types"
)

func TestAnUploadCrossesTheContractWithItsFields(t *testing.T) {
	data, err := os.ReadFile("../../../../contracts/examples/valid/deployment-test.upload.json")
	if err != nil {
		t.Fatal(err)
	}
	var sent contracts.DeploymentTest
	if err := json.Unmarshal(data, &sent); err != nil {
		t.Fatal(err)
	}
	kept, err := apptest.FromContract(sent).Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if got := kept.Contract(); !reflect.DeepEqual(got, sent) {
		t.Fatalf("sent %+v\nback %+v", sent, got)
	}
}
