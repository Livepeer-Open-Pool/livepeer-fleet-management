# Design Workflow

A step-by-step procedure for applying data-intensive design to a new system or feature. Work the steps in order, but stop descending once the answer is "the default is enough": most features need steps 1–5 and 7, and only some need partitioning, consensus or stream processing.

Use [pattern-selector.md](pattern-selector.md) to find mechanisms, [tradeoffs.md](tradeoffs.md) to settle choices, [database-selection.md](database-selection.md) to map choices to products, and [capacity-and-latency-math.md](capacity-and-latency-math.md) to size them.

## Step 0. Scale gate

Before designing anything distributed, answer:

- Does the data fit on one machine with headroom (storage, RAM for the working set, IOPS)?
- Do peak writes fit one primary?
- Are all writers in one region, or can they tolerate a round trip to one?

If all three are yes, the baseline is one relational database with semi-synchronous replication in one region, an async disaster-recovery replica, and backups you have restored from. Every additional component must be justified by a measured load parameter, a latency SLO or an invariant the baseline cannot meet. Write that justification down. See [Scaling Up vs Scaling Out](catalog/01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out) and [Maintainability Principles](catalog/01-reliability-scalability-maintainability.md#maintainability-principles).

## Step 1. Frame the problem

| Capture | Questions | Mechanism |
|---|---|---|
| Systems of record | Where does each fact live authoritatively? What is derived? | [Derived Data Integration](catalog/12-future-of-data-systems.md#derived-data-integration) |
| Load parameters | Peak reads/s and writes/s per operation, fan-out, payload size, working set, key skew, growth | [Load Parameters](catalog/01-reliability-scalability-maintainability.md#load-parameters) |
| Latency SLOs | Which operations, which percentile, measured where | [Percentile Latency](catalog/01-reliability-scalability-maintainability.md#percentile-latency), [Measuring What Matters](catalog/01-reliability-scalability-maintainability.md#measuring-what-matters) |
| Invariants | What must never happen (double booking, overdraft, duplicate charge, effect before cause)? | [Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms) |
| Durability | RPO and RTO per data class | [Synchronous vs Asynchronous Replication](catalog/05-replication.md#synchronous-vs-asynchronous-replication) |
| Read freshness | Which reads may be stale, which must show the user's own writes, which must never go backward | [Read-Your-Writes Consistency](catalog/05-replication.md#read-your-writes-consistency) |
| People data | Retention, deletion, consent, inference risk | [Data Ethics](catalog/12-future-of-data-systems.md#data-ethics) |

Output: a one-page brief with numbers. Mark assumptions explicitly.

## Step 2. Data model

1. Classify each entity's relationships: tree (one-to-many, owned), reference (many-to-one), network (many-to-many, variable depth).
2. Choose the model per system of record ([Choosing a Data Model](catalog/02-data-models-and-query-languages.md#choosing-a-data-model)); default to relational with JSON columns for flexible parts.
3. Decide schema enforcement per field group ([Schema-on-Read vs Schema-on-Write](catalog/02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write)).
4. For every duplicated fact, decide: normalize, derive via CDC, or snapshot by design ([Normalization vs Denormalization](catalog/02-data-models-and-query-languages.md#normalization-vs-denormalization)).
5. Use opaque immutable IDs; put the tenant or owning entity in every key you might partition by later.

## Step 3. Storage engine and indexes

1. Classify each workload as OLTP, analytic, search, cache, or log ([LSM vs B-Tree Decision Guide](catalog/03-storage-and-retrieval.md#lsm-vs-b-tree-decision-guide)).
2. Design indexes from the actual queries: equality columns first, then range/sort columns; covering indexes only for hot queries; partial indexes for skewed predicates ([Secondary and Covering Indexes](catalog/03-storage-and-retrieval.md#secondary-and-covering-indexes)).
3. Choose primary keys with locality in mind (time-ordered IDs for single-node B-trees; not for range-partitioned distributed stores).
4. Put analytics on a columnar copy, not on the OLTP primary ([Column-Oriented Storage](catalog/03-storage-and-retrieval.md#column-oriented-storage)).
5. Precompute only the hot, known queries ([Materialized Views and Data Cubes](catalog/03-storage-and-retrieval.md#materialized-views-and-data-cubes), [Write Path and Read Path](catalog/12-future-of-data-systems.md#write-path-and-read-path)).

## Step 4. Encoding and evolution

1. Pick formats per boundary: JSON for public APIs, Protobuf/gRPC for internal RPC, Avro or Protobuf with a registry for event streams ([Schema-Based Binary Encoding](catalog/04-encoding-and-evolution.md#schema-based-binary-encoding)).
2. Set the compatibility rule per boundary (BACKWARD for streams, FULL for shared databases, `*_TRANSITIVE` for replayable logs) and enforce it mechanically.
3. Plan every breaking change as expand/contract across at least two deploys ([Forward and Backward Compatibility](catalog/04-encoding-and-evolution.md#forward-and-backward-compatibility)).
4. Prevent the lost-field problem: partial updates, preserve unknown fields ([Dataflow Through Databases](catalog/04-encoding-and-evolution.md#dataflow-through-databases)).
5. Never send 64-bit integers or money as JSON numbers; never use native serialization across trust or version boundaries.

## Step 5. Replication and read guarantees

1. Pick topology per data class ([Replication Topology Decision Guide](catalog/05-replication.md#replication-topology-decision-guide)): single leader by default.
2. Pick acknowledgement mode from the RPO: semi-sync or quorum in-region, async for DR.
3. Define failover: who decides (consensus-backed, not a script), how the old leader is fenced, how lag is checked.
4. For every replica read path, state the guarantee and its mechanism: read-your-writes (owner reads on leader, LSN token), monotonic reads (stickiness), consistent prefix (co-partitioning).
5. Choose multi-leader or leaderless only per data class and only with an explicit conflict-resolution rule ([Conflict Resolution](catalog/05-replication.md#conflict-resolution)). "LWW, silently" is not a rule.

## Step 6. Partitioning (only if Step 0 failed)

1. Choose the partition key so that most queries and transactions touch one partition (tenant, account, conversation).
2. Range vs hash: range for scans and per-entity time slices; hash for even spread ([Hash Partitioning](catalog/06-partitioning.md#hash-partitioning)).
3. Rebalancing: fixed partitions (P ≫ N) or dynamic splitting; never `mod N` on the node count.
4. Secondary indexes: local if queries carry the partition key; global (transactional if uniqueness matters) otherwise.
5. Hot keys: measure skew; plan salting, caching with request coalescing, or dedicated shards ([Hot Spot Mitigation](catalog/06-partitioning.md#hot-spot-mitigation)).
6. Routing and fencing for stale owners ([Request Routing](catalog/06-partitioning.md#request-routing)).

## Step 7. Transactions per invariant

For each invariant from Step 1, record the mechanism and the isolation level it needs:

| Invariant shape | Preferred mechanism |
|---|---|
| Uniqueness | Unique constraint; at scale, a consensus-backed CAS or [Constraints via Logs](catalog/12-future-of-data-systems.md#constraints-via-logs) |
| Non-overlap (bookings) | Exclusion constraint, or SERIALIZABLE with retries, or [Materializing Conflicts](catalog/07-transactions.md#materializing-conflicts) |
| Counter / balance column | Atomic conditional `UPDATE` with row-count check ([Preventing Lost Updates](catalog/07-transactions.md#preventing-lost-updates)) |
| "At least one X remains" | `FOR UPDATE` on the rows read or on a parent row, or SERIALIZABLE |
| Multi-row consistency of one aggregate | One transaction; lock the aggregate root |
| Across services or databases | Outbox + CDC, sagas, idempotent consumers; no isolation level spans them |

Add a whole-transaction retry wrapper wherever SERIALIZABLE or SI conflict detection is used, and keep side effects out of it ([Practical Guidance](catalog/07-transactions.md#practical-guidance)).

## Step 8. Fault model

1. Every remote call: deadline, bounded retries with jittered backoff, and an answer to "what if it succeeded but the reply was lost?" ([Partial Failure](catalog/08-trouble-with-distributed-systems.md#partial-failure)).
2. Every mutating API: a client-generated request ID stored with the effect under a unique constraint ([End-to-End Argument](catalog/12-future-of-data-systems.md#end-to-end-argument)).
3. Every lock or lease guarding external effects: a fencing token checked where the effect lands, or idempotent effects ([Fencing Tokens](catalog/08-trouble-with-distributed-systems.md#fencing-tokens)).
4. Time: monotonic clocks for durations; no cross-node ordering by wall clock ([Unreliable Clocks](catalog/08-trouble-with-distributed-systems.md#unreliable-clocks)).
5. Timeouts set from measured tails; failure detection that cannot cascade ([Timeouts and Failure Detection](catalog/08-trouble-with-distributed-systems.md#timeouts-and-failure-detection)).
6. Write down the system model: partially synchronous, crash-recovery, which faults are out of scope ([System Models](catalog/08-trouble-with-distributed-systems.md#system-models)).

## Step 9. Coordination

Use consensus only for decisions that need one winner: leader election, locks with fencing, partition ownership, uniqueness at scale. Get it from a coordination service or a database that embeds Raft/Paxos, never from home-made code ([Coordination Services](catalog/09-consistency-and-consensus.md#coordination-services)).

## Step 10. Derived data, batch and streams

1. Feed every derived store from the system of record's log (CDC or outbox), keyed by entity for per-key order ([Change Data Capture](catalog/11-stream-processing.md#change-data-capture)).
2. Decide event sourcing only if history of intent and multiple read models are worth permanent event-schema discipline ([Event Sourcing](catalog/11-stream-processing.md#event-sourcing)).
3. Streams: event-time windows and watermarks for business metrics; idempotent or transactional sinks ([Exactly-Once Stream Processing](catalog/11-stream-processing.md#exactly-once-stream-processing)).
4. Batch: immutable outputs swapped atomically; choose joins by input sizes and layout ([Immutable Batch Outputs](catalog/10-batch-processing.md#immutable-batch-outputs)).
5. Reprocessing: retain enough log, version outputs, switch readers ([Kappa Architecture](catalog/12-future-of-data-systems.md#kappa-architecture)).

## Step 11. Operability and verification

1. SLIs as good/valid ratios, SLOs with error budgets and burn-rate alerts ([Measuring What Matters](catalog/01-reliability-scalability-maintainability.md#measuring-what-matters)).
2. Monitor replication lag, slot lag, consumer lag (in time vs retention), compaction debt, abort rates, tombstone counts.
3. Reconcile derived data against the source on a schedule ([Auditability](catalog/12-future-of-data-systems.md#auditability)).
4. Practice failover and restore; inject partitions, pauses and clock jumps before trusting guarantees ([Fault Tolerance](catalog/01-reliability-scalability-maintainability.md#fault-tolerance)).
5. Migrations by expand/contract, online DDL with lock timeouts.

## Step 12. Record decisions

For each significant choice: options considered, the deciding criterion, the cost accepted, and the measured trigger that would reopen it.

## Worked mini-example: clinic appointment booking

**Brief.** Multi-tenant SaaS for 300 clinics, 2M patients, 1,500 practitioners. Peak 300 booking writes/s (Monday 08:00), 3,000 reads/s (availability search). Invariants: a practitioner never has overlapping appointments; a patient is never charged a no-show fee twice; a patient sees their booking immediately. SMS reminders 24 h before. Clinic owners want weekly utilization reports. RPO zero for bookings within a region; RTO 5 minutes.

| Step | Decision | Why |
|---|---|---|
| 0 | One PostgreSQL primary; no sharding | ~20 GB of data, 300 writes/s: far inside one node |
| 1 | System of record: PostgreSQL. Derived: search replicas, warehouse, SMS queue | Single authority per fact |
| 2 | Relational; `tenant_id` in every table and composite key; JSONB for clinic-specific intake forms | References dominate; keeps Citus option open |
| 3 | B-tree; index `(tenant_id, practitioner_id, starts_at)`; partial index on `status = 'pending'` for reminder polling | Queries are per practitioner and time |
| 4 | Public JSON API with string IDs; internal events as Protobuf in an outbox table | Forward-compatible mobile clients |
| 5 | Semi-sync standby in a second AZ (`ANY 1`), async DR replica in another region; Patroni + etcd for failover; availability search on replicas, "my appointments" on the primary | RPO 0 in-region; read-your-writes for the owner |
| 6 | None | Step 0 passed |
| 7 | `EXCLUDE USING gist (practitioner_id WITH =, tstzrange(starts_at, ends_at) WITH &&)` (needs `btree_gist`); no-show fee via `INSERT ... ON CONFLICT DO NOTHING` on `(appointment_id, 'no_show_fee')` | Constraints beat isolation-level gymnastics; READ COMMITTED suffices |
| 8 | `Idempotency-Key` header stored in `requests` with a unique constraint, in the booking transaction; SMS provider called with the reminder ID as idempotency key | Retries after timeouts are safe |
| 9 | None beyond Patroni's etcd | No other one-winner decisions |
| 10 | Outbox → CDC → reminder worker; nightly snapshot to a warehouse for utilization reports | No dual writes; reports off the primary |
| 11 | SLO: 99.9% of bookings < 400 ms over 28 days; alerts on replication lag, slot lag, outbox age; weekly restore test | Measurable reliability |

**Revisit triggers:** primary CPU above 60% at peak, writes above ~3k/s, or a tenant above 10% of load → Citus by `tenant_id`. Search latency SLO missed on replicas → OpenSearch fed by CDC.

## Design output template

```markdown
# <System or feature> data design

## Brief
- Systems of record / derived stores:
- Load parameters (peak): reads/s, writes/s, fan-out, sizes, skew, growth:
- SLOs (operation, percentile, window, measurement point):
- Invariants:
- RPO / RTO per data class:
- Freshness requirements per read path:
- Personal data, retention, deletion:

## Scale gate
- Fits one node? <yes/no + numbers>. Justification for any distribution:

## Decisions
| Area | Decision | Mechanism (catalog name) | Cost accepted | Revisit when |
|---|---|---|---|---|
| Data model | | | | |
| Storage/indexes | | | | |
| Encoding/evolution | | | | |
| Replication/failover | | | | |
| Read guarantees | | | | |
| Partitioning | | | | |
| Invariants → enforcement | | | | |
| Fault handling (timeouts, idempotency, fencing, clocks) | | | | |
| Coordination | | | | |
| Derived data / batch / stream | | | | |
| Operability / verification | | | | |

## Risks and open questions
- <assumption> → <how to validate>

## Rejected alternatives
- <option>: <deciding criterion>
```
