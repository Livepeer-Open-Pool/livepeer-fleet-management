# The Future of Data Systems

No single database serves every access pattern, so real applications stitch together an OLTP store, caches, search indexes, warehouses, stream processors and ML feature stores. The final chapter asks how to compose those specialised tools into one coherent system that stays correct, evolves gracefully and treats its users fairly. Its answer is a dataflow view of the whole architecture: designate systems of record, derive everything else from an ordered log of changes using deterministic, replayable transformations, and enforce correctness end to end rather than trusting any single component. The chapter also argues that engineers carry ethical responsibility for what these systems do to people. Much of what it sketched has since become product categories: streaming databases, incremental view maintenance engines, lakehouses replayed from logs, and local-first sync engines.

**Patterns in this file:**

- [Derived Data Integration](#derived-data-integration)
- [Lambda Architecture](#lambda-architecture)
- [Kappa Architecture](#kappa-architecture)
- [Unbundling the Database](#unbundling-the-database)
- [Write Path and Read Path](#write-path-and-read-path)
- [End-to-End Argument](#end-to-end-argument)
- [Constraints via Logs](#constraints-via-logs)
- [Timeliness vs Integrity](#timeliness-vs-integrity)
- [Auditability](#auditability)
- [Data Ethics](#data-ethics)

---

## Derived Data Integration

> **Intent:** Keep many specialised data systems consistent by funnelling all writes through a single ordered log of record and deriving every other representation from it asynchronously.

### Problem

An e-commerce product lives in PostgreSQL (system of record), Elasticsearch (search), Redis (cache), a warehouse (analytics) and a recommendation feature store. Each copy is optimised for a different read pattern, and no single product does all of them well. Keeping them consistent is the hard part. Dual writes from application code race and leave systems permanently divergent (see [Change Data Capture](11-stream-processing.md#change-data-capture)). Distributed transactions across heterogeneous systems are slow, poorly supported (Elasticsearch and Redis do not participate in XA) and fragile.

### How It Works

1. **Designate systems of record.** Every fact has exactly one authoritative home. Everything else is *derived data*: it can be recomputed from the source.
2. **Totally order writes through a log.** All changes to the source are captured in a log (via CDC or event sourcing) that defines one order. Every consumer applies the same changes in the same order, so all derived systems converge, which is state machine replication applied across heterogeneous stores.
3. **Derive with deterministic functions.** Each derived system is maintained by a consumer (stream processor, connector, batch job) that transforms the log into its own representation. Consumers are independent, asynchronous and replayable.

```mermaid
flowchart LR
  App -->|writes| DB[(PostgreSQL<br/>system of record)]
  DB -->|CDC| Log[[Kafka log]]
  Log --> ES[(Search index)]
  Log --> Cache[(Cache)]
  Log --> Lake[(Iceberg lakehouse)]
  Log --> SP[Stream processor] --> Feat[(Feature store)]
```

**Derived data versus distributed transactions.**

| | Distributed transactions (2PC/XA) | Log-based derivation |
|---|---|---|
| Ordering | Locks for mutual exclusion | Single log order |
| Atomicity | Atomic commit | Deterministic retry plus idempotence |
| Read guarantees | Linearizable, read-your-writes | Asynchronous; derived views lag |
| Failure isolation | One slow participant blocks all | Faulty consumer lags alone, catches up later |
| Heterogeneous systems | Rarely supported | Anything with a consumer |

**Limits of total ordering.** A single-leader log has a throughput ceiling, so it gets partitioned and order across partitions is lost. Geo-distributed deployments with a leader per region have no global order. Microservices with separate databases have no shared log. Offline-capable clients make writes no server has seen yet. Total order broadcast is equivalent to consensus, and scaling consensus beyond one node's throughput is an open problem. Causality can still be lost: a user unfriends someone and then posts a message meant to exclude them, but the two events land in different partitions and a notification service sees the post before the unfriend. Mitigations include logical timestamps, logging the state the user saw when making a decision (with an event ID that a later event can reference), and conflict resolution.

### Tradeoffs

- **Gains:** loose coupling, fault isolation (a broken search indexer does not block checkout), the ability to add new derived views by replaying, and evolution without big-bang migrations.
- **Pays:** eventual consistency between source and derived views, operational overhead of the log and connectors, and the need for idempotent, deterministic consumers.
- No read-your-writes across systems without extra work (waiting for the consumer to reach a log position).

### Proper Use Cases

- Product catalog in PostgreSQL feeding search, caches and a lakehouse via Debezium and Kafka.
- A bank's core ledger as system of record, with fraud models, customer notifications and regulatory reporting all derived from its event log.
- Microservice architectures where each service publishes changes via a transactional outbox and others maintain local read models.
- Replacing a nightly ETL with continuous CDC into Iceberg for fresher analytics.
- Introducing a new datastore (vector index for semantic search) by replaying the log into it, without touching the writing application.

### When Not to Use / Pitfalls

- Workloads that need synchronous, linearizable reads across stores, such as checking a balance in one system and debiting in another; keep those in one transactional database.
- Allowing writes to derived systems directly; they then become a second, conflicting source of truth.
- Nondeterministic derivation functions (using the current time or calling external APIs) make replays produce different results.
- Ignoring the causality problem across partitions for user-facing features.

### Real-World Systems

Kafka with Debezium and Kafka Connect, LinkedIn's Databus and Brooklin, AWS DMS and Kinesis, Google Datastream, Confluent and Redpanda connectors, Iceberg/Delta sinks, and Fivetran or Airbyte for batch-style CDC.

### Related Patterns

- [Change Data Capture](11-stream-processing.md#change-data-capture): how the log is obtained from the source.
- [Total Order Broadcast](09-consistency-and-consensus.md#total-order-broadcast): the ordering primitive.
- [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit): the alternative being avoided.
- [Unbundling the Database](#unbundling-the-database): the architectural generalisation.
- EIP: Message Bus (see the `enterprise-integration-patterns` skill): the integration backbone in messaging terms.

---

## Lambda Architecture

> **Intent:** Combine a slow, accurate batch layer that periodically recomputes views from an immutable master dataset with a fast, approximate speed layer that covers recent data, merging both at query time.

### Problem

Around 2011, stream processors (notably Storm) were fast but offered weak guarantees: at-least-once delivery, no fault-tolerant state, and approximate results. Batch systems (Hadoop) were correct and reprocessable but hours behind. Teams wanted both fresh and correct results, and a way to fix mistakes by reprocessing history.

### How It Works

Proposed by Nathan Marz:

1. **Master dataset.** All incoming data is recorded as immutable, append-only events (effectively event sourcing), stored in HDFS.
2. **Batch layer.** A batch job (MapReduce, later Spark) periodically recomputes complete views from the entire master dataset. It is simple and correct, and recovers from bugs by rerunning.
3. **Speed layer.** A stream processor (Storm, later Flink or Spark Streaming) processes only events that arrived since the last batch run and maintains incremental, possibly approximate, views.
4. **Serving layer.** Queries read both views and merge them: batch view up to the batch cutoff, plus speed view for the rest. When a new batch view is published, the corresponding speed-layer data is discarded.

```
                     ┌──► batch layer (Hadoop, every 6h) ──► batch views ─┐
 events ─► master ───┤                                                    ├─► query = merge
           dataset   └──► speed layer (Storm, real time) ──► rt views ────┘
```

Example: page views per URL. The batch view holds exact counts up to 06:00 today; the speed layer has approximate counts for 06:00 to now. The dashboard adds them.

**The critique.** Kleppmann and Jay Kreps ("Questioning the Lambda Architecture", 2014) identified practical problems:

- **Two codebases.** The same logic is implemented twice in different frameworks with different semantics, and they drift. Abstractions such as Twitter's Summingbird compiled one definition to both, but the operational complexity of two systems remained.
- **Merging is hard.** Simple sums merge easily, but joins, sessions and non-additive aggregates (distinct counts, percentiles) are hard to combine across the boundary.
- **Full reprocessing is expensive.** Recomputing from the whole history every few hours is costly at scale, so teams make the batch layer incremental, which reintroduces the complexity of the speed layer.

Once stream processors gained consistent state and exactly-once semantics (Flink, Kafka Streams, Dataflow), the original rationale weakened.

### Tradeoffs

| | Lambda | Kappa | Batch only |
|---|---|---|---|
| Freshness | Seconds | Seconds | Hours |
| Correctness of fresh data | Approximate, corrected later | Exact (with exactly-once engine) | Exact |
| Codebases | Two | One | One |
| Reprocessing | Rerun batch | Replay log | Rerun batch |
| Operational load | Highest | Medium | Lowest |

### Proper Use Cases

- Legacy analytics platforms built on Hadoop plus Storm that must be maintained or migrated.
- Domains where a cheap approximate real-time number plus an exact nightly reconciliation is the actual requirement, such as ad impression counts that are billed from batch but monitored in real time.
- Financial reporting: a real-time estimate of positions with an authoritative end-of-day batch run.
- ML systems with streaming features for freshness and batch features recomputed nightly for accuracy (common in feature stores, with care around training-serving skew).
- Situations where historical reprocessing over very long horizons is far cheaper in a warehouse than by replaying a stream.

### When Not to Use / Pitfalls

- New systems with a mature exactly-once stream processor available; Kappa or a unified engine is usually simpler.
- Non-mergeable aggregates across the batch/speed boundary.
- Letting batch and speed logic drift; differences show up as unexplained jumps when a new batch view lands.
- Underestimating the cost of operating two distributed systems on call.

### Real-World Systems

Historically Hadoop plus Storm with Druid or HBase serving (Druid's original real-time plus historical node design mirrored it), Twitter Summingbird, Yahoo's ad analytics. Today the shape survives as "streaming plus nightly reconciliation" pipelines, often Flink or Spark Structured Streaming into a lakehouse plus a scheduled batch correction job.

### Related Patterns

- [Kappa Architecture](#kappa-architecture): the single-pipeline successor.
- [Immutable Batch Outputs](10-batch-processing.md#immutable-batch-outputs): the batch layer produces these.
- [Event Sourcing](11-stream-processing.md#event-sourcing): the master dataset is an event log.
- [Exactly-Once Stream Processing](11-stream-processing.md#exactly-once-stream-processing): the capability that made the speed layer unnecessary as a separate approximate path.

---

## Kappa Architecture

> **Intent:** Use one stream processing pipeline for both real-time and historical processing, reprocessing by replaying the retained log into a new version of the output and then switching readers over.

### Problem

Lambda's two codebases and merge logic are expensive, but you still need to recompute derived views when code changes, bugs are fixed or a new view is added. You need reprocessing without a separate batch system.

### How It Works

Proposed by Jay Kreps:

1. Retain the full input log (or enough of it) in a log-based broker, using long retention, compaction or tiered storage.
2. Run the current version of the job, which writes to output table `v1`.
3. To reprocess, start a second instance of the job with new code, reading from offset 0, writing to `v2`.
4. When `v2` has caught up to the head of the log, switch readers to `v2`. Stop `v1` and delete its output.

```
 log: [0 ................................................ head]
   job v1 (old code) ───────────────────────────────────►│──► output_v1  ◄── readers
   job v2 (new code) ──► replays from 0 ──► catches up ──►│──► output_v2  ◄── readers switch
```

**Gradual migration.** Because old and new views coexist, you can move a fraction of readers to `v2`, compare outputs, and roll back by pointing readers back at `v1`. Kleppmann compares this to converting a railway's track gauge by first laying a third rail so both kinds of train can run during the transition. Every stage is reversible.

**Unifying batch and stream.** For this to work the engine must process historical data with the same semantics as live data: event-time windows (not processing time), deterministic operators, and enough throughput to replay months of data. Flink and Beam treat batch as a bounded stream; Spark Structured Streaming shares an API with batch Spark. In the modern lakehouse version, the "log" for replay is often an Iceberg or Delta table populated from Kafka, since replaying years of data from object storage in bulk is much cheaper than from a broker, and streaming engines read both. Kafka's tiered storage narrows this gap.

### Tradeoffs

- **Gains:** one codebase and one set of semantics, reprocessing as a routine operation, safe migrations with side-by-side outputs.
- **Pays:** storage for long log retention; replay throughput (reprocessing a year of data through a streaming engine can take days without enough parallelism); double resource use during migration.
- Replay parallelism is capped by the number of partitions in the log.

### Proper Use Cases

- A metrics pipeline in Flink where a corrected sessionisation rule must be applied to the last 90 days.
- Adding a new derived view (a vector index or a new aggregate table) by replaying an event log from the beginning.
- Schema or logic migrations of materialised views without downtime, running `v1` and `v2` side by side.
- Event-sourced services rebuilding projections after a bug in projection code.
- Feature stores that recompute historical features with exactly the same code that serves online features, avoiding training-serving skew.

### When Not to Use / Pitfalls

- Logs with short retention; you cannot replay what was deleted.
- Replaying through processing-time logic gives different answers from the live run.
- Output systems that cannot hold two versions (a single fixed index name with no alias) make cutover awkward.
- Side effects in the pipeline (sending emails) would be repeated on replay; separate side effects from view maintenance.
- When replay of years of history is too slow through a streaming engine, a bulk batch backfill from the lakehouse followed by streaming from a known offset is the pragmatic hybrid.

### Real-World Systems

Kafka with long retention, log compaction or tiered storage; Flink and Kafka Streams jobs with savepoints and state rebuilds; Uber's and LinkedIn's Kafka-centric pipelines; Apache Paimon and Hudi (streaming lakehouse tables designed to be both log and table); Iceberg and Delta change feeds feeding Flink or Spark.

### Related Patterns

- [Lambda Architecture](#lambda-architecture): what Kappa replaces.
- [Log-Based Message Brokers](11-stream-processing.md#log-based-message-brokers): retention and replay make it possible.
- [Event Time vs Processing Time](11-stream-processing.md#event-time-vs-processing-time): required for deterministic replay.
- [Immutable Batch Outputs](10-batch-processing.md#immutable-batch-outputs): version and swap outputs, the same discipline.
- [Forward and Backward Compatibility](04-encoding-and-evolution.md#forward-and-backward-compatibility): old events must remain readable by new code.

---

## Unbundling the Database

> **Intent:** Treat the features a database bundles internally (logs, indexes, materialised views, replication, triggers) as separate components connected by a log, so you can compose specialised systems the way Unix composes programs.

### Problem

A relational database is an integrated product: secondary indexes, materialised views and replication are all kept consistent by the engine. But one product cannot be good at OLTP, full-text search, analytics, graph traversal and vector search at once. Once you split them across systems, you lose the built-in consistency. Meanwhile Unix took the opposite approach: small tools, a low-level uniform interface, composition. The question is whether data systems can have both: specialised components with database-like guarantees.

### How It Works

**Indexes are derived data.** Running `CREATE INDEX` in a database scans a consistent snapshot of the table, builds the index, then applies any writes that happened during the build from the log, and from then on keeps it updated on every write. That is exactly the snapshot-plus-CDC procedure from [Change Data Capture](11-stream-processing.md#change-data-capture). A search index or cache maintained from a log is an index whose maintenance has been moved outside the database.

**Two directions of integration.**

- **Federated databases (unified reads).** Provide one query interface over many storage engines: PostgreSQL foreign data wrappers, Trino/Presto, Spark SQL over many connectors. Queries span systems, but each system still owns its writes. Good for read-only exploration; it does not solve keeping systems in sync.
- **Unbundled databases (unified writes).** Make the write path span systems: an asynchronous event log plus idempotent consumers keeps indexes, caches and views in sync across storage technologies, giving loose coupling without distributed transactions. This is the harder and more valuable direction.

**The database inside-out.** Kleppmann's 2014 talk "Turning the Database Inside Out" framed it this way: the log becomes the primary, durable structure, and tables, indexes and caches are materialised views over it, maintained by stream processors. The application's own code becomes a stream operator: a function from input events to derived state. A spreadsheet is the ideal: change a cell and every formula that depends on it recomputes automatically. Data systems should behave the same way, with application code expressed as derivation functions rather than imperative update logic.

```
  traditional:  app ─► [ DB: log │ tables │ indexes │ views ] (one product)
  inside-out:   app ─► log ─► stream ops ─► tables / indexes / caches / search / ML
```

**Separating state from logic.** Application code is deployed as stateless services; durable state lives in the log and the derived stores. Rather than a service querying another service's database on each request (request/response), it subscribes to changes and keeps a local derived copy (dataflow), which is faster and isolates failures.

**What exists now.** The chapter's speculation has largely materialised. Streaming databases such as Materialize, RisingWave and Feldera maintain SQL views incrementally from CDC streams. ReadySet caches query results in front of PostgreSQL and MySQL, maintained from the replication stream. Kafka plus Flink SQL is a common "database turned inside out." Disaggregated cloud databases (Aurora, Neon, AlloyDB) separate the log and storage service from compute, the same unbundling inside a single product.

### Tradeoffs

- **Gains:** best-of-breed components per access pattern, independent scaling and evolution, fault isolation, new views without touching writers.
- **Pays:** you become the database integrator: schema management, ordering, exactly-once delivery and monitoring across components are your problem. Cross-system reads are eventually consistent.
- If one database meets all needs, unbundling is pure overhead. Kleppmann was explicit that the goal is composition where it is needed, not breaking up databases for its own sake.

### Proper Use Cases

- A marketplace whose listings must be searchable (OpenSearch), geo-queryable (PostGIS), cached (Redis) and analysable (Iceberg), all derived from a PostgreSQL system of record.
- Real-time operational views defined as SQL in Materialize or RisingWave over CDC from several microservice databases.
- Replacing per-request cross-service queries with subscribed local read models.
- Adding a vector embedding index for RAG search by consuming the document change log and embedding each change.
- Ad hoc analysis across stores via federated queries (Trino) while writes remain unbundled through the log.

### When Not to Use / Pitfalls

- Small applications that one PostgreSQL instance serves well (it already does full-text, JSON, geospatial and vectors via extensions).
- Requirements for transactional reads across derived systems.
- Building bespoke unbundled infrastructure without the operational maturity to run Kafka, connectors and stream processors reliably.
- Treating federation as a substitute for synchronisation.

### Real-World Systems

Kafka, Debezium and Kafka Connect, Flink SQL, Materialize, RisingWave, Feldera, ReadySet, Trino, PostgreSQL FDWs, Aurora, Neon, Samza (its design, co-developed with Kafka at LinkedIn, inspired much of this thinking).

### Related Patterns

- [Derived Data Integration](#derived-data-integration): the mechanics of keeping derived systems consistent.
- [Table-Table Joins](11-stream-processing.md#table-table-joins): incremental view maintenance in a stream processor.
- [Secondary and Covering Indexes](03-storage-and-retrieval.md#secondary-and-covering-indexes): what is being unbundled.
- [Unix Pipeline Philosophy](10-batch-processing.md#unix-pipeline-philosophy): the composition ideal.
- EIP: Pipes and Filters (see the `enterprise-integration-patterns` skill): the same composition in integration terms.

---

## Write Path and Read Path

> **Intent:** Decide deliberately how much work to do eagerly when data is written (precomputing derived state) versus lazily when it is read, treating caches, indexes and materialised views as points on that spectrum.

### Problem

Every query has a cost, and that cost can be paid at write time or at read time. Teams often make this choice implicitly by picking a technology, then fight performance problems that stem from having put the boundary in the wrong place: slow reads because nothing was precomputed, or crushing write amplification because everything was.

### How It Works

Data flows from writes, through derivations, to reads. The **write path** is everything done eagerly as data arrives; the **read path** is everything done only when someone asks. The derived dataset is where the two meet.

Full-text search illustrates the spectrum:

```
 more work at write time ◄──────────────────────────────────────► more work at read time
 precompute results for     inverted index           no index: grep
 every possible query       (term → postings)         all documents per query
 (infinite storage)         + query-time merging      (very slow reads)
```

- No index: writes are trivial, reads scan everything.
- An index: writes update postings lists; reads do a bounded merge of postings.
- Caching results of common queries: more write-time work for those queries; the long tail falls back to the index.
- Precomputing every possible query: impossible, since the query space is infinite.

**Caches, indexes and materialised views** all shift the boundary toward the write path. The [timeline](11-stream-processing.md#table-table-joins) example is the same: fan-out on write precomputes each user's timeline; fan-out on read computes it on demand; hybrid approaches put different users at different points.

**Pushing state to the client.** Classic web applications end the write path at the server; the browser polls (read path). But a client that has loaded data is itself a cache, and offline-capable apps keep a local database. If the server pushes changes to the client over WebSockets or server-sent events, the client's state becomes a materialised view maintained by the write path, and the write path extends all the way to the end user's device. The client subscribes to the queries it cares about, much like a consumer subscribing to a log. Taken further, the client holds the primary copy and syncs in the background, which is the local-first model (see the local-first deep dive).

Reads can also be events: logging each read request into a stream (and joining it with the write stream) makes causal dependencies trackable and turns query processing into a stream-table join.

**What exists now.** Sync engines such as Replicache and Zero, ElectricSQL, PowerSync, Convex, Firebase/Firestore listeners, Linear's sync engine, and CRDT libraries such as Automerge and Yjs implement "push derived state to the client." Incremental view maintenance engines (Materialize, RisingWave, Feldera, PostgreSQL's pg_ivm extension) make moving the boundary toward writes cheap enough for arbitrary SQL.

### Tradeoffs

| Point on spectrum | Write cost | Read latency | Freshness | Storage |
|---|---|---|---|---|
| Compute on read | Lowest | Highest | Always current | Lowest |
| Index | Moderate | Low, bounded | Current | Moderate |
| Cache (TTL/invalidated) | Invalidation logic | Lowest on hit | May be stale | Moderate |
| Materialised view (incrementally maintained) | High (write amplification) | Lowest | Seconds behind | Highest |
| Client-side replica | Server push fan-out | Zero network | Depends on sync | On every device |

### Proper Use Cases

- Social feeds: precompute timelines for typical users, compute celebrity contributions on read.
- Dashboards that are read thousands of times per minute: maintain aggregates incrementally rather than running warehouse queries per view.
- E-commerce product pages: denormalise price, inventory and reviews into one document on write so the page reads one key.
- Collaborative SaaS (issue trackers, design tools) that sync a local replica to each client for instant interactions and offline use.
- Rarely run ad hoc analytics: keep it on the read path; precomputing is wasted work.
- Search: an inverted index plus a result cache for the head of the query distribution.

### When Not to Use / Pitfalls

- Precomputing views that are rarely read, paying write amplification for nothing.
- Caches without a principled invalidation path (CDC-driven invalidation beats TTL guesswork for correctness).
- Pushing large or sensitive datasets to clients without partial replication and authorisation rules; the client is untrusted.
- Forgetting that read-path work scales with read QPS, write-path work with write QPS and fan-out; measure both.

### Real-World Systems

Elasticsearch/Lucene (indexes), Redis and Memcached (caches), PostgreSQL materialised views and pg_ivm, Materialize, RisingWave, Snowflake dynamic tables, BigQuery materialized views, Twitter/X timeline services, Firebase, Replicache/Zero, ElectricSQL, PowerSync, Automerge, Yjs.

### Related Patterns

- [Fan-Out on Write vs Read](01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read): the canonical example of this choice.
- [Materialized Views and Data Cubes](03-storage-and-retrieval.md#materialized-views-and-data-cubes): the write-heavy end.
- [Table-Table Joins](11-stream-processing.md#table-table-joins): incremental maintenance machinery.
- [Unbundling the Database](#unbundling-the-database): the architecture that makes the boundary movable.
- [Normalization vs Denormalization](02-data-models-and-query-languages.md#normalization-vs-denormalization): denormalisation moves joins to the write path.

---

## End-to-End Argument

> **Intent:** Recognise that correctness properties such as exactly-once execution can only be fully guaranteed by the endpoints of a system, so propagate an end-to-end request identifier from the client all the way to the database.

### Problem

Engineers assume that if each layer is reliable, the whole is reliable. TCP deduplicates packets; databases have ACID transactions; stream processors offer exactly-once. Yet a user still gets charged twice. Consider a money transfer: the client sends the request, the server commits the transaction, and the connection drops before the response arrives. The client (or the user pressing "Submit" again) retries. TCP's deduplication is per connection and does not help; the database's transaction committed correctly both times. Even two-phase commit between the server and the database cannot help, because the duplicate originates outside its scope.

### How It Works

The **end-to-end argument** (Saltzer, Reed and Clark, 1984) says a function can be completely and correctly implemented only with the knowledge of the application at the endpoints. Lower layers can provide it partially, as a performance optimisation, but not as a guarantee.

Apply it to duplicate suppression with an **end-to-end request ID**:

1. The client generates a unique ID (a UUID, or a hash of the form fields) when the user initiates the operation, before any retries, and stores it locally.
2. Every retry carries the same ID through every hop: client, load balancer, API, queue, stream processor, database.
3. The database records the ID in the same transaction as the effect, with a uniqueness constraint.

```sql
BEGIN;
  INSERT INTO requests (request_id, from_acct, to_acct, amount)
    VALUES ('0286FDB8-...', 4321, 1234, 11.00);   -- unique on request_id
  UPDATE accounts SET balance = balance + 11.00 WHERE id = 1234;
  UPDATE accounts SET balance = balance - 11.00 WHERE id = 4321;
COMMIT;
```

A retry fails the unique insert and the transaction aborts (or the server looks up and returns the original result). The `requests` table doubles as an event log: the balance updates could be derived from it downstream.

Timeline:

```
 t0 client: id=R1, POST /transfer
 t1 server: commit (R1 inserted, balances moved)
 t2 network: response lost
 t3 client: retry id=R1
 t4 server: INSERT R1 → unique violation → return original result, no double charge
```

The same idea applies to encryption (TLS protects the link, but only end-to-end encryption protects against a compromised intermediary) and integrity checks (per-hop checksums miss bugs in software between hops). Low-level reliability features remain useful because they reduce how often higher-level mechanisms must kick in.

### Tradeoffs

- **Gains:** a real guarantee rather than a hope; protection against failure modes no single layer can see.
- **Pays:** request-ID storage and lookup on every operation; IDs must be retained for at least the retry horizon; clients must generate and persist IDs; every hop must propagate them.
- There is no general-purpose abstraction for this; each application must design it, which is a gap the chapter calls out.

### Proper Use Cases

- Payment and transfer APIs: idempotency keys on every mutating request (Stripe's `Idempotency-Key` header is the well-known example).
- Order placement in e-commerce, where users double-click "Buy now" or mobile clients retry on flaky networks.
- Message consumers that write to databases: use the producer-assigned event ID as the dedup key.
- Webhook receivers deduplicating provider retries by delivery ID.
- Workflow engines and durable execution frameworks (Temporal, Restate) assigning stable IDs to activities so retries are recognisable.

### When Not to Use / Pitfalls

- Generating the ID on the server after receiving the request: retries get new IDs and nothing is deduplicated.
- Storing the ID in a separate transaction from the effect, leaving a window where the effect happened but the ID was not recorded.
- Expiring IDs sooner than clients might retry (for example, offline mobile clients retrying days later).
- Believing "exactly-once" claims of a broker or stream processor cover the user's experience end to end.
- Reusing an ID for a request with a different payload; servers should reject that rather than return the old result silently.

### Real-World Systems

Stripe and Adyen idempotency keys, AWS APIs' `ClientToken`/`ClientRequestToken`, Kafka idempotent producers (a per-hop version), Temporal and Restate durable execution, and unique constraints on request IDs in PostgreSQL and MySQL.

### Related Patterns

- [Exactly-Once Stream Processing](11-stream-processing.md#exactly-once-stream-processing): per-framework guarantees that this argument says are insufficient on their own.
- [ACID Transactions](07-transactions.md#acid-transactions): atomically recording the ID with the effect.
- [Constraints via Logs](#constraints-via-logs): request IDs make log-based processing idempotent.
- EIP: Idempotent Receiver (see the `enterprise-integration-patterns` skill): deduplication at the receiver.
- EIP: Correlation Identifier (see the `enterprise-integration-patterns` skill): an ID carried across hops.

---

## Constraints via Logs

> **Intent:** Enforce constraints such as uniqueness and multi-object invariants without distributed transactions, by routing conflicting requests through the same log partition and processing them sequentially and deterministically.

### Problem

Some invariants need coordination: two users must not both claim the username `alice`, a seat must not be sold twice, a balance must not go negative. In a single database you use unique constraints or serializable transactions. In an unbundled, log-based architecture with no shared database, how do you decide who wins, and how do you update several partitions atomically?

### How It Works

**Uniqueness via a partitioned log.**

1. Every request to claim a username is appended to a log partition chosen by `hash(username)`. All claims for `alice` land in the same partition, in a total order.
2. A single-threaded stream processor consumes that partition. It keeps a local database of taken names. For each request, it checks whether the name is taken and emits a *success* or *rejection* event to an output stream.
3. The client waits for the outcome event for its request ID before telling the user.

```
 claims topic, partitioned by hash(username)
 P3: [req A: alice][req B: alice][req C: bob]
       │ processor P3 (sequential, local state of taken names)
       ▼
 outcomes: A → OK(alice)   B → REJECT(alice taken)   C → OK(bob)
```

This is [actual serial execution](07-transactions.md#actual-serial-execution) per partition, and it scales by adding partitions. The same scheme handles any constraint whose conflicting operations share a key: seat numbers, inventory SKUs, account IDs.

**Multi-partition request processing.** A transfer from account A to account B touches two partitions. Without atomic commit:

1. The client appends the transfer request, with a unique request ID, to a log partitioned by request ID.
2. A processor reads it and emits two messages carrying that request ID: a debit instruction to A's partition and a credit instruction to B's partition. (It may first emit a validation step to A's partition to check funds.)
3. Downstream processors for A and B apply the instructions, deduplicating by request ID.

Since the request is durably logged once, and every derived step is deterministic and idempotent, either both effects eventually happen or (if validation fails) neither does. A crash at any point is handled by reprocessing from the log. This splits a multi-partition transaction into partition-local stages, giving atomicity of effect without a cross-partition atomic commit.

Deterministic databases take the same approach in a different form: Calvin and its descendants sequence transactions through a replicated log first, then execute them deterministically on each partition, avoiding 2PC.

### Tradeoffs

| | Distributed transaction (2PC) | Log-based constraint checking |
|---|---|---|
| Latency to confirmation | One commit round | Append + processing + outcome read (asynchronous) |
| Blocking on failure | Coordinator failure blocks participants | Lagging partition delays only its keys |
| Throughput | Limited by lock contention | Scales with partitions; serial per key |
| Constraint scope | Arbitrary | Keys that can be co-partitioned |
| Client UX | Synchronous answer | Wait for outcome event, or accept-then-apologise |

### Proper Use Cases

- Username, email or handle registration in a large-scale, log-centric platform.
- Ticketing and seat reservation: requests partitioned by event and seat, first claim wins.
- Inventory reservation per SKU in high-throughput flash sales.
- Payments and transfers between accounts on different partitions, using request IDs and idempotent debit and credit stages.
- Ledger systems that must never double-spend, processing each account's commands serially.

### When Not to Use / Pitfalls

- Constraints across keys that cannot share a partition (for example, "total across all accounts must not exceed X") still need global coordination.
- Clients that assume immediate success after appending the request; they must wait for the outcome event.
- Nondeterministic processors: replays could reach different decisions.
- Hot keys (one popular product) serialise on one partition; see [Hot Spot Mitigation](06-partitioning.md#hot-spot-mitigation).
- Missing request-ID deduplication in downstream stages, which turns retries into double debits.

### Real-World Systems

Kafka plus Kafka Streams or Flink with keyed state, LMAX-style single-threaded processors, VoltDB (serial execution per partition), Calvin (research) and the systems it inspired, TigerBeetle (a ledger database executing batches of transfers deterministically through a replicated log), and saga implementations in Temporal or Restate.

### Related Patterns

- [Actual Serial Execution](07-transactions.md#actual-serial-execution): single-threaded processing per partition.
- [Total Order Broadcast](09-consistency-and-consensus.md#total-order-broadcast): the ordered log underneath.
- [Materializing Conflicts](07-transactions.md#materializing-conflicts): making conflicts land on a concrete key.
- [End-to-End Argument](#end-to-end-argument): request IDs make stages idempotent.
- EIP: Process Manager (see the `enterprise-integration-patterns` skill): coordinating multi-step flows through messages.

---

## Timeliness vs Integrity

> **Intent:** Separate the requirement that readers see up-to-date state (timeliness, which can be relaxed) from the requirement that data is never corrupted or lost (integrity, which must never be violated), and use coordination only where integrity requires it.

### Problem

"Consistency" conflates two different properties. Transactions give both at once, which hides the distinction, and leads teams to pay for synchronous coordination everywhere. In dataflow systems the two separate, and treating them as one forces either needless distributed transactions or a vague acceptance of "eventual consistency" that may silently include integrity violations.

### How It Works

- **Timeliness:** users observe the system in an up-to-date state. A stale read is a timeliness violation, and it is temporary: wait and read again. Linearizability is the strongest form; read-your-writes is a weaker one.
- **Integrity:** absence of corruption: no lost data, no contradictory or false data, every derived view consistent with its inputs. An integrity violation is permanent: waiting does not fix it, it needs explicit repair.

Slogan form: violations of timeliness are "eventual consistency"; violations of integrity are "perpetual inconsistency." Integrity is usually far more important. A credit card statement missing yesterday's transaction is acceptable; a statement whose total does not match its line items is not.

**Integrity without atomic commit.** The log-based approach achieves integrity through:

1. Representing each write as a single immutable message appended atomically (event sourcing style).
2. Deriving all other state with deterministic functions.
3. Passing an end-to-end request ID through all stages for deduplication.
4. Keeping messages immutable so derived data can be reprocessed to recover from bugs.

This gives correctness of the final state while allowing views to lag, with no distributed transactions.

**Loosely interpreted constraints.** Many business constraints tolerate temporary violation followed by compensation. Airlines overbook and compensate bumped passengers; a warehouse oversells and apologises with a discount or a backorder; a bank allows an overdraft and charges a fee. Pat Helland calls this "memories, guesses and apologies." If the cost of an apology is acceptable, you can check constraints asynchronously after the fact, avoiding synchronous coordination on the write path.

**Coordination-avoiding data systems.** Combine the two ideas: dataflow systems can preserve integrity without coordination, and many constraints can be enforced loosely. The result is systems that need coordination only for the few operations that truly require it. Theory supports this: Bailis and colleagues' *invariant confluence* shows which invariants can be preserved under coordination-free execution, and the CALM theorem (Hellerstein, Alvaro) shows that monotonic programs are exactly those that are consistent without coordination. Incrementing counters and adding to sets is monotonic; "balance must not go negative" under concurrent withdrawals is not.

```
 timeline (overselling an item with stock = 1)
 t0  order A accepted at region EU (local check: stock 1)
 t0' order B accepted at region US (local check: stock 1)
 t5  async reconciliation: stock = -1  → integrity of *ledger* intact (both orders recorded)
 t6  compensation: B offered backorder or refund  → business constraint repaired
```

### Tradeoffs

| | Synchronous coordination | Coordination-avoiding |
|---|---|---|
| Latency | Cross-node round trips | Local |
| Availability under partition | Reduced | Full |
| Constraint violations | Prevented | Possible, compensated |
| Complexity | In infrastructure | In business logic (apologies) |
| Geo-distribution | Expensive | Natural |

### Proper Use Cases

- Inventory in multi-region e-commerce: accept orders locally, reconcile asynchronously, compensate rare oversells.
- Ledgers built as append-only event logs where balances are derived; integrity is guaranteed by immutability and determinism while the balance view may lag.
- Like counts, view counts and other monotonic aggregates: use CRDT-style counters with no coordination.
- Booking systems that deliberately overbook with a compensation policy.
- Collaborative editing, where CRDTs guarantee convergence (integrity) while replicas may temporarily differ (timeliness).
- Bank transfers that require hard non-negative balances: coordinate per account (one partition), but keep everything else asynchronous.

### When Not to Use / Pitfalls

- Constraints where an apology is unacceptable or illegal: double-allocating a controlled drug, exceeding a regulatory exposure limit, issuing duplicate unique identifiers to legal documents.
- Assuming eventual consistency implies integrity; a dual-write system can be "eventually" permanently wrong.
- Not monitoring how often compensations occur; an oversell rate that creeps up turns a business tradeoff into a customer problem.
- Exposing stale reads in flows where the user just acted (read-your-writes violations feel like data loss even though integrity is fine).

### Real-World Systems

Event-sourced ledgers, Kafka-based payment pipelines, CRDT-based systems (Riak data types, Redis Enterprise active-active CRDTs, Automerge, Yjs), Amazon's Dynamo-style shopping cart, and Anna (a research key-value store built on lattices and coordination avoidance).

### Related Patterns

- [Linearizability](09-consistency-and-consensus.md#linearizability): the strongest timeliness guarantee and its costs.
- [Causal Consistency](09-consistency-and-consensus.md#causal-consistency): a coordination-free middle ground.
- [Constraints via Logs](#constraints-via-logs): where coordination is genuinely needed, keep it per partition.
- [Conflict Resolution](05-replication.md#conflict-resolution): merging concurrent updates without coordination.
- [The CAP Theorem](09-consistency-and-consensus.md#the-cap-theorem): why avoiding coordination improves availability.

---

## Auditability

> **Intent:** Design systems so that their data integrity can be checked continuously and end to end, rather than trusting that hardware, software and databases behave as advertised.

### Problem

Systems assume that disks do not corrupt data, that the database's isolation level works as documented, and that application code has no bugs. All three assumptions fail in practice. Bit flips happen (rowhammer showed memory can be attacked deliberately), and Jepsen testing has repeatedly found databases violating their claimed isolation and consistency guarantees under faults, including well-known systems such as MongoDB, PostgreSQL in edge cases, and many distributed databases. Weak isolation levels cause silent anomalies. Application bugs corrupt derived data. If you never check, you never find out until a customer does.

### How It Works

**Trust, but verify.** Treat integrity as something to check, not assume, in the same way that storage systems scrub data in the background.

1. **Background verification of storage.** HDFS and Ceph scrub replicas and compare checksums; ZFS and Btrfs checksum every block; S3 verifies object integrity internally. Read data back periodically; do not wait until you need a backup to discover it is corrupt.
2. **End-to-end integrity checks.** Checks that span the whole pipeline catch bugs in any component between the ends. For derived data, recompute a view from the source log and compare it with the live view, either fully or on samples.
3. **Event-based design makes auditing feasible.** In a mutable database, the transaction that changed a row leaves no reason behind. In an event-sourced or log-derived system, every change is an explicit, immutable event, and derived state is a deterministic function of the log. You can rerun the derivation on a separate system and compare, which turns provenance questions ("why is this balance 42?") into replayable answers.
4. **Cryptographic auditing.** Merkle trees let you verify that a large dataset contains (or omits) a record with a short proof. Certificate Transparency uses append-only Merkle logs with independent monitors so that a log operator cannot silently rewrite history. Ledger designs chain hashes of records so tampering is detectable.

```
 source log ──► production derivation ──► live view
      │                                       │
      └──► audit derivation (separate code) ──► compare hashes/aggregates ─► alert on mismatch
```

Concrete example: a payments platform recomputes daily account balances from the immutable transaction log in a separate batch job and compares totals per account with the online ledger. Any discrepancy, even one cent, pages a human.

**On blockchains.** Kleppmann notes that distributed ledgers solve auditability among mutually untrusting parties at great cost in throughput, and that much simpler Merkle-tree-based logs give tamper evidence in a single-organisation setting. Experience since supports this: AWS shut down its centralised ledger database QLDB (end of support in 2025) and pointed customers to PostgreSQL-based alternatives, while transparency logs (Certificate Transparency, Sigstore's Rekor, Go's checksum database) have become the practical deployment of these ideas.

### Tradeoffs

- **Gains:** early detection of corruption and bugs, confidence to move fast, defensible evidence for regulators and customers.
- **Pays:** compute for reprocessing and comparison; engineering effort to build independent checking paths; storage to retain logs.
- Verification code that shares libraries with production code can share its bugs; independent implementations catch more.

### Proper Use Cases

- Financial reconciliation: daily recomputation of balances from the transaction log compared with the ledger.
- Data pipelines with row-count and checksum assertions between stages (dbt tests, Great Expectations, Soda), alerting on mismatches.
- Verifying backups by regularly restoring into a scratch environment and running consistency checks.
- Supply-chain security: publishing build artifacts to a transparency log (Sigstore) so tampering is detectable.
- Healthcare or legal records needing tamper-evident history, implemented with hash-chained append-only tables.
- Running Jepsen-style fault injection against your own database configuration before relying on its guarantees.

### When Not to Use / Pitfalls

- Assuming database guarantees match the documentation without testing your actual configuration and isolation level.
- Verifying only that pipelines ran, not that their outputs are correct.
- Choosing a blockchain when a single organisation controls all writers; a Merkle log or signed append-only table is simpler and faster.
- Audit trails that are mutable by the same operators they are meant to audit.

### Real-World Systems

ZFS and Btrfs checksumming, HDFS and Ceph scrubbing, Certificate Transparency, Sigstore Rekor, Go checksum database (sum.golang.org), Git's content-addressed history, Jepsen, dbt tests, Great Expectations, Datomic and other immutable databases, and immudb.

### Related Patterns

- [Event Sourcing](11-stream-processing.md#event-sourcing): immutable events enable replay and verification.
- [Byzantine Fault Tolerance](08-trouble-with-distributed-systems.md#byzantine-fault-tolerance): the extreme of distrust, which most systems do not need.
- [Read Repair and Anti-Entropy](05-replication.md#read-repair-and-anti-entropy): Merkle-tree comparison of replicas.
- [End-to-End Argument](#end-to-end-argument): checks belong at the endpoints.
- EIP: Message Store (see the `enterprise-integration-patterns` skill): retaining messages for audit.

---

## Data Ethics

> **Intent:** Treat the collection and use of data about people as an engineering responsibility, accounting for bias, accountability, surveillance, consent and the risk that stored data becomes a liability.

### Problem

Data systems increasingly make or shape decisions about people: whether they get a loan, an interview, an insurance quote, parole, or what they see in their feeds. Engineers often treat these as technical problems and leave consequences to someone else. But the systems encode choices, and their failure modes affect people who never agreed to be measured and cannot appeal to an algorithm.

### How It Works

Kleppmann's argument covers several connected themes.

**Predictive analytics and their consequences.** A model that predicts default risk or reoffending will be wrong for some individuals. When many systems share the same data and models, a person flagged once can be excluded everywhere, a kind of "algorithmic prison" with no explanation and no appeal. Decisions that were once human judgement calls become opaque and systematic.

**Bias and discrimination.** Models trained on historical data learn historical patterns, including discrimination. Removing a protected attribute does not help when proxies (postal code, name, shopping patterns) correlate with it. Calling the output "data-driven" can launder bias into apparent objectivity. Predictive systems extrapolate from the past; if the past was unfair, the model codifies it.

**Responsibility and accountability.** When a human makes a mistake there is someone to hold responsible and a way to appeal. Automated decisions need the same: explanations, the ability to contest, and humans accountable for outcomes. Feedback loops make this urgent: a person denied credit because of a low score has fewer ways to improve that score, which reinforces the prediction.

**Surveillance.** Replace the word "data" with "surveillance" in common phrases ("surveillance-driven organisation", "real-time surveillance streams") and the language sounds very different, yet describes the same systems. Pervasive tracking for ad targeting is a surveillance infrastructure, whatever its intent.

**Consent and freedom of choice.** Users "consent" through terms of service that no one reads, to data flows they cannot understand, for services they cannot reasonably refuse (participation in society increasingly requires them). That is not a meaningful choice, and the asymmetry of power between service and user is large.

**Privacy and use of data.** Privacy is not secrecy; it is the freedom to decide what to reveal to whom. Data collection transfers that decision from the individual to the company. Data is also derived: a model can infer health conditions, sexuality or pregnancy from innocuous signals.

**Data as assets and power, and as a toxic asset.** Data is often treated as an asset to accumulate. Kleppmann echoes Bruce Schneier's framing of data as a toxic asset: every stored record is a liability that can leak in a breach, be subpoenaed, be misused by a future owner after an acquisition, or be repurposed by a hostile government. Collect and keep only what you need.

**Legislation and self-regulation.** Regulation (GDPR in the EU, CCPA/CPRA in California, and since 2024 the EU AI Act for high-risk automated decision systems) codifies some principles such as purpose limitation and data minimisation, but it lags technology. Engineers should consider the consequences themselves and treat users as humans owed dignity, not as metrics to optimise. Kleppmann compares the moment to the industrial revolution, whose early pollution and labour abuses took decades of regulation to address; data collection may be today's pollution problem.

**Practices that operationalise this:**

```
 collect ──► minimise fields ──► purpose-tag ──► retain with TTL ──► crypto-shred / delete
                  │                                   │
             access controls, audit logs        bias evaluation, human review, appeal path
```

### Tradeoffs

- **Costs:** fewer features to train models on, shorter retention, extra engineering for deletion, consent management, explainability and fairness evaluation; sometimes lower short-term revenue.
- **Gains:** smaller breach blast radius, lower regulatory risk, user trust, and models that are less likely to fail badly on under-represented groups.
- Privacy-enhancing techniques (differential privacy, federated learning, on-device processing, k-anonymity) cost accuracy and complexity in exchange for reduced exposure.

### Proper Use Cases

- Design reviews for any feature that infers sensitive attributes, scores people, or automates decisions about them, with an explicit question: "What happens to someone wrongly classified?"
- Retention policies enforced in infrastructure: TTLs on event topics and lakehouse partitions, automatic expiry of raw logs after 30 days, keeping only aggregates.
- Crypto-shredding in event-sourced systems: encrypt each subject's personal data with a per-subject key; deleting the key fulfils erasure requests without rewriting logs.
- Fairness evaluation of credit, hiring or pricing models across demographic groups before launch and continuously after.
- Local-first or on-device processing for sensitive data (health, messages) so it never centralises, in line with the local-first deep dive.
- Differential privacy for published statistics, as the US Census Bureau did for its 2020 census data products.

### When Not to Use / Pitfalls

There is no context in which these concerns stop applying to data about people, so the pitfalls lie in how they are handled:

- Treating legal compliance (a consent banner) as the whole of ethics.
- "Anonymised" datasets that can be re-identified by joining with other data (famous cases include the Netflix Prize and AOL search logs).
- Collecting everything "in case it is useful later"; that is exactly what makes data toxic.
- Deleting from the primary database but not from backups, logs, caches, search indexes, warehouses and ML training sets; in a derived-data architecture, deletion must flow through the log like any other change.
- Training LLMs or other models on scraped or user data without considering consent, licensing and memorisation risk, which is the current frontier of these debates.

### Real-World Systems

GDPR and CCPA tooling (data catalogs with lineage such as DataHub and OpenMetadata to trace where personal data flows), Apple's on-device processing and differential privacy, Google's RAPPOR (historical) and federated learning, the US Census Bureau's differential privacy, Signal's minimal-metadata design, crypto-shredding in event stores, and fairness toolkits such as Fairlearn and AIF360.

### Related Patterns

- [Event Sourcing](11-stream-processing.md#event-sourcing): immutability conflicts with erasure; crypto-shredding reconciles them.
- [Derived Data Integration](#derived-data-integration): deletions must propagate to every derived system.
- [Auditability](#auditability): accountability needs traceable decisions.
- [Maintainability Principles](01-reliability-scalability-maintainability.md#maintainability-principles): systems are built for people, including the people they describe.

---

[← Back to Overview](00-overview.md)
