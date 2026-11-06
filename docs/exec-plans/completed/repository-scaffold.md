# Repository scaffold

Epic: `lfm-mha`.

## Purpose

Turn an empty repository into a workspace where agents can build the Fleet
Manager and Open Pool reliably: the knowledge base they navigate, rules enforced
by machines rather than memory, contracts shared by Go and the web, a boot of the
whole system per git worktree, and the first feature proven against the real
node.

## Context

- The approach follows OpenAI's harness-engineering account: a short
  `AGENTS.md` as a map, `docs/` as the system of record, plans checked in,
  architecture enforced by custom lints and structure tests, and an application
  an agent can boot and observe on its own.
- The architecture is in [the Fleet Manager design](../../design-docs/fleet-manager.md).
- Work is tracked in beads; skills are vendored in `skills/`.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| Knowledge base and agent wiring | `lfm-mha.1` | — |
| Mechanical enforcement and CI | `lfm-mha.2` | `lfm-mha.1` |
| Contracts and code generation | `lfm-mha.3` | `lfm-mha.2` |
| Per-worktree boot and local observability | `lfm-mha.4` | `lfm-mha.2` |
| Relay skeleton under contract tests | `lfm-mha.5` | `lfm-mha.3`, `lfm-mha.4` |

## Decision log

- **2026-11-06. Pin `livepeer/node` at `main` commit `d5af6f1`, not v1.0.6.**
  The design registers several apps per runner (relay), added upstream by
  "Multiple app registrations per runner (#44)" after v1.0.6, the latest release.
  `main` builds publish `ghcr.io/livepeer/node:sha-<commit>`; the image for
  `d5af6f1` exists for amd64 and arm64. Bead `lfm-10z` moves the pin to the
  first release that includes #44.
- **2026-11-06. One copy of each skill, linked for each agent.** Skills live in
  `skills/`; `.claude/skills` and `.agents/skills` are links to it, so Claude Code
  and Codex read the same pinned files.
- **2026-11-06. Beads initialized with `--skip-agents`.** A plain `bd init` writes
  beads' own short skill over `.agents/skills/beads/SKILL.md`, which would replace
  the vendored one. The Claude Code and Codex hooks that run `bd prime` were
  written by hand instead.
- **2026-11-06. The Gyral skill is written by Gyral's own command**
  (`npx @gyral/mcp@0.3.10 skill`), which needs the matching `@gyral/core`
  installed; it ran in a scratch project for now. When the web workspace exists,
  CI runs the command's `--check` against `skills/gyral`.
- **2026-11-06. beads' `prepare-commit-msg` hook removed.** It adds an
  `Executed-By:` agent-identity trailer to every commit, and commits here carry
  no attribution trailers. `bd hooks install` would restore it, so agents are
  told not to run it.
- **2026-11-06. Both agents reach Gyral's hosted MCP server**
  (`https://mcp.gyral.dev/mcp`): `.mcp.json` for Claude Code, `.codex/config.toml`
  for Codex.

- **2026-11-06. The import rules** (`lfm-mha.2`): a layer imports its own
  domain's lower layers; across domains only `types`; providers only from
  `service` and `runtime`; commands and test files are exempt. Recorded in
  `ARCHITECTURE.md#layers` and enforced by `tools/archlint`.
- **2026-11-06. Lints are our own analyzers**, not a third-party linter
  configuration: each rule is a few dozen lines with fixture tests, and its
  message tells an agent how to fix what it found.
- **2026-11-06. `make check` is the only CI step.** CI runs exactly what people
  and agents run locally. Actions are pinned by commit.
- **2026-11-06. PRs are stacked.** The operator merges them in order, so each
  scaffold PR is based on the previous one's branch.

- **2026-11-06. Our own contract generator** (`lfm-mha.3`): one reading of
  each JSON Schema emits both the Go types and the Zod schemas, and anything it
  cannot enforce is refused. See [contracts](../../design-docs/contracts.md).
- **2026-11-06. The web workspace starts with `@lfm/contracts`.** Pinned:
  pnpm 10.33.2, TypeScript 7.0.2, Zod 4.6.7, Vitest 4.1.12. Vitest 5.1.0 was
  skipped because it was four days old.
- **2026-11-06. The local stack** (`lfm-mha.4`): VictoriaMetrics for metrics,
  Vector shipping container logs to VictoriaLogs, Jaeger for traces over OTLP;
  each worktree gets its own Compose project, port block and bootstrap secret
  from `tools/devenv`. Images pinned to releases at least two weeks old.

- **2026-11-06. The relay skeleton** (`lfm-mha.5`) registers each deployment as
  app `<relay_id>-<deployment>`, with `runner_url` `<public_url>/d/<deployment>`,
  so app ids and discovery URLs survive restarts. Prices go to the node in USD,
  per request as the node's `fixed` unit. It reaches apps directly; the tunnel
  replaces that in roadmap step 2.
- **2026-11-06. The node's refusal is a `node/types` value**, so the relay's
  service can tell a refused credential (re-register) from a network failure
  (keep the credential) without importing the node's client.
- **2026-11-06. The relay reads the bootstrap secret from a file it names**
  (`node_bootstrap_secret_file`), as `docs/SECURITY.md` requires; the local
  stack hands it over as a Compose secret.
- **2026-11-06. Contract tests run in `make check`, so in CI.** They start the
  pinned node, the fake app and the relay as a Compose project of their own,
  which is why the observability services became an opt-in profile.

## Surprises

- **2026-11-06.** The latest `livepeer/node` release predates multi-app
  registration, its metrics documentation and its third payments migration; the
  design had been read from `main`. Hence the pin above.
- **2026-11-06.** `bd doctor` does not support beads' embedded storage mode;
  checks use `bd prime`, `bd ready` and `bd dep tree` instead.
- **2026-11-06.** `livepeer orchestrator redemptions` opens the payments
  database read-write and applies migrations, so the redemption reader must not
  use it (recorded in [settlement](../../design-docs/settlement.md)).

- **2026-11-06.** Go's test cache returned a pass after a test's input file
  outside its package changed, so `make test` runs with `-count=1`.
- **2026-11-06.** Building the local stack: Vector 0.60 did not substitute
  `${LFM_PROJECT}` inside its label filter, so it watched no container (Compose
  now fills the value into an inline config); rootless Docker keeps its socket
  where `DOCKER_HOST` says and refuses a read-only mount of it; VictoriaMetrics
  hides the newest 30 s of data by default; Jaeger 2's query API lives under
  `/api/v3`.

- **2026-11-06.** A relay that crashes and restarts within the node's
  `HeartbeatTTL` cannot register for up to 30 s: the node still holds its old
  registration and refuses the bootstrap secret. The node keeps routing to the
  relay's unchanged URL meanwhile, so sessions are served but unlogged.
  `docs/RELIABILITY.md` had assumed otherwise. `lfm-3d3` fixed it: the relay
  keeps the credential in its `state_dir` and re-attaches on its first beat.
- **2026-11-06.** Off-chain, the node accepts a runner's price but neither
  advertises nor charges it, so discovery shows no price in the local stack.

## Outcome

Closed 2026-11-06. Five pull requests (#1 to #5), and #6 from what #5 found,
turned an empty repository into one where an agent can work alone:

- **A knowledge base an agent navigates.** `AGENTS.md` is a map under 120
  lines; `docs/` holds the design, specs, plans and references, and the docs
  checks keep its links, indexes and statuses true.
- **Rules a machine enforces.** The layers, structured logging and file size
  are analyzers whose messages say how to fix what they find; structure tests
  hold the module layout. CI runs `make check` and nothing else.
- **Contracts both sides generate from.** One reading of each JSON Schema
  emits the Go types and the Zod schemas, and both are held to the same
  examples.
- **A whole system per worktree.** `make up` boots the node, the relay and the
  observability stack on the worktree's own ports, with logs, metrics and
  traces an agent can query.
- **The design's core claim, proven.** A relay registers with the unchanged,
  pinned node at the operator's prices, sees every session the node opens, and
  serves the node's requests; the contract test runs it against the real
  image in CI.

Left open: `lfm-10z`, moving the node's pin to a release, waits on a
`livepeer/node` release that includes multi-app registration (still v1.0.6 on
2026-11-06). Work went on in the next epic, `lfm-6kd` (tunnel and agent).
