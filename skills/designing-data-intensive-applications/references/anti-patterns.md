# Anti-Patterns

Smell → why it hurts → how to confirm → remedy. Use in REVIEW (name the anti-pattern, cite the evidence, give the remedy) and in DIAGNOSE (an anti-pattern is often the root cause behind a symptom). Severity guidance is in [review-checklist.md](review-checklist.md).

## Architecture and modeling

### Résumé-driven data architecture
- **Smell:** Kafka, CDC, a search cluster, a wide-column store and event sourcing proposed for a CRUD app with modest load.
- **Why it hurts:** each component adds failure modes, ordering and delivery problems, and on-call surface with no user benefit.
- **Confirm:** no measured load parameter, query pattern or invariant that one relational database cannot serve.
- **Remedy:** one relational database; add a derived store only on a measured trigger. [Maintainability Principles](catalog/01-reliability-scalability-maintainability.md#maintainability-principles), [Unbundling the Database](catalog/12-future-of-data-systems.md#unbundling-the-database), [Scaling Up vs Scaling Out](catalog/01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out).

### Premature sharding
- **Smell:** application-level sharding before one primary is near its limits.
- **Why it hurts:** cross-shard joins and transactions, rebalancing, routing and constant-factor overhead; single nodes scale further than expected.
- **Confirm:** primary CPU, IOPS and storage well below limits; no tuning or archiving tried.
- **Remedy:** scale up, add read replicas, archive cold data; shard later by tenant/entity. [Scaling Up vs Scaling Out](catalog/01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out).

### Entity-attribute-value tables
- **Smell:** `(entity_id, attr_name, attr_value text)` to fake schemalessness.
- **Why it hurts:** defeats types, constraints, statistics and the optimizer.
- **Confirm:** queries pivot attributes with self-joins.
- **Remedy:** typed core columns plus a validated JSON column. [Relational Model](catalog/02-data-models-and-query-languages.md#relational-model), [Schema-on-Read vs Schema-on-Write](catalog/02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write).

### Copies without an owner
- **Smell:** customer name embedded in orders, search docs and caches with no update path and no "snapshot" decision.
- **Why it hurts:** update anomalies; copies drift silently.
- **Confirm:** rename a value and count stale copies.
- **Remedy:** decide per copy: point-in-time snapshot by design, or derived via CDC. [Normalization vs Denormalization](catalog/02-data-models-and-query-languages.md#normalization-vs-denormalization).

### Unbounded embedded arrays
- **Smell:** comments, followers or events appended to one document forever.
- **Why it hurts:** every update rewrites a growing document; hits size limits (16 MB in MongoDB).
- **Confirm:** document size distribution has a long tail.
- **Remedy:** separate documents with a reference. [Document Model](catalog/02-data-models-and-query-languages.md#document-model).

### Human-meaningful keys
- **Smell:** email or name as primary or foreign key.
- **Why it hurts:** a change cascades across tables and derived stores.
- **Remedy:** opaque immutable IDs; unique index on the natural key. [Normalization vs Denormalization](catalog/02-data-models-and-query-languages.md#normalization-vs-denormalization).

## Storage and operations

### Indexing everything
- **Smell:** an index per column "for safety".
- **Why it hurts:** every write updates every index; more WAL, memory and vacuum work.
- **Confirm:** `pg_stat_user_indexes` / `sys.schema_unused_indexes` show unused indexes.
- **Remedy:** composite indexes in equality-then-range order, partial and covering indexes for hot queries. [Secondary and Covering Indexes](catalog/03-storage-and-retrieval.md#secondary-and-covering-indexes).

### Random UUIDv4 clustered primary keys
- **Smell:** InnoDB tables keyed by UUIDv4.
- **Why it hurts:** page splits everywhere, ~69% page fill, poor cache locality; every secondary index stores the wide key.
- **Remedy:** time-ordered IDs (UUIDv7, ULID) on single-node B-trees (but not on range-partitioned distributed stores, where they recreate a tail hot spot). [B-Trees](catalog/03-storage-and-retrieval.md#b-trees), [Key-Range Partitioning](catalog/06-partitioning.md#key-range-partitioning).

### Long-lived snapshots
- **Smell:** reports or `idle in transaction` sessions holding transactions open for minutes or hours.
- **Why it hurts:** MVCC garbage cannot be reclaimed: bloat, vacuum lag, "snapshot too old", undo growth.
- **Confirm:** oldest transaction age; table bloat metrics.
- **Remedy:** timeouts (`idle_in_transaction_session_timeout`), reports on replicas or `READ ONLY DEFERRABLE`. [Snapshot Isolation](catalog/07-transactions.md#snapshot-isolation).

### WAL as an unbounded queue
- **Smell:** logical replication slot whose consumer stopped.
- **Why it hurts:** the primary retains WAL until the disk fills and the database stops.
- **Confirm:** slot lag in `pg_replication_slots`.
- **Remedy:** alert on slot lag; `max_slot_wal_keep_size`; drop dead slots. [Write-Ahead Log](catalog/03-storage-and-retrieval.md#write-ahead-log), [Change Data Capture](catalog/11-stream-processing.md#change-data-capture).

### Cache as system of record
- **Smell:** Redis (default persistence, async replica) holding data nobody can rebuild.
- **Why it hurts:** minutes of writes lost on crash; acknowledged writes lost on failover.
- **Remedy:** keep the source of truth in a durable store; treat the cache as derived; or configure and test durability explicitly. [In-Memory Databases](catalog/03-storage-and-retrieval.md#in-memory-databases).

### Assuming compaction is free
- **Smell:** LSM store provisioned for logical write rate only.
- **Why it hurts:** compaction debt causes write stalls minutes after bursts; size-tiered compaction can need 2× free space.
- **Remedy:** provision I/O for 10–30× logical writes; leave disk headroom; time-window compaction for TTL data. [SSTables and LSM-Trees](catalog/03-storage-and-retrieval.md#sstables-and-lsm-trees).

## Encoding and evolution

### Native serialization for stored or untrusted data
- **Smell:** `pickle.loads`, Java `ObjectInputStream`, .NET `BinaryFormatter` on queues, caches, databases or request bodies.
- **Why it hurts:** remote code execution, cross-language lock-in, data unreadable after a class rename.
- **Remedy:** Protobuf, Avro or JSON with a schema; safetensors for model weights. [Language-Specific Serialization](catalog/04-encoding-and-evolution.md#language-specific-serialization).

### Precision-losing JSON numbers
- **Smell:** 64-bit IDs, decimals or money as JSON numbers.
- **Why it hurts:** JavaScript loses integer precision above 2⁵³; floats corrupt money.
- **Remedy:** IDs as strings; money as integer minor units or decimal strings. [Textual Encodings](catalog/04-encoding-and-evolution.md#textual-encodings).

### Breaking schema changes in place
- **Smell:** reused Protobuf tags, new required fields, renamed fields, Avro fields added without defaults, closed JSON schemas across deploy boundaries, unit changes under the same name.
- **Why it hurts:** old data misread; rollbacks impossible; consumers crash or silently misinterpret.
- **Confirm:** `buf breaking` / registry compatibility check fails, or no check exists.
- **Remedy:** add optional fields with defaults, `reserved` retired tags, expand/contract for renames, `*_TRANSITIVE` for replayable logs. [Forward and Backward Compatibility](catalog/04-encoding-and-evolution.md#forward-and-backward-compatibility), [Schema Evolution Rules Cheat Sheet](catalog/04-encoding-and-evolution.md#schema-evolution-rules-cheat-sheet).

### Old code rewriting whole records
- **Smell:** ORM full-entity saves during a rolling deploy that adds a field.
- **Why it hurts:** v1 drops v2's field on rewrite (lost-field problem); republishing consumers drop unknown fields at pipeline scale.
- **Remedy:** partial updates, preserve unknown fields, gate new writes until no v1 writer remains. [Dataflow Through Databases](catalog/04-encoding-and-evolution.md#dataflow-through-databases), [Message-Passing Dataflow](catalog/04-encoding-and-evolution.md#message-passing-dataflow).

### Schema-less bytes on shared topics
- **Smell:** raw Avro without a schema ID, or free-form JSON that any producer can change.
- **Why it hurts:** consumers cannot decode after a producer changes; one producer can break every consumer.
- **Remedy:** schema registry with enforced compatibility. [Avro Writer and Reader Schemas](catalog/04-encoding-and-evolution.md#avro-writer-and-reader-schemas).

## Replication

### Reading your own write from an async replica
- **Smell:** write to the primary, then immediately read through a round-robin replica pool or reader endpoint.
- **Why it hurts:** users see their edit vanish and retry or resubmit.
- **Remedy:** owner reads from the leader, LSN/GTID tokens, `remote_apply` on a dedicated standby, sticky routing. [Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency), [Monotonic Reads](catalog/05-replication.md#monotonic-reads).

### Automatic failover on async replication without fencing
- **Smell:** a script or orchestrator promotes the freshest-looking follower; the old primary is not fenced.
- **Why it hurts:** acknowledged writes discarded; split brain; reused auto-increment IDs that external systems already saw.
- **Remedy:** semi-sync or quorum commit, consensus-backed election (Patroni + etcd), fencing tokens or STONITH, lag check before promotion. [Single-Leader Replication](catalog/05-replication.md#single-leader-replication), [Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens).

### Silent fallback to async
- **Smell:** semi-sync configured, no alert on fallback.
- **Why it hurts:** the durability promise disappears exactly during trouble.
- **Remedy:** alert on fallback; size the sync follower set. [Synchronous vs Asynchronous Replication](catalog/05-replication.md#synchronous-vs-asynchronous-replication).

### Last-write-wins on mutable data
- **Smell:** read-modify-write of balances, stock or carts in a multi-leader or leaderless store with wall-clock timestamps.
- **Why it hurts:** concurrent writes discarded by design; with clock skew the *later* write loses, with no error anywhere.
- **Remedy:** conflict avoidance (home leader per key), CRDTs, version vectors with merge, or CAS via consensus (Cassandra LWT). [Conflict Resolution](catalog/05-replication.md#conflict-resolution), [Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks).

### "Quorum means linearizable"
- **Smell:** `QUORUM`/`QUORUM` used for uniqueness, locks or leader election.
- **Why it hurts:** sloppy quorums, concurrent writes, partially failed writes and timing anomalies all return stale or conflicting results.
- **Remedy:** consensus-backed CAS for decide-now constraints. [Quorum Reads and Writes](catalog/05-replication.md#quorum-reads-and-writes), [Linearizability](catalog/09-consistency-and-consensus.md#linearizability).

### Never running repair
- **Smell:** Cassandra/Riak cluster with no scheduled anti-entropy.
- **Why it hurts:** replication factor decays silently; deleted data resurrects after `gc_grace_seconds`.
- **Remedy:** full repair cycle shorter than tombstone grace; repair after node replacement and long outages. [Read Repair and Anti-Entropy](catalog/05-replication.md#read-repair-and-anti-entropy).

### Multi-leader for HA inside one region
- **Smell:** active-active writes in one datacenter to "avoid failover".
- **Why it hurts:** conflicts, broken autoincrement and triggers, unenforceable constraints, for no latency gain.
- **Remedy:** single leader with semi-sync and good failover tooling. [Multi-Leader Replication](catalog/05-replication.md#multi-leader-replication).

## Partitioning

### hash mod N on the node count
- **Smell:** `shard = hash(key) % len(nodes)` in app code, cache clients or job schedulers; or a language-default hash.
- **Why it hurts:** adding one node moves ~N/(N+1) of keys; language hashes are randomized per process or unstable across versions.
- **Remedy:** fixed partitions with an assignment table, or consistent hashing; a stable named hash (Murmur3, xxHash). [Fixed-Partition Rebalancing](catalog/06-partitioning.md#fixed-partition-rebalancing), [Hash Partitioning](catalog/06-partitioning.md#hash-partitioning).

### Monotonic keys on range partitioning
- **Smell:** timestamp, auto-increment or UUIDv7 as the leading key in HBase, Bigtable, CockroachDB or Spanner.
- **Why it hurts:** all inserts hit the last range.
- **Remedy:** `(entity, ts)` compound keys, hash-bucket prefixes, hash-sharded indexes, bit-reversed sequences. [Key-Range Partitioning](catalog/06-partitioning.md#key-range-partitioning).

### Blanket salting, or trusting auto-split for one hot key
- **Smell:** every key salted "just in case"; or waiting for load-based splitting to fix a celebrity key.
- **Why it hurts:** every read pays k lookups; splitting cannot divide a single key.
- **Remedy:** salt only measured hot keys with a registry; cache plus request coalescing for read-hot keys; dedicated shards for whale tenants. [Hot Spot Mitigation](catalog/06-partitioning.md#hot-spot-mitigation).

### Scatter-gather on the hot path
- **Smell:** high-QPS lookup by email across a cluster partitioned by user ID with local indexes.
- **Why it hurts:** every lookup hits every node; throughput does not scale; tail amplifies with partition count.
- **Remedy:** include the partition key, or a global term-partitioned index (transactional if uniqueness matters). [Document-Partitioned Secondary Indexes](catalog/06-partitioning.md#document-partitioned-secondary-indexes), [Term-Partitioned Secondary Indexes](catalog/06-partitioning.md#term-partitioned-secondary-indexes).

### Read-after-write on an async global index
- **Smell:** insert then query a DynamoDB GSI (or similar) expecting the item.
- **Why it hurts:** the index lags; also cannot enforce uniqueness.
- **Remedy:** read the base table, or use a transactional global index. [Term-Partitioned Secondary Indexes](catalog/06-partitioning.md#term-partitioned-secondary-indexes).

## Transactions

### ORM load-mutate-save
- **Smell:** `entity = repo.find(id); entity.balance -= x; repo.save(entity)` with no version column.
- **Why it hurts:** a lost-update machine under read committed (and under MySQL RR).
- **Remedy:** atomic `UPDATE ... SET x = x - ? WHERE ... AND x >= ?`, optimistic locking (`@Version`), or `FOR UPDATE`. [Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates).

### Check-then-act at read committed or snapshot isolation
- **Smell:** `SELECT count(*) ... ; if 0 then INSERT` for bookings, usernames, quotas; belief that REPEATABLE READ or Oracle SERIALIZABLE prevents it.
- **Why it hurts:** write skew and phantoms commit silently: double bookings, overdrafts, nobody on call.
- **Remedy:** unique or exclusion constraint; real SERIALIZABLE with retries; lock a parent or slot row. [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms), [Materializing Conflicts](catalog/07-transactions.md#materializing-conflicts).

### `FOR UPDATE` on an empty result
- **Smell:** locking the rows a check-for-absence query returns.
- **Why it hurts:** zero rows locked (outside InnoDB gap locks); the race remains.
- **Remedy:** constraint, SERIALIZABLE, or lock a pre-existing row. [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms).

### Serializable without retries, or retrying the wrong unit
- **Smell:** 40001 surfaced to users as HTTP 500; retry wrapper that re-executes only the failed statement; retries without backoff.
- **Why it hurts:** a silent bug becomes an outage, or the stale premise is replayed.
- **Remedy:** retry the whole transaction on retryable codes, bounded, with jittered backoff; atomic ops for hot rows. [Serializable Snapshot Isolation](catalog/07-transactions.md#serializable-snapshot-isolation), [Practical Guidance](catalog/07-transactions.md#practical-guidance).

### Side effects inside a retried transaction
- **Smell:** sending email, charging a card or publishing to Kafka inside the transaction function.
- **Why it hurts:** each retry repeats the side effect; aborts do not undo it.
- **Remedy:** transactional outbox plus an idempotent consumer. [ACID Transactions](catalog/07-transactions.md#acid-transactions), [Change Data Capture](catalog/11-stream-processing.md#change-data-capture).

## Distributed systems

### Locks without fencing
- **Smell:** Redis `SET NX PX` (or Redlock), ZooKeeper or etcd lock guarding writes to storage that never checks a token.
- **Why it hurts:** a paused or partitioned holder resumes after expiry and overwrites the new holder's work.
- **Remedy:** monotonically increasing token checked atomically at the storage; or idempotent writes under a unique constraint. [Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens), [Leases](catalog/08-trouble-with-distributed-systems.md#leases), [Process Pauses](catalog/08-trouble-with-distributed-systems.md#process-pauses).

### Wall clocks for durations or ordering
- **Smell:** `System.currentTimeMillis()`, `SystemTime`, `Date.now()`, `time.time()` for timeouts, lease countdowns or "latest wins" across nodes.
- **Why it hurts:** NTP steps produce negative durations; skew reorders causally related writes.
- **Remedy:** monotonic clocks for durations; logical clocks, version vectors, HLC or consensus sequence numbers for order. [Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks), [Lamport Timestamps](catalog/09-consistency-and-consensus.md#lamport-timestamps).

### Retrying non-idempotent work after a timeout
- **Smell:** retry on timeout for payments, orders or transfers; request IDs generated server-side.
- **Why it hurts:** the first attempt may have succeeded; duplicates.
- **Remedy:** client-generated request ID persisted with the effect under a unique constraint. [Partial Failure](catalog/08-trouble-with-distributed-systems.md#partial-failure), [End-to-End Argument](catalog/12-future-of-data-systems.md#end-to-end-argument).

### Retry storms and missing deadlines
- **Smell:** unbounded retries without backoff or budget; no per-call deadlines.
- **Why it hurts:** a brownout multiplies load into an outage; one slow dependency exhausts every thread pool.
- **Remedy:** deadlines propagated across hops, exponential backoff with jitter, retry budgets, circuit breakers. [Fault Tolerance](catalog/01-reliability-scalability-maintainability.md#fault-tolerance), [Dataflow Through Services](catalog/04-encoding-and-evolution.md#dataflow-through-services).

### Hair-trigger failure detection with auto-rebalancing
- **Smell:** 1 s timeouts plus automatic partition moves.
- **Why it hurts:** an overloaded node is declared dead, its load moves, the next node falls over.
- **Remedy:** timeouts above the measured tail, phi-accrual detectors, operator-approved or throttled rebalancing. [Timeouts and Failure Detection](catalog/08-trouble-with-distributed-systems.md#timeouts-and-failure-detection), [Fixed-Partition Rebalancing](catalog/06-partitioning.md#fixed-partition-rebalancing).

### Distributed transactions across services
- **Smell:** XA/2PC spanning microservices; coordinator log on ephemeral container storage.
- **Why it hurts:** in-doubt participants hold locks indefinitely; heuristic decisions break atomicity.
- **Remedy:** sagas, outbox + CDC, idempotent consumers, log-based constraints; keep 2PC inside one distributed database. [Two-Phase Commit](catalog/09-consistency-and-consensus.md#two-phase-commit), [Constraints via Logs](catalog/12-future-of-data-systems.md#constraints-via-logs).

### Home-made consensus, even-sized or two-site quorums
- **Smell:** custom leader election; 4-node clusters; a Raft group split across two datacenters.
- **Why it hurts:** subtle safety bugs; no extra fault tolerance; losing the larger site loses the majority.
- **Remedy:** etcd/ZooKeeper or a proven Raft library; odd sizes; three sites or a witness. [Fault-Tolerant Consensus](catalog/09-consistency-and-consensus.md#fault-tolerant-consensus), [Coordination Services](catalog/09-consistency-and-consensus.md#coordination-services).

## Derived data and streams

### Dual writes
- **Smell:** application writes the database, then the search index, cache or broker.
- **Why it hurts:** concurrent clients interleave differently in each system; a failed second write diverges forever.
- **Remedy:** CDC from the database log or a transactional outbox. [Change Data Capture](catalog/11-stream-processing.md#change-data-capture), [Derived Data Integration](catalog/12-future-of-data-systems.md#derived-data-integration).

### "Exactly-once" taken as end to end
- **Smell:** Flink/Kafka exactly-once enabled; sink is a plain JDBC insert or an HTTP call.
- **Why it hurts:** replay after recovery re-emits outputs to non-transactional sinks; external side effects repeat.
- **Remedy:** idempotent upserts keyed by event or window, transactional/2PC sinks, `read_committed` consumers, idempotency keys on external calls. [Exactly-Once Stream Processing](catalog/11-stream-processing.md#exactly-once-stream-processing), [End-to-End Argument](catalog/12-future-of-data-systems.md#end-to-end-argument).

### Processing-time windows for business metrics
- **Smell:** billing or KPIs windowed by the processor's clock.
- **Why it hurts:** outages create dips and spikes; replays give different answers.
- **Remedy:** event-time windows, watermarks, allowed lateness, idle-partition handling. [Event Time vs Processing Time](catalog/11-stream-processing.md#event-time-vs-processing-time), [Windowing](catalog/11-stream-processing.md#windowing).

### Joining history against today's table
- **Smell:** reprocessing old events with a stream-table join on the current dimension.
- **Why it hurts:** every historical event gets today's attributes (wrong tax rate, wrong country).
- **Remedy:** temporal (as-of) joins, versioned dimensions. [Stream-Table Joins](catalog/11-stream-processing.md#stream-table-joins).

### Assuming cross-partition order
- **Smell:** consumers expect events for one entity to be ordered while keys are random; partitions added to a keyed topic.
- **Why it hurts:** effects before causes; per-key order silently breaks.
- **Remedy:** key by entity/aggregate; fix partition counts up front. [Log-Based Message Brokers](catalog/11-stream-processing.md#log-based-message-brokers), [Consistent Prefix Reads](catalog/05-replication.md#consistent-prefix-reads).

### Lambda for a greenfield system
- **Smell:** separate batch and speed codebases for the same metric.
- **Why it hurts:** logic drift, hard merges, two systems on call.
- **Remedy:** one pipeline with replay. [Kappa Architecture](catalog/12-future-of-data-systems.md#kappa-architecture), [Lambda Architecture](catalog/12-future-of-data-systems.md#lambda-architecture).

### Batch tasks writing to production OLTP
- **Smell:** mappers or Spark tasks issuing row-by-row writes to the serving database.
- **Why it hurts:** overloads online traffic; partial output visible; retries duplicate.
- **Remedy:** build the output offline and swap atomically; bulk-load. [Immutable Batch Outputs](catalog/10-batch-processing.md#immutable-batch-outputs).

### Averaging percentiles
- **Smell:** fleet p99 computed as the mean of per-host p99s; Prometheus Summaries aggregated across instances.
- **Why it hurts:** the number describes no real distribution; alerts lie.
- **Remedy:** mergeable histograms or threshold-ratio SLIs. [Percentile Latency](catalog/01-reliability-scalability-maintainability.md#percentile-latency), [Measuring What Matters](catalog/01-reliability-scalability-maintainability.md#measuring-what-matters).

### Verifying that jobs ran, not that data is right
- **Smell:** pipeline monitoring checks exit codes only.
- **Why it hurts:** silent corruption propagates to every derived store.
- **Remedy:** end-to-end reconciliation from the source log; row-count and checksum assertions. [Auditability](catalog/12-future-of-data-systems.md#auditability).

### Collecting everything "in case"
- **Smell:** indefinite retention of raw personal data; deletion only in the primary database.
- **Why it hurts:** breach blast radius, regulatory exposure; erasure never reaches caches, indexes, warehouses or training sets.
- **Remedy:** minimization, TTLs, deletes flowing through the log, crypto-shredding for event logs. [Data Ethics](catalog/12-future-of-data-systems.md#data-ethics), [Event Sourcing](catalog/11-stream-processing.md#event-sourcing).
