# Tradeoffs

"It depends" is not an answer. Each matrix below names the deciding criteria and resolves to a choice. Use in DECIDE mode; cite the row that settled the question.

## 0. Resolving "it depends"

1. Name the **invariant or SLO** the decision protects (uniqueness, RPO, p99, freshness).
2. Name the **load parameter** that drives cost (fan-out, write rate, skew, working set).
3. Pick the **weakest guarantee** that protects the invariant; every stronger one costs latency, availability or throughput.
4. Prefer the option with the **smaller blast radius and the easier rollback** when the numbers are close.
5. State the **revisit trigger**: the measured value at which the other option wins.

## 1. Data model

| Criterion | Relational | Document | Graph | Wide-column |
|---|---|---|---|---|
| Many-to-one / many-to-many references | ✔ native joins | weak | ✔ | ✗ (denormalize) |
| Whole-aggregate reads | joins | ✔ locality | — | ✔ per partition |
| Variable-depth traversal | recursive CTE | ✗ | ✔ | ✗ |
| Unknown future queries | ✔ | weak | weak | ✗ query-first |
| Massive write volume, fixed access patterns | scale-up/shard | ok | ✗ | ✔ |
| Cross-entity invariants | ✔ constraints + transactions | limited | limited | ✗ |

- **Choose relational** when it is the system of record and future queries are unknown; add JSON columns for flexible parts.
- **Choose document** when aggregates are read and written as units and cross-aggregate joins are rare.
- **Choose graph** when the questions are about paths, not records.
- **Choose wide-column** when access patterns are fixed and write volume is massive.
- Source: [Choosing a Data Model](catalog/02-data-models-and-query-languages.md#choosing-a-data-model).

## 2. Normalize or denormalize

| | Normalized | Denormalized |
|---|---|---|
| Write cost of a change | 1 row | N copies |
| Read cost | joins | single lookup |
| Consistency | automatic | engineered (CDC, triggers, same transaction) |
| Fit | system of record | read models, search, caches, analytics |

- **Normalize** anything users edit and expect to change everywhere at once.
- **Denormalize** into derived stores fed by CDC, or **snapshot** deliberately (invoice prices, addresses at purchase time).
- Decide the update path *before* creating the copy. [Normalization vs Denormalization](catalog/02-data-models-and-query-languages.md#normalization-vs-denormalization).

## 3. Schema enforcement

| | Schema-on-write | Schema-on-read |
|---|---|---|
| Failure mode | rejected writes | silent bad data found late |
| Change cost | migration | compatibility code in every reader |
| Best for | money, inventory, anything harmful if wrong | third-party payloads, heterogeneous attributes |

Default to hybrid: typed core columns plus a validated JSON column; registry-enforced schemas on streams with tolerant readers. [Schema-on-Read vs Schema-on-Write](catalog/02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write).

## 4. Storage engine

| Criterion | B-tree | LSM | Columnar | In-memory |
|---|---|---|---|---|
| Point-read p99 predictability | ✔ best | compaction spikes | ✗ | ✔ µs |
| Sustained small-write throughput | moderate | ✔ best | batch only | ✔ (RAM-bound) |
| Write amplification | page/row + WAL (up to ~160× for tiny rows) | 10–30× leveled | batch merges | log + snapshot |
| Space efficiency | 50–100% page fill | ~1.1× leveled | 5–20× compression | RAM cost 20–50× SSD |
| Range locking for serializable checks | native | above engine | — | serial execution |
| Tuning surface | few knobs | many | sort/cluster keys | persistence settings |

LSM compaction: **leveled** for read- or update-heavy data on tight disk; **size-tiered** for write-heavy, read-light data with spare disk; **time-window** for append-only TTL time series. [LSM vs B-Tree Decision Guide](catalog/03-storage-and-retrieval.md#lsm-vs-b-tree-decision-guide), [SSTables and LSM-Trees](catalog/03-storage-and-retrieval.md#sstables-and-lsm-trees).

## 5. Precompute or compute on read

| Point on spectrum | Write cost | Read latency | Freshness |
|---|---|---|---|
| Compute on read | lowest | highest | current |
| Index | moderate | bounded | current |
| Cache | invalidation logic | lowest on hit | may be stale |
| Materialized view / cube | write amplification | lowest | seconds or batch behind |
| Client replica | push fan-out | zero network | sync-dependent |

- **Precompute** when reads vastly outnumber writes, the query is known, and fan-out per write is bounded.
- **Compute on read** for rare or ad hoc queries and for extreme fan-out (celebrities, broadcast channels).
- **Hybrid** when fan-out is skewed. [Write Path and Read Path](catalog/12-future-of-data-systems.md#write-path-and-read-path), [Fan-Out on Write vs Read](catalog/01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read).

## 6. Encoding format

| Need | JSON/text | Protobuf/Thrift | Avro | Native serialization |
|---|---|---|---|---|
| Unknown third-party clients | ✔ | offer JSON mapping | ✗ | ✗ |
| Compact, fast, typed internal RPC | | ✔ | | ✗ |
| Schemas generated from tables (CDC), bulk files | | tags burdensome | ✔ | ✗ |
| Decode without the writer's schema | ✔ | ✔ (skip unknown tags) | ✗ | ✗ |
| Rename a field | unsafe | free on binary wire, breaks JSON mapping | reader aliases | breaks |
| Untrusted input | ✔ | ✔ | ✔ | **never** |

Registry compatibility mode: **BACKWARD** (consumers upgrade first) for event streams; **FULL** for shared databases; **`*_TRANSITIVE`** for anything replayed from the beginning. [Forward and Backward Compatibility](catalog/04-encoding-and-evolution.md#forward-and-backward-compatibility).

## 7. Replication topology

| Criterion | Single leader | Multi-leader | Leaderless | Consensus per shard |
|---|---|---|---|---|
| Global invariants | ✔ | ✗ | ✗ (without LWT) | ✔ |
| Local-latency writes in many regions | ✗ | ✔ | ✔ | per-shard leader placement |
| Survives region outage for writes | after failover | ✔ | ✔ | majority side only |
| Conflict handling | none needed | required | required (LWW or siblings) | none needed |
| Operational risk | failover | conflicts | repair, tuning | quorum latency, membership changes |

- **Single leader** unless a measured requirement says otherwise. "Multi-master" requests are usually "local reads plus fast failover".
- **Multi-leader** only for per-record data that can have a home region, or for offline devices with CRDTs.
- **Leaderless** for write-once, high-volume, staleness-tolerant data with repair discipline.
- **Consensus per shard** for multi-region writers with invariants, paying cross-region commit latency.
- [Replication Topology Decision Guide](catalog/05-replication.md#replication-topology-decision-guide).

### Synchronous or asynchronous

| Mode | Choose when | Avoid when |
|---|---|---|
| Async | read replicas, analytics, cross-region DR where RPO = lag is acceptable | automatic failover without lag checks |
| Semi-sync / `ANY 1 (...)` | in-region HA for systems of record | latency-critical cross-region paths |
| Majority quorum (Raft/Paxos) | need no loss *and* automatic safe failover | write latency budget smaller than a quorum RTT |
| All followers sync | almost never | any time one sick node must not stop writes |

### Replication log format

Physical WAL for same-version HA standbys; logical (row) for CDC, partial replication and major-version upgrades; statement-based only for deterministic engines. [Replication Log Formats](catalog/05-replication.md#replication-log-formats).

### Conflict resolution

| Strategy | Data loss | Effort | Choose when |
|---|---|---|---|
| Avoidance (home leader) | none normally | routing | records have a natural owner |
| LWW | yes; arbitrary under skew | none | write-once keys, caches |
| Siblings + app merge | none | high | carts, sets with tombstones |
| CRDT | none (semantic) | pick types | counters, sets, collaborative text |
| OT | none | library + server | central-server collaborative editing |

CRDTs converge but do not preserve invariants such as "stock ≥ 0". [Conflict Resolution](catalog/05-replication.md#conflict-resolution).

## 8. Partitioning

| Criterion | Key-range | Hash |
|---|---|---|
| Range scans | ✔ contiguous | scatter to all |
| Sequential-key writes | ✗ hot tail | ✔ spread |
| Single hot key | ✗ | ✗ (neither fixes it) |
| Boundary management | splits/merges | fixed or ring |

| Secondary index | Local (document-partitioned) | Global async | Global transactional |
|---|---|---|---|
| Read | scatter-gather | targeted | targeted |
| Write | local, cheap | async fan-out | distributed transaction |
| Consistency | same as data | eventual | strong; uniqueness possible |
| Choose when | queries carry the partition key; full-text search | high-QPS lookups tolerating lag | uniqueness or read-after-write on the index |

| Rebalancing | Choose when |
|---|---|
| Fixed partitions (P ≫ N) | hash partitioning with predictable growth |
| Dynamic split/merge | key-range data or unknown size |
| Per-node (vnodes/tokens) | leaderless rings growing node by node |
| hash mod N | never for stateful data |

| Request routing | Hops | Choose when |
|---|---|---|
| Any node forwards | +1 | gossip clusters, simple clients |
| Routing tier | +1 | many client languages; central control (mongos, vtgate) |
| Partition-aware client | 0 | latency-critical, smart drivers available |

[Request Routing](catalog/06-partitioning.md#request-routing), [Fixed-Partition Rebalancing](catalog/06-partitioning.md#fixed-partition-rebalancing), [Dynamic Partitioning](catalog/06-partitioning.md#dynamic-partitioning).

## 9. Isolation and concurrency control

| Level | Leaves possible | Cost | Choose when |
|---|---|---|---|
| Read committed | read skew, lost update, write skew, phantoms | cheapest | every write is a single atomic statement or protected by a constraint |
| Snapshot isolation | write skew, phantom-driven write skew | MVCC garbage, long-snapshot bloat | consistent multi-statement reads, backups, reports |
| Serializable | nothing (if implemented correctly) | aborts or blocking; retry loop | read → decide → write business logic |

| Serializability mechanism | Wins when | Loses when |
|---|---|---|
| Actual serial execution | short stored procedures, in-memory, partitionable | interactive transactions, cross-partition work |
| Two-phase locking | high contention where aborts waste more than waits | long readers mixed with writers; deadlock-prone access order |
| SSI | low-to-moderate contention, interactive transactions | hot rows, long read-write transactions |

Lost-update remedies in order of preference: atomic statement → CAS/version column → `FOR UPDATE` → SI auto-detection (not MySQL RR) → CRDT/merge in replicated stores. [Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates).

## 10. Consistency model

| Model | Available under partition | Latency | Prevents | Choose for |
|---|---|---|---|---|
| Eventual | yes | local | nothing but divergence | counters, analytics, caches |
| Session (RYW, monotonic) | sticky | local | "my edit vanished", flicker | user-facing reads of own data |
| Causal | sticky | local + buffering | effect before cause | feeds, comments, ACL-then-post |
| Linearizable | no (minority side) | quorum/leader RTT | stale and conflicting decisions | locks, leader election, uniqueness, balances |

**Per data type, not per database.** State partition behaviour per data item: "balances reject writes on the minority side (CP); catalog reads stay local (AP)". Use PACELC for the everyday latency trade. [The CAP Theorem](catalog/09-consistency-and-consensus.md#the-cap-theorem), [Causal Consistency](catalog/09-consistency-and-consensus.md#causal-consistency).

## 11. Atomicity across systems

| Approach | Latency | Failure behaviour | Choose when |
|---|---|---|---|
| Internal 2PC in a distributed database | +1–2 quorum RTTs | coordinator replicated; no blocking | cross-shard transactions inside Spanner, CockroachDB, TiDB |
| Heterogeneous XA | +2 RTTs + fsyncs | blocks on coordinator loss; heuristics break atomicity | legacy estates already on XA with durable coordinator logs |
| Log-based (outbox/CDC, constraints via logs) | asynchronous | lagging consumer delays only its keys | microservices, derived stores, uniqueness at scale |
| Sagas with compensation | asynchronous | visible intermediate states | long-running business workflows |

[Two-Phase Commit](catalog/09-consistency-and-consensus.md#two-phase-commit), [Constraints via Logs](catalog/12-future-of-data-systems.md#constraints-via-logs), [Derived Data Integration](catalog/12-future-of-data-systems.md#derived-data-integration).

## 12. Mutual exclusion

| Mechanism | Safe against pauses and partitions? | Use for |
|---|---|---|
| Lease alone (Redis TTL, unfenced etcd/ZK lock) | no | efficiency: avoid duplicate work when duplicates are harmless |
| Lease + fencing token checked by storage | yes (non-Byzantine clients) | correctness-critical exclusive writes |
| Idempotent writes under a unique constraint | yes | jobs whose effects can be keyed (`(customer, period)`) |
| Consensus-backed CAS | yes | decide-now constraints in the coordination store itself |

[Leases](catalog/08-trouble-with-distributed-systems.md#leases), [Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens).

## 13. Clocks and ordering

| Need | Use | Not |
|---|---|---|
| Elapsed time, timeouts, lease countdowns | monotonic clock | wall clock |
| Detect concurrent writes | version vectors | Lamport or wall timestamps |
| Deterministic total order consistent with causality | Lamport timestamps / HLC | wall clock LWW |
| Decide a winner at request time | total order broadcast / consensus | Lamport timestamps |
| Real-time order across transactions | TrueTime commit wait or a single linearizable sequencer | NTP timestamps |

[Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks), [Lamport Timestamps](catalog/09-consistency-and-consensus.md#lamport-timestamps), [Version Vectors](catalog/05-replication.md#version-vectors).

## 14. Batch

| Join | Shuffle | Memory | Choose when |
|---|---|---|---|
| Broadcast hash | none | small side per worker | one side reliably small |
| Partitioned hash / map-side merge | none | one bucket | both sides co-bucketed (same key, count, hash) |
| Sort-merge (reduce-side) | both sides | constant | general fallback |

MapReduce vs dataflow engines: dataflow (Spark, Flink, Tez) by default; MapReduce semantics only to reason about shuffles or maintain legacy jobs. Single-node engines (DuckDB, Polars) beat clusters below a few hundred GB. [Dataflow Engines](catalog/10-batch-processing.md#dataflow-engines).

## 15. Streams

| Transport | Choose when |
|---|---|
| Log-based broker | ordering per key, replay, many independent consumers, CDC |
| AMQP/JMS-style queue | slow, independent tasks needing per-message load balancing |

| Change source | Choose when |
|---|---|
| CDC from the database log | existing mutable database; derived stores must match it |
| Transactional outbox via CDC | publish domain events without exposing internal tables |
| Event sourcing | history of intent is valuable; several read models; audit |

| Exactly-once mechanism | Covers external effects? | Choose when |
|---|---|---|
| Idempotent writes keyed by event/window | yes, if sink supports upsert/conditional write | simplest and fastest whenever possible |
| Kafka transactions | Kafka outputs + offsets only | Kafka-to-Kafka pipelines |
| Checkpoints + 2PC sinks | with transactional sinks | Flink into transactional stores |
| Microbatching | with transactional/idempotent sinks | Spark-centric teams tolerating seconds of latency |

| Time | Choose when |
|---|---|
| Event time + watermarks | business metrics, billing, replay must match live |
| Processing time | metrics about the pipeline itself |

| Window | Choose when |
|---|---|
| Tumbling | billing, per-period metrics |
| Hopping | smoothed dashboards and alerts |
| Sliding | "within N minutes" conditions |
| Session | user behaviour; cap maximum duration |

| Architecture | Choose when |
|---|---|
| Kappa | new systems with an exactly-once engine and retained logs |
| Lambda | maintaining legacy, or approximate real-time plus authoritative batch reconciliation is the actual requirement |
| Batch only | hours of staleness are acceptable |

## 16. Coordinate or apologize

| | Synchronous coordination | Coordination-avoiding + compensation |
|---|---|---|
| Latency | cross-node round trips | local |
| Partition behaviour | minority side unavailable | full availability |
| Constraint violations | prevented | possible, repaired by apology |
| Choose when | an apology is illegal or unacceptable (controlled drugs, regulatory limits, legal identifiers) | overselling, overbooking or overdraft fees are acceptable business outcomes |

Integrity (no corruption, no loss) is never traded away; timeliness (freshness) often is. [Timeliness vs Integrity](catalog/12-future-of-data-systems.md#timeliness-vs-integrity).

## 17. Scale strategy

| | Scale up | Scale out (shared-nothing) | Disaggregated compute/storage |
|---|---|---|---|
| Programming model | simplest | partition-aware | mostly single-node semantics |
| Ceiling | hardware max | effectively none | write compute usually one node |
| Cross-entity transactions | cheap | 2PC/consensus | cheap within one writer |
| Choose when | data and load fit one large machine | a measured limit is near | elastic or bursty analytics; scale-to-zero OLTP |

[Scaling Up vs Scaling Out](catalog/01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out).
