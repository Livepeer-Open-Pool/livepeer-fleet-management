// Package archlint holds the analyzers that enforce this repository's
// architecture: the layering of every domain, structured logging, and the size
// of source files. Each message says how to fix what it found, because the
// reader is usually an agent that will act on it.
package archlint

import "strings"

// layerRank orders a domain's layers: a package may import layers ranked at or
// below its own.
var layerRank = map[string]int{"types": 0, "config": 1, "store": 2, "service": 3, "runtime": 4}

// below says, for each layer, what it may import from its own domain.
var below = map[string]string{
	"types":   "other types packages",
	"config":  "types",
	"store":   "types and config",
	"service": "types, config and store",
	"runtime": "types, config, store and service",
}

const providersArea = "providers"

// place is where a package sits in its module's internal tree:
// internal/<domain>/<layer>/... or internal/providers/<name>/...
type place struct {
	root  string // the import path up to and including "internal"
	area  string // the domain's name, or "providers"
	layer string // the layer within a domain; the provider's name under providers
}

// placeOf finds a package's place from its import path. Packages outside an
// internal tree, such as commands, have none.
func placeOf(path string) (place, bool) {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		if part != "internal" || i+1 >= len(parts) {
			continue
		}
		p := place{root: strings.Join(parts[:i+1], "/"), area: parts[i+1]}
		if i+2 < len(parts) {
			p.layer = parts[i+2]
		}
		return p, true
	}
	return place{}, false
}

func (p place) isProvider() bool { return p.area == providersArea }

// known says whether the package sits in a recognized place.
func (p place) known() bool {
	if p.isProvider() {
		return p.layer != ""
	}
	_, ok := layerRank[p.layer]
	return ok
}

func (p place) String() string {
	if p.layer == "" {
		return p.area
	}
	return p.area + "/" + p.layer
}

func isTestName(filename string) bool { return strings.HasSuffix(filename, "_test.go") }

// isTestMain reports the package `go test` synthesizes to run a package's
// tests. Its only file is generated in the build cache.
func isTestMain(path string) bool { return strings.HasSuffix(path, ".test") }
