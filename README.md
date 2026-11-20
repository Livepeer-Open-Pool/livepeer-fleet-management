# Livepeer Fleet Management

The Fleet Manager lets a Livepeer orchestrator running an unchanged
[livepeer/node](https://github.com/livepeer/node) serve work on GPU servers that
open no ports and need no DNS. Open Pool builds on it: people with GPUs apply,
connect their servers, and are paid a share of what the orchestrator redeems.

## Where to start

| You want to | Read |
| --- | --- |
| Install the Fleet Manager on an orchestrator's host | [deploy/README.md](deploy/README.md) |
| Install a region of Open Pool over it, and the pool's sites | [deploy/POOL.md](deploy/POOL.md) |
| Move a region from the go-livepeer pool | [deploy/MOVING-FROM-THE-FORK.md](deploy/MOVING-FROM-THE-FORK.md) |
| Run the whole system on your machine | [dev/README.md](dev/README.md) |
| Know the parts, their boundaries and the rules | [ARCHITECTURE.md](ARCHITECTURE.md), then [docs/](docs/design-docs/index.md) |
| Work on it, as a person or an agent | [AGENTS.md](AGENTS.md) |

## What you need

| Tool | Version | For |
| --- | --- | --- |
| Go | 1.27.1 or later | Everything |
| Docker, with Compose | Compose 2.23 or later; rootless Docker works | The local stack, and the contract, journey and devnet tests |
| Node.js and pnpm | Node 24 or later, pnpm 10.33.2 | The web workspace |
| Chromium | The one Playwright installs | The browser tests |
| git, curl | | `make up` and `dev/q` |
| [beads](skills/beads/SKILL.md) (`bd`) | | The task tracker |

## Run it locally

```sh
make up      # start this worktree's stack, or update it; prints its addresses
dev/q urls   # the addresses again
make down    # stop it and delete its data
```

Each git worktree gets its own stack, ports and secrets, so several run side
by side. [dev/README.md](dev/README.md) says what runs, and how to query its
logs, metrics and traces.

## Check a change

`make check` runs everything CI runs. It needs Docker and Chromium, and takes
about ten minutes on a six-core machine. Once, before the first run:

```sh
make web-deps
pnpm -C web/apps/fleet-console exec playwright install --only-shell chromium
```

On a Linux machine that has never run a browser, add `--with-deps` to the
second command, as CI does: it installs the libraries Chromium needs.

Then:

```sh
make check
```

## Make targets

`make help` prints this list. The targets marked ✓ are the ones `make check`
runs.

| Target | In `check` | Does | Needs |
| --- | --- | --- | --- |
| `make help` | | Lists the targets | |
| `make check` | | Runs everything CI runs | Docker, Chromium |
| `make fmt` | | Formats all Go code | |
| `make fmt-check` | ✓ | Fails if a Go file is not formatted | |
| `make vet` | ✓ | Runs `go vet` on every module, the contract and devnet tests included | |
| `make tidy-check` | ✓ | Fails if a module's `go.mod` or `go.sum` is not what `go mod tidy` writes | |
| `make lint` | ✓ | Architecture lints: layers, logging, file size | |
| `make test` | ✓ | Unit, schema and structure tests | |
| `make cli-binaries` | ✓ | Builds the `fleet` and `openpool` CLIs for each system the release ships, with their SHA-256 sums, into `bin/release` | |
| `make contract` | ✓ | Runs the relay, agent, fleet control and redemption reader against the pinned `livepeer/node`, the pool against fleet control and a dev chain, and both installs from `deploy/` | Docker |
| `make generate` | | Regenerates the Go types and Zod schemas from `contracts/schemas` | |
| `make generate-check` | ✓ | Fails if the generated contract code is out of date | |
| `make web-deps` | ✓ | Installs the web workspace's dependencies from its lockfile | Node, pnpm |
| `make web-check` | ✓ | Typechecks, tests and builds the web workspace | Node, pnpm |
| `make web-browser` | ✓ | Browser tests of the console and the three sites, against fleet controls and pools started for them | Chromium |
| `make journey` | ✓ | The member's journey through the member and admin sites, paid on a dev chain | Chromium, Docker |
| `make docs` | ✓ | Checks links, indexes, statuses, plans, `AGENTS.md`, and the make commands the docs give | |
| `make devnet` | | Builds the devnet, Livepeer's contracts on anvil, and runs the node paid on it, end to end. The nightly run | Docker |
| `make load` | | Measures what the local stack carries | `make up` |
| `make real-runner` | | Serves a session from a real live runner, mux-concept's live-transcode, through the node, the relay and a tunnel | Docker, and the runner's image in `LFM_LIVE_TRANSCODE_IMAGE` |
| `make up` | | Starts this worktree's local stack | Docker |
| `make down` | | Stops this worktree's local stack and deletes its data | Docker |
| `make prime` | | Prints the beads workflow and the project's memories | `bd` |
| `make ready` | | Shows the work that can be claimed now | `bd` |

## CI

| Workflow | Runs | When | Where |
| --- | --- | --- | --- |
| [CI](.github/workflows/ci.yml) | `make check` | Every push to a branch, so each pull request's branch and main; and by hand | The operator's own runners |
| [Nightly](.github/workflows/nightly.yml) | `make devnet` | 03:00 UTC each night; and by hand | The operator's own runners |
| [Release](.github/workflows/release.yml) | Publishes the images and CLIs the installs use | A version tag, such as `v0.2.0` | GitHub's machines |

The runners refuse pull requests' events, so a pull request shows the check
of its branch's last commit, not of that commit merged with main.
[dev/README.md](dev/README.md#releasing) says what a release publishes.

## License

MIT; see [LICENSE](LICENSE).
