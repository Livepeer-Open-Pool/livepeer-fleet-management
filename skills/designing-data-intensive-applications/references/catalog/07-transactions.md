# Transactions

A transaction lets an application group several reads and writes into one logical unit that either succeeds as a whole or has no effect, and that, ideally, behaves as if it ran alone. The chapter's central question is how much of that ideal a database actually delivers, and what concurrency bugs leak through when it delivers less. Most production databases default to a weak isolation level, and "weak" here is not abstract: it means specific, reproducible anomalies such as lost updates, write skew and phantoms, which corrupt money, inventory and schedules under load. This file walks the isolation ladder from read committed to full serializability, gives a concrete SQL interleaving for every anomaly, and explains the three ways to get real serializability: literal serial execution, two-phase locking, and serializable snapshot isolation. It ends with a matrix of what each named level in each major database actually guarantees, because the names alone are unreliable.

**Patterns in this file:**

- [ACID Transactions](#acid-transactions)
- [Read Committed](#read-committed)
- [Snapshot Isolation](#snapshot-isolation)
- [Preventing Lost Updates](#preventing-lost-updates)
- [Write Skew and Phantoms](#write-skew-and-phantoms)
- [Materializing Conflicts](#materializing-conflicts)
- [Actual Serial Execution](#actual-serial-execution)
- [Two-Phase Locking](#two-phase-locking)
- [Serializable Snapshot Isolation](#serializable-snapshot-isolation)
- [Isolation Levels Matrix](#isolation-levels-matrix)
- [Practical Guidance](#practical-guidance)

---

## ACID Transactions

> **Intent:** Give the application a unit of work that is all-or-nothing, isolated from concurrent work and durable once acknowledged, so that it can ignore whole classes of partial-failure and concurrency bugs.

### Problem

Without transactions, every multi-step write has to be reasoned about as a sequence of independently failing steps. A transfer debits one account, then the process crashes before crediting the other. An order row is inserted, but the inventory decrement fails on a constraint. Two requests read the same row and both write back a modified copy. The application can try to handle all of this with compensating logic, idempotency keys and hand-rolled locks, but the space of interleavings and crash points is too large to reason about informally.

The acronym meant to describe the solution, ACID (Härder and Reuter, 1983), is itself part of the problem. Each letter is interpreted differently by different vendors, so "ACID compliant" on a datasheet tells you very little. The NoSQL counter-slogan BASE (basically available, soft state, eventual consistency) is even vaguer; it mostly means "not ACID".

### How It Works

**Atomicity** is not about concurrency. It means *abortability*: if a fault occurs partway through a group of writes (crash, constraint violation, network loss, deadlock victim), the database discards every write the transaction made, so the application can safely retry. The usual mechanism is a [write-ahead log](03-storage-and-retrieval.md#write-ahead-log) with undo/redo information, or MVCC versions that simply never become visible if the transaction does not commit.

**Consistency** is the odd one out. It refers to application-level invariants, such as "debits equal credits", "a room is never double-booked" or "at least one doctor is on call". The database can enforce a few of these declaratively (foreign keys, `UNIQUE`, `CHECK`, exclusion constraints), but most invariants live only in application code. The database provides atomicity and isolation; the *application* uses them to preserve consistency. If you write a transaction that violates your own invariant, the database will commit it happily. The C belongs to the application, and it was arguably added to make the acronym work. (It is also unrelated to the C in [CAP](09-consistency-and-consensus.md#the-cap-theorem), which means linearizability, and to "eventual consistency" in replication.)

**Isolation** means concurrently executing transactions cannot step on each other. The textbook definition is *serializability*: the result equals some serial execution of the same transactions. In practice most databases default to something weaker, and the rest of this file is about exactly what is lost.

**Durability** means committed data survives faults. On one node that means the commit record reached non-volatile storage (fsync'd WAL); in a replicated system it means the write reached some number of replicas before acknowledgment. Neither is absolute: disks lie about fsync, firmware has bugs, and PostgreSQL's 2018 "fsyncgate" showed that a failed fsync followed by a retry could silently drop data on Linux.

A second axis is **single-object vs multi-object** operations:

```text
Single-object atomicity/isolation       Multi-object transaction
--------------------------------        ------------------------
Write 20 KB JSON doc; crash midway  ->   BEGIN
  never leave half a document              UPDATE accounts SET bal = bal - 100 WHERE id = 1;
Concurrent writers to one key       ->     UPDATE accounts SET bal = bal + 100 WHERE id = 2;
  atomic increment, CAS                     INSERT INTO ledger ...;
                                          COMMIT   -- all three or none
```

Nearly every storage engine provides single-object atomicity (via a log) and isolation (via a per-object lock). Features like Cassandra's "lightweight transactions" or a MongoDB single-document update are single-object compare-and-set, not transactions in the multi-object sense. Multi-object transactions need a way to know which reads and writes belong together, typically the client connection's `BEGIN ... COMMIT` scope.

Multi-object transactions matter more than they first appear: foreign-key references between rows, denormalized counters that must match the rows they count (unread-message count vs the messages), and secondary indexes that must match the base table are all multi-object invariants.

### Tradeoffs

| Choice | You gain | You pay |
|---|---|---|
| Full multi-object ACID | Simple reasoning; safe retries | Coordination cost; harder to partition; latency under contention |
| Single-object atomic ops only | Scales trivially across partitions | Invariants spanning objects become application problems |
| No transactions (BASE) | Max availability, low latency | Every invariant needs bespoke reconciliation |
| Distributed ACID ([2PC](09-consistency-and-consensus.md#two-phase-commit), Spanner-style) | Cross-partition invariants | Cross-region latency per commit, blocking on coordinator failure if not built on consensus |

### Proper Use Cases

- Money movement: double-entry ledger writes where the debit, credit and journal row must commit together.
- Order placement: insert order, insert line items, decrement stock, reserve payment authorization ID in one unit.
- Maintaining denormalized aggregates (follower counts, unread counts) alongside the rows they summarize.
- Schema-backed workflows with foreign keys, such as creating a tenant together with its default roles and admin user.
- Transactional outbox: write the business row and the outgoing event row in the same transaction, so a [CDC](11-stream-processing.md#change-data-capture) relay publishes exactly what committed.
- Idempotent request handling: insert the idempotency key and the side effect atomically.

### When Not to Use / Pitfalls

- **Assuming "ACID" means serializable.** PostgreSQL, Oracle and SQL Server default to read committed; MySQL defaults to a repeatable read that is weaker than snapshot isolation in important ways.
- **Assuming C is the database's job.** If the invariant is not expressed as a constraint, only correct transaction logic (plus adequate isolation) preserves it.
- **Retrying blindly.** If the commit succeeded but the acknowledgment was lost, a naive retry runs the transaction twice. Use an idempotency key or a deduplication table. Retrying on overload amplifies overload; retrying permanent errors (constraint violations) is pointless; side effects outside the database (emails, HTTP calls) are not rolled back.
- **ORMs that swallow aborts.** Some frameworks log and continue on a failed commit, losing user input instead of retrying.
- **Holding transactions open across user think-time or remote calls.** It inflates lock hold times, blocks VACUUM in PostgreSQL, and grows undo in InnoDB/Oracle.

### Real-World Systems

- **PostgreSQL, MySQL/InnoDB, Oracle, SQL Server, SQLite**: full multi-object ACID on a single node; differ widely on default isolation.
- **MongoDB**: single-document atomicity always; multi-document transactions since 4.0 (replica sets) and 4.2 (sharded clusters), with snapshot semantics and a 60-second default lifetime.
- **DynamoDB**: `TransactWriteItems`/`TransactGetItems` (up to 100 items) built on a coordinator plus timestamp ordering; single-item conditional writes otherwise.
- **Cassandra/ScyllaDB**: single-partition lightweight transactions (Paxos-based CAS); no general multi-partition transactions in classic releases. Cassandra's newer Accord-based transactions aim to change that.
- **Spanner, CockroachDB, TiDB, YugabyteDB, FoundationDB**: distributed ACID across partitions, demonstrating that the 2010s claim "transactions don't scale" was about implementations, not fundamentals.
- **Kafka**: transactions make writes to multiple partitions plus consumer offset commits atomic, the basis of [exactly-once stream processing](11-stream-processing.md#exactly-once-stream-processing).

### Related Patterns

- [Write-Ahead Log](03-storage-and-retrieval.md#write-ahead-log) — the mechanism behind atomicity and durability.
- [Read Committed](#read-committed) — the weakest isolation level most databases offer by default.
- [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit) — atomic commit across nodes or systems.
- [End-to-End Argument](12-future-of-data-systems.md#end-to-end-argument) — why database transactions alone do not make a request exactly-once.
- EIP: Transactional Client (see the `enterprise-integration-patterns` skill) — the messaging-side analog.

---

## Read Committed

> **Intent:** Guarantee that a transaction never sees another transaction's uncommitted data (no dirty reads) and never overwrites another transaction's uncommitted data (no dirty writes).

### Problem

Below read committed (read uncommitted, or no isolation at all), two anomalies make transactions nearly useless.

**Dirty read.** One transaction sees a partial, possibly-to-be-rolled-back state of another:

```sql
-- accounts: id=1 balance=500, id=2 balance=500
-- T1 (transfer 100)                         -- T2 (report)
BEGIN;
UPDATE accounts SET balance = 400 WHERE id = 1;
                                             BEGIN;
                                             SELECT balance FROM accounts WHERE id = 1;  -- 400 (dirty!)
                                             SELECT balance FROM accounts WHERE id = 2;  -- 500
                                             -- reports total 900; money vanished
UPDATE accounts SET balance = 600 WHERE id = 2;
ROLLBACK;  -- e.g. constraint failure; T2 acted on data that never existed
```

**Dirty write.** Two transactions each write several objects, and their writes interleave so the final state mixes both. The classic case is a car sale that updates the listing's buyer and the invoice's recipient:

```sql
-- T_Alice                                    -- T_Bob
BEGIN;                                        BEGIN;
UPDATE listings SET buyer='Alice' WHERE car=7;
                                              UPDATE listings SET buyer='Bob'   WHERE car=7;  -- overwrites uncommitted value
                                              UPDATE invoices SET to='Bob'      WHERE car=7;
UPDATE invoices SET to='Alice' WHERE car=7;
COMMIT;                                       COMMIT;
-- Result: listing says Bob bought it, invoice goes to Alice.
```

Dirty writes also break rollback: if T1 writes x, T2 overwrites x, and T1 aborts, restoring T1's before-image would wipe out T2's write.

### How It Works

**Preventing dirty writes:** row-level exclusive locks. A transaction acquires a write lock on each row it modifies and holds it until commit or abort. A second writer to the same row blocks. Virtually every database does this at every isolation level, including read uncommitted.

**Preventing dirty reads:** two options.

1. Take a short shared lock for each read, which blocks while a writer holds the exclusive lock. One long write transaction then stalls every reader of those rows, so most databases avoid it. SQL Server's traditional default (`READ_COMMITTED_SNAPSHOT OFF`) does work this way.
2. Keep the last committed version alongside the in-progress version and serve readers the committed one. This is MVCC with a per-statement snapshot: in PostgreSQL's read committed, each *statement* takes a fresh snapshot.

```mermaid
sequenceDiagram
    participant T1 as T1 (writer)
    participant DB as Row x
    participant T2 as T2 (reader)
    T1->>DB: UPDATE x = 3 (old committed x = 2 retained)
    T2->>DB: SELECT x
    DB-->>T2: 2 (committed version)
    T1->>DB: COMMIT
    T2->>DB: SELECT x
    DB-->>T2: 3 (new statement, new snapshot)
```

PostgreSQL adds one more rule that matters for lost updates. When an `UPDATE` in read committed finds that its target row was modified by a transaction that has since committed, it waits for that transaction, then **re-evaluates the `WHERE` clause against the newest row version** and applies the update to it (the EvalPlanQual recheck). That is why `UPDATE counters SET n = n + 1` is safe in read committed even though a read-then-write in application code is not.

### Tradeoffs

Read committed is cheap: readers never block writers and writers never block readers (in MVCC implementations), with only one extra version per row being modified. The price is that it permits everything above it on the anomaly ladder:

**Nonrepeatable read / read skew.** Because each statement sees a different snapshot, a transaction can observe the database at two different points in time:

```text
Alice has two accounts, 500 each. A transfer of 100 runs concurrently.

Alice's read txn:  SELECT bal FROM acct WHERE id=1;  --> 500
Transfer txn:          BEGIN; UPDATE acct SET bal=bal+100 WHERE id=1;   -- 600
                              UPDATE acct SET bal=bal-100 WHERE id=2;   -- 400
                       COMMIT;
Alice's read txn:  SELECT bal FROM acct WHERE id=2;  --> 400
                   Total seen: 900. Repeat the first read: 600 (nonrepeatable).
```

For an interactive user this is a transient glitch that disappears on refresh. For a backup, an analytic query, a consistency checker or a migration that copies tables one by one, it produces permanently wrong output. It also permits lost updates and write skew.

| Level | Read cost | Write cost | Anomalies left |
|---|---|---|---|
| Read uncommitted | none | row X-locks | dirty read and everything below |
| Read committed (MVCC) | snapshot per statement | row X-locks + 1 old version | read skew, lost update, write skew, phantoms |
| Read committed (locking) | short S-locks, readers block on writers | row X-locks | same, plus reader stalls |

### Proper Use Cases

- High-throughput OLTP where every transaction is a single statement or uses atomic `UPDATE ... SET x = x + ?` and constraints for its invariants.
- Queue consumers using `SELECT ... FOR UPDATE SKIP LOCKED` to claim jobs; the explicit lock carries the correctness.
- Web request handlers that read a few rows for display, where a momentary inconsistent view is harmless.
- Ingestion pipelines doing idempotent upserts (`INSERT ... ON CONFLICT DO UPDATE`).
- Workloads where long-running snapshots are undesirable because they hold back garbage collection (VACUUM, purge).

### When Not to Use / Pitfalls

- **Read-modify-write in application code** (`SELECT n` then `UPDATE SET n = :n+1`) loses updates under read committed. See [Preventing Lost Updates](#preventing-lost-updates).
- **Check-then-act invariants** ("only book if no overlapping booking exists") are not protected. See [Write Skew and Phantoms](#write-skew-and-phantoms).
- **Multi-statement reports and backups** see read skew; use a snapshot (`REPEATABLE READ`, `pg_dump`'s snapshot, `mysqldump --single-transaction`).
- **Assuming read committed is uniform across vendors.** SQL Server's locking RC blocks readers behind writers; Oracle and PostgreSQL never do; MySQL's RC uses a fresh read view per statement, like PostgreSQL.
- **Read uncommitted is almost never what you want.** PostgreSQL silently treats it as read committed.

### Real-World Systems

- **PostgreSQL**: default level; per-statement snapshot; UPDATE re-check on the latest version.
- **Oracle**: default level; reconstructs read-consistent row versions from undo segments.
- **SQL Server**: default level; lock-based unless `READ_COMMITTED_SNAPSHOT ON` (RCSI), which is the default on Azure SQL Database and keeps old versions in the tempdb version store (or the persistent version store under Accelerated Database Recovery).
- **MySQL/InnoDB**: available but not default; each consistent read builds a new read view; gap locking is mostly disabled at this level.
- **CockroachDB**: added a `READ COMMITTED` level in the 23.2/24.1 era, mainly for migrations from PostgreSQL; it defaulted to serializable for its whole earlier history.

### Related Patterns

- [Snapshot Isolation](#snapshot-isolation) — fixes read skew by pinning one snapshot per transaction.
- [Preventing Lost Updates](#preventing-lost-updates) — what read committed leaves to the application.
- [Two-Phase Locking](#two-phase-locking) — the lock-based alternative that also prevents dirty reads.
- [Read-Your-Writes Consistency](05-replication.md#read-your-writes-consistency) — a different, replication-level guarantee that is often confused with isolation.

---

## Snapshot Isolation

> **Intent:** Let each transaction read from a consistent, point-in-time snapshot of the whole database, so long reads see no concurrent changes and never block or are blocked by writers.

### Problem

Read skew (above) makes read committed unsuitable for anything that reads many rows and expects them to be mutually consistent: backups, analytic queries, integrity checks, and any business logic that reads several related rows and computes from them. Locking every row read until commit would fix it, but then a 30-minute backup blocks all writers.

### How It Works

Snapshot isolation (SI) is implemented with **multi-version concurrency control (MVCC)**: the database keeps several committed versions of each row, tagged with the transaction that created them, and each transaction reads the versions visible as of its start. The governing slogan is *readers never block writers, and writers never block readers*. Writes still take row locks to prevent dirty writes.

**Visibility rules.** Each transaction receives a monotonically increasing transaction ID (txid). When transaction T starts, the database records which transactions are still in progress. A row version is visible to T if and only if:

1. the transaction that created it had already **committed** when T started (not in-progress at T's start, not aborted, and not a txid issued after T started), and
2. the row version is either not marked deleted, or the deleting transaction had **not** committed at T's start.

T always sees its own writes.

**PostgreSQL specifics.** Every tuple header carries `xmin` (the txid that inserted this version) and `xmax` (the txid that deleted it or superseded it via UPDATE, or 0 if live). An `UPDATE` never overwrites in place: it sets `xmax` on the old tuple and inserts a new tuple whose `xmin` is the updater. A snapshot is the triple `(xmin, xmax, xip[])`: the oldest still-active txid, the first not-yet-assigned txid, and the list of txids in progress at snapshot time. Commit status lives in `pg_xact` (formerly clog), cached in per-tuple hint bits.

```text
Account 2 history in the heap (balance updates by txids 5, 13):

  ctid  xmin  xmax  balance
  (0,1)    3     5      500     created by 3, superseded by 5
  (0,2)    5    13      400     created by 5, superseded by 13
  (0,3)   13     0      450     current

Snapshot of txid 12, taken when txids 10 and 11 were in progress:
  xmin=10, xmax=12, xip=[10,11]

  (0,1): xmin 3 committed and visible, but xmax 5 committed before snapshot -> deleted, invisible
  (0,2): xmin 5 visible; xmax 13 >= snapshot.xmax -> not yet deleted for us -> VISIBLE (400)
  (0,3): xmin 13 >= snapshot.xmax -> created "in the future" -> invisible
```

Old versions become garbage once no live snapshot can see them. PostgreSQL's `VACUUM` reclaims them; a single long-running transaction (or abandoned replication slot, or `idle in transaction` session) pins the horizon, so tables and indexes bloat. Because txids are 32-bit, VACUUM must also "freeze" old tuples before wraparound. HOT (heap-only tuple) updates avoid creating new index entries when no indexed column changes.

**Undo-log MVCC (InnoDB, Oracle).** These engines keep the newest version in place and reconstruct older versions by following undo records. InnoDB stores hidden `DB_TRX_ID` and `DB_ROLL_PTR` columns per row; a *read view* (equivalent to PostgreSQL's snapshot) decides how far back down the undo chain to walk. Oracle's ORA-01555 "snapshot too old" is what happens when the required undo has been overwritten. SQL Server keeps row versions in tempdb (or a persistent version store).

**Indexes under MVCC.** Either the index points at all versions and readers filter (PostgreSQL), or the structure is itself copy-on-write: an append-only B-tree whose root changes on every write, so each root is a consistent snapshot (CouchDB, LMDB, Datomic). The second approach needs compaction but makes snapshot reads trivial.

**Naming chaos.** SQL-92 defined isolation levels in terms of three phenomena, before SI was formally described (Berenson et al., 1995, "A Critique of ANSI SQL Isolation Levels"). SI therefore has no standard name:

| Database | Level name | What you actually get |
|---|---|---|
| PostgreSQL ≥ 9.1 | `REPEATABLE READ` | True SI, with first-updater-wins lost-update detection |
| PostgreSQL < 9.1 | `SERIALIZABLE` | SI (now available as true SSI) |
| Oracle | `SERIALIZABLE` | SI, *not* serializable; write skew is possible |
| SQL Server | `SNAPSHOT` | SI, with update-conflict detection |
| SQL Server | `REPEATABLE READ` | Lock-based: shared locks held to commit, no snapshot, phantoms possible |
| MySQL/InnoDB | `REPEATABLE READ` (default) | Snapshot for plain `SELECT`s, but writes and locking reads see the *latest* committed data; no lost-update detection |
| IBM Db2 | `REPEATABLE READ` | Means serializable (their RS is the ANSI "repeatable read") |

### Tradeoffs

SI's costs are storage for old versions, background garbage collection, and a horizon problem with long transactions. In exchange, read-only transactions are entirely lock-free and always consistent. SI does **not** give serializability: it prevents dirty reads, dirty writes, read skew and (in most implementations) lost updates, but it permits [write skew](#write-skew-and-phantoms). Version-store MVCC (PostgreSQL) makes rollback free and reads of old versions cheap but needs VACUUM; undo-log MVCC keeps the heap compact but makes long-running readers walk long undo chains.

### Proper Use Cases

- **Backups and dumps**: `pg_dump` and `mysqldump --single-transaction` export a consistent image without blocking writers.
- **Long analytic or reporting queries** on an OLTP database or read replica.
- **Integrity checkers** that compare totals across tables (ledger sums, referential audits).
- **Read-mostly business logic** that reads several related rows (order plus line items plus customer tier) and must see them as of one instant.
- **Change Data Capture bootstraps**: Debezium takes a consistent snapshot, records the log position, then streams changes from that position.
- **Distributed snapshot reads**: Spanner and CockroachDB "AS OF SYSTEM TIME" / stale reads for low-latency, lock-free reads.

### When Not to Use / Pitfalls

- **Treating SI as serializable.** Oracle's `SERIALIZABLE` level is the classic trap: write skew passes silently.
- **Assuming MySQL's RR is SI.** An `UPDATE` or `SELECT ... FOR UPDATE` in InnoDB RR reads the latest committed row, not the snapshot, so a transaction can *read* one value and then *update based on another*, and concurrent read-modify-write cycles lose updates without any error.
- **Long-lived snapshots** cause bloat and vacuum or purge lag; set `idle_in_transaction_session_timeout` and statement timeouts.
- **Snapshot taken late.** In PostgreSQL the RR snapshot is taken at the first statement, not at `BEGIN`. In MySQL use `START TRANSACTION WITH CONSISTENT SNAPSHOT` if you need it pinned immediately.
- **Replica lag still applies**: a snapshot on an async replica is consistent but stale.

### Real-World Systems

- **PostgreSQL**: xmin/xmax heap MVCC; RR = SI; SERIALIZABLE = SSI built on top.
- **MySQL/InnoDB**: undo-log MVCC; "consistent nonlocking reads" under RR. Jepsen's 2023 analysis of MySQL 8.0.34 documented that its RR admits anomalies that SI forbids, including lost updates.
- **Oracle**: undo-based read consistency since the 1980s.
- **SQL Server**: `ALLOW_SNAPSHOT_ISOLATION` plus `SNAPSHOT` level; RCSI for statement-level snapshots.
- **CockroachDB / Spanner / TiDB / YugabyteDB**: MVCC keyed by hybrid-logical or TrueTime timestamps rather than txid lists, so a snapshot is a single timestamp. TiDB's default "repeatable read" is SI.
- **FoundationDB**: MVCC with a 5-second transaction window, an explicit design choice to bound version storage.
- **Iceberg / Delta Lake**: table-level snapshot isolation for analytics; each commit produces a new immutable snapshot (manifest list), readers pin one.

### Related Patterns

- [Read Committed](#read-committed) — the per-statement-snapshot predecessor.
- [Serializable Snapshot Isolation](#serializable-snapshot-isolation) — adds conflict detection on top of SI.
- [Write Skew and Phantoms](#write-skew-and-phantoms) — the anomaly SI does not prevent.
- [B-Trees](03-storage-and-retrieval.md#b-trees) — copy-on-write B-trees as a snapshot mechanism.
- [Change Data Capture](11-stream-processing.md#change-data-capture) — consistent snapshot plus log offset as the bootstrap.

---

## Preventing Lost Updates

> **Intent:** Stop concurrent read-modify-write cycles on the same object from silently discarding one another's changes.

### Problem

A lost update happens when two transactions read the same value, each computes a new value from what it read, and each writes back. The second write clobbers the first. Both transactions committed, and no error was raised.

```sql
-- counters: id='page:42', n = 41
-- T1                                         -- T2
BEGIN;                                        BEGIN;
SELECT n FROM counters WHERE id='page:42';    -- 41
                                              SELECT n FROM counters WHERE id='page:42';  -- 41
UPDATE counters SET n = 42 WHERE id='page:42';
COMMIT;
                                              UPDATE counters SET n = 42 WHERE id='page:42';
                                              COMMIT;
-- Two increments, final value 42. One increment lost.
```

The same shape appears in: updating a JSON document (two users each add a tag to an array), editing a wiki page (save overwrites someone else's edit), decrementing stock, and adjusting an account balance. It occurs under read committed everywhere and under MySQL's repeatable read.

### How It Works

There are five standard remedies, roughly in order of preference.

**1. Atomic write operations.** Push the computation into the database so the read and write happen under the row's exclusive lock (or on a single thread):

```sql
UPDATE counters SET n = n + 1 WHERE id = 'page:42';
UPDATE inventory SET qty = qty - 1 WHERE sku = 'X' AND qty >= 1;  -- check rowcount = 1
UPDATE docs SET body = jsonb_set(body, '{tags}', (body->'tags') || '"urgent"') WHERE id = 7;
```

MongoDB's `$inc`/`$push`, Redis `INCR`/`HINCRBY`, and DynamoDB `UpdateExpression: ADD` are the same idea. Under PostgreSQL read committed, the blocked second `UPDATE` re-reads the newest committed version, so both increments apply.

**2. Explicit locking (`SELECT ... FOR UPDATE`).** When the logic is too complex to express as one statement, lock the rows you will modify at read time:

```sql
BEGIN;
SELECT * FROM figures WHERE game_id = 222 AND name = 'robot_1' FOR UPDATE;
-- application validates the move against game rules ...
UPDATE figures SET position = 'c4' WHERE id = 1234;
COMMIT;
```

A concurrent `FOR UPDATE` on the same rows blocks until the first commits. Variants: `FOR NO KEY UPDATE` (PostgreSQL, does not block foreign-key checks), `FOR SHARE`, `NOWAIT`, and `SKIP LOCKED` for job queues.

**3. Automatic lost-update detection.** Let transactions run in parallel under snapshot isolation; if a transaction tries to update a row that another transaction has modified and committed since its snapshot was taken, abort it (*first-updater-wins*):

```sql
-- PostgreSQL, both at REPEATABLE READ
-- T1                                         -- T2
BEGIN ISOLATION LEVEL REPEATABLE READ;        BEGIN ISOLATION LEVEL REPEATABLE READ;
SELECT n FROM counters WHERE id='page:42';    SELECT n FROM counters WHERE id='page:42';  -- both 41
UPDATE counters SET n = 42 WHERE id='page:42';
                                              UPDATE counters SET n = 42 WHERE id='page:42';  -- blocks on T1's row lock
COMMIT;
                                              -- ERROR: could not serialize access due to concurrent update (SQLSTATE 40001)
                                              ROLLBACK;  -- application retries; re-reads 42, writes 43
```

PostgreSQL RR/SERIALIZABLE, Oracle SERIALIZABLE (ORA-08177), and SQL Server SNAPSHOT (error 3960) all detect this. **MySQL/InnoDB REPEATABLE READ does not**: T2's `UPDATE` waits for T1's lock, then performs a "current read" of the latest committed row and proceeds, so T2 overwrites 42 with 42 and both commit. (Recent MariaDB releases added an `innodb_snapshot_isolation` setting that raises an error here; stock MySQL still does not.) Automatic detection is attractive because it needs no application code: the database simply refuses the unsafe interleaving.

**4. Compare-and-set (optimistic concurrency).** Make the write conditional on the value being unchanged since you read it, usually via a version column:

```sql
SELECT body, version FROM wiki_pages WHERE id = 1234;          -- version = 17
UPDATE wiki_pages SET body = :new, version = 18
 WHERE id = 1234 AND version = 17;                              -- 0 rows -> conflict, re-read and merge/retry
```

Caveat: if the database evaluates the `WHERE` against an old snapshot rather than the current row, the CAS can succeed incorrectly. In PostgreSQL and MySQL the `UPDATE` sees the latest committed version, so this pattern is sound; verify for other engines. HTTP's `ETag`/`If-Match`, DynamoDB `ConditionExpression`, etcd `Txn(Compare(ModRevision...))`, ZooKeeper's versioned `setData`, Elasticsearch's `if_seq_no`/`if_primary_term`, and ORM `@Version` / `lock_version` columns all implement it.

**5. Conflict resolution in replicated systems.** With [multi-leader](05-replication.md#multi-leader-replication) or [leaderless](05-replication.md#leaderless-replication) replication there is no single copy to lock or CAS. Instead, allow concurrent writes to create siblings and resolve them by merging ([Conflict Resolution](05-replication.md#conflict-resolution)), or use commutative operations (CRDT counters and sets in Riak, Redis Enterprise active-active, Automerge). Last-write-wins, the default in Cassandra and many others, *is* lost update by design.

### Tradeoffs

| Technique | Concurrency | App complexity | Failure mode |
|---|---|---|---|
| Atomic op | Highest (single row lock, short) | Lowest | Only works if logic fits one expression |
| `FOR UPDATE` | Serializes writers on those rows | Medium; easy to forget one code path | Deadlocks if lock order varies |
| Auto-detect (SI) | Optimistic; parallel until conflict | Must retry on 40001 | Abort storms under hot-row contention |
| CAS / version column | Optimistic | Must check rowcount and retry | Silent bug if rowcount ignored |
| CRDT / merge | No coordination | Data type must be mergeable | Not all invariants are expressible |

### Proper Use Cases

- View counters, like counts, rate-limit buckets: `UPDATE ... SET n = n + 1` or Redis `INCRBY`.
- Inventory decrement with a floor: `UPDATE ... SET qty = qty - :k WHERE qty >= :k`, checking rowcount.
- Collaborative document or wiki edits via REST: `ETag` + `If-Match`, returning 412 on mismatch and letting the client merge.
- Game state or workflow state machines with complex validation: `SELECT ... FOR UPDATE` on the entity, validate, update.
- Job queues in PostgreSQL: `SELECT ... FOR UPDATE SKIP LOCKED LIMIT 1` to claim work without contention.
- Leader-written configuration in etcd/ZooKeeper: CAS on the key's revision.

### When Not to Use / Pitfalls

- **ORMs that load an entity, mutate it in memory and save the whole row** are lost-update machines by default. Enable optimistic locking or use atomic update statements.
- **Relying on SI detection on MySQL.** It does not exist in InnoDB RR; use `FOR UPDATE` or atomic statements.
- **Ignoring the affected-row count** on a CAS or conditional update.
- **Inconsistent lock order** across code paths with `FOR UPDATE` produces deadlocks; lock in a canonical order (for example by primary key).
- **Hot rows** (one global counter) serialize all writers no matter which technique you choose; shard the counter into N rows and sum on read.
- **LWW in Cassandra or DynamoDB global tables** silently discards concurrent writes; do not use plain overwrite for read-modify-write data there.

### Real-World Systems

- **PostgreSQL**: atomic `UPDATE` with re-check in RC; first-updater-wins in RR/SERIALIZABLE; rich `FOR UPDATE` variants.
- **MySQL/InnoDB**: atomic `UPDATE` and `FOR UPDATE` work; no automatic detection in RR.
- **Oracle / SQL Server**: detection under `SERIALIZABLE` / `SNAPSHOT`; SQL Server also offers `UPDLOCK` hints.
- **MongoDB**: atomic single-document operators; write conflicts in multi-document transactions raise `WriteConflict` (a transient, retryable error).
- **Redis**: single-threaded atomic commands; `WATCH`/`MULTI`/`EXEC` for optimistic CAS; Lua scripts for compound logic.
- **DynamoDB, etcd, ZooKeeper, Cassandra LWT, Elasticsearch**: conditional writes / CAS.
- **Riak, Automerge, Redis CRDB**: CRDTs for replication-safe concurrent updates.

### Related Patterns

- [Snapshot Isolation](#snapshot-isolation) — the level at which automatic detection usually lives.
- [Write Skew and Phantoms](#write-skew-and-phantoms) — the generalization to different objects.
- [Conflict Resolution](05-replication.md#conflict-resolution) — the replicated-system answer.
- [Version Vectors](05-replication.md#version-vectors) — detecting concurrent writes without a single leader.
- [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens) — CAS-style protection against stale lock holders.

---

## Write Skew and Phantoms

> **Intent:** Recognize and prevent the anomaly in which concurrent transactions each read an overlapping set of data, check an invariant, and then write *different* objects so that together they violate the invariant.

### Problem

Write skew is a generalization of lost update that snapshot isolation does not catch. Two transactions read the same set of objects, make a decision based on that read, and then each updates a *different* object. Neither overwrote the other, so there is no write-write conflict for SI to detect, yet the combined result is something no serial order could produce.

**Doctors on call.** Hospital invariant: at least one doctor on call per shift. Alice and Bob are both on call and both feel unwell; each clicks "go off call" at the same moment.

```sql
-- doctors(name, shift_id, on_call): ('Alice',1234,true), ('Bob',1234,true)
-- T_Alice (REPEATABLE READ / SI)                       -- T_Bob (REPEATABLE READ / SI)
BEGIN;                                                  BEGIN;
SELECT count(*) FROM doctors
 WHERE on_call AND shift_id = 1234;   -- 2
                                                        SELECT count(*) FROM doctors
                                                         WHERE on_call AND shift_id = 1234;  -- 2
UPDATE doctors SET on_call = false
 WHERE name = 'Alice' AND shift_id = 1234;
                                                        UPDATE doctors SET on_call = false
                                                         WHERE name = 'Bob' AND shift_id = 1234;
COMMIT;                                                 COMMIT;
-- Both commit. Nobody is on call. Different rows were written, so SI saw no conflict.
```

**Meeting-room booking.**

```sql
-- T1 and T2 both run, concurrently, for room 123, 12:00-13:00
BEGIN;
SELECT count(*) FROM bookings
 WHERE room_id = 123
   AND end_time   > '2026-10-20 12:00'
   AND start_time < '2026-10-20 13:00';   -- 0 in both transactions
INSERT INTO bookings (room_id, start_time, end_time, user_id)
VALUES (123, '2026-10-20 12:00', '2026-10-20 13:00', :me);
COMMIT;                                   -- both commit: double booking
```

**Username claim.** Both transactions run `SELECT 1 FROM users WHERE username = 'mz'`, both see nothing, both `INSERT`. Two accounts share a handle.

**Double-spend.** A ledger stores entries rather than a balance:

```sql
-- balance = SUM(amount) = 100
-- T1 (spend 80)                                  -- T2 (spend 70)
BEGIN;                                            BEGIN;
SELECT sum(amount) FROM ledger WHERE acct = 9;    SELECT sum(amount) FROM ledger WHERE acct = 9;   -- both 100
INSERT INTO ledger VALUES (9, -80, 'coffee machine');
                                                  INSERT INTO ledger VALUES (9, -70, 'flight');
COMMIT;                                           COMMIT;
-- balance = -50; the "no overdraft" check passed twice.
```

The same shape appears in multiplayer games (two players move different pieces to the same square) and in "at most N concurrent sessions per license" checks.

### How It Works

All the examples share a three-step pattern:

```text
1. SELECT rows matching some search condition         (read set R)
2. Application decides, based on R, that it may proceed
3. INSERT/UPDATE/DELETE something that, if done first,
   would have changed the result of step 1           (write invalidates R)
```

When step 3 *modifies rows that step 1 returned* (doctors), the conflict is on existing rows, and `SELECT ... FOR UPDATE` on the rows read fixes it:

```sql
BEGIN;
SELECT * FROM doctors WHERE on_call AND shift_id = 1234 FOR UPDATE;  -- locks Alice and Bob rows
-- second transaction blocks here until the first commits, then sees count = 1
UPDATE doctors SET on_call = false WHERE name = 'Alice' AND shift_id = 1234;
COMMIT;
```

(PostgreSQL rejects `FOR UPDATE` with aggregates, so select the rows and count in the application or in a CTE.)

When step 3 *inserts* a row that would have matched step 1's condition (bookings, usernames, ledger entries), there is nothing to lock: the rows step 1 should lock do not exist yet. A write in one transaction that changes the result of a search query in another is a **phantom**. Snapshot isolation prevents phantoms for read-only queries (the snapshot hides the new row), but not phantoms that cause write skew.

Formally (Adya's framework), write skew is the cycle `T1 --rw--> T2 --rw--> T1`: each transaction read something the other later wrote, creating two read-write anti-dependencies. Berenson et al. call it A5B; read skew is A5A, lost update is P4.

```mermaid
flowchart LR
    T1["T_Alice<br/>reads {Alice, Bob}<br/>writes Alice"] -- "rw: T_Bob read Alice,<br/>T_Alice overwrote it" --> T2
    T2["T_Bob<br/>reads {Alice, Bob}<br/>writes Bob"] -- "rw: T_Alice read Bob,<br/>T_Bob overwrote it" --> T1
```

Remedies, from most to least targeted:

1. **Declarative constraint** if the invariant fits one: `UNIQUE (username)` solves the username race outright; a PostgreSQL exclusion constraint solves room booking:
   ```sql
   CREATE EXTENSION btree_gist;
   ALTER TABLE bookings ADD CONSTRAINT no_overlap
     EXCLUDE USING gist (room_id WITH =, tstzrange(start_time, end_time) WITH &&);
   ```
2. **Change the data model so the conflict is on one row**: keep a `balance` column and spend with `UPDATE accounts SET balance = balance - 80 WHERE id = 9 AND balance >= 80` (now a lost-update problem, solved by atomic ops).
3. **Lock a parent or proxy row** with `FOR UPDATE` (lock the `shifts` row 1234, the `rooms` row 123). If no natural row exists, create one: [Materializing Conflicts](#materializing-conflicts).
4. **Run at a truly serializable level**: [Two-Phase Locking](#two-phase-locking) or [SSI](#serializable-snapshot-isolation) detect or block both the row-level and phantom cases with no schema change.

### Tradeoffs

Constraints are the cheapest and most reliable, but only a handful of invariant shapes are expressible (uniqueness, foreign keys, CHECK on one row, exclusion). Remodeling onto a single row makes the invariant cheap to enforce but turns that row into a contention point. Explicit locks work everywhere but scatter concurrency logic through the code, and one forgotten path re-opens the bug. Serializable isolation catches everything, including cases nobody thought of, at the cost of aborts or blocking and the need for a retry loop.

### Proper Use Cases

Recognize these as write-skew-prone and choose a remedy deliberately:

- On-call rotations, "at least one approver must remain", "at least one admin per org" (delete or demote checks).
- Room, seat, appointment and rental bookings with overlapping time ranges.
- Unique claims: usernames, short URLs, coupon codes, invoice numbers.
- Balance or quota checks against a sum of entries (ledgers, credits, API quota).
- Inventory allocation across warehouses where the check spans multiple rows.
- License or seat limits ("at most 5 active devices").

### When Not to Use / Pitfalls

- **Believing SI or Oracle `SERIALIZABLE` prevents this.** They do not.
- **`FOR UPDATE` on a query that returns zero rows locks nothing** (except gap locks in InnoDB at RR/SERIALIZABLE). The booking and username cases are not fixed by adding `FOR UPDATE` in PostgreSQL.
- **Application-level checks in microservices** ("call inventory service, then call order service") have the same race, with no database to help; they need reservations, sagas or a single owning service.
- **Reading through a cache or replica** for the check moves the read out of the transaction entirely.
- **Mixing isolation levels**: in PostgreSQL, SSI only protects transactions that all run at `SERIALIZABLE`; one RC writer can still produce the anomaly.

### Real-World Systems

- **PostgreSQL**: exclusion constraints; SSI at `SERIALIZABLE` detects both row and phantom write skew.
- **MySQL/InnoDB**: next-key (gap) locks under locking reads at RR and SERIALIZABLE block phantom inserts into scanned ranges; plain `SELECT` at RR does not lock.
- **Oracle**: SI only; use `FOR UPDATE`, constraints or materialized conflicts.
- **SQL Server**: `SERIALIZABLE` uses key-range locks; `SNAPSHOT` permits write skew.
- **CockroachDB, Spanner, FoundationDB**: serializable by default, so write skew is prevented (read refresh / timestamp cache, 2PL with TrueTime, and read-conflict-range checking respectively).

### Related Patterns

- [Preventing Lost Updates](#preventing-lost-updates) — the single-object special case.
- [Materializing Conflicts](#materializing-conflicts) — turning a phantom into a lockable row.
- [Serializable Snapshot Isolation](#serializable-snapshot-isolation) — detects the rw-dependency cycle.
- [Constraints via Logs](12-future-of-data-systems.md#constraints-via-logs) — enforcing uniqueness by routing claims through one partition.

---

## Materializing Conflicts

> **Intent:** Turn a phantom (a conflict over rows that do not yet exist) into a conflict over concrete, pre-existing rows that ordinary row locks can protect.

### Problem

In the meeting-room and double-spend examples, the transactions conflict over the *absence* of rows. `SELECT ... FOR UPDATE` returns nothing, so nothing gets locked, and both transactions insert. Without serializable isolation (or a constraint that captures the invariant), the database has no object on which to detect the conflict.

### How It Works

Introduce a table whose rows stand for the things that could conflict, populate it ahead of time, and lock the relevant rows before doing the check.

```sql
-- One row per room per 15-minute slot, generated for the next 6 months
CREATE TABLE room_slots (
  room_id  int,
  slot     timestamptz,
  PRIMARY KEY (room_id, slot)
);

-- Booking 12:00-13:00 in room 123
BEGIN;
SELECT * FROM room_slots
 WHERE room_id = 123
   AND slot >= '2026-10-20 12:00' AND slot < '2026-10-20 13:00'
 ORDER BY slot
 FOR UPDATE;                      -- locks 4 rows; a concurrent booker of any overlapping slot blocks
SELECT count(*) FROM bookings     -- now safe: no one else can be checking the same slots
 WHERE room_id = 123 AND end_time > '...12:00' AND start_time < '...13:00';
INSERT INTO bookings ...;
COMMIT;
```

```text
T1: lock slots 12:00,12:15,12:30,12:45 ──check──insert──COMMIT (releases)
T2:         lock 12:30 ............waits............ acquires ──check: 1 overlap──ABORT/reject
```

Simpler variants when a natural parent exists:

- **Lock the parent row.** For doctors: `SELECT * FROM shifts WHERE id = 1234 FOR UPDATE` at the top of every on-call change. For the ledger: `SELECT * FROM accounts WHERE id = 9 FOR UPDATE` before summing entries.
- **Claim table with a primary key.** For usernames: a `usernames(name PRIMARY KEY)` table; the insert itself is the lock, and the unique index arbitrates.
- **Advisory locks** (no table needed): `SELECT pg_advisory_xact_lock(hashtextextended('room:123', 0));` serializes all bookers of room 123 for the rest of the transaction. MySQL's `GET_LOCK()` is similar but session-scoped.

### Tradeoffs

Materializing conflicts works at read committed and snapshot isolation, on any database with row locks, and its blocking behavior is predictable. But it leaks a concurrency-control mechanism into the data model; requires pre-population and maintenance (who generates next year's slots?); forces an arbitrary granularity (15-minute slots cannot express a 10-minute booking without finer slots and more locks); and is only as good as discipline, since every code path that could violate the invariant must take the same lock. Coarse parent-row locks are simple but serialize all writers under that parent. Kleppmann treats it as a last resort when serializable isolation is unavailable, and that remains the right default view.

| Approach | Granularity | Extra schema | Works in RC | Risk |
|---|---|---|---|---|
| Parent-row lock | Coarse | None | Yes | Hot parent |
| Slot table | Configurable | Yes, maintained | Yes | Granularity mismatch |
| Advisory lock | Arbitrary key | None | Yes | Not visible in schema; hash collisions |
| Exclusion/unique constraint | Exact | Index | Yes | Only for expressible invariants |
| SERIALIZABLE | Exact (predicate) | None | n/a | Aborts, retry loop |

### Proper Use Cases

- Databases without true serializable isolation (Oracle, MySQL used at RR) that need booking-style invariants.
- "At least one" invariants scoped to a parent: lock the organization row before removing an admin, the shift row before going off call.
- Per-account serialization of spends in a ledger-style schema: lock the account row, then sum and insert.
- Inventory per SKU per warehouse: pre-created stock rows used as locks for allocation.
- Cross-table invariants for one aggregate in DDD terms: lock the aggregate root row.
- Distributed job deduplication: a `job_claims(job_key PRIMARY KEY)` table.

### When Not to Use / Pitfalls

- **When an exclusion or unique constraint can express the invariant**, use it; it is exact and cannot be bypassed.
- **When you can run SERIALIZABLE**, prefer it: correctness without the schema hack.
- **Forgetting the lock in one code path** (an admin tool, a batch job, a migration) silently re-opens the race.
- **Deadlocks** if different paths lock slots in different orders; always `ORDER BY` the locked keys.
- **Session-level advisory locks with connection pools** leak across requests; use transaction-scoped variants.

### Real-World Systems

- **PostgreSQL**: `FOR UPDATE`, `pg_advisory_xact_lock`, exclusion constraints as the better alternative.
- **MySQL/InnoDB**: `FOR UPDATE`; `GET_LOCK()`; gap locks partially automate this at RR.
- **Oracle**: `FOR UPDATE` and `DBMS_LOCK` are the standard tools because its `SERIALIZABLE` is SI.
- **Redis/ZooKeeper/etcd locks**: the distributed version of the same idea, which requires [fencing tokens](08-trouble-with-distributed-systems.md#fencing-tokens) to be safe.

### Related Patterns

- [Write Skew and Phantoms](#write-skew-and-phantoms) — the problem this works around.
- [Two-Phase Locking](#two-phase-locking) — index-range locks automate the same idea.
- [Leases](08-trouble-with-distributed-systems.md#leases) — lock-like claims across processes.
- [Constraints via Logs](12-future-of-data-systems.md#constraints-via-logs) — partition by the conflict key instead of locking it.

---

## Actual Serial Execution

> **Intent:** Achieve serializability by literally executing transactions one at a time on a single thread, which removes concurrency bugs by removing concurrency.

### Problem

Locking and optimistic schemes are complex and carry overheads (lock managers, deadlock detection, version tracking, aborts). For decades the assumption was that single-threaded execution would be too slow. Two shifts around 2007 (Stonebraker et al., "The End of an Architectural Era") changed the calculation: RAM became cheap enough to keep many OLTP datasets entirely in memory, and OLTP transactions are typically short with a small number of reads and writes, while long analytic reads can run against a snapshot outside the serial loop.

### How It Works

```text
     clients
       │  call procedure "book_seat(flight=17, seat='12C', user=9)"
       ▼
 ┌─────────────────────────────── partition 3 (one core) ───────────────────────────────┐
 │  input queue ─► [txn A][txn B][txn C] ─► single thread executes each to completion  │
 │                                          in-memory data, no locks, no latches         │
 │  command log (append procedure + args) ─► async snapshot ─► replicas re-execute     │
 └──────────────────────────────────────────────────────────────────────────────────────┘
```

**Stored procedures, not interactive transactions.** An interactive transaction (`BEGIN`, query, think, query, `COMMIT`) spends most of its life waiting on network round trips. A single-threaded engine that waited would be idle almost all the time. So the whole transaction is submitted up front as a stored procedure, with parameters, and executes without any network I/O:

```java
// VoltDB-style procedure (Java)
public class BookSeat extends VoltProcedure {
  final SQLStmt check = new SQLStmt("SELECT user_id FROM seats WHERE flight=? AND seat=?;");
  final SQLStmt claim = new SQLStmt("UPDATE seats SET user_id=? WHERE flight=? AND seat=?;");
  public long run(int flight, String seat, long user) {
    voltQueueSQL(check, flight, seat);
    VoltTable t = voltExecuteSQL()[0];
    if (t.advanceRow() && !t.wasNull(0)) abort("taken");
    voltQueueSQL(claim, user, flight, seat);
    voltExecuteSQL(true);
    return 1;
  }
}
```

Historical stored-procedure languages (PL/SQL, T-SQL) earned a bad reputation: archaic, hard to test and version, and a badly written one can hurt the whole database. Modern serial systems use general-purpose languages (Java/Groovy in VoltDB, Clojure/Java in Datomic transaction functions, Lua in Redis).

**Partitioning for throughput.** One thread means one core's worth of throughput. To scale, partition the data so each partition has its own thread and most transactions touch one partition (for example partition by `flight_id`). Cross-partition transactions require coordinating all involved partitions in lockstep and are drastically slower; VoltDB reported on the order of a thousand cross-partition writes per second, orders of magnitude below its single-partition rate.

**Replication via determinism.** Because each procedure is deterministic and executes in a fixed order, replicas can re-execute the same command log instead of shipping row changes. Nondeterminism (current time, random numbers) must go through engine-provided APIs. Calvin (and FaunaDB, which descended from it) extended this to a distributed setting: agree on a global order of transactions first via consensus, then execute deterministically everywhere.

**Larger than memory.** Anti-caching evicts cold data to disk; a transaction that needs evicted data is aborted, the data is fetched asynchronously, and the transaction restarts.

### Tradeoffs

| Property | Serial execution | 2PL | SSI |
|---|---|---|---|
| Single-partition throughput | Very high (no locks) | Lower (lock manager) | Medium-high |
| Cross-partition txns | Very slow | Moderate | Moderate |
| Long transactions | Stall everyone | Block conflicting txns | Higher abort rate |
| Programming model | Stored procedures only | Interactive OK | Interactive OK |
| Dataset | Must (mostly) fit in RAM | Any | Any |
| Determinism requirement | Yes, for replication | No | No |

The constraints are strict: every transaction must be small and fast, the active dataset must fit in memory, write throughput must fit on one core per partition, and the workload must partition cleanly.

### Proper Use Cases

- Telecom and ad-tech decisioning (VoltDB's niche): per-subscriber balance checks and charging at very high rates.
- Financial ledgers with strict ordering and high contention on hot accounts: TigerBeetle executes batched transfers single-threaded and deterministically, which fits double-spend prevention exactly.
- Rate limiting, leaderboards, inventory counters and seat holds in Redis via Lua scripts or Functions.
- Embedded applications with SQLite: only one writer at a time, so write transactions are serial and serializable by construction.
- Event-sourced or actor-style systems where each aggregate or partition is owned by one thread (Kafka Streams tasks, Akka/Orleans actors), the same idea applied to message processing.
- Sequencer-based exchanges and matching engines (LMAX Disruptor style).

### When Not to Use / Pitfalls

- **Interactive, multi-round-trip transactions** do not fit.
- **One slow transaction stalls the whole partition**: a full scan in a Redis Lua script blocks every client. Keep procedures O(small).
- **Cross-partition-heavy workloads** collapse throughput; if you cannot find a partition key that keeps most transactions local, use another approach.
- **Redis is not a transactional database**: `MULTI/EXEC` has no rollback (commands after a failing one still run), and in Redis Cluster, multi-key operations must share a hash slot (use `{hash tags}`). Durability depends on AOF fsync settings.
- **Nondeterministic procedures** break replica convergence in deterministic-replay systems.

### Real-World Systems

- **VoltDB (now Volt Active Data)** and its research ancestor **H-Store**: partitioned, in-memory, single-threaded per partition, Java stored procedures, command-log replication.
- **Redis**: single-threaded command execution (I/O threads aside); Lua scripts and Functions run atomically.
- **Datomic**: a single transactor serializes all writes; transaction functions run inside it.
- **SQLite and LMDB**: single-writer databases; readers proceed concurrently from snapshots (WAL mode, MVCC).
- **Calvin / FaunaDB**: deterministic, pre-ordered distributed transactions.
- **TigerBeetle**: single-threaded, deterministic, replicated via Viewstamped Replication.

### Related Patterns

- [In-Memory Databases](03-storage-and-retrieval.md#in-memory-databases) — the hardware trend that made this viable.
- [Hash Partitioning](06-partitioning.md#hash-partitioning) — how throughput scales past one core.
- [Total Order Broadcast](09-consistency-and-consensus.md#total-order-broadcast) — the distributed equivalent of a single serial log.
- [Event Sourcing](11-stream-processing.md#event-sourcing) — single-writer-per-aggregate processing.
- [Two-Phase Locking](#two-phase-locking) — the general-purpose alternative.

---

## Two-Phase Locking

> **Intent:** Achieve serializability by making readers and writers of the same data block one another through shared and exclusive locks held until commit, including locks on predicates so that phantoms are blocked too.

### Problem

Snapshot isolation lets a reader proceed while a writer modifies the same row, which is exactly the freedom that allows write skew. To guarantee serializability without serial execution, conflicting operations must be ordered: if T1 has read x, T2 must not overwrite x until T1 finishes, and vice versa. Locking only rows that exist does not stop phantoms, so the lock scheme must also cover rows that *would* match a query.

(Two-phase locking, 2PL, is unrelated to two-phase commit, 2PC, despite the name.)

### How It Works

**Lock modes.** Each object has a lock that can be held in *shared* (S) mode by many readers or in *exclusive* (X) mode by one writer.

| Held \ Requested | S | X |
|---|---|---|
| S | compatible | wait |
| X | wait | wait |

Rules:

1. To read, acquire S. To write, acquire X. A transaction that read and then writes **upgrades** S to X.
2. Locks are held until commit or abort (*strict* 2PL). The "two phases" are a growing phase in which locks are acquired and a shrinking phase, at the end, in which they are all released.

**Deadlocks.** Lock upgrades make deadlocks routine, not exotic. Rerun the doctors example under 2PL:

```text
T_Alice: SELECT ... on_call ...        -> S(Alice), S(Bob)
T_Bob:   SELECT ... on_call ...        -> S(Alice), S(Bob)
T_Alice: UPDATE ... WHERE name='Alice' -> wants X(Alice); T_Bob holds S(Alice) -> WAIT
T_Bob:   UPDATE ... WHERE name='Bob'   -> wants X(Bob);   T_Alice holds S(Bob) -> WAIT
                         wait-for graph: T_Alice -> T_Bob -> T_Alice  (cycle)
Deadlock detector aborts T_Bob; T_Alice commits; T_Bob retries, sees count = 1, refuses.
```

Write skew is prevented, but by aborting a transaction rather than by blocking alone. Databases detect cycles in the wait-for graph (InnoDB checks immediately on each wait; PostgreSQL checks after `deadlock_timeout`, 1 s by default; SQL Server runs a periodic monitor) and abort a victim. Some systems use prevention instead: Spanner uses *wound-wait*, in which an older transaction requesting a lock held by a younger one aborts ("wounds") the younger.

**Predicate locks** close the phantom gap. A predicate lock belongs to a search condition rather than to a row:

```sql
SELECT * FROM bookings
 WHERE room_id = 123 AND end_time > '12:00' AND start_time < '13:00';
-- acquires shared predicate lock P = {room_id = 123 ∧ overlaps [12:00,13:00)}
```

Any transaction wanting to insert, update or delete a row matching P (even a row that does not exist yet) must wait for the S predicate lock, and a reader must wait if a writer holds an X lock on a matching object. Checking every write against every active predicate is too expensive in practice.

**Index-range locks (next-key locks)** approximate predicates by locking a superset that is cheap to check: a range in an index that the query traversed.

```text
Index on bookings(room_id, start_time):

   ... (122, 09:00) | (123, 10:00) | (123, 14:00) | (124, 08:00) ...
                         ▲  gap  ▲
   Query for room 123, 12:00-13:00 scans from (123,10:00) to (123,14:00).
   InnoDB next-key lock = record lock on (123,14:00) + gap lock on ((123,10:00), (123,14:00)).
   INSERT (123, 12:00) falls in the locked gap -> blocks until the reader commits.
   INSERT (123, 16:00) falls outside -> proceeds.
```

Locking the whole `room_id = 123` range or the time range for all rooms would also be correct, just coarser. With no usable index, the database falls back to a shared lock on the whole table. InnoDB calls these next-key and gap locks; SQL Server calls them key-range locks.

**Concrete behavior in MySQL.** At `SERIALIZABLE`, InnoDB implicitly converts plain `SELECT` into `SELECT ... FOR SHARE` (when autocommit is off), so ordinary reads take S next-key locks. The booking race becomes:

```sql
-- both at SERIALIZABLE
T1: SELECT count(*) FROM bookings WHERE room_id=123 AND ...;   -- S next-key locks on range
T2: SELECT count(*) FROM bookings WHERE room_id=123 AND ...;   -- S locks (compatible)
T1: INSERT INTO bookings VALUES (123, '12:00', ...);           -- insert-intention lock waits on T2's gap lock
T2: INSERT INTO bookings VALUES (123, '12:00', ...);           -- waits on T1 -> deadlock
-- ERROR 1213 (40001): Deadlock found when trying to get lock; T2 rolled back, retries, sees a booking.
```

### Tradeoffs

2PL gives serializability with interactive transactions on arbitrary data sizes, but its performance is the reason it fell out of favor as a default. Readers block writers and writers block readers, so one long read stalls updates and one slow writer stalls queries. Throughput drops sharply under contention, and latency tails are unstable because waits queue behind each other; a single slow transaction can stall a chain of others. Deadlocks become frequent, and each one wastes the victim's work. Lock-manager memory leads some engines to escalate thousands of row locks to a table lock (SQL Server), increasing contention further.

| Aspect | 2PL (pessimistic) | SSI (optimistic) |
|---|---|---|
| Conflict handling | Block, then deadlock-abort | Run, then abort at commit |
| Readers vs writers | Block each other | Never block |
| Low contention | Lock overhead on every read | Near-SI performance |
| High contention | Long waits, deadlocks | High abort and retry rate |
| Read-only queries | Take S locks, block writers | Lock-free on snapshot |

### Proper Use Cases

- High-contention workloads where optimistic aborts would waste more work than waiting (for example many transactions hammering the same few rows, and retries would mostly fail again).
- Short, write-heavy OLTP on MySQL or SQL Server where `SERIALIZABLE` is the only fully serializable option.
- Explicit, targeted pessimism inside weaker levels: `SELECT ... FOR UPDATE` / `FOR SHARE` is 2PL applied to chosen rows.
- Distributed read-write transactions in Spanner, which uses strict 2PL on leaders plus TrueTime commit wait for external consistency.
- Systems with side effects that are expensive to roll back and redo, where blocking beats re-execution.

### When Not to Use / Pitfalls

- **Mixed OLTP and long analytic reads** on the same tables: the readers lock out the writers. Route analytics to snapshot reads or replicas.
- **Assuming no index means fine-grained locks.** A missing index turns range locks into table locks; under InnoDB, an `UPDATE ... WHERE unindexed_col = ?` can lock every row it scans.
- **Ignoring deadlock errors** (MySQL 1213, PostgreSQL 40P01, SQL Server 1205): they are expected, and the whole transaction must be retried.
- **Lock-wait timeouts** (`innodb_lock_wait_timeout`, default 50 s) only roll back the failing *statement* in InnoDB by default, not the transaction, which surprises people; enable `innodb_rollback_on_timeout` or handle it explicitly.
- **Confusing 2PL with 2PC.**

### Real-World Systems

- **MySQL/InnoDB `SERIALIZABLE`**: shared next-key locks on reads; the closest mainstream example of textbook 2PL with index-range locks.
- **SQL Server `SERIALIZABLE`** (and `HOLDLOCK`): key-range locks; `REPEATABLE READ` holds S locks to commit but without range locks.
- **IBM Db2**: lock-based isolation at all levels by default.
- **Spanner**: 2PL with wound-wait for read-write transactions; lock-free snapshot reads for read-only transactions.
- **PostgreSQL**: does *not* use 2PL for serializability; it uses SSI. Its row locks implement `FOR UPDATE`/`FOR SHARE`.

### Related Patterns

- [Serializable Snapshot Isolation](#serializable-snapshot-isolation) — the optimistic alternative.
- [Materializing Conflicts](#materializing-conflicts) — manual predicate locking.
- [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit) — different protocol, similar name.
- [Linearizability](09-consistency-and-consensus.md#linearizability) — strict 2PL plus real-time ordering gives strict serializability.

---

## Serializable Snapshot Isolation

> **Intent:** Provide full serializability with snapshot-isolation performance by letting transactions run optimistically on snapshots and aborting, at commit, those whose reads were invalidated by concurrent writes.

### Problem

Until the late 2000s the choices were bad: serial execution (does not scale beyond a core per partition), 2PL (blocks and deadlocks), or weak isolation (write skew). SSI (Cahill, Röhm and Fekete, 2008) showed that snapshot isolation plus a modest amount of dependency tracking is enough to rule out every non-serializable execution, while keeping SI's key property that readers and writers do not block each other.

### How It Works

SSI is **optimistic** concurrency control: proceed, and check for trouble at commit. It starts from SI and observes that write skew always involves a transaction acting on a *premise* (the result of a read) that became false before it committed. So it tracks, for each transaction, whether its reads might be stale, in two cases.

**Case 1: detecting stale MVCC reads (the uncommitted write existed before the read).**

```text
txid 42 (Bob)                         txid 43 (Alice)
BEGIN                                 BEGIN
UPDATE doctors SET on_call=false
 WHERE name='Bob'   -- uncommitted
                                      SELECT ... on_call      -- MVCC ignores 42's write; sees Bob on call
                                      [DB records: 43 read a row with an ignored write by 42]
COMMIT (42)
                                      UPDATE doctors SET on_call=false WHERE name='Alice'
                                      COMMIT (43)  -> 42 has since committed, 43's premise is stale
                                                   -> ERROR: could not serialize access (40001)
```

The database remembers, when a read skips another transaction's uncommitted write because of the visibility rules, that the reader's view may be stale. It waits until the reader tries to commit before deciding, because the writer might abort, or the reader might be read-only (a read-only transaction acting on a consistent snapshot causes no write skew).

**Case 2: detecting writes that affect prior reads (the write happens after the read).**

```text
txid 42                                  txid 43
SELECT ... WHERE shift_id=1234 AND on_call   SELECT ... WHERE shift_id=1234 AND on_call
  [SIREAD lock on index range shift=1234]      [SIREAD lock on index range shift=1234]
UPDATE ... name='Alice'                  UPDATE ... name='Bob'
  -> write hits range read by 43:            -> write hits range read by 42:
     record rw-conflict 43 -> 42                record rw-conflict 42 -> 43
COMMIT (42) succeeds
                                         COMMIT (43) -> conflicts with a committed txn -> ABORT (40001)
```

Like index-range locks in 2PL, reads leave a record of what they read (PostgreSQL calls these SIREAD "locks", though they never block anyone). When a transaction writes, it looks up which concurrent transactions read that data and flags a read-write anti-dependency. These records must outlive the reader's commit, until all transactions concurrent with it have finished.

**PostgreSQL's refinement: the dangerous structure.** Aborting on any single rw-conflict would be overly conservative. Theory shows every non-serializable SI execution contains a *pivot*: a transaction with an incoming and an outgoing rw-antidependency, `T_in --rw--> T_pivot --rw--> T_out`, among concurrent transactions. PostgreSQL aborts only when such a structure appears and `T_out` commits first, and chooses a victim such that an immediate retry is unlikely to hit the same conflict.

```mermaid
flowchart LR
    Tin["T_in<br/>(reads x)"] -- "rw-conflict:<br/>T_pivot overwrites what T_in read" --> Tp["T_pivot"]
    Tp -- "rw-conflict:<br/>T_out overwrites what T_pivot read" --> Tout["T_out<br/>(commits first)"]
    style Tp fill:#f6d5d5,stroke:#b33
```

Write skew is the two-transaction special case where `T_in` and `T_out` are the same transaction.

**Granularity and memory.** SIREAD locks start at tuple granularity and are promoted to page and then whole-relation granularity when a transaction holds too many (`max_pred_locks_per_transaction` and related settings). A sequential scan takes a relation-level SIREAD lock immediately, so any write to that table by a concurrent serializable transaction counts as a conflict. Coarser tracking is still correct, only more prone to false-positive aborts.

**Read-only optimizations.** `BEGIN ISOLATION LEVEL SERIALIZABLE READ ONLY` lets PostgreSQL release SIREAD locks early when the snapshot is provably safe. `SERIALIZABLE READ ONLY DEFERRABLE` waits until a safe snapshot is available and then runs a long report with zero risk of abort and no SIREAD tracking.

### Tradeoffs

The central cost of SSI is the **abort rate**. Each abort throws away all work the transaction did, and retries add load. The rate grows with:

- **contention**, since more overlapping reads and writes create more rw-edges;
- **transaction length**, since a long read-write transaction overlaps more transactions and accumulates more SIREAD locks (long *read-only* transactions are fine, especially when declared `READ ONLY`);
- **coarse tracking**, since page and relation promotions and sequential scans turn unrelated writes into conflicts.

On the other side, there is no blocking between readers and writers, no deadlock detection for read locks, latency is more predictable than 2PL, and conflict detection can be distributed (CockroachDB, FoundationDB). Bookkeeping overhead in PostgreSQL is typically modest at low contention.

| Workload | SSI behavior |
|---|---|
| Short OLTP txns, low contention | Near-SI throughput; rare aborts |
| Hot rows, many writers | Many 40001s; retries compound; consider atomic ops or serial queue |
| Long read-only reports | Excellent with `READ ONLY DEFERRABLE` |
| Long read-write batch jobs | High abort probability; split into smaller txns |
| Missing indexes | Relation-level locks, many false positives |

### Proper Use Cases

- **Default isolation for business-critical OLTP in PostgreSQL** where invariants span rows (bookings, on-call, quotas) and you want correctness without auditing every code path for write skew.
- **Teams without deep concurrency expertise**: serializability makes "each transaction is correct in isolation" sufficient for global correctness.
- **Ledger-style schemas** that check sums of entries before inserting.
- **CockroachDB applications**, where serializable is the default and the client retry loop is part of normal development.
- **Mixed workloads** with long-running reports alongside writes, using deferrable read-only transactions for the reports.
- **Replacing scattered `FOR UPDATE` / advisory locks** in a legacy codebase with one isolation setting plus a retry wrapper.

### When Not to Use / Pitfalls

- **No retry loop**: SSI moves correctness into "abort and retry"; an application that surfaces 40001 to users as a 500 error has traded a silent bug for a visible outage.
- **Mixed isolation levels**: in PostgreSQL, guarantees hold only among `SERIALIZABLE` transactions. A single RC writer can still cause anomalies.
- **Hot-spot workloads** (single counter row updated by every request): use an atomic `UPDATE` instead, or abort storms follow.
- **Long read-write transactions**: break them up or move them off the serializable path.
- **Assuming "serializable" means "strict serializable"** (serializable plus real-time order). PostgreSQL on one node behaves strictly in practice; across async replicas it does not, and CockroachDB is serializable but not strictly serializable for all transaction pairs in the presence of clock skew, while Spanner is strictly serializable (external consistency).
- **Implementation bugs exist**: Jepsen's 2020 analysis of PostgreSQL 12.3 found a G2-item anomaly under `SERIALIZABLE` that was subsequently fixed. Test the guarantees you rely on.

### Real-World Systems

- **PostgreSQL ≥ 9.1**: `SERIALIZABLE` is SSI (Ports and Grittner's implementation); errors with "could not serialize access due to read/write dependencies among transactions" (40001).
- **CockroachDB**: serializable by default via MVCC timestamps, a timestamp cache that pushes conflicting writers to later timestamps, and *read refresh*: at commit, if its timestamp was pushed, a transaction re-validates its read spans and aborts with `RETRY_SERIALIZABLE` (40001) if they changed. SSI-like in spirit, though not Cahill's algorithm.
- **FoundationDB**: optimistic: resolvers check each committing transaction's read-conflict ranges against writes committed since its read version, aborting with `not_committed` (1020).
- **TiDB, YugabyteDB**: YugabyteDB offers serializable; TiDB's default is SI ("repeatable read") with optimistic or pessimistic modes and no SSI.
- **BadgerDB, some embedded KV stores**: SSI-style conflict detection on read sets.

### Related Patterns

- [Snapshot Isolation](#snapshot-isolation) — the substrate SSI adds detection on top of.
- [Two-Phase Locking](#two-phase-locking) — the pessimistic counterpart.
- [Write Skew and Phantoms](#write-skew-and-phantoms) — the anomaly SSI exists to catch.
- [Linearizability](09-consistency-and-consensus.md#linearizability) — the recency guarantee serializability alone does not provide.
- [Unreliable Clocks](08-trouble-with-distributed-systems.md#unreliable-clocks) — why distributed serializable systems need TrueTime or HLC uncertainty handling.

---

## Isolation Levels Matrix

### Anomalies prevented per level

"Prevented" means the level guarantees the anomaly cannot occur (by blocking, aborting or snapshot visibility). "Possible" means a correct implementation of the level may exhibit it.

| Level | Dirty write (P0) | Dirty read (P1) | Read skew / nonrepeatable read (P2, A5A) | Lost update (P4) | Write skew (A5B) | Phantom (P3) |
|---|---|---|---|---|---|---|
| Read uncommitted | Prevented | Possible | Possible | Possible | Possible | Possible |
| Read committed | Prevented | Prevented | Possible | Possible | Possible | Possible |
| Lock-based repeatable read (S-locks held, no range locks) | Prevented | Prevented | Prevented | Prevented (as a deadlock abort) | Prevented on existing rows; possible via phantoms | Possible |
| MySQL/InnoDB repeatable read | Prevented | Prevented | Prevented for plain `SELECT`s; possible when mixing plain and locking reads | **Possible** (no detection) | Possible | Prevented for plain reads (snapshot) and locking reads (gap locks); possible when mixed |
| Snapshot isolation | Prevented | Prevented | Prevented | Prevented (first-updater-wins abort) | **Possible** | Prevented for read-only queries; possible as write skew |
| Serializable (serial, 2PL, SSI) | Prevented | Prevented | Prevented | Prevented | Prevented | Prevented |

### What each database actually provides at each named level

| Database | `READ UNCOMMITTED` | `READ COMMITTED` | `REPEATABLE READ` | `SNAPSHOT` | `SERIALIZABLE` | Default |
|---|---|---|---|---|---|---|
| **PostgreSQL** | Treated as RC | MVCC, per-statement snapshot; UPDATE re-checks latest row | **Snapshot isolation**, txn-level snapshot; lost updates abort with 40001 | n/a | **SSI**, true serializable | RC |
| **MySQL/InnoDB** | Dirty reads allowed | MVCC per-statement read view; little gap locking | Txn snapshot for plain reads; *current reads* for DML and locking reads with next-key locks; **no lost-update detection; write skew possible** | n/a | 2PL-like: plain `SELECT` becomes `FOR SHARE` with next-key locks; deadlocks resolve conflicts | RR |
| **Oracle** | Not supported | Undo-based statement-level read consistency | Not supported | n/a | **Snapshot isolation** (ORA-08177 on write conflicts); write skew possible | RC |
| **SQL Server** | Dirty reads (`NOLOCK`) | Locking (short S-locks) by default; MVCC with RCSI (default on Azure SQL DB) | Lock-based: S-locks held to commit, phantoms possible | **Snapshot isolation** (error 3960 on update conflict); write skew possible | 2PL with key-range locks | RC |
| **CockroachDB** | Upgraded to a stronger level | Supported in newer releases (opt-in) | Historically upgraded to SERIALIZABLE; newer releases add a snapshot-style RR as opt-in | n/a | **Serializable** via MVCC timestamps, timestamp cache and read refresh; retry errors 40001 | SERIALIZABLE |
| **Spanner** | n/a | n/a | Recently added as a snapshot-isolation option for read-write transactions | Read-only transactions and stale reads are lock-free snapshots | **Strict serializable (external consistency)**: 2PL + wound-wait + TrueTime commit wait | SERIALIZABLE |

Notes on the table:

- PostgreSQL's RR is *stronger* than the SQL standard's RR (it also prevents phantoms for reads), and its SERIALIZABLE is genuinely serializable. Oracle's SERIALIZABLE and PostgreSQL's REPEATABLE READ are essentially the same level: both are SI, despite opposite-sounding names.
- MySQL's RR is the most misunderstood row in the table. It is neither the SQL-standard lock-based RR nor SI.
- For CockroachDB and Spanner, check the release you run: weaker levels were added for migration convenience and performance, and defaults have not changed.
- Other systems: **SQLite** is serializable (single writer); **TiDB** offers RC and SI (named RR), with no serializable; **MongoDB** multi-document transactions provide snapshot isolation with write-conflict aborts; **FoundationDB** is strictly serializable; **YugabyteDB** maps RR to SI and offers serializable.

---

## Practical Guidance

### Which level to choose

1. **Start by enumerating invariants, not by picking a level.** For each invariant, ask whether it can be enforced declaratively (`UNIQUE`, foreign key, `CHECK`, exclusion constraint) or by a single atomic statement (`UPDATE ... SET x = x - :n WHERE x >= :n`). Those work at any level and are the most robust.
2. **PostgreSQL:** use `READ COMMITTED` for simple CRUD where every write is a single atomic statement. Use `SERIALIZABLE` (not RR) wherever a transaction reads data, decides, and writes based on it. Many teams run all read-write business transactions at `SERIALIZABLE` with a retry wrapper and use `READ ONLY DEFERRABLE` for reports. Use `REPEATABLE READ` mainly for consistent multi-statement reads.
3. **MySQL/InnoDB:** do not rely on default RR for read-modify-write. Use atomic `UPDATE`s, `SELECT ... FOR UPDATE` in a consistent key order, and unique constraints. Use `SERIALIZABLE` selectively for check-then-insert logic, expecting deadlocks. Many high-scale MySQL shops switch to `READ COMMITTED` to reduce gap-lock contention and then use explicit locks for correctness.
4. **Oracle:** there is no true serializable level. Use `FOR UPDATE`, constraints and [materialized conflicts](#materializing-conflicts) for write-skew-prone invariants.
5. **SQL Server:** enable RCSI to stop readers blocking writers; use `SNAPSHOT` for consistent reads; use `SERIALIZABLE` or `UPDLOCK, HOLDLOCK` hints for check-then-act.
6. **CockroachDB / Spanner:** keep the serializable default; design for short transactions and retries. Avoid touching hot keys from many concurrent transactions.
7. **Distributed or cross-service workflows:** no isolation level spans two databases. Use [two-phase commit](09-consistency-and-consensus.md#two-phase-commit) where supported, or sagas, reservations, idempotent consumers and [log-based constraint enforcement](12-future-of-data-systems.md#constraints-via-logs).

### Retrying serialization failures

Serializable and SI transactions *will* abort under contention. Treat this as a normal control-flow path:

```python
RETRYABLE = {"40001", "40P01"}            # serialization_failure, deadlock_detected (also MySQL 1213)

def run_txn(pool, fn, *, max_attempts=8, base=0.01, cap=1.0):
    for attempt in range(1, max_attempts + 1):
        conn = pool.get()
        try:
            conn.execute("BEGIN ISOLATION LEVEL SERIALIZABLE")
            result = fn(conn)               # ALL reads and writes, re-executed from scratch
            conn.execute("COMMIT")
            return result
        except DBError as e:
            conn.execute("ROLLBACK")
            if e.sqlstate not in RETRYABLE or attempt == max_attempts:
                raise
            time.sleep(random.uniform(0, min(cap, base * 2 ** attempt)))   # full jitter
        finally:
            pool.put(conn)
```

Rules that matter:

- **Retry the whole transaction, including the reads.** Re-issuing only the failed statement replays a decision based on a stale premise, which is exactly the bug SSI just caught.
- **Retry only on retryable codes:** PostgreSQL and CockroachDB 40001 and 40P01; MySQL 1213 (deadlock) and, if you handle it, 1205 (lock wait timeout); SQL Server 1205 and 3960; Oracle ORA-08177 and ORA-00060; MongoDB `TransientTransactionError` labels. Never retry constraint violations or syntax errors.
- **Bound attempts and back off with jitter** so a hot spot does not become a retry storm. Measure the abort rate; persistent high rates mean the design needs atomic ops, finer-grained data or a serial queue for the hot key.
- **Keep side effects out of the transaction function.** Sending email, charging a card or publishing to Kafka inside a retried function repeats it. Write an outbox row in the transaction and dispatch after commit, with an idempotent receiver (see the `enterprise-integration-patterns` skill) downstream.
- **Handle "commit outcome unknown."** If the connection drops during `COMMIT`, the transaction may or may not have committed. Retrying is safe only if the transaction is idempotent, for instance keyed by a client-generated request ID with a unique constraint. CockroachDB surfaces this as an ambiguous-result error.
- **Keep transactions short and declare read-only ones.** Fewer overlapping transactions means fewer conflicts; `READ ONLY` lets PostgreSQL skip SIREAD tracking for safe snapshots.
- **Make sure the ORM or framework does not swallow the error,** and that connection poolers in transaction mode do not split one logical transaction across connections.
- **Test the concurrency path.** Run conflicting transactions in parallel in integration tests (or with a Jepsen-style history checker such as Elle) to confirm the invariant actually holds at the level you chose.

---

[← Back to Overview](00-overview.md)
