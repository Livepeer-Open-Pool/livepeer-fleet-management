// Package docscheck checks the repository's knowledge base: links resolve,
// every design doc, spec and completed plan is indexed with a status, every
// active plan names its epic, AGENTS.md stays a short, accurate map, every
// make command the docs give names a real target, and README.md lists every
// target `make help` prints.
package docscheck

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// Problem is one thing wrong with the docs, with how to fix it.
type Problem struct {
	File    string // relative to the repository root, with forward slashes
	Line    int
	Rule    string
	Message string
}

func (p Problem) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", p.File, p.Line, p.Rule, p.Message)
}

// Check examines the repository at root.
func Check(root string) ([]Problem, error) {
	docs, err := loadDocs(root)
	if err != nil {
		return nil, err
	}
	c := &checker{root: root, docs: docs}
	for _, rel := range sortedKeys(docs) {
		c.checkLinks(docs[rel])
	}
	for _, spec := range indexes {
		c.checkIndex(spec)
	}
	c.checkActivePlans()
	c.checkAgentsMap()
	c.checkMakeTargets()
	c.checkReferences()
	sort.Slice(c.problems, func(i, j int) bool {
		a, b := c.problems[i], c.problems[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	return c.problems, nil
}

type checker struct {
	root     string
	docs     map[string]*doc // the markdown files this repository owns, by relative path
	problems []Problem
}

func (c *checker) report(file string, line int, rule, format string, args ...any) {
	c.problems = append(c.problems, Problem{File: file, Line: line, Rule: rule, Message: fmt.Sprintf(format, args...)})
}

// skippedDir names directories whose markdown is not ours to check: vendored
// skills, verbatim references, tool state and dependencies.
func skippedDir(rel string) bool {
	switch rel {
	case ".git", ".beads", "skills", "node_modules":
		return true
	}
	return strings.HasPrefix(rel, "docs/references/") || strings.HasSuffix(rel, "/node_modules")
}

func loadDocs(root string) (map[string]*doc, error) {
	docs := map[string]*doc{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := relPath(root, path)
		if entry.IsDir() {
			if rel != "." && skippedDir(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".md") {
			d, err := readDoc(root, rel)
			if err != nil {
				return err
			}
			docs[rel] = d
		}
		return nil
	})
	return docs, err
}

func relPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
