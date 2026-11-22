# Architecture

This is the map of the system: its parts, where their code lives, and the rules
that hold everywhere. The reasoning behind it is in
[`docs/design-docs/`](docs/design-docs/index.md); start with
[the Fleet Manager design](docs/design-docs/fleet-manager.md).

## Bird's-eye view

A Livepeer orchestrator running `livepeer/node` reaches the apps it sells
through URLs it dials. Its GPU servers would normally need public addresses or
static entries in its configuration. This repository removes both needs, without
changing the node:

- **GPU servers dial out.** A fleet agent on each server opens one tunnel to a
  **relay**. Servers open no ports and need no DNS.
- **Relays are the node's runners.** Each relay registers the deployments of the
  servers connected to it, at the operator's prices, and is the `runner_url` the
  node dials. It routes each session to one server and meters what it was worth.
- **Fleet control** holds what must survive a restart: servers, credentials,
  deployments, prices, rotation, tests and usage. Operators drive it through the
  Control API, a CLI and the fleet console.
- **Open Pool** is optional. It adds applicants, members, terms, trust policy,
  and payouts: each 7-day window, members are paid a share of what the node
  redeemed, in proportion to the usage their servers served.

```mermaid
flowchart LR
  customer["Customer gateway and signer"] -->|"HTTPS: reserve, pay, requests, media"| node["livepeer/node (unchanged)"]
  node -->|"requests to runner_url, o2r events"| relay["Relays 1..N"]
  relay -->|"heartbeat: apps, capacity, prices"| node
  agent["Fleet agent on a GPU server"] ---|"tunnel opened by the server"| relay
  agent --> app["App container"]
  app -->|"callbacks and live-video media, outbound HTTPS"| node
  relay -->|"usage, reports"| control["Fleet control"]
  control -->|"config"| relay
  control -->|"usage feed"| pool["Pool service (pool operators)"]
  pool -->|"commands"| control
  reader["Redemption reader"] -->|"read-only"| db[("node payments.sqlite")]
  reader -->|"pot"| pool
```

## Parts and their language

| Part | Owns | Relationship |
| --- | --- | --- |
| Fleet Manager (`fleet/`) | Servers, credentials, deployments, prices, rotation, sessions in flight, usage | Adapts to `livepeer/node` at the relays; offers the Control API and the usage feed |
| Pool (`pool/`) | Applicants, members, terms, trust policy, ledger, payouts, public pages | A client of the Control API; reads the node's redemptions through a guarded reader |
| `livepeer/node` | Registration, sessions, payments, ticket redemption | Upstream and unchanged |
| Live runner standard | Capabilities, the registration envelope, wire profiles | Relays pass each deployment's envelope through to the node |

Each part keeps its own words. "Runner" is the node's word for whoever registers
apps, which here is a relay. One app on one server is an **instance**. The full
glossary is in the [Fleet Manager design](docs/design-docs/fleet-manager.md#language).

## Code map

| Path | What it is | Status |
| --- | --- | --- |
| `fleet/cmd/fleet-control` | Fleet control: Control API, database, test scheduler, usage log | started: deployments, their tests and the files tests upload, servers, credentials, each instance's rotation and its cap on sessions, rollouts of new specs, retiring servers, instances leaving a server, and the usage log through the Control API, on SQLite; relays follow it, test the instances connected to them, fetching the files a test uploads, count only instances in rotation and report the servers connected to them; agents never call it: relays carry them the desired state it signs |
| `fleet/internal/control` | Fleet control's domain: its values, config, SQLite store and migrations, service, and the Control API's handlers | exists |
| `fleet/internal/desired` | A server's desired state: its Docker Compose file, generated, checked against the agent's allowlist, and signed. Fleet control and the agent both import it | exists: fleet control signs it, relays carry it, agents verify, keep and run it |
| `fleet/internal/apptest` | A deployment's test: the request, the checks on its answer, and its contract shape. Fleet control and relays both import it | exists |
| `fleet/cmd/fleet-relay` | A relay: tunnel endpoint, registrar, session router, runner endpoint, tester, usage outbox | exists: registrar, tunnel endpoint, session router, runner endpoint, tester, session log and usage outbox; beside a node that charges, it reconciles its usage with the node's charges and warns of drift |
| `fleet/internal/node` | `livepeer/node`'s language and a client for it: the runner heartbeat, unregistering, the o2r channel | exists |
| `fleet/internal/relay` | The relay's domain: deployments and servers, config, the registrar, the table of connected servers and bound sessions, the runner and tunnel endpoints | exists |
| `fleet/internal/providers/logging` | The JSON logger every fleet component takes | exists |
| `fleet/internal/providers/metrics` | A service's metrics in Prometheus's text format, on a listener of its own | exists; fleet control, the relay and the agent use it. `pool/internal/providers/metrics` is the pool's own copy, as its logger is |
| `fleet/internal/providers/tracing` | A span for each request a service serves, in its caller's trace, sent to a collector over OTLP/HTTP as JSON | exists; fleet control, the relay and the agent use it. `pool/internal/providers/tracing` is the pool's own copy |
| `fleet/internal/providers/tunnel` | The tunnel a server opens to its relay: QUIC, or yamux streams over a WebSocket on TCP 443 | exists |
| `fleet/contracttest` | Fleet components against the pinned node image (`make contract`, needs Docker) | exists |
| `fleet/cmd/fleet-agent` | The agent on each GPU server, published on each version tag as `registry.livepeer.tools/livepeer-open-pool/fleet-agent` | started from its environment by the one command fleet control gives with each credential, or from a JSON config; keeps its tunnel open, verifies and keeps the desired state fleet control signs for it, and, given a Compose project, runs it with Docker Compose and routes to its apps; a deployment its config names still goes there |
| `fleet/internal/agent` | The agent's domain: its apps, config, the tunnel loop with backoff, and routing the relay's requests to apps | exists |
| `fleet/cmd/fleet` | The operator's CLI | exists: everything the console does: deployments, their tests and the files tests upload, servers, holds, caps, retirement, credentials with the agent's command, the signing key, and usage, as a table, JSON or the console's CSV |
| `fleet/internal/cli` | The CLI's commands and its Control API client | exists |
| `fleet/internal/money` | Money as the Fleet Manager counts it: US dollars as exact rationals, written as decimal strings | exists |
| `pool/cmd/pool` | The pool service and its API | started: keeps the ledger of usage, read from fleet control's usage log, and of redemptions, which the reader delivers to its API (`contracts/openapi/pool-api.yaml`); closes each week into its batch, and answers the operator its windows and batches; signs members in with their wallet and the operator with a mailed code; keeps the terms of service; takes applications signed with them, and on approval registers the member's servers with fleet control; shows members their servers as fleet control sees them, issues each server's credential through it, takes members' requests for more servers, changes what a member's server runs, and caps its instances, for the operator, and retires a member's server for the operator or the member; keeps the settings the operator changes, and the audit log of every operator action; forwards the operator's fleet calls from the admin site to fleet control; tells anyone the region's terms of payout, its deployments and prices, and its leaderboard; makes each closed week's payout, which the operator approves, and sends approved payouts from the payout wallet, each payment once |
| `pool/internal/ledger` | The ledger's domain: payout windows, the usage and redemptions booked in them, closing each window into its batch by the settlement rule, reading fleet control's usage log, and the pool's API | exists |
| `pool/internal/signin` | Signing in: Sign-In with Ethereum for members and applicants, a code mailed to the operator, and the pool's API for both | exists |
| `pool/internal/people` | The pool's people, in the pool's database beside the ledger: the terms of service, read by anyone and published by the operator; applications, which a wallet signs over the terms in force and its servers; members, made by approval, whose servers the pool registers with fleet control as `member:<id>` through the Control API, reads back from it for the member, and issues credentials for; members' requests for more servers; and bans, which hold a member's instances out of rotation and replace their credentials | started |
| `pool/internal/payouts` | The pool's payouts: each closed week's batch made into a payout, one line per member paid, to their sign-in address; the operator's choices of lines and approval, with bans checked when it approves; the payout wallet, which sends each payment once, keeping each transaction before it is broadcast; and each member's earnings, week by week, read from the ledger and the payouts | exists |
| `pool/internal/forwarding` | The operator's fleet calls from the admin site, under `/fleet/`, forwarded to fleet control's servers, deployments, the files tests upload, usage and signing key with the pool's own operator token, except a call that would retire or remove a member's server or change what it runs; changes audited | exists |
| `pool/internal/public` | What the pool tells anyone, without a sign-in: the region's terms of payout, the deployments its fleet serves with their prices and servers in rotation, and the leaderboard of active members by what the closed weeks pay them | exists |
| `pool/internal/settings` | The pool's settings that change what it pays: the commission, which the ledger reads at each close, and whether batches need approval. Config gives their first values; the operator changes them through the API, which also serves the audit log | exists |
| `pool/internal/providers/database` | The pool's database, opened once: one SQLite file that every store keeps its tables in, with one connection all of them write through, so writers take their turns, and a pool of connections that only read | exists |
| `pool/internal/providers/audit` | The audit log: the one table every domain writes, each entry in the transaction that makes its change, through a hook its store runs; and reading it, a page at a time | exists |
| `pool/internal/providers/session` | The pool's session tokens: who signed in, in which role, until when; and the gate that tells the operator, by session or API token, and a wallet from anyone else | exists |
| `pool/internal/providers/mail` | Mail to the operator, through a Resend-compatible API | exists |
| `pool/internal/providers/cors` | Lets the sites the config lists call the pool's API from a browser | exists |
| `pool/internal/providers/configfile` | Splits the pool service's config into the sections its parts read | exists |
| `pool/internal/providers/clock` | The pool's one clock: the real one, or, on the local test chain only, the real one moved ahead by `clock_offset`, so a test stack closes a week without waiting for it | exists |
| `pool/cmd/openpool` | The operator's pool CLI | exists: payout weeks and their batches; terms; applications, requests for servers, members, what their servers run, their retirement and bans; payouts, their lines, approval and retries, and the payout wallet; the settings and the audit log |
| `pool/internal/cli` | The pool CLI's commands and its pool API client | exists |
| `pool/contracttest` | The pool's parts against the pinned node's own payments database (needs Docker) and against a fleet control built from the checkout (`make contract`) | exists |
| `pool/cmd/pool-redemption-reader` | Reads settled tickets from the node's database | exists: reads them read-only, delivers them to the pool's ledger, and stops on migrations it was not tested against |
| `pool/internal/redemption` | The reader's domain: the node's payments database, the migration guard and the polling | exists |
| `contracts/` | Go module: the schemas, the Control API (OpenAPI), examples, and the generated Go types | exists |
| `web/packages/contracts` | `@lfm/contracts`: the generated Zod schemas | exists |
| `web/packages/fleet-pages` | `@lfm/fleet-pages`: the fleet's servers, deployments with the files their tests upload, and usage pages, each a component on the Control API, shown by the fleet console and the pool's admin site | exists |
| `web/apps/fleet-console` | The operator's fleet console | started: sign-in; servers, with their instances, what they run, holds, caps, credentials and retirement; deployments, with their prices, containers and tests, and the files tests upload; usage, by server or deployment, by hour or day; its image (`dev/console.Dockerfile`) serves it as `docs/FRONTEND.md` says |
| `web/apps/admin` | The pool operator's site, across every region | started: sign-in with a mailed code; each region's health and what waits; applications and requests for servers, approved with their deployments or turned down; members, what their servers run and the caps on it, their retirement and bans; payouts, approved line by line, and the payout wallet; terms, settings and the audit log; the fleet pages, through each region's pool |
| `web/apps/member` | Open Pool's site for applicants and members, across every region | started: sign-in with the wallet; where the member stands in each region; applying with the terms signed; servers as the fleet sees them, credentials shown once with the agent's command, and asking for more; earnings week by week |
| `web/packages/error-reports` | `@lfm/error-reports`: what a web app does about its own errors: it reports each to its service, which logs it | exists; the fleet console and the pool's three sites use it |
| `web/packages/regions` | `@lfm/regions`: the pool's sites' regions, every region asked at once and its answer shown under its name, and a change made in several regions | exists |
| `web/packages/test-regions` | `@lfm/test-regions`: the sites' browser tests' two regions, each a pool and a fleet control built from the checkout, seeded, with a mail API, outages and crashes, and a wallet that signs and keeps its key in a keystore | exists |
| `web/journey` | `@lfm/journey`: the member journey through the member and admin sites, paid on a dev chain | exists |
| `web/apps/marketing` | Open Pool's public site, prerendered | started: what the pool is and how it works; each region's terms of payout, deployments and prices, leaderboard and terms, live; connecting a server; joining through the member site |
| `tools/archlint`, `tools/cmd/archlint` | The layers, logging and filesize analyzers | exists |
| `tools/docscheck`, `tools/cmd/docscheck` | The knowledge-base checks | exists |
| `tools/contractgen`, `tools/cmd/contractgen` | `make generate`: the Go types and Zod schemas, from `contracts/schemas` | exists |
| `tools/structure` | Module and layout checks, run as tests | exists |
| `tools/release` | Checks that a version tag publishes every image the operator's install names, run as a test | exists |
| `dev/` | Boots the whole system per worktree, with logs, metrics and traces | exists |
| `deploy/` | The operator's install, from the release's images: the node, fleet control, a relay, the console and Caddy on the orchestrator's host (`compose.yaml`, `README.md`); laid over it, a region's pool and redemption reader (`pool.yaml`) and the pool's three sites (`sites.yaml`), with their guide (`POOL.md`); and the runbook for a region moving from the go-livepeer pool (`MOVING-FROM-THE-FORK.md`) | exists |
| `tools/devenv`, `tools/fakeapp` | Per-worktree ports, secrets and certificates; the stand-in app container, which also starts live sessions | exists |
| `tools/devseed` | Puts the local stack's deployments and servers into fleet control through the Control API, and writes each server's credential for its agent | exists |
| `tools/devnet` | The devnet image's test: anvil with Livepeer's protocol contracts from `dev/devnet`, read with the pinned node's own chain commands (`make devnet`) | exists |
| `tools/tlsproxy` | The local stack's stand-in for the HTTPS proxy in front of the node's public address | exists |
| `tools/load`, `tools/cmd/load` | `make load`: requests and sessions through one relay, QUIC against TCP under packet loss, and media straight to the node against through a tunnel, measured on the running local stack | exists |
| `fleet/contracttest` (`devnet` tag) | The devnet runs, nightly (`make devnet`): a customer pays the paid node through its signer and the pool books what it redeemed; Alice is paid her share; the node's charges are labelled as relays read them, and the relay finds no drift | exists |

`contracts/`, `fleet/`, `pool/` and `tools/` are separate Go modules in one
workspace (`go.work`). `fleet` and `pool` never require each other; they share
only what `contracts/` defines (see [contracts](docs/design-docs/contracts.md)).

## Invariants

These hold everywhere. Reviews protect them, and lints and tests enforce the
ones a machine can check.

1. `livepeer/node` is never changed, forked or patched.
2. Only relays register with the node, with the node's bootstrap credential.
   Servers never see that credential.
3. Every price the node sees comes from fleet control.
4. Servers accept no inbound connections. Every flow rides on a connection the
   server opened.
5. A relay forwards to a server only requests for sessions bound to it, and
   strips payment headers first.
6. The redemption reader never writes to the node's database, and refuses a
   schema version it was not tested against.
7. Every usage record and every redemption has an id, and receiving one twice
   changes nothing.
8. Data is parsed at the boundary where it enters, and passed inward only as
   typed values.
9. Money is never computed in floating point: wei are integers; USD values are
   decimal strings or exact rationals.

## Layers

Every domain in `fleet/` and `pool/` is split into the same layers, and code
depends only forward:

```text
types → config → store → service → runtime
            providers ──┘   (logging, the tunnel, sessions, mail, the audit log, the clock, the pool's database)
```

- **types**: values and their parsing. No I/O.
- **config**: the domain's settings, parsed once at start.
- **store**: persistence for this domain only.
- **service**: the domain's rules. Talks to the outside only through providers.
- **runtime**: HTTP handlers, workers and wiring.
- **providers**: the single entry for cross-cutting concerns.

The import rules, exactly:

- A layer imports only its own domain's lower layers, or its own layer.
- Across domains, only the other domain's `types` may be imported.
- Only `service` and `runtime` import providers, and providers import no domain.
- A domain folder holds only the five layers; nothing sits directly in a domain
  or directly in `internal/`.
- Commands (`cmd/`) and test files may import anything.

The web follows the same idea: generated API types and Zod schemas, then
services, then Gyral components.

## Enforcement

`make check` runs every check below, and CI runs `make check` on every push to
a branch, so on each pull request's branch and on main, on the operator's own
runners (`.github/workflows/ci.yml`). Each message names the rule broken and
how to fix it.

| Check | Enforces | Code |
| --- | --- | --- |
| `layers` | The import rules above | `tools/archlint/layers.go` |
| `logging` | Internal code logs through the `*slog.Logger` it is given: no `fmt.Print*`, `print` or the `log` package anywhere in an internal tree, and slog's global logger only in providers | `tools/archlint/logging.go` |
| `filesize` | At most 500 lines in a code file and 800 in a test file; generated files are exempt | `tools/archlint/filesize.go` |
| Structure tests | Module paths match their folders; `fleet` and `pool` never require each other; internal trees hold only domains, layers and providers; no workflow runs on a label such as `ubuntu-latest`, which GitHub moves to a newer image | `tools/structure` |
| The release | Every image of ours a Compose file in `deploy/` names, the agent's in fleet control's config included, is one `.github/workflows/release.yml` publishes, from a Dockerfile that is there; every CLI a guide in `deploy/` fetches from the release is one `make cli-binaries` builds, the fleet and openpool CLIs for each system the release ships, with their SHA-256 sums | `tools/release`, `Makefile` |
| Docs checks | Links and anchors resolve; design docs, specs, and active and completed plans are indexed, with statuses that match; active plans name their epic; `AGENTS.md` stays at 120 lines or fewer and names only real paths; every make command a doc gives names a real target, and `README.md` lists every target `make help` prints; `docs/EVENTS.md` has a row for every event the code logs as a warning or an error, and `deploy/CONFIG.md` one for every setting a config reads, and neither has a row for what the code no longer has | `tools/docscheck` |
| Generated contracts | The Go types and Zod schemas match `contracts/schemas` | `tools/contractgen` |
| Contract with the node | A relay registers with the pinned node image; the node lists its app once an agent connects, and proxies a request through relay and tunnel to an app only the agent can reach; each agent accepts the desired state fleet control signed for it, and one runs its apps with Docker, which serve requests through the node; a new spec reaches that server through a rollout; payment headers stop at the relay; the relay logs the session; a live session's app publishes media to the node over its public address, directly or, from a server with no route to the node, through its tunnel; an app is told when its session is reserved and released; a session through the node becomes a usage record in fleet control's log, worth its time at its price; a relay that fell behind on the node's events reads those the node still holds, the newest among them; an agent leaving removes the app, and the node releases its persistent sessions; a killed relay re-attaches; an instance enters rotation once its test passes, and one whose test fails never does; an instance held out of rotation takes its capacity off the node, and one capped takes only as many sessions as its cap; a credential replaced in fleet control disconnects its server at once; an instance taken off its server finishes its session and then goes; a retired server finishes its session and is then refused | `fleet/contracttest` |
| Contract with the node's database | The pinned node creates its payments database with its own migrations; the redemption reader accepts exactly those, by checksum, reads the tickets settled in it and delivers them to the pool's API, which books each once, in its window, and none from before the pool counts; of tickets whose redemption is in each phase the node's redeemer writes, or settled by a replacement transaction, only the settled ones arrive, each once, with the transaction that settled them; the week closes into the batch the settlement rule gives | `pool/contracttest` (`make contract`) |
| Contract with the payout chain | The pool, built from the checkout with a payout wallet, pays a member's approved line on anvil in Docker, which mines only when told: across a crash with the transaction unmined, a restart that finds it still unmined and sends it again, and a crash while the chain mines it, the member is paid exactly once, by one transaction | `pool/contracttest` (`make contract`) |
| Contract with fleet control's usage log | Usage a relay delivers twice to a fleet control built from the checkout is read by the pool's ledger a page at a time, with the pool restarted between pages, and booked once, each record in the window it ended in and none from before the pool counts | `pool/contracttest` (`make contract`) |
| Contract with Docker | The agent's Compose driver brings a file up, leaves running apps alone when applied again, removes the apps and networks a file drops, and joins and leaves its apps' networks | `fleet/internal/agent/store` (`make contract`) |
| Contract round trips | Go and Zod both accept every valid example unchanged and refuse every invalid one; the OpenAPI document is valid | `contracts/contracts_test.go`, `web/packages/contracts/test`, `tools/contractgen` |
| Web | `tsc`, the tests and the build of every web package (`make web-check`) | `web/` |
| The console in a browser | The built console, served with its Content-Security-Policy, reaches a real fleet control on another origin: it signs in, manages servers and deployments, uploads a file a test sends, and shows usage a relay delivered. A script error, or a request the browser blocks for CORS or the policy, fails the test | `web/apps/fleet-console/e2e` (`make web-browser`) |
| The operator's install | `deploy/compose.yaml`, with this checkout's images under the release's names, starts the node, fleet control, a relay, the console and Caddy; the fleet CLI adds a deployment and two servers, and each server runs the command its credential came with: one reaches the relay over QUIC, trusting the certificate the command carries, the other over the WebSocket through Caddy; a request through the node's public address reaches their app; the console names that fleet control | `fleet/contracttest` (`make contract`) |
| The pool's install | `deploy/compose.yaml` with `pool.yaml` and `sites.yaml` over it, chosen by `COMPOSE_FILE` as the guide says, with this checkout's images under the release's names: a wallet signs in and applies through the pool's public address; the operator signs in from the admin site's origin with a mailed code, and approves with `openpool`; the member's server runs the command its credential came with and serves a request through the node; the pool books that usage and a redemption the reader read from the node's database in the node's volume, where its container cannot reach a keystore put where the guide says; the payout wallet answers on its chain; each site is served at its name, listing the region | `pool/contracttest` (`make contract`) |
| The console's image | Built from `dev/console.Dockerfile`, it serves the console's page at each of its addresses, `/config.json` naming the fleet control `FLEET_API_URL` gives, and the Content-Security-Policy with that origin on all it serves, as an unprivileged user; it refuses to start when `FLEET_API_URL` is not an origin | `fleet/contracttest` (`make contract`) |
| The admin and member sites' images | Each built from `dev/site.Dockerfile`, it serves its site's page at each of the site's addresses, `/config.json` listing the regions `POOL_REGIONS` gives, and the Content-Security-Policy with every region's pool on all it serves, as an unprivileged user; it refuses to start when `POOL_REGIONS` is not a list of regions, each with an origin | `pool/contracttest` (`make contract`) |
| The public site's image | Built from `dev/public-site.Dockerfile`, it renders every page when it starts, with the regions, member site and origin its environment gives, and serves them with `/config.json`, the sitemap, the 404 page and the Content-Security-Policy with every region's pool, as an unprivileged user; it refuses to start without a config, or with a wrong one, naming the setting | `pool/contracttest` (`make contract`) |
| The admin site in a browser | The built site, served with its Content-Security-Policy, reaches two regions of pools and fleet controls built from the checkout, on other origins: the operator signs in with a mailed code, decides applications and requests, bans and lifts a ban, approves a payout line by line, publishes terms and saves settings, reads the audit log and holds an instance and uploads a file a test sends through the fleet pages; every link the pools mailed opens its page; with one region stopped, the site works in the other, says where a change was not made, and signs in through it. A script error, or a request the browser blocks for CORS or the policy, fails the test | `web/apps/admin/e2e` (`make web-browser`) |
| The member site in a browser | The built site, with a wallet in the browser holding a test key, reaches two regions built from the checkout: a member signs in with the wallet and sees where they stand; an applicant sees their application wait; a new applicant reads the region's terms and applies, signing the pool's text; a member sees their servers as the fleet does, takes a credential shown once with the agent's command, asks for another server, and reads their earnings; with one region stopped, the site shows the other and signs in through it. A script error, or a request the browser blocks, fails the test | `web/apps/member/e2e` (`make web-browser`) |
| The public site in a browser | The prerendered site, served as files with its policy, reaches two regions built from the checkout: it shows each region's terms of payout, its deployments with prices and servers in rotation, the leaderboard added up across regions, and the terms; a page reads with scripts off; questions open one at a time; an unknown address answers 404; with a region stopped, it shows the other and names the one that is down | `web/apps/marketing/e2e` (`make web-browser`) |
| The member journey in browsers | Both built sites, against two regions built from the checkout and anvil in Docker: Alice applies on the member site with her wallet; the operator follows the mailed link, signs in with a mailed code, approves her, and caps her server's chat at four sessions on her member page; she takes her server's credential; a relay reports last week's usage, a fifth of it hers; the operator approves the payout from its mailed link; the pool is killed while her payment is unmined; she is paid 0.085 ETH once, in the transaction it kept, which her earnings page and the payout's page link on the region's block explorer; the operator moves her server to another deployment on her member page, and her servers page shows it. A script error, or a request either browser blocks, fails the test | `web/journey` (`make journey`) |
| Formatting and vet | `gofmt` and `go vet` across every module | `Makefile` |
| Tidy modules | Each Go module's `go.mod` and `go.sum` are what `go mod tidy` writes for it alone, outside the workspace, as its image builds it | `Makefile` (`make tidy-check`) |

To change a rule, change its code, its tests and this table in the same pull
request.

## Cross-cutting concerns

- **Observability.** Structured logs (`log/slog`, fixed field names). Every
  service serves metrics, as the node does, on a listener of its own that
  its config names, and sends traces to the collector its config names,
  if it names one. Every
  worktree can boot its own local stack to query them. See
  [`docs/RELIABILITY.md`](docs/RELIABILITY.md).
- **Configuration.** Files and environment, parsed and validated at start.
  Services read secrets only from files; the agent's credential comes in the
  environment its start command sets, and the CLIs take a token from a file
  or the environment. See [`docs/SECURITY.md`](docs/SECURITY.md).
- **Time.** Domain code never reads the clock itself: the pool takes one from
  `providers/clock`, and fleet services take a `Now` function. Durations use monotonic
  time; ordering never relies on wall clocks across machines.
- **Errors.** Typed at the boundary, translated once at the runtime layer, never
  leaking a dependency's error text to a client.

## External dependencies

| Dependency | Pinned at | Why |
| --- | --- | --- |
| `livepeer/node` | v1.0.7, image `ghcr.io/livepeer/node:v1.0.7` | The orchestrator. The first release with multi-app registration |
| Live runner standard | v0.3.0 (`1b1914725913`) | The envelope relays pass through |
| Gyral | 0.3.10 | The web framework |
| `gorilla/websocket`, `hashicorp/yamux` | v1.5.3, v0.1.2 | The TCP 443 tunnel, as the go-livepeer pool ran it |
| `quic-go/quic-go` | v0.64.1 | The QUIC tunnel |
| `prometheus/client_golang` | v1.25.0 | Our services' metrics, in the format the node serves its own; the node's version |
| `modernc.org/sqlite` | v1.61.0 | Fleet control's and the pool's databases, and the reader's view of the node's, in pure Go |
| `ethereum/go-ethereum` | v1.17.10 | The pool's payout wallet, and wallet sign-in |
| Go; Node.js and pnpm | 1.27.1; 24 and 10.33.2 | The toolchains (`go.work`, `web/package.json`) |
| Playwright; Zod | 1.58.2; 4.6.7 | The browser tests; parsing in the web |
| Caddy | 2.11.7 | TLS in front of the install (`deploy/compose.yaml`) |

Copies of their documents are in [`docs/references/`](docs/references/index.md).
