# Plans

Beads and execution plans divide the work between them:

- **Beads hold the state of the work**: what is open, claimed, blocked or done,
  and what depends on what. `bd ready` decides what to pick up next.
- **Execution plans hold the reasoning**: the context, the approach, the
  decisions made along the way and the surprises found. A plan names its epic
  and its beads; it never keeps a checklist of its own.

## Which to use

| The work | Plan it as |
| --- | --- |
| One change, one pull request, no open questions | A bead with a description and acceptance criteria |
| Several pull requests, ordering, or decisions to record | An epic with child beads and dependency edges, plus an execution plan in `exec-plans/active/` |
| Debt you are choosing to leave | A row in `exec-plans/tech-debt-tracker.md` and a bead |

## An execution plan

Name it after the work (`exec-plans/active/<slug>.md`), write ``Epic: `<bead-id>` ``
under its title, which `make docs` checks, and keep these sections:

1. **Purpose**: what is true when this is done, in a few sentences.
2. **Context**: what a newcomer needs to know first, with links.
3. **Approach**: the steps, each with its bead id. Status lives in beads.
4. **Decision log**: dated entries; what was decided and why.
5. **Surprises**: dated entries; what turned out differently, and what it changed.
6. **Outcome**: written when the epic closes.

List the plan in `exec-plans/active/index.md`. When the epic closes, write the
outcome and move the plan to `exec-plans/completed/`, from one index to the
other.

## Roadmap

The order of work from the [Fleet Manager design](design-docs/fleet-manager.md).
Each step became an epic when it started. Every step is done; each plan, with
its outcome and open threads, is in [completed](exec-plans/completed/index.md).
Step 10 was added once the first nine were done: the pool ran everywhere but
on an operator's host.

What an operator who ran it still lacked came after the roadmap, in
[operate it](exec-plans/completed/operate-it.md), epic `lfm-eu8`: metrics
and traces, the console's gaps, retry for session events, agent upgrades,
and two references held to the code.

Then [real runners](exec-plans/completed/real-runners.md), epic `lfm-14l`:
the system proved with a real live-transcode runner, from a server's
desired state on a GPU, and with vLLM on a GPU host.

| Step | Work | Done when | Epic |
| --- | --- | --- | --- |
| 0 | Repository scaffold | Knowledge base, enforcement, contracts, per-worktree boot | `lfm-mha` |
| 1 | Relay skeleton under contract tests | A relay registers a deployment with the pinned node, receives its o2r events, and serves a proxied request from a local app | `lfm-mha.5` |
| 2 | Tunnel and agent | A single-shot request reaches an app on a server that opens no ports, over TCP 443; then over QUIC | `lfm-6kd` |
| 3 | Live-video sessions | A persistent session runs media directly to the node, and through the tunnel for a server forced to fall back | `lfm-6nx` |
| 4 | Fleet control | Servers, credentials, deployments, prices and rotation drive the relays and the agents' desired state, ported from the fork | `lfm-6sx` |
| 5 | Fleet console and CLI | A non-pool operator adds a server, a deployment and its price, puts the instance in rotation and sees its usage | `lfm-qrh` |
| 6 | Usage and the pot | The usage log and the redemption reader feed the pool's ledger; a calendar window closes into the batch the rule predicts | `lfm-7n7` |
| 7 | The pool on the Fleet Manager | Applications, trust policy, tests and rollouts work through the Control API; the pool's sites use the console's fleet pages | `lfm-xnk` |
| 8 | End to end, faults and load | The devnet run pays a member exactly, the fault tests pass, and load tests set the scaling triggers | `lfm-c2w` |
| 9 | An operator installs the Fleet Manager | A version tag publishes every image the install guide names, a test installs from its example, and the operator spec's criteria pass | `lfm-yp9` |
| 10 | A pool operator installs Open Pool | A version tag publishes every image the pool's install names, a test installs a region's pool and the sites from its example, and a runbook moves the fork's members | `lfm-1qx` |
