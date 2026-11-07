# The pool on the Fleet Manager

Epic: `lfm-xnk`. Roadmap step 7. Closed 2026-11-07.

## Purpose

When this is done, Alice's journey in
[a pool member, start to finish](../../product-specs/member-journey.md) works
through the pool's own sites:

- She applies with her wallet and the terms signed.
- The operator approves her, and the pool registers her server with fleet
  control as hers.
- Fleet control tests the server and puts it in rotation.
- The operator approves her week's batch, and the payout wallet pays her
  share once, even across a restart mid-send.

The member, admin and public sites run on the pool's API. The admin site
uses the fleet console's own pages for servers, deployments and usage. The
devnet run that pays a member on a real chain is step 8.

## Context

- [A pool member, start to finish](../../product-specs/member-journey.md):
  the journey and its acceptance criteria.
- [Fleet Manager](../../design-docs/fleet-manager.md): the pool is a client
  of the Control API. Fleet control already runs the fork's promotion and
  suspension rules for every instance, with operator holds over them; the
  pool's bans are such holds.
- [Carry-over](../../design-docs/carry-over.md): what moves from the fork's
  `pool/` and the defects to fix as it moves. The fork is
  `Livepeer-Open-Pool/go-livepeer-openpool`, branch
  `feat/open-pool-enhancements`. What moves is about 4,000 lines of Go and
  2,900 lines of tests, counting the trust rules fleet control already runs.
  Its three web apps come to about 11,500 lines, with 34 end-to-end tests;
  their pages and tests are acceptance specs, not code to port.
- [Usage and the pot](../completed/usage-and-the-pot.md): the ledger closes
  each week into a batch whose lines name owners, the operator's own line
  kept. That ledger is what this step approves and pays.
- Fleet control already takes what the pool needs:
  - `POST /v1/servers` with an `owner_id`;
  - credentials made, and replaced, through the API and shown once;
  - holds on each instance's rotation;
  - retirement.
- In the fork, a pool service serves one region. The sites list the regions
  in their `config.json` and call each region's pool.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| Members sign in with their wallet, the operator with an emailed code | `lfm-xnk.1` | — |
| The operator publishes terms, and anyone reads them | `lfm-xnk.2` | `.1` |
| People apply, and the operator approves or rejects them | `lfm-xnk.3` | `.1`, `.2` |
| A member sees their servers and takes each credential once | `lfm-xnk.4` | `.3` |
| The operator bans and unbans members | `lfm-xnk.5` | `.4` |
| The operator changes the pool's settings, and every change is audited | `lfm-xnk.6` | `.1` |
| Batches are approved, line by line | `lfm-xnk.7` | `.3`, `.6` |
| The payout wallet sends approved batches, each payment once | `lfm-xnk.8` | `.7` |
| Members read their earnings and payouts | `lfm-xnk.9` | `.3`, `.8` |
| The console's fleet pages serve the pool's admin site | `lfm-xnk.10` | `.1` |
| The admin site | `lfm-xnk.11` | `.2` to `.8`, `.10` |
| The member site | `lfm-xnk.12` | `.3`, `.4`, `.9` |
| The pool's public API: terms of payout, deployments and prices, the leaderboard | `lfm-xnk.15` | `.6`, `.7` |
| The public site | `lfm-xnk.13` | `.2`, `.9`, `.15` |
| `openpool`: the operator's commands for terms, applications, members, payouts and settings | `lfm-xnk.14` | `.2` to `.8` |

Each of the API pull requests adds its endpoints to `contracts/`, with
examples, and to the `openpool` CLI where the operator needs them. The sites
come last and use only what the API already offers.

The pool's database gains the people, the settings and the payouts beside
the ledger. Each part is a domain of `pool/internal` with the usual layers:

- `signin`: wallets, the operator's code and sessions;
- `people`: terms, applications, members and their servers;
- `payouts`: approval and sending.

go-ethereum joins `pool/go.mod`, for signatures, the keystore and transfers.
The fork's cgo SQLite driver does not: the pool stays on `modernc.org/sqlite`.

## Decision log

- **2026-11-07. The pool's trust policy is fleet control's rotation rules,
  plus bans; decided by the operator** (`lfm-xnk.5`). Fleet control already
  runs the fork's rules for every instance:
  - probation until a test passes;
  - out of rotation after three failures in a row;
  - back after three passes in a row.

  In the fork those rules were the pool's whole trust policy. So the pool
  adds only what concerns a member rather than an instance. A ban holds
  every instance of the member's servers out of rotation, with the ban's
  reason, and replaces their credentials, so their servers disconnect. An
  unban releases the holds whose reason is the ban's, and keeps any the
  operator made since; the member takes new credentials. Either stands in
  the pool when fleet control does not answer and is applied on a later
  pass. The pool needs no feed of test results, and a failing member's
  server is still taken out of rotation while the pool is down. The
  [Fleet Manager](../../design-docs/fleet-manager.md) design, which showed
  the pool reading test results and setting rotation, now says this.
  Rules that differ for members, such as a longer probation, would bring
  the feed back, through the same holds.
- **2026-11-07. Members' servers belong to `member:<member id>`.** The pool
  registers them with fleet control on approval, so every usage record, and
  so every batch line, names the member. A line is paid to the address the
  member signs in with, fixed when the batch is approved.
- **2026-11-07. Sign-in carries over unchanged in kind.** Members sign in
  with Sign-In with Ethereum, the operator with a code sent to the admin
  address. Both get a signed session token, sent as a bearer token, with no
  cookies, as in the fork. The secrets come from files.
- **2026-11-07. The admin site reaches fleet control through the pool.**
  The pool forwards an operator session's fleet calls to fleet control with
  its own operator token, which it already holds to read the usage log. So
  the operator signs in once, and fleet control's token never reaches a
  browser. The fleet console, for operators without a pool, keeps its own
  token sign-in.
- **2026-11-07. Payouts carry over as the fork sends them.** That means:
  - a go-ethereum keystore and its password, each from a file;
  - plain transfers, one at a time, on Arbitrum One unless configured
    otherwise;
  - each signed transaction stored before it is broadcast, and sent again,
    never re-signed, after a restart.

  Three changes close the fork's ways of paying twice or never:
  - a payment is never marked failed while its transaction could still be
    mined;
  - a transaction stuck below the market fee is replaced at its own nonce;
  - the payout chain is configured apart from the sign-in chain.
- **2026-11-07. Settings that change payouts move into the pool's
  database**: the commission, and whether batches need approval. The
  operator changes them through the API, and config gives only their first
  values. Each batch already keeps the commission it closed at.
- **2026-11-07. Members are not emailed**, as in the fork: the pool knows
  only their wallet. Contract wallets (EIP-1271) cannot sign in yet.
- **2026-11-07. Sign-in keeps its nonces and the operator's code in memory**
  (`lfm-xnk.1`). Each lives ten minutes, a region runs one pool process, and
  a restart only asks the person to sign in again; sessions survive it,
  since they are signed, not stored. Asking for the operator's code again
  within a minute sends nothing and answers as for any address, where the
  fork answered 429 for the operator's alone. Without mail set up no code is
  sent at all, where the fork wrote it to the log.
- **2026-11-07. The pool's config has a section per part** (`lfm-xnk.1`):
  `sign_in` and `mail` beside the ledger's fields, split apart by
  `providers/configfile` so each part refuses fields it does not know.
  Mail is a provider, since applications and batches will mail the operator
  too, and it sends through Resend's API with plain HTTP rather than
  Resend's SDK.
- **2026-11-07. Each domain keeps its own tables in the pool's one
  database** (`lfm-xnk.2`). The people's store opens the ledger's file and
  tracks its migrations in `people_migrations`, beside the ledger's
  `migrations`, so neither touches the other's tables and a backup is one
  file. The operator reaches the people's endpoints with a session or with
  the API token the CLI uses; `providers/session` tells which.
- **2026-11-07. Terms are not audited yet** (`lfm-xnk.2`): the log records
  who published each version, and `lfm-xnk.6` brings the audit log, for
  terms and every other operator action.
- **2026-11-07. An application is signed over its servers, and the
  database holds one per address** (`lfm-xnk.3`). The signed text names
  the region, the wallet's address, every server with its GPUs, and each
  terms version in force by its hash. The pool builds the text again from
  what is submitted and checks the signature, so a changed server or new
  terms no longer match. A unique index holds one waiting application per
  address, and another one member per address. Both fix defects listed
  under Surprises.
- **2026-11-07. GPU models are what the applicant types** (`lfm-xnk.3`).
  The fork kept a list of accepted models, which the operator edited and
  applicants picked from, and which decided the apps a machine could run.
  Fleet control's deployments say nothing about GPU models, so here the
  list would only gate applications, which the operator reads anyway. A
  list can come back with the settings (`lfm-xnk.6`) if typed names prove
  too untidy.
- **2026-11-07. Approval registers the servers after its transaction,
  and keeps trying** (`lfm-xnk.3`). Approval first checks the deployments
  it assigns with fleet control, and is refused (503) if fleet control
  does not answer. It then makes the member and their servers in one
  transaction, and only then registers each server, owned by
  `member:<id>`. So fleet control never holds a server for a member the
  pool does not have. A server's id is the member's id and its number,
  such as `5b0e7d2a91c4-1`, so a member's servers sit together on the
  fleet pages. A server fleet control did not take stays registering, and
  a pass every 30 seconds tries again. A server fleet control has already,
  as the member's, counts as registered. One it refuses stays refused,
  with fleet control's reason.
- **2026-11-07. The credential fleet control issues at registration is
  dropped unread** (`lfm-xnk.3`). The member takes theirs on their server
  page (`lfm-xnk.4`), which issues a new one, shown once.
- **2026-11-07. The operator's mail links to
  `/applications/<id>?region=<region>` on the admin site** (`lfm-xnk.3`),
  named in the pool's new `people` config section with the region's id
  and name. The fork's links led to pages that did not exist, so
  `lfm-xnk.11` now has a test that follows each link the pool mails.
- **2026-11-07. The CLI's commands for terms and applications are a bead
  of their own** (`lfm-xnk.14`), so `lfm-xnk.3` stays the API. They came
  once the payouts were in, one command per endpoint the operator uses;
  changing a setting reads the settings in force and puts them back.
- **2026-11-07. A member's servers are read from fleet control when asked
  for, not copied** (`lfm-xnk.4`). The pool keeps what the member declared,
  the deployments assigned and the registration. Their tunnel, sessions,
  rotation and test results come from the Control API on each request, so
  they are never stale, and the page fails (503) when fleet control does
  not answer. A server the operator removes in fleet control shows no
  instances, and stays registered in the pool (`lfm-lc8`).
- **2026-11-07. A credential is fleet control's, passed through once**
  (`lfm-xnk.4`). Taking one has fleet control issue a new credential,
  which replaces the one relays hold and so disconnects a server connected
  with the old. The pool keeps and logs nothing of it. The command that
  starts the fleet agent with it is not designed yet, for operators or
  members (`lfm-03u`).
- **2026-11-07. Asking for another server works as applying does, without
  a signature** (`lfm-xnk.4`). The member accepted the terms when they
  applied. The operator is mailed a link to
  `/server-requests/<id>?region=<region>`, the database holds one waiting
  request per label, and a member has at most 20 waiting. Approval checks
  the deployments with fleet control and registers the server as the
  member's next, as an application's servers are. A wallet that is not a
  member gets 403 on every member endpoint.
- **2026-11-07. Settings are a domain of their own, and the audit log is a
  provider** (`lfm-xnk.6`). The settings domain keeps the commission and
  whether batches need approval in one row. Config's new `settings` section
  gives only their first values, and the ledger's config now refuses
  `commission`. The ledger reads the commission in force at each close.
  The audit log is one table that every domain writes. A domain's store
  runs a hook, which its service builds with the audit provider, inside the
  transaction that makes the change, so stores import no provider and an
  action never commits without its entry. Writes that change nothing, such
  as terms already in force or settings already set, write no entry. The
  settings' API also serves the log, since no domain owns it. This closes
  the earlier decision that terms were not audited yet.
- **2026-11-07. Payouts are a domain of their own, made from the ledger's
  closed batches** (`lfm-xnk.7`). The ledger closes each week into its
  batch, as before; the payouts domain then makes the week's payout on its
  next pass, reading the batch through a port the ledger's store meets, and
  members through one the people's store meets, so neither imports the
  other. A line is included or excluded, never left pending. A ban is
  checked when the payout is made and again when it is approved, and an
  approval never includes a line that started excluded; the operator's own
  choices of lines are kept. What an excluded line would have paid stays
  with the operator, as in the fork. When batches need no approval, the
  pool approves each payout itself, as `pool` in the audit log. These fix
  two defects listed under Surprises: bans checked only when the window
  closed, and an excluded line left pending.
- **2026-11-07. The payout wallet pays one payment at a time, and never
  fails one that may be paid** (`lfm-xnk.8`). The `payouts` config section
  names the chain's JSON-RPC, its chain id, apart from sign-in's, and the
  keystore and password files; without it, payouts are approved and not
  sent. Transfers are legacy transactions, at the market's price with a
  quarter's headroom. Each is kept before it is broadcast, and the
  database holds each payment's nonce for that payment alone. A payment
  waits until its predecessor is paid or failed, so nonces never gap. A
  spent nonce with no receipt means one of the payment's own transactions
  was mined, since the wallet is the pool's alone: the payment waits for
  the receipt, closing the fork's way of paying twice. A transaction
  unmined after `replace_after` is replaced at its nonce, closing the
  fork's stuck transaction that blocked every payment. A pass runs every
  ten seconds, so a payout of a hundred lines takes about twenty minutes.
- **2026-11-07. A member's earnings are read in the payouts domain**
  (`lfm-xnk.9`). It already reads the ledger's batches and the people
  through ports; it gains two more: the ledger's weeks, with each owner's
  usage, and the member a signed-in wallet is, refused for a banned
  member as on every member endpoint. A week shows when the member served
  something there, or the pool owes or paid them; the open week shows its
  usage so far and no payment yet.
- **2026-11-07. The fleet console's pages are a package, and the pool
  forwards their calls** (`lfm-xnk.10`). `@lfm/fleet-pages` holds the
  servers, deployments and usage pages; the console and the admin site
  each hand them a session. The admin site's session points at the pool's
  `/fleet`, which forwards fleet control's servers, deployments, usage and
  signing key, and nothing else, with the pool's operator token. A change
  made that way is written to the audit log once fleet control has made
  it, since no pool transaction holds it. The pool's API had no CORS until
  now; a `sites` config section lists the origins that may call it from a
  browser.
- **2026-11-07. A server's owner starts the agent with one command, from
  a published image; decided by the operator** (`lfm-03u`). Version tags
  publish `ghcr.io/livepeer-open-pool/fleet-agent`. Fleet control's
  optional `agent` config names the image and the relays' public
  addresses, and each credential it issues comes with the command: the
  image run as root with the Docker socket and a state volume, and the
  credential, the relays' addresses and fleet control's public key in its
  environment. Fleet control builds it, so the console and the pool show
  the same command. Every part is held to characters a shell takes as they
  are. The agent reads its environment when it has no `-config`.
- **2026-11-07. The admin site signs in once for every region**
  (`lfm-xnk.11`). It asks the first region in its `config.json` to mail
  the code, and the next when one does not answer, and signs in where the
  code was mailed. Every region's pool shares the session secret and the
  operator's address, so the session works in all of them; a region that
  refuses it signs the operator out. The session is kept in local storage,
  as the fork kept it and the console keeps its token.
- **2026-11-07. The fork's admin tests map onto this API where they still
  apply** (`lfm-xnk.11`). Its GPU models, apps and runners pages have no
  pool counterpart: fleet control's deployments and the fleet pages take
  their place, so its tests for runners become holding an instance through
  the pool. A change made in every region says where it was done and names
  each region where it was not, as the fork's did. The pool serves no single
  request for a server, so a mailed request link's page picks it from its
  region's list.
- **2026-11-07. The admin site's browser tests run two real regions**
  (`lfm-xnk.11`). A harness builds a pool and a fleet control for each,
  seeds Alice approved and her week's usage and redemptions, then starts
  the pool again with a short settle delay, so that week closes into a
  payout waiting for approval. It serves the pools' mail API, so a test
  reads the operator's code and every mailed link, and stops and starts a
  region's pool. Test wallets sign with `@noble/curves`, a dev dependency
  of the tests only; the sites leave signing to the visitor's wallet.
- **2026-11-07. The member site signs in once for every region, with the
  wallet** (`lfm-xnk.12`). The first region that answers gives the nonce
  and the session, as the admin site does with the code. The wallet is a
  Gyral driver over `window.ethereum`, so the tests give the browser one
  holding a test key. The fork's machines and runners pages become one
  servers page, from the pool's view of fleet control; its payouts page
  becomes the earnings page's last column. The agent's version and GPUs,
  which the fork's machines reported, have no counterpart in fleet control
  yet, and a declared server names its GPU models as free text.
- **2026-11-07. The sites share their regions and their tests' regions as
  packages** (`lfm-xnk.12`): `@lfm/regions` and `@lfm/test-regions`, moved
  out of the admin site unchanged.
- **2026-11-07. The public site needs a public API, which is a bead of its
  own** (`lfm-xnk.15`). The pool served only its terms without a sign-in.
  `/v1/public/` adds the region's terms of payout, its deployments with
  their prices and how many servers serve each in rotation, read from
  fleet control with the pool's token and shown without images, and a
  leaderboard of active members by what the latest closed week, or every
  closed week, pays them. The leaderboard names members by display name
  and payout address, as the fork's did, so the public site can add a
  member up across regions; banned members are left out.
- **2026-11-07. The public site is prerendered files, with live parts**
  (`lfm-xnk.13`). `@gyral/ssr` renders each page at build time; a host
  serves the files, a 404 page and one policy, which allows the inline
  stylesheet by hash. The live parts read `/config.json` and each region's
  public API once scripts run, and say before then what they will show.
  The fork's apps page is the deployments page; its GPU list and runner
  counts become each deployment's GPUs and servers in rotation. Its install
  command is not on the public site: the member site shows the real one
  with each credential.

- **2026-11-07. `make contract` pays on a dev chain** (`lfm-g1u`). Foundry's
  anvil, pinned by digest and run in Docker as the node is, mines only when
  the test says, so the test can crash the pool between broadcast and
  mining. The pool is built from the checkout and runs with a payout
  wallet, as the operator runs it; Alice applies and is approved through its
  API, and the test checks her balance and the wallet's nonce on chain.

- **2026-11-07. The pool owns its members' servers** (`lfm-lc8`). Fleet
  control's operator could retire or remove a member's server, and the pool
  kept it registered. Of the two ways to converge, the pool retiring them
  itself or the pool marking a server it cannot find as removed, the first
  was recommended and the operator said to proceed. The operator retires a
  member's server from the admin site or `openpool retire-server`, audited,
  and a member removes their own from the member site; fleet control
  retires it, and the pool records it `retired`, after which it takes no
  credential and no ban touches it. The fleet pages the pool forwards
  refuse to retire or remove a member's server, naming the member's page.
  Fleet control's own API and console still can, unknown to the pool.

- **2026-11-07. The journey runs through both sites** (`lfm-xnk.17`). Each
  site's browser tests seed Alice approved, and the chain payout was tested
  without the sites, so nothing ran the journey whole. `make journey` does:
  the sites' harness with Alice left out, both sites allowed to call the
  pools, and anvil in Docker paying from US East's wallet. Alice applies on
  the member site, the operator approves her from the mailed link, she
  takes her credential, a relay's report of last week's usage stands for
  her server and the operator's, the operator approves the payout from its
  mailed link, and the pool is killed while her payment is unmined. The
  agent, the node and rotation stay with `fleet/contracttest`, which runs
  them against the pinned node. The journey's last step, moving her server
  to another deployment, waits for the fleet pages to change what a server
  runs (`lfm-xnk.18`).

- **2026-11-07. What a member's server runs changes through the pool**
  (`lfm-xnk.18`, `lfm-xnk.19`). Fleet control could replace a server's
  deployments, but no page called it. The fleet pages now do, for the
  operator's own servers. The pool keeps the deployments it assigned each
  member's server, so, as with retiring (`lfm-lc8`), the pool makes the
  change: on the member's page in the admin site, or with `openpool
  set-server-deployments`, audited; it checks the deployments against
  fleet control's, has fleet control assign them, then records them. The
  fleet pages it forwards refuse the change for a member's server, naming
  the member's page. The journey's operator now moves Alice's server from
  chat to image. Fleet control takes an instance off a server at once,
  without letting its sessions finish (`lfm-0go`), which the journey's
  step 7 asks for.

## Surprises

- **2026-11-07.** A survey of the fork's pool, made for this plan, found
  defects beyond those in [carry-over](../../design-docs/carry-over.md),
  which now lists them. Each bead that ports the code fixes them with a
  regression test:
  - asking for the operator's code reveals whether an address is the
    admin's;
  - an application's signature covers the number of machines, not the
    machines themselves;
  - a ban is checked when the window closes, not when the batch is
    approved;
  - a banned member's session still reaches the member endpoints;
  - a stuck transaction blocks every later payment;
  - a receipt index that lags can mark a payment failed, and Retry then pays
    it again;
  - nothing in the database stops two pending applications from the same
    address;
  - an excluded batch line stays "pending" forever.

- **2026-11-07.** A go-ethereum node answers "transaction indexing is in
  progress" for receipts while it indexes, as it does for a while after it
  starts. The payout wallet took that for a failure to reach the node, and
  so did not send its kept transaction again: a payment whose transaction
  the node had lost waited until indexing ended. It now counts as no
  receipt yet (`lfm-pd3`). The simulated chain answers so too, briefly,
  which made a sending test fail in CI about once in thirty runs; the
  tests now run passes until a payment settles, as the pool does.

## Outcome

Closed 2026-11-07, with roadmap step 7 done. Twenty pull requests of the
epic's own (#53 to #80) and eight for what turned up along the way (#63,
#66, #71, #73 to #76, #81) built the pool on the Fleet Manager's Control
API:

- **People.** Members sign in with their wallet and the operator with a
  mailed code. Applications are signed over the terms in force and the
  servers declared. Approval registers each server with fleet control as
  the member's, whose credential the member takes once, with the command
  that starts the fleet agent. Members ask for more servers. The operator
  bans and lifts bans through rotation, and changes what a member's server
  runs or retires it through the pool, which keeps what it assigned. Every
  operator decision is audited.
- **Money.** Each closed week becomes a payout the operator approves line
  by line. The payout wallet sends each payment once, across crashes, and
  members read their earnings week by week.
- **Sites.** The admin site works across every region and shows the fleet
  console's own pages through each region's pool. The member site signs in
  with the wallet. The public site is prerendered. Each is tested in a
  browser against two regions built from the checkout, one of them
  stopped for the last tests.

The epic's acceptance passes in `make journey`: Alice applies on the member
site, the operator approves her from the mailed link, her server and the
operator's serve a week, and she is paid 0.085 ETH on anvil exactly once,
though the pool is killed while her payment is unmined; then the operator
moves her server to another deployment. A relay's usage report stands for
her server's agent and the node there; `make contract` runs those against
the pinned node, with rotation, revocation, and an instance taken off a
server finishing its sessions.

Open threads, each a bead or noted here:

- The journey's session cap on approval (`lfm-a41`) and its payouts page
  linking the transaction (`lfm-43p`).
- The node's pin moves to a release with multi-app registration once one is
  out (`lfm-10z`).
- Fleet control's own API and console can still retire or remove a
  member's server without the pool knowing.
- Nothing reports the sites' own errors.
- Roadmap step 8 runs the journey on a devnet with a paid node and the
  agent's real image.
