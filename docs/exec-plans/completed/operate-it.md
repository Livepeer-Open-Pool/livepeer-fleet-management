# Operate it

Epic: `lfm-eu8`.

## Purpose

The roadmap's ten steps built the system and published it. This plan closes
what an operator who runs it still lacks. When it is done:

- **Every service of ours says how it is doing.** Each serves metrics, and
  sends traces to a collector the operator names; a doc lists every setting of
  every binary, and every log event worth an alert.
- **The console is enough to run a fleet.** It shows each server's test
  results and each rollout's progress, each operator signs in as themselves,
  fleet control records who changed what, and an error in the console or in
  one of the pool's sites reaches a log.
- **An app hears of its sessions.** A session event that fails to reach its
  app is sent again.
- **Agents follow the release.** Changing the version on the orchestrator's
  host moves every server's agent, a few at a time and never under a session.
- **The reader cannot read the node's keys.**

The operator chose this batch on 2026-11-18. The other open work waits until
it is done and is talked over then: a real live runner, arm64 images, the
fallback media path for desired-state apps (`lfm-ltz`), the scaling stages,
the standard's v0.3.0 (`lfm-ale`), the standalone redeemer (`lfm-dqi`), the
heartbeat's `seq` (`lfm-s91`) and GPU-model grouping (`lfm-epy`).

## Context

- [Quality score](../../QUALITY_SCORE.md): the gaps this plan closes are
  written in its rows.
- [Reliability](../../RELIABILITY.md): how each part fails, and the
  observability section, which today says no service sends metrics or traces.
- [Security](../../SECURITY.md): who holds which credential. Fleet control
  accepts two tokens, the operator's and the relays'.
- [The Fleet Manager design](../../design-docs/fleet-manager.md): desired
  state, rotation and rollouts, which agent upgrades build on.
- [Frontend](../../FRONTEND.md): the rules the console and the sites keep.
- What exists to build on:
  - Fleet control already keeps each server's test results
    (`GET /v1/servers/{id}/test-results`) and the `fleet` CLI prints them;
    the console does not ask.
  - A rollout is planned from each assignment's `deployed` spec and
    `upgrading_since`, in `fleet/internal/control/service/rollout.go`. The
    API shows it only as an instance's `moving`.
  - The relay sends `reserved` and `released` to an app's `events_path` over
    the session's server's tunnel, once (`fleet/internal/relay/runtime/events.go`).
  - An agent runs from a `docker run` command that comes with its
    credential, with the Docker socket and a volume, and drives Docker
    through the `docker` CLI. Its signed desired state says what apps to
    run and nothing of the agent itself.
  - The pool audits each operator decision in the decision's own
    transaction (`pool/internal/providers/audit`). Fleet control and the pool
    are separate modules that may not import each other, so fleet control
    gets its own.
  - Gyral dispatches every failure in a component as an `error` event and
    calls `reportError`; no app of ours listens.
  - The local stack runs VictoriaMetrics, which scrapes the node alone, and
    Jaeger, which nothing feeds.

## Approach

Each row is one pull request. They are stacked in this order, since most
touch the same rows of the quality score.

| Pull request | Bead | Needs |
| --- | --- | --- |
| The node's keys in a volume the reader does not mount | `lfm-6rh` | — |
| This plan | `lfm-eu8.4` | — |
| Session events are sent again after a failed delivery | `lfm-eu8.5` | — |
| The console shows each server's test results | `lfm-eu8.6` | — |
| A rollout's progress, in the API, the CLI and the console | `lfm-eu8.7` | — |
| The console reports its errors to fleet control's log | `lfm-eu8.8` | — |
| The pool's sites report their errors to the pool's log | `lfm-eu8.9` | `.8` |
| Each operator has a token of their own | `lfm-eu8.10` | — |
| Fleet control records who changed what | `lfm-eu8.11` | `.10` |
| Fleet control knows which image each agent runs | `lfm-eu8.1` | — |
| An agent replaces itself with the image its desired state names | `lfm-eu8.2` | `.1` |
| Fleet control moves agents a few at a time, drained first | `lfm-eu8.3` | `.2` |
| Fleet control and the relay serve metrics | `lfm-eu8.12` | — |
| The agent, the pool and the reader serve metrics | `lfm-eu8.13` | `.12` |
| Traces | `lfm-eu8.14` | `.13` |
| Every binary's config, and the events to alert on, checked against the code | `lfm-vrn` | all above |
| The outcome | `lfm-eu8.15` | all above |

`lfm-i0p`, the bead the docs name for metrics and traces, stays open until
`.12`, `.13` and `.14` are merged.

**Session events.** The relay keeps each session's events in order and sends
the head again, with growing waits, while the session's server is connected.
It gives up when the app refuses the event with a 4xx, when the server's
tunnel goes, or after a bounded time, and logs which. An app may then hear an
event twice, when its answer was lost; a session has one `reserved` and one
`released`, so the pair of session and event names it. The queue stays in
the relay's memory: a relay that crashes ends its sessions on the node, and
does not know which server held each to tell its app.

**Rollout progress** is read from what fleet control already keeps, with no
new state: per deployment, the instances on the current spec, those moving,
those waiting their turn, and those the rollout left behind after its 15
minutes.

**Errors from the browser.** Each app listens for `error` and
`unhandledrejection` on its window and sends a small report to its own
service: the console to fleet control, the sites to their region's pool. The
service logs it as an event, so it arrives where the operator already
collects logs, with no new store and no third party. The report holds the
app, its release, the page's route, the message and a shortened stack: no
token, no address query, no request body.

**Operators and the audit log.** Fleet control keeps named operators. The
audit log is a table written in the same transaction as the change it
records, as the pool's is.

**Agent upgrades** come in three steps: fleet control learns what each agent
runs; an agent learns to replace itself; fleet control decides when. The
agent reads its own container from Docker, pulls the image its signed state
names, renames itself aside, and starts the new image with its own settings,
volume and name. The new agent removes the old container once it holds its
tunnel; if the new one does not start, the old one takes its name back and
goes on. Fleet control names the new image only to a server it has taken out
of rotation and found idle, a quarter of the connected servers at a time, as
a deployment's rollout moves instances.

**Metrics** are served on a listener of each service's own, as the node
serves its own, so that no public address ever answers `/metrics`. **Traces**
go to the collector a service's config names, over OTLP/HTTP, and nowhere
when it names none.

**The config and events reference** comes last, when the work above has
added its settings and events, with a check in `make docs` that every
setting a binary reads and every event it logs at warning or above is in the
tables.

## Decision log

- **2026-11-18. The node's keys move; its database stays.** The reader must
  run as the node's user and mount the folder that holds the payments
  database, so the only way to keep the keystore from it is a second volume.
  Either the database or the keys could move. The database holds tickets
  won and not yet redeemed, and moving it would mean an operator moving
  money by hand; the keys are put in place by a command in the guide, which
  changes by one line.
- **2026-11-18. An operator account is a name and a token, not a password or
  a mailed code.** The console is on `127.0.0.1` by default and fleet control
  has no mail. What an operator with a team lacks is a credential per person
  that can be withdrawn, and a record of who did what; a named token gives
  both, and the CLI already signs in with a token. The token in the config
  file stays as the owner's. Rejected: passwords (a second kind of secret to
  store and reset, for the same result), and mailed codes as the pool has
  (mail settings for an operator who runs no pool). Roles are left out: every
  named operator may do everything but change operators.
- **2026-11-18. Browser errors go to our own services' logs.** A hosted
  error tracker would send members' and operators' pages to a third party
  and add a script the sites' content policy forbids. Rejected too: a table
  of errors with a page to read them, since the operator already reads logs.
- **2026-11-18. The error endpoints take no token.** A page fails before
  sign-in as well as after, and the public site has no sign-in. So each
  endpoint bounds a report's size and takes a few a minute, and logs only
  fields of fixed length.
- **2026-11-18. An agent replaces its own container; nothing else on the
  server does it.** A second, updater container (as Watchtower is) would be
  one more thing for a member to run and trust. The agent already holds the
  Docker socket and already runs what fleet control signs, so naming its own
  image in the same signed document trusts the operator no further.
- **2026-11-18. Agents move only when idle.** Replacing an agent drops its
  tunnel, which ends the sessions on its server. Rejected: letting each
  agent pick its moment, since only fleet control can keep new sessions off
  a server while it waits.
- **2026-11-18. Prometheus's client for metrics; OpenTelemetry's SDK and its
  OTLP/HTTP exporter for traces.** The node serves Prometheus metrics, so an
  operator scrapes ours the same way, and the pool's module already carries
  both libraries through go-ethereum. Each enters through a provider, as
  logging does.
- **2026-11-18. The node starts no trace, so the relay does.** The pinned
  node neither creates nor continues a `traceparent`; it passes a customer's
  through. A trace therefore begins at the customer's gateway, or at the
  relay.

## Surprises

- **2026-11-18. OpenTelemetry's exporter is heavier than what it sends.**
  The decision above named OpenTelemetry's SDK and its OTLP/HTTP exporter.
  Adding them brought gRPC, grpc-gateway and Google's API protobufs into
  the module, to post what is a small JSON document, and the first `go get`
  did not resolve without pinning them by hand. OTLP over HTTP has a JSON
  encoding, and trace context is one header. So the tracer is ours: a
  provider of under three hundred lines that records a span per request,
  reads and writes `traceparent`, and posts OTLP's JSON. It changed
  `lfm-eu8.14` only. What we give up: sampling rules, spans inside a
  request, and whatever the SDK would have added later. Jaeger 2.22 took a
  span in the tracer's shape by hand and gave it back whole.
- **2026-11-18. A quarter of one server is the only server.** The install
  test's first upgrade lost a customer's request: after the relay started
  again its servers came back one by one, and fleet control took out the
  first one back. The plan of agent moves now never takes a server that
  alone serves a deployment others run (`lfm-eu8.3`).
- **2026-11-18. A test of mine failed under load.** One test of the
  session-event retry waited on the wrong thing, and failed once in about
  twelve runs of `make check` (`lfm-eu8.16`).

## Outcome

Done on 2026-11-18, in eighteen pull requests. Each gap the purpose names is
closed:

- **Every service says how it is doing.** All five serve metrics on a
  listener of their own (`lfm-eu8.12`, `lfm-eu8.13`); fleet control, the
  relay, the agent and the pool send traces to a collector, and a
  customer's trace crosses the relay and the tunnel to the app
  (`lfm-eu8.14`). `deploy/CONFIG.md` lists every setting and
  `docs/EVENTS.md` every event logged as a warning or an error, and
  `make docs` holds both to the code (`lfm-vrn`).
- **The console is enough to run a fleet.** It shows each server's test
  results (#138) and each rollout's progress (#139); each operator signs in
  with a token of their own (#142); fleet control records who changed what,
  in the change's own transaction (#143); and the console's errors reach
  fleet control's log (#140), the sites' the pool's (#141).
- **An app hears of its sessions.** An event it did not take is sent again
  for ten minutes, in order (#137).
- **Agents follow the release.** Fleet control shows what each agent runs
  (#144), an agent replaces itself with the image its signed state names
  (`lfm-eu8.2`), and fleet control moves them a quarter at a time, idle
  first (`lfm-eu8.3`). The install's test upgrades with one command and no
  customer request fails.
- **The reader cannot read the node's keys** (#135).

Three things turned out differently, each in Surprises above: the tracer
is our own, not OpenTelemetry's SDK; a plan that moves a quarter of the
servers took the only one serving; and a test of the retry failed under
load.

Open threads, each a bead or noted here:

- **An operator account is a name and a token.** No passwords, no mailed
  codes, no roles: every named operator does everything but change
  operators. The audit log is never trimmed and nothing exports it.
- **A deployment's rollout has the fault the agents' moves had**: it can
  take out the only instance serving (`lfm-3hb`).
- **Traces are checked without a collector.** A test follows one trace
  through the relay and a real tunnel; Jaeger took a span by hand. No test
  runs with a collector, and the tracer has no sampling of its own.
- **An agent's metrics are read by no contract test**, and an agent that
  does not say what it runs, as one from `v0.1.0` does not, is upgraded by
  hand.
- **A site reports its errors to its first region's pool** only.
- **Session events still wait in the relay's memory**: a relay that stops
  loses them, and does not know which server to tell.
- **The two references' rows are checked for existing, not for being
  right.**
- What the operator set aside until this was done is unchanged: a real live
  runner, arm64 images, the fallback media path for desired-state apps
  (`lfm-ltz`), the scaling stages, the standard's v0.3.0 (`lfm-ale`), the
  standalone redeemer (`lfm-dqi`), the heartbeat's `seq` (`lfm-s91`) and
  GPU-model grouping (`lfm-epy`).
