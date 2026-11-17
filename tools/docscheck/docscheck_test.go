package docscheck_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/docscheck"
)

// validTree is the smallest repository the checker accepts.
func validTree() map[string]string {
	return map[string]string{
		"AGENTS.md": "# Map\n\nRead `docs/PLANS.md` and `docs/design-docs/`.\n" +
			"| `contracts/` | APIs *(planned)* |\n" +
			"Run `bd show <id> --json` and use `log/slog`.\n",
		"docs/PLANS.md": "# Plans\n\nSee [the design](design-docs/a.md#the-decision-v2) and [specs](product-specs/index.md).\n" +
			"External [site](https://example.com) and [mail](mailto:x@example.com).\n" +
			"```text\n[not a link](missing.md)\n```\nInline `[code](missing.md)` too.\n",
		"docs/design-docs/index.md":          "# Design\n\n| Document | Status | Decides |\n| --- | --- | --- |\n| [A](a.md) | Accepted | Things |\n",
		"docs/design-docs/a.md":              "# A\n\nStatus: accepted (2026-11-06).\n\n## The decision, v2\n\n## Notes\n\n## Notes\n\nSee [the second notes](#notes-1).\n",
		"docs/product-specs/index.md":        "# Specs\n\n| Spec | User | Status |\n| --- | --- | --- |\n| [S](s.md) | Someone | Specified |\n",
		"docs/product-specs/s.md":            "# S\n\nStatus: specified.\n",
		"docs/exec-plans/active/p.md":        "# P\n\nEpic: `lfm-abc`.\n",
		"docs/exec-plans/active/index.md":    "# Active\n\n| Plan | Epic |\n| --- | --- |\n| [P](p.md) | `lfm-abc` |\n",
		"docs/exec-plans/completed/index.md": "# Completed\n\n| Plan | Epic | Closed |\n| --- | --- | --- |\n",
		"skills/x/SKILL.md":                  "[vendored, unchecked](nowhere.md)\n",
		"docs/references/node/doc.md":        "[verbatim, unchecked](nowhere.md)\n",
		"docs/references/index.md":           "# References\n\n[node](node/doc.md)\n",
		"Makefile":                           "check: test ## Run everything\n\ttrue\ntest: ## Unit tests\n\ttrue\nbin/tool:\n\ttrue\n",
		"README.md":                          "# Repo\n\nRun `make check`; `make test` is the quick one. People make each change small.\n```sh\nmake check   # all of it\n```\n",
	}
}

func TestValidTreeHasNoProblems(t *testing.T) {
	problems := check(t, validTree())
	if len(problems) != 0 {
		t.Fatalf("want no problems, got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestEachBreakageIsReported(t *testing.T) {
	cases := []struct {
		name   string
		change func(map[string]string)
		want   string // the problem's file, line and start of its message
	}{
		{"broken link", func(f map[string]string) { f["docs/PLANS.md"] += "[gone](design-docs/gone.md)\n" },
			"docs/PLANS.md:9: links: [gone](design-docs/gone.md) points to docs/design-docs/gone.md, which does not exist"},
		{"broken anchor", func(f map[string]string) { f["docs/PLANS.md"] += "[x](design-docs/a.md#no-such-heading)\n" },
			"docs/PLANS.md:9: links: docs/design-docs/a.md has no heading that makes #no-such-heading"},
		{"broken anchor in the same file", func(f map[string]string) { f["docs/design-docs/a.md"] += "[x](#nowhere)\n" },
			"docs/design-docs/a.md:12: links: docs/design-docs/a.md has no heading that makes #nowhere"},
		{"reference index link", func(f map[string]string) { f["docs/references/index.md"] += "[x](node/gone.md)\n" },
			"docs/references/index.md:4: links: [x](node/gone.md) points to docs/references/node/gone.md, which does not exist"},
		{"design doc missing from its index", func(f map[string]string) { f["docs/design-docs/b.md"] = "# B\n\nStatus: accepted.\n" },
			"docs/design-docs/index.md:1: index: docs/design-docs/b.md is not listed in docs/design-docs/index.md"},
		{"product spec missing from its index", func(f map[string]string) { f["docs/product-specs/t.md"] = "# T\n\nStatus: specified.\n" },
			"docs/product-specs/index.md:1: index: docs/product-specs/t.md is not listed in docs/product-specs/index.md"},
		{"completed plan missing from its index", func(f map[string]string) { f["docs/exec-plans/completed/q.md"] = "# Q\n\nEpic: `lfm-q`.\n" },
			"docs/exec-plans/completed/index.md:1: index: docs/exec-plans/completed/q.md is not listed"},
		{"unknown status", func(f map[string]string) {
			f["docs/design-docs/index.md"] = strings.Replace(f["docs/design-docs/index.md"], "| Accepted |", "| Approved |", 1)
		}, `docs/design-docs/index.md:5: status: docs/design-docs/a.md is listed as "Approved"; use one of Accepted, Verified or Superseded`},
		{"status disagrees with the index", func(f map[string]string) {
			f["docs/design-docs/a.md"] = strings.Replace(f["docs/design-docs/a.md"], "Status: accepted", "Status: verified", 1)
		}, `docs/design-docs/a.md:3: status: docs/design-docs/a.md says "verified" but docs/design-docs/index.md lists it as "Accepted"`},
		{"no status line", func(f map[string]string) { f["docs/product-specs/s.md"] = "# S\n" },
			`docs/product-specs/s.md:1: status: docs/product-specs/s.md has no "Status:" line`},
		{"active plan missing from its index", func(f map[string]string) { f["docs/exec-plans/active/q.md"] = "# Q\n\nEpic: `lfm-q`.\n" },
			"docs/exec-plans/active/index.md:1: index: docs/exec-plans/active/q.md is not listed"},
		{"active plan without an epic", func(f map[string]string) { f["docs/exec-plans/active/p.md"] = "# P\n\nNo epic here.\n" },
			"docs/exec-plans/active/p.md:1: plans: docs/exec-plans/active/p.md names no epic"},
		{"AGENTS.md too long", func(f map[string]string) { f["AGENTS.md"] += strings.Repeat("line\n", 120) },
			"AGENTS.md:1: agents: AGENTS.md has 125 lines; keep it a map of at most 120"},
		{"AGENTS.md names a missing path", func(f map[string]string) { f["AGENTS.md"] += "See `docs/PLAN.md`.\n" },
			"AGENTS.md:6: agents: AGENTS.md names `docs/PLAN.md`, which does not exist"},
		{"a doc names a make target that is gone", func(f map[string]string) { f["docs/PLANS.md"] += "Run `make lint` first.\n" },
			"docs/PLANS.md:9: make: `make lint` names no target of the Makefile"},
		{"a command block names a make target that is gone", func(f map[string]string) { f["docs/PLANS.md"] += "```sh\nmake lint # first\n```\n" },
			"docs/PLANS.md:10: make: `make lint` names no target of the Makefile"},
		{"README.md leaves out a make target", func(f map[string]string) {
			f["Makefile"] += "lint: ## Lints\n\ttrue\n"
		}, "README.md:1: make: README.md does not name `make lint`, which `make help` lists"},
		{"no README.md beside the Makefile", func(f map[string]string) { delete(f, "README.md") },
			"README.md:1: make: README.md is missing"},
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
	problems, err := docscheck.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(problems))
	for i, p := range problems {
		out[i] = p.String()
	}
	return out
}
