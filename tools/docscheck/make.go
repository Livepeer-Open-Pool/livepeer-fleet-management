package docscheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// makeTarget is a target the Makefile defines, and listedTarget one
	// `make help` lists: a target with a "## " description.
	makeTarget   = regexp.MustCompile(`(?m)^([a-z][a-z0-9-]*):`)
	listedTarget = regexp.MustCompile(`(?m)^([a-z][a-z0-9-]*):.*## `)
	// makeCommand is a make command and the first target it names.
	makeCommand = regexp.MustCompile(`^make ([a-z][a-z0-9-]*)`)
)

// checkMakeTargets keeps the docs' make commands real, and README.md a list
// of every target `make help` prints. Completed plans are history: a target
// they name may since have gone.
func (c *checker) checkMakeTargets() {
	data, err := os.ReadFile(filepath.Join(c.root, "Makefile"))
	if err != nil {
		return // no Makefile, nothing to hold the docs to
	}
	defined := map[string]bool{}
	for _, m := range makeTarget.FindAllSubmatch(data, -1) {
		defined[string(m[1])] = true
	}
	named := map[string]bool{} // the targets README.md names
	for _, rel := range sortedKeys(c.docs) {
		if strings.HasPrefix(rel, "docs/exec-plans/completed/") {
			continue
		}
		d := c.docs[rel]
		for i, line := range d.lines {
			for _, target := range makeCommands(line, d.prose[i]) {
				if rel == "README.md" {
					named[target] = true
				}
				if !defined[target] {
					c.report(rel, i+1, "make", "`make %s` names no target of the Makefile. Name the target that replaced it, or drop the command.", target)
				}
			}
		}
	}
	if _, ok := c.docs["README.md"]; !ok {
		c.report("README.md", 1, "make", "README.md is missing. It lists every target `make help` prints.")
		return
	}
	for _, m := range listedTarget.FindAllSubmatch(data, -1) {
		if target := string(m[1]); !named[target] {
			c.report("README.md", 1, "make", "README.md does not name `make %s`, which `make help` lists. Add it to the README's table of targets.", target)
		}
	}
}

// makeCommands are the targets of the make commands on a line: in its code
// spans when it is prose, or the line itself inside a code block.
func makeCommands(line string, prose bool) []string {
	var targets []string
	if !prose {
		if m := makeCommand.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			targets = append(targets, m[1])
		}
		return targets
	}
	for _, span := range codeSpan.FindAllStringSubmatch(line, -1) {
		if m := makeCommand.FindStringSubmatch(span[1]); m != nil {
			targets = append(targets, m[1])
		}
	}
	return targets
}
