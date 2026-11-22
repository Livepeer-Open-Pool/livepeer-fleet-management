// Package release checks that a version tag publishes what the operator's
// install names: every image of ours in deploy's Compose files, the agent's
// in fleet control's config among them, which the install takes from a
// variable the release's images.env sets, pinned by the digest its push gave,
// and never by its tag, which anyone who can push to the registry could
// change; the registry the release pushes to; and every CLI its guides fetch.
package release

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	install  = "deploy"
	workflow = ".github/workflows/release.yml"
	makefile = "Makefile"
	// Where our images are published: the operator's registry, and under
	// it the organization's name.
	registry = "registry.livepeer.tools"
	ours     = "livepeer-open-pool"
)

var (
	// An image of ours named by its tag: <registry>/livepeer-open-pool/<name>:<tag>.
	named = regexp.MustCompile(`([a-z0-9][a-z0-9.:-]*)/` + ours + `/([a-z0-9-]+):`)
	// An image a Compose file takes from a variable, as ${FLEET_CONTROL_IMAGE:?...},
	// and how: required (:? or ?), with a default (:- or -), or neither.
	taken = regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*_IMAGE)(:?[-?])?`)
	// A registry the release names our images at, whatever follows.
	pushed = regexp.MustCompile(`([a-z0-9][a-z0-9.:-]*)/` + ours + `/`)
	// An image the release builds, as its matrix lists it; an entry may go
	// on, with the build argument its Dockerfile takes.
	built = regexp.MustCompile(`(?m)^\s*-\s*\{image:\s*([a-z0-9-]+),\s*dockerfile:\s*([^\s,}]+)\s*[,}]`)
	// A CLI a guide fetches from the release, as "$release/<name>-linux-amd64".
	fetched = regexp.MustCompile(`\$release/([a-z0-9]+)-linux-amd64`)
	// A release of ours the install names: the one its settings run, the tag
	// a guide clones, the release a guide fetches the CLIs from, and an
	// image of ours a guide gives as an example.
	versioned = regexp.MustCompile(`(?:FLEET_VERSION=|--branch |/releases/download/|/` + ours + `/[a-z0-9-]+:)(v[0-9]+\.[0-9]+\.[0-9]+)`)
	// The CLIs make cli-binaries builds, as the Makefile lists them.
	clis = regexp.MustCompile(`(?m)^CLIS\s*:=\s*(.+)$`)
)

// Check answers what the release does not publish that the install names:
// images, the Dockerfiles it builds from that are not there, and CLIs.
func Check(root string) ([]string, error) {
	release, err := os.ReadFile(filepath.Join(root, workflow))
	if err != nil {
		return nil, err
	}
	var problems []string
	published := map[string]bool{}
	for _, m := range built.FindAllStringSubmatch(string(release), -1) {
		published[m[1]] = true
		if _, err := os.Stat(filepath.Join(root, m[2])); err != nil {
			problems = append(problems, fmt.Sprintf("%s builds %s from %s, which is not there", workflow, m[1], m[2]))
		}
	}
	if len(published) == 0 {
		problems = append(problems, fmt.Sprintf("%s publishes no image: list each as - {image: <name>, dockerfile: <path>}", workflow))
	}
	if !strings.Contains(string(release), "images.env") {
		problems = append(problems, fmt.Sprintf("%s attaches no images.env, which the install pins its images by", workflow))
	}
	pinned := map[string]string{} // the variable images.env sets for each image, by the variable
	for name := range published {
		pinned[variable(name)] = name
	}
	to := names(pushed, 1, string(release))
	if !contains(to, registry) {
		problems = append(problems, fmt.Sprintf("%s does not push to %s/%s", workflow, registry, ours))
	}
	for _, host := range to {
		if host != registry {
			problems = append(problems, fmt.Sprintf("%s pushes to %s/%s, not %s/%s", workflow, host, ours, registry, ours))
		}
	}
	layers, err := read(root, "*.yaml")
	if err != nil {
		return nil, err
	}
	if len(layers) == 0 {
		return nil, fmt.Errorf("%s holds no Compose file", install)
	}
	for _, file := range sorted(layers) {
		for _, m := range named.FindAllStringSubmatch(layers[file], -1) {
			if host, name := m[1], m[2]; host != registry {
				problems = append(problems, fmt.Sprintf("%s names %s/%s/%s: our images are published at %s/%s", file, host, ours, name, registry, ours))
			}
		}
		for _, name := range names(named, 2, layers[file]) {
			problems = append(problems, fmt.Sprintf("%s names %s/%s/%s by its tag, which a push can change: take it from %s, which the release's images.env pins by digest",
				file, registry, ours, name, variable(name)))
		}
		for _, m := range taken.FindAllStringSubmatch(layers[file], -1) {
			v, how := m[1], strings.TrimPrefix(m[2], ":")
			_, ours := pinned[v]
			switch {
			case !ours && how == "?":
				problems = append(problems, fmt.Sprintf("%s takes %s, which the images.env of %s does not set: it builds no %s", file, v, workflow, image(v)))
			case ours && how != "?":
				problems = append(problems, fmt.Sprintf("%s takes %s with a default: require it, as ${%s:?...}, so that the install runs only the release's images", file, v, v))
			}
		}
	}

	guides, err := read(root, "*.md")
	if err != nil {
		return nil, err
	}
	var builds []string
	if make, err := os.ReadFile(filepath.Join(root, makefile)); err == nil {
		if m := clis.FindSubmatch(make); m != nil {
			builds = strings.Fields(string(m[1]))
		}
	}
	for _, file := range sorted(guides) {
		for _, name := range names(fetched, 1, guides[file]) {
			if !contains(builds, name) {
				problems = append(problems, fmt.Sprintf("%s fetches %s-linux-amd64, which make cli-binaries does not build: %s's CLIS are %s",
					file, name, makefile, strings.Join(builds, " ")))
			}
		}
	}
	settings, err := read(root, ".env.example")
	if err != nil {
		return nil, err
	}
	if p := oneRelease(layers, guides, settings); p != "" {
		problems = append(problems, p)
	}
	return problems, nil
}

// variable is the one images.env sets for the image name: fleet-control's is
// FLEET_CONTROL_IMAGE.
func variable(name string) string {
	return strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_IMAGE"
}

// image is the name of the image variable v is for.
func image(v string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSuffix(v, "_IMAGE"), "_", "-"))
}

// oneRelease answers nothing when the install's files name one release of
// ours, or none; otherwise, which files name which.
func oneRelease(sets ...map[string]string) string {
	where := map[string][]string{}
	for _, files := range sets {
		for _, file := range sorted(files) {
			for _, version := range names(versioned, 1, files[file]) {
				where[version] = append(where[version], file)
			}
		}
	}
	if len(where) < 2 {
		return ""
	}
	var each []string
	for version, files := range where {
		sort.Strings(files)
		each = append(each, fmt.Sprintf("%s (%s)", version, strings.Join(files, ", ")))
	}
	sort.Strings(each)
	return fmt.Sprintf("%s names more than one release: %s", install, strings.Join(each, ", "))
}

// read answers the install's files that match pattern, by their path from root.
func read(root, pattern string) (map[string]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, install, pattern))
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		files[install+"/"+filepath.Base(path)] = string(data)
	}
	return files, nil
}

// names are what pattern's group matched in text, each once, in order.
func names(pattern *regexp.Regexp, group int, text string) []string {
	set := map[string]bool{}
	for _, m := range pattern.FindAllStringSubmatch(text, -1) {
		set[m[group]] = true
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sorted(files map[string]string) []string {
	out := make([]string, 0, len(files))
	for k := range files {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
