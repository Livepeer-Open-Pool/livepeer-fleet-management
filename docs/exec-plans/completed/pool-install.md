# A pool operator installs Open Pool

Epic: `lfm-1qx`. Roadmap step 10.

## Purpose

When this is done, a pool's operator can install a region of Open Pool from
published images, by following one guide, and the fork's few members have a
written way across:

- **Published.** A version tag publishes every image and binary the pool's
  install names: the pool's image, which holds the pool service, the
  redemption reader and the `openpool` CLI; an image for each of the admin,
  member and public sites; and the `openpool` CLI for the operator's own
  machine.
- **Installable.** `deploy/` lays the pool over the Fleet Manager's install:
  a region's pool and reader on the orchestrator's host, and the three sites,
  each at a name Caddy serves. A guide goes from the Fleet Manager's install
  to a first member's server in rotation, and a contract test installs from
  those files.
- **A way across.** A runbook says how the fork's pool pays out what it owes
  and how its members join this one.

## Context

- [An operator installs the Fleet Manager](operator-install.md):
  what `deploy/` holds today, the host's shape, and the install's test. This
  epic builds on all three.
- [Settlement](../../design-docs/settlement.md): the pot is what the node
  redeemed, read from its payments database by the redemption reader, which
  runs beside the node as the node's user.
- [FRONTEND](../../FRONTEND.md): what a host serving each site must do. The
  admin and member sites are static, with `/config.json` listing the regions
  and a policy naming every region's pool. The public site is prerendered
  with its config, its own origin included.
- [SECURITY](../../SECURITY.md): every region's pool shares the session
  secret; the mail API's key and the payout wallet's keystore and password
  come from files.
- The pool's config has no example outside `dev/compose.yaml` and
  `dev/devnet/compose.yaml`. Its `payouts` and `mail` sections are optional
  in code; a pool that pays members needs both.
- [Carry-over](../../design-docs/carry-over.md): the fork's pool, which this
  repository replaces. It runs one region per host, with its own SQLite
  database, and has a few real members.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| This plan | `lfm-1qx.1` | — |
| The installed node keeps its data in its volume | `lfm-1qx.2` | — |
| Images for the admin and member sites | `lfm-1qx.3` | — |
| An image for the public site | `lfm-1qx.4` | — |
| The payout wallet's RPC address is a secret: from a file, and never said | `lfm-1qx.9` | — |
| The pool's install: the pool, the reader and the sites in `deploy/`, and a guide | `lfm-1qx.5` | `.2`, `.3`, `.4`, `.9` |
| The release publishes the pool's image, the sites' images and the `openpool` CLI | `lfm-1qx.6` | `.5` |
| A runbook for moving the fork's members | `lfm-1qx.7` | `.5` |
| The outcome | `lfm-1qx.8` | `.6`, `.7` |

**The node's data.** The reader reads the node's payments database, so the
install must say where it is. Today it says wrongly: the volume is mounted at
`/data`, which the node neither uses nor can write, so its database and
keystore live in the container's own layer and are lost when the container is
made again. The volume moves to where the node keeps its data, and the data
directory is set, so the database's path does not change with the network.

**A region is the Fleet Manager's host plus a layer.** `deploy/pool.yaml` is
a Compose file laid over `deploy/compose.yaml`: the pool and the reader, and
a name for the pool's API, which members' browsers call. The pool reaches
fleet control on the host's network with the operator's token; the reader
mounts the node's volume read-only and runs as the node's user, which the
pool's image already does. `deploy/sites.yaml` is a second layer: the three
sites, each at its own name. One region's host serves the sites for the whole
pool; a second region installs `pool.yaml` alone and is added to the sites'
list of regions.

**The sites' images take the regions at start.** The admin and member sites
are served by nginx, as the console is, from one Dockerfile; each takes the
regions as JSON in `POOL_REGIONS`, writes `/config.json` from it, and names
each region's origin in its policy. The public site's pages hold its config,
so its image prerenders when it starts and then serves, in Node.

**The install's test** follows the guide with this checkout's images. A
wallet applies through the pool's public address; the operator approves it
with `openpool`; the member's server starts with the command its credential
came with and serves a request through the node; the pool books that usage.
What a test cannot do is stood in for: anvil for Arbitrum, a fake mail API
for Resend, and a redemption written into the node's payments database for a
ticket a paid node would win, which the nightly devnet run covers for real.

**The fork's members move by applying again.** There are few of them, each
must change the agent on their servers anyway, and a new application signs
the servers themselves, which the fork's did not. The fork pays out
everything it owes first, so this pool's ledger starts with nothing owed and
pays only what its own node redeemed.

## Decision log

- **2026-11-16. No importer for the fork's data** (`lfm-1qx.7`), decided with
  the operator. The fork splits a pot by fees per range of rounds and this
  pool by USD usage per week, so the fork's batches have no window here; and
  with a few members, a one-off importer writing members and payout addresses
  costs more than each member signing once. Rejected: importing signed
  applications, members and terms, which their tables would allow. Revisit
  for a pool with more than a dozen or so members to move.
- **2026-11-16. Layers over one Compose file, not a second install.** A
  region's pool needs the node's volume, fleet control and Caddy, which
  `deploy/compose.yaml` already runs; a separate file with its own Caddy
  would fight it for port 443 on the same host.
- **2026-11-16. The example requires mail and a payout wallet.** Without
  mail the operator cannot sign in to the admin site, and without a wallet
  nothing is paid; an install that leaves either out is not a pool.

- **2026-11-16. The reader's way in stays off the internet** (`lfm-1qx.5`).
  The pool's API is public, because browsers call it, but the reader delivers
  on the host's own network. Caddy answers 404 for `/v1/redemptions` at the
  pool's public name, so a leaked reader token cannot add to the pot from
  outside.
- **2026-11-16. The payout wallet's keystore is made with the node's own
  image** (`lfm-1qx.5`): `livepeer chain account create`, which the host
  already runs, writes a keystore the pool opens. Rejected: naming geth or
  Foundry, a tool the operator would install for one command.

## Surprises

- **2026-11-16. The Fleet Manager's install loses a paid node's payments
  database when its container is made again** (`lfm-1qx.2`). Found while
  working out which path the reader reads. No release has been tagged, so no
  host runs it.

- **2026-11-16. The pool said its RPC address when the payout chain did not
  answer** (`lfm-1qx.9`): in its log, and as the wallet's and a payment's
  problem, which the admin site shows. An RPC address usually holds its
  provider's key. Found while deciding which file the install gives it in.
- **2026-11-16. Nothing said that the pot counts a ticket's value whole**
  (`lfm-1qx.5`). The fork's guide required the orchestrator to share no fees
  with delegators; settlement and the pool's guide now say so too.

## Outcome

Closed 2026-11-16, with roadmap step 10 done. Eight pull requests of the
epic's own (#114 to #121) made the three claims:

- **Installable.** `deploy/` installs a region of Open Pool over the Fleet
  Manager: `pool.yaml` adds the pool and its redemption reader, and
  `sites.yaml` the admin, member and public sites, each chosen by
  `COMPOSE_FILE` (#119). `deploy/POOL.md` goes from the Fleet Manager's
  install to a first member's server in rotation, a first payout and a second
  region. `TestAPoolOperatorInstallsFromTheExample` installs from those files
  on every pull request, with this checkout's images under the release's
  names: a wallet applies through the pool's public address, the operator
  signs in with a mailed code and approves, the member's server serves a
  request through the node, and the pool books that usage and a ticket the
  reader found redeemed in the node's volume. The sites have images of their
  own (#116, #118), which take the regions when they start.
- **Published.** A version tag now builds and pushes eight images, the Fleet
  Manager's four and `pool`, `pool-admin`, `pool-member` and `pool-site`, and
  attaches the `openpool` CLI beside the fleet CLI (#120). `tools/release`
  reads every Compose file and guide in `deploy/`.
- **A way across.** `deploy/MOVING-FROM-THE-FORK.md` moves a region from the
  go-livepeer pool without importing anything (#121): the fork pays its last
  batch, members apply again, and the fork's database is kept.

Two defects were found and fixed on the way:

- The Fleet Manager's install kept a paid node's payments database outside
  its volume, so making the node's container again lost it (#115).
- The pool said its payout chain's RPC address, its provider's key included,
  in its log and on the admin site, when the chain did not answer (#117).

Open threads, each a bead or noted here:

- No tag has been pushed, so the release workflow has not run, for the Fleet
  Manager's images or the pool's. Each of the eight packages starts private.
- The runbook for the fork has not been run. It was written from the fork's
  design and code, and says where each claim comes from.
- The install's test stands anvil in for Arbitrum, a recording server for the
  mail API, and a written ticket for a won one. A payout on Arbitrum One, and
  mail through Resend, are first seen on a real region; the nightly devnet
  run covers a won ticket and a payment on a test chain.
- A second region is described in the guide and not installed by a test: the
  sites' browser tests run two regions, but from the checkout, not `deploy/`.
- The public site's image is about 270 MB, since it renders its pages when it
  starts and so holds Node.
- A relay contract test failed once in eight full runs of `make check`
  during this work, on a branch that changed no fleet code: the one that cuts
  a server's network (`lfm-vve`).
- The pool's install has the Fleet Manager's limits too: amd64 images only,
  and a node pinned to a snapshot until a release has multi-app registration
  (`lfm-10z`).
