// Command archlint runs this repository's architecture analyzers: layers,
// logging and filesize. Run it from the repository root, as `make lint` does:
//
//	go run ./tools/cmd/archlint ./contracts/... ./fleet/... ./pool/... ./tools/...
package main

import (
	"golang.org/x/tools/go/analysis/multichecker"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/archlint"
)

func main() {
	multichecker.Main(archlint.Layers, archlint.Logging, archlint.FileSize)
}
