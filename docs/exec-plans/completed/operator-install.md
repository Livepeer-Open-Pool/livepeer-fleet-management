# An operator installs the Fleet Manager

Epic: `lfm-yp9`. Roadmap step 9.

## Purpose

When this is done, an orchestrator with no pool can install the Fleet Manager
beside an unchanged `livepeer/node` from published images, by following one
guide and one example Compose file, and Dana's journey in
[An operator's fleet](../../product-specs/operator-fleet.md) passes against
what the guide installs:

- **Published.** A version tag publishes every image and binary the guide
  names: fleet control, the relay, the console, the agent and the `fleet`
  CLI.
- **Installable.** `deploy/` holds a Compose file for the orchestrator's host
  and its configs, and `deploy/README.md` says what faces the internet, where
  each secret lives, and how the first server joins. A contract test installs
  from those files, so they cannot drift from the code.
- **Built to the spec.** Each of the operator spec's acceptance criteria names
  the test that covers it, including the one nothing does yet: an alert when
  usage drifts from what the node charged.

## Context

- [An operator's fleet](../../product-specs/operator-fleet.md): Dana's journey
  and its acceptance criteria. Status: specified.
- What an operator would run today: the node, fleet control and a relay on the
  node's host, the CLI or the console, and on each GPU server the one command
  fleet control gives with each credential. Only the agent's image has a
  release workflow, and no tag has been pushed.
- The only complete configuration is `dev/compose.yaml`: self-signed
  certificates and a plain `ws://` tunnel, built for one worktree.
- [Media path, tunnel transport](../../design-docs/media-path.md#tunnel-transport):
  QUIC always runs TLS, and the agent checks the relay's certificate against
  `relay_ca_file` or the system's roots. The command fleet control gives sets
  no `relay_ca_file`.
- [SECURITY](../../SECURITY.md): the node's public address serves HTTPS from
  the operator's reverse proxy; secrets come from files.
- [FRONTEND, the fleet console](../../FRONTEND.md#the-fleet-console): what a
  host serving the built console must do.
- [The node's metrics](../../references/livepeer-node/metrics.md): charges per
  app (`payment_billed_seconds_total`, `payment_fixed_charges_total`), labelled
  with `app_id` and `runner_id`.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| This plan | `lfm-yp9.1` | — |
| Agents trust a relay's QUIC certificate from the command fleet control gives | `lfm-yp9.2` | — |
| A console image: the built console, served as FRONTEND says | `lfm-yp9.3` | — |
| The relay alerts when its usage drifts from what the node charged | `lfm-yp9.4` | — |
| The fleet CLI does what the console does, and shows the agent command | `lfm-yp9.8` | — |
| The operator's install: an example Compose file and a guide | `lfm-yp9.5` | `.2`, `.3`, `.8` |
| The release publishes every image and binary the guide names | `lfm-yp9.6` | `.5` |
| Dana's journey, built: each acceptance criterion tested | `lfm-yp9.7` | `.4`, `.5`, `.8` |

**The host's shape.** One host runs the node, fleet control, one relay, the
console, and Caddy, which holds TCP 443 and 80 and gets certificates from an
ACME issuer for two public names: the node's (runner callbacks and media)
and the relay's (the WebSocket tunnel, proxied to the relay's plain
listener). The relay takes QUIC itself on UDP 443, with Caddy's HTTP/3 turned
off. Fleet control's API and the console listen on localhost only; the guide
says how to reach them over SSH, and how to publish them through Caddy for an
operator who wants to.

**Trusting QUIC.** Caddy's certificates live in Caddy's storage, owned by
its user, and are renewed every few weeks, so the relay cannot borrow them
for QUIC. Instead the relay's QUIC certificate is one the operator makes once,
and fleet control's agent config names it (`relay_ca_file`): the command each
credential comes with carries it, as it carries fleet control's public key,
and the agent trusts it beside the system's roots. The WebSocket still
verifies by public roots, through Caddy.

**The console's image** serves the built console as FRONTEND says, taking
fleet control's URL from its environment, as a non-root user.

**The drift alert.** The relay reads the node's metrics and, per
registration, compares what the node charged with what the relay metered over
the same span. A drift beyond one payment interval per session logs
`usage_drift`, which RELIABILITY says how to alert on. A counter that falls
is a restart, not drift.

**The CLI catches up with the console.** The spec says every console action
is also possible through the CLI. Capping an instance, the files tests
upload, and usage as CSV are not yet, and `fleet server add` prints the
credential without the command that starts the agent, which the guide's
first server needs.

**The install's test** starts `deploy/compose.yaml` with images built from the
checkout, swaps the ACME issuer for Caddy's internal one, adds a deployment
and a server with the CLI as the guide does, runs the command fleet control
gives on a server container, and sends a request through the node to the
server's app.

**The release** builds each image from its Dockerfile on a version tag, and
attaches the CLI's binaries with their SHA-256 sums. A structure test fails
when `deploy/compose.yaml` names an image of ours the release does not
publish.

## Decision log

- **2026-11-08. One host, Caddy in front** (`lfm-yp9`). Stage 1 is one node
  with fleet control and one relay; the example puts them on the node's host.
  The node's public address needs a certificate apps trust, and the TCP
  fallback must be on 443, so something terminates TLS on 443 for two names;
  Caddy does that with automatic certificates and no plugins. Rejected:
  leaving the reverse proxy to the operator, which leaves the guide unable to
  test what it describes.
- **2026-11-08. The relay's QUIC certificate travels with the command**
  (`lfm-yp9.2`). Rejected: giving the relay Caddy's certificate files, which
  belong to Caddy's user and are renewed under it; and a publicly signed
  certificate for QUIC, which needs TCP 443 or 80 free for its challenge on a
  host where Caddy holds both.
- **2026-11-08. Admin surfaces stay off the internet by default.** Fleet
  control's API takes a bearer token that controls every price and server.
  The example binds it and the console to localhost; publishing them is the
  operator's choice, described in the guide.
- **2026-11-08. Images for linux/amd64.** The orchestrator hosts and GPU
  servers we know of are amd64. arm64 waits for an operator who needs it.
- **2026-11-08. The scaling table's stage 1 said fleet control and the relay
  run in one process.** They are two binaries, each its own container in the
  local stack; the table now says so.

## Questions to answer first

Each is answered in the bead that needs it, and recorded here:

- What "one payment interval" is for a live session and for a single-shot
  one, read from the pinned node, and whether the node's charge counters
  and the relay's usage records measure the same thing (`lfm-yp9.4`).
  Answered from the node's source at `d5af6f1`: it charges every paid live
  session once a second (`ChargePaidSessions`), in whole seconds since its
  last charge, from when the session is paid for, and a single-shot request
  once, as it proxies it. Its counters carry the app's id and the runner's,
  which are the relay's own. So a live session's charge trails what the relay
  meters by under two seconds, and single-shot requests differ only by those
  under way.
- Which of the operator spec's journey steps and criteria existing tests
  already cover (`lfm-yp9.7`). Mapped on 2026-11-08: a failing instance never
  entering rotation, adding, changing and retiring servers, and usage by hour
  and day are covered. Not covered: the drift alert (`lfm-yp9.4`); the CLI's
  missing actions (`lfm-yp9.8`); a server losing its network, which the
  contract tests stand in for by stopping its agent cleanly; a server trying
  to change a price; a price changed mid-session, checked against what the
  node charges. The spec's "at once" for a lost server is really the
  tunnel's keepalive, about 15 s on QUIC and 20 s on TCP, and its deployment
  has no model or revision field of its own. `lfm-yp9.7` tests or restates
  each.

## Surprises

- **A server that loses its network is not noticed at once** (`lfm-yp9.7`).
  The operator spec said so, but a silent cut sends nothing: the relay learns
  it at QUIC's 15 s idle timeout, and the node released the session 20 s after
  the cut in the contract test that now cuts one. Only a server stopped cleanly
  is noticed at once. The spec and RELIABILITY now say so.
- **The operator spec's deployment named a model and its revision**, which no
  deployment has: the model goes in the container's command. The spec now
  says that.

## Outcome

Closed 2026-11-08, with roadmap step 9 done, and with it the roadmap. Eight
pull requests of the epic's own (#105 to #112) made the three claims and
tested them:

- **Installable.** `deploy/` installs the Fleet Manager on an orchestrator's
  host: the pinned node, fleet control, one relay, the console, and Caddy,
  which holds TCP 443 and 80 for the node's public address and the relay's
  WebSocket tunnel. The relay takes QUIC on UDP 443 itself, with a
  certificate the agent command carries (#106). Fleet control's API and the
  console listen on localhost. `deploy/README.md` walks an operator from an
  empty host to a first server in rotation. `TestAnOperatorInstallsFromTheExample`
  installs from those files on every pull request, with this checkout's
  images under the release's names, and serves a request through the node's
  public address from two servers, one over QUIC and one through Caddy's
  WebSocket.
- **Published.** A version tag builds and pushes the agent's, fleet
  control's, the relay's and the console's images (#107 added the console's),
  and attaches the fleet CLI for Linux and macOS, amd64 and arm64, with their
  SHA-256 sums (#111). `tools/release` fails when the install names an image
  the release does not publish.
- **Built to the spec.** The operator spec is built (#112): each journey step
  and acceptance criterion names its test. The CLI does what the console does
  (#108). A relay beside a node that charges reconciles its usage with the
  node's charges every minute and warns of drift (#109), which the nightly
  devnet run checks against a paid node. A server that loses its network is
  released once its tunnel goes quiet, measured at 20 s, and only relays,
  with the node's secret, can register an app or a price.

Open threads, each a bead or noted here:

- No tag has been pushed, so the release workflow has not run. The first
  tag's packages start private; each must be made public before an operator
  can pull it.
- The install's test stands Caddy's own authority in for Let's Encrypt; a
  certificate from an ACME issuer is first seen on a real host.
- Images are linux/amd64 only.
- A running agent keeps the image it started with; moving it to a new release
  takes a new credential and its command.
- The relay's QUIC certificate is pinned in every agent command, so replacing
  it means starting every agent again, as losing fleet control's signing key
  does.
- The relay still has no metrics or traces of its own, and nothing reports
  the console's or the sites' own errors.
- The node's pin moves to a release with multi-app registration once one is
  out (`lfm-10z`).
