package archlint

import (
	"go/ast"
	"path/filepath"

	"golang.org/x/tools/go/analysis"
)

// FileSize keeps source files small enough to read in one sitting. Generated
// files are exempt.
var FileSize = &analysis.Analyzer{
	Name: "filesize",
	Doc:  "reports source files longer than the allowed number of lines",
	Run:  runFileSize,
}

func runFileSize(pass *analysis.Pass) (any, error) {
	if isTestMain(pass.Pkg.Path()) {
		return nil, nil
	}
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		name := pass.Fset.File(file.Pos()).Name()
		lines := pass.Fset.File(file.Pos()).LineCount()
		limit, kind := maxLines, "code"
		if isTestName(name) {
			limit, kind = maxTestLines, "tests"
		}
		if lines > limit {
			pass.Reportf(file.Package, "filesize: %s has %d lines, more than the %d allowed in %s. Split it so each file holds one responsibility. See ARCHITECTURE.md#enforcement.",
				filepath.Base(name), lines, limit, kind)
		}
	}
	return nil, nil
}

var (
	maxLines     = 500
	maxTestLines = 800
)

func init() {
	FileSize.Flags.IntVar(&maxLines, "max-lines", maxLines, "most lines allowed in a code file")
	FileSize.Flags.IntVar(&maxTestLines, "max-test-lines", maxTestLines, "most lines allowed in a test file")
}
