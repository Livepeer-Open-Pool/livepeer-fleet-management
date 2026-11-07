# Usage and the pot

Epic: `lfm-7n7`. Roadmap step 6.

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
- [Fleet console and CLI](../completed/fleet-console.md): fleet control's usage log, read
  by number with `GET /v1/usage`, each record naming its server's owner.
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

The reader and the ledger are independent, so they come first and can go in
either order. Closing a window needs both of its inputs.

The ledger is the pool service's own SQLite database, as fleet control's is.
Each input arrives at least once and is kept once: usage by record id, read
by number with the cursor moved in the same transaction; redemptions by
ticket signature. An input is booked into the window its time falls in
(a record's end, a ticket's settled time), or into the window still open
when that one has closed, so a late arrival is paid late rather than lost.

## Decision log

- **2026-11-07. To confirm: a window starts on Monday, 00:00 UTC**, so
  windows are ISO weeks. The design says 7 calendar days and leaves the first
  day open.
- **2026-11-07. To confirm: the weights are members' usage only.** Usage on a
  server the operator owns (`owner_id` `operator`) counts toward no one's
  share, so members split the whole payable even when the operator's own
  servers earned part of the pot. This follows the rule as written ("all
  members' usage value") and the member journey. The other reading counts the
  operator's usage in the total and keeps the operator's share; it changes
  every member's payment whenever the operator runs servers of its own.
- **2026-11-07. To confirm: a pot with no member usage carries over** to the
  next window, since the rule would divide by zero; the window closes with an
  empty batch and says so.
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

## Surprises

- **2026-11-07.** The node writes settled times as RFC 3339 text with
  trailing zeros trimmed, so their text order is not time order within a
  second (`10:00:00Z` sorts after `10:00:00.5Z`). The reader's query starts a
  second early and compares parsed times.

## Outcome

Written when `lfm-7n7` closes.
