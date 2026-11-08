// Package release checks that a version tag publishes every image of ours
// that the operator's install names: deploy/compose.yaml's services, and the
// agent's image in fleet control's config there.
package release

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

const (
	install  = "deploy/compose.yaml"
	workflow = ".github/workflows/release.yml"
)

var (
	// An image of ours, as the install names it: ghcr.io/livepeer-open-pool/<name>:<tag>.
	named = regexp.MustCompile(`ghcr\.io/livepeer-open-pool/([a-z0-9-]+):`)
	// An image the release builds, as its matrix lists it.
	built = regexp.MustCompile(`(?m)^\s*-\s*\{image:\s*([a-z0-9-]+),\s*dockerfile:\s*([^\s}]+)\s*\}`)
)

// Check answers what the release does not publish that the install names,
// and the Dockerfiles it builds from that are not there.
func Check(root string) ([]string, error) {
	compose, err := os.ReadFile(filepath.Join(root, install))
	if err != nil {
		return nil, err
	}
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
	missing := map[string]bool{}
	for _, m := range named.FindAllStringSubmatch(string(compose), -1) {
		if !published[m[1]] {
			missing[m[1]] = true
		}
	}
	for _, name := range sorted(missing) {
		problems = append(problems, fmt.Sprintf("%s names ghcr.io/livepeer-open-pool/%s, which %s does not publish", install, name, workflow))
	}
	return problems, nil
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
