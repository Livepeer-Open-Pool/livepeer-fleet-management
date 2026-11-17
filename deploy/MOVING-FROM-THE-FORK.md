# Moving a region from the go-livepeer pool

The first Open Pool ran inside a fork of go-livepeer
(`Livepeer-Open-Pool/go-livepeer-openpool`, branch
`feat/open-pool-enhancements`). This is how a region that runs it, with real
members, moves to this repository's pool, which
[the pool's guide](POOL.md) installs.

**Nothing is imported.** The fork pays out everything it owes, its members
apply again with the same wallet, and its database is kept as an archive.
[The plan](../docs/exec-plans/completed/pool-install.md#decision-log) records
why: the two pools split a pot differently, so the fork's batches have no
place in this ledger, and with a few members a signature each costs less than
an importer that would run once.

This runbook has not been run. It was written from the fork's design and code
at commit `96825c52`; each step that leans on how the fork behaves says where
the fork says so (`DESIGN.md` and `internal/` are the fork's, under `pool/`).

## What moves, and how

| In the fork | Here | How |
| --- | --- | --- |
| What members are owed | Nothing: this ledger starts empty | The fork pays its last batch ([step 3](#3-pay-the-forks-last-batch)) |
| Members and their applications | Members, each from a new application | Each applies again, with the wallet they are paid at |
| Terms | Terms | Published again from the same text |
| Apps | Deployments | Made again, by hand |
| Machines and their credentials | Servers and new credentials | Registered when the new application is approved |
| The payout wallet | The payout wallet | The same keystore and password, once the fork has stopped |
| Batches, payments, earnings | Not moved | The fork's database, kept read-only |

## Before you start

- **Tell the members**, with a date. Each has two things to do: apply on the
  new member site, and change one command on each server.
- **Install the new region** as [the Fleet Manager's guide](README.md) and
  [the pool's](POOL.md) say, and stop before members join.
  - On another host, both can run until the switch.
  - On the fork's host, the new install cannot start until the fork has
    stopped: the fork sits behind your Traefik on port 443, which this
    install's Caddy takes. Members then have nothing to serve between
    [step 4](#4-stop-the-fork) and [step 6](#6-members-join).
- **Give the new pool a payout wallet of its own for now**, made as
  [the pool's guide](POOL.md#2-make-the-secrets) says; the install does not
  start without one. Two services sending from one wallet take each other's
  nonces, and the
  fork marks its payment failed when another transaction takes its place
  (`internal/payouts/send.go`, `settle`).
- **Set `POOL_COUNTS_FROM`** to the day members start on the new pool.
- **Make the deployments** from the fork's apps, with the fleet CLI or the
  admin site's fleet pages: the image by digest, its command, the price and
  the test. A price per hour or fixed carries over; a price per 720p does
  not, and needs a price per hour or per request.
- **Publish the terms** from the same text
  (`./openpool publish-terms global terms.md`).

## 1. Stop the fork taking work, early in a window

On the fork's admin site, pause every app. Pausing an app stops new work and
hides it from customers (`DESIGN.md`, "Offered"). Sessions already running
finish.

Do it **well before the fork's current window ends**, not at its end. The
fork's window is seven rounds, about a week, and it pays a window's pot only
to members who earned fees in that same window (`DESIGN.md`, "Windows" and
"Approval and sending"). A ticket is redeemed some forty blocks after it is
made, so the last tickets of work done in a window's final minutes are
redeemed in the next one. If that next window has no fees, because the apps
are paused, it closes `empty`, and those tickets are paid to no one. Pausing
with a day or more of the window left lets the last tickets redeem in a
window that has fees.

## 2. Let the fork's node redeem

Keep the fork's orchestrator and pool service running. The node redeems each
winning ticket once its parameters expire, and each redemption adds to the
open window's pot. Wait until the admin site's pot for the open window stops
growing: an hour is far more than forty blocks on Arbitrum.

The new pool never sees these tickets. Its reader reads only the new node's
payments database.

## 3. Pay the fork's last batch

The fork cannot close a window on demand: it closes when the orchestrator's
round passes the window's end, plus a settle delay of ten minutes
(`DESIGN.md`, "Windows"). So wait for the window to end. The fork then builds
the batch and mails you; approve it on the admin site.

Then see every earlier batch through, and this one, before going on. For each
batch that is not `sent` or `empty`:

- **`blocked`**: the payout wallet cannot cover what is left. Fund it; the
  fork resumes by itself.
- **`sending` that does not finish**: one transaction is not being mined. The
  fork sends the same transaction again and never raises its fee, and every
  later payment waits behind it. Look its hash up on the block explorer. If it
  is pending with too low a fee, wait for fees to fall; replacing it from
  another wallet tool makes the fork mark the payment failed, which the next
  point covers.
- **`failed`**: before you press Retry, look up **each failed payment's
  transaction hash** on the block explorer, and the member's address for a
  transfer of that amount from the payout wallet.
  - If the transfer is there and succeeded, the member was paid. Do not
    retry: the fork marks a payment failed when the wallet's nonce has passed
    its transaction's and it finds no receipt, and a node whose receipt index
    lags gives no receipt for a mined transaction. Retry would sign a second
    transfer and pay twice (`internal/payouts/send.go`, `settle`).
  - If it reverted, or was replaced and never mined, Retry pays it.

The region is ready to stop when every batch is `sent` or `empty`, and no
member is owed anything you have not checked by hand.

## 4. Stop the fork

On the fork's host, in its `region` folder:

```sh
docker compose stop
```

Stop it; do not remove it yet. Its volumes hold the pool's database and the
node's.

## 5. Keep the fork's records

Copy the pool service's database out of the `openpool` service's volume,
where it is under `/data`, and keep it read-only, with the region's `.env`
and `secrets/`:

```sh
docker compose cp openpool:/data ./openpool-data
```

It holds every batch and payment, each with its transaction hash, and every
signed application. If a member asks what they were paid, the answer is
there:

```sh
sqlite3 -readonly openpool-data/<the database file> \
  "select b.first_round, b.last_round, i.amount_wei, i.status, i.tx_hash
   from batch_items i join batches b on b.id = i.batch_id
   where i.address = '0x…' order by b.first_round"
```

The new pool's payout wallet can now be the fork's: put the fork's
`payout_keystore` and `payout_password` in the new install's `secrets/` as
`payout-keystore.json` and `payout-password`, and make the pool's container
again, since it opens the keystore once, when it starts:
`docker compose up -d --force-recreate pool`. `./openpool wallet` then shows
the fork's address.

## 6. Members join

Each member, as [the pool's guide](POOL.md#5-a-member-joins) says:

1. **Applies on the new member site, with the same wallet.** That keeps the
   address they are paid at. A new application also signs the servers
   themselves; the fork's signed only how many there were.
2. **Is approved by you**, each server with its deployments.
3. **Changes the agent on each server.** The fork's agent and its apps go:

   ```sh
   docker rm -f openpool-agent-<region>
   docker compose ls          # the fork's project is named after its pool's address
   docker compose -p <that project> down
   ```

   Then they run the command the new member site shows with the server's
   credential, which starts the fleet agent. The fork's agent cannot be told
   to do this itself: it runs only containers whose mounts are volumes of
   their own, and the fleet agent needs the host's Docker socket
   (`internal/compose/compose.go`).

A server enters rotation once its test passes, as any server does.

## 7. Point customers at the new node

On chain, an orchestrator names one address. Once members' servers are in
rotation on the new node, set the orchestrator's service address to the new
node's public address, as `livepeer/node`'s own documentation says for an
orchestrator. If the new node uses the same orchestrator account, this is the
switch; until it is made, customers still reach the fork's node, which serves
nothing once its apps are paused.

The new node needs what the fork's needed, for the same reason: the
orchestrator shares no fees with delegators
([settlement](../docs/design-docs/settlement.md#the-pot-what-the-node-redeemed)).

## Afterwards

- The first payout week closes on the Monday after members start. It pays
  what the new node redeemed in it, split by what each member's servers
  served ([the pool's guide](POOL.md#6-paying-members)).
- Remove the fork's containers once the first week on the new pool has been
  paid and no one has asked about an old payment: `docker compose down` in
  its `region` folder, leaving the copy from step 5.
