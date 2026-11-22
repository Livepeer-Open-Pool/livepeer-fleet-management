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
  cli:
    steps:
      - run: gh release create "$TAG" bin/release/* images.env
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
		"deploy/sites.yaml": "services:\n  admin:\n    image: ${POOL_ADMIN_IMAGE:?from the release's images.env}\n",
		"deploy/README.md": "git clone --depth 1 --branch v0.3.0 https://github.com/Livepeer-Open-Pool/livepeer-fleet-management.git\n" +
			"release=https://github.com/Livepeer-Open-Pool/livepeer-fleet-management/releases/download/v0.3.0\n" +
			"curl -fsSL --remote-name-all \"$release/fleet-linux-amd64\" \"$release/SHA256SUMS\"\n",
		"deploy/.env.example": "NODE_IMAGE=ghcr.io/livepeer/node:v1.0.7\nFLEET_VERSION=v0.3.0\n",
		"deploy/POOL.md":      "curl -fsSL --remote-name-all \"$release/openpool-linux-amd64\" \"$release/SHA256SUMS\"\n",
		"deploy/compose.yaml": "services:\n  node:\n    image: ${NODE_IMAGE:-ghcr.io/livepeer/node:v1.0.7}\n" +
			"  fleet-control:\n    image: ${FLEET_CONTROL_IMAGE:?from the release's images.env}\n" +
			"configs:\n  control:\n    content: |\n      {\"agent\": {\"image\": \"${FLEET_AGENT_IMAGE:?from the release's images.env}\"}}\n",
	}
}

// Every image of ours the operator's install takes, in any of its Compose
// files, the agent's in fleet control's config included, it takes from a
// variable the release's images.env sets, pinned by the digest its push gave,
// and none by tag, which anyone who can push to the registry could change
// (lfm-2z5); the release pushes each to the operator's registry, from a
// Dockerfile that is there; every CLI a guide fetches from the release is one
// make cli-binaries builds; and the install's files name one release, so that
// the tree a tag marks installs that tag.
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
			f["deploy/compose.yaml"] += "  console:\n    image: ${FLEET_CONSOLE_IMAGE:?from the release's images.env}\n"
		}, "deploy/compose.yaml takes FLEET_CONSOLE_IMAGE, which the images.env of .github/workflows/release.yml does not set: it builds no fleet-console"},
		"an image of ours named by its tag": {func(f map[string]string) {
			f["deploy/compose.yaml"] += "  relay:\n    image: registry.livepeer.tools/livepeer-open-pool/fleet-control:${FLEET_VERSION}\n"
		}, "deploy/compose.yaml names registry.livepeer.tools/livepeer-open-pool/fleet-control by its tag, which a push can change: take it from FLEET_CONTROL_IMAGE, which the release's images.env pins by digest"},
		"an image of ours with a default": {func(f map[string]string) {
			f["deploy/compose.yaml"] = strings.Replace(f["deploy/compose.yaml"], "${FLEET_CONTROL_IMAGE:?from", "${FLEET_CONTROL_IMAGE:-from", 1)
		}, "deploy/compose.yaml takes FLEET_CONTROL_IMAGE with a default: require it, as ${FLEET_CONTROL_IMAGE:?...}, so that the install runs only the release's images"},
		"a release that attaches no images.env": {func(f map[string]string) {
			f[".github/workflows/release.yml"] = strings.ReplaceAll(workflow, " images.env", "")
		}, ".github/workflows/release.yml attaches no images.env, which the install pins its images by"},
		"a Dockerfile that is not there": {func(f map[string]string) { delete(f, "dev/control.Dockerfile") },
			".github/workflows/release.yml builds fleet-control from dev/control.Dockerfile, which is not there"},
		"a release that publishes nothing": {func(f map[string]string) { f[".github/workflows/release.yml"] = "jobs: {}\n" },
			".github/workflows/release.yml publishes no image"},
		"an image only a layer takes": {func(f map[string]string) {
			f["deploy/pool.yaml"] = "services:\n  pool:\n    image: ${POOL_IMAGE:?from the release's images.env}\n"
		}, "deploy/pool.yaml takes POOL_IMAGE, which the images.env of .github/workflows/release.yml does not set: it builds no pool"},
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
