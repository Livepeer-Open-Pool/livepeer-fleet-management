package archlint_test

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/archlint"
)

// The fixtures under testdata/src/layers.example mark each import that must be
// reported with a `// want` comment; every other import must pass.
func TestLayers(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), archlint.Layers, "layers.example/m/...")
}
