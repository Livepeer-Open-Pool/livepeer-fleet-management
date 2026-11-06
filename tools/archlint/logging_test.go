package archlint_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/archlint"
)

func TestLogging(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), archlint.Logging, "logging.example/m/...")
}
