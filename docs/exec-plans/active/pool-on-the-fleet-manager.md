# The pool on the Fleet Manager

Epic: `lfm-xnk`. Roadmap step 7.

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
  of the Control API. The trust policy is expressed as rotation, and fleet
  control already runs the fork's promotion and suspension rules for every
  instance, with operator holds over them.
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
| The public site | `lfm-xnk.13` | `.2`, `.9` |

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

- **2026-11-07. Proposed, waiting for the operator: the pool's trust policy
  is fleet control's rotation rules, plus bans.** Fleet control already runs
  the fork's rules for every instance:
  - probation until a test passes;
  - out of rotation after three failures in a row;
  - back after three passes in a row.

  In the fork those rules were the pool's whole trust policy. So the pool
  adds only what concerns a member rather than an instance: a ban holds
  every instance of the member's servers out of rotation and replaces their
  credentials, and an unban releases the holds. The pool then needs no feed
  of test results. [Fleet Manager](../../design-docs/fleet-manager.md)
  instead shows the pool reading test results on a feed and setting rotation
  itself. If the operator confirms, that sequence changes with `lfm-xnk.5`.
  Rules that differ for members, such as a longer probation, would bring the
  feed back.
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

## Outcome

Written when `lfm-xnk` closes.
