# Settlement

Status: accepted (2026-11-06).

How Open Pool decides what each member is paid. A non-pool operator uses the
usage half of this for its own accounting and ignores the rest.

## The rule

For each window:

```text
payable        = pot × (1 − commission)
member payment = payable × member's usage value ÷ all usage value
```

All usage value is every owner's, the operator's own servers included: the
operator keeps its servers' share of the payable, so members are paid for what
their servers served and never for what the operator's served. When the
operator runs no servers of its own, it is all members' usage value. A window
with no usage at all carries its pot over to the next one.

Amounts round down to the wei. The commission is the operator's (15% by
default). The operator changes it through the pool's API, and a window closes
at the commission in force when it closes; each batch keeps the commission it
closed at. Approval, and sending one stored transaction per payment, carry
over from the go-livepeer pool, with its defects fixed; the two inputs, the
operator's own usage counting in the weights, and the window clock change.

## The pot: what the node redeemed

A paid `livepeer/node` orchestrator that redeems locally, its default and
the only way the pool supports, redeems its own winning tickets: it
stores each winner in `payments.sqlite` (`winning_tickets`), waits for the
ticket's parameters to expire, sends a redemption transaction from its keystore
account, and counts the ticket settled only on a finalized receipt. A winning
ticket records the payer, recipient, face value and creation round, and nothing
about which app or session earned it.

The pot is read from that database, not from the chain. On chain,
`WinningTicketRedeemed` names the recipient address, which every node of an
operator may share; nodes may also share a redemption key. The database holds
one node's tickets and nothing else.

A node can instead forward its winners to a standalone redeemer
(`RedeemerURL`), which redeems them from a wallet of its own and records each
redemption in its own database; the node's own database then holds none. The
pool reads only the node's, so a region does not support a standalone
redeemer (`lfm-dqi`). Supporting one would mean reading the redeemer's
database, and accepting its migrations by checksum as the reader accepts the
node's.

A ticket's face value counts whole. On chain, a redeemed ticket's value is
the orchestrator's fees, and an orchestrator that shares fees with its
delegators keeps only the rest. The pool does not know that share: members
are paid from the whole pot, out of the payout wallet the operator funds. So
an orchestrator in a pool shares no fees with delegators, as the go-livepeer
pool required, or sets a commission that covers what it shares.

**The redemption reader** runs beside the node and:

- opens the database **read-only**, as the node's user (the node requires
  owner-only files), and keeps each read short so the node's WAL can checkpoint;
- reads each ticket's signature, face value, payer, recipient, redemption
  transaction and `redeemed_at` from `winning_tickets` where `redeemed_at`
  is set. The node sets that column only when the ticket's redemption reached a
  final `confirmed` or `used` state;
- identifies each redemption by the ticket's signature, so reading it twice
  changes nothing;
- reads the `migrations` table, which records every applied migration with a
  checksum, and **stops and alerts** on any set it was not tested against.

It never runs `livepeer orchestrator redemptions`: that command opens the
database read-write, applies migrations, and prints only transaction hashes and
phases, with no amounts or times.

## The weights: usage value

Each member's share is the value its servers served, at the agreed price:

- a persistent session's value is its duration times its hourly price,
  measured by the relay from the node's `reserved` to `released`;
- single-shot requests are counted per instance per minute, times the fixed
  price.

Values are in USD, the unit the operator prices in. Only the ratio between
members matters, so USD weights are fair as long as every member is measured the
same way. For a paid session the node sends `reserved` only once it has accepted
payment, so unpaid reservations never count. A customer who stops paying is cut
off within one payment interval, which bounds any overcount.

Usage records flow: relay outbox → fleet control's usage log → the pool's
ledger, which reads the log by number from its last position. Each record has
an id (relay and session, or instance and minute), and the ledger keeps one copy
per id.

## Windows

Windows are **7 calendar days, UTC**: ISO weeks, from Monday 00:00. The node
records when a ticket settled, not its round, and usage records are
timestamped, so a calendar window needs no other clock.

The pool counts from a first day the operator sets. The node's database holds
every ticket it ever redeemed, so redemptions that settled, and usage that
ended, before that day are not counted.

- A session that spans two windows counts in the window it ended in.
- A window closes after its end plus a settle delay (10 minutes by default),
  in one transaction that reads its pot and usage, writes its batch, and opens the
  next window. Nothing can be booked between the reads and the close.
- A record that arrives after its window closed is booked in the window still
  open, so it is paid late rather than lost.
- The pool's clock is the real one. A test stack may move it ahead with
  `clock_offset`, so a week closes without waiting for it; the pool refuses
  that unless it pays on the local test chain (chain id 31337).

## Closing a window

```mermaid
sequenceDiagram
  autonumber
  participant N as livepeer/node
  participant D as payments.sqlite
  participant X as Redemption reader
  participant R as Relay
  participant C as Fleet control
  participant L as Pool ledger
  participant P as Payouts
  N->>D: store winning ticket, redeem it, mark it settled when final
  loop every minute
    X->>D: read tickets settled since the last check (read-only)
    X->>L: redemptions: ticket signature, face value, settled at
  end
  R->>C: usage records from the outbox
  loop every minute
    L->>C: usage log entries after my last number
    C-->>L: records: id, server, owner, value
  end
  L->>L: window ended and settle delay passed: close it into its batch
  L->>L: pot times (1 minus commission) times each owner's share
  P->>L: the batch of each week closed since the last payout
  L-->>P: each owner's payment
  P->>P: a line per member paid, to the address they sign in with
  P->>P: approval, then payment
```

## A week's payout

Each closed week's batch becomes a payout, on the pool's next pass. It has a
line for each owner the batch pays, to the address the member signs in with;
the operator's own line is kept, not paid, so it has none. Every line is
included or excluded, never left pending:

- A line starts excluded when its member is banned, or when no member answers
  to its owner.
- Until approval, the operator excludes any line, and includes any line that
  has a member to pay; approval keeps those choices.
- Approval excludes any other included line whose member is banned by then,
  and never includes a line that started excluded, even if the ban was lifted
  since. Approval fixes every line.
- When batches need no approval (a setting the operator changes), the pool
  approves each payout as it is made.

What an excluded line would have paid stays with the operator, in the payout
wallet; it is not carried into the next week's pot.

The payout wallet then pays each included line of approved payouts, one at a
time, the oldest week first, with a plain transfer on the payout chain. Each
payment's transaction is kept before it is broadcast, at a nonce no other
payment holds, and sent again, never signed anew, until its receipt shows. A
transaction left unmined is replaced at the same nonce with a higher fee, so
whichever is mined pays the line once. A payment fails only when nothing
signed for it can ever pay: its transaction was mined and reverted, or the
transfer was refused before signing. The operator puts failed payments back
in line.

## What changed from the go-livepeer pool

| Input | Then | Now |
| --- | --- | --- |
| Pot | `orchestrator_ticket_redeemed` events from the forked node | The redemption reader on the node's own database |
| Weights | `live_runner_fee_debited` events (wei debited) | Usage records from relays (USD value served) |
| Window | 7 rounds | 7 calendar days |
| Transport | Kafka | The usage log, read by number |

Two defects found in the old pool's windowing are designed out here: windows
closed after the first skipped the settle delay, and an event booked between a
window's reads and its close was lost.
