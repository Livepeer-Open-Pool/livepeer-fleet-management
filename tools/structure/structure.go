// Package structure checks the shape of the repository: its Go code's module
// paths, the separation of fleet and pool, the layout of internal trees, and
// the runner images its workflows name.
package structure

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
)

// ModulePrefix is the import path every module in this repository starts with.
const ModulePrefix = "github.com/Livepeer-Open-Pool/livepeer-fleet-management"

// parts are the two products, which may never depend on each other.
var parts = []string{"fleet", "pool"}

var layers = map[string]bool{"types": true, "config": true, "store": true, "service": true, "runtime": true}

// Check examines the repository at root and returns each problem found.
func Check(root string) ([]string, error) {
	var problems []string
	report := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	work, err := readWork(root)
	if err != nil {
		return nil, err
	}
	required := map[string][]string{} // module dir → module paths it requires
	for _, use := range work.Use {
		dir := path.Clean(strings.TrimPrefix(use.Path, "./"))
		mod, err := readMod(root, dir)
		if err != nil {
			return nil, err
		}
		if want := ModulePrefix + "/" + dir; mod.Module.Mod.Path != want {
			report("structure: %s/go.mod declares module %s; it must be %s, so the module's path matches its folder.", dir, mod.Module.Mod.Path, want)
		}
		for _, r := range mod.Require {
			required[dir] = append(required[dir], r.Mod.Path)
		}
	}
	for _, from := range parts {
		for _, to := range parts {
			if from != to && contains(required[from], ModulePrefix+"/"+to) {
				report("structure: %s/go.mod requires the %s module; fleet and pool share only what contracts/ defines. Remove the requirement and move the shared shape into contracts/.", from, to)
			}
		}
	}
	for _, part := range parts {
		layout, err := checkInternal(root, part)
		if err != nil {
			return nil, err
		}
		problems = append(problems, layout...)
	}
	runners, err := checkRunners(root)
	if err != nil {
		return nil, err
	}
	return append(problems, runners...), nil
}

// runsOn finds the runner each job of a workflow names.
var runsOn = regexp.MustCompile(`(?m)^\s*runs-on:\s*([^\s#]+)`)

// checkRunners keeps every workflow off a runner label that GitHub moves. A
// label such as ubuntu-latest moves to a newer image when GitHub says so, and
// a job then runs on an image nothing here was tested on. A workflow names a
// GitHub image by version, or the operator's runners, whose image their own
// repository pins.
func checkRunners(root string) ([]string, error) {
	var problems []string
	dir := path.Join(".github", "workflows")
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !(strings.HasSuffix(entry.Name(), ".yml") || strings.HasSuffix(entry.Name(), ".yaml")) {
			continue
		}
		rel := path.Join(dir, entry.Name())
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, err
		}
		for _, m := range runsOn.FindAllSubmatch(data, -1) {
			if runner := string(m[1]); strings.HasSuffix(runner, "-latest") {
				problems = append(problems, fmt.Sprintf("structure: %s runs on %s, a label GitHub moves to a newer image; name the image by version, as ubuntu-24.04, so the job runs on what it was tested on.", rel, runner))
			}
		}
	}
	return problems, nil
}

// checkInternal holds a part's internal tree to internal/<domain>/<layer> and
// internal/providers/<name>.
func checkInternal(root, part string) ([]string, error) {
	var problems []string
	internal := path.Join(part, "internal")
	areas, err := os.ReadDir(filepath.Join(root, internal))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, area := range areas {
		rel := path.Join(internal, area.Name())
		if !area.IsDir() {
			if strings.HasSuffix(area.Name(), ".go") {
				problems = append(problems, fmt.Sprintf("structure: %s sits directly in internal/; put it in a domain's layer or a provider. See ARCHITECTURE.md#layers.", rel))
			}
			continue
		}
		if area.Name() == "providers" {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(root, rel))
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			entryRel := path.Join(rel, entry.Name())
			switch {
			case entry.IsDir() && !layers[entry.Name()]:
				problems = append(problems, fmt.Sprintf("structure: %s is not a layer; a domain holds only types, config, store, service and runtime. Move its code into one of them. See ARCHITECTURE.md#layers.", entryRel))
			case !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go"):
				problems = append(problems, fmt.Sprintf("structure: %s sits directly in a domain; put it in one of its layers. See ARCHITECTURE.md#layers.", entryRel))
			}
		}
	}
	return problems, nil
}

func readWork(root string) (*modfile.WorkFile, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		return nil, err
	}
	return modfile.ParseWork("go.work", data, nil)
}

func readMod(root, dir string) (*modfile.File, error) {
	name := path.Join(dir, "go.mod")
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		return nil, err
	}
	return modfile.ParseLax(name, data, nil)
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
