package structure_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/structure"
)

const prefix = "github.com/Livepeer-Open-Pool/livepeer-fleet-management"

func validTree() map[string]string {
	return map[string]string{
		"go.work":                               "go 1.27.1\n\nuse (\n\t./fleet\n\t./pool\n)\n",
		"fleet/go.mod":                          "module " + prefix + "/fleet\n\ngo 1.27.1\n",
		"pool/go.mod":                           "module " + prefix + "/pool\n\ngo 1.27.1\n",
		"fleet/doc.go":                          "package fleet\n",
		"fleet/internal/servers/types/types.go": "package types\n",
		"fleet/internal/servers/service/rules/r.go": "package rules\n",
		"fleet/internal/providers/clock/clock.go":   "package clock\n",
		"fleet/cmd/fleet-relay/main.go":             "package main\n",
		// A GitHub image named by version, and the operator's own runners.
		".github/workflows/release.yml": "jobs:\n  images:\n    runs-on: ubuntu-24.04\n",
		".github/workflows/ci.yml":      "jobs:\n  check:\n    runs-on: xode-linux-x64\n",
	}
}

func TestValidTreeHasNoProblems(t *testing.T) {
	if problems := check(t, validTree()); len(problems) != 0 {
		t.Fatalf("want no problems, got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestEachBreakageIsReported(t *testing.T) {
	cases := []struct {
		name   string
		change func(map[string]string)
		want   string
	}{
		{"wrong module path", func(f map[string]string) { f["pool/go.mod"] = "module example.com/pool\n\ngo 1.27.1\n" },
			"structure: pool/go.mod declares module example.com/pool; it must be " + prefix + "/pool"},
		{"one part requires the other", func(f map[string]string) {
			f["fleet/go.mod"] += "\nrequire " + prefix + "/pool v0.0.0\n"
		}, "structure: fleet/go.mod requires the pool module; fleet and pool share only what contracts/ defines"},
		{"a folder in a domain that is not a layer", func(f map[string]string) {
			f["fleet/internal/servers/helpers/h.go"] = "package helpers\n"
		}, "structure: fleet/internal/servers/helpers is not a layer; a domain holds only types, config, store, service and runtime"},
		{"code directly in a domain", func(f map[string]string) { f["fleet/internal/servers/servers.go"] = "package servers\n" },
			"structure: fleet/internal/servers/servers.go sits directly in a domain; put it in one of its layers"},
		{"code directly in internal", func(f map[string]string) { f["pool/internal/util.go"] = "package internal\n" },
			"structure: pool/internal/util.go sits directly in internal/; put it in a domain's layer or a provider"},
		{"a workflow on a runner label that moves", func(f map[string]string) {
			f[".github/workflows/nightly.yml"] = "jobs:\n  devnet:\n    name: make devnet\n    runs-on: ubuntu-latest # the newest\n"
		}, "structure: .github/workflows/nightly.yml runs on ubuntu-latest, a label GitHub moves to a newer image; name the image by version, as ubuntu-24.04"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := validTree()
			c.change(files)
			problems := check(t, files)
			for _, p := range problems {
				if strings.HasPrefix(p, c.want) {
					return
				}
			}
			t.Fatalf("want a problem starting with\n  %s\ngot:\n  %s", c.want, strings.Join(problems, "\n  "))
		})
	}
}

// TestRepository holds the real repository to the same rules.
func TestRepository(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	problems, err := structure.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("the repository breaks its structure rules:\n%s", strings.Join(problems, "\n"))
	}
}

func check(t *testing.T, files map[string]string) []string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := structure.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	return problems
}
