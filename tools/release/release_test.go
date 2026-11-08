package release_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/release"
)

const workflow = `jobs:
  images:
    strategy:
      matrix:
        include:
          - {image: fleet-agent, dockerfile: dev/agent.Dockerfile}
          - {image: fleet-control, dockerfile: dev/control.Dockerfile}
`

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func valid() map[string]string {
	return map[string]string{
		".github/workflows/release.yml": workflow,
		"dev/agent.Dockerfile":          "FROM scratch\n",
		"dev/control.Dockerfile":        "FROM scratch\n",
		"deploy/compose.yaml": "services:\n  fleet-control:\n    image: ghcr.io/livepeer-open-pool/fleet-control:${FLEET_VERSION}\n" +
			"configs:\n  control:\n    content: |\n      {\"agent\": {\"image\": \"ghcr.io/livepeer-open-pool/fleet-agent:${FLEET_VERSION}\"}}\n",
	}
}

// Every image of ours the operator's install names, the agent's in fleet
// control's config included, is one the release publishes, from a Dockerfile
// that is there.
func TestTheReleasePublishesWhatTheInstallNames(t *testing.T) {
	if problems, err := release.Check(tree(t, valid())); err != nil || len(problems) != 0 {
		t.Fatalf("want none, got %v, %v", problems, err)
	}
}

func TestEachGapIsReported(t *testing.T) {
	for name, c := range map[string]struct {
		change func(map[string]string)
		want   string
	}{
		"an image the release does not publish": {func(f map[string]string) {
			f["deploy/compose.yaml"] += "  console:\n    image: ghcr.io/livepeer-open-pool/fleet-console:${FLEET_VERSION}\n"
		}, "deploy/compose.yaml names ghcr.io/livepeer-open-pool/fleet-console, which .github/workflows/release.yml does not publish"},
		"a Dockerfile that is not there": {func(f map[string]string) { delete(f, "dev/control.Dockerfile") },
			".github/workflows/release.yml builds fleet-control from dev/control.Dockerfile, which is not there"},
		"a release that publishes nothing": {func(f map[string]string) { f[".github/workflows/release.yml"] = "jobs: {}\n" },
			".github/workflows/release.yml publishes no image"},
	} {
		t.Run(name, func(t *testing.T) {
			files := valid()
			c.change(files)
			problems, err := release.Check(tree(t, files))
			if err != nil || !strings.Contains(strings.Join(problems, "\n"), c.want) {
				t.Fatalf("want %q, got %v, %v", c.want, problems, err)
			}
		})
	}
}

// This repository: what deploy/ installs, the release publishes.
func TestThisRepositorysReleasePublishesWhatItsInstallNames(t *testing.T) {
	problems, err := release.Check(filepath.Join("..", ".."))
	if err != nil || len(problems) != 0 {
		t.Fatalf("%v\n%s", err, strings.Join(problems, "\n"))
	}
}
