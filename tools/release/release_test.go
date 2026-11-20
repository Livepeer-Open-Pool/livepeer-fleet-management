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
          - {image: pool-admin, dockerfile: dev/site.Dockerfile, build_arg: SITE=admin}
    steps:
      - run: docker push "registry.livepeer.tools/livepeer-open-pool/${IMAGE}:${TAG}"
`

const makefile = "CLIS := fleet openpool\n"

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
		"dev/site.Dockerfile":           "FROM scratch\n",
		"Makefile":                      makefile,
		// A layer over the install, and a guide: both are read too.
		"deploy/sites.yaml": "services:\n  admin:\n    image: registry.livepeer.tools/livepeer-open-pool/pool-admin:${FLEET_VERSION}\n",
		"deploy/README.md": "git clone --depth 1 --branch v0.3.0 https://github.com/Livepeer-Open-Pool/livepeer-fleet-management.git\n" +
			"release=https://github.com/Livepeer-Open-Pool/livepeer-fleet-management/releases/download/v0.3.0\n" +
			"curl -fsSL --remote-name-all \"$release/fleet-linux-amd64\" \"$release/SHA256SUMS\"\n",
		"deploy/.env.example": "NODE_IMAGE=ghcr.io/livepeer/node:v1.0.7\nFLEET_VERSION=v0.3.0\n",
		"deploy/POOL.md":      "curl -fsSL --remote-name-all \"$release/openpool-linux-amd64\" \"$release/SHA256SUMS\"\n",
		"deploy/compose.yaml": "services:\n  fleet-control:\n    image: registry.livepeer.tools/livepeer-open-pool/fleet-control:${FLEET_VERSION}\n" +
			"configs:\n  control:\n    content: |\n      {\"agent\": {\"image\": \"registry.livepeer.tools/livepeer-open-pool/fleet-agent:${FLEET_VERSION}\"}}\n",
	}
}

// Every image of ours the operator's install names, in any of its Compose
// files, the agent's in fleet control's config included, is at the
// operator's registry, where the release pushes it, and is one the release
// publishes, from a Dockerfile that is there; every CLI a guide fetches from
// the release is one make cli-binaries builds; and the install's files name
// one release, so that the tree a tag marks installs that tag.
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
			f["deploy/compose.yaml"] += "  console:\n    image: registry.livepeer.tools/livepeer-open-pool/fleet-console:${FLEET_VERSION}\n"
		}, "deploy/compose.yaml names registry.livepeer.tools/livepeer-open-pool/fleet-console, which .github/workflows/release.yml does not publish"},
		"a Dockerfile that is not there": {func(f map[string]string) { delete(f, "dev/control.Dockerfile") },
			".github/workflows/release.yml builds fleet-control from dev/control.Dockerfile, which is not there"},
		"a release that publishes nothing": {func(f map[string]string) { f[".github/workflows/release.yml"] = "jobs: {}\n" },
			".github/workflows/release.yml publishes no image"},
		"an image only a layer names": {func(f map[string]string) {
			f["deploy/pool.yaml"] = "services:\n  pool:\n    image: registry.livepeer.tools/livepeer-open-pool/pool:${FLEET_VERSION}\n"
		}, "deploy/pool.yaml names registry.livepeer.tools/livepeer-open-pool/pool, which .github/workflows/release.yml does not publish"},
		"an image of ours at another registry": {func(f map[string]string) {
			f["deploy/compose.yaml"] += "  relay:\n    image: ghcr.io/livepeer-open-pool/fleet-control:${FLEET_VERSION}\n"
		}, "deploy/compose.yaml names ghcr.io/livepeer-open-pool/fleet-control: our images are published at registry.livepeer.tools/livepeer-open-pool"},
		"a release that pushes to another registry": {func(f map[string]string) {
			f[".github/workflows/release.yml"] = strings.ReplaceAll(workflow, "registry.livepeer.tools/", "ghcr.io/")
		}, ".github/workflows/release.yml pushes to ghcr.io/livepeer-open-pool, not registry.livepeer.tools/livepeer-open-pool"},
		"a release that pushes nowhere": {func(f map[string]string) {
			f[".github/workflows/release.yml"] = strings.ReplaceAll(workflow, "registry.livepeer.tools/livepeer-open-pool/", "")
		}, ".github/workflows/release.yml does not push to registry.livepeer.tools/livepeer-open-pool"},
		"a guide that clones another release than the settings run": {func(f map[string]string) {
			f["deploy/.env.example"] = "FLEET_VERSION=v0.3.1\n"
		}, "deploy names more than one release: v0.3.0 (deploy/README.md), v0.3.1 (deploy/.env.example)"},
		"a guide that fetches the CLIs of another release": {func(f map[string]string) {
			f["deploy/POOL.md"] += "release=https://github.com/Livepeer-Open-Pool/livepeer-fleet-management/releases/download/v0.2.9\n"
		}, "deploy names more than one release: v0.2.9 (deploy/POOL.md), v0.3.0 (deploy/.env.example, deploy/README.md)"},
		"an example image of another release": {func(f map[string]string) {
			f["deploy/CONFIG.md"] = "such as `registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.1`\n"
		}, "deploy names more than one release: v0.1.1 (deploy/CONFIG.md), v0.3.0 (deploy/.env.example, deploy/README.md)"},
		"a CLI a guide fetches that the release does not attach": {func(f map[string]string) { f["Makefile"] = "CLIS := fleet\n" },
			"deploy/POOL.md fetches openpool-linux-amd64, which make cli-binaries does not build: Makefile's CLIS are fleet"},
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
