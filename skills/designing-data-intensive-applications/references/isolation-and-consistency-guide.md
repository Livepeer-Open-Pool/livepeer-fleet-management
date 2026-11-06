# Isolation and Consistency Guide

Reason from anomalies, not from level names. Names lie: the same word ("repeatable read", "serializable", "strong") means different guarantees in different products. Use this guide to go from an anomaly the user saw (or must prevent) to the weakest guarantee that rules it out, and then to what a named database actually provides.

Read with [Isolation Levels Matrix](catalog/07-transactions.md#isolation-levels-matrix), [Practical Guidance](catalog/07-transactions.md#practical-guidance) and [Consistency Models Map](catalog/09-consistency-and-consensus.md#consistency-models-map). Vendor behaviour changes between releases: treat the per-database tables below as a starting hypothesis and verify against current documentation and, where one exists, the latest Jepsen analysis.

## 1. Two families, one meeting point

| Family | Question it answers | Scope | Examples |
|---|---|---|---|
| **Isolation** (transactions) | Do concurrent multi-object transactions behave as if run one at a time? | Many objects, one transaction | Read committed, snapshot isolation, serializable |
| **Consistency models** (replicas) | Does a read see the latest write, as if there were one copy? | One object (or a session), across replicas | Eventual, read-your-writes, causal, linearizable |
| **Both** | Serializable *and* respects real-time order | Transactions across replicas | Strict serializable (Spanner calls it external consistency) |

Common confusions to correct on sight:

- **Serializable ≠ linearizable.** A serializable system may serve a read-only transaction from a stale snapshot, because ordering it "before" the write is legal. See [Linearizability](catalog/09-consistency-and-consensus.md#linearizability).
- **ACID "C" ≠ CAP "C" ≠ "eventual consistency".** ACID C is the application's invariants; CAP C is linearizability; eventual consistency is convergence of replicas. See [ACID Transactions](catalog/07-transactions.md#acid-transactions).
- **Isolation ≠ replication guarantees.** Read committed on the leader says nothing about reads from an async follower. See [Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency).

## 2. Anomaly catalog

Formal names in parentheses follow Berenson et al. (P/A codes) and Adya (G codes) as used in the catalog and in Jepsen reports. The G-code correspondences are approximate; treat them as search terms, not definitions.

| Anomaly | Shape (minimal interleaving) | Real-world face | Catalog |
|---|---|---|---|
| **Dirty write** (P0; G0) | T1 writes x, T2 overwrites x before T1 commits | Listing sold to Bob, invoice sent to Alice | [Read Committed](catalog/07-transactions.md#read-committed) |
| **Dirty read** (P1; G1a/G1b) | T2 reads T1's uncommitted (later aborted) write | Report shows money that never existed | [Read Committed](catalog/07-transactions.md#read-committed) |
| **Read skew / nonrepeatable read** (A5A, P2; G-single) | T1 reads x, T2 updates x and y and commits, T1 reads y | Backup or audit sees totals that never coexisted | [Snapshot Isolation](catalog/07-transactions.md#snapshot-isolation) |
| **Lost update** (P4) | T1 and T2 read x, both write f(x); one write vanishes | Counter or stock decrement lost; wiki edit clobbered | [Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates) |
| **Write skew** (A5B; G2-item) | T1 and T2 read an overlapping set, each writes a *different* object, invariant breaks | Nobody on call; balance overdrawn via ledger inserts | [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms) |
| **Phantom** (P3; G2 with predicates) | T1's search result would change because T2 inserted a matching row | Double booking; duplicate username | [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms) |
| **Stale read** | Read returns an older committed value | Replica lags the leader | [Single-Leader Replication](catalog/05-replication.md#single-leader-replication) |
| **Read-your-writes violation** | Your own committed write is not visible to your next read | "My edit disappeared" | [Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency) |
| **Non-monotonic read** | You see a newer value, then an older one | Comment appears, vanishes, reappears | [Monotonic Reads](catalog/05-replication.md#monotonic-reads) |
| **Causal violation / inconsistent prefix** | Effect visible before its cause | Answer before question; post visible to someone just removed from its audience | [Consistent Prefix Reads](catalog/05-replication.md#consistent-prefix-reads), [Causal Consistency](catalog/09-consistency-and-consensus.md#causal-consistency) |
| **Real-time order violation** | T2 starts after T1 commits but is ordered before it | "Causal reverse" across unrelated keys | [Consistency Models Map](catalog/09-consistency-and-consensus.md#consistency-models-map) |
| **Long fork** | Two readers observe two independent writes in opposite orders | Replica reads under parallel snapshot isolation | [Consistency Models Map](catalog/09-consistency-and-consensus.md#consistency-models-map) |

Recognition test for write skew: the transaction (1) runs a query, (2) decides from the result, (3) writes something that would have changed that query's result. If step 3 updates rows step 1 returned, `FOR UPDATE` on those rows fixes it. If step 3 *inserts* rows matching step 1's predicate, there is nothing to lock; use a constraint, serializable isolation or [Materializing Conflicts](catalog/07-transactions.md#materializing-conflicts).

## 3. Anomaly → weakest level that prevents it

| Level | P0 dirty write | P1 dirty read | A5A read skew | P4 lost update | A5B write skew | P3 phantom |
|---|---|---|---|---|---|---|
| Read uncommitted | prevented | possible | possible | possible | possible | possible |
| Read committed | prevented | prevented | possible | possible | possible | possible |
| Lock-based repeatable read | prevented | prevented | prevented | prevented (deadlock abort) | prevented on existing rows only | possible |
| Snapshot isolation | prevented | prevented | prevented | prevented (first-updater-wins) | **possible** | read-only: prevented; as write skew: possible |
| Serializable (serial, 2PL, SSI) | prevented | prevented | prevented | prevented | prevented | prevented |

MySQL/InnoDB's default REPEATABLE READ fits none of these rows: plain `SELECT`s read a snapshot, but `UPDATE`, `DELETE` and locking reads see the latest committed row, so lost updates and write skew pass silently. See the [Isolation Levels Matrix](catalog/07-transactions.md#isolation-levels-matrix).

## 4. What named databases actually provide

Verify against the version in use. Defaults are listed because most applications never change them.

| Database | Default | Name → actual guarantee | Lost-update detection | Write skew prevented at |
|---|---|---|---|---|
| PostgreSQL | READ COMMITTED | REPEATABLE READ = snapshot isolation; SERIALIZABLE = SSI | Yes at RR and SERIALIZABLE (40001) | SERIALIZABLE only, and only among SERIALIZABLE transactions |
| MySQL/InnoDB | REPEATABLE READ | RR = snapshot for plain reads, current reads for writes and locking reads; SERIALIZABLE = 2PL-style with next-key locks | **No** at RR | SERIALIZABLE (expect deadlocks, 1213) |
| Oracle | READ COMMITTED | SERIALIZABLE = snapshot isolation (ORA-08177 on write conflict) | Yes at SERIALIZABLE | Never by isolation; use constraints, `FOR UPDATE`, materialized conflicts |
| SQL Server | READ COMMITTED (locking; RCSI optional, default on Azure SQL DB) | SNAPSHOT = SI (error 3960); REPEATABLE READ = lock-based without range locks; SERIALIZABLE = 2PL with key-range locks | Yes at SNAPSHOT | SERIALIZABLE |
| CockroachDB | SERIALIZABLE | Serializable via MVCC timestamps and read refresh; weaker levels are opt-in in newer releases | Yes (40001 retries) | Default level; not strict serializable across unrelated keys |
| Spanner | SERIALIZABLE | Strict serializable (external consistency) via 2PL, wound-wait and TrueTime commit wait; snapshot option added recently for read-write transactions | Yes | Default level |
| SQLite | Serializable (single writer) | Writers serialized by construction | n/a | Always |
| TiDB | "REPEATABLE READ" = SI | RC and SI; no serializable level | Yes (optimistic or pessimistic modes) | Not by isolation |
| MongoDB (multi-document txn) | Snapshot with write-conflict aborts | Behaves as documented only with majority read and write concerns | `WriteConflict` (retryable) | Not by isolation |
| FoundationDB | Strict serializable | Optimistic read-conflict-range checks | Yes (`not_committed`, 1020) | Always |
| YugabyteDB | Check docs for your version | RR maps to SI; SERIALIZABLE available | Yes | SERIALIZABLE |

Reading the table:

- **Opposite names, same level.** Oracle SERIALIZABLE and PostgreSQL REPEATABLE READ are both snapshot isolation.
- **Mixing levels breaks SSI.** One READ COMMITTED writer in PostgreSQL can still produce the anomaly SERIALIZABLE transactions were meant to stop.
- **Replicas change the guarantee.** A sound engine read through async replicas or a managed multi-AZ reader endpoint can show anomalies the primary forbids.

## 5. Choosing isolation per invariant

1. **List the invariants** (uniqueness, non-negative balance, no overlapping bookings, "at least one X").
2. **Try a declarative constraint first.** `UNIQUE`, foreign key, `CHECK`, PostgreSQL `EXCLUDE USING gist (... WITH &&)`. Works at any level; cannot be bypassed by a forgotten code path.
3. **Try a single atomic statement.** `UPDATE accounts SET balance = balance - :amt WHERE id = :id AND balance >= :amt`, then check the affected-row count.
4. **Otherwise, classify the shape** with the recognition test in §2 and pick:
   - same-row read-modify-write → atomic op, CAS/version column, `FOR UPDATE`, or SI auto-detection (not on MySQL RR);
   - read-set → write-other-row → `FOR UPDATE` on the rows read, or SERIALIZABLE;
   - check-absence → insert → SERIALIZABLE, or lock a parent/slot row ([Materializing Conflicts](catalog/07-transactions.md#materializing-conflicts)), or an advisory lock.
5. **Run read-write business transactions at SERIALIZABLE where the engine offers real serializability**, with a whole-transaction retry wrapper. Use `READ ONLY DEFERRABLE` (PostgreSQL) for long reports.
6. **Across databases or services no isolation level applies.** Use [Two-Phase Commit](catalog/09-consistency-and-consensus.md#two-phase-commit) inside one product, or [Constraints via Logs](catalog/12-future-of-data-systems.md#constraints-via-logs), sagas with compensation and end-to-end request IDs.

### Retry discipline

- Retry the **whole** transaction, including reads; replaying only the failed statement re-applies a stale premise.
- Retry only retryable errors: PostgreSQL/CockroachDB 40001 and 40P01; MySQL 1213 (and 1205 if handled); SQL Server 1205 and 3960; Oracle ORA-08177 and ORA-00060; MongoDB `TransientTransactionError`. Never retry constraint violations.
- Bounded attempts, exponential backoff with full jitter. A persistent high abort rate is a design signal (hot row), not a tuning problem.
- No side effects inside the retried function; write an outbox row and dispatch after commit.
- "Commit outcome unknown" (connection dropped during COMMIT) is safe to retry only if the transaction is idempotent, for example keyed by a client request ID under a unique constraint.

## 6. Replica consistency hierarchy

```
eventual → monotonic reads / read-your-writes / monotonic writes / writes-follow-reads
        → consistent prefix → causal → sequential → linearizable
read uncommitted → read committed → snapshot isolation → serializable ──┐
                                                       linearizable ───┴─→ strict serializable
```

| Class (Bailis/Jepsen availability) | Models | What it costs |
|---|---|---|
| Totally available | Eventual, read uncommitted, read committed, monotonic atomic view | Nothing beyond convergence; anomalies visible |
| Sticky available | Read-your-writes, monotonic reads/writes, writes-follow-reads, PRAM, **causal** | Client must stay with one replica or carry a session token |
| Unavailable under partition | Sequential, linearizable, snapshot isolation, repeatable read, serializable, strict serializable | Minority side refuses or blocks; coordination latency always |

Causal consistency is the strongest model that stays available on both sides of a partition. It still cannot decide "who claimed the username first"; that needs total order, which means consensus. See [Causal Consistency](catalog/09-consistency-and-consensus.md#causal-consistency) and [Total Order Broadcast](catalog/09-consistency-and-consensus.md#total-order-broadcast).

### What each replication setup delivers

| Setup | Guarantee for a read | Notes |
|---|---|---|
| Async follower | Eventual; can go backward across followers | Add session guarantees explicitly |
| Leader read (single-leader, async replication) | Usually up to date, **not** linearizable across failover | Failover can drop acknowledged writes; a deposed leader may still answer |
| Sync / `remote_apply` follower | Read-your-writes on that follower | `remote_write`/`on` do not imply the follower has applied the write |
| Leaderless `QUORUM`/`QUORUM` | Overlap, not linearizability | Sloppy quorums, concurrent writes, partial failures, LWW clocks |
| Raft/Paxos leader read via ReadIndex or log | Linearizable | Follower reads (etcd `serializable`, ZooKeeper default) are not |
| Leader lease read | Linearizable if clock drift is bounded | Optimization with a timing assumption |
| Causal session (`afterClusterTime`, session token) | Causal per session | Only with majority read and write concerns in MongoDB |

### Implementing session guarantees

| Guarantee | Technique | Failure mode |
|---|---|---|
| Read-your-writes | Owner data from leader; time window; LSN/GTID token checked by replica; `remote_apply` | Time window shorter than lag spikes; token lost when user switches devices |
| Monotonic reads | Replica stickiness by user hash; high-water-mark token | Pool rebalancing breaks stickiness; caches serve older versions |
| Consistent prefix | Co-partition causally related writes; dependency metadata; snapshot timestamps | Random partition keys separate cause and effect |
| Cross-store read-your-writes | Wait for the derived store to reach the source log position carried in the response | Not provided by database replication at all |

## 7. Reasoning about Jepsen-style claims

Treat every guarantee on a datasheet as a hypothesis. Ask these questions before relying on one:

1. **Which model, precisely?** "Strong consistency" may mean linearizable single-key writes, linearizable reads only through the leader, or merely read-your-writes. Ask for the formal name and the scope (key, partition, transaction, cluster).
2. **Under which configuration?** Defaults are usually weaker than the maximum: MongoDB `w:1`, Redis async replication, PostgreSQL READ COMMITTED, Cassandra `ONE`. Name the read concern, write concern, isolation level and replica-read setting in force.
3. **Under which faults?** Partitions, process pauses (`SIGSTOP`), clock skew, crash-restart with and without fsync, membership changes. A guarantee tested only without faults says little.
4. **Through which path?** Primary vs replica reads, managed proxies, connection poolers in transaction mode, follower or stale reads, caches.
5. **What happens on the minority side** during a partition, and **what does failover do** to acknowledged writes?
6. **Has it been tested adversarially?** Look for a Jepsen analysis of the exact version, and for fixes since. Absence of a report is not evidence of correctness.

Recurring findings across public analyses, from the catalog:

- MySQL 8.0's REPEATABLE READ permits anomalies (including lost updates) that snapshot isolation forbids.
- PostgreSQL 12.3 SERIALIZABLE exhibited a G2-item anomaly under certain conditions; it was fixed. Strong claims still need testing.
- MongoDB causal sessions and snapshot transactions behaved as documented only with majority read and write concerns.
- CockroachDB is serializable but not strictly serializable across unrelated keys; Spanner and FoundationDB are strictly serializable.
- A managed PostgreSQL multi-AZ configuration showed long-fork-style anomalies when reading from replicas.
- Lock APIs in coordination services (etcd) and Redis-based locks are not mutexes without fencing tokens.
- Lost writes after async failover, and "strongly consistent" follower reads that were stale, recur across products.

Verify on your own stack: run conflicting transactions concurrently in integration tests, check histories with a checker such as Elle, inject partitions and pauses, and confirm the isolation level and concerns the application is *actually* configured with (connection strings, ORM defaults, per-statement overrides).

## 8. Answer template for isolation questions

```
Invariant: <what must never happen>
Anomaly class: <lost update | write skew | phantom | read skew | replica staleness | causal violation>
Current guarantee: <level/concern actually in force, on which path>
Why it fails: <2–4 line interleaving>
Fix (preferred → fallback): <constraint | atomic statement | lock | SERIALIZABLE + retry | redesign>
Cost: <aborts, blocking, latency, schema change>
Verify: <test or check that would show the fix works>
Version caveat: <database + version to confirm against docs>
```
