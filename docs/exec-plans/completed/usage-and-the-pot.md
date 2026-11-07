# Usage and the pot

Epic: `lfm-7n7`. Roadmap step 6. Closed 2026-11-07.

## Purpose

When this is done, the pool knows, for every week, what the node redeemed
and what each member's servers served, and closes the week into a batch of
payments that the rule in [settlement](../../design-docs/settlement.md)
predicts to the wei. The operator can read every window and its batch.
Approving and sending a batch is roadmap step 7.

## Context

- [Settlement](../../design-docs/settlement.md): the rule, the pot, the
  weights, calendar windows and how a window closes. Two defects of the old
  pool's windowing are designed out there; the tests here hold them out.
- [A pool member, start to finish](../../product-specs/member-journey.md):
  payday's worked example, 0.5 ETH × 85% × 20% = 0.085 ETH, and "paid it
  exactly once, even across a restart of the pool mid-send".
- [Fleet console and CLI](fleet-console.md): fleet control's usage log,
  read by number with `GET /v1/usage`, each record naming its server's owner.
- The node's payments database, at the pinned commit:
  - `winning_tickets` holds a ticket's `sig` (unique), `face_value` as
    big-endian bytes, and `redeemed_at`, set as RFC 3339 text only once the
    ticket's redemption is final.
  - `migrations` records each applied migration's version, file name and
    SHA-256; the pinned node has three. The node opens the file in WAL mode
    and requires it to be owner-only.
  - `livepeer orchestrator redemptions` creates such a database with the
    node's own migrations, which is how the contract test gets a real one.
- `pool/` is a Go module with its layout and nothing else. It never imports
  `fleet/`; it reads fleet control only through the Control API.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| The redemption reader reads settled tickets | `lfm-7n7.1` | — |
| The pool keeps a ledger of usage | `lfm-7n7.2` | — |
| Redemptions reach the pool's ledger | `lfm-7n7.3` | `lfm-7n7.1`, `lfm-7n7.2` |
| Windows close into batches | `lfm-7n7.4` | `lfm-7n7.2`, `lfm-7n7.3` |
| The operator reads windows and batches | `lfm-7n7.5` | `lfm-7n7.4` |
| The pool is tested against a running fleet control | `lfm-7n7.6` | `lfm-7n7.2` |
| A close stopped midway leaves nothing behind | `lfm-7n7.7` | `lfm-7n7.4` |

The reader and the ledger are independent, so they come first and can go in
either order. Closing a window needs both of its inputs.

The ledger is the pool service's own SQLite database, as fleet control's is.
Each input arrives at least once and is kept once: usage by record id, read
by number with the cursor moved in the same transaction; redemptions by
ticket signature. An input is booked into the window its time falls in
(a record's end, a ticket's settled time), or into the window still open
when that one has closed, so a late arrival is paid late rather than lost.

## Decision log

- **2026-11-07. A window starts on Monday, 00:00 UTC**, so windows are ISO
  weeks. The design said 7 calendar days and left the first day open; the
  operator confirmed it.
- **2026-11-07. Every owner's usage counts in the weights**, the operator's
  own servers (`owner_id` `operator`) included, and the operator keeps its
  servers' share of the payable. Members are paid for what their own servers
  served, never for what the operator's served. The design first said "all
  members' usage value"; the operator chose this reading over splitting the
  whole payable among members. When the operator runs no servers of its own,
  the two pay the same.
- **2026-11-07. A pot with no usage carries over** to the next window, since
  the rule would divide by zero; the window closes with an empty batch and
  says so. It happens when tickets earned in one week settle in the next, and
  nothing at all was served in that next week. The operator confirmed it.
- **2026-11-07. The pool counts from a first day** (`counts_from`,
  `lfm-7n7.3`). The node's database holds every ticket it ever redeemed, and
  the reader delivers them all; with a pot carried over, the node's history
  before the pool started would land in the first payout. Redemptions that
  settled, and usage that ended, before that day are not booked; the usage
  cursor still moves past them.
- **2026-11-07. Amounts round down at each step**: the payable is the pot
  times one minus the commission, rounded down to the wei, and each payment is
  the payable times its share, rounded down. What rounding leaves stays in the
  pool's wallet, and the batch records it.
- **2026-11-07. A batch pays owners, not addresses**, until step 7 gives each
  member a payout address: a batch line names the `owner_id` fleet control
  recorded on the member's servers.

- **2026-11-07. The reader rereads a minute back** (`lfm-7n7.1`): the node
  stamps a ticket settled before its transaction commits, so a ticket stamped
  earlier can appear after one stamped later. Each poll reads from a minute
  before the latest settled time it has seen and skips signatures it has
  already returned. After a restart it reads every settled ticket again; the
  pool keeps one per signature.

- **2026-11-07. The ledger is the pool service's own SQLite database**
  (`lfm-7n7.2`). It reads fleet control's usage log every minute, a page of
  500 at a time after its cursor, and books each page with the cursor that
  follows it in one transaction, so a crash between pages loses nothing and
  doubles nothing. A record whose id it already holds is skipped. Each is
  booked in the window `types.BookedIn` gives it, from the windows that have
  closed; the ISO-week rule lives in `types.WindowOf` alone, so changing it is
  one function. The pool reads with the operator's API token, since fleet
  control has one.

- **2026-11-07. The reader delivers to the pool's API** (`lfm-7n7.3`): a
  `RedemptionReport` to `POST /v1/redemptions`, in batches of 500, with a
  token of its own that the pool keeps only as its SHA-256. It keeps what it
  could not deliver in memory and tries again at the next tick; after a
  restart it reads, and sends, every settled ticket again, and the pool keeps
  one per ticket. A ticket the contract refuses is logged as an error and set
  aside, so one bad row cannot hold up the rest.

- **2026-11-07. A window closes in one transaction** (`lfm-7n7.4`): it reads
  the redemptions booked in it, the pot the window before carried out and the
  usage booked in it; writes its batch, one line per owner, with the
  operator's own line kept rather than paid; and marks the window closed. The
  ledger's transactions start with a write lock, so a booking waits for a
  close and a close for a booking: an input lands either in the batch or in
  the next window. A window closes only after the one before it, and only
  once; a second closer is refused. Every minute, the pool closes, in order,
  each window whose end and settle delay (`settle_delay`, 10 minutes) have
  passed, so a pool that was down for weeks closes each of them. The
  commission (`commission`, 0.15) is read from the config and kept with each
  batch. A close stopped midway, after part of its batch is written, leaves
  nothing behind (`lfm-7n7.7`): the window stays open, and the next close
  writes the whole batch.

- **2026-11-07. The operator reads windows and batches through the pool's
  API, and the pool CLI, `openpool`** (`lfm-7n7.5`): `GET /v1/windows`
  answers each week from the first day through the one open now, with what is
  booked in it so far; `GET /v1/windows/{start}/batch` a closed week's batch,
  every amount exact in wei. `openpool windows` and `openpool batch <monday>`
  print them in ether; `--json` prints the answers. The operator has a token
  of its own for the pool, as it has for fleet control; the CLI reads it as
  the fleet CLI reads its own, from `OPENPOOL_TOKEN` or a file.

- **2026-11-07. The ledger is tested against a fleet control built from the
  checkout** (`lfm-7n7.6`), found while building `lfm-7n7.2`, whose client
  was tested only against contract examples. The test runs the ledger in the
  test process with the pool's own client, so it can stop the pool exactly
  between pages: a feed that fails after the first page stands for the
  stopped pool. The relay's delivery is a plain `POST /v1/relay/usage`, since
  `pool/` never imports `fleet/`.

## Surprises

- **2026-11-07.** The node writes settled times as RFC 3339 text with
  trailing zeros trimmed, so their text order is not time order within a
  second (`10:00:00Z` sorts after `10:00:00.5Z`). The reader's query starts a
  second early and compares parsed times.

## Outcome

Closed 2026-11-07, with roadmap step 6 done. Seven pull requests (#42, #44
and #47 to #51), after the plan in #41, give the pool a ledger that knows,
for every week, what the node redeemed and what each owner's servers served,
and that closes the week into the batch the settlement rule predicts, to the
wei:

- **The redemption reader** reads the node's payments database read-only,
  refuses migrations it was not tested against, and delivers each settled
  ticket to the pool's API at least once. A contract test has the pinned node
  create the database with its own migrations.
- **The ledger** reads fleet control's usage log by number, a page at a
  time, moving its cursor in the same transaction as the page. It books each
  record and each ticket once, in the week it ended or settled in, or in the
  open week once that one has closed, and nothing from before the pool's
  first day. A contract test runs it against a fleet control built from the
  checkout, restarted between pages.
- **Weeks close into batches**, in order and once, ten minutes after they
  end, each in one transaction: the pot less the commission, shared by what
  each owner's servers served and rounded down to the wei. The operator's
  own line is kept rather than paid, and a pot with no usage carries over. A
  close stopped midway leaves nothing behind.
- **The operator reads** each week and its batch through the pool's API and
  `openpool`, with a token of its own.

Open threads, each a bead or a roadmap step:

- Nothing approves or sends a batch, and members have no payout addresses: a
  batch line names an owner. Both are roadmap step 7.
- The pool and the redemption reader do not run in `make up` yet
  (`lfm-clp`).
- The reader is tested against settled tickets and ones not settled yet, not
  against each phase of a redemption transaction (`lfm-w09`).
- After a restart the reader reads and sends every settled ticket again, and
  the pool keeps one of each. Step 8's load tests say when the node's history
  makes that too slow.
