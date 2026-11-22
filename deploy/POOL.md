# Installing a region of Open Pool

Open Pool lets people connect their own GPU servers to an orchestrator and be
paid a share of what its node redeems. A region is one orchestrator's host:
the Fleet Manager, as [the Fleet Manager's guide](README.md) installs it, with
the pool and its redemption reader beside it. This guide adds them, and the
pool's three sites, to that install.

A region that runs the go-livepeer pool today moves over as
[its runbook](MOVING-FROM-THE-FORK.md) says.

A contract test installs from these files on every push to a branch
(`TestAPoolOperatorInstallsFromTheExample`, `make contract`): a wallet applies
through the pool's public address, the operator approves it, and the member's
server serves a request through the node.

## What runs where

| Where | What | Image |
| --- | --- | --- |
| The orchestrator's host | Everything [the Fleet Manager's guide](README.md#what-runs-where) lists | |
| | The pool: applications, members and terms, the ledger, payouts | `registry.livepeer.tools/livepeer-open-pool/pool` |
| | The redemption reader: what the node redeemed, read from its payments database | the same image |
| One region's host | The admin site, for the operator | `registry.livepeer.tools/livepeer-open-pool/pool-admin` |
| | The member site, for applicants and members | `registry.livepeer.tools/livepeer-open-pool/pool-member` |
| | The public site | `registry.livepeer.tools/livepeer-open-pool/pool-site` |
| Each member's server | The fleet agent, started with the command the member site shows | `registry.livepeer.tools/livepeer-open-pool/fleet-agent` |

The sites are pages that call each region's pool from the visitor's browser,
so one host serves them for the whole pool, however many regions it has.

## What faces the internet

Added to [what the Fleet Manager opens](README.md#what-faces-the-internet), on
the same address and port:

| Port | Name | What answers |
| --- | --- | --- |
| TCP 443 | `POOL_HOST` | Caddy, for the pool's API, which the sites call from browsers |
| TCP 443 | `ADMIN_HOST`, `MEMBER_HOST`, `SITE_HOST` | Caddy, for the admin, member and public sites |

The pool's API is public, because members' browsers call it. What an
operator alone may do needs the operator's session or API token; a member's
calls need their wallet's session.

## Before you start

- The Fleet Manager installed on this host and working, as
  [its guide](README.md) says, with **a node that charges**
  ([its step 7](README.md#7-a-node-that-charges)). The pool pays members from
  what the node redeems; beside a node that charges nothing there is nothing
  to pay, and the reader finds no payments database to read.
- A node that redeems its own tickets, its default: leave `RedeemerURL`
  unset. The reader reads what the node redeemed in the node's own payments
  database. A node that forwards its tickets to a standalone redeemer has
  them redeemed in the redeemer's database instead, which the reader does not
  read, so the pool would find nothing to pay: a region does not support one.
- An orchestrator that keeps its fees: a fee share of 0% to delegators on
  chain. The pool counts everything the node redeems as the pot and pays
  members from it; what delegators take would come out of your commission
  ([settlement](../docs/design-docs/settlement.md#the-pot-what-the-node-redeemed)).
- DNS names for the pool's API and the three sites, such as
  `us-east.pool.example.com`, `admin.example.com`, `members.example.com` and
  `www.example.com`, whose records lead to the host.
- An account with [Resend](https://resend.com), or a mail API that takes the
  same requests, its API key, and an address it may send from. The pool mails
  only you: your sign-in codes, and notices that something waits for approval.
- The JSON-RPC address of an Arbitrum One node, for the payout wallet. It may
  be the node's own.
- ETH on Arbitrum One for the payout wallet: each week's payouts, and their
  gas. The pool does not move what the node redeemed; you fund the wallet.

## 1. Fill in the settings

Add to `.env`, beside the Fleet Manager's settings:

```sh
COMPOSE_FILE=compose.yaml:pool.yaml:sites.yaml

POOL_HOST=us-east.pool.example.com
REGION_ID=us-east
REGION_NAME=US East
OPERATOR_EMAIL=ops@example.com
MAIL_FROM=Open Pool <pool@example.com>
POOL_COUNTS_FROM=2026-11-16

ADMIN_HOST=admin.example.com
MEMBER_HOST=members.example.com
SITE_HOST=www.example.com
POOL_REGIONS='[{"id":"us-east","name":"US East","api":"https://us-east.pool.example.com","tx_url":"https://arbiscan.io/tx/{tx}"}]'
```

- **`COMPOSE_FILE`** lays the pool (`pool.yaml`) and the sites (`sites.yaml`)
  over the Fleet Manager's `compose.yaml`. Every `docker compose` command in
  this folder then runs all three.
- **`REGION_ID`** is the region's short name, in lower case, and
  **`REGION_NAME`** what people read. Both appear in mail and on the sites.
- **`OPERATOR_EMAIL`** is where you sign in to the admin site: the pool mails
  a code there. **`MAIL_FROM`** is the address the mail comes from.
- **`POOL_COUNTS_FROM`** is the first day the pool counts, in UTC. Usage and
  redemptions before it are not booked, so set it to the day members start.
- **`POOL_REGIONS`** lists every region for the sites, in the order they ask
  them: each region's `id` and `name`, the address of its pool as `api`, and,
  as `tx_url`, where its chain's block explorer shows a transaction. Keep the
  single quotes around it.

`.env.example` lists these, with the defaults you can change: the commission
a new pool starts with (15%), the chain payouts are made on (Arbitrum One),
the mail API, and the port the pool's API takes on 127.0.0.1 (`POOL_PORT`).
If `HTTPS_PORT` is not 443, set `PUBLIC_PORT_SUFFIX` to it, as `:8443`: the
sites' addresses then carry the port, and without it wallet sign-in and the
browsers' calls are refused.

## 2. Make the secrets

In `secrets/`, beside the Fleet Manager's:

```sh
openssl rand -hex 32 > secrets/pool_api_token
openssl rand -hex 32 > secrets/reader_token
openssl rand -hex 32 > secrets/session_secret
printf '%s\n' 're_your_mail_api_key' > secrets/mail_api_key
printf '%s\n' 'https://arb1.example.com/v2/your-key' > secrets/payout-rpc
```

- **`pool_api_token`** is yours: the `openpool` CLI signs in with it.
- **`reader_token`** is what the reader presents to the pool.
- **`session_secret`** signs every sign-in session. Every region of one pool
  holds the same file, so that one sign-in works in all of them.
- **`mail_api_key`** is the mail API's key.
- **`payout-rpc`** is the chain's JSON-RPC address. It is a secret because it
  usually holds its provider's key; the pool never logs it.

The payout wallet is an encrypted keystore and its password. The node's own
image makes one:

```sh
(umask 077; openssl rand -base64 24 | tr -d '\n' > secrets/payout-password)
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/secrets:/secrets" \
  ghcr.io/livepeer/node:v1.0.7 \
  chain account create --config= \
  --keystore-file /secrets/payout-keystore.json --keystore-password-file /secrets/payout-password
chmod 644 secrets/*
```

It prints the wallet's address: send it the ETH it pays from. With rootless
Docker, use `--user 0:0`. A wallet of your own works as well: put its
keystore file at `secrets/payout-keystore.json` and its password at
`secrets/payout-password`. Keep a copy of both somewhere else; whoever holds
them holds the wallet's ETH.

## 3. Start it

```sh
docker compose up -d
docker compose ps
```

Caddy gets the four new certificates within a minute. Then, with the
`openpool` CLI from the release, as you took the fleet CLI:

```sh
release=https://github.com/Livepeer-Open-Pool/livepeer-fleet-management/releases/download/v0.2.0
curl -fsSL --remote-name-all "$release/openpool-linux-amd64" "$release/SHA256SUMS"
sha256sum --check --ignore-missing SHA256SUMS
install -m 755 openpool-linux-amd64 openpool
install -D -m 600 secrets/pool_api_token ~/.config/openpool/token
export OPENPOOL_API_URL=http://127.0.0.1:8090
./openpool wallet
```

`wallet` shows the payout wallet's address, its chain and its balance. A
problem there, such as a chain that does not answer, is said in its place.

The reader starts once the node has made its payments database, which a node
that charges does when it starts. Until then it stops and Docker starts it
again; its log says why.

## 4. Publish the terms, and sign in

People apply by signing the terms in force, so publish them first, from a
text file:

```sh
./openpool publish-terms global terms.md
```

`global` terms are the whole pool's, the same in every region; `regional`
ones are this region's own, and optional.

Then open the admin site, `https://admin.example.com`, and sign in with
`OPERATOR_EMAIL`. The pool mails you a six-digit code, good once for ten
minutes. What `openpool` does for applications, requests, members, payouts,
terms, settings and the audit log, the admin site does too, across every
region, with the fleet console's pages for each region's servers, deployments
and usage. The open week, and what a closed week pays line by line before
you approve it, are the CLI's: `./openpool windows` and
`./openpool batch <monday>`.

Add the deployments members' servers will run as
[the Fleet Manager's guide](README.md#5-add-a-deployment-and-a-server) says,
with the fleet CLI or on the admin site's fleet pages.

## 5. A member joins

1. **They apply.** On the member site, `https://members.example.com`, they
   sign in with their wallet, name their servers and each one's GPUs, and
   sign the terms. The address they sign with is the address they are paid at.
2. **You approve.** The pool mails you a link to the application. Approve it
   there, or with `./openpool applications pending` and
   `./openpool approve <id> <deployments>`, giving each server, in order, the
   deployments it runs, as `chat,transcribe`.
3. **They start their server.** The member site's servers page shows each
   server's credential once, with the command that starts the fleet agent.
   They run it on the server, which needs Docker, and the NVIDIA Container
   Toolkit for apps that use GPUs. The agent dials the relay, the relay tests
   the instance, and it enters rotation once its test passes, as any server's
   does. If a deployment's image is private, give each member a token that
   may only pull it, which they put on their server as the Fleet Manager's
   guide says ([an image in a registry that wants a login](README.md#an-image-in-a-registry-that-wants-a-login)).

A member's servers are their own in fleet control too: change what they run,
cap them or retire them through the pool (`./openpool help`), which keeps its
own record of them. The pool is also where you decide a member's request for
another server (`./openpool requests`, `approve-request`), ban a member
(`./openpool ban <id> <reason>`), and change the commission
(`./openpool set-commission 0.2`): `COMMISSION` in `.env` only sets what a new
pool starts with.

## 6. Paying members

A payout week runs from Monday to Sunday, in UTC. When one ends, the pool
closes it: the pot is what the node redeemed in it, your commission comes off,
and the rest is split by the value of what each member's servers served.

1. The pool mails you that the week's payout waits. Read it on the admin
   site, or with `./openpool payout <monday>`.
2. Leave out any line you will not pay (`./openpool exclude <monday>
   <owner>`), then approve it (`./openpool approve-payout <monday>`).
3. The payout wallet pays each line once, in a transaction of its own. If the
   wallet cannot cover a payment, the payout says how much to add, and
   sending resumes once it is there. If a payment fails, the payout says why;
   put it back in line with `./openpool retry <monday>`.

To pay without approving each week, `./openpool set-approval off`.

[Settlement](../docs/design-docs/settlement.md) has the rule in full, and
[RELIABILITY](../docs/RELIABILITY.md) what each failure looks like and how
it recovers.

## Another region

A second orchestrator's host runs the Fleet Manager and `pool.yaml`, without
the sites:

```sh
COMPOSE_FILE=compose.yaml:pool.yaml
```

Give it its own `POOL_HOST`, `REGION_ID` and `REGION_NAME`, the same
`OPERATOR_EMAIL`, `ADMIN_HOST`, `MEMBER_HOST` and `SITE_HOST` as the first,
and **the same `secrets/session_secret` file**. Then add the region to
`POOL_REGIONS` on the host that serves the sites, and run
`docker compose up -d` there. Each region keeps its own members, ledger and
payout wallet; the sites show them side by side.

Publish the terms in the new region too, from the same file: with `openpool`
pointed at its pool, or from the admin site's terms page, which sends the
whole pool's terms to every region. A region without them takes no
applications.

## Keeping it running

- **Backups.** Beside what [the Fleet Manager's guide](README.md#keeping-it-running)
  lists, keep the `pool-data` volume: the pool's database, which holds the
  members, the ledger and every payout. Keep the payout wallet's keystore and
  password apart from the host.
- **Upgrading.** As for the Fleet Manager: put the new release's
  `images.env` in `.env` in place of the last one's, then
  `docker compose up -d` ([upgrading](README.md#keeping-it-running)). One
  release's `images.env` names every image, the pool's and members' agents
  included: fleet control moves each agent to the new image when its server
  is idle, and no member has to do anything.
- **Metrics.** The pool serves its metrics on `:9102` and the reader on
  `:9103`, on this host's own network, as fleet control and the relay do.
  The pool's public address does not answer `/metrics`.
  [RELIABILITY](../docs/RELIABILITY.md#metrics) lists them, and what to
  alert on.
- **A node upgrade.** The reader reads the node's payments database, and
  refuses one whose layout it was not tested against: it stops, and its log
  says `untested_migrations`. Move `NODE_IMAGE` only to a node this
  repository's release names.
- **Logs.** The pool and the reader log JSON, one event a line:
  `docker compose logs pool reader`.
