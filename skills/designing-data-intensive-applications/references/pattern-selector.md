# Pattern Selector

Map a symptom, problem or goal to the mechanisms in the catalog. This is the entry reference for every mode. Read the section that matches the question, pick the candidate mechanisms, then open only those catalog sections. Do not preload the catalog.

Conventions:

- **Mechanism names are the catalog's names.** Use them verbatim in answers.
- "→" means "reach for". "✗" marks a common wrong reach.
- Every one of the 106 catalog mechanisms appears at least once below; the [coverage index](#14-coverage-index) at the end lists them all.

## 0. Route by question type

| The user is… | Start at |
|---|---|
| Reporting a bug, anomaly or incident | [§1 Symptom → mechanism](#1-symptom--mechanism-diagnose) |
| Choosing a data model or query style | [§2](#2-data-model-and-query-language) |
| Choosing a storage engine, index or analytic layout | [§3](#3-storage-engines-and-indexes) |
| Changing schemas, formats or APIs across versions | [§4](#4-encoding-and-evolution) |
| Adding replicas, regions or offline clients | [§5](#5-replication) |
| Outgrowing one node, or fighting a hot shard | [§6](#6-partitioning) |
| Protecting an invariant under concurrency | [§7](#7-transactions-and-concurrency-anomalies) |
| Dealing with timeouts, clocks, locks, pauses | [§8](#8-faults-clocks-and-locks) |
| Needing one leader, one winner or one order | [§9](#9-consistency-and-consensus) |
| Building batch jobs or large joins | [§10](#10-batch-processing) |
| Building streams, CDC or event-driven pipelines | [§11](#11-stream-processing) |
| Keeping many stores in sync; system-wide architecture | [§12](#12-derived-data-and-architecture) |
| Sizing, SLOs, latency, scaling strategy, operability | [§13](#13-load-latency-scale-and-operability) |

## 1. Symptom → mechanism (DIAGNOSE)

Match the user's words to a row, then confirm with the "check" column before asserting a root cause. Several rows can apply at once.

| Symptom (what the user says) | Likely mechanism | Check | Remedy |
|---|---|---|---|
| "I saved it, refreshed, and my edit was gone; it came back later" | Replication lag violating [Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency) | Reads routed to async followers? Lag at the time? | Owner reads from leader, LSN/GTID token, `remote_apply` on one standby |
| "The item appears, disappears, then reappears" | Successive reads hitting replicas with different lag; no [Monotonic Reads](catalog/05-replication.md#monotonic-reads) | Round-robin reader pool, DNS reader endpoint, cache tier | Replica stickiness or high-water-mark token |
| "Saw the answer before the question" / reply before parent | Cross-partition order lost; no [Consistent Prefix Reads](catalog/05-replication.md#consistent-prefix-reads) | Related writes on different partitions or replicas | Co-partition by conversation/aggregate key; causal dependency tracking |
| "Two people booked the same room / seat"; "two admins removed, none left" | [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms) under read committed or snapshot isolation | Check-then-insert or check-then-update on *different* rows; isolation level | Constraint (unique/exclusion), [Materializing Conflicts](catalog/07-transactions.md#materializing-conflicts), [Serializable Snapshot Isolation](catalog/07-transactions.md#serializable-snapshot-isolation) |
| "Counter/balance lost an increment"; "my wiki edit overwrote theirs" | Lost update; see [Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates) | Read-modify-write in app code; ORM saving whole rows; MySQL RR | Atomic `UPDATE ... SET x = x + ?`, `FOR UPDATE`, CAS/version column |
| "A later write silently lost to an earlier one"; data loss with no error in a multi-region/leaderless store | LWW [Conflict Resolution](catalog/05-replication.md#conflict-resolution) with skewed [Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks) | Client- or node-supplied wall-clock timestamps; NTP offsets | Avoid LWW for mutable data; [Version Vectors](catalog/05-replication.md#version-vectors), CRDTs, CAS via consensus |
| "After failover, acknowledged writes are missing"; "IDs reused after failover" | Async [Single-Leader Replication](catalog/05-replication.md#single-leader-replication) failover discarding the old leader's tail | Replication mode, lag at failover, `pg_rewind`/rollback logs | Semi-sync/quorum commit ([Synchronous vs Asynchronous Replication](catalog/05-replication.md#synchronous-vs-asynchronous-replication)), consensus-based failover |
| "Stale read right after failover"; "two primaries accepted writes" | Split brain; deposed leader still serving | Fencing? STONITH? Lease without token? | [Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens), [Fault-Tolerant Consensus](catalog/09-consistency-and-consensus.md#fault-tolerant-consensus) for election |
| "A paused worker woke up and overwrote the new owner's work" | [Leases](catalog/08-trouble-with-distributed-systems.md#leases) without fencing; [Process Pauses](catalog/08-trouble-with-distributed-systems.md#process-pauses) | GC/VM pause logs, lock TTL vs pause duration | Fencing token checked at storage; idempotent writes |
| "One shard is at 100% CPU, the rest idle" | Skewed key or monotonic key; see [Hot Spot Mitigation](catalog/06-partitioning.md#hot-spot-mitigation) | Top keys by QPS; key = timestamp/auto-increment on a range-partitioned store | Salt hot keys, hash-prefix monotonic keys, dedicated shard, cache with coalescing |
| "All inserts go to one node" | Monotonic key on [Key-Range Partitioning](catalog/06-partitioning.md#key-range-partitioning); un-pre-split [Dynamic Partitioning](catalog/06-partitioning.md#dynamic-partitioning) | Key design; partition count at load start | Compound key `(entity, ts)`, hash buckets, pre-split |
| "Deleted rows came back" | Tombstones purged before repair (`gc_grace_seconds`); see [Read Repair and Anti-Entropy](catalog/05-replication.md#read-repair-and-anti-entropy) | Last full repair vs grace period | Repair cycle shorter than tombstone grace |
| "QUORUM read returned stale data although w + r > n" | Quorum edge cases; [Sloppy Quorums and Hinted Handoff](catalog/05-replication.md#sloppy-quorums-and-hinted-handoff) | Sloppy quorums on? concurrent write? partially failed write? | Understand [Quorum Reads and Writes](catalog/05-replication.md#quorum-reads-and-writes) limits; use consensus for recency-critical paths |
| "A field written by the new version disappeared" | Old code rewriting whole records; [Dataflow Through Databases](catalog/04-encoding-and-evolution.md#dataflow-through-databases) | Rolling deploy window; ORM full-entity save | Partial updates, preserve unknown fields, expand/contract |
| "Consumers can't decode old messages after a schema change" | Missing defaults, no schema ID, non-transitive compatibility; [Avro Writer and Reader Schemas](catalog/04-encoding-and-evolution.md#avro-writer-and-reader-schemas) | Registry mode; message header | Registry with `*_TRANSITIVE`; defaults on every added field |
| "Customer charged twice after a timeout" | Unknown outcome under [Partial Failure](catalog/08-trouble-with-distributed-systems.md#partial-failure); missing [End-to-End Argument](catalog/12-future-of-data-systems.md#end-to-end-argument) | Retries on timeout; ID generated server-side | Client-generated request ID stored with the effect under a unique constraint |
| "Search index (or cache) disagrees with the database forever" | Dual writes; fix with [Change Data Capture](catalog/11-stream-processing.md#change-data-capture) | App writes DB then index | CDC or transactional outbox; [Derived Data Integration](catalog/12-future-of-data-systems.md#derived-data-integration) |
| "Email went out with an empty invoice" | Cross-channel race; needs [Linearizability](catalog/09-consistency-and-consensus.md#linearizability) or carried state | Message faster than replica apply | Read from leader, carry payload, or wait for log position in the event |
| "Stream output doubled after a job restart" | Non-transactional sink outside [Exactly-Once Stream Processing](catalog/11-stream-processing.md#exactly-once-stream-processing) | Sink type; consumer `isolation.level` | Idempotent upsert keyed by event/window, or transactional/2PC sink |
| "Dashboard dipped to zero then spiked after an outage"; "replay gave different numbers" | Processing-time windows; see [Event Time vs Processing Time](catalog/11-stream-processing.md#event-time-vs-processing-time) | Window clock | Event-time windows plus watermarks |
| "Windows never fire" | Idle partition holding back the watermark | Partitions with no traffic | Idleness detection |
| "Enrichment changed when we reprocessed history" | Join against current table; see [Stream-Table Joins](catalog/11-stream-processing.md#stream-table-joins) | Reprocessing against latest dimension | Temporal (as-of) join, versioned dimension (SCD type 2) |
| "Median fine, p99 terrible" on fan-out requests | Tail amplification; see [Percentile Latency](catalog/01-reliability-scalability-maintainability.md#percentile-latency) | Number of backends per request | Hedged requests, fewer partitions per query, partition-key routing |
| "Secondary-key lookups get slower as we add nodes" | Scatter-gather on [Document-Partitioned Secondary Indexes](catalog/06-partitioning.md#document-partitioned-secondary-indexes) | Query lacks partition key | Include partition key, or [Term-Partitioned Secondary Indexes](catalog/06-partitioning.md#term-partitioned-secondary-indexes) |
| "Just-inserted item missing from index query" | Async global index; see [Term-Partitioned Secondary Indexes](catalog/06-partitioning.md#term-partitioned-secondary-indexes) | DynamoDB GSI or similar | Read base table, or transactional global index |
| "Writes stall minutes after a burst"; "p99 spikes from compaction" | Compaction debt in [SSTables and LSM-Trees](catalog/03-storage-and-retrieval.md#sstables-and-lsm-trees) | L0 file count, stall counters | Rate limiting, compaction tuning, I/O headroom, or a B-tree engine |
| "Primary disk filled up with WAL" | Inactive replication slot ([Write-Ahead Log](catalog/03-storage-and-retrieval.md#write-ahead-log), [Change Data Capture](catalog/11-stream-processing.md#change-data-capture)) | `pg_replication_slots` lag | Drop/repair slot; `max_slot_wal_keep_size` |
| "Table and index bloat"; "snapshot too old" | Long-running snapshot pinning MVCC garbage; [Snapshot Isolation](catalog/07-transactions.md#snapshot-isolation) | `idle in transaction`, long reports | Timeouts; `READ ONLY DEFERRABLE` reports on replicas |
| "Storm of 40001 serialization failures" | Hot rows under [Serializable Snapshot Isolation](catalog/07-transactions.md#serializable-snapshot-isolation) | Abort rate per statement | Atomic ops for hot counters; shorter transactions; serial queue for the hot key |
| "Deadlocks everywhere after switching MySQL to SERIALIZABLE" | Next-key locks in [Two-Phase Locking](catalog/07-transactions.md#two-phase-locking) | Error 1213 frequency | Retry whole transaction; canonical lock order; targeted locks |
| "Rows locked forever after a coordinator crash" | In-doubt [Two-Phase Commit](catalog/09-consistency-and-consensus.md#two-phase-commit) participants | `pg_prepared_xacts`, `xa_recover` | Replicated coordinator; avoid XA across services |
| "Failovers cascade under load" | Aggressive [Timeouts and Failure Detection](catalog/08-trouble-with-distributed-systems.md#timeouts-and-failure-detection) | Timeout vs p99.9 RTT | Adaptive (phi-accrual) detectors, longer timeouts, manual rebalancing approval |
| "One task runs for hours; the rest finished" | Hot keys in a shuffle; [Skew Handling](catalog/10-batch-processing.md#skew-handling) | Task input sizes | Salting, skewed join, AQE |
| "Broadcast join ran out of memory" | "Small" side grew; [Broadcast Hash Joins](catalog/10-batch-processing.md#broadcast-hash-joins) | Stale statistics | Sort-merge or partitioned join; fresh stats |
| "64-bit IDs changed in the browser" | JSON number precision; [Textual Encodings](catalog/04-encoding-and-evolution.md#textual-encodings) | IDs above 2⁵³ | Send IDs as strings |
| "Per-key order broke after adding Kafka partitions" | Key→partition mapping changed; [Fixed-Partition Rebalancing](catalog/06-partitioning.md#fixed-partition-rebalancing) | Partition count history | Plan partition counts; migrate topics deliberately |

## 2. Data model and query language

| Need | → Mechanism | ✗ Don't |
|---|---|---|
| System of record with many-to-one references and cross-entity invariants; unknown future queries | [Relational Model](catalog/02-data-models-and-query-languages.md#relational-model) | Force self-contained trees into a dozen tables |
| Self-contained aggregates loaded and saved as a unit | [Document Model](catalog/02-data-models-and-query-languages.md#document-model) | Embed unbounded arrays; rely on app-side joins for many-to-many |
| Variable-depth paths and connections (fraud rings, IAM, BOM) | [Property Graph Model](catalog/02-data-models-and-query-languages.md#property-graph-model) | Use a graph DB for one-hop lookups or whole-graph analytics |
| Merge facts from many sources under shared vocabularies; rule-derived facts | [Triple Store Model](catalog/02-data-models-and-query-languages.md#triple-store-model) | Use for plain CRUD |
| Let the engine choose access paths, parallelism and indexes | [Declarative Queries](catalog/02-data-models-and-query-languages.md#declarative-queries) | Hide logic in UDFs; rely on unspecified ordering |
| Decide where structure is enforced | [Schema-on-Read vs Schema-on-Write](catalog/02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write) | Treat "schemaless" as "no schema" |
| Store a fact once or copy it for reads | [Normalization vs Denormalization](catalog/02-data-models-and-query-languages.md#normalization-vs-denormalization) | Denormalize without a named update path or an explicit "snapshot" decision |

Default: relational with JSON columns for flexible parts. Add a specialist store only when a measured workload outgrows it, and keep it derived from the system of record. See [Choosing a Data Model](catalog/02-data-models-and-query-languages.md#choosing-a-data-model).

## 3. Storage engines and indexes

```
Is the workload analytic (aggregate many rows, few columns)?
├─ yes → Column-Oriented Storage (+ Materialized Views and Data Cubes for fixed hot queries)
└─ no → Does the whole working set fit in RAM and need µs latency or rich structures?
        ├─ yes → In-Memory Databases (durability via log + snapshot + replicas)
        └─ no → Sustained small-record writes dominate, data ≫ RAM, flash wear matters?
                ├─ yes → SSTables and LSM-Trees (+ Bloom Filters)
                └─ no → B-Trees (+ Write-Ahead Log), the OLTP default
```

| Need | → Mechanism |
|---|---|
| Sequential writes, trivial crash recovery, history kept until compaction | [Append-Only Log](catalog/03-storage-and-retrieval.md#append-only-log) |
| O(1) point lookups, bounded key count, keys fit in RAM | [Hash Index](catalog/03-storage-and-retrieval.md#hash-index) |
| High sustained write throughput with range scans | [SSTables and LSM-Trees](catalog/03-storage-and-retrieval.md#sstables-and-lsm-trees) |
| Predictable point and range reads, steady p99, native range locks | [B-Trees](catalog/03-storage-and-retrieval.md#b-trees) |
| Crash-safe in-place updates; feed replicas and PITR | [Write-Ahead Log](catalog/03-storage-and-retrieval.md#write-ahead-log) |
| Query by non-key attributes; index-only answers | [Secondary and Covering Indexes](catalog/03-storage-and-retrieval.md#secondary-and-covering-indexes) |
| Skip disk reads for absent keys; prune joins and files | [Bloom Filters](catalog/03-storage-and-retrieval.md#bloom-filters) |
| Scan billions of rows on a few columns | [Column-Oriented Storage](catalog/03-storage-and-retrieval.md#column-oriented-storage) |
| Serve repeated aggregates in milliseconds | [Materialized Views and Data Cubes](catalog/03-storage-and-retrieval.md#materialized-views-and-data-cubes) |
| RAM-resident primary copy, pointer-rich structures | [In-Memory Databases](catalog/03-storage-and-retrieval.md#in-memory-databases) |

Tie-breakers live in the [LSM vs B-Tree Decision Guide](catalog/03-storage-and-retrieval.md#lsm-vs-b-tree-decision-guide). Wide-column ≠ columnar.

## 4. Encoding and evolution

| Need | → Mechanism | ✗ Don't |
|---|---|---|
| Persist or transmit across languages, versions or trust boundaries | [Schema-Based Binary Encoding](catalog/04-encoding-and-evolution.md#schema-based-binary-encoding) or [Avro Writer and Reader Schemas](catalog/04-encoding-and-evolution.md#avro-writer-and-reader-schemas) | [Language-Specific Serialization](catalog/04-encoding-and-evolution.md#language-specific-serialization) for anything stored, shared or untrusted |
| Public APIs, config, logs, partner exchange | [Textual Encodings](catalog/04-encoding-and-evolution.md#textual-encodings) | Send 64-bit integers or money as JSON numbers |
| Schemas generated from tables (CDC), bulk files, registries | [Avro Writer and Reader Schemas](catalog/04-encoding-and-evolution.md#avro-writer-and-reader-schemas) | Publish raw Avro without a schema ID |
| Rolling deploys, rollbacks, old mobile clients | [Forward and Backward Compatibility](catalog/04-encoding-and-evolution.md#forward-and-backward-compatibility) | Add required fields; reuse tags; rename in place |
| Data outliving code; mixed-version writers | [Dataflow Through Databases](catalog/04-encoding-and-evolution.md#dataflow-through-databases) | Full-record overwrites by old code |
| Request/response between services | [Dataflow Through Services](catalog/04-encoding-and-evolution.md#dataflow-through-services) | Retry without idempotency; no deadlines |
| Async decoupling, buffering, fan-out, actors | [Message-Passing Dataflow](catalog/04-encoding-and-evolution.md#message-passing-dataflow) | Dual writes without an outbox; assume exactly-once delivery |

Change-by-change compatibility: [Schema Evolution Rules Cheat Sheet](catalog/04-encoding-and-evolution.md#schema-evolution-rules-cheat-sheet).

## 5. Replication

```
Do writes need one serial order or invariants (balances, uniqueness, stock)?
├─ yes → single leader per key/shard (or consensus per shard for multi-region writers)
│        → choose ack mode: Synchronous vs Asynchronous Replication
└─ no → Must every region/device accept writes while disconnected?
        ├─ devices/offline → Multi-Leader Replication + Conflict Resolution (CRDTs)
        ├─ regions, records have a home → Multi-Leader with conflict avoidance
        └─ no → extreme write volume, write-once, staleness OK → Leaderless Replication
```

| Need | → Mechanism |
|---|---|
| One write order, read scaling, simple ops | [Single-Leader Replication](catalog/05-replication.md#single-leader-replication) |
| Bound data loss on failover vs commit latency | [Synchronous vs Asynchronous Replication](catalog/05-replication.md#synchronous-vs-asynchronous-replication) |
| HA standby, version upgrades, CDC feeds | [Replication Log Formats](catalog/05-replication.md#replication-log-formats) (logical for CDC/upgrades; physical for same-version standbys) |
| User sees own edits on replicas | [Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency) |
| Reads never go back in time | [Monotonic Reads](catalog/05-replication.md#monotonic-reads) |
| Effects never before causes across partitions | [Consistent Prefix Reads](catalog/05-replication.md#consistent-prefix-reads) |
| Local writes in several regions or offline devices | [Multi-Leader Replication](catalog/05-replication.md#multi-leader-replication) |
| Converge concurrent writes deterministically | [Conflict Resolution](catalog/05-replication.md#conflict-resolution) |
| No failover, tolerate slow nodes, high write volume | [Leaderless Replication](catalog/05-replication.md#leaderless-replication) |
| Tune overlap vs availability per request | [Quorum Reads and Writes](catalog/05-replication.md#quorum-reads-and-writes) |
| Accept writes during partitions anywhere (durability, not freshness) | [Sloppy Quorums and Hinted Handoff](catalog/05-replication.md#sloppy-quorums-and-hinted-handoff) |
| Converge diverged replicas; keep RF from decaying | [Read Repair and Anti-Entropy](catalog/05-replication.md#read-repair-and-anti-entropy) |
| Tell "overwrote" from "concurrent" without a leader | [Version Vectors](catalog/05-replication.md#version-vectors) |

Requirement-to-topology table: [Replication Topology Decision Guide](catalog/05-replication.md#replication-topology-decision-guide).

## 6. Partitioning

| Need | → Mechanism | ✗ Don't |
|---|---|---|
| Range scans, cursors, per-entity time slices | [Key-Range Partitioning](catalog/06-partitioning.md#key-range-partitioning) | Sequential keys on range-partitioned stores |
| Even spread of distinct keys | [Hash Partitioning](catalog/06-partitioning.md#hash-partitioning) | Language-default hashes; `mod N` on node count |
| Minimal remapping when cache or ring membership changes | [Consistent Hashing](catalog/06-partitioning.md#consistent-hashing) | One token per node |
| One key too hot for one node | [Hot Spot Mitigation](catalog/06-partitioning.md#hot-spot-mitigation) | Salt every key "just in case" |
| Secondary queries always scoped by partition key; full-text search | [Document-Partitioned Secondary Indexes](catalog/06-partitioning.md#document-partitioned-secondary-indexes) | High-QPS global lookups by secondary key |
| High-QPS lookups by a non-key attribute; global uniqueness | [Term-Partitioned Secondary Indexes](catalog/06-partitioning.md#term-partitioned-secondary-indexes) | Read-after-write on async global indexes |
| Stable key mapping, move whole partitions | [Fixed-Partition Rebalancing](catalog/06-partitioning.md#fixed-partition-rebalancing) | Choose P = N "for now" |
| Data size unknown or skewed; key ranges | [Dynamic Partitioning](catalog/06-partitioning.md#dynamic-partitioning) | Bulk-load into an un-pre-split table |
| Find the owner of a key as ownership moves | [Request Routing](catalog/06-partitioning.md#request-routing) | Hard-code shard maps; skip fencing on stale owners |

Composition and multi-tenant sharding: [Partitioning + Replication Together](catalog/06-partitioning.md#partitioning--replication-together).

## 7. Transactions and concurrency anomalies

Start from the invariant, not the isolation level.

```
What does the transaction do?
├─ Single object, value computed from itself (counter, stock, balance column)
│    → Preventing Lost Updates: atomic UPDATE > CAS/version > FOR UPDATE > SI auto-detect
├─ Reads a set, decides, writes a different row (on-call, quota, approvers)
│    → Write Skew and Phantoms: FOR UPDATE on the rows read, or SERIALIZABLE
├─ Checks for absence, then inserts (booking, username, coupon)
│    → constraint (UNIQUE / EXCLUSION) first; else SERIALIZABLE; else Materializing Conflicts
├─ Long consistent read (backup, report, checker)
│    → Snapshot Isolation (READ ONLY DEFERRABLE under SSI)
└─ Spans two databases or services
     → no isolation level spans them: Two-Phase Commit (inside one product) or
       Constraints via Logs / sagas + End-to-End Argument
```

| Need | → Mechanism |
|---|---|
| All-or-nothing multi-object writes; safe retry | [ACID Transactions](catalog/07-transactions.md#acid-transactions) |
| No dirty reads/writes; cheap default | [Read Committed](catalog/07-transactions.md#read-committed) |
| Consistent point-in-time reads without blocking writers | [Snapshot Isolation](catalog/07-transactions.md#snapshot-isolation) |
| Concurrent read-modify-write on one object | [Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates) |
| Recognize check-then-act races across rows | [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms) |
| Give a phantom a lockable row (no serializable level available) | [Materializing Conflicts](catalog/07-transactions.md#materializing-conflicts) |
| Serializability via one thread per partition, stored procedures | [Actual Serial Execution](catalog/07-transactions.md#actual-serial-execution) |
| Pessimistic serializability; high-contention hot rows | [Two-Phase Locking](catalog/07-transactions.md#two-phase-locking) |
| Optimistic serializability with SI performance | [Serializable Snapshot Isolation](catalog/07-transactions.md#serializable-snapshot-isolation) |

Named-level reality per database: [Isolation Levels Matrix](catalog/07-transactions.md#isolation-levels-matrix); retry loops: [Practical Guidance](catalog/07-transactions.md#practical-guidance). Deeper: [isolation-and-consistency-guide.md](isolation-and-consistency-guide.md).

## 8. Faults, clocks and locks

| Need | → Mechanism | ✗ Don't |
|---|---|---|
| Handle "no reply" correctly | [Partial Failure](catalog/08-trouble-with-distributed-systems.md#partial-failure) | Treat timeout as failure and retry non-idempotent work |
| Pick timeouts; detect dead nodes | [Timeouts and Failure Detection](catalog/08-trouble-with-distributed-systems.md#timeouts-and-failure-detection) | One global short timeout |
| Order events or measure durations | [Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks) | Wall-clock LWW; `currentTimeMillis()` for elapsed time |
| Survive GC, VM, steal-time, throttling stalls | [Process Pauses](catalog/08-trouble-with-distributed-systems.md#process-pauses) | "Check remaining lease time, then write" |
| Self-releasing ownership/leadership | [Leases](catalog/08-trouble-with-distributed-systems.md#leases) | Treat a lease as mutual exclusion |
| Stop zombies after lease loss or failover | [Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens) | Check the token in the client |
| Nodes may lie (mutually distrusting parties, radiation) | [Byzantine Fault Tolerance](catalog/08-trouble-with-distributed-systems.md#byzantine-fault-tolerance) | Pay 3f+1 inside one organization |
| State assumptions; separate safety from liveness | [System Models](catalog/08-trouble-with-distributed-systems.md#system-models) | Let safety depend on timing |

Working rules: [Designing Under Uncertainty](catalog/08-trouble-with-distributed-systems.md#designing-under-uncertainty).

## 9. Consistency and consensus

| Need | → Mechanism |
|---|---|
| One current value: locks, leader election, uniqueness, CAS | [Linearizability](catalog/09-consistency-and-consensus.md#linearizability) |
| Explain partition behaviour per data type (with PACELC) | [The CAP Theorem](catalog/09-consistency-and-consensus.md#the-cap-theorem) |
| No effect-before-cause while staying available | [Causal Consistency](catalog/09-consistency-and-consensus.md#causal-consistency) |
| Cheap total order consistent with causality (tie-breaks, HLC) | [Lamport Timestamps](catalog/09-consistency-and-consensus.md#lamport-timestamps) |
| Same messages, same order, decided as delivered; state machine replication | [Total Order Broadcast](catalog/09-consistency-and-consensus.md#total-order-broadcast) |
| Atomic commit across participants | [Two-Phase Commit](catalog/09-consistency-and-consensus.md#two-phase-commit) |
| Agreement that survives minority failure | [Fault-Tolerant Consensus](catalog/09-consistency-and-consensus.md#fault-tolerant-consensus) |
| Locks, elections, config, membership without writing Raft | [Coordination Services](catalog/09-consistency-and-consensus.md#coordination-services) |

Equivalences to remember: linearizable CAS ≡ total order broadcast ≡ consensus. Lamport timestamps cannot decide "who won" at request time; version vectors detect concurrency but do not order it. Hierarchy and availability classes: [Consistency Models Map](catalog/09-consistency-and-consensus.md#consistency-models-map).

## 10. Batch processing

```
Join two datasets:
├─ one side fits in memory on every worker → Broadcast Hash Joins
├─ both already bucketed on the key with the same hash and count → Partitioned Hash Joins
│     (also sorted → map-side merge, see Sort-Merge Joins)
└─ otherwise → Sort-Merge Joins (reduce-side, the general fallback)
Any key carrying a large share of records → add Skew Handling.
```

| Need | → Mechanism |
|---|---|
| Quick analysis on one machine; composable steps | [Unix Pipeline Philosophy](catalog/10-batch-processing.md#unix-pipeline-philosophy) |
| Reason about shuffles, retries and data movement | [MapReduce](catalog/10-batch-processing.md#mapreduce) |
| Join two large datasets on a key | [Sort-Merge Joins](catalog/10-batch-processing.md#sort-merge-joins) |
| Join a large dataset with a small one | [Broadcast Hash Joins](catalog/10-batch-processing.md#broadcast-hash-joins) |
| Repeated joins of co-bucketed tables | [Partitioned Hash Joins](catalog/10-batch-processing.md#partitioned-hash-joins) |
| Straggler tasks from hot keys | [Skew Handling](catalog/10-batch-processing.md#skew-handling) |
| Publish indexes, KV files or tables safely; roll back bad outputs | [Immutable Batch Outputs](catalog/10-batch-processing.md#immutable-batch-outputs) |
| Multi-stage pipelines without materializing every step | [Dataflow Engines](catalog/10-batch-processing.md#dataflow-engines) |
| Iterative whole-graph algorithms (PageRank, components) | [Bulk Synchronous Parallel Graph Processing](catalog/10-batch-processing.md#bulk-synchronous-parallel-graph-processing) |

## 11. Stream processing

| Need | → Mechanism |
|---|---|
| Durable, replayable, per-key ordered event transport | [Log-Based Message Brokers](catalog/11-stream-processing.md#log-based-message-brokers) |
| Keep search, caches, warehouses in sync with a DB | [Change Data Capture](catalog/11-stream-processing.md#change-data-capture) (or outbox) |
| History of intent as the source of truth; multiple read models | [Event Sourcing](catalog/11-stream-processing.md#event-sourcing) |
| Correlate two event streams within a time bound | [Stream-Stream Joins](catalog/11-stream-processing.md#stream-stream-joins) |
| Enrich events from a changing reference table | [Stream-Table Joins](catalog/11-stream-processing.md#stream-table-joins) |
| Maintain a materialized join of two changelogs | [Table-Table Joins](catalog/11-stream-processing.md#table-table-joins) |
| Aggregate unbounded input over time | [Windowing](catalog/11-stream-processing.md#windowing) |
| Correct results under delay and on replay | [Event Time vs Processing Time](catalog/11-stream-processing.md#event-time-vs-processing-time) |
| Effectively-once state and outputs | [Exactly-Once Stream Processing](catalog/11-stream-processing.md#exactly-once-stream-processing) |

Queue vs log: per-message load balancing of slow independent jobs → AMQP-style queue; ordered, replayable, multi-consumer → log. Engine choice: [Stream Processing Engines Compared](catalog/11-stream-processing.md#stream-processing-engines-compared).

## 12. Derived data and architecture

| Need | → Mechanism | ✗ Don't |
|---|---|---|
| Many specialized stores kept consistent | [Derived Data Integration](catalog/12-future-of-data-systems.md#derived-data-integration) | Dual writes; XA across heterogeneous stores |
| Fresh approximate + exact batch reconciliation (legacy shape) | [Lambda Architecture](catalog/12-future-of-data-systems.md#lambda-architecture) | Start new systems with two codebases |
| Reprocess by replaying the log through one pipeline | [Kappa Architecture](catalog/12-future-of-data-systems.md#kappa-architecture) | Replay with short retention or processing-time logic |
| Indexes/caches/views as separate log-fed components | [Unbundling the Database](catalog/12-future-of-data-systems.md#unbundling-the-database) | Unbundle when one Postgres suffices |
| Decide what to precompute vs compute on read | [Write Path and Read Path](catalog/12-future-of-data-systems.md#write-path-and-read-path) | Precompute rarely read views |
| Exactly-once from the user's click to the database | [End-to-End Argument](catalog/12-future-of-data-systems.md#end-to-end-argument) | Trust per-layer "exactly-once" |
| Uniqueness or transfers without distributed transactions | [Constraints via Logs](catalog/12-future-of-data-systems.md#constraints-via-logs) | Reply "success" before the outcome event |
| Spend coordination only where corruption would be permanent | [Timeliness vs Integrity](catalog/12-future-of-data-systems.md#timeliness-vs-integrity) | Call dual-write divergence "eventual consistency" |
| Prove derived data is right; detect silent corruption | [Auditability](catalog/12-future-of-data-systems.md#auditability) | Verify only that jobs ran |
| Systems that score, track or decide about people | [Data Ethics](catalog/12-future-of-data-systems.md#data-ethics) | Collect everything "in case" |

## 13. Load, latency, scale and operability

| Need | → Mechanism |
|---|---|
| Contain faults; prove recovery paths | [Fault Tolerance](catalog/01-reliability-scalability-maintainability.md#fault-tolerance) |
| Name what you scale along | [Load Parameters](catalog/01-reliability-scalability-maintainability.md#load-parameters) |
| Promise and measure latency correctly | [Percentile Latency](catalog/01-reliability-scalability-maintainability.md#percentile-latency) |
| Precompute feeds/inboxes vs assemble on read | [Fan-Out on Write vs Read](catalog/01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read) |
| Bigger box, more boxes, or disaggregated | [Scaling Up vs Scaling Out](catalog/01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out) |
| Operability, simplicity, evolvability (expand/contract) | [Maintainability Principles](catalog/01-reliability-scalability-maintainability.md#maintainability-principles) |

SLIs, SLOs, error budgets and burn rates: [Measuring What Matters](catalog/01-reliability-scalability-maintainability.md#measuring-what-matters). Numbers: [capacity-and-latency-math.md](capacity-and-latency-math.md).

## 14. Coverage index

All 106 catalog mechanisms, by chapter.

- **Ch 1:** [Fault Tolerance](catalog/01-reliability-scalability-maintainability.md#fault-tolerance) · [Load Parameters](catalog/01-reliability-scalability-maintainability.md#load-parameters) · [Percentile Latency](catalog/01-reliability-scalability-maintainability.md#percentile-latency) · [Fan-Out on Write vs Read](catalog/01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read) · [Scaling Up vs Scaling Out](catalog/01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out) · [Maintainability Principles](catalog/01-reliability-scalability-maintainability.md#maintainability-principles)
- **Ch 2:** [Relational Model](catalog/02-data-models-and-query-languages.md#relational-model) · [Document Model](catalog/02-data-models-and-query-languages.md#document-model) · [Property Graph Model](catalog/02-data-models-and-query-languages.md#property-graph-model) · [Triple Store Model](catalog/02-data-models-and-query-languages.md#triple-store-model) · [Declarative Queries](catalog/02-data-models-and-query-languages.md#declarative-queries) · [Schema-on-Read vs Schema-on-Write](catalog/02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write) · [Normalization vs Denormalization](catalog/02-data-models-and-query-languages.md#normalization-vs-denormalization)
- **Ch 3:** [Append-Only Log](catalog/03-storage-and-retrieval.md#append-only-log) · [Hash Index](catalog/03-storage-and-retrieval.md#hash-index) · [SSTables and LSM-Trees](catalog/03-storage-and-retrieval.md#sstables-and-lsm-trees) · [B-Trees](catalog/03-storage-and-retrieval.md#b-trees) · [Write-Ahead Log](catalog/03-storage-and-retrieval.md#write-ahead-log) · [Secondary and Covering Indexes](catalog/03-storage-and-retrieval.md#secondary-and-covering-indexes) · [Bloom Filters](catalog/03-storage-and-retrieval.md#bloom-filters) · [Column-Oriented Storage](catalog/03-storage-and-retrieval.md#column-oriented-storage) · [Materialized Views and Data Cubes](catalog/03-storage-and-retrieval.md#materialized-views-and-data-cubes) · [In-Memory Databases](catalog/03-storage-and-retrieval.md#in-memory-databases)
- **Ch 4:** [Language-Specific Serialization](catalog/04-encoding-and-evolution.md#language-specific-serialization) · [Textual Encodings](catalog/04-encoding-and-evolution.md#textual-encodings) · [Schema-Based Binary Encoding](catalog/04-encoding-and-evolution.md#schema-based-binary-encoding) · [Avro Writer and Reader Schemas](catalog/04-encoding-and-evolution.md#avro-writer-and-reader-schemas) · [Forward and Backward Compatibility](catalog/04-encoding-and-evolution.md#forward-and-backward-compatibility) · [Dataflow Through Databases](catalog/04-encoding-and-evolution.md#dataflow-through-databases) · [Dataflow Through Services](catalog/04-encoding-and-evolution.md#dataflow-through-services) · [Message-Passing Dataflow](catalog/04-encoding-and-evolution.md#message-passing-dataflow)
- **Ch 5:** [Single-Leader Replication](catalog/05-replication.md#single-leader-replication) · [Synchronous vs Asynchronous Replication](catalog/05-replication.md#synchronous-vs-asynchronous-replication) · [Replication Log Formats](catalog/05-replication.md#replication-log-formats) · [Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency) · [Monotonic Reads](catalog/05-replication.md#monotonic-reads) · [Consistent Prefix Reads](catalog/05-replication.md#consistent-prefix-reads) · [Multi-Leader Replication](catalog/05-replication.md#multi-leader-replication) · [Conflict Resolution](catalog/05-replication.md#conflict-resolution) · [Leaderless Replication](catalog/05-replication.md#leaderless-replication) · [Quorum Reads and Writes](catalog/05-replication.md#quorum-reads-and-writes) · [Sloppy Quorums and Hinted Handoff](catalog/05-replication.md#sloppy-quorums-and-hinted-handoff) · [Read Repair and Anti-Entropy](catalog/05-replication.md#read-repair-and-anti-entropy) · [Version Vectors](catalog/05-replication.md#version-vectors)
- **Ch 6:** [Key-Range Partitioning](catalog/06-partitioning.md#key-range-partitioning) · [Hash Partitioning](catalog/06-partitioning.md#hash-partitioning) · [Consistent Hashing](catalog/06-partitioning.md#consistent-hashing) · [Hot Spot Mitigation](catalog/06-partitioning.md#hot-spot-mitigation) · [Document-Partitioned Secondary Indexes](catalog/06-partitioning.md#document-partitioned-secondary-indexes) · [Term-Partitioned Secondary Indexes](catalog/06-partitioning.md#term-partitioned-secondary-indexes) · [Fixed-Partition Rebalancing](catalog/06-partitioning.md#fixed-partition-rebalancing) · [Dynamic Partitioning](catalog/06-partitioning.md#dynamic-partitioning) · [Request Routing](catalog/06-partitioning.md#request-routing)
- **Ch 7:** [ACID Transactions](catalog/07-transactions.md#acid-transactions) · [Read Committed](catalog/07-transactions.md#read-committed) · [Snapshot Isolation](catalog/07-transactions.md#snapshot-isolation) · [Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates) · [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms) · [Materializing Conflicts](catalog/07-transactions.md#materializing-conflicts) · [Actual Serial Execution](catalog/07-transactions.md#actual-serial-execution) · [Two-Phase Locking](catalog/07-transactions.md#two-phase-locking) · [Serializable Snapshot Isolation](catalog/07-transactions.md#serializable-snapshot-isolation)
- **Ch 8:** [Partial Failure](catalog/08-trouble-with-distributed-systems.md#partial-failure) · [Timeouts and Failure Detection](catalog/08-trouble-with-distributed-systems.md#timeouts-and-failure-detection) · [Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks) · [Process Pauses](catalog/08-trouble-with-distributed-systems.md#process-pauses) · [Leases](catalog/08-trouble-with-distributed-systems.md#leases) · [Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens) · [Byzantine Fault Tolerance](catalog/08-trouble-with-distributed-systems.md#byzantine-fault-tolerance) · [System Models](catalog/08-trouble-with-distributed-systems.md#system-models)
- **Ch 9:** [Linearizability](catalog/09-consistency-and-consensus.md#linearizability) · [The CAP Theorem](catalog/09-consistency-and-consensus.md#the-cap-theorem) · [Causal Consistency](catalog/09-consistency-and-consensus.md#causal-consistency) · [Lamport Timestamps](catalog/09-consistency-and-consensus.md#lamport-timestamps) · [Total Order Broadcast](catalog/09-consistency-and-consensus.md#total-order-broadcast) · [Two-Phase Commit](catalog/09-consistency-and-consensus.md#two-phase-commit) · [Fault-Tolerant Consensus](catalog/09-consistency-and-consensus.md#fault-tolerant-consensus) · [Coordination Services](catalog/09-consistency-and-consensus.md#coordination-services)
- **Ch 10:** [Unix Pipeline Philosophy](catalog/10-batch-processing.md#unix-pipeline-philosophy) · [MapReduce](catalog/10-batch-processing.md#mapreduce) · [Sort-Merge Joins](catalog/10-batch-processing.md#sort-merge-joins) · [Broadcast Hash Joins](catalog/10-batch-processing.md#broadcast-hash-joins) · [Partitioned Hash Joins](catalog/10-batch-processing.md#partitioned-hash-joins) · [Skew Handling](catalog/10-batch-processing.md#skew-handling) · [Immutable Batch Outputs](catalog/10-batch-processing.md#immutable-batch-outputs) · [Dataflow Engines](catalog/10-batch-processing.md#dataflow-engines) · [Bulk Synchronous Parallel Graph Processing](catalog/10-batch-processing.md#bulk-synchronous-parallel-graph-processing)
- **Ch 11:** [Log-Based Message Brokers](catalog/11-stream-processing.md#log-based-message-brokers) · [Change Data Capture](catalog/11-stream-processing.md#change-data-capture) · [Event Sourcing](catalog/11-stream-processing.md#event-sourcing) · [Stream-Stream Joins](catalog/11-stream-processing.md#stream-stream-joins) · [Stream-Table Joins](catalog/11-stream-processing.md#stream-table-joins) · [Table-Table Joins](catalog/11-stream-processing.md#table-table-joins) · [Windowing](catalog/11-stream-processing.md#windowing) · [Event Time vs Processing Time](catalog/11-stream-processing.md#event-time-vs-processing-time) · [Exactly-Once Stream Processing](catalog/11-stream-processing.md#exactly-once-stream-processing)
- **Ch 12:** [Derived Data Integration](catalog/12-future-of-data-systems.md#derived-data-integration) · [Lambda Architecture](catalog/12-future-of-data-systems.md#lambda-architecture) · [Kappa Architecture](catalog/12-future-of-data-systems.md#kappa-architecture) · [Unbundling the Database](catalog/12-future-of-data-systems.md#unbundling-the-database) · [Write Path and Read Path](catalog/12-future-of-data-systems.md#write-path-and-read-path) · [End-to-End Argument](catalog/12-future-of-data-systems.md#end-to-end-argument) · [Constraints via Logs](catalog/12-future-of-data-systems.md#constraints-via-logs) · [Timeliness vs Integrity](catalog/12-future-of-data-systems.md#timeliness-vs-integrity) · [Auditability](catalog/12-future-of-data-systems.md#auditability) · [Data Ethics](catalog/12-future-of-data-systems.md#data-ethics)
