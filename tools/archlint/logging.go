package archlint

import (
	"go/ast"
	"go/types"
	"strconv"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Logging keeps production code on structured logs. Inside an internal tree,
// code logs through the *slog.Logger it is given; only providers touch slog's
// global logger. Commands and tests may print freely.
var Logging = &analysis.Analyzer{
	Name: "logging",
	Doc:  "reports unstructured output and global loggers in internal packages",
	Run:  runLogging,
}

const seeLogging = "See ARCHITECTURE.md#cross-cutting-concerns."

// unstructuredFmt are the fmt functions that write to standard output.
var unstructuredFmt = map[string]bool{"Print": true, "Printf": true, "Println": true}

// globalSlog are slog's package-level functions, which use the global logger.
var globalSlog = map[string]bool{
	"Debug": true, "DebugContext": true, "Info": true, "InfoContext": true,
	"Warn": true, "WarnContext": true, "Error": true, "ErrorContext": true,
	"Log": true, "LogAttrs": true, "Default": true, "SetDefault": true,
}

func runLogging(pass *analysis.Pass) (any, error) {
	where, ok := placeOf(pass.Pkg.Path())
	if !ok || isTestMain(pass.Pkg.Path()) {
		return nil, nil
	}
	for _, file := range pass.Files {
		if isTestFile(pass, file) {
			continue
		}
		for _, spec := range file.Imports {
			if path, _ := strconv.Unquote(spec.Path.Value); path == "log" {
				pass.Reportf(spec.Pos(), "logging: the log package writes unstructured lines. Log with the *slog.Logger this package is given. %s", seeLogging)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if call, isCall := n.(*ast.CallExpr); isCall {
				checkCall(pass, where, call)
			}
			return true
		})
	}
	return nil, nil
}

func checkCall(pass *analysis.Pass, where place, call *ast.CallExpr) {
	switch callee := typeutil.Callee(pass.TypesInfo, call).(type) {
	case *types.Builtin:
		if name := callee.Name(); name == "print" || name == "println" {
			pass.Reportf(call.Pos(), "logging: %s writes unstructured output. Log with the *slog.Logger this package is given. %s", name, seeLogging)
		}
	case *types.Func:
		if callee.Pkg() == nil || callee.Type().(*types.Signature).Recv() != nil {
			return
		}
		name := callee.Name()
		switch callee.Pkg().Path() {
		case "fmt":
			if unstructuredFmt[name] {
				pass.Reportf(call.Pos(), "logging: fmt.%s writes unstructured output. Log with the *slog.Logger this package is given, or return the value. %s", name, seeLogging)
			}
		case "log/slog":
			if globalSlog[name] && !where.isProvider() {
				pass.Reportf(call.Pos(), "logging: slog.%s logs through the global logger. Take a *slog.Logger from providers, so every record carries the component's fields. %s", name, seeLogging)
			}
		}
	}
}
