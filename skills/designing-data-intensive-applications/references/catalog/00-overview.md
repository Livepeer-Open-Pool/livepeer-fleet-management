# Designing Data-Intensive Applications: Deep-Dive Reference

This is the master index for a deep dive into the core patterns and techniques in *Designing Data-Intensive Applications* by Martin Kleppmann (O'Reilly; 1st edition 2017, 2nd edition co-authored with Chris Riccomini). The structure follows the 1st edition's twelve chapters. Each chapter file also notes where modern practice has moved on, such as object-storage lakehouses, Raft becoming the default, NewSQL and streaming databases.

Unlike *Enterprise Integration Patterns*, DDIA is not a named pattern catalog. It explains the *mechanisms* inside data systems and the *tradeoffs* between them. Here, each mechanism (an LSM-tree, a quorum, a fencing token, a CDC pipeline) is treated as a "pattern" with the same shape:

- **Intent**: the pattern in one sentence.
- **Problem**: what goes wrong without it.
- **How It Works**: the mechanism in depth, usually with a diagram or a worked timeline.
- **Tradeoffs**: what it costs compared with the alternatives.
- **Proper Use Cases**: concrete scenarios where it fits.
- **When Not to Use / Pitfalls**: misuse, failure modes and misconceptions.
- **Real-World Systems**: databases and engines that implement it.
- **Related Patterns**: cross-links to related patterns.

The companion deep dive, Enterprise Integration Patterns (see the `enterprise-integration-patterns` skill), covers the messaging layer between systems. DDIA covers what happens *inside* and *underneath* them. The two meet at logs, brokers, CDC and idempotency.

## The Book's Big Idea

Every data system makes tradeoffs among **reliability, scalability and maintainability**. You can only make those tradeoffs deliberately if you understand the mechanisms underneath. The book climbs through three layers:

```mermaid
flowchart TB
    subgraph P1["Part I — Foundations (one machine)"]
      C1[1 Reliability, Scalability, Maintainability] --> C2[2 Data Models] --> C3[3 Storage & Retrieval] --> C4[4 Encoding & Evolution]
    end
    subgraph P2["Part II — Distributed Data (many machines)"]
      C5[5 Replication] --> C6[6 Partitioning] --> C7[7 Transactions] --> C8[8 Trouble with Distributed Systems] --> C9[9 Consistency & Consensus]
    end
    subgraph P3["Part III — Derived Data (many systems)"]
      C10[10 Batch Processing] --> C11[11 Stream Processing] --> C12[12 Future of Data Systems]
    end
    P1 --> P2 --> P3
```

Part III's distinction runs through the whole book:

- **Systems of record** hold the authoritative data.
- **Derived data systems** (caches, indexes, materialized views, search, analytics) are rebuilt from the systems of record.

Much of modern architecture amounts to keeping derived data correct, usually by treating a log as the source of truth.

---

## Full Pattern Index

### Part I: Foundations of Data Systems

#### 1. [Reliable, Scalable, and Maintainable Applications](01-reliability-scalability-maintainability.md)

| Pattern | In one line |
|---|---|
| [Fault Tolerance](01-reliability-scalability-maintainability.md#fault-tolerance) | Keep a fault (one component deviating) from becoming a failure (the whole system stopping). Inject faults on purpose to prove it. |
| [Load Parameters](01-reliability-scalability-maintainability.md#load-parameters) | Describe load with the numbers that actually drive your architecture, not a generic "requests per second". |
| [Percentile Latency](01-reliability-scalability-maintainability.md#percentile-latency) | Measure p50, p99 and p999 rather than averages. Tail latency compounds under fan-out. |
| [Fan-Out on Write vs Read](01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read) | Precompute results at write time or compute them at read time. Twitter's timeline is the example, with a hybrid for celebrity accounts. |
| [Scaling Up vs Scaling Out](01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out) | Use bigger machines or more machines. Elasticity, and keeping stateful systems on one node as long as you can. |
| [Maintainability Principles](01-reliability-scalability-maintainability.md#maintainability-principles) | Operability, simplicity (removing accidental complexity) and evolvability. |

#### 2. [Data Models and Query Languages](02-data-models-and-query-languages.md)

| Pattern | In one line |
|---|---|
| [Relational Model](02-data-models-and-query-languages.md#relational-model) | Tables, joins and a query optimizer. The general-purpose default. |
| [Document Model](02-data-models-and-query-languages.md#document-model) | Self-contained, tree-shaped records with locality. Join support is weaker. |
| [Property Graph Model](02-data-models-and-query-languages.md#property-graph-model) | Vertices and edges with properties, queried in Cypher. For highly connected data. |
| [Triple Store Model](02-data-models-and-query-languages.md#triple-store-model) | Subject–predicate–object facts, queried in SPARQL or Datalog. |
| [Declarative Queries](02-data-models-and-query-languages.md#declarative-queries) | Say *what* you want and let the engine choose *how*. This enables optimization and parallelism. |
| [Schema-on-Read vs Schema-on-Write](02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write) | Implicit structure checked by readers versus explicit structure enforced by the database. |
| [Normalization vs Denormalization](02-data-models-and-query-languages.md#normalization-vs-denormalization) | Store each fact once (IDs), or duplicate it for faster reads. |

#### 3. [Storage and Retrieval](03-storage-and-retrieval.md)

| Pattern | In one line |
|---|---|
| [Append-Only Log](03-storage-and-retrieval.md#append-only-log) | Sequential writes, immutable segments, compaction. The simplest database there is. |
| [Hash Index](03-storage-and-retrieval.md#hash-index) | An in-memory map from key to file offset (Bitcask). Fast, but every key must fit in RAM. |
| [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees) | A memtable flushed to sorted, immutable files that are merged in the background. Optimized for writes. |
| [B-Trees](03-storage-and-retrieval.md#b-trees) | Fixed-size pages updated in place. Predictable reads and the OLTP standard. |
| [Write-Ahead Log](03-storage-and-retrieval.md#write-ahead-log) | Log every change before applying it, so a crash can be recovered from. |
| [Secondary and Covering Indexes](03-storage-and-retrieval.md#secondary-and-covering-indexes) | Heap files, clustered indexes, covering indexes and multi-column indexes. |
| [Bloom Filters](03-storage-and-retrieval.md#bloom-filters) | A probabilistic "definitely not here" that skips unnecessary disk reads. |
| [Column-Oriented Storage](03-storage-and-retrieval.md#column-oriented-storage) | Store each column separately and compress it. Built for analytic scans (OLAP). |
| [Materialized Views and Data Cubes](03-storage-and-retrieval.md#materialized-views-and-data-cubes) | Precomputed aggregates. Faster reads, slower and less flexible writes. |
| [In-Memory Databases](03-storage-and-retrieval.md#in-memory-databases) | Their speed comes from avoiding on-disk encoding, not from avoiding disk reads. |

#### 4. [Encoding and Evolution](04-encoding-and-evolution.md)

| Pattern | In one line |
|---|---|
| [Language-Specific Serialization](04-encoding-and-evolution.md#language-specific-serialization) | Java Serializable, pickle and similar. Avoid them: they bring lock-in, security holes and poor versioning. |
| [Textual Encodings](04-encoding-and-evolution.md#textual-encodings) | JSON, XML and CSV. Universal, but ambiguous about numbers and binary data, and verbose. |
| [Schema-Based Binary Encoding](04-encoding-and-evolution.md#schema-based-binary-encoding) | Thrift and Protobuf. Field tags give compact, evolvable messages. |
| [Avro Writer and Reader Schemas](04-encoding-and-evolution.md#avro-writer-and-reader-schemas) | Data carries no tags. The writer's and reader's schemas are resolved against each other at read time. |
| [Forward and Backward Compatibility](04-encoding-and-evolution.md#forward-and-backward-compatibility) | Old code reads new data and new code reads old data, which is what makes rolling upgrades possible. |
| [Dataflow Through Databases](04-encoding-and-evolution.md#dataflow-through-databases) | Writing to a database is a message to your future self, and data outlives the code that wrote it. |
| [Dataflow Through Services](04-encoding-and-evolution.md#dataflow-through-services) | REST and RPC, and why a network call is not a local function call. |
| [Message-Passing Dataflow](04-encoding-and-evolution.md#message-passing-dataflow) | Brokers and actors. Asynchronous and decoupled, with built-in buffering. |

### Part II: Distributed Data

#### 5. [Replication](05-replication.md)

| Pattern | In one line |
|---|---|
| [Single-Leader Replication](05-replication.md#single-leader-replication) | One node accepts writes and followers apply its log. Failover is the hard part. |
| [Synchronous vs Asynchronous Replication](05-replication.md#synchronous-vs-asynchronous-replication) | Trade durability for latency. Semi-sync and chain replication sit in between. |
| [Replication Log Formats](05-replication.md#replication-log-formats) | Statement-based, WAL shipping, or logical (row-based) logs. Logical logs are what make CDC possible. |
| [Read-Your-Writes Consistency](05-replication.md#read-your-writes-consistency) | Users always see their own updates, even when replicas lag. |
| [Monotonic Reads](05-replication.md#monotonic-reads) | Reads never appear to go back in time. |
| [Consistent Prefix Reads](05-replication.md#consistent-prefix-reads) | Readers never see an effect before its cause. |
| [Multi-Leader Replication](05-replication.md#multi-leader-replication) | Writes are accepted in several places (multiple datacenters, offline clients). Conflicts are inevitable. |
| [Conflict Resolution](05-replication.md#conflict-resolution) | Avoid conflicts, or resolve them with last-write-wins, custom merges, CRDTs or operational transformation. |
| [Leaderless Replication](05-replication.md#leaderless-replication) | Dynamo-style: clients write to and read from several replicas directly. |
| [Quorum Reads and Writes](05-replication.md#quorum-reads-and-writes) | w + r > n means read and write sets overlap. That overlap is *not* linearizability. |
| [Sloppy Quorums and Hinted Handoff](05-replication.md#sloppy-quorums-and-hinted-handoff) | Accept writes on any reachable nodes for availability, and lose the overlap guarantee. |
| [Read Repair and Anti-Entropy](05-replication.md#read-repair-and-anti-entropy) | Repair stale replicas when they're read, or in the background using Merkle trees. |
| [Version Vectors](05-replication.md#version-vectors) | Detect concurrent writes and keep both versions as siblings to merge. |

#### 6. [Partitioning (Sharding)](06-partitioning.md)

| Pattern | In one line |
|---|---|
| [Key-Range Partitioning](06-partitioning.md#key-range-partitioning) | Each partition holds a sorted range of keys. Range scans are cheap, but sequential keys create hot spots. |
| [Hash Partitioning](06-partitioning.md#hash-partitioning) | Partition by a hash of the key. Load spreads evenly, but range queries are lost. |
| [Consistent Hashing](06-partitioning.md#consistent-hashing) | A hash ring with virtual nodes, so adding a node moves only a small share of the keys. |
| [Hot Spot Mitigation](06-partitioning.md#hot-spot-mitigation) | Salt or split hot keys at the application level. |
| [Document-Partitioned Secondary Indexes](06-partitioning.md#document-partitioned-secondary-indexes) | Each partition indexes its own documents (a local index). Queries must scatter to every partition and gather. |
| [Term-Partitioned Secondary Indexes](06-partitioning.md#term-partitioned-secondary-indexes) | The index is partitioned by term (a global index). Reads are fast and updates are asynchronous. |
| [Fixed-Partition Rebalancing](06-partitioning.md#fixed-partition-rebalancing) | Create many more partitions than nodes up front, then move whole partitions between nodes. |
| [Dynamic Partitioning](06-partitioning.md#dynamic-partitioning) | Partitions split and merge as they grow and shrink (HBase regions, Spanner splits). |
| [Request Routing](06-partitioning.md#request-routing) | Find the node that holds a key: via any node, a routing tier, or a partition-aware client. |

#### 7. [Transactions](07-transactions.md)

| Pattern | In one line |
|---|---|
| [ACID Transactions](07-transactions.md#acid-transactions) | Atomicity means abortability. The C (consistency) is the application's job. |
| [Read Committed](07-transactions.md#read-committed) | No dirty reads and no dirty writes. The baseline most databases provide. |
| [Snapshot Isolation](07-transactions.md#snapshot-isolation) | MVCC gives each transaction a consistent snapshot. Readers never block writers. |
| [Preventing Lost Updates](07-transactions.md#preventing-lost-updates) | Atomic operations, SELECT FOR UPDATE, compare-and-set, or automatic detection. |
| [Write Skew and Phantoms](07-transactions.md#write-skew-and-phantoms) | Two transactions read the same data, then write *different* rows, and an invariant breaks. |
| [Materializing Conflicts](07-transactions.md#materializing-conflicts) | Turn a phantom into a row you can lock. A last resort. |
| [Actual Serial Execution](07-transactions.md#actual-serial-execution) | One thread, in memory, running stored procedures (VoltDB, Redis). |
| [Two-Phase Locking](07-transactions.md#two-phase-locking) | Pessimistic serializability with shared and exclusive locks plus predicate or next-key locks. |
| [Serializable Snapshot Isolation](07-transactions.md#serializable-snapshot-isolation) | Optimistic: detect dangerous read/write dependencies and abort at commit time. |

#### 8. [The Trouble with Distributed Systems](08-trouble-with-distributed-systems.md)

| Pattern | In one line |
|---|---|
| [Partial Failure](08-trouble-with-distributed-systems.md#partial-failure) | Some parts break while others work, and it is nondeterministic which. This is the defining property of distributed systems. |
| [Timeouts and Failure Detection](08-trouble-with-distributed-systems.md#timeouts-and-failure-detection) | An asynchronous network can't tell a slow node from a dead one. Adaptive (phi-accrual) detectors help. |
| [Unreliable Clocks](08-trouble-with-distributed-systems.md#unreliable-clocks) | Time-of-day clocks jump and drift. Never order events across nodes by them. |
| [Process Pauses](08-trouble-with-distributed-systems.md#process-pauses) | GC, VM migration or swapping can freeze a thread at any point without warning. |
| [Leases](08-trouble-with-distributed-systems.md#leases) | Time-bounded locks. They are only safe when combined with fencing. |
| [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens) | Increasing numbers that let storage reject writes from a node that has lost its lease. |
| [Byzantine Fault Tolerance](08-trouble-with-distributed-systems.md#byzantine-fault-tolerance) | Tolerating nodes that lie. Rarely needed inside a single organization. |
| [System Models](08-trouble-with-distributed-systems.md#system-models) | Assumptions about timing and failures, and the difference between safety and liveness. |

#### 9. [Consistency and Consensus](09-consistency-and-consensus.md)

| Pattern | In one line |
|---|---|
| [Linearizability](09-consistency-and-consensus.md#linearizability) | The system behaves as if there were one copy of the data and every operation were atomic. |
| [The CAP Theorem](09-consistency-and-consensus.md#the-cap-theorem) | During a network partition, choose linearizability or availability. It is narrower than it sounds. |
| [Causal Consistency](09-consistency-and-consensus.md#causal-consistency) | The strongest model that stays available during partitions. Preserves happens-before. |
| [Lamport Timestamps](09-consistency-and-consensus.md#lamport-timestamps) | A (counter, nodeId) pair gives a total order consistent with causality. |
| [Total Order Broadcast](09-consistency-and-consensus.md#total-order-broadcast) | Every node delivers the same messages in the same order. Equivalent to consensus. |
| [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit) | Atomic commit across nodes. Blocks if the coordinator fails. |
| [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus) | Raft, Paxos, Zab: epochs plus quorums let nodes agree despite failures. |
| [Coordination Services](09-consistency-and-consensus.md#coordination-services) | ZooKeeper and etcd provide locks, leader election, membership and configuration. |

### Part III: Derived Data

#### 10. [Batch Processing](10-batch-processing.md)

| Pattern | In one line |
|---|---|
| [Unix Pipeline Philosophy](10-batch-processing.md#unix-pipeline-philosophy) | Small tools, a uniform interface, and inputs that are never modified. |
| [MapReduce](10-batch-processing.md#mapreduce) | Map, shuffle (sort by key), reduce over a distributed filesystem. |
| [Sort-Merge Joins](10-batch-processing.md#sort-merge-joins) | A reduce-side join: bring together all records with the same key. |
| [Broadcast Hash Joins](10-batch-processing.md#broadcast-hash-joins) | A map-side join: load the small table into memory on every mapper. |
| [Partitioned Hash Joins](10-batch-processing.md#partitioned-hash-joins) | A map-side join where both inputs are already partitioned the same way. |
| [Skew Handling](10-batch-processing.md#skew-handling) | Spread hot keys across several reducers. |
| [Immutable Batch Outputs](10-batch-processing.md#immutable-batch-outputs) | Build indexes and key-value files offline and swap them in atomically. Easy to roll back. |
| [Dataflow Engines](10-batch-processing.md#dataflow-engines) | Spark, Tez and Flink: operator DAGs that avoid materializing intermediate results. |
| [Bulk Synchronous Parallel Graph Processing](10-batch-processing.md#bulk-synchronous-parallel-graph-processing) | Pregel: vertices send messages to each other in supersteps. |

#### 11. [Stream Processing](11-stream-processing.md)

| Pattern | In one line |
|---|---|
| [Log-Based Message Brokers](11-stream-processing.md#log-based-message-brokers) | Partitioned append-only logs with consumer offsets. Messages can be replayed. |
| [Change Data Capture](11-stream-processing.md#change-data-capture) | Turn a database's replication log into a stream of changes. |
| [Event Sourcing](11-stream-processing.md#event-sourcing) | Store immutable domain events as the source of truth, and derive state from them. |
| [Stream-Stream Joins](11-stream-processing.md#stream-stream-joins) | Join two event streams within a time window. |
| [Stream-Table Joins](11-stream-processing.md#stream-table-joins) | Enrich events from a local copy of a table that CDC keeps up to date. |
| [Table-Table Joins](11-stream-processing.md#table-table-joins) | Keep a materialized join up to date from two changelogs. |
| [Windowing](11-stream-processing.md#windowing) | Tumbling, hopping, sliding and session windows. |
| [Event Time vs Processing Time](11-stream-processing.md#event-time-vs-processing-time) | Watermarks, events that arrive late, and correcting for device clocks. |
| [Exactly-Once Stream Processing](11-stream-processing.md#exactly-once-stream-processing) | Microbatching, checkpointing, atomic commit and idempotence. |

#### 12. [The Future of Data Systems](12-future-of-data-systems.md)

| Pattern | In one line |
|---|---|
| [Derived Data Integration](12-future-of-data-systems.md#derived-data-integration) | One log of record, with every other store derived from it, instead of distributed transactions. |
| [Lambda Architecture](12-future-of-data-systems.md#lambda-architecture) | A batch layer for correctness plus a speed layer for freshness. Two codebases to maintain. |
| [Kappa Architecture](12-future-of-data-systems.md#kappa-architecture) | A single streaming path that reprocesses by replaying the log. |
| [Unbundling the Database](12-future-of-data-systems.md#unbundling-the-database) | Indexes, caches and views as separate services, connected by logs ("the database inside-out"). |
| [Write Path and Read Path](12-future-of-data-systems.md#write-path-and-read-path) | Choose how much work to do eagerly at write time and how much lazily at read time. |
| [End-to-End Argument](12-future-of-data-systems.md#end-to-end-argument) | Exactly-once and integrity need end-to-end request IDs. Lower layers can't provide them alone. |
| [Constraints via Logs](12-future-of-data-systems.md#constraints-via-logs) | Enforce uniqueness by processing requests in order through a partitioned log. |
| [Timeliness vs Integrity](12-future-of-data-systems.md#timeliness-vs-integrity) | Integrity violations are permanent, while slowness eventually goes away. Prioritize integrity accordingly. |
| [Auditability](12-future-of-data-systems.md#auditability) | Trust, but verify: continuously check data end to end. |
| [Data Ethics](12-future-of-data-systems.md#data-ethics) | Predictive analytics, bias, surveillance, consent, and data as a toxic asset. |

---

## Problem → Pattern Quick-Finder

| If you need to… | Reach for |
|---|---|
| Absorb very high write throughput | [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees) |
| Get predictable point reads and range reads in OLTP | [B-Trees](03-storage-and-retrieval.md#b-trees) |
| Run fast analytic scans over billions of rows | [Column-Oriented Storage](03-storage-and-retrieval.md#column-oriented-storage) |
| Evolve schemas with zero-downtime rolling deploys | [Forward and Backward Compatibility](04-encoding-and-evolution.md#forward-and-backward-compatibility), [Avro Writer and Reader Schemas](04-encoding-and-evolution.md#avro-writer-and-reader-schemas) |
| Stop users seeing their own edit "disappear" | [Read-Your-Writes Consistency](05-replication.md#read-your-writes-consistency) |
| Write in several regions or work offline | [Multi-Leader Replication](05-replication.md#multi-leader-replication) + [Conflict Resolution](05-replication.md#conflict-resolution) |
| Stay writable through node failures | [Leaderless Replication](05-replication.md#leaderless-replication) + [Quorum Reads and Writes](05-replication.md#quorum-reads-and-writes) |
| Scale beyond one machine's storage or write capacity | [Hash Partitioning](06-partitioning.md#hash-partitioning) / [Key-Range Partitioning](06-partitioning.md#key-range-partitioning) |
| Handle a celebrity key that melts one shard | [Hot Spot Mitigation](06-partitioning.md#hot-spot-mitigation) |
| Prevent double-booking or overdrawing an account | [Write Skew and Phantoms](07-transactions.md#write-skew-and-phantoms) → [Serializable Snapshot Isolation](07-transactions.md#serializable-snapshot-isolation) |
| Make a counter increment safe under concurrency | [Preventing Lost Updates](07-transactions.md#preventing-lost-updates) |
| Make a distributed lock actually safe | [Leases](08-trouble-with-distributed-systems.md#leases) + [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens) |
| Elect one leader, or enforce a unique username globally | [Linearizability](09-consistency-and-consensus.md#linearizability), [Coordination Services](09-consistency-and-consensus.md#coordination-services) |
| Commit atomically across two databases | [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit), or better, [Derived Data Integration](12-future-of-data-systems.md#derived-data-integration) |
| Keep a search index or cache in sync with the DB | [Change Data Capture](11-stream-processing.md#change-data-capture) |
| Keep a complete history and rebuild state at any time | [Event Sourcing](11-stream-processing.md#event-sourcing) |
| Join a click stream with user profiles in real time | [Stream-Table Joins](11-stream-processing.md#stream-table-joins) |
| Count events per 5 minutes correctly when some arrive late | [Windowing](11-stream-processing.md#windowing) + [Event Time vs Processing Time](11-stream-processing.md#event-time-vs-processing-time) |
| Rebuild a broken derived view | [Kappa Architecture](12-future-of-data-systems.md#kappa-architecture) (replay), [Immutable Batch Outputs](10-batch-processing.md#immutable-batch-outputs) |
| Get exactly-once effects from client to database | [End-to-End Argument](12-future-of-data-systems.md#end-to-end-argument) |

## Recurring Themes Across the Book

1. **The log is the core abstraction.** The WAL (ch. 3), replication logs (ch. 5), total order broadcast (ch. 9), Kafka (ch. 11) and the log of record (ch. 12) are all the same idea at different scales.
2. **Immutability makes things simpler.** SSTables, MVCC snapshots, batch outputs, event sourcing and derived views are all easier to reason about because data is never overwritten.
3. **Nothing is free.** Each guarantee costs latency, availability or complexity. The aim is to know which guarantees you actually need.
4. **Names lie.** "Repeatable read", "consistency", "exactly-once" and "CAP" mean different things to different vendors. Reason from the anomalies, not the labels.
5. **Keep correctness end to end.** Lower layers reduce failures but can't remove them. Idempotency keys and end-to-end checks belong in the application.

## Suggested Reading Paths

- **Backend engineer choosing a database:** chapters 2, 3, 7 and then 5.
- **Designing a globally distributed service:** chapters 5, 6, 8 and then 9.
- **Building data pipelines or event-driven systems:** chapters 4, 11, 12 and then 10, paired with EIP Messaging Endpoints (see the `enterprise-integration-patterns` skill).
- **Preparing for system-design interviews:** start with the quick-finder above, then read ch. 1 fan-out, ch. 6 partitioning and ch. 5 replication.
