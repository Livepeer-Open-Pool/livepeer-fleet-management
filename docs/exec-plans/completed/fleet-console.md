# Fleet console and CLI

Epic: `lfm-qrh`. Roadmap step 5. Closed 2026-11-07.

## Purpose

When this is done, an operator without a pool runs a fleet from a browser or a
terminal: they add a server and see its credential once, define a deployment
and its price, watch the instance enter rotation, and read what each server and
deployment earned, by hour and by day. Everything goes through the Control API;
the console and the CLI are its clients and hold no state of their own.

## Context

- [An operator's fleet](../../product-specs/operator-fleet.md): the journey
  and acceptance criteria. "Every console action is also possible through the
  CLI and the Control API."
- [Frontend](../../FRONTEND.md): Gyral, Zod at the boundary, strict
  TypeScript, modern CSS, semantic HTML, `/config.json`, bearer tokens in
  browser storage, a Content-Security-Policy. The console is the first web app;
  `web/packages/contracts` already generates its Zod schemas.
- [The Fleet Manager design](../../design-docs/fleet-manager.md#the-hot-path):
  relays meter usage (a session from `reserved` to `released`, single-shot
  requests per instance per minute) into an outbox, delivered at least once to
  fleet control's numbered usage log, which the pool reads by number.
- [Settlement](../../design-docs/settlement.md#the-weights-usage-value): how a
  record's value is computed, in exact decimals. The contracts `UsageRecord`,
  `UsageFeedEntry`, `UsageFeedPage` and `GET /v1/usage` exist; nothing writes
  usage yet.
- [Fleet control](../completed/fleet-control.md): what the Control API already
  does.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| Fleet control keeps the usage log | `lfm-qrh.1` | — |
| Relays meter usage and deliver it | `lfm-qrh.7` | `lfm-qrh.1` |
| Usage summaries for the operator | `lfm-qrh.2` | `lfm-qrh.1`, `lfm-qrh.7` |
| The fleet CLI | `lfm-qrh.3` | `lfm-qrh.2` |
| The fleet console: sign-in and servers | `lfm-qrh.4` | — |
| The fleet console: deployments, prices and tests | `lfm-qrh.5` | `lfm-qrh.4` |
| The fleet console: usage | `lfm-qrh.6` | `lfm-qrh.2`, `lfm-qrh.4` |
| Browser tests for the console against a real fleet control | `lfm-qrh.8` | `lfm-qrh.4` |

Usage comes first because the operator's journey ends with it, and the pool
(roadmap steps 6 and 7) reads the same log. The console's pages follow the
journey's order; the CLI wraps the same calls.

## Decision log

- **2026-11-07. Owners on servers.** A usage record names its server's owner
  (`owner_id`). Fleet control keeps one per server, `operator` unless the pool
  gives a member's reference, and relays copy it onto each record from their
  catalog, so a record says whose server served it at the time.
- **2026-11-07. A relay's outbox is a file, not a database**: records are
  appended to a JSON-lines file in the relay's state directory and removed once
  fleet control has taken them. A record's id makes delivery idempotent, so a
  relay that crashes between sending and removing sends it again, harmlessly.
- **2026-11-07. A deployment's mode and price unit pair** (`lfm-qrh.1`): a
  single-shot deployment is priced per request and a persistent one per hour,
  as usage values them; fleet control refuses any other pairing.
- **2026-11-07. How a relay meters** (`lfm-qrh.7`): by the node's own times
  for each session, `reserved` to `released`, at the price agreed at
  `reserved`. Single-shot requests count in the minute their release falls in,
  closed five seconds after the minute ends; a minute's record id names the
  relay, the instance, the minute and the price, so a server that moves to
  another relay, or a price that changes within the minute, never collides.
  Values are exact rationals, rounded down to 18 decimal places.
- **2026-11-07. Usage summaries are computed when asked** (`lfm-qrh.2`), from
  the records that ended in the range, summed exactly in Go: the log keeps
  each record's end in a fixed-width column, indexed, since relays write
  times with varying precision and text order must be time order. An hourly
  summary reaches 31 days and a daily one 366; precomputed totals wait until
  the log is large enough to need them.
- **2026-11-07. The console is one Gyral element in light DOM**
  (`lfm-qrh.4`): page-level content the document's stylesheet styles, its
  views split into pure functions and its reducers tested without a DOM. Each
  row's action is a form of its own, with its own in-flight state. Fleet
  control answers CORS for the origins in `console_origins` only, and never on
  relays' endpoints; the host serving the console sends its
  Content-Security-Policy, which Vite's dev and preview servers send too.
- **2026-11-07. The console signs in with an API token** for now, as the CLI
  does; operator accounts wait until more than one person runs a fleet.
- **2026-11-07. Each page is an element of its own** (`lfm-qrh.5`), which
  replaces the one element of `lfm-qrh.4` now that there is more than one
  page. The shell finds fleet control, signs the operator in, and shows the
  page its address names, with Gyral's router; it hands the page the session
  as a property, and the page tells the shell when fleet control stops
  knowing the token. Every page has an address, so the host serves the page
  at each.
- **2026-11-07. The deployment form follows fleet control's rules where it
  can** (`lfm-qrh.5`): the unit of the price is the mode's, so the form asks
  for the mode and the price only. A command is typed one argument a line and
  an environment one `NAME=value` a line; an empty argument, or a value over
  several lines, cannot be shown that way, so the form keeps it as it was and
  says to change it with the CLI. Anything else that does not hold, fleet
  control refuses, and the page shows its reason.
- **2026-11-07. A deployment's test is edited as JSON** (`lfm-qrh.5`): the
  document `fleet deployment test put` takes, starting from an example when
  there is none. Its lists of checks would need a form each; a test is written
  once per deployment, by someone reading the contract.
- **2026-11-07. The usage page asks in whole UTC days** (`lfm-qrh.6`), first
  to last, as the summaries count: by deployment, by day, over the last seven
  days until the operator chooses otherwise. Today comes from the clock, read
  once by a subscription, so the page's reducers stay pure. Totals over the
  range are summed in the browser, exactly, in integers of 10⁻¹⁸ dollars, from
  the rows fleet control sent. The rows download as a CSV file from a `data:`
  link, so the export needs neither a driver nor a request of its own.
- **2026-11-07. The console's browser tests use Playwright** (`lfm-qrh.8`),
  not Vitest's browser mode: they need the built console served with its
  policy by a server, and a fleet control on another origin, and Playwright
  starts both and stops them. They run one at a time against one fleet
  control, each test with ids of its own. Its Chromium is the one the pinned
  Playwright names; CI installs it with the libraries it needs.

## Surprises

- **2026-11-07.** SQLite's `INSERT OR IGNORE` with `AUTOINCREMENT` uses up a
  number even when it ignores the row, so the usage log checks for a record
  before adding it: readers get numbers without gaps.

## Outcome

Closed 2026-11-07, with roadmap step 5 done. Nine pull requests (#32 to #40)
let an operator without a pool run a fleet from a browser or a terminal,
through the Control API alone:

- **Usage.** Relays meter what their servers serve, at the price agreed when
  each session was reserved, and deliver it at least once from an outbox in
  their state directory. Fleet control keeps one copy per record id in a
  numbered log without gaps, which the pool will read by number, and sums it
  by server or deployment, by hour or day, exactly. A contract test follows a
  session through the node into the log, worth its time at its price.
- **The fleet CLI** covers deployments and their tests, servers, holds,
  retirement, credentials, the signing key and usage.
- **The fleet console** is a shell that signs the operator in with an API
  token and routes between three pages, each an element of its own: servers,
  with their instances, holds, credentials and retirement; deployments, with
  their prices, containers and tests; and usage, with totals and a CSV
  export. Model tests cover each page's reducers; browser tests in `make
  check` drive the built console against a real fleet control on another
  origin, and fail when CORS or its Content-Security-Policy blocks it.

Open threads, each a bead or noted here:

- Operators sign in with the API token; accounts wait until more than one
  person runs a fleet.
- The console shows each instance's rotation and the reason for it, but not
  its test results, which the API and the CLI give (`fleet server tests`),
  nor a rollout's progress.
- A command argument or environment value over several lines is edited with
  the CLI; the console keeps it as it was.
- The CSV export holds the summary's rows, not the records behind them; the
  usage log itself is `GET /v1/usage`.
