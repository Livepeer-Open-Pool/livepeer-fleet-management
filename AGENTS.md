# AGENTS.md

This file is a map. Read it, then open only what your task needs.

## What this repository builds

- **Fleet Manager**: lets a Livepeer orchestrator running an unchanged
  `livepeer/node` serve work on GPU servers that open no ports. Relays hold the
  servers' outbound tunnels and register their deployments with the node at the
  operator's prices; fleet control holds servers, deployments, prices and usage.
- **Open Pool**: people apply, connect GPU servers, and are paid a share of
  what the node redeems. Built on the Fleet Manager's Control API.

## Start every session

1. `bd prime` runs by hook in Claude Code and Codex. If you are unsure it ran, run it.
2. `bd ready` shows claimable work. Read a bead in full (`bd show <id> --json`)
   and claim it (`bd update <id> --claim`) before you change anything.
3. Read the active execution plan the bead's epic names, if it has one.

## Where to look

| You need | Read |
| --- | --- |
| The parts, their boundaries and the rules that hold everywhere | `ARCHITECTURE.md` |
| Why it is built this way | `docs/design-docs/index.md` |
| What operators and members can do | `docs/product-specs/index.md` |
| How work is planned; the roadmap | `docs/PLANS.md`, `docs/exec-plans/active/` |
| Web work | `docs/FRONTEND.md` |
| Failures, observability, limits; every event worth an alert | `docs/RELIABILITY.md`, `docs/EVENTS.md` |
| Trust boundaries and secrets | `docs/SECURITY.md` |
| How good each area is, and its gaps | `docs/QUALITY_SCORE.md` |
| `livepeer/node`, the live runner standard | `docs/references/index.md` |
| Known debt | `docs/exec-plans/tech-debt-tracker.md` |
| Running the system, and querying its logs, metrics and traces | `dev/README.md` |
| Installing it on an orchestrator's host, as an operator does; every setting of every binary | `deploy/README.md`, `deploy/CONFIG.md` |
| Installing a region of Open Pool over it, and the pool's sites | `deploy/POOL.md` |
| Moving a region from the go-livepeer pool | `deploy/MOVING-FROM-THE-FORK.md` |

## Layout

| Path | Holds |
| --- | --- |
| `docs/` | The system of record: design, specs, plans, references |
| `skills/` | Pinned agent skills; `.claude/skills` and `.agents/skills` link here |
| `contracts/` | The shapes Go and web share; change them as `docs/design-docs/contracts.md` says |
| `fleet/` | Go module: fleet control, the relay, the fleet agent and the `fleet` CLI |
| `pool/` | Go module: the pool service and its ledger, the redemption reader, and the pool CLI |
| `web/` | pnpm workspace: `@lfm/contracts`, the shared packages, the fleet console, the admin, member and public sites, and the member journey's browser test |
| `tools/` | Custom lints, structure and release tests, docs checks, the contract generator (`ARCHITECTURE.md#enforcement`), and the local stack's tools |
| `dev/` | `make up`: the whole system for this worktree, with logs, metrics and traces |
| `deploy/` | The operator's install: Compose files for the orchestrator's host, the Fleet Manager and, over it, a region of Open Pool and the pool's sites, and their guides |

## Rules that always apply

1. **Beads is the only task tracker.** No TODO files, no checklists in plans or
   chat. File work you discover with `--deps discovered-from:<id>`.
2. **Write the failing test first** and see it fail for the right reason
   (`skills/test-driven-development`).
3. **Parse at the boundary.** Go decodes into typed values and validates them
   where data enters; the web parses every answer with Zod. Unparsed data never
   travels inward.
4. **Keep the layers.** Within a domain, code depends forward only:
   types → config → store → service → runtime → UI. Logging, sessions, mail and
   clocks enter through providers. See `ARCHITECTURE.md`.
5. **Never change `livepeer/node`.** Use its HTTP API, its runner callbacks, and
   (redemption reader only) a read-only view of its payments database.
6. **Only relays register with the node, and only fleet control sets prices.**
   Servers and members never do either.
7. **Docs move with code.** A change to behavior updates the doc that describes
   it in the same pull request. Something true that the repo does not say yet
   goes into a doc, or into `bd remember` if it is about how to work here.
8. **Write for the reader** (`skills/sense-of-style-writing`): docs, comments,
   commit messages and PR descriptions.

## Skills

| Work | Load |
| --- | --- |
| Boundaries, language, where a rule lives | `domain-driven-design` |
| Storage, consistency, idempotency, failures, scale | `designing-data-intensive-applications` |
| Feeds, messages, retries, receivers | `enterprise-integration-patterns` |
| Any code change | `test-driven-development` |
| Tracking work | `beads` |
| Web components and apps | `gyral` (and the `gyral` MCP server) |
| CSS / HTML / the public site | `modern-css` / `semantic-html` / `google-seo-fundamentals` |
| Any prose | `sense-of-style-writing` |

Sources and pins: `skills/VENDORED.md`.

## Commands

`make check` runs everything CI runs; run it before every pull request.
`make help` lists the other targets. Beads: `bd ready`, `bd show`, `bd update --claim`,
`bd note`, `bd close --reason`, `bd create`. Never `bd edit`, `bd setup codex`,
`bd init` without `--skip-agents`, or `bd hooks install` (it restores a hook that
adds an `Executed-By` trailer).

## Git and pull requests

- One bead per pull request, on a branch named `<bead-id>-<short-name>`.
- Agents may commit, push branches and open pull requests. People merge.
- A PR description says what changed, why, which bead, and how it was verified.
- **Never** add `Co-Authored-By` or `Executed-By` trailers, or "Generated with …"
  lines, to commits or pull requests.
- Close the bead with a reason that names the PR.
