package docscheck

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// indexSpec is a folder whose index.md must list every document beside it,
// and the statuses those documents may have (none for plain lists).
type indexSpec struct {
	dir      string
	statuses []string
}

var indexes = []indexSpec{
	{dir: "docs/design-docs", statuses: []string{"Accepted", "Verified", "Superseded"}},
	{dir: "docs/product-specs", statuses: []string{"Specified", "Built"}},
	{dir: "docs/exec-plans/active"}, // its index keeps the folder when no plan is active
	{dir: "docs/exec-plans/completed"},
}

var statusLine = regexp.MustCompile(`^Status:\s*([A-Za-z]+)`)

func (c *checker) checkIndex(spec indexSpec) {
	indexRel := spec.dir + "/index.md"
	index, ok := c.docs[indexRel]
	if !ok {
		if c.exists(spec.dir) {
			c.report(spec.dir, 1, "index", "%s has no index.md. Add one that lists every document in it.", spec.dir)
		}
		return
	}
	listed := map[string]bool{}
	for _, l := range index.links() {
		target := path.Clean(path.Join(spec.dir, strings.SplitN(l.target, "#", 2)[0]))
		listed[target] = true
	}
	for _, rel := range sortedKeys(c.docs) {
		if path.Dir(rel) == spec.dir && rel != indexRel && !listed[rel] {
			c.report(indexRel, 1, "index", "%s is not listed in %s. Add a row for it%s.", rel, indexRel, withStatus(spec))
		}
	}
	if spec.statuses != nil {
		c.checkStatuses(spec, index)
	}
}

func withStatus(spec indexSpec) string {
	if spec.statuses == nil {
		return ""
	}
	return ", with its status"
}

// checkStatuses reads the index's table: each row that links a document must
// give it an allowed status, and the document's own "Status:" line must agree.
func (c *checker) checkStatuses(spec indexSpec, index *doc) {
	column := -1
	for i, line := range index.lines {
		cells := tableCells(line)
		if cells == nil {
			continue
		}
		if column < 0 {
			for j, cell := range cells {
				if strings.EqualFold(cell, "status") {
					column = j
				}
			}
			continue
		}
		rel := c.rowTarget(spec.dir, line)
		if rel == "" || column >= len(cells) {
			continue
		}
		status := cells[column]
		if !contains(spec.statuses, status) {
			c.report(index.rel, i+1, "status", "%s is listed as %q; use one of %s.", rel, status, oneOf(spec.statuses))
			continue
		}
		c.checkOwnStatus(rel, index.rel, status)
	}
}

func (c *checker) checkOwnStatus(rel, indexRel, listed string) {
	d, ok := c.docs[rel]
	if !ok {
		return
	}
	for i, line := range d.lines {
		if m := statusLine.FindStringSubmatch(line); m != nil {
			if !strings.EqualFold(m[1], listed) {
				c.report(rel, i+1, "status", "%s says %q but %s lists it as %q. Make them agree.", rel, m[1], indexRel, listed)
			}
			return
		}
	}
	c.report(rel, 1, "status", "%s has no \"Status:\" line. Add one under the title that matches %s.", rel, indexRel)
}

// rowTarget is the document beside the index that a table row links to.
func (c *checker) rowTarget(dir, line string) string {
	for _, m := range linkRef.FindAllStringSubmatch(line, -1) {
		target := path.Clean(path.Join(dir, strings.SplitN(m[2], "#", 2)[0]))
		if path.Dir(target) == dir && strings.HasSuffix(target, ".md") {
			return target
		}
	}
	return ""
}

func tableCells(line string) []string {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "|") || strings.Trim(trimmed, "|-: ") == "" {
		return nil
	}
	parts := strings.Split(strings.Trim(trimmed, "|"), "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

var epicLine = regexp.MustCompile("^Epic: `[a-z][a-z0-9-]*-[a-z0-9.]+`")

// checkActivePlans requires every active execution plan to name its epic.
func (c *checker) checkActivePlans() {
	for _, rel := range sortedKeys(c.docs) {
		if path.Dir(rel) != "docs/exec-plans/active" || path.Base(rel) == "index.md" {
			continue
		}
		if !anyLine(c.docs[rel], epicLine) {
			c.report(rel, 1, "plans", "%s names no epic. Add \"Epic: `<bead-id>`\" under the title; see docs/PLANS.md.", rel)
		}
	}
}

const maxAgentsLines = 120

// checkAgentsMap keeps AGENTS.md short, and every path it names real unless
// its line says the thing is planned.
func (c *checker) checkAgentsMap() {
	d, ok := c.docs["AGENTS.md"]
	if !ok {
		c.report("AGENTS.md", 1, "agents", "AGENTS.md is missing. It is the map every agent starts from.")
		return
	}
	if n := len(d.lines); n > maxAgentsLines {
		c.report(d.rel, 1, "agents", "AGENTS.md has %d lines; keep it a map of at most %d. Move the detail into docs/ and link to it.", n, maxAgentsLines)
	}
	for i, line := range d.lines {
		if !d.prose[i] || strings.Contains(line, "(planned)") {
			continue
		}
		for _, m := range codeSpan.FindAllStringSubmatch(line, -1) {
			if token := m[1]; c.looksLikeRepoPath(token) && !c.exists(strings.TrimSuffix(token, "/")) {
				c.report(d.rel, i+1, "agents", "AGENTS.md names `%s`, which does not exist. Fix the path, or mark the line (planned) if it is coming.", token)
			}
		}
	}
}

// looksLikeRepoPath accepts tokens such as `docs/PLANS.md` or `skills/`, and
// passes over commands and package names such as `bd show <id>` or `log/slog`.
func (c *checker) looksLikeRepoPath(token string) bool {
	if strings.ContainsAny(token, " \t<>*|") || strings.Contains(token, "://") {
		return false
	}
	if strings.HasSuffix(token, ".md") || strings.HasSuffix(token, "/") {
		return true
	}
	first, _, found := strings.Cut(token, "/")
	if !found {
		return false
	}
	_, err := os.Stat(filepath.Join(c.root, first))
	return err == nil
}

func anyLine(d *doc, re *regexp.Regexp) bool {
	for i, line := range d.lines {
		if d.prose[i] && re.MatchString(line) {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// oneOf writes a list as "A, B or C".
func oneOf(list []string) string {
	if len(list) == 1 {
		return list[0]
	}
	return strings.Join(list[:len(list)-1], ", ") + " or " + list[len(list)-1]
}
