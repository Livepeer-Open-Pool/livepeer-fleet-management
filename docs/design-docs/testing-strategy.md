# Testing strategy

Status: accepted (2026-11-06).

Every behavior starts as a failing test (`skills/test-driven-development`).
Because `livepeer/node` is not ours, the tests that pin its behavior matter
most: they run against a released node image and are rerun before every
upgrade.

## Levels

| Level | Covers | Runs |
| --- | --- | --- |
| Unit | Session binding and tie-breaks, capacity grouping, usage values and per-minute sums, calendar windows, the payout rule, deduplication by id, parsing at every boundary | Every push |
| Contract with the node | A relay against the pinned node image, off-chain: registration with several apps, o2r events, the headers on proxied requests, the runner stop callback, capacity changes, restart with stable app ids | Every push, and before moving the pin |
| Contract with its database | The redemption reader against a database created by the pinned node's own migrations, with tickets in every redemption phase; refusal on an unknown migration | Every push, and before moving the pin |
| Contract between our parts | Generated Go and Zod types against example documents in `contracts/` | Every push |
| Faults | Every usage record delivered twice; a relay killed mid-session; a server dropped; the node restarted; `reserved` arriving after the first request | Every push |
| End to end | A devnet, a paid node, the agent's real image, a customer paying through a signer, a window closing and the member's address receiving exactly the payout | Nightly |
| Load | Requests per second and concurrent streams through one relay; QUIC against TCP 443 under packet loss; media through a relay against direct | On demand; sets the scaling triggers |
| Web | Gyral components without a DOM; pages in a browser; the public site's prerendered pages, checked for their titles, headings, canonical addresses, sitemap and 404 page | Every push |

The contract tests with the node live in `fleet/contracttest` and run with
`make contract`, with the agent's Docker driver against the real Docker
daemon (`fleet/internal/agent/store`). Each run starts its own Compose project
from `dev/compose.yaml` on free ports. So far they cover:

- registration, o2r events and the headers on proxied requests;
- a relay that fell behind on the o2r channel reading the events the node
  still holds, the newest among them;
- a request reaching an app only through an agent's tunnel, with capacity
  following the agent;
- each agent accepting the desired state fleet control signed for it, and one
  running its apps with Docker, which then serve requests through the node;
- a deployment's new spec reaching that server through a rollout;
- a server's owner starting the agent with the command fleet control gives
  with its credential, the image the release publishes, which then serves;
- the tunnel over QUIC, and its fallback to TCP;
- a relay killed and restarted;
- the runner stop callback releasing a session whose server left;
- a live session's app publishing media to the node over its public address,
  directly and through the tunnel, and apps told of their sessions' events;
- a session through the node becoming a usage record in fleet control's log;
- an instance entering rotation once its test passes, one whose test fails
  never entering it, and one held out of rotation taking its capacity off the
  node;
- a credential replaced in fleet control disconnecting its server at once;
- a retired server finishing its session before it is refused;
- a relay killed with a session open coming back to serve and booking the
  session's usage, and the node killed with one open, after which the relay
  registers again and ends the session's usage.

The faults row, fault by fault:

- **Every usage record delivered twice:** the pool's ledger against fleet
  control's usage log, below.
- **A relay killed mid-session:** "a relay killed mid-session comes back,
  books the session it lost, and serves".
- **A server dropped:** "a session whose server leaves is released on the
  node".
- **The node restarted:** "a node killed mid-session ends the session's usage,
  and the relay registers again". A node stopped cleanly releases its sessions
  itself; one that crashed does not, which is what the test does to it.
- **`reserved` arriving after the first request:** the node decides that
  order, so no test can force it on the pinned node; a relay unit test does
  (`TestReservedArrivingAfterTheFirstRequestKeepsTheSessionWhereItWent`).

The rest of the row arrives with the work that needs it.

The contract test with the node's database is in `pool/contracttest` and
runs with `make contract`: the pinned node image creates a payments database
with its own migrations, through `livepeer orchestrator redemptions`; the
redemption reader accepts exactly those migrations, reads the tickets settled
in it and delivers them to the pool's API, twice, as a restarted reader does,
and the ledger keeps each once, in its window, and none from before the pool
counts. With usage booked beside them, the week closes into the batch the
settlement rule gives. Unit tests build the same
database from verbatim copies of the node's migration files, checked against
the checksums the node records. Tickets in every redemption phase are in
it, and only settled ones reach the pool.

The pool's ledger is tested against fleet control's usage log in the same
package: `go build` makes a fleet control from the checkout, which starts with
an empty database. Usage enters as a relay delivers it, through the relay
endpoint, twice, and the ledger reads it as the pool does, a page of 500 at a
time through `GET /v1/usage`, stopped after the first page and started again.
Each record is booked once, in the window it ended in, and none from before
the pool counts, so the test fails if the pool's reading of the log and fleet
control's answers drift apart. Fleet control needs no servers for this: it
keeps the owner each relay writes into a record.

The fleet console's browser tests live in `web/apps/fleet-console/e2e` and
run with `make web-browser`. Playwright drives Chromium through the built
console, served by `vite preview` with the policy a host sends, against a
fleet control built from the checkout and started with an empty database, on
another origin. So the console reaches fleet control only if CORS and its
Content-Security-Policy allow it, and a test fails on a script error or on any
request the browser blocks. Usage enters as a relay delivers it, through the
relay endpoint; the path from a request through the node to the usage log is
the contract test's.

The member journey runs in `web/journey` with `make journey`: both of the
pool's sites in one test, against two regions built from the checkout and
anvil in Docker, from Alice's application to her payment, which the test
reads on chain. Each site's own tests seed what they start from; the journey
starts from nothing but deployments and terms.

The end-to-end run is `make devnet`, which `.github/workflows/nightly.yml`
runs each night. It builds the devnet, Livepeer's contracts on anvil
(`dev/devnet`), and runs the stack on it with the node paid
(`fleet/contracttest`, tags `contract` and `devnet`):

- **The paid node.** A customer pays it through its signer; the node
  redeems every winning ticket on chain, and the pool books what the
  signer's deposit lost, once.
- **Alice's journey.** She applies to the pool through its API, signing with
  her wallet, and runs her server with the command her credential comes
  with, the agent's real image. A customer pays for requests her server
  serves. The pool closes the week by running its clock ahead, which it
  allows only on the local test chain, and the operator approves the
  payout. The test fails if her address receives a wei more or less than
  the settlement rule gives from what the node redeemed.

`make load` (`tools/cmd/load`) measures the running local stack: requests
and sessions through one relay, QUIC against TCP under packet loss, and media
straight to the node against through a tunnel. It prints each measure with
the machine it ran on (`dev/README.md`, Load); the scaling stages and
RELIABILITY take their triggers and targets from what it measured.

## Rules

- **Test lists first.** A bead's work starts from a written list of behaviors.
- **Real dependencies at the edges.** Contract tests use the real node image and
  real SQLite files, never a hand-written imitation of the node.
- **Fakes we own carry a contract test.** A fake relay, node or clock used in
  unit tests is checked against the real one by a contract test.
- **No sleeping for time.** Clocks are injected; tests advance them.
- **Every bug gets a regression test** that fails on the defective code.
- **Money is exact in tests too:** amounts compared as integers or exact
  decimals, never floats.

## What the old pool's tests become

The go-livepeer pool's Go tests port with the code they cover
([carry-over](carry-over.md)). Its web end-to-end tests become the acceptance
specs for the Gyral sites: each spec is rewritten against the new apps, not
copied.
