package archlint

import (
	"fmt"
	"go/ast"
	"strconv"

	"golang.org/x/tools/go/analysis"
)

// Layers keeps each domain's packages depending forward only:
// types → config → store → service → runtime, with cross-cutting concerns
// entering through providers. Commands under cmd/ may import anything.
var Layers = &analysis.Analyzer{
	Name: "layers",
	Doc:  "reports imports that break the domain layering described in ARCHITECTURE.md#layers",
	Run:  runLayers,
}

const seeLayers = "See ARCHITECTURE.md#layers."

func runLayers(pass *analysis.Pass) (any, error) {
	from, ok := placeOf(pass.Pkg.Path())
	if !ok || isTestMain(pass.Pkg.Path()) {
		return nil, nil
	}
	reportedPackage := false
	for _, file := range pass.Files {
		if isTestFile(pass, file) {
			continue
		}
		if !reportedPackage && !from.known() {
			pass.Reportf(file.Name.Pos(), "layers: %s is not a layer; a domain holds only types, config, store, service and runtime packages. Move this code into one of them. %s", from, seeLayers)
			reportedPackage = true
		}
		for _, spec := range file.Imports {
			if msg := importViolation(from, spec); msg != "" {
				pass.Report(analysis.Diagnostic{Pos: spec.Pos(), Message: msg})
			}
		}
	}
	return nil, nil
}

func importViolation(from place, spec *ast.ImportSpec) string {
	path, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return ""
	}
	to, ok := placeOf(path)
	if !ok || to.root != from.root {
		return "" // the standard library, another module, or a command
	}
	switch {
	case from.isProvider():
		if to.isProvider() {
			return ""
		}
		return fmt.Sprintf("layers: %s imports %s; providers carry cross-cutting concerns and may not depend on a domain. Move the domain logic into that domain's service. %s", from, to, seeLayers)
	case to.isProvider():
		if from.layer == "service" || from.layer == "runtime" {
			return ""
		}
		return fmt.Sprintf("layers: %s imports %s; only service and runtime packages may use providers. Have the service pass in what this package needs. %s", from, to, seeLayers)
	case from.area != to.area:
		if to.layer == "types" {
			return ""
		}
		return fmt.Sprintf("layers: %s imports %s; across domains only the other domain's types may be imported. Depend on %s/types, or wire the two domains together in cmd/. %s", from, to, to.area, seeLayers)
	}
	fromRank, fromKnown := layerRank[from.layer]
	toRank, toKnown := layerRank[to.layer]
	if !fromKnown || !toKnown || toRank <= fromRank {
		return "" // an unknown layer is reported on its own package
	}
	return fmt.Sprintf("layers: %s imports %s; a %s package may import only %s of its own domain. Move what both need down a layer, or call it from a higher one. %s", from, to, from.layer, below[from.layer], seeLayers)
}

func isTestFile(pass *analysis.Pass, file *ast.File) bool {
	return isTestName(pass.Fset.File(file.Pos()).Name())
}
