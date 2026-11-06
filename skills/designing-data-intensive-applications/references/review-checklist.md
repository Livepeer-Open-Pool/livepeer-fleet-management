# Review Checklist

Checklists for reviewing code, design documents and architectures that store, move or derive data. Each item has a default severity; adjust it to the data's value and the blast radius, and say why when you do. Each finding should name the mechanism (catalog name), point at the evidence, and give the remedy. Anti-pattern write-ups: [anti-patterns.md](anti-patterns.md).

## Severity levels

| Level | Meaning | Examples |
|---|---|---|
| **Critical** | Can silently corrupt or lose data, violate a business invariant, double-charge, or cause split brain. Integrity violations are permanent. | Lost update on balances; write skew on bookings; lock without fencing guarding writes; non-idempotent retries of payments; async auto-failover without fencing; dual writes for a system of record |
| **Major** | Wrong results users can see, availability or latency failures under realistic load, or an evolution trap that blocks rollback. | Read-your-writes violations; hot partition at expected peak; scatter-gather on a hot path; breaking schema change; processing-time billing windows; no retry loop under SERIALIZABLE |
| **Minor** | Inefficiency, operability gaps, or risk that needs unusual conditions. | Unused indexes; percentiles averaged on a dashboard; missing "data as of" timestamp; wall clock used for a log line |

Escalate a minor item when it hides a critical one (for example, missing lag monitoring on a CDC slot that can fill the primary's disk).

## Review procedure

1. **Identify the data and its invariants** before reading code: what is the system of record, what is derived, what must never happen.
2. **Trace every write path** from client to durable storage and to every derived store. Note isolation level, retries, idempotency and ordering at each hop.
3. **Trace every read path** that matters to users: which replica, which guarantee.
4. **Check the fault paths**: timeout, retry, crash between steps, failover, pause, partition.
5. **Run the language and config signals below** over the change.
6. **Rank findings** critical → minor; give each a concrete fix and its cost. Do not pad the report with style nits.

## 1. Code review checklist

### Transactions and concurrency
- [ ] **Critical:** read-modify-write of a counter, balance or stock done in application code without an atomic statement, CAS/version check, `FOR UPDATE` or SERIALIZABLE. ([Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates))
- [ ] **Critical:** check-then-insert or check-then-update across rows (bookings, usernames, quotas, "last admin") at read committed or snapshot isolation without a constraint or lock. ([Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms))
- [ ] **Critical:** `FOR UPDATE` relied on for a query that can return zero rows.
- [ ] **Major:** SERIALIZABLE or SI used without a whole-transaction retry on retryable codes; or retries re-run only the failed statement.
- [ ] **Major:** side effects (HTTP calls, email, publish) inside a transaction or retry loop.
- [ ] **Major:** transactions held open across user think time or remote calls.
- [ ] **Major:** conditional `UPDATE`/CAS whose affected-row count is ignored.
- [ ] **Minor:** inconsistent lock order across code paths (deadlock risk).

### Idempotency and failure handling
- [ ] **Critical:** retrying a non-idempotent operation (payment, transfer, order) after a timeout or error without a request ID persisted with the effect. ([End-to-End Argument](catalog/12-future-of-data-systems.md#end-to-end-argument))
- [ ] **Critical:** a retry loop that can re-execute work that already committed (for example, retrying because a post-commit step failed).
- [ ] **Major:** request ID generated on the server per attempt (retries get new IDs).
- [ ] **Major:** no deadline on remote calls; unbounded retries; no backoff with jitter. ([Partial Failure](catalog/08-trouble-with-distributed-systems.md#partial-failure))
- [ ] **Major:** consumer not idempotent under at-least-once delivery.

### Replication and reads
- [ ] **Major:** a read of data the user just wrote goes to an async replica pool. ([Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency))
- [ ] **Major:** a decision (authorization, balance check, uniqueness) made from a replica, cache or async index read.
- [ ] **Major:** related writes for one entity spread across partitions with no ordering mechanism. ([Consistent Prefix Reads](catalog/05-replication.md#consistent-prefix-reads))
- [ ] **Minor:** round-robin replica selection with no stickiness on user-facing paginated reads.

### Locks, leases and clocks
- [ ] **Critical:** distributed lock or lease guarding writes to storage that does not check a fencing token. ([Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens))
- [ ] **Critical:** last-write-wins by wall-clock timestamp on mutable data across nodes. ([Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks))
- [ ] **Major:** lock renewal or release that does not verify ownership (extends or deletes someone else's lock).
- [ ] **Major:** wall clock used for timeouts, elapsed time or lease expiry.
- [ ] **Minor:** wall-clock timestamps used to order log lines across hosts without acknowledging skew.

### Encoding and evolution
- [ ] **Critical:** native deserialization of untrusted or stored data (pickle, Java serialization, BinaryFormatter). ([Language-Specific Serialization](catalog/04-encoding-and-evolution.md#language-specific-serialization))
- [ ] **Major:** 64-bit IDs or money as JSON numbers / JS `number`. ([Textual Encodings](catalog/04-encoding-and-evolution.md#textual-encodings))
- [ ] **Major:** whole-record overwrite by code that may not know newer fields; strict decoders that reject unknown fields across deploy boundaries. ([Dataflow Through Databases](catalog/04-encoding-and-evolution.md#dataflow-through-databases))
- [ ] **Major:** schema change that removes/renames/retypes in place, reuses a tag, or adds a required field / Avro field without default. ([Schema Evolution Rules Cheat Sheet](catalog/04-encoding-and-evolution.md#schema-evolution-rules-cheat-sheet))
- [ ] **Minor:** enum `switch` without an "unknown" branch.

### Derived data and streams
- [ ] **Critical:** dual writes to a database and a cache, index or broker for the same change. ([Change Data Capture](catalog/11-stream-processing.md#change-data-capture))
- [ ] **Critical:** stream sink that appends (non-idempotent, non-transactional) while the job claims exactly-once billing or counts. ([Exactly-Once Stream Processing](catalog/11-stream-processing.md#exactly-once-stream-processing))
- [ ] **Major:** processing-time windows for business metrics; no watermark idleness handling. ([Event Time vs Processing Time](catalog/11-stream-processing.md#event-time-vs-processing-time))
- [ ] **Major:** nondeterministic logic (now(), random, unordered iteration) in replayed or recomputed operators.
- [ ] **Major:** stream-table join against the current table during historical reprocessing. ([Stream-Table Joins](catalog/11-stream-processing.md#stream-table-joins))
- [ ] **Major:** batch tasks writing row by row into a production database. ([Immutable Batch Outputs](catalog/10-batch-processing.md#immutable-batch-outputs))

### Partitioning and keys
- [ ] **Major:** shard chosen by `hash(key) % nodeCount` or by a language-default hash. ([Hash Partitioning](catalog/06-partitioning.md#hash-partitioning))
- [ ] **Major:** monotonically increasing leading key on a range-partitioned store. ([Key-Range Partitioning](catalog/06-partitioning.md#key-range-partitioning))
- [ ] **Major:** query without the partition key on a hot path (scatter-gather). ([Document-Partitioned Secondary Indexes](catalog/06-partitioning.md#document-partitioned-secondary-indexes))
- [ ] **Minor:** unbounded partition growth (no time bucket).

## 2. Design document checklist

- [ ] Systems of record named; every other store declared derived with its feed mechanism. (Critical if two writable sources of truth exist.)
- [ ] Load parameters with numbers, at peak, including fan-out and skew. (Major if absent for a scaling design.)
- [ ] Each invariant mapped to a concrete enforcement mechanism and isolation level. (Critical if an invariant has none.)
- [ ] Replication mode, RPO/RTO, failover decider and fencing stated. (Critical if automatic failover on async replication without fencing.)
- [ ] Read guarantees stated per read path (stale OK, RYW, monotonic, linearizable).
- [ ] Partition key justified against queries and transactions; hot-key plan; rebalancing strategy. (Major if missing when sharding.)
- [ ] Idempotency strategy for every mutating API and consumer.
- [ ] Encoding formats, compatibility modes and the expand/contract plan for known changes.
- [ ] Timeouts, retry budgets, and the "unknown outcome" path.
- [ ] Derived data: ordering, bootstrap snapshot, replay/retention, deletes, staleness bound, reconciliation.
- [ ] SLOs as good/valid ratios with error budgets; monitoring of lag (replication, slot, consumer), compaction, aborts.
- [ ] Scale gate: why the simpler single-node design is insufficient, with numbers. (Major if distribution is unjustified.)
- [ ] Rejected alternatives and revisit triggers.
- [ ] Personal data: minimization, retention, deletion propagation to all derived stores.

## 3. Architecture review checklist

- [ ] **Topology per data class**: no multi-leader or leaderless store holds data with global invariants. (Critical)
- [ ] **Consensus where one winner is needed** (leader election, locks, uniqueness at scale); no home-made election; odd-sized groups across three sites. (Critical/major)
- [ ] **No cross-service distributed transactions** (XA across microservices); log-based or saga coordination instead. (Major)
- [ ] **Single log order per entity** for every derived pipeline; keys chosen so related events share a partition. (Major)
- [ ] **Coordination service used for metadata only**, not as a database or queue. (Major)
- [ ] **Correlated failure domains** identified (same rack, AZ, deploy, config push); redundancy math uses them. (Major)
- [ ] **Blast radius**: cells, bulkheads, retry budgets, load shedding. (Major)
- [ ] **Vendor guarantees verified** against docs and Jepsen reports for the version and configuration in use. (Major)
- [ ] **Lambda-style dual codebases** avoided for new systems unless reconciliation is the requirement. (Minor/major)
- [ ] **Auditability**: end-to-end reconciliation of derived data and backups restored on a schedule. (Major)

## 4. Detection signals

Grep patterns are starting points. A hit is evidence to inspect, not a finding by itself.

### TypeScript / JavaScript
| Look for | Possible issue |
|---|---|
| `SELECT ... ` followed by `UPDATE ... SET col = $1` computed in JS | Lost update (read-modify-write) |
| `repo.save(entity)`, `prisma.*.update({ data: { balance: x } })` after a read, no `@Version`/`version` | Lost update via ORM |
| `for (...) { try { ... } catch { await sleep(...) } }` around payments/orders | Non-idempotent retry |
| `crypto.randomUUID()` or `uuid()` inside the retried function or the server handler | Request ID per attempt, not per operation |
| `es.index(` / `redis.set(` / `producer.send(` right after `COMMIT` | Dual write |
| `JSON.parse` of payloads with 64-bit IDs; `Number(id)`; `id: number` for snowflake IDs | Precision loss above 2⁵³ |
| `Date.now()` / `new Date()` used to order or resolve conflicts | Clock-based ordering |
| `Promise.all(shards.map(...))` without a timeout | Tail amplification, no deadline |
| `readPool` / replica client used right after a write | Read-your-writes violation |
| `hash(key) % nodes.length` | Mod-N rebalancing |

### Rust
| Look for | Possible issue |
|---|---|
| `SystemTime::now()` used for elapsed time, timeouts or lease checks | Wall clock for durations (use `Instant`) |
| `DefaultHasher`, `RandomState`, `#[derive(Hash)]` + `% n` for shard selection | Unstable or randomized partitioning hash |
| `SET ... NX PX` lock, then writes with no token passed to storage | Lock without fencing |
| `PEXPIRE`/`DEL` on a lock key without checking the stored value | Releasing or extending another holder's lock |
| `sqlx::query("SELECT ...")` then `UPDATE ... SET x = $1` with computed value | Lost update |
| `#[serde(deny_unknown_fields)]` on types crossing service or version boundaries | Breaks forward compatibility |
| `loop { match op().await { Err(_) => continue, ... } }` without backoff/limit | Retry storm |
| `bincode`/native formats for persisted data shared across versions | Evolution trap |

### Java / Kotlin
| Look for | Possible issue |
|---|---|
| `ObjectInputStream.readObject`, `Serializable` on messages or cache values | Deserialization RCE, evolution trap |
| `key.hashCode() % n` | Unstable/weak partition hash, mod-N |
| `System.currentTimeMillis()` for durations or lease expiry | Wall clock (use `System.nanoTime()`) |
| `@Transactional` with default isolation around check-then-act | Write skew at read committed / MySQL RR |
| JPA `save()` after `find()` without `@Version` | Lost update |
| `@Retryable` on non-idempotent service methods | Duplicate effects |
| Long GC pauses near lease or session timeouts | Zombie holder risk |

### Python
| Look for | Possible issue |
|---|---|
| `pickle.loads`, `torch.load(..., weights_only=False)` on external data | Code execution |
| `hash(key) % n` | Per-process randomized hash (`PYTHONHASHSEED`) |
| `time.time()` for timeouts or elapsed time | Wall clock (use `time.monotonic()`) |
| SQLAlchemy `session.merge(obj)` / Django `obj.save()` after read without `select_for_update()` or `F()` expressions | Lost update |
| `random`, `datetime.now()` inside Spark UDFs or Beam/Flink operators | Nondeterminism on recomputation |
| `requests.post(...)` inside a `with transaction.atomic():` block | Side effect inside transaction |

### Go
| Look for | Possible issue |
|---|---|
| `for k, v := range m` feeding output order in replayed processing | Nondeterministic iteration order |
| `time.Now().Unix()` compared across nodes for "latest wins" | Clock-based ordering (`time.Since` on one process is fine) |
| `encoding/gob` for persisted or cross-service data | Go-only format, evolution risk |
| `context.Background()` on outbound calls | No deadline propagation |
| `crc32.ChecksumIEEE(key) % uint32(len(nodes))` | Mod-N rebalancing |

### SQL
| Look for | Possible issue |
|---|---|
| `SELECT count(*) ... ;` then `INSERT` in the same transaction for bookings/claims | Phantom write skew |
| `SELECT ... FOR UPDATE` where the predicate may match nothing | Locks nothing |
| `UPDATE t SET v = :computed WHERE id = :id` (no `v = v ± ?`, no version predicate) | Lost update |
| `ALTER TABLE ... ADD COLUMN ... NOT NULL` without default on a large table; no `lock_timeout` | Blocking DDL |
| Missing `UNIQUE` on idempotency keys or natural keys | Duplicates possible |

### Configuration
| System | Setting to check | Risk |
|---|---|---|
| PostgreSQL | `default_transaction_isolation`; `synchronous_standby_names`, `synchronous_commit`; `max_slot_wal_keep_size`; `idle_in_transaction_session_timeout` | Weak isolation where invariants need more; async-only durability; WAL filling disk; bloat |
| MySQL | `transaction_isolation` (RR has no lost-update detection); `rpl_semi_sync_*` wait point and timeout; `innodb_rollback_on_timeout`; `binlog_format` | Lost updates; silent fallback to async; partial rollbacks; statement replication drift |
| Kafka | `acks`, `min.insync.replicas`, `enable.idempotence`, `isolation.level`, partition count on keyed topics, retention vs max consumer lag | Lost acknowledged writes; duplicates; aborted reads; ordering breaks; data aging out |
| Cassandra | Read/write consistency levels; client vs server timestamps; `gc_grace_seconds` vs repair schedule; `ANY` | Stale reads; LWW skew loss; zombie data; hint-only writes |
| MongoDB | `writeConcern` (`w:1`), `readConcern`, read preference to secondaries, causal sessions | Rollback of acknowledged writes; stale reads |
| Redis | `appendonly`/`appendfsync`, replica failover via Sentinel, lock usage for correctness | Lost writes; overlapping lock holders |
| Elasticsearch | Dynamic mapping; refresh interval assumptions; index alias swaps | Field type fixed by first doc; read-after-write gaps |
| Spark | `spark.sql.autoBroadcastJoinThreshold`, AQE skew settings, stale table statistics | OOM broadcasts; stragglers |
| Flink | Watermark strategy and idleness; checkpoint mode; sink type (2PC/upsert vs append) | Windows never fire; duplicates in external sinks |
| Kubernetes | Tight CPU limits on latency-sensitive data nodes; ephemeral storage for coordinator logs | Throttling pauses; lost XA/coordinator state |

## 5. Finding format

```
[SEVERITY] <short title>
Where: <file:line / doc section / component>
Mechanism: <catalog name>, e.g. Write Skew and Phantoms
Evidence: <the code/config/interleaving that shows it>
Impact: <what goes wrong, under what concurrency or fault>
Fix: <preferred remedy> (fallback: <alternative>)
Cost of fix: <latency, aborts, schema change, operational load>
```

End the review with: the top three risks in order, what was not reviewed, and any version-specific claims that need verification against vendor documentation.
