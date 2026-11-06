// Package contractgen turns the JSON Schemas in contracts/schemas into Go
// types and Zod schemas, so both sides of every contract parse the same
// documents the same way.
//
// It supports a deliberately small part of JSON Schema: object types whose
// fields are all required, typed as strings with a pattern, enum or date-time
// format, integers with bounds, booleans, other contracts, and lists of other
// contracts. Anything else is an error, so a schema never says more than the
// generated code enforces.
package contractgen

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Outputs are the generated Go and TypeScript sources.
type Outputs struct{ Go, Zod []byte }

// Render generates both outputs from the schemas in dir.
func Render(dir string) (Outputs, error) {
	all, err := load(dir)
	if err != nil {
		return Outputs{}, err
	}
	all = ordered(all)
	goSrc, err := renderGo(all)
	if err != nil {
		return Outputs{}, err
	}
	return Outputs{Go: goSrc, Zod: renderZod(all)}, nil
}

// Write renders and writes both outputs.
func Write(dir, goFile, zodFile string) error {
	out, err := Render(dir)
	if err != nil {
		return err
	}
	for file, data := range map[string][]byte{goFile: out.Go, zodFile: out.Zod} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Check renders both outputs and reports the files that differ from them.
func Check(dir, goFile, zodFile string) error {
	out, err := Render(dir)
	if err != nil {
		return err
	}
	var stale []error
	for _, f := range []struct {
		path string
		want []byte
	}{{goFile, out.Go}, {zodFile, out.Zod}} {
		have, err := os.ReadFile(f.path)
		if err != nil || !bytes.Equal(have, f.want) {
			stale = append(stale, fmt.Errorf("%s is stale; run make generate", f.path))
		}
	}
	return errors.Join(stale...)
}
