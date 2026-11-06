# Replication

Replication means keeping a copy of the same data on several machines connected by a network, so that the system can survive node failures, serve reads close to users, and scale read throughput beyond one box. Copying data that never changes is trivial. The hard part is that the data does change, and every replica must eventually agree on what it looks like, even when nodes crash, links drop, clocks drift, and clients write to different copies at the same moment. This chapter asks a single question from three angles: who is allowed to accept a write (one leader, many leaders, or nobody in particular), how changes travel between copies, and what anomalies a reader can observe while those changes are still in flight. Each design trades consistency, latency, and availability in a different way, and most production incidents in replicated databases come from assuming a stronger guarantee than the design actually provides.

**Patterns in this file:**

- [Single-Leader Replication](#single-leader-replication)
- [Synchronous vs Asynchronous Replication](#synchronous-vs-asynchronous-replication)
- [Replication Log Formats](#replication-log-formats)
- [Read-Your-Writes Consistency](#read-your-writes-consistency)
- [Monotonic Reads](#monotonic-reads)
- [Consistent Prefix Reads](#consistent-prefix-reads)
- [Multi-Leader Replication](#multi-leader-replication)
- [Conflict Resolution](#conflict-resolution)
- [Leaderless Replication](#leaderless-replication)
- [Quorum Reads and Writes](#quorum-reads-and-writes)
- [Sloppy Quorums and Hinted Handoff](#sloppy-quorums-and-hinted-handoff)
- [Read Repair and Anti-Entropy](#read-repair-and-anti-entropy)
- [Version Vectors](#version-vectors)
- [Replication Topology Decision Guide](#replication-topology-decision-guide)

## Single-Leader Replication

> **Intent:** Route every write through one designated replica (the leader), which orders the changes and streams them to read-only followers.

### Problem

If any replica could accept any write, two clients could change the same row on different machines at the same time and the copies would diverge. Something has to define one authoritative order of writes. The simplest answer is to give that job to a single node. That raises the follow-on problems this pattern really has to solve: how a new follower gets a consistent copy without stopping the leader, how a follower that was down catches up, and, hardest of all, how the system picks a new leader when the current one dies without losing or duplicating data.

### How It Works

One replica is the **leader** (also called primary or master). Clients send writes only to it. The leader applies each write to its local storage and appends it to a **replication log** (see [Replication Log Formats](#replication-log-formats)). **Followers** (replicas, secondaries, standbys) consume that log in order and apply the same changes. Reads may go to the leader or to any follower.

```
            writes                 replication log (ordered)
 client ─────────────▶ LEADER ──────────────┬───────────────▶ FOLLOWER 1 ◀── reads
                         ▲                  └───────────────▶ FOLLOWER 2 ◀── reads
                         └── reads (fresh)
```

**Bootstrapping a follower.** Take a consistent snapshot of the leader that is tied to an exact log position (PostgreSQL LSN, MySQL binlog file and offset or GTID set, MongoDB oplog timestamp). Copy the snapshot to the new node, then request every log entry after that position. When the follower has caught up, it streams changes like any other follower. No write lock on the leader is needed, because the snapshot is a point-in-time view.

**Follower failure (catch-up recovery).** A follower durably records the last log position it applied. After a crash or network blip it reconnects and asks for everything after that position. This only works while the leader still retains that portion of the log. PostgreSQL replication slots and MySQL binlog retention settings exist to enforce this, and they become a disk-space hazard when a follower disappears for good.

**Leader failure (failover).** This has three steps: (1) decide the leader is dead, almost always with a timeout; (2) choose a replacement, ideally the most up-to-date follower, either by election among replicas or by an external controller; (3) reconfigure clients to send writes to the new leader, and make sure the old leader steps down if it comes back.

**Failover hazards.** Each step can go wrong:

- **Lost asynchronous writes.** If the old leader acknowledged writes that had not reached the new leader, those writes are gone. When the old leader rejoins it has a divergent tail of the log. The usual fix is to discard that tail (MongoDB "rollback", PostgreSQL `pg_rewind`), which quietly breaks the durability promise made to clients.
- **Conflicts with external systems.** GitHub hit this in 2012. A lagging MySQL follower was promoted. Its autoincrement counter was behind the old leader's, so it handed out primary-key values that the old leader had already used. Those IDs were also stored in Redis, so the reused keys pointed at different rows in the two systems, and some private data was shown to the wrong users. Discarding writes is only "safe" if nothing outside the database has seen them.
- **Split brain.** If the old leader was only partitioned or paused, not dead, it may keep accepting writes while the new leader does too. Two leaders with no conflict resolution corrupt data. Mitigations include STONITH (power off the old node), lease-based leadership, and [fencing tokens](08-trouble-with-distributed-systems.md#fencing-tokens) that storage checks before accepting a write. A careless "shut one down" rule can shut down both.
- **Timeout choice.** A short timeout causes needless failovers during load spikes, which add load and can trigger a cascade. A long timeout means a longer outage. See [Timeouts and Failure Detection](08-trouble-with-distributed-systems.md#timeouts-and-failure-detection).

Modern practice increasingly removes the hand-built failover logic and replaces it with consensus: the leader *is* the Raft or Paxos leader of a replication group, so election, log truncation, and the "one leader per term" invariant are proved rather than scripted. See [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus).

### Tradeoffs

| Aspect | Single-leader | Multi-leader | Leaderless |
|---|---|---|---|
| Write ordering | Total order per leader, simple | Per-leader, needs conflict resolution | None, needs versioning |
| Write availability | Lost during failover | Survives a DC outage | Survives up to n−w node failures |
| Write latency | Round trip to leader's region | Local | Wait for w of n |
| Read scaling | Excellent (add followers) | Good | Good |
| Operational complexity | Failover is the risk | Conflicts are the risk | Repair and tuning are the risk |

Writes cannot scale past one leader's capacity unless you also partition the data (see [Partitioning + Replication Together](06-partitioning.md#partitioning--replication-together)).

### Proper Use Cases

- An OLTP system of record (orders, accounts, billing) on PostgreSQL or MySQL where constraints and transactions need one serialization point.
- A read-heavy web app that adds read replicas behind a connection router so catalog and search pages scale out while checkout stays on the primary.
- A cross-region disaster-recovery standby that receives the log asynchronously and is promoted manually after a regional outage.
- A follower dedicated to analytics or backups, isolating heavy scans from production traffic.
- Feeding [Change Data Capture](11-stream-processing.md#change-data-capture) from the leader's log into Kafka.
- Per-partition leadership inside a sharded system (Kafka partitions, CockroachDB ranges), where each shard is a small single-leader group.

### When Not to Use / Pitfalls

- Users writing from several continents who all pay a round trip to one leader region; consider multi-leader or a geo-partitioned design.
- Automatic failover on asynchronous replication with no fencing. It trades a short outage for silent data loss or split brain.
- Assuming a follower read is current. It is not; see the three read-consistency patterns below.
- Letting an abandoned replication slot or binlog retention fill the leader's disk.
- Treating a promoted follower's autoincrement counters, sequences, or caches as authoritative without reconciling them against external systems.

### Real-World Systems

- **PostgreSQL** streaming replication (physical WAL), with failover orchestrated by Patroni on top of etcd, Consul, or ZooKeeper.
- **MySQL/InnoDB** binlog replication with GTIDs; GitHub's Orchestrator manages failover; MySQL Group Replication / InnoDB Cluster adds a Paxos-based single-primary mode.
- **MongoDB** replica sets, with a Raft-inspired election protocol and majority write concern to avoid rollbacks.
- **Redis** primary/replica with Sentinel. Jepsen showed this setup can lose acknowledged writes under partitions.
- **Kafka** partition leaders with the in-sync replica set (ISR); KRaft replaced ZooKeeper for controller metadata.
- **etcd, CockroachDB, TiKV, YugabyteDB, Spanner**: single leader per Raft or Paxos group.
- **Amazon Aurora**: one writer; replication goes to a shared, quorum-replicated storage layer rather than to follower databases.

### Related Patterns

- [Synchronous vs Asynchronous Replication](#synchronous-vs-asynchronous-replication): sets how much data a failover can lose.
- [Replication Log Formats](#replication-log-formats): what actually flows from leader to followers.
- [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens): prevents split-brain writes.
- [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus): the principled form of leader election.
- [Multi-Leader Replication](#multi-leader-replication): the alternative when one write region is too limiting.

## Synchronous vs Asynchronous Replication

> **Intent:** Choose how many replicas must confirm a write before the client is told it succeeded, trading commit latency and availability against durability on failover.

### Problem

When the leader acknowledges a write, how many copies of it exist? If only one, the leader's own, then a disk failure or failover right after the ack loses data the client believes is safe. If every follower must confirm, then one slow or dead follower stalls every write in the system. Neither extreme suits most deployments, and the choice interacts directly with the failover hazards described in [Single-Leader Replication](#single-leader-replication).

### How It Works

**Synchronous**: the leader waits until a follower confirms it has received (and possibly applied) the write before acknowledging the client. That follower is guaranteed to hold an up-to-date copy.

**Asynchronous**: the leader acknowledges as soon as the write is durable locally and ships it to followers in the background. Lag is usually milliseconds, but it can grow to minutes under load, during network trouble, or while a follower replays a large transaction.

```mermaid
sequenceDiagram
    participant C as Client
    participant L as Leader
    participant F1 as Follower 1 (sync)
    participant F2 as Follower 2 (async)
    C->>L: UPDATE ...
    L->>L: write WAL locally
    L->>F1: ship log record
    L->>F2: ship log record
    F1-->>L: ack (flushed)
    L-->>C: COMMIT OK
    F2-->>L: ack (later, maybe seconds)
```

**Semi-synchronous replication.** Requiring *all* followers to be synchronous is impractical, so real systems make *one* (or k) followers synchronous and the rest asynchronous. If the synchronous follower becomes slow or unavailable, another follower is promoted to synchronous. This guarantees at least two up-to-date copies.

- **MySQL semi-sync** waits for `rpl_semi_sync_source_wait_for_replica_count` replicas to acknowledge receipt into their relay log. With `AFTER_SYNC` ("lossless") the leader waits *before* committing in the engine, so no other session can see a transaction that a failover could lose. A timeout silently falls back to async, which is a durability cliff you must monitor.
- **PostgreSQL** `synchronous_standby_names = 'FIRST 1 (a, b)'` (priority) or `'ANY 2 (a, b, c)'` (quorum commit). `synchronous_commit` chooses what "confirmed" means: `remote_write` (in the standby's OS cache), `on` (flushed to standby disk), or `remote_apply` (replayed and visible to standby reads, which also gives read-your-writes on that standby).

**Quorum and consensus commit.** Raft and Multi-Paxos generalize semi-sync: a write commits when a majority of the group has persisted it. With 5 replicas, any 2 can be slow or dead without blocking writes or losing committed data, and leader election guarantees the new leader has every committed entry.

**Chain replication.** This variant (van Renesse and Schneider, 2004) arranges replicas in a line:

```
 write ─▶ HEAD ─▶ MID ─▶ TAIL ─▶ ack to client
                          ▲
 read  ───────────────────┘   (reads served only by the tail)
```

A write enters at the head and is forwarded down the chain. Only the tail acknowledges it. Reads are served by the tail, so every read sees only fully replicated writes, which makes the scheme linearizable. Throughput is good because each node sends each update once, instead of the leader fanning out n−1 copies. Write latency, however, grows with chain length. A failed node is spliced out by an external configuration master, usually itself a Paxos or ZooKeeper-backed service. **CRAQ** (Chain Replication with Apportioned Queries) lets any node serve reads: a node returns a "clean" version directly and asks the tail only when it holds an uncommitted "dirty" version. Chain replication shows up in research and specialized stores (FAWN-KV, HyperDex, Hibari) and in some storage-layer designs.

### Tradeoffs

| Mode | Commit latency | Data loss on leader loss | Write availability |
|---|---|---|---|
| Fully async | Local fsync only | Up to the replication lag | Highest |
| Semi-sync (1 sync follower) | +1 RTT to nearest sync follower | None if the sync follower is promoted | Blocks or degrades if no sync follower |
| Majority quorum (Raft/Paxos) | +RTT to the median replica | None for committed writes | Tolerates a minority failing |
| Fully sync (all followers) | +RTT to the slowest follower | None | Any single failure blocks writes |
| Chain | Sum of hops | None | Pauses during chain reconfiguration |

Cross-region synchronous replication adds tens to hundreds of milliseconds to every commit. That cost is why most cross-region replicas are async.

### Proper Use Cases

- Payment or ledger databases: semi-sync or quorum commit within one region (three AZs), plus an async replica in a second region for disaster recovery.
- PostgreSQL with `ANY 1 (standby_az2, standby_az3)` so either AZ can be lost without blocking or losing commits.
- Raft-based stores (etcd, CockroachDB) that keep 3 or 5 voters spread across zones.
- Async read replicas for reporting dashboards that tolerate seconds of staleness.
- `remote_apply` on one standby that serves read-after-write traffic for a specific feature.
- Chain replication or CRAQ in an object or blob store that wants strong reads and balanced replication bandwidth.

### When Not to Use / Pitfalls

- Believing semi-sync means "zero data loss" when it silently falls back to async after a timeout. Alert on the fallback.
- Fully synchronous replication to every follower; one sick node then becomes a total write outage.
- Synchronous replication to a distant region for a latency-sensitive workload.
- Automatic failover onto an async follower without first checking how far behind it is.
- Assuming that synchronous replication makes follower reads linearizable. With `on` or `remote_write`, the follower has the data but may not have applied it yet.

### Real-World Systems

- **MySQL** semi-sync plugin (`AFTER_SYNC`/`AFTER_COMMIT`); Group Replication uses Paxos-based consensus.
- **PostgreSQL** `synchronous_standby_names` with FIRST/ANY and the `synchronous_commit` levels.
- **MongoDB** write concern `w: 1`, `w: "majority"`, `w: <n>`, plus `j: true`.
- **Kafka** `acks=all` with `min.insync.replicas`, which is semi-sync over the ISR.
- **Aurora** writes to 6 storage copies across 3 AZs and commits at 4 of 6.
- **Spanner, CockroachDB, etcd, TiKV**: majority-quorum consensus commit.

### Related Patterns

- [Single-Leader Replication](#single-leader-replication): failover safety depends on this choice.
- [Quorum Reads and Writes](#quorum-reads-and-writes): the leaderless analogue of "wait for w acks".
- [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus): majority commit with safe leader change.
- [Linearizability](09-consistency-and-consensus.md#linearizability): what chain replication delivers and async replication does not.
- EIP: Guaranteed Delivery (see the `enterprise-integration-patterns` skill): the messaging-world equivalent of "ack after durable".

## Replication Log Formats

> **Intent:** Decide what representation of a change the leader ships to followers: the SQL statement, the physical storage-engine bytes, or a logical row-level description.

### Problem

Followers have to reproduce the leader's state exactly. The obvious ways of describing "what changed" each fail in some way. Replaying SQL text can give different results on different nodes. Shipping raw disk-page changes ties every replica to the same storage engine and version. The format you choose affects correctness, upgrade strategy, bandwidth, and whether other systems can consume the stream.

### How It Works

**1. Statement-based replication.** The leader logs every write *statement* (`INSERT`, `UPDATE`, `DELETE`) and followers execute it again. The log is compact; one `UPDATE ... WHERE region='EU'` touching a million rows is one log line. But results diverge whenever execution is not deterministic:

- Nondeterministic functions: `NOW()`, `RAND()`, `UUID()`.
- Order dependence: `UPDATE ... WHERE x > 10 LIMIT 5`, or autoincrement assignment in an `INSERT ... SELECT` under concurrency. Statements must run in exactly the commit order.
- Side effects: triggers, stored procedures, and UDFs that behave differently on each node.

The leader can substitute literal values for `NOW()` and similar calls, but there are too many edge cases. MySQL used statement-based logging by default before 5.1 and moved to row-based (with a MIXED mode that falls back to rows for unsafe statements). VoltDB still replicates statements safely because it requires transactions to be deterministic.

**2. Write-ahead log (WAL) shipping.** The storage engine already writes every change to an append-only log for crash recovery (see [Write-Ahead Log](03-storage-and-retrieval.md#write-ahead-log)). Send that same byte stream to followers, which then build identical data files. PostgreSQL physical streaming replication and Oracle Data Guard physical standby work this way.

```
WAL record: [LSN 0/3A0F2C8] rel=16384 blk=5521 off=0x1A0  bytes=0x00ab3f...
```

This is exact and cheap for the leader, but it is very low level: it says which bytes changed in which disk block. That couples the replication protocol to the on-disk format, so leader and followers generally must run the same major version. Rolling upgrades then need a different mechanism such as logical replication, `pg_upgrade` with downtime, or blue-green. Physical streams also cannot be filtered per table or consumed by other software.

**3. Logical (row-based) replication.** Use a separate log that describes changes per row and is decoupled from storage internals:

- Insert: all column values of the new row.
- Delete: enough to identify the row (primary key, or all columns if there is none).
- Update: the row identifier plus the new values of changed (or all) columns.
- A commit marker for multi-row transactions.

```
BEGIN xid=88123
UPDATE public.accounts  key(id=42)  set balance: 100 -> 70
INSERT public.ledger    (id=9001, acct=42, amount=-30, ts='2026-10-13T17:02:11Z')
COMMIT xid=88123 lsn=0/3A0F400
```

Because it is independent of the storage format, leader and follower can run different versions (or different engines), you can replicate a subset of tables, and external systems can parse it. That last property is the foundation of [Change Data Capture](11-stream-processing.md#change-data-capture). MySQL's `binlog_format=ROW` and PostgreSQL logical decoding (`pgoutput`, `wal2json`, publications and subscriptions since PG 10) are the main examples.

**4. Trigger-based replication.** Application-level triggers write changes into a side table that an external process reads (Oracle GoldenGate in some modes, Bucardo, Slony, LinkedIn's Databus). It is flexible enough for cross-database replication or custom conflict logic, but it has higher overhead and more bugs.

**Modern note.** Disaggregated databases often ship the log *instead of* pages. Aurora sends only redo records to a quorum-replicated storage tier that materializes pages on demand ("the log is the database"). Neon sends PostgreSQL WAL to Paxos-replicated safekeepers and then to pageservers that keep page history in object storage. In these designs replication and storage are the same subsystem.

### Tradeoffs

| Format | Determinism | Size | Version coupling | Consumable by others | Typical use |
|---|---|---|---|---|---|
| Statement | Fragile | Smallest | Loose | Somewhat (SQL text) | Legacy MySQL; deterministic engines |
| Physical WAL | Exact | Large (full-page writes, index changes) | Tight | No | Same-version HA standbys |
| Logical row | Exact for data | Large for bulk updates | Loose | Yes | CDC, upgrades, partial replication |
| Trigger-based | Exact | Large plus write overhead | Loose | Yes | Custom or heterogeneous replication |

Row-based logs blow up for bulk statements: a single `DELETE FROM events WHERE ts < ...` turns into millions of row images. Logical replication in PostgreSQL also does not replicate DDL or sequence values natively, which surprises people during migrations.

### Proper Use Cases

- HA standby in the same cluster and version: physical WAL streaming for exactness and minimal leader overhead.
- Zero-downtime major-version upgrade: logical replication from the old version to the new, then cut over.
- Streaming row changes to Kafka for search indexing, cache invalidation, and the warehouse (Debezium on MySQL row binlog or PostgreSQL `pgoutput`).
- Replicating a subset of tables to a reporting database or to a different engine.
- Cross-cloud or on-prem-to-cloud migration with tools such as AWS DMS or GoldenGate.
- Deterministic in-memory engines (VoltDB) that can replay commands cheaply.

### When Not to Use / Pitfalls

- Statement-based replication with nondeterministic SQL; replicas drift silently and only checksums (`pt-table-checksum`) reveal it.
- Expecting physical replicas to allow writes, extra indexes, or per-table filtering.
- Logical decoding without a primary key or replica identity, which produces bloated or ambiguous updates and deletes.
- Unconsumed logical slots retaining WAL indefinitely and filling the leader's disk.
- Forgetting that logical replication does not carry DDL or sequences; plan for schema changes separately.

### Real-World Systems

- **MySQL**: `binlog_format` = STATEMENT, ROW, or MIXED; GTIDs for position tracking; row images (`binlog_row_image=FULL|MINIMAL`).
- **PostgreSQL**: physical streaming replication; logical decoding and publications; replication slots.
- **Oracle**: Data Guard (physical and logical standby), GoldenGate.
- **MongoDB**: the oplog is a logical, idempotent per-document log.
- **Debezium, AWS DMS, Fivetran**: consumers of logical logs.
- **Aurora, Neon**: log-shipping into a disaggregated storage tier.

### Related Patterns

- [Write-Ahead Log](03-storage-and-retrieval.md#write-ahead-log): the source of physical replication.
- [Change Data Capture](11-stream-processing.md#change-data-capture): logical logs as an integration interface.
- [Forward and Backward Compatibility](04-encoding-and-evolution.md#forward-and-backward-compatibility): why decoupled formats enable rolling upgrades.
- [Actual Serial Execution](07-transactions.md#actual-serial-execution): deterministic engines that can safely replicate commands.

## Read-Your-Writes Consistency

> **Intent:** Guarantee that after a user submits a write, that same user's later reads reflect it, even when reads go to asynchronously replicated followers.

### Problem

With asynchronous followers, a user can save something and then, on the next page load, be routed to a follower that has not received it yet. To the user it looks as if the write was lost, so they retry, file a bug, or submit again and create duplicates. This anomaly is the most visible consequence of replication lag.

**Timeline (lag = 800 ms):**

```
t=0ms    User → Leader:      UPDATE profile SET bio='Rust & Postgres'   ✔ committed (LSN 120)
t=50ms   Leader → User:      200 OK, redirect to /profile
t=90ms   User → Follower B:  SELECT bio ...      (B has applied up to LSN 118)
t=95ms   Follower B → User:  bio = 'Java dev'    ✘ old value, user thinks save failed
t=800ms  Follower B applies LSN 120
```

### How It Works

Read-your-writes (also called read-after-write) is a **per-user** guarantee. It promises nothing about other users seeing the update. Techniques:

1. **Route by ownership.** Read anything the user might have modified from the leader, and everything else from followers. Example: your own profile comes from the leader, other people's profiles from replicas. This works when "things I can edit" is a small, easily identified set.
2. **Time-window routing.** For N seconds after a user's last write, send all of their reads to the leader. N is set above the p99 replication lag, and you should also refuse reads from followers whose lag exceeds N.
3. **Causal token (LSN or timestamp).** The client remembers the log position of its latest write, returned by the leader as a commit LSN, GTID, or hybrid timestamp. Each read carries that token. A replica serves the read only once it has applied that position; otherwise it waits, or the router picks another replica or falls back to the leader.

```mermaid
sequenceDiagram
    participant U as Client
    participant L as Leader
    participant F as Follower
    U->>L: write
    L-->>U: OK, token=LSN 120
    U->>F: read (min_lsn=120)
    F->>F: applied=118 < 120, wait or redirect
    F-->>U: result (after applying 120)
```

4. **Cross-device consistency.** If the user writes on a laptop and reads on a phone, a client-side token does not travel with them. Store the token server-side (in the session, keyed by user ID), and route all of a user's devices to the same region, since different devices may take different network paths.

Concrete implementations: PostgreSQL clients compare the commit LSN against `pg_last_wal_replay_lsn()` on the standby. MySQL offers `WAIT_FOR_EXECUTED_GTID_SET(gtid, timeout)`. MongoDB causally consistent sessions send `afterClusterTime`. Azure Cosmos DB's default "session" consistency passes a session token. DynamoDB and many cloud stores simply offer a strongly consistent read flag that goes to the leader.

### Tradeoffs

| Technique | Leader load | Accuracy | Complexity |
|---|---|---|---|
| Owner reads from leader | Moderate | Exact for owned data | Low, but domain-specific |
| Time window | Spiky after writes | Probabilistic (lag can exceed N) | Low |
| LSN/GTID token | Low | Exact | Medium: router and driver support |
| Always read from leader | High | Exact | Lowest, but gives up read scaling |

Waiting on a replica adds tail latency, so set a bounded wait and then fall back.

### Proper Use Cases

- Social or SaaS profile and settings pages: "edit then view" must show the edit.
- E-commerce: after "add to cart", the cart page must include the item.
- Comment or post submission: the author must see their own comment immediately, even if others see it a second later.
- Admin consoles that create a resource and immediately list resources.
- Mobile apps with multiple devices per account, using a server-stored token and region pinning.
- API clients that do `POST` then `GET` (Terraform providers, CI tooling) against a replicated control plane.

### When Not to Use / Pitfalls

- Assuming it gives *other* users a consistent view. It does not; that requires stronger models.
- Time windows shorter than worst-case lag, especially during bulk loads when lag spikes.
- Tokens stored only in a browser cookie when users switch devices.
- Read-your-writes across *different* data stores (database plus cache plus search index) is not provided by database replication. Each derived store needs its own version check or invalidation.
- Silently falling back to "read from leader" under load, which can overload the leader during the exact incident that caused the lag.

### Real-World Systems

- **MongoDB** causal consistency sessions (read-your-writes, monotonic reads, monotonic writes, writes-follow-reads).
- **Azure Cosmos DB** session consistency level.
- **PostgreSQL** LSN comparison, or `synchronous_commit=remote_apply` for specific standbys.
- **MySQL** GTID wait functions; ProxySQL GTID-aware routing.
- **Amazon Aurora** reader endpoints (lag is usually under 100 ms, but there is no guarantee unless you route to the writer); **DynamoDB** `ConsistentRead`.
- **CockroachDB/Spanner**: reads are linearizable by default; follower or stale reads opt into bounded staleness explicitly.

### Related Patterns

- [Monotonic Reads](#monotonic-reads): the companion guarantee for successive reads.
- [Causal Consistency](09-consistency-and-consensus.md#causal-consistency): the general model that includes read-your-writes.
- [Synchronous vs Asynchronous Replication](#synchronous-vs-asynchronous-replication): `remote_apply` is a synchronous route to this guarantee.
- [Linearizability](09-consistency-and-consensus.md#linearizability): stronger, and covers all users.

## Monotonic Reads

> **Intent:** Ensure a user who has seen data at some point in time never subsequently sees an older state, by preventing successive reads from moving backward across replicas with different lag.

### Problem

If successive reads from one user hit different followers, a fresher follower followed by a staler one makes data appear and then disappear. This is "going backward in time". It is arguably worse than plain staleness because the user has already acted on what they saw.

**Timeline:**

```
t=0     Leader commits: comment #77 by Ana  (LSN 500)
t=1s    Follower A applied LSN 500; Follower B applied LSN 430 (lagging 3s)
t=1.2s  User reads via A → sees comment #77
t=1.5s  User refreshes, load balancer picks B → comment #77 gone
t=4s    B catches up → #77 reappears
```

### How It Works

Monotonic reads is weaker than strong consistency but stronger than plain eventual consistency. A user may see stale data, but staleness never *increases* within that user's session.

1. **Replica stickiness.** Pin each user to one replica, for example `replica = hash(user_id) mod R`, or by sticky session at the proxy. If that replica fails, rerouting may break the guarantee once, unless you combine stickiness with technique 2.
2. **High-water-mark tracking.** The client, or a session store, records the highest log position it has observed, `seen_lsn = max(seen_lsn, response.lsn)`. Every read is served only by a replica with `applied_lsn >= seen_lsn`. This survives replica failover and is the same machinery as the read-your-writes token, applied to reads instead of writes.

```
session: seen_lsn = 500
read → Follower B (applied 430)  ✘ reject / redirect
read → Follower A (applied 512)  ✔ serve, seen_lsn := 512
```

In leaderless systems the equivalent is a client that remembers the version vector or timestamp it last read and rejects responses that are dominated by it.

### Tradeoffs

- Stickiness is cheap but uneven: a hot user pins load to one replica, and failover breaks continuity.
- High-water marks are exact but need the database to expose positions and the router to understand them.
- Neither gives cross-user ordering or freshness guarantees.
- Waiting for a replica to reach `seen_lsn` adds latency spikes when replicas fall far behind.

### Proper Use Cases

- Feeds and timelines with infinite scroll: items must not vanish between page fetches.
- Notification counters and unread badges that would otherwise flicker up and down.
- Order-status pages ("shipped" must not revert to "processing").
- Paginated admin lists backed by read replicas.
- Polling clients (CI job status, deployment progress) that must see state move forward only.
- Read-only mobile sync that pulls deltas from a replicated API.

### When Not to Use / Pitfalls

- Using a client-side round-robin load balancer across replicas with no session awareness; this is the default in many drivers.
- Assuming DNS-based "reader endpoints" provide stickiness. Connection pools can rebalance at any time.
- Forgetting cache layers: a CDN or app cache can serve an older version after a fresher one was returned.
- Believing monotonic reads implies read-your-writes. They are independent guarantees and you usually want both.

### Real-World Systems

- **MongoDB** causal sessions (monotonic reads included).
- **Azure Cosmos DB** session and consistent-prefix levels.
- **Cassandra/Riak**: no built-in guarantee; clients must use quorum reads or remember timestamps.
- **ProxySQL / MaxScale** with GTID-aware or sticky routing for MySQL replicas.
- **PgBouncer + Pgpool-II** or application routers for PostgreSQL replicas with LSN checks.

### Related Patterns

- [Read-Your-Writes Consistency](#read-your-writes-consistency): same token machinery, different guarantee.
- [Consistent Prefix Reads](#consistent-prefix-reads): ordering across different writers.
- [Causal Consistency](09-consistency-and-consensus.md#causal-consistency): subsumes monotonic reads.
- [Lamport Timestamps](09-consistency-and-consensus.md#lamport-timestamps): a way to define "newer" across nodes.

## Consistent Prefix Reads

> **Intent:** Guarantee that if a sequence of writes happens in a certain order, any reader sees them in that order, never an effect before its cause.

### Problem

In a partitioned (sharded) database, each partition replicates independently, and there is no global order across partitions. Two causally related writes landing in different partitions can reach a reader in reverse order.

**Timeline (question and answer stored in different partitions):**

```
t=0ms   Priya writes to partition P1:  "Did the 2.3 deploy finish?"
t=40ms  Omar reads it, writes to P2:   "Yes, rolled out at 14:05."
        P1's follower lags 2s; P2's follower lags 50ms
t=120ms Observer reads followers:
        P2 → "Yes, rolled out at 14:05."
        P1 → (nothing yet)
t=2s    P1 → "Did the 2.3 deploy finish?"
Observer sees the answer before the question.
```

### How It Works

The guarantee is about **causal order across writers**, not about freshness. A reader may see a prefix of history, but it must be a *prefix* in the causal sense, with no gaps that put effects before causes.

1. **Single-partition (single-log) placement.** Put causally related writes in the same partition so one replication log orders them. In the chat example, partition messages by `conversation_id`, not by `message_id`. Within one log, followers apply entries in order, so any snapshot is a prefix.
2. **Explicit causal dependency tracking.** Each write carries the identifiers or versions of what it depends on, for example "reply to message #881 at P1 LSN 3002". A replica or client buffers the dependent write until its dependencies are visible. This is how causally consistent geo-replicated stores (COPS, Eiger research systems) and many CRDT frameworks work.
3. **Global ordering.** Timestamp writes using a global or hybrid clock and read at a consistent snapshot timestamp across partitions (Spanner's TrueTime, CockroachDB's HLC with MVCC). Every read is then a cross-partition snapshot, which is strictly stronger than consistent prefix.

```
Consumer-side buffer (dependency-aware):
  recv "Yes, rolled out" deps={P1:3002}   P1 visible=2990 → hold
  recv P1 entry 3002 "Did 2.3 finish?"     → deliver 3002, then release held reply
```

### Tradeoffs

- Co-locating related data is free and exact, but it constrains your partition key and can create hot partitions (one giant conversation).
- Dependency tracking adds metadata to every write and buffering latency on reads.
- Global snapshot reads need clock infrastructure (TrueTime) or uncertainty waits (HLC), and they cost coordination.
- Without any of these, multi-partition reads from followers are only eventually consistent.

### Proper Use Cases

- Chat and comment threads: partition by conversation so replies never precede their parent.
- Event-sourced aggregates: keep all events of one aggregate in one Kafka partition (keyed by aggregate ID).
- Order lifecycle events (`created → paid → shipped`) consumed by downstream services; key by `order_id`.
- Cross-shard analytics reads that need a consistent snapshot, using a database with MVCC snapshot timestamps.
- Geo-replicated social features (likes on posts) that use causal metadata so a like never shows before its post.

### When Not to Use / Pitfalls

- Partitioning by a random ID when the domain has natural causal groupings.
- Assuming Kafka gives cross-partition ordering. It orders only within a partition.
- Reading two tables from two different async replicas and joining them in the app.
- Treating consistent prefix as freshness. A consistent prefix can be hours old.

### Real-World Systems

- **Kafka / Pulsar / Kinesis**: per-partition order; key choice gives consistent prefix per entity.
- **Azure Cosmos DB** "consistent prefix" consistency level.
- **Spanner / CockroachDB / YugabyteDB**: MVCC snapshot reads across ranges.
- **MongoDB** causal sessions with `afterClusterTime` across shards.
- **Automerge / Yjs**: causal delivery of operations within documents.

### Related Patterns

- [Causal Consistency](09-consistency-and-consensus.md#causal-consistency): the formal model this approximates.
- [Total Order Broadcast](09-consistency-and-consensus.md#total-order-broadcast): one global log gives consistent prefix trivially.
- [Key-Range Partitioning](06-partitioning.md#key-range-partitioning) and [Hash Partitioning](06-partitioning.md#hash-partitioning): the key choice decides what is co-ordered.
- EIP: Resequencer (see the `enterprise-integration-patterns` skill): buffering out-of-order messages until gaps fill.

## Multi-Leader Replication

> **Intent:** Allow more than one node (typically one per datacenter or device) to accept writes, replicating changes asynchronously among leaders and resolving the conflicts that result.

### Problem

Single-leader replication forces every write through one region. Users far from it pay cross-continent latency, and if that region or the link to it fails, writes stop until failover. Some environments are inherently disconnected: a phone in airplane mode or a collaborative editor offline still needs to accept edits. All of these need local writes that are reconciled later.

### How It Works

Each leader accepts writes, applies them locally, and forwards them to the other leaders, which act as followers for those writes. Within one datacenter, a leader may still use ordinary single-leader replication to local followers.

**Use cases:**
- **Multi-datacenter operation**: one leader per region. Writes have local latency, and each region keeps working if inter-region links fail.
- **Offline clients**: every device is a "datacenter" with its own local database, and sync is replication with possibly days of lag (CouchDB/PouchDB, mobile sync engines, local-first apps).
- **Collaborative editing**: each user's local replica of the document accepts keystrokes, which are replicated to others.

**Topologies:**

```
 Circular                 Star                     All-to-all
 L1 ─▶ L2                     L2                    L1 ◀──▶ L2
 ▲      │                     ▲│                    ▲ ╲   ╱ ▲
 │      ▼                L3 ◀─L1─▶ L4               │  ╳    │
 L4 ◀─ L3                     │▼                    ▼ ╱   ╲ ▼
                              L5                    L3 ◀──▶ L4
```

- **Circular**: each node forwards its own writes and the writes it receives to the next node. MySQL's classic multi-source ring is the example.
- **Star (hub and spoke)**: a root node forwards to all others. This generalizes to trees.
- **All-to-all**: every leader sends to every other leader.

To prevent infinite loops in circular and star topologies, each write is tagged with the IDs of nodes it has passed through, and a node ignores changes already carrying its own ID. In MySQL, `server_id` and GTIDs serve this purpose.

**Fault tolerance.** In circular and star topologies a single node failure interrupts propagation for others until someone reconfigures the topology by hand. All-to-all is more robust because there are many paths.

**Causality problem in all-to-all.** Links have different speeds, so updates can overtake their causes:

```
t=0   Client A on L1: INSERT cart_item(id=7, qty=1)
t=1   Client B on L2 (has received insert): UPDATE cart_item SET qty=3 WHERE id=7
t=2   L3 receives L2's UPDATE first (fast link)  → row 7 doesn't exist, update dropped or errors
t=5   L3 receives L1's INSERT (slow link)          → qty=1 forever on L3; diverged
```

Attaching wall-clock timestamps does not fix this, because clocks are not synchronized well enough. The correct tool is causal metadata, [version vectors](#version-vectors), so L3 can recognize that the update depends on an insert it has not seen yet and buffer it. Many production multi-leader systems handle this poorly. Test conflict and ordering behaviour explicitly.

### Tradeoffs

| Concern | Multi-leader cost |
|---|---|
| Correctness | Write conflicts are inevitable; constraints (unique, FK) cannot be enforced globally |
| Autoincrement keys | Must be partitioned (`auto_increment_offset/increment`) or replaced with UUIDs |
| Triggers / integrity | Fire per leader, so behaviour can diverge |
| Latency | Local writes; cross-region propagation is async |
| Availability | Each region writes independently through partitions |
| Operability | Hard to reason about; often a source of subtle bugs |

Inside a single datacenter, multi-leader rarely justifies its complexity.

### Proper Use Cases

- Global SaaS where each tenant's data is mostly written in its home region but must stay writable during region failures, with conflict avoidance by tenant homing.
- Mobile or desktop apps with offline editing (notes, field-service forms, point-of-sale terminals) syncing via CouchDB/PouchDB, Realm/Atlas Device Sync, or a local-first CRDT engine.
- Real-time collaborative editors (documents, whiteboards, design tools).
- Active-active caches or session stores across regions (Redis Enterprise Active-Active CRDB).
- DynamoDB Global Tables or Cosmos DB multi-region writes for user-profile style data where LWW per item is acceptable.

### When Not to Use / Pitfalls

- Data with global invariants: account balances, inventory counts that must not oversell, unique usernames. Use a single leader or consensus for those keys.
- Circular or star topologies without monitoring; one dead node silently stalls replication for others.
- Assuming the replication tool handles causality. Many apply changes in arrival order.
- Bolting multi-leader onto an existing schema that uses autoincrement IDs and triggers.
- Using multi-leader "for HA" in one region where semi-sync single-leader would do.

### Real-World Systems

- **MySQL**: multi-source and circular replication; Tungsten; Group Replication multi-primary mode (certification-based, conflicting transactions abort rather than merge).
- **PostgreSQL**: BDR / EDB Postgres Distributed, pglogical, Bucardo.
- **Oracle GoldenGate**, **SQL Server** peer-to-peer replication.
- **CouchDB / PouchDB / Couchbase Sync Gateway**: multi-master with revision trees.
- **DynamoDB Global Tables** (LWW), **Azure Cosmos DB** multi-region writes (LWW or custom stored-procedure resolution).
- **Redis Enterprise Active-Active**, **Automerge**, **Yjs** (CRDT-based).

### Related Patterns

- [Conflict Resolution](#conflict-resolution): the unavoidable companion.
- [Version Vectors](#version-vectors): detect concurrency and causality between leaders.
- [Single-Leader Replication](#single-leader-replication): simpler when write locality is not required.
- [Causal Consistency](09-consistency-and-consensus.md#causal-consistency): what the topology must preserve.

## Conflict Resolution

> **Intent:** Make replicas that accepted concurrent writes to the same data converge on the same final value, deterministically and with acceptable semantics.

### Problem

In multi-leader and leaderless systems, two writes to the same key can be accepted on different nodes without either knowing about the other. Unlike a single leader, which serializes them, there is no "correct" order. If each replica simply applies writes in arrival order, replicas end up different forever. The system must detect concurrency and converge, and the convergence rule determines what data you lose.

### How It Works

**1. Conflict avoidance.** The cheapest conflict is one that never happens. Route every write for a given record to the same leader (a "home" region per user or tenant). From that record's perspective the system is single-leader. This breaks down when the home must change (failover, user relocates), during which time concurrent writes can occur.

**2. Last write wins (LWW).** Give each write a timestamp or unique ID, keep the highest, and discard the rest. It converges, but it loses data by design, and with physical clocks it loses the *wrong* data under skew:

```
Node X clock is 120 ms ahead of Node Y.
true t=1000  client1 → X: SET price=10  stamped 1120
true t=1050  client2 → Y: SET price=12  stamped 1050   (really later, but older stamp)
Merge: max(1120, 1050) → price=10. The later write is silently discarded.
```

LWW is safe only when every key is written once and never updated (immutable keys such as UUID-keyed events), or when losing concurrent writes is acceptable, as in a cache. See [Unreliable Clocks](08-trouble-with-distributed-systems.md#unreliable-clocks).

**3. Replica-ID precedence.** Writes from the higher-numbered replica always win. This is deterministic, but it is still data loss.

**4. Merge values.** Combine concurrent values, for example by concatenating sorted strings ("B/C") or taking the set union. This preserves information but may need application semantics.

**5. Record and defer to the application.**
- *On write*: the database calls a conflict handler as soon as it detects a conflict in the replication stream (Bucardo's Perl handlers, Cosmos DB custom stored procedures). It runs in the background, so it cannot ask a user.
- *On read*: all conflicting versions ("siblings") are stored, and the next reader receives them all, merges them, and writes back the result (CouchDB conflicts, Riak siblings). See the cart example in [Version Vectors](#version-vectors).

**6. Automatic convergent data types.**
- **CRDTs** (conflict-free replicated data types) define state and merge so that merging is commutative, associative, and idempotent. Any delivery order then converges. Examples: G-Counter and PN-Counter (per-replica counters, summed), OR-Set (adds tagged with unique IDs, removes delete observed tags, so an add concurrent with a remove survives), LWW-Register, multi-value register, maps, and sequence CRDTs for text (RGA, Logoot, and the structures in Yjs and Automerge).
- **Operational transformation (OT)** transforms concurrent edit operations against each other (insert at 5 vs delete at 2 shifts the insert to 4). A central server usually determines order. Google Docs and Etherpad use it.
- **Mergeable persistent data structures**: three-way merge from a common ancestor, as in Git. Some document stores and local-first systems use this.

```
PN-Counter for "likes", replicas A and B
A: P={A:5,B:0} N={A:1,B:0}     B: P={A:3,B:4} N={A:0,B:0}
merge: P=max per entry {A:5,B:4}  N={A:1,B:0}
value = (5+4) − (1+0) = 8   (same result regardless of merge order)
```

**What counts as a conflict** is sometimes subtle. Two people booking the same meeting room through different leaders write *different rows*, so there is no key-level conflict, yet the business invariant is violated. Conflict resolution operates on data items, not invariants.

### Tradeoffs

| Strategy | Data loss | App effort | Convergence | Notes |
|---|---|---|---|---|
| Avoidance (home leader) | None normally | Routing logic | N/A | Breaks during rehoming |
| LWW (wall clock) | Yes, arbitrary under skew | None | Yes | Default in Cassandra, DynamoDB Global Tables |
| Merge on read (siblings) | None | High | Yes after merge | Sibling explosion risk |
| CRDT | None (semantic) | Choose types | Yes, automatic | Metadata overhead, limited types, tombstones |
| OT | None | Library | Yes with server | Hard to prove correct; central server |

### Proper Use Cases

- User-profile fields in a multi-region store where LWW per field is acceptable and conflicts are rare.
- Like, view, or vote counters across regions with PN-Counters or Redis Active-Active counters.
- Shopping carts and wish lists with OR-Set semantics or sibling merge with tombstones.
- Collaborative text and whiteboards with sequence CRDTs (Yjs, Automerge) or OT.
- Offline-first mobile forms with field-level merge plus a manual "resolve conflict" UI for the rare true clash.
- Event logs keyed by UUID (write-once), where LWW is perfectly safe.

### When Not to Use / Pitfalls

- LWW on mutable data with skewed clocks: silent data loss with no error anywhere.
- Unions that resurrect deleted items. Removals need tombstones or OR-Set semantics.
- Assuming CRDTs preserve invariants ("stock ≥ 0"); they converge, but not necessarily to a valid state. Use escrow or reservation schemes, or coordinate.
- Ignoring metadata growth: tombstones and per-replica entries need garbage collection.
- Conflict handlers that themselves are nondeterministic, so replicas resolve differently.

### Real-World Systems

- **Cassandra / ScyllaDB**: per-cell LWW using client or coordinator timestamps; counters are a special type.
- **DynamoDB Global Tables**: LWW at item level; **Cosmos DB**: LWW on `_ts` or a custom path, or a stored-procedure resolver.
- **Riak**: siblings with dotted version vectors; Riak Data Types (counters, sets, maps, flags, registers).
- **CouchDB**: deterministic winner selection by revision tree plus retained conflicts.
- **Redis Enterprise Active-Active**, **AntidoteDB**, **Automerge**, **Yjs**, **Electric SQL** and other local-first engines.

### Related Patterns

- [Version Vectors](#version-vectors): detect *which* writes are concurrent.
- [Multi-Leader Replication](#multi-leader-replication) and [Leaderless Replication](#leaderless-replication): where conflicts arise.
- [Unreliable Clocks](08-trouble-with-distributed-systems.md#unreliable-clocks): why LWW with physical time loses data.
- [Materializing Conflicts](07-transactions.md#materializing-conflicts): making invariant conflicts visible as key conflicts.

## Leaderless Replication

> **Intent:** Let clients send reads and writes to several replicas directly, with no leader, and rely on quorums plus background repair to keep replicas converging.

### Problem

Leaders are a liability for availability: failover takes time, can lose data, and can split brain. Some workloads, such as high-volume writes, multi-datacenter operation, and tolerance of individual slow nodes, would rather never fail over at all. Without a leader, though, nothing orders writes, a down node misses writes it must later recover, and clients may read from a replica that is out of date.

### How It Works

Popularized by Amazon's 2007 **Dynamo** paper (the internal system, not the later DynamoDB service), this design is used by Riak, Cassandra, ScyllaDB, and Voldemort.

- Each key maps to **n** replicas. In Cassandra n is the replication factor, and replicas are chosen by walking the token ring (see [Consistent Hashing](06-partitioning.md#consistent-hashing)).
- A **write** is sent to all n replicas in parallel, either by the client or by a **coordinator** node acting for it (the coordinator does not order writes the way a leader does). The write succeeds once **w** replicas acknowledge.
- A **read** is sent to replicas and succeeds once **r** respond. The client or coordinator picks the newest value by version number or timestamp, or returns siblings.

```
                  ┌──────────▶ R1 ✔ ack
client/coord ─────┼──────────▶ R2 ✔ ack      n=3, w=2 → success after R1,R2
   SET k=v        └──────────▶ R3 ✘ (down)   R3 misses the write
later:
client/coord ─────┬──────────▶ R1  v (ver 7)
   GET k          ├──────────▶ R2  v (ver 7)  r=2 → newest = ver 7
                  └──────────▶ R3  old (ver 6) → stale replica detected → repair
```

**Catching up after downtime.** There is no log position to resume from, so missed writes are recovered by:
1. **Read repair**: when a read sees a stale replica, write the newer value back to it.
2. **Anti-entropy**: a background process compares replicas (with Merkle trees) and copies differences.
3. **Hinted handoff**: writes for a down replica are held by another node and delivered later.

See [Read Repair and Anti-Entropy](#read-repair-and-anti-entropy) and [Sloppy Quorums and Hinted Handoff](#sloppy-quorums-and-hinted-handoff).

**Multi-datacenter.** n counts replicas across all datacenters (Cassandra's `NetworkTopologyStrategy` sets a per-DC replication factor). Clients typically wait only for a quorum in the local DC (`LOCAL_QUORUM`), and cross-DC writes complete asynchronously, much like multi-leader.

**Concurrency.** Two clients can write the same key concurrently, and replicas can receive those writes in different orders. Leaderless stores must therefore either use LWW (Cassandra) or detect concurrency with [version vectors](#version-vectors) and keep siblings (Riak).

**Modern note.** Amazon **DynamoDB**, despite the name, is *not* leaderless. Each partition is a Multi-Paxos replication group with a leader, and strongly consistent reads go to it. Cassandra itself added Paxos-based lightweight transactions for compare-and-set and is moving toward a consensus-based transaction protocol (Accord). The industry has largely concluded that leaderless replication suits high-availability, high-write-throughput, conflict-tolerant data, not general-purpose transactional data.

### Tradeoffs

| Benefit | Cost |
|---|---|
| No failover; any replica can serve | No ordering; concurrency must be resolved (often LWW, so data loss) |
| Tolerates slow nodes (wait for fastest w/r) | Staleness is probabilistic and hard to monitor |
| Good for high write throughput across DCs | Repair processes are operationally heavy |
| Tunable per request (consistency level) | No transactions or linearizability without extra protocols |

Monitoring is harder than with a leader. Single-leader lag is simply "leader LSN minus follower LSN". Leaderless systems have no shared write order, so staleness must be estimated, for example with probabilistically bounded staleness (PBS) models.

### Proper Use Cases

- Time-series and telemetry ingestion (IoT metrics, logs) at very high write rates where each point is written once.
- Messaging inbox storage and activity feeds where availability beats strict freshness (the Cassandra-era Discord, Netflix viewing history).
- Multi-region user-preference or session data that must stay writable in every region.
- Shopping carts and wish lists using sibling merging or CRDTs (the original Dynamo use case).
- Large-scale write-heavy catalogs or fraud feature stores that tolerate brief staleness.

### When Not to Use / Pitfalls

- Read-modify-write logic (balances, inventory) with LWW; concurrent updates are lost.
- Uniqueness constraints or invariants that need linearizability. Quorums alone do not provide it.
- Running without regular repair; deleted data can come back (see Merkle-tree section).
- Assuming "QUORUM" means "latest". See [Quorum Reads and Writes](#quorum-reads-and-writes) for edge cases.
- Skewed client clocks when relying on client-supplied timestamps.

### Real-World Systems

- **Apache Cassandra** and **ScyllaDB**: tunable consistency (`ONE`, `QUORUM`, `LOCAL_QUORUM`, `EACH_QUORUM`, `ALL`), LWW cells, hinted handoff, repair.
- **Riak KV**: n/r/w per bucket, siblings, dotted version vectors, active anti-entropy.
- **Project Voldemort** (LinkedIn, retired): Dynamo-style.
- **Amazon Dynamo** (internal, 2007 paper). Contrast with **DynamoDB**, which is leader-per-partition.

### Related Patterns

- [Quorum Reads and Writes](#quorum-reads-and-writes): the w/r math.
- [Read Repair and Anti-Entropy](#read-repair-and-anti-entropy): how replicas converge.
- [Version Vectors](#version-vectors): concurrency detection without a leader.
- [Consistent Hashing](06-partitioning.md#consistent-hashing): how replicas are chosen.

## Quorum Reads and Writes

> **Intent:** Choose write and read replica counts so that every read set overlaps every successful write set, giving reads a good chance of seeing the latest value while tolerating some unavailable nodes.

### Problem

In a leaderless system a read can hit replicas that missed recent writes. Reading from all n replicas and writing to all n would be safe but fragile, since any dead node blocks everything. We want to tolerate failures yet still read up-to-date data, and we need to understand exactly how strong the resulting guarantee is.

### How It Works

With n replicas, a write needing w acks and a read needing r responses: if **w + r > n**, then any read set and any successful write set share at least one replica (pigeonhole), so at least one response carries the latest successfully written value.

```
n=5, w=3, r=3   (w+r = 6 > 5)
write set: {R1, R2, R3}
read  set: {R3, R4, R5}   ← overlap at R3
```

**Fault tolerance:**
- Writes stay available if at most n − w nodes are down; reads if at most n − r are down.
- n=3, w=2, r=2: tolerates 1 failure for both reads and writes.
- n=5, w=3, r=3: tolerates 2.
- n=3, w=3, r=1: fast reads, but any one failure blocks writes.
- n=3, w=1, r=3: fast writes, but any failure blocks consistent reads.

A common choice is n odd and w = r = ⌈(n+1)/2⌉. Requests are sent to all n replicas anyway. w and r only say how many replies to wait for, so a slow replica does not add latency unless it is needed for the count.

With **w + r ≤ n** (for example `ONE/ONE` in Cassandra), reads may miss the latest write, in exchange for lower latency and higher availability. This is a legitimate choice when staleness is tolerable.

**Edge cases where w + r > n still returns stale data:**

1. **Sloppy quorums.** Writes may land on nodes outside the n home replicas, so the overlap argument no longer holds (see [Sloppy Quorums and Hinted Handoff](#sloppy-quorums-and-hinted-handoff)).
2. **Concurrent writes.** If two writes race, the replicas must decide a winner. With LWW and skewed clocks, the "winner" may be the earlier write.
3. **Write concurrent with read.** The write may have reached only some replicas at read time. The read can return the old or the new value, and two successive reads may disagree.
4. **Partially failed write.** A write reached 1 of the 3 replicas (fewer than w), so the client is told it *failed*, but it is **not rolled back** on that replica. Later reads may or may not see it.
5. **Replica restored from stale data.** A node holding the new value fails and is rebuilt from a replica with the old value. The number of new-value copies drops below w, breaking the overlap.
6. **Timing anomalies even without failures.** This one is not linearizable:

```
n=3, w=3 eventually, r=2.  Writer sets x: 0 → 1
t=0  write reaches R1 only (still propagating to R2, R3)
t=1  Reader A reads {R1, R2} → sees 1 (newest wins)
t=2  Reader B reads {R2, R3} → sees 0      ← B started after A finished, yet sees older value
t=3  write reaches R2, R3; write completes
```

To make quorum reads and writes linearizable, the reader must perform *synchronous* read repair, writing the newest value to a quorum before returning, and writers must read the latest state from a quorum before writing (the ABD algorithm). Even then, only reads and writes are linearizable. Compare-and-set needs consensus, as in Cassandra's Paxos-based lightweight transactions. See [Linearizability](09-consistency-and-consensus.md#linearizability).

### Tradeoffs

| Setting (n=3) | Write avail. | Read avail. | Latency | Staleness |
|---|---|---|---|---|
| w=1, r=1 | 2 failures | 2 failures | Lowest | Likely under lag |
| w=2, r=2 | 1 failure | 1 failure | Median replica | Rare (see edge cases) |
| w=3, r=1 | 0 failures | 2 failures | Slowest replica on writes | Rare |
| w=1, r=3 | 2 failures | 0 failures | Slowest replica on reads | Rare |

Multi-DC: `LOCAL_QUORUM` keeps latency local but gives no cross-DC overlap; `EACH_QUORUM` gives overlap at the cost of WAN round trips.

### Proper Use Cases

- Cassandra user-profile store at `LOCAL_QUORUM`/`LOCAL_QUORUM`, RF=3 per DC: survives one node loss per DC with reads usually fresh.
- Write-once telemetry at `ONE` writes and `ONE` reads, where staleness of seconds is fine and throughput matters.
- Read-heavy lookup tables at w=n (`ALL`) and r=1, written by an offline batch job that can retry.
- Riak buckets for carts with n=3, r=2, w=2 plus siblings.
- Tuning per request: `QUORUM` for the "save settings" path, `ONE` for the "render feed" path.

### When Not to Use / Pitfalls

- "Quorum equals linearizable": false. Use consensus for locks, uniqueness, and leader election.
- Using quorum consistency for counters or balances with LWW.
- Assuming a failed write was not applied; it may have been, partially.
- Forgetting that RF changes or node replacements without repair silently reduce effective w.
- Mixing `LOCAL_QUORUM` writes in DC1 with `LOCAL_QUORUM` reads in DC2 and expecting freshness.

### Real-World Systems

- **Cassandra / ScyllaDB**: consistency levels per statement; LWTs (Paxos) for CAS.
- **Riak KV**: n_val, r, w, pr/pw (primary-only variants), dw (durable writes).
- **Voldemort**: configurable required reads and writes.
- **Aurora storage**: V=6, Vw=4, Vr=3 (4+3 > 6, and 4 > 6/2 so writes cannot conflict).
- **ZooKeeper/etcd/Raft**: majority quorums *combined with* a leader and log ordering, which is why they are linearizable.

### Related Patterns

- [Leaderless Replication](#leaderless-replication): the context for w/r quorums.
- [Sloppy Quorums and Hinted Handoff](#sloppy-quorums-and-hinted-handoff): the biggest exception.
- [Linearizability](09-consistency-and-consensus.md#linearizability): what quorums do not automatically give.
- [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus): quorums plus ordering.

## Sloppy Quorums and Hinted Handoff

> **Intent:** Keep accepting writes during network partitions by temporarily storing them on reachable nodes outside the key's home replica set, then hand them back once the home nodes recover.

### Problem

A strict quorum requires w of the key's *designated* n replicas. In a large cluster, a client partitioned from some home nodes may still reach plenty of *other* nodes. Rejecting the write is correct for consistency but bad for availability. For a shopping cart, accepting the write somewhere is better than showing an error.

### How It Works

**Sloppy quorum.** When fewer than w home replicas are reachable, the coordinator walks further along the preference list (the ring) and writes to the next healthy nodes. Those stand-in nodes store the value with a **hint** naming the intended home replica. The write is acknowledged once w nodes, home or not, have it.

**Hinted handoff.** When the home replica comes back, the stand-in sends it the hinted writes and deletes its copy.

```
Preference list for key K: [A, B, C | D, E, ...]   n=3, w=2
A and B unreachable from the client's side of a partition.

write K → C ✔ (home)
        → D ✔ (stand-in, hint: "belongs to A")
w=2 satisfied → ACK

later: A recovers → D streams hinted K to A → D drops hint
```

**Why it weakens quorum guarantees.** Even with w + r > n, a reader on the other side of the partition may query A, B, C. Only C has the value, and if r=2 picks A and B, the read is stale. A sloppy quorum is really a *durability* guarantee ("w nodes somewhere hold it"), not a read-overlap guarantee, until hinted handoff completes.

**Variants:**
- **Riak** enables sloppy quorums by default (`pr`/`pw` force primary-only).
- **Cassandra** keeps hinted handoff (hints stored on the coordinator, bounded by `max_hint_window`, default 3 hours) but does **not** count hints toward consistency levels, except for the special `ANY` level. A node down longer than the window must be fixed with repair.
- **Voldemort** supported hinted handoff but defaulted to strict quorums.

### Tradeoffs

| | Strict quorum | Sloppy quorum |
|---|---|---|
| Write availability in partitions | Lower | Higher |
| Read freshness guarantee (w+r>n) | Holds (modulo edge cases) | Does not hold until handoff |
| Storage on stand-ins | None | Hints accumulate |
| Recovery work | Repair | Handoff plus repair as a backstop |

Hints pile up during long outages and can overload the returning node when they are replayed (Cassandra throttles hint delivery for this reason).

### Proper Use Cases

- Shopping carts and wish lists where an accepted write anywhere beats rejection (the original Dynamo motivation).
- Telemetry and clickstream ingestion where every event must be durable but read freshness is irrelevant.
- Cassandra clusters with short, transient node outages (rolling restarts, brief GC pauses), where hints quietly cover the gap.
- Edge or IoT gateways buffering writes for unreachable upstream nodes.
- Session stores where a brief window of stale reads is acceptable.

### When Not to Use / Pitfalls

- Data that needs read-after-write freshness or any invariant.
- Relying on hints as your only repair mechanism. They expire and are lost if the stand-in dies.
- Long outages beyond the hint window without a follow-up repair.
- Using Cassandra `CL=ANY` and believing the data is readable. It may live only as a hint.
- Confusing Cassandra's hinted handoff with Dynamo's sloppy quorum; they differ in whether hints count.

### Real-World Systems

- **Riak KV**: sloppy quorums and hinted handoff by default.
- **Cassandra / ScyllaDB**: hinted handoff with a time window; `ANY` consistency.
- **Amazon Dynamo** (paper): sloppy quorum over the preference list.
- **Voldemort**: hinted handoff (optional).

### Related Patterns

- [Quorum Reads and Writes](#quorum-reads-and-writes): the guarantee this deliberately weakens.
- [Read Repair and Anti-Entropy](#read-repair-and-anti-entropy): the backstop when hints are lost.
- [The CAP Theorem](09-consistency-and-consensus.md#the-cap-theorem): an explicit choice of availability during partitions.
- EIP: Guaranteed Delivery (see the `enterprise-integration-patterns` skill): store-and-forward, the same idea.

## Read Repair and Anti-Entropy

> **Intent:** Bring diverged replicas back into agreement by fixing stale values detected during reads, and by periodically comparing whole replicas with Merkle trees to copy any missing data.

### Problem

Leaderless replicas miss writes whenever they are down, overloaded, or partitioned, and hints expire. There is no log for them to replay. Without active convergence, rarely read keys stay stale forever, and replication factor decays silently, so the next failure loses data. Comparing two replicas holding terabytes key by key over the network is too expensive.

### How It Works

**Read repair.** When a coordinator reads from r (or all n) replicas and sees differing versions, it writes the newest value to the stale replicas.

- *Blocking* (foreground): repair completes before the read returns. Cassandra does this for reads at `QUORUM` and above when responses disagree, which provides monotonic quorum reads.
- *Background / probabilistic*: Cassandra's old `read_repair_chance` options repaired asynchronously on a sample of reads. They were removed in 4.0 because they cost a lot and gave few guarantees.

Read repair only fixes keys that are actually read, so cold data needs anti-entropy.

**Anti-entropy with Merkle trees.** Each replica builds a hash tree over a token range: leaves hash buckets of keys (and their values and timestamps), and each internal node hashes its children. Two replicas compare roots. If the roots are equal, the whole range is identical. Otherwise they recurse into differing children and transfer only the leaf buckets that differ.

```
                Replica A                         Replica B
                 H(root)=9f2  ≠                    H(root)=4c1
               /            \                    /            \
         H(0-7)=a11      H(8-15)=e70   vs   H(0-7)=a11      H(8-15)=2d9
                          /      \                          /       \
                   H(8-11)=55  H(12-15)=c3           H(8-11)=55  H(12-15)=b8
                                    │                                 │
                             leaf bucket 12-15 differs → stream only those rows
```

The cost is O(log buckets) hash exchanges plus the actual differing data, instead of shipping the full dataset.

**Operational mechanics (Cassandra).** `nodetool repair` triggers a *validation compaction* that reads the data to build Merkle trees per range on each replica, compares them, and streams mismatched ranges. *Full* repair rebuilds everything. *Incremental* repair marks SSTables as repaired and only validates unrepaired data. Tools such as Cassandra Reaper schedule subrange repairs. Merkle-tree granularity is coarse: one changed row can make a whole leaf range stream (overstreaming). ScyllaDB moved to row-level repair to reduce this.

**Riak** maintains persistent, incrementally updated hash trees (Active Anti-Entropy) and exchanges them continuously in the background.

**Tombstones and resurrection.** Deletes are written as tombstones, which are purged after a grace period (`gc_grace_seconds`, default 10 days). If a replica missed the delete and repair does not run within that window, the other replicas purge the tombstone. The stale replica's old value then looks "newer than nothing", and repair copies it back: deleted data returns. The rule is to run a full repair cycle more often than `gc_grace_seconds`.

### Tradeoffs

| Mechanism | Coverage | Cost | Timeliness |
|---|---|---|---|
| Blocking read repair | Keys read at quorum | Read latency on mismatch | Immediate |
| Background read repair | Sampled reads | Extra I/O | Soon |
| Hinted handoff | Writes during short outages | Hint storage | Minutes |
| Merkle-tree repair | Entire dataset | Heavy CPU/disk/network (validation, overstreaming) | Hours to days per cycle |

### Proper Use Cases

- Weekly scheduled subrange repairs on every Cassandra cluster, sized to finish well inside `gc_grace_seconds`.
- Running repair after replacing a node, changing replication factor, or ending an outage longer than the hint window.
- Blocking read repair to give monotonic quorum reads on frequently read user data.
- Comparing replicas of an object store or a backup against the primary using hash trees (the same idea as rsync or ZFS scrubs).
- Verifying cross-region replicas of immutable blobs by comparing Merkle roots before deleting the source.
- Content-addressed sync (Git, IPFS, Dat) where Merkle structures make "what's different?" cheap.

### When Not to Use / Pitfalls

- Never running repair on Cassandra: zombie data, silent RF decay, and inconsistent reads at `ONE`.
- Running full repairs on all nodes simultaneously, saturating disks and network.
- Lowering `gc_grace_seconds` for tombstone-heavy tables without shortening the repair cycle.
- Expecting read repair to fix cold keys.
- Treating repair as a consistency mechanism for application invariants. It only makes replicas agree.

### Real-World Systems

- **Cassandra**: blocking read repair; `nodetool repair` (full, incremental, subrange); Reaper.
- **ScyllaDB**: row-level repair; Scylla Manager scheduling.
- **Riak KV**: Active Anti-Entropy with persistent hash trees, plus read repair.
- **Amazon Dynamo** (paper): Merkle trees per key range.
- **Git, IPFS, ZFS, Bitcoin**: Merkle structures for efficient comparison and integrity.

### Related Patterns

- [Leaderless Replication](#leaderless-replication): why convergence must be active.
- [Sloppy Quorums and Hinted Handoff](#sloppy-quorums-and-hinted-handoff): short-term catch-up, with repair as backstop.
- [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees): tombstones and compaction interact with repair.
- [Auditability](12-future-of-data-systems.md#auditability): hash trees for integrity checking.

## Version Vectors

> **Intent:** Attach a vector of per-replica counters to each value so the system can tell whether two versions are causally ordered (one supersedes the other) or concurrent (both must be kept and merged).

### Problem

Without a leader, the system must know whether a write *overwrote* another (safe to discard the old one) or happened *concurrently* (discarding one loses data). Wall-clock timestamps cannot tell; they impose an order whether or not one exists. A single version number per key works with one replica, but with several replicas accepting writes, a scalar cannot represent "B saw A's write but not C's."

### How It Works

**Concurrency, defined.** Operation A *happens before* B if B knew about A, built on it, or depended on it. If neither happened before the other, they are **concurrent**, regardless of physical timing.

**Single-replica algorithm (the base case).**
1. The server keeps a version number per key, incremented on every write.
2. A read returns all current values (siblings) and the latest version.
3. A write must include the version from the client's prior read, plus the client's merged value.
4. The server overwrites all values with version ≤ the supplied version (the client has seen and merged them) and keeps values with higher versions as concurrent siblings.

**Multi-replica: version vectors.** Each replica keeps its own counter per key. A value's version vector is the set `{replica: counter}`. Comparison works like this:
- V1 ≤ V2 if every entry of V1 is ≤ the matching entry of V2. Then V2 supersedes V1.
- If neither dominates, the versions are concurrent and become siblings.

Clients pass the vector they read (the "causal context") back on writes, so the coordinating replica can tell which siblings the write supersedes.

**Worked example: shopping cart with siblings.** Two replicas, A and B. Phone and laptop belong to the same user.

```
step  action                                               replica state for key "cart"
1     Phone writes {milk}, no context, via A               A: {milk}@{A:1}
2     Laptop writes {eggs}, no context, via B              B: {eggs}@{B:1}
3     A and B sync. {A:1} vs {B:1}: concurrent → siblings  A,B: {milk}@{A:1} | {eggs}@{B:1}
4     Phone reads A → gets both siblings, ctx={A:1,B:1}
      merges: {milk,eggs} ∪ add flour → writes via A       A: {milk,eggs,flour}@{A:2,B:1}
      ({A:2,B:1} dominates both siblings → both discarded)
5     Laptop (still holding ctx {B:1} from step 2)
      writes {eggs,ham} via B                              B: {milk}@{A:1} | {eggs,ham}@{A:0,B:2}
      ({B:1} sibling superseded; {milk}@{A:1} not covered by ctx → kept)
6     A and B sync:
      {milk}@{A:1}       ≤ {A:2,B:1} → discard
      {A:2,B:1} vs {A:0,B:2} → concurrent → siblings       A,B: {milk,eggs,flour}@{A:2,B:1}
                                                                 | {eggs,ham}@{A:0,B:2}
7     Phone reads → 2 siblings, ctx={A:2,B:2}
      merges by union → {milk,eggs,flour,ham}, writes via A A,B: {milk,eggs,flour,ham}@{A:3,B:2}
```

No item was lost, which LWW could not guarantee. Two caveats are visible in the trace:

- **Removals.** If in step 4 the phone had *removed* eggs, the union in step 7 would bring eggs back from the laptop's sibling. The merge needs a deletion marker (tombstone), or the cart should be an OR-Set CRDT, where a remove only cancels the add-tags it has observed.
- **Sibling explosion.** In plain per-replica version vectors, a sequence of blind writes coordinated by the same replica can create spurious siblings, because the replica cannot distinguish two different clients' concurrent writes it coordinated itself. **Dotted version vectors** (Riak 2.0+) attach a "dot" (replica, counter) identifying each individual write, which fixes this precisely.

**Version vectors vs vector clocks.** The two look identical (maps of node to counter) but answer different questions:

| | Version vector | Vector clock |
|---|---|---|
| Tracks | Versions of one *data item* across replicas | Causal history of *events* across processes |
| Entries | One per replica that coordinated writes to that key (bounded by n) | One per process that sent or received messages (can grow with clients) |
| Increment on | A replica accepting a write to that key | Every local event or message send |
| Merge on | Replica sync (pointwise max) | Message receipt (pointwise max, then increment) |
| Used for | Detecting conflicting updates (siblings) | Ordering arbitrary distributed events, causal broadcast, debugging |

Early Riak keyed its "vector clocks" by client ID. They grew without bound and had to be pruned, and pruning can misreport concurrency. Switching to per-vnode entries, then to dotted version vectors, bounded the size. The general lesson: identify the actors that issue writes to a *key* and keep the vector proportional to those.

### Tradeoffs

- **Metadata overhead**: one entry per replica per key, plus siblings stored until merged.
- **Read-before-write**: clients must carry context; blind writes create siblings.
- **Application merge logic**: the database detects conflicts, and your code must resolve them correctly, including deletions.
- **vs LWW**: never silently loses concurrent writes, but costs complexity. **vs consensus**: no coordination latency, but no invariants.

### Proper Use Cases

- Shopping carts, wish lists, and saved-item lists in Dynamo-style stores (Riak) with union-plus-tombstone merges.
- Multi-device sync of user settings where concurrent edits to different fields can be merged field by field.
- Multi-leader databases that must detect causality violations (an update arriving before its insert) instead of applying blindly.
- Offline-first document sync (CouchDB revision trees are a cousin of this idea).
- Causal metadata in CRDT frameworks and geo-replicated caches to deliver operations in causal order.

### When Not to Use / Pitfalls

- Keying vectors by client or session ID; size explodes.
- Pruning vector entries by age; this can turn concurrent writes into an apparent ordering and lose data.
- Forgetting tombstones in merges, which resurrects deleted items.
- Assuming version vectors give a total order. They give a partial order, and concurrent siblings still need a merge policy.
- Using them where a single leader per key would remove the problem entirely.

### Real-World Systems

- **Riak KV**: dotted version vectors, siblings (`allow_mult=true`), Riak Data Types built on them.
- **Amazon Dynamo** (paper): vector clocks with client-side reconciliation of carts.
- **Voldemort**: vector clocks per value.
- **CouchDB**: revision trees (hash-based lineage) for conflict detection.
- **Automerge / Yjs / AntidoteDB**: vector-clock-style causal metadata for CRDT operations.
- **Cassandra** does *not* use them; it relies on LWW cell timestamps.

### Related Patterns

- [Conflict Resolution](#conflict-resolution): what to do once siblings are detected.
- [Lamport Timestamps](09-consistency-and-consensus.md#lamport-timestamps): total order but cannot detect concurrency.
- [Causal Consistency](09-consistency-and-consensus.md#causal-consistency): the model that vector metadata implements.
- [Multi-Leader Replication](#multi-leader-replication): solves the "update before insert" causality problem.

## Replication Topology Decision Guide

Start with the strongest model you can afford and weaken it only for a measured reason.

```mermaid
flowchart TD
    A[Do writes need a single serial order<br/>or invariants: balances, uniqueness, inventory?] -->|Yes| B[Single leader per key/shard]
    B --> B1{Writers in multiple regions<br/>with tight latency SLOs?}
    B1 -->|No| B2[Single-leader + semi-sync/quorum in-region<br/>+ async DR replica]
    B1 -->|Yes| B3[Consensus per shard with geo-placed leaders<br/>Spanner / CockroachDB / YugabyteDB]
    A -->|No| C{Must every region or device<br/>accept writes while disconnected?}
    C -->|Yes, devices/offline| D[Multi-leader / local-first<br/>CRDTs or sibling merge]
    C -->|Yes, regions| E{Can each record have a home region?}
    E -->|Yes| E1[Multi-leader with conflict avoidance<br/>LWW as fallback]
    E -->|No| E2[Multi-leader or leaderless + CRDTs/version vectors]
    C -->|No| F{Extreme write volume, write-once data,<br/>tolerate staleness?}
    F -->|Yes| G[Leaderless: Cassandra/ScyllaDB<br/>LOCAL_QUORUM, scheduled repair]
    F -->|No| B2
```

| Requirement | Recommended | Why | Watch out for |
|---|---|---|---|
| OLTP system of record, one region | Single leader + semi-sync/quorum commit | Simple ordering, transactions | Failover fencing, replica-read anomalies |
| Same, multi-region DR | Add async cross-region follower | Cheap DR | RPO = replication lag |
| Global writes with strong consistency | Consensus per shard (Raft/Paxos) | Linearizable, no split brain | Cross-region commit latency |
| Region-local writes, mostly per-user data | Multi-leader with home regions | Local latency, region independence | Rehoming conflicts, LWW loss |
| Offline / collaborative editing | Multi-leader with CRDTs or OT | Merge without coordination | Metadata growth, invariants |
| High-volume telemetry / feeds | Leaderless, tunable quorums | No failover, high write throughput | Repair discipline, LWW semantics |
| Read scaling for dashboards | Async read replicas | Cheap read capacity | Read-your-writes, monotonic reads |
| CDC / downstream integration | Logical (row) replication log | Decoupled, parseable | Slots, DDL, bulk-update volume |

Rules of thumb:

- Replica reads need explicit session guarantees (read-your-writes, monotonic reads). Decide this up front, not after the first bug report.
- If you cannot state how your system resolves two concurrent writes to the same key, the answer is probably "LWW, silently".
- Quorums give overlap, not linearizability. Consensus gives linearizability, and it costs one majority round trip.
- Most "multi-master" requirements turn out to be "local reads plus fast failover", which single-leader with good tooling satisfies.

---
[← Back to Overview](00-overview.md)
