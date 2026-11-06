# Glossary

Precise definitions as used in this skill and the catalog. Where vendors use a term differently, the entry says so. Commonly confused pairs are disambiguated in [§2](#2-commonly-confused-pairs).

## 1. Terms

| Term | Definition |
|---|---|
| **Abortability** | What ACID atomicity really means: on any fault mid-transaction, all of its writes are discarded so the client can retry safely. |
| **Anti-entropy** | Background comparison of replicas (usually with Merkle trees) to copy missing data. Complements read repair, which fixes only keys that are read. |
| **Append-only log** | Storage that only adds records at the end; older segments are immutable and compacted later. |
| **At-least-once / at-most-once** | Delivery semantics: retried until acknowledged (duplicates possible) vs sent once without retry (loss possible). |
| **Avro writer/reader schema** | The schema the data was encoded with vs the schema the reader expects; decoding resolves one against the other by field name. |
| **Backward compatibility** | New code can read data written by old code. |
| **Barrier (checkpoint)** | Marker injected into a stream so operators snapshot consistent state (Chandy-Lamport style, as in Flink). |
| **Bloom filter** | Bit array plus k hashes answering "definitely absent" or "maybe present"; no false negatives. |
| **Byzantine fault** | A node behaving arbitrarily, including lying or equivocating. Tolerating f needs n ≥ 3f + 1. |
| **Causal consistency** | Operations related by happens-before are seen in that order everywhere; concurrent ones may be seen in any order. Strongest model that stays available under partition. |
| **CDC (change data capture)** | Extracting committed row changes from a database's replication log as an ordered stream. |
| **Commit wait** | Spanner waiting out clock uncertainty (about 2ε) before making a commit visible, to guarantee real-time order. |
| **Compaction** | Background merging that discards overwritten values and expired tombstones (logs, LSM-trees, Kafka compacted topics). |
| **Consensus** | Nodes agree on a value with uniform agreement, integrity, validity and termination; equivalent to total order broadcast and linearizable CAS. |
| **Consistent prefix** | Readers see writes in an order that respects causality: a prefix of history without gaps that put effects before causes. |
| **Coordinated omission** | Load-test error where the generator waits for slow responses, hiding the queueing a real open-loop arrival process would cause. |
| **Covering index** | An index that contains every column a query needs, enabling an index-only scan. |
| **CRDT** | Conflict-free replicated data type: state and merge are commutative, associative and idempotent, so replicas converge in any delivery order. |
| **Data cube** | Materialized grid of aggregates over every combination of a set of dimensions. |
| **Derived data** | Data that can be recomputed from a system of record: caches, indexes, materialized views, search, analytics. |
| **Dirty read / dirty write** | Reading another transaction's uncommitted data / overwriting it. Prevented by read committed. |
| **Dual write** | Application writes the same change to two systems independently; diverges under concurrency and partial failure. |
| **Epoch (term, ballot, view)** | Strictly increasing number identifying a leadership period; the fencing mechanism inside consensus. |
| **Event sourcing** | Storing immutable domain events (intent) as the source of truth and deriving state by replay. |
| **Event time / processing time** | When an event happened vs when the processor saw it. |
| **Exactly-once (effectively-once)** | Each input affects visible state and outputs as if processed once, even though it may be processed more than once internally. |
| **Fan-out** | Number of downstream operations one request triggers (followers to deliver to, shards to query). |
| **Fault / failure** | A component deviating from spec / the system as a whole failing to serve users. Fault tolerance stops the first becoming the second. |
| **Fencing token** | Monotonically increasing number issued with each lock/lease grant; the protected resource rejects requests with a lower token. |
| **First-updater-wins** | Snapshot-isolation lost-update detection: a transaction updating a row changed since its snapshot is aborted. |
| **Forward compatibility** | Old code can read data written by new code (ignores unknown fields, tolerates unknown enum values). |
| **Hinted handoff** | A stand-in node stores writes for an unreachable replica and forwards them when it returns. |
| **HLC (hybrid logical clock)** | Physical timestamp plus a logical counter: close to wall time, respects causality, relies on bounded clock offset. |
| **Hot spot / hot key** | A partition or key receiving disproportionate load; hashing spreads distinct keys but cannot split one key. |
| **Idempotent** | Applying an operation more than once has the same effect as applying it once. |
| **In-doubt transaction** | A 2PC participant that voted yes but has not learned the decision; must hold locks until the coordinator recovers. |
| **Isolation level** | The set of concurrency anomalies a database promises to prevent. Names are not standardized across vendors. |
| **Lamport timestamp** | (counter, nodeID) pair giving a total order consistent with causality; cannot detect concurrency. |
| **Lease** | Time-bounded authority that expires automatically; safe for correctness only with fencing. |
| **Linearizability** | Every operation appears to take effect atomically at one point between invocation and response, as if there were one copy; implies recency. |
| **Load parameters** | The few numbers that drive a system's cost (request mix, read/write ratio, fan-out, skew, working set). |
| **Log compaction (Kafka)** | Retaining at least the latest value per key; a null value is a tombstone. Turns a topic into a table snapshot. |
| **Lost update** | Two concurrent read-modify-write cycles on one object; one write silently overwrites the other. |
| **LSM-tree** | Memtable flushed to immutable sorted SSTables, merged in background compaction. |
| **Materializing conflicts** | Creating lockable rows (slots, claims) so a phantom becomes an ordinary row conflict. |
| **Monotonic reads** | A user never sees an older state after having seen a newer one. |
| **MVCC** | Multi-version concurrency control: several committed versions per row, each transaction reads those visible to its snapshot. |
| **Outbox (transactional)** | Writing outgoing events to a table in the same transaction as the state change; a CDC relay publishes them. |
| **Partial failure** | Some components fail while others work, nondeterministically; a remote call can succeed, fail or have an unknown outcome. |
| **Partition (data) / partition (network)** | A shard of the data / a loss of connectivity between nodes. Context decides; say which. |
| **PACELC** | If Partitioned choose Availability or Consistency, Else choose Latency or Consistency. |
| **Phantom** | A write that changes the result of another transaction's search query, typically by inserting a matching row. |
| **Predicate lock / index-range (next-key) lock** | A lock on a search condition / a cheaper superset of it covering an index range; how 2PL blocks phantoms. |
| **Quorum** | Number of replicas that must acknowledge (w) or respond (r). w + r > n gives overlap, not linearizability. |
| **Read committed** | No dirty reads, no dirty writes. Default in PostgreSQL, Oracle, SQL Server. |
| **Read repair** | Writing the newest value back to stale replicas detected during a read. |
| **Read skew (nonrepeatable read)** | A transaction observes the database at two different points in time. |
| **Read-your-writes** | A user always sees their own committed writes; per-user, says nothing about others. |
| **Replication slot** | PostgreSQL mechanism retaining WAL until a consumer confirms it; fills the disk if the consumer disappears. |
| **Safety / liveness** | "Nothing bad ever happens" (violations are permanent and pinpointable) / "something good eventually happens". |
| **Serializability** | Concurrent transactions produce a result equal to some serial order; no real-time guarantee. |
| **Sibling** | One of several concurrent versions of a value kept for later merge (Riak, Dynamo). |
| **Skew (data)** | Uneven distribution of load or data across keys or partitions. Not to be confused with clock skew or write skew. |
| **Sloppy quorum** | Accepting writes on any reachable nodes outside the key's home replicas; a durability promise, not read overlap. |
| **Snapshot isolation (SI)** | Each transaction reads a consistent snapshot as of its start; prevents read skew, permits write skew. |
| **SSI** | Serializable snapshot isolation: SI plus tracking of read-write dependencies, aborting dangerous structures at commit. |
| **Strict serializability** | Serializable and consistent with real-time commit order (Spanner: external consistency). |
| **System of record** | The authoritative home of a fact; everything else is derived from it. |
| **Tail latency** | High-percentile response times (p99, p99.9); amplified under fan-out. |
| **Tombstone** | A deletion marker; the old value remains until compaction removes both. |
| **Total order broadcast** | Reliable delivery of every message to every node in the same order, fixed at delivery. Equivalent to consensus. |
| **Two-phase commit (2PC)** | Atomic commit protocol: prepare (participants promise), then a single irrevocable commit/abort decision. Blocking on coordinator failure. |
| **Two-phase locking (2PL)** | Serializable concurrency control: shared/exclusive locks held to commit, plus predicate or index-range locks. |
| **Version vector** | Per-replica counters attached to a value; compares versions as dominated or concurrent. |
| **Watermark** | Assertion that no more events with timestamp ≤ W are expected; decides when event-time windows fire. |
| **Write amplification** | Bytes written to storage per byte of logical write (WAL, page rewrites, compaction, replication). |
| **Write skew** | Two transactions read an overlapping set, each writes a different object based on what it read, together violating an invariant. |
| **Zombie** | A paused or partitioned node still acting on authority it has lost. Stopped by fencing. |

## 2. Commonly confused pairs

| Pair | Distinction |
|---|---|
| **Consistency (ACID) vs consistency (CAP) vs eventual consistency** | ACID C = application invariants, the application's job. CAP C = linearizability. Eventual consistency = replicas converge if writes stop. Three unrelated meanings; say which. |
| **Linearizability vs serializability** | Linearizability: single objects, real-time recency. Serializability: multi-object transactions, any serial order. Strict serializability is both. |
| **Two-phase locking vs two-phase commit** | 2PL is concurrency control on one database; 2PC is atomic commit across participants. Similar name, unrelated mechanisms. |
| **Snapshot isolation vs repeatable read** | SI is a precise model; "repeatable read" is a vendor label: SI in PostgreSQL, a hybrid in MySQL, lock-based in SQL Server, serializable in Db2. |
| **Read committed vs read-your-writes** | Isolation guarantee on one database vs replication session guarantee across replicas. Read committed on the leader does not stop stale follower reads. |
| **Quorum vs consensus** | Quorums give overlap between read and write sets. Consensus adds epochs, leader election and log order, which make operations linearizable. |
| **Version vector vs vector clock** | Version vector: versions of one data item across replicas (bounded by replicas). Vector clock: causal history of events across processes (grows with participants). |
| **Version vector vs Lamport timestamp** | Vectors give a partial order and detect concurrency. Lamport timestamps give a total order and cannot. |
| **Wide-column vs columnar** | Wide-column (Cassandra, Bigtable) is a data model stored row-wise per partition. Columnar (Parquet, ClickHouse) is a physical layout for analytic scans. |
| **Consistent hashing vs hash partitioning** | Hash partitioning assigns hash ranges to partitions. Consistent hashing is one rebalancing strategy (ring with tokens). "Consistent" has nothing to do with replica consistency. |
| **Latency vs response time** | Latency: time a request waits to be handled. Response time: everything the client sees, including network and queueing. Measure at the client. |
| **Fault vs failure** | A component deviating vs the whole system failing users. |
| **Durability vs replication** | Durable on one node = fsynced WAL. Replicated durability = acknowledged by k replicas. Neither is absolute (fsync lies, correlated loss). |
| **Event sourcing vs CDC** | Event sourcing records application-level intent and derives state; CDC extracts low-level row changes from a mutable database. Event logs cannot be compacted; CDC topics can. |
| **Event vs command** | A command is a request that may be rejected; an event is an accepted fact, immutable, in the past tense. |
| **Lease vs lock vs fencing token** | A lease is a lock that expires. Neither protects storage from a zombie; a fencing token checked by the storage does. |
| **Timeliness vs integrity** | Timeliness violations (stale reads) heal by waiting. Integrity violations (corruption, loss) are permanent and need repair. |
| **Exactly-once delivery vs exactly-once effect** | Delivery exactly once is impossible in general; frameworks provide effectively-once state and transactional outputs. End-to-end effect needs request IDs. |
| **Event time vs processing time** | When it happened vs when it was processed. Business metrics need event time. |
| **Strict quorum vs sloppy quorum** | Strict counts only home replicas (overlap holds); sloppy counts stand-ins (durability only until handoff). |
| **Safety vs liveness** | Safety must hold in every execution; liveness may depend on a majority being up and the network stabilizing. Never let safety depend on timing. |
| **CP vs AP** | Describes behaviour during a partition for a given operation, not a database's identity. Most systems are tunable per operation, and many are neither under some failures. |
| **Data skew vs clock skew vs write skew** | Uneven key load / disagreement between clocks / a transaction anomaly. |
| **Materialized view vs cache** | A materialized view is maintained from its sources (fully or incrementally); a cache is filled on demand and invalidated or expired. |
| **Schema-on-read vs schemaless** | There is always a schema; schema-on-read means readers enforce it implicitly instead of the database at write time. |
| **Backward vs forward compatibility** | New reads old vs old reads new. Rolling upgrades need both; rollbacks need forward. |

## 3. Abbreviations and system vocabulary

| Term | Meaning |
|---|---|
| **ARIES** | Recovery scheme with analysis, redo ("repeat history") and undo phases over a WAL with LSNs. |
| **BSP** | Bulk synchronous parallel: supersteps separated by barriers (Pregel-style graph processing). |
| **CQRS** | Command query responsibility segregation: the write model (often an event log) is separate from denormalized read models. |
| **CRAQ** | Chain replication with apportioned queries: any chain node serves clean reads; dirty ones ask the tail. |
| **Dotted version vector** | Version vector plus a "dot" identifying each individual write; prevents spurious siblings (Riak 2.0+). |
| **GSI / LSI** | DynamoDB global secondary index (separate, async, eventually consistent) / local secondary index (within a partition key, strongly consistent reads possible). |
| **GTID / LSN / oplog timestamp** | Log positions in MySQL / PostgreSQL / MongoDB; used for follower catch-up and read-your-writes tokens. |
| **ISR** | Kafka in-sync replica set; `acks=all` with `min.insync.replicas` is semi-synchronous over it. |
| **Merkle tree** | Hash tree whose root summarizes a range; comparing trees finds differing ranges in O(log buckets) exchanges. |
| **Memtable** | In-memory sorted buffer of an LSM-tree, flushed to an SSTable when full. |
| **OLTP / OLAP** | Transaction processing (few rows by key, low latency) / analytic processing (aggregates over many rows, few columns). |
| **Phi-accrual detector** | Failure detector emitting a continuous suspicion level from heartbeat inter-arrival statistics. |
| **ReadIndex** | Raft technique for linearizable reads: confirm leadership and wait until applied up to the commit index. |
| **RPO / RTO** | Recovery point objective (how much data may be lost) / recovery time objective (how long recovery may take). |
| **RUM conjecture** | You can optimize two of read, update and memory/space overhead, at the expense of the third. |
| **SCD type 2** | Slowly changing dimension with one row per version (`valid_from`, `valid_to`) so joins can be made as of a time. |
| **SIREAD lock** | PostgreSQL's non-blocking record of what a serializable transaction read, used to detect rw-conflicts. |
| **SLI / SLO / SLA** | Indicator (ratio of good to valid events) / objective (target over a window) / contractual agreement with penalties. |
| **SSTable** | Sorted string table: immutable file of sorted key-value pairs with a sparse index and usually a bloom filter. |
| **Star / snowflake schema** | Fact table with denormalized dimension tables / dimensions further normalized into sub-dimensions. |
| **STONITH** | "Shoot the other node in the head": power off a suspected old leader to prevent split brain. |
| **Supernode** | Graph vertex with an enormous number of edges; a hot key for traversals and BSP supersteps. |
| **TrueTime** | Spanner clock API returning an interval `[earliest, latest]` with bounded uncertainty ε. |
| **vnode / token** | A slice of the hash ring owned by a node; many per node balance load. |
| **WAL** | Write-ahead log: change records made durable before the pages they describe. |
| **Wound-wait** | Deadlock prevention in which an older transaction aborts a younger lock holder (Spanner). |
| **zxid** | ZooKeeper transaction ID (epoch in the high 32 bits, counter in the low 32); usable as a fencing token. |

## 4. Anomaly and error codes

| Code | Meaning | Where it appears |
|---|---|---|
| P0 / G0 | Dirty write | Berenson / Adya |
| P1 / G1a, G1b | Dirty read (aborted or intermediate read) | Berenson / Adya |
| P2, A5A / G-single | Nonrepeatable read, read skew | Berenson / Adya |
| P3 / G2 | Phantom (predicate anti-dependency) | Berenson / Adya |
| P4 | Lost update | Berenson |
| A5B / G2-item | Write skew | Berenson / Adya; Jepsen reports |
| SQLSTATE 40001 | Serialization failure: retry the whole transaction | PostgreSQL, CockroachDB |
| SQLSTATE 40P01 | Deadlock detected: retry | PostgreSQL |
| MySQL 1213 / 1205 | Deadlock / lock wait timeout (1205 rolls back only the statement by default) | MySQL/InnoDB |
| SQL Server 1205 / 3960 | Deadlock victim / snapshot update conflict | SQL Server |
| ORA-08177 / ORA-00060 / ORA-01555 | Cannot serialize / deadlock / snapshot too old | Oracle |
| `TransientTransactionError` | Retryable transaction error label | MongoDB |
| `not_committed` (1020) | Optimistic conflict, retry | FoundationDB |
