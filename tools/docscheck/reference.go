package docscheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Two references are held to the code: docs/EVENTS.md, which lists every
// event a service logs as a warning or an error, for an operator to alert
// on, and deploy/CONFIG.md, which lists every setting a binary reads.
const (
	eventsDoc = "docs/EVENTS.md"
	configDoc = "deploy/CONFIG.md"
)

var (
	// logCall is a call to the logger at a level, and eventField the event
	// it names; one whose name is put together as it is logged
	// ("rollout_"+action) is a family, known by what its names begin with.
	logCall    = regexp.MustCompile(`\.(Debug|Info|Warn|Error)\(`)
	eventField = regexp.MustCompile(`"event",\s*"([a-z0-9_]+)"(\s*\+)?`)
	// setting is a setting a config reads from JSON, and envSetting one the
	// agent reads from its environment.
	setting    = regexp.MustCompile("`json:\"([a-z0-9_]+)[\",]")
	envSetting = regexp.MustCompile(`"(FLEET_[A-Z0-9_]+)"`)
	// rowName is what a table's row is about: the first cell's code span.
	rowName = regexp.MustCompile("^\\|\\s*`([A-Za-z0-9_]+)`\\s*\\|")
)

// goFiles are the Go files of our two service modules that are not tests,
// by path from the root.
func (c *checker) goFiles() map[string]string {
	files := map[string]string{}
	for _, module := range []string{"fleet", "pool"} {
		_ = filepath.WalkDir(filepath.Join(c.root, module), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
				strings.Contains(path, string(filepath.Separator)+"contracttest"+string(filepath.Separator)) {
				return nil
			}
			if data, err := os.ReadFile(path); err == nil {
				rel, _ := filepath.Rel(c.root, path)
				files[filepath.ToSlash(rel)] = string(data)
			}
			return nil
		})
	}
	return files
}

// rows are the names a reference's table rows are about, with their lines.
func (c *checker) rows(rel string) map[string]int {
	rows := map[string]int{}
	data, err := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(rel)))
	if err != nil {
		return rows
	}
	for i, line := range strings.Split(string(data), "\n") {
		if m := rowName.FindStringSubmatch(line); m != nil {
			rows[m[1]] = i + 1
		}
	}
	return rows
}

// checkReferences holds the two references to the code, both ways: what the
// code logs as a warning or an error, or reads as a setting, has a row; and
// a row names something the code still logs or reads.
func (c *checker) checkReferences() {
	code := c.goFiles()
	if len(code) == 0 {
		return
	}
	c.checkEvents(code)
	c.checkSettings(code)
}

func (c *checker) checkEvents(code map[string]string) {
	alerting := map[string]string{} // an event logged as a warning or an error, and one file that logs it
	logged := map[string]bool{}     // every event logged
	var families []string           // what the names put together at run time begin with
	for _, rel := range sortedKeys(code) {
		src := code[rel]
		for _, m := range eventField.FindAllStringSubmatch(src, -1) {
			if m[2] != "" {
				families = append(families, m[1])
				continue
			}
			logged[m[1]] = true
		}
		calls := logCall.FindAllStringSubmatchIndex(src, -1)
		for i, call := range calls {
			level := src[call[2]:call[3]]
			if level != "Warn" && level != "Error" {
				continue
			}
			// The event a call names is the first before the next call.
			end := len(src)
			if i+1 < len(calls) {
				end = calls[i+1][0]
			}
			if m := eventField.FindStringSubmatch(src[call[1]:end]); m != nil && m[2] == "" {
				if _, seen := alerting[m[1]]; !seen {
					alerting[m[1]] = rel
				}
			}
		}
	}
	rows := c.rows(eventsDoc)
	for _, event := range sortedKeys(alerting) {
		if _, ok := rows[event]; !ok {
			c.report(eventsDoc, 1, "events", "%s logs `%s` as a warning or an error, and %s has no row for it. Add a row saying what it means and what to do.",
				alerting[event], event, eventsDoc)
		}
	}
	names := make([]string, 0, len(rows))
	for name := range rows {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		family := false
		for _, prefix := range families {
			family = family || strings.HasPrefix(name, prefix)
		}
		if !logged[name] && !family {
			c.report(eventsDoc, rows[name], "events", "no code logs `%s`. Remove its row, or name the event that replaced it.", name)
		}
	}
}

func (c *checker) checkSettings(code map[string]string) {
	read := map[string]string{} // a setting a binary's config reads, and the file that reads it
	known := map[string]bool{}  // every name a row may be about
	for _, rel := range sortedKeys(code) {
		src := code[rel]
		config := strings.Contains(rel, "/config/")
		for _, m := range append(setting.FindAllStringSubmatch(src, -1), envSetting.FindAllStringSubmatch(src, -1)...) {
			known[m[1]] = true
			if _, seen := read[m[1]]; config && !seen {
				read[m[1]] = rel
			}
		}
	}
	rows := c.rows(configDoc)
	for _, name := range sortedKeys(read) {
		if _, ok := rows[name]; !ok {
			c.report(configDoc, 1, "config", "%s reads `%s`, and %s has no row for it. Add a row saying what it sets.", read[name], name, configDoc)
		}
	}
	names := make([]string, 0, len(rows))
	for name := range rows {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !known[name] {
			c.report(configDoc, rows[name], "config", "no config reads `%s`. Remove its row, or name the setting that replaced it.", name)
		}
	}
}
