# Stream Processing

Batch processing assumes a bounded input: you know when you have read all of it, so you can sort it, join it and emit a final answer. Most real data is unbounded. Users keep clicking, sensors keep reporting and databases keep changing, so a batch job's output is always stale by up to one batch interval. This chapter asks what changes when you process events continuously as they happen: how events are transported and retained, how a database's changes become a stream, how joins and aggregations work when input never ends and time is ambiguous, and how to get correct results despite crashes and retries. The central insight is that a log of events and the state of a database are two views of the same thing, and moving between them is the core skill of stream processing.

**Patterns in this file:**

- [Log-Based Message Brokers](#log-based-message-brokers)
- [Change Data Capture](#change-data-capture)
- [Event Sourcing](#event-sourcing)
- [Stream-Stream Joins](#stream-stream-joins)
- [Stream-Table Joins](#stream-table-joins)
- [Table-Table Joins](#table-table-joins)
- [Windowing](#windowing)
- [Event Time vs Processing Time](#event-time-vs-processing-time)
- [Exactly-Once Stream Processing](#exactly-once-stream-processing)
- [Stream Processing Engines Compared](#stream-processing-engines-compared) (summary table)

---

## Log-Based Message Brokers

> **Intent:** Transport events through an append-only, partitioned, durable log that consumers read sequentially by offset, so that messages are retained, ordered per partition and replayable.

### Problem

Producers and consumers need decoupling: a producer should not block when a consumer is slow or down. Traditional message brokers (AMQP and JMS style) solve this with queues, but they treat messages as transient. A message is deleted once acknowledged, so you cannot add a new consumer that reprocesses history, and you cannot rewind after deploying a buggy consumer. Their load-balancing semantics also break ordering: when a consumer crashes, its unacknowledged messages are redelivered to another consumer, which may already have processed later messages.

### How It Works

**AMQP/JMS-style brokers** (RabbitMQ, ActiveMQ, IBM MQ, Amazon SQS) keep a queue per destination. Consumers receive messages, process them and acknowledge them individually; acknowledged messages are deleted. Two delivery patterns exist: *load balancing* (each message goes to one of several consumers) and *fan-out* (each subscriber gets every message). The broker tracks the state of each message.

**Log-based brokers** (Kafka, Kinesis, Pulsar, Redpanda, Azure Event Hubs) use a different design:

```
 topic "clicks", 3 partitions
 P0: [0][1][2][3][4][5][6][7]  ◄── producer appends (key hash → P0)
                 ▲           ▲
          group A offset=3   group B offset=7 (caught up)
 P1: [0][1][2][3][4]
 P2: [0][1][2][3][4][5]
```

1. A **topic** is split into **partitions**; each partition is an append-only log on disk, replicated across brokers. A producer chooses the partition, usually by hashing the message key, so all events for one key are totally ordered.
2. Each message has a monotonically increasing **offset** within its partition. There is no ordering guarantee across partitions.
3. A **consumer group** shares the work: each partition is assigned to exactly one consumer in the group, which reads sequentially. Parallelism is therefore capped by the partition count.
4. The broker does not track per-message acknowledgements. The consumer periodically commits its **offset**, a single integer per partition, which is like a log sequence number in [single-leader replication](05-replication.md#single-leader-replication). On restart it resumes from the committed offset, so messages after the last commit are reprocessed (at-least-once).
5. **Retention** is by time or size, not by consumption. The log is a bounded circular buffer on disk. A 6 TB disk written at 150 MB/s fills in about 11 hours; at typical average throughputs far below peak, retention of days or weeks is normal. A slow consumer that falls behind by more than the retention window loses data, so **consumer lag** is the key metric to monitor.
6. **Replay** is just resetting an offset. Reading is non-destructive, so a new consumer can start from the beginning, and a fixed consumer can reprocess the last three days.

Modern changes: Kafka replaced ZooKeeper with its own Raft-based controller quorum (KRaft); Kafka 4.0 removed ZooKeeper mode entirely. Tiered storage (KIP-405) offloads old segments to object storage, making long or effectively unbounded retention affordable, and systems such as WarpStream and others write directly to S3. Pulsar separates serving brokers from BookKeeper storage. Kafka has also added queue-like "share groups" (KIP-932) for per-message acknowledgement on top of the log.

### Tradeoffs

| | AMQP/JMS broker | Log-based broker |
|---|---|---|
| Retention | Until acknowledged | Time/size based, replayable |
| Ordering | Lost under load balancing with redelivery | Total within a partition |
| Parallelism | Per message, any number of consumers | Per partition, capped by partition count |
| Slow message | Others proceed | Head-of-line blocks its partition |
| Consumer state | Broker tracks each message | Consumer tracks one offset per partition |
| Throughput | Lower; per-message bookkeeping | Very high; sequential I/O, batching |

### Proper Use Cases

- A central event backbone where many independent consumers (search indexer, analytics, fraud, cache invalidation) read the same order events at their own pace.
- Transporting [CDC](#change-data-capture) streams, where per-key ordering of row changes is essential.
- Reprocessing after a bug: rewind a consumer group to yesterday's offsets and rebuild a derived store.
- Ingesting high-volume telemetry (metrics, logs, IoT readings) at millions of events per second.
- Decoupling microservices with durable event streams instead of synchronous RPC chains.
- Use an AMQP-style broker instead for task queues with expensive, independent jobs (image transcoding) where per-message load balancing matters more than order.

### When Not to Use / Pitfalls

- Work queues of slow, heterogeneous jobs: one slow message blocks its whole partition.
- Choosing partition counts too low limits future parallelism; repartitioning changes key-to-partition mapping and breaks per-key ordering.
- Assuming global ordering across partitions.
- Committing offsets before processing (at-most-once) or forgetting that after a crash some messages are reprocessed; consumers must be idempotent.
- Treating the log as a database without considering retention: data older than retention is gone unless compacted or tiered.

### Real-World Systems

Apache Kafka (KRaft, tiered storage), Amazon Kinesis Data Streams, Apache Pulsar, Redpanda, Azure Event Hubs (Kafka-compatible), Google Pub/Sub (closer to a managed queue with replay via seek), WarpStream and AutoMQ (object-storage-backed Kafka). RabbitMQ Streams adds a log-based type to RabbitMQ.

### Related Patterns

- [Total Order Broadcast](09-consistency-and-consensus.md#total-order-broadcast): a partition is a totally ordered, replicated log.
- [Message-Passing Dataflow](04-encoding-and-evolution.md#message-passing-dataflow): brokers as the medium of asynchronous dataflow.
- [Append-Only Log](03-storage-and-retrieval.md#append-only-log): the same storage structure.
- EIP: Competing Consumers (see the `enterprise-integration-patterns` skill): AMQP-style load balancing, contrasted with consumer groups.
- EIP: Durable Subscriber (see the `enterprise-integration-patterns` skill): retention gives every consumer group durable subscription.

---

## Change Data Capture

> **Intent:** Extract every committed write from a database's replication log as an ordered stream of change events, so that other systems can stay in sync with it.

### Problem

Applications rarely use one database. The same data must also live in a search index, a cache, a warehouse and maybe a graph store. Periodic full dumps are slow and stale. **Dual writes**, where the application writes to the database and then to the search index, are worse: with two concurrent clients, the writes can reach the two systems in different orders and leave them permanently inconsistent, and if one write fails the systems diverge with no record of it.

```
 client 1: set x=A ──► DB(x=A) ...................► index(x=A)
 client 2:       set x=B ──► DB(x=B) ──► index(x=B)
 final: DB x=B, index x=A   (permanent divergence)
```

### How It Works

Make the database the leader and turn its write log into a stream that other systems follow as followers.

1. **Read the log.** PostgreSQL exposes its WAL through **logical decoding**: an output plugin (`pgoutput`, `wal2json`) converts physical WAL records into row-level insert, update and delete events, read through a **replication slot** that remembers the consumer's position. MySQL exposes its row-based **binlog**, MongoDB has **change streams** over the oplog, SQL Server has built-in CDC tables, and Oracle has LogMiner and GoldenGate.
2. **Publish.** A connector such as Debezium (running on Kafka Connect, as Debezium Server, or embedded) emits one event per row change, keyed by primary key, with before and after images, the source transaction ID and log position. Keying by primary key keeps all changes for a row in one partition, in commit order.
3. **Consume.** Derived systems apply changes in log order. Since the log reflects commit order, every follower converges to the same state.
4. **Initial snapshot.** The log does not contain the full history, so a new consumer needs a starting state. The connector takes a consistent snapshot of the tables at a known log position, then streams changes from exactly that position. Debezium can also do *incremental snapshots* (based on Netflix's DBLog watermark technique), interleaving chunked table reads with live log events so the snapshot does not hold a long-running transaction.
5. **Log compaction.** Instead of snapshots, a Kafka topic with `cleanup.policy=compact` keeps at least the latest value for every key and discards older ones; a delete is a **tombstone** (null value) that is eventually removed too. The compacted topic is then a full copy of the table, and a new consumer can rebuild state by reading it from offset 0. Storage is proportional to the database size, not to its write history.

```
 before compaction: k1=a k2=b k1=c k3=d k2=null k1=e
 after compaction:            k3=d k2=null k1=e   (tombstone later dropped)
```

**The outbox pattern** is a common variation: the application writes domain events into an `outbox` table in the same transaction as its state change, and CDC publishes the outbox rows. This gives an atomic "update state and publish event" without two-phase commit.

### Tradeoffs

- **Gains:** one source of truth, ordering by commit order, no dual-write races, no load from repeated full scans, low latency (sub-second).
- **Pays:** coupling to the database's internal log format and schema; operational complexity (slots, connectors, schema registry).
- CDC is asynchronous: derived systems lag, so read-your-writes across systems is not guaranteed.
- Row-level events expose the physical schema, not business intent; consumers break when columns are renamed unless you version schemas or use an outbox.

### Proper Use Cases

- Keeping Elasticsearch or OpenSearch in sync with a PostgreSQL product catalog without dual writes.
- Streaming operational tables into a lakehouse (Iceberg or Delta) or warehouse for near-real-time analytics, replacing nightly dumps.
- Invalidating or refreshing Redis caches on row changes.
- Zero-downtime database migration: snapshot plus CDC to a new cluster, then cut over.
- Publishing domain events from a microservice via the transactional outbox.
- Feeding a stream processor that maintains materialised views or enriches events with up-to-date reference data.

### When Not to Use / Pitfalls

- **Replication slot WAL bloat:** a stopped PostgreSQL consumer keeps its slot, and the primary retains WAL indefinitely until the disk fills. Monitor slot lag and set `max_slot_wal_keep_size`.
- Schema changes (DDL) are not always captured cleanly; pair CDC with a schema registry and compatibility rules.
- Large transactions produce bursts of events; consumers must tolerate them.
- Exposing raw tables as a public API couples every consumer to your internal schema.
- Compacted topics keep only the latest value per key, so they cannot answer "what happened" questions; they are state, not history.

### Real-World Systems

Debezium (PostgreSQL, MySQL, MongoDB, SQL Server, Oracle, Db2), PostgreSQL logical decoding and logical replication, MySQL binlog, MongoDB change streams, DynamoDB Streams, Cosmos DB change feed, Google Datastream, AWS DMS, Fivetran, Estuary, Netflix DBLog, LinkedIn Databus, Facebook Wormhole, Maxwell, and Kafka log compaction.

### Related Patterns

- [Replication Log Formats](05-replication.md#replication-log-formats): CDC consumes the logical (row-based) log.
- [Log-Based Message Brokers](#log-based-message-brokers): the transport, with compaction for full state.
- [Event Sourcing](#event-sourcing): events at the application level rather than the row level.
- [Derived Data Integration](12-future-of-data-systems.md#derived-data-integration): CDC is the plumbing for derived data.
- EIP: Channel Adapter (see the `enterprise-integration-patterns` skill): a CDC connector is a database channel adapter.

---

## Event Sourcing

> **Intent:** Store every change to application state as an immutable event recorded at the application level, and derive current state by replaying those events.

### Problem

A conventional database stores the current state and overwrites it. When a shopping cart contains two items, you cannot tell whether the customer added three and removed one, which is exactly the signal an analyst wants. Mutation also destroys evidence: when a bug writes bad values, you cannot reconstruct what the state should have been. And a single representation must serve both writes and many differently shaped reads.

### How It Works

**Commands versus events.** A user request is a *command*: "add item 7 to cart." It may fail validation (out of stock). Once the application validates it against current state and accepts it, it becomes an *event*: "item 7 was added to cart 42 at 10:03." Events are facts, written in the past tense, and are never modified or deleted. Consumers of the event cannot reject it.

```
 command ─► validate against current state ─► append event ─► event log
                                                               │
                         ┌───────────────┬─────────────────────┤
                         ▼               ▼                     ▼
                  cart view       analytics view       search/recommendation
```

**Deriving state.** Current state is a left fold over the event log: `state = events.reduce(apply, initial)`. For cart 42, `ItemAdded(7)`, `ItemAdded(9)`, `ItemRemoved(7)` produces `{9}`. Because replaying long histories is slow, systems store periodic **snapshots** of derived state as a cache, but the log remains the source of truth.

**Event sourcing versus CDC.** Both treat the log as primary. In CDC, the database is used mutably and the log is extracted at a low level (row changes), so you see `UPDATE carts SET items='{9}'`. In event sourcing, the application writes events that capture *intent* (`ItemRemoved`), and the database or view is derived. Log compaction is not possible for event-sourced logs, because later events do not simply overwrite earlier ones.

**Immutability benefits.**

- *Auditability.* Accountants have worked this way for centuries: a ledger is append-only and mistakes are corrected with compensating entries, not erasure.
- *Recovery from bugs.* If code deployed on Tuesday computed wrong totals, fix it and recompute the views from the log.
- *More information.* The log keeps signals (items removed from a cart) that current state discards.
- *Several read models.* The same events can feed differently shaped views, which is the basis of **CQRS** (command query responsibility segregation): the write model is the log, and each read model is a denormalised projection.
- *Concurrency control simplification.* One user action becomes one self-contained event appended atomically, rather than writes to several tables.

### Tradeoffs

- **Gains:** full history, audit, temporal queries ("what did the cart look like at 10:02?"), independent evolution of read models, easy reprocessing.
- **Pays:** read-after-write lag in eventually consistent projections; event schema evolution is permanent (old events must stay readable forever); storage growth for high-churn data; developer unfamiliarity.
- Validation that requires reading current state (uniqueness, balances) still needs serialised command handling per aggregate.

### Proper Use Cases

- Financial ledgers and payments, where every movement must be traceable and corrections are compensating entries.
- Order lifecycle management in e-commerce (placed, paid, picked, shipped, returned) with many teams consuming the transitions.
- Collaborative tools that need undo, history and audit trails.
- Regulated domains (healthcare records, insurance claims) where history must be retained.
- Systems that expect to add new read models later, such as fraud detection over a historical event stream.

### When Not to Use / Pitfalls

- Simple CRUD applications with no need for history; event sourcing adds a lot of machinery.
- High-churn state (a counter updated thousands of times per second) where full history is not valuable.
- Deletion requirements: GDPR erasure conflicts with immutability. Use **crypto-shredding** (encrypt personal fields per subject and delete the key) or keep personal data out of events. Truly deleting data from a log means rewriting history (Datomic calls this excision).
- Modelling events as "row updated" rather than meaningful domain facts loses the main benefit.
- Using events as an integration contract across teams without versioning discipline.

### Real-World Systems

EventStoreDB (now KurrentDB), Axon Framework and Axon Server, Marten (on PostgreSQL), Akka Persistence (Pekko Persistence), Datomic (immutable facts with time travel), Kafka used as an event store with care, and ledger databases such as TigerBeetle. Git is a familiar non-database example: commits are immutable and the working tree is derived.

### Related Patterns

- [Change Data Capture](#change-data-capture): the low-level counterpart.
- [Append-Only Log](03-storage-and-retrieval.md#append-only-log): the storage structure.
- [Auditability](12-future-of-data-systems.md#auditability): immutable events make derived state verifiable.
- [Schema-Based Binary Encoding](04-encoding-and-evolution.md#schema-based-binary-encoding): events need durable, evolvable schemas.
- EIP: Event Message (see the `enterprise-integration-patterns` skill): events versus command messages (see the `enterprise-integration-patterns` skill).

---

## Stream-Stream Joins

> **Intent:** Join two event streams on a key within a bounded time window by keeping recent events from each side in state, indexed by the join key.

### Problem

Many metrics need correlated events from two streams. The classic case is search click-through rate: a search event and a later click event share a session ID. Either may arrive first because of network delays, the click may never happen, and the gap is variable. Since streams never end, you cannot wait for all input; you must bound how long to remember events.

### How It Works

The operator keeps per-key state for each input, with a time bound:

1. On a **search** event `(session=s, query=q, t)`, store it in the search state under key `s`. Probe the click state for `s` in the window; emit joined results for any matches.
2. On a **click** event `(session=s, url=u, t)`, store it in the click state, probe the search state for `s`, emit matches.
3. When the window for an event expires (say, one hour after the search, measured in event time), drop it from state. For an outer join, emit `(search, no-click)` on expiry, which is how you count searches that were not clicked.

```
 searches ─► [state: session → searches within last 1h] ◄─probe─┐
                         │ probe                                │
 clicks   ─► [state: session → clicks within last 1h] ──────────┘
                         ▼
             (session, query, url, latency)  or  (session, query, NONE) on timeout
```

Timeline: search at 10:00:00, click at 10:00:07 joins within the window and emits a CTR record with 7 s latency. Another search at 10:05:00 sees no click by 11:05:00 (according to the watermark), so the left-outer join emits "not clicked" and evicts it.

Both sides must be partitioned by the join key so that matching events reach the same task. The window bounds state size: state is roughly event rate × window length.

### Tradeoffs

- **State size** grows with window length and event rate; a one-day window on high-volume streams can be hundreds of gigabytes (usually held in RocksDB-backed state).
- **Latency versus completeness**: outer-join "no match" results can only be emitted after the window and allowed lateness pass.
- **Correctness depends on time semantics**: using processing time makes results depend on delivery delays; event time requires watermarks.
- Embedding the search details in the click event (if you control the client) removes the need for the join, but loses the unclicked searches.

### Proper Use Cases

- Search or ad click-through rate: impressions joined with clicks within 30 minutes.
- Payment authorisation and settlement matching: flag authorisations with no capture within 7 days.
- Ride-hailing: matching driver location pings with ride requests within a 2-minute interval.
- Correlating application logs with traces for the same request ID within seconds.
- Detecting abandoned checkouts: `checkout_started` with no `order_placed` within 1 hour.

### When Not to Use / Pitfalls

- Unbounded or very long windows; consider a stream-table join against a materialised table instead.
- Partitioning the two sides differently, so matches never meet.
- Ignoring late events: an event arriving after its counterpart was evicted will not join.
- Inner joins when you actually need the unmatched cases.
- Duplicated input events produce duplicated joined outputs unless deduplicated upstream.

### Real-World Systems

Flink interval joins and windowed joins (DataStream and SQL), Kafka Streams KStream-KStream windowed joins (`JoinWindows`), Spark Structured Streaming stream-stream joins with watermarks, Google Dataflow/Beam CoGroupByKey with windows, Materialize and RisingWave temporal filters.

### Related Patterns

- [Windowing](#windowing): defines the bound on state.
- [Event Time vs Processing Time](#event-time-vs-processing-time): window expiry needs watermarks.
- [Stream-Table Joins](#stream-table-joins): when one side is better modelled as a table.
- [Sort-Merge Joins](10-batch-processing.md#sort-merge-joins): the batch analogue, co-locating both inputs by key.
- EIP: Aggregator (see the `enterprise-integration-patterns` skill): correlating related messages with completion conditions.

---

## Stream-Table Joins

> **Intent:** Enrich each event in a stream with the current value from a reference table by keeping a local, continuously updated copy of that table in the stream processor.

### Problem

Activity events carry a user ID but the downstream consumer needs the user's country, plan and age. Querying the user database for every event (millions per second) means network round trips per event, overloaded databases and nondeterministic results. This is the same problem as the batch [sort-merge join](10-batch-processing.md#sort-merge-joins), but the table also changes while the stream flows.

### How It Works

1. The processor subscribes to a [CDC](#change-data-capture) stream (or compacted topic) of the user table and maintains a **local copy** in its state store, partitioned by user ID: an in-memory hash table or RocksDB.
2. Activity events are partitioned by the same key and routed to the task holding that partition of the table.
3. For each event, the task looks up the key locally and emits the enriched event. For each table change, it updates the local copy.

```
 users CDC (compacted) ──► [local table: user_id → profile] (RocksDB)
                                        │ lookup
 activity events ──partition by user──► ● ──► enriched events
```

This is a broadcast or partitioned hash join in which the hash table is kept up to date. If the table is small, every task holds a full copy (Kafka Streams GlobalKTable); if large, it is partitioned like the stream (KTable).

**The slowly changing dimension problem.** The join result depends on *when* it runs. If a user moves from Germany to France at 12:00, an event at 11:59 that is processed at 12:01 is enriched with France. On reprocessing next month, every historical event joins against the current table, so all events become French. In general, a join over a table that changes is nondeterministic unless it is tied to a version of the table.

Fixes:

- **Versioned keys (SCD type 2).** Give each version of a dimension row its own ID or validity interval (`valid_from`, `valid_to`), and have events reference the version or join `AS OF` event time. The data warehousing world calls this a slowly changing dimension. Determinism is restored at the cost of not compacting history.
- **Temporal joins in the engine.** Flink SQL's event-time temporal join (`JOIN dim FOR SYSTEM_TIME AS OF e.event_time`) keeps a version history of the table and joins each event with the version valid at its event time, using watermarks to know when it is safe. Kafka Streams has versioned key-value stores for the same purpose.

Example: a tax-rate table changes on 1 January. A sale made on 31 December at 23:59 but processed on 1 January must use last year's rate, so a temporal join on event time is required for correct invoices.

### Tradeoffs

- **Gains:** local lookups at memory or SSD speed, no load on the source database, scaling with stream partitions.
- **Pays:** state storage equal to the table (per task, if replicated); a bootstrap delay to load the table; stale results if the CDC stream lags.
- **Race:** if the stream event arrives before the table update it depends on, the enrichment uses the old value. Event-time temporal joins fix this by buffering, which adds latency.

### Proper Use Cases

- Enriching clickstream events with user tier and country for real-time dashboards.
- Adding product category and price to order-line events before aggregation.
- Fraud scoring: enrich card transactions with account risk profile and recent device fingerprint.
- Currency conversion of transactions using an exchange-rate table, with a temporal join on transaction time.
- IoT: attach device metadata (location, firmware version) to sensor readings.

### When Not to Use / Pitfalls

- Calling the source database synchronously from the operator; if unavoidable, use async I/O with caching, and accept nondeterminism.
- Joining against the latest value when reprocessing history and expecting historical correctness.
- Large tables replicated to every task (global tables) blow up memory; partition them instead.
- Starting the stream before the table bootstrap finishes, producing nulls for the first minutes.
- Missing tombstones: deletes in the table must remove entries from the local copy.

### Real-World Systems

Kafka Streams KStream-KTable and KStream-GlobalKTable joins, Flink SQL temporal joins and lookup joins, Spark Structured Streaming stream-static joins, ksqlDB, Materialize, RisingWave, Apache Beam side inputs.

### Related Patterns

- [Change Data Capture](#change-data-capture): keeps the local table current.
- [Broadcast Hash Joins](10-batch-processing.md#broadcast-hash-joins): the batch analogue.
- [Table-Table Joins](#table-table-joins): when both sides are changelogs.
- EIP: Content Enricher (see the `enterprise-integration-patterns` skill): the messaging formulation of enrichment.

---

## Table-Table Joins

> **Intent:** Join two changelog streams so that the processor maintains the materialised result of a join between two tables, emitting changes to the result whenever either input changes.

### Problem

Some derived views are joins of two continuously changing tables. Twitter's home timeline is the canonical example: a user's timeline is the set of tweets by everyone they follow. Computing it at read time (fan-out on read) means a large join per page load. Precomputing it (fan-out on write) means keeping a per-user cache current as tweets are posted and deleted and as follows are added and removed.

### How It Works

The processor consumes two streams: tweet events (send, delete) and follow events (follow, unfollow). It maintains state for both sides:

- the follower set for each user (from follow events), and
- the timeline cache for each user (the materialised join).

```
 tweets  (send/delete) ──► [author → followers] ──► insert/remove tweet in each follower's timeline
 follows (follow/unfollow) ──► update follower set; on follow, backfill recent tweets; on unfollow, remove
                                    ▼
                    timeline cache: user → [tweet ids]   (materialised view of  tweets ⨝ follows)
```

Rules:

1. User *u* sends tweet *t*: look up *u*'s followers and add *t* to each follower's timeline.
2. User deletes *t*: remove it from all those timelines.
3. User *a* starts following *u*: add *u*'s recent tweets to *a*'s timeline.
4. *a* unfollows *u*: remove *u*'s tweets from *a*'s timeline.

In relational terms, the view is `SELECT follows.follower_id, tweets.* FROM tweets JOIN follows ON follows.followee_id = tweets.sender_id`, and the processor performs **incremental view maintenance**: each input change is turned into a delta on the output. A table-table join is a stream processor maintaining a materialised view of a join query.

This generalises: any SQL view can in principle be maintained incrementally from changelogs. Kafka Streams KTable-KTable joins (including foreign-key joins), Flink SQL regular joins and incremental view maintenance engines such as Materialize, RisingWave and Feldera (based on the DBSP theory) do exactly this.

### Tradeoffs

- **Gains:** reads become cheap lookups of precomputed results; the view stays fresh within seconds.
- **Pays:** write amplification (a tweet by an account with 50 million followers turns into 50 million timeline inserts); state for both inputs and the output; complexity around deletes and retractions.
- Hybrid strategies split the difference: precompute for ordinary users, merge celebrity tweets at read time.

### Proper Use Cases

- Social feeds and timelines (follows ⨝ posts).
- Maintaining a denormalised "order with customer and shipping status" document in a search index from three source tables.
- Real-time inventory availability: stock levels ⨝ reservations ⨝ warehouse metadata, served to the storefront.
- Access-control materialisation: group memberships ⨝ resource permissions to answer "can user X read Y" with a lookup.
- Operational dashboards defined in SQL over CDC streams in Materialize or RisingWave.

### When Not to Use / Pitfalls

- Joins with extreme fan-out (celebrity problem) without a hybrid read-time strategy.
- Assuming outputs are final: table-table joins emit updates and retractions; downstream sinks must apply upserts and deletes, not just appends.
- Non-key or many-to-many joins can produce state much larger than either input.
- Ordering across the two input streams is not guaranteed; transient incorrect results can appear unless the engine provides consistent snapshots (Materialize's virtual timestamps aim for this).

### Real-World Systems

Kafka Streams KTable-KTable joins (and foreign-key joins), Flink SQL regular joins with changelog semantics, ksqlDB, Materialize, RisingWave, Feldera, ReadySet (incrementally maintained query caches in front of PostgreSQL and MySQL), Noria (research). Twitter's and others' timeline fan-out services implement this logic in custom code.

### Related Patterns

- [Fan-Out on Write vs Read](01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read): the timeline design choice.
- [Materialized Views and Data Cubes](03-storage-and-retrieval.md#materialized-views-and-data-cubes): what the join maintains.
- [Unbundling the Database](12-future-of-data-systems.md#unbundling-the-database): views maintained outside the database.
- [Write Path and Read Path](12-future-of-data-systems.md#write-path-and-read-path): precomputed joins move work to writes.

---

## Windowing

> **Intent:** Group an unbounded stream into finite, time-bounded buckets so that aggregations, joins and pattern matching have a defined scope.

### Problem

"How many errors occurred?" has no answer on an infinite stream; "how many errors occurred per minute?" does. Stream processing is used for two broad kinds of time-scoped computation, and both need windows:

- **Stream analytics:** rates, counts, averages and percentiles over time intervals, such as requests per second per endpoint, a 5-minute rolling average, or comparing this hour to the same hour last week. Probabilistic structures (HyperLogLog for distinct counts, t-digest for percentiles, Bloom filters for membership) keep state small.
- **Complex event processing (CEP):** searching for patterns of events, like a regular expression over a stream ("three failed logins followed by a success from a new country within 10 minutes"). CEP engines invert the database relationship: queries are stored long-term, and events flow past them.

### How It Works

Four standard window types:

```
 time ─────────────────────────────────────────────────►
 Tumbling (5m):  [00-05)[05-10)[10-15)            fixed, non-overlapping
 Hopping (5m/1m):[00-05)
                  [01-06)
                   [02-07)                         fixed length, overlapping
 Sliding (5m):   any events within 5m of each other (window per event / per pair)
 Session (gap 30m): [10:00 ... 10:22]   [11:05 ... 11:09]   bounded by inactivity
```

1. **Tumbling:** fixed length, every event belongs to exactly one window. A 1-minute tumbling window puts 10:03:39 into `[10:03:00, 10:04:00)`, computed by rounding the timestamp down.
2. **Hopping:** fixed length with a hop smaller than the length, so windows overlap and each event belongs to `length / hop` windows. A 5-minute window hopping every 1 minute smooths output. Implement it as 1-minute tumbling windows plus aggregation over the last five.
3. **Sliding:** contains all events within some interval of each other. Rather than fixed boundaries, the window moves with each event; implemented with a time-sorted buffer that evicts expired events. Useful for "any two events within 5 minutes."
4. **Session:** no fixed duration; groups events for a key that are separated by less than an inactivity gap. A user's events 10:00, 10:05, 10:22 form one session with a 30-minute gap; 11:05 starts a new one. Sessions merge when a late event bridges two of them.

Window state is kept per key per window and emitted when the window closes (according to the watermark; see [Event Time vs Processing Time](#event-time-vs-processing-time)) or incrementally via triggers, which allow early speculative results followed by refinements.

CEP engines compile patterns into state machines (NFA-based in Flink CEP); SQL standardises this as `MATCH_RECOGNIZE`.

### Tradeoffs

| Window | State per key | Output rate | Typical use |
|---|---|---|---|
| Tumbling | One window | One per period | Billing, per-minute metrics |
| Hopping | length/hop windows | One per hop | Smoothed dashboards, alerting |
| Sliding | Buffer of events | Per event | "Within N minutes" conditions |
| Session | One open session, mergeable | Per session end | User behaviour analytics |

Smaller windows give fresher results but noisier statistics; overlapping windows multiply state and output volume; session windows depend heavily on gap tuning and late data.

### Proper Use Cases

- Per-minute request counts and p99 latency per service for monitoring and alerting (tumbling).
- Smoothed fraud velocity features, such as card transactions in the last 10 minutes updated every minute (hopping).
- Detecting a temperature rising more than 5 degrees within 2 minutes on an industrial sensor (sliding or CEP).
- Web and app session analytics: session length, pages per session, conversion (session).
- CEP for security: impossible-travel logins or brute-force patterns.
- Usage-based billing aggregation per customer per hour (tumbling, event time).

### When Not to Use / Pitfalls

- Windowing by processing time and treating the result as a business metric; restarts and backlogs distort it.
- Huge numbers of overlapping hopping windows (a 24-hour window hopping every second) explode state; use pre-aggregation into small tumbling panes.
- Session windows without a maximum duration let bot sessions grow forever.
- Forgetting time zones and daylight saving in daily windows.
- Expecting exact distinct counts or percentiles at scale; use sketches and know their error bounds.

### Real-World Systems

Flink (tumbling, sliding/hopping, session, global windows; Flink CEP; `MATCH_RECOGNIZE`), Kafka Streams (tumbling, hopping, sliding, session windows), Spark Structured Streaming (`window`, `session_window`), Beam/Dataflow (fixed, sliding, sessions), Esper (CEP), Azure Stream Analytics, ksqlDB, Materialize and RisingWave (window table functions), Apache Druid and ClickHouse for windowed analytics at query time.

### Related Patterns

- [Event Time vs Processing Time](#event-time-vs-processing-time): which clock defines the window.
- [Stream-Stream Joins](#stream-stream-joins): windows bound join state.
- [Materialized Views and Data Cubes](03-storage-and-retrieval.md#materialized-views-and-data-cubes): windowed aggregates are continuously maintained cubes.
- [Percentile Latency](01-reliability-scalability-maintainability.md#percentile-latency): windowed percentiles are how latency SLOs are measured.
- EIP: Aggregator (see the `enterprise-integration-patterns` skill): windowed grouping with completion conditions.

---

## Event Time vs Processing Time

> **Intent:** Assign events to windows by when they actually happened (event time) rather than when the processor happened to see them, and use watermarks to decide when a window's results are complete enough to emit.

### Problem

Events are delayed by queues, network partitions, consumer restarts and mobile devices that go offline. If a processor windows by its own clock (processing time), any delay distorts results. Suppose a consumer is down for 10 minutes and then catches up on the backlog: a processing-time chart shows a dip to zero followed by a huge spike, though the real request rate was steady. Reprocessing historical data in processing time puts a month of events into a few minutes.

```
 real rate (event time):       ▅▅▅▅▅▅▅▅▅▅▅▅
 processing time, 10m outage:  ▅▅▅▅______█▅▅   (artificial dip and spike)
```

### How It Works

**Use event time.** Each event carries a timestamp of when it occurred, and windows are keyed by that timestamp.

**Watermarks and stragglers.** With event time you can never be certain all events for a window have arrived; a *straggler* could still be in transit. A **watermark** is a statement carried through the dataflow: "no more events with timestamp ≤ W are expected." It is typically computed as the maximum event time seen minus a bounded out-of-orderness (for example, 30 seconds), or provided by the source. When the watermark passes a window's end, the window fires.

Stragglers that arrive after the watermark have two options:

1. **Drop** them and count drops in a metric, alerting if the rate rises.
2. **Publish a correction:** keep window state for an *allowed lateness* period and emit an updated result, retracting the previous one. Downstream must handle updates.

Example: 1-minute tumbling windows, watermark = max event time − 10 s. Window `[10:00, 10:01)` fires when an event with time ≥ 10:01:10 is seen. An event stamped 10:00:58 arriving at processing time 10:01:20 is late; with 5 minutes of allowed lateness, the window re-emits a corrected count.

**Device clocks and the three-timestamp correction.** Events from phones are timestamped with the device clock, which may be wrong, deliberately set, or skewed by hours, and events can be buffered offline for days. To estimate true event time, log three timestamps:

1. When the event occurred, by the device clock (`t_event_device`).
2. When the event was sent to the server, by the device clock (`t_sent_device`).
3. When the server received it, by the server clock (`t_received_server`).

The difference between (3) and (2) estimates the device clock offset (ignoring network delay, which is small relative to typical skew). Apply it to (1): `t_event ≈ t_event_device + (t_received_server − t_sent_device)`.

Worked example: a phone's clock is 2 hours fast. A game event happens offline at device time 14:00. The phone reconnects and sends at device time 16:30; the server receives at server time 14:30:01. Offset ≈ 14:30:01 − 16:30 = −1:59:59. Corrected event time ≈ 14:00 − 1:59:59 ≈ 12:00:01, which is correct (the event happened about two and a half hours before receipt).

**Whose clock?** Batch jobs also deal with this, but there it is simpler: all data is present and there is no "now". Streaming makes the distinction unavoidable. The Google Dataflow model (MillWheel and the "Dataflow Model" paper) formalised event time, watermarks, triggers and accumulation modes, and Beam and Flink adopted it.

### Tradeoffs

| | Processing time | Event time with watermarks |
|---|---|---|
| Latency | Lowest; emit on wall clock | Waits for watermark plus lateness |
| Correctness under delay | Distorted | Correct (within lateness bound) |
| Reprocessing | Different results | Same results |
| Complexity | Low | Watermark tuning, late-data handling |

A tight watermark gives low latency and more dropped stragglers; a loose one gives completeness and higher latency and state.

### Proper Use Cases

- Mobile and IoT analytics where devices buffer events offline for hours or days.
- Usage-based billing, where every event must land in the correct billing hour regardless of delivery delay.
- Backfilling or replaying historical Kafka data and expecting the same windowed results as the live run.
- SLO reporting by request time across regions with variable ingestion delay.
- Use processing time for operational metrics about the pipeline itself (throughput, lag), where the processor's clock is the point.

### When Not to Use / Pitfalls

- An idle partition stalls the watermark (it is the minimum across inputs), so windows never fire; configure idleness detection.
- Trusting client timestamps blindly: devices may send times in the future or the 1970 epoch; clamp or correct them.
- Allowed lateness too large keeps huge window state alive.
- Assuming watermarks are guarantees; they are heuristics unless the source provides perfect ones.
- Mixing event-time windows with processing-time joins in the same pipeline produces confusing results.

### Real-World Systems

Apache Flink (watermark strategies, allowed lateness, side outputs for late data), Apache Beam/Google Cloud Dataflow (watermarks, triggers, accumulation modes), Spark Structured Streaming (`withWatermark`), Kafka Streams (stream time and grace periods), Materialize and RisingWave (watermarks for event-time windows), Google MillWheel.

### Related Patterns

- [Unreliable Clocks](08-trouble-with-distributed-systems.md#unreliable-clocks): why device and server clocks disagree.
- [Windowing](#windowing): watermarks decide when windows fire.
- [Stream-Table Joins](#stream-table-joins): temporal joins on event time.
- EIP: Resequencer (see the `enterprise-integration-patterns` skill): buffering out-of-order messages until gaps fill.

---

## Exactly-Once Stream Processing

> **Intent:** Ensure that, despite failures and retries, every input event affects the processor's state and outputs exactly once, so the visible results are the same as a failure-free run.

### Problem

In batch processing, a failed task is rerun and its partial output discarded, and only the final output becomes visible. A stream never finishes, so there is no point at which to "make output visible." If a processor crashes after updating state or writing to an external system but before committing its input offset, it reprocesses the event after restart, producing duplicate counts, double-sent emails or double-charged cards. If it commits first, a crash loses the event. The goal is often called *exactly-once* or more accurately *effectively-once*: messages may be processed more than once internally, but the visible effect is as if each were processed once.

### How It Works

**Microbatching.** Spark Streaming (and the default mode of Structured Streaming) breaks the stream into small batches (say, one second), and each batch is processed as a deterministic batch job whose output is committed atomically. A failure reruns the batch. Batch size trades latency against per-batch overhead. Microbatching implicitly gives tumbling processing-time windows, so other windowing must be layered on top.

**Checkpointing with barriers.** Flink periodically takes consistent distributed snapshots using a variant of the Chandy-Lamport algorithm:

```
 source ──[e5][e4][|B7|][e3][e2]──► operator ──► sink
              barrier 7 separates pre- and post-checkpoint events
```

1. The job manager injects a numbered **barrier** into each source stream, recording the source offsets.
2. When an operator has received barrier *n* on all its inputs (barrier alignment), it snapshots its state (asynchronously, to durable storage such as S3) and forwards the barrier.
3. When all sinks acknowledge barrier *n*, checkpoint *n* is complete.
4. On failure, every operator restores state from the last complete checkpoint and sources rewind to its offsets.

Unaligned checkpoints (Flink 1.11 and later) let barriers overtake buffered data, storing in-flight data in the snapshot, to keep checkpoints fast under backpressure.

Checkpoints make *internal* state exactly-once. Side effects in the outside world (a sent email) cannot be rolled back, so **sinks** need either transactions or idempotence.

**Atomic commit.** Make the state update, outputs and input offset commit happen atomically. Kafka transactions do this within Kafka:

- An **idempotent producer** gets a producer ID and attaches per-partition sequence numbers, so the broker discards retried duplicates.
- A **transactional producer** (identified by `transactional.id`, which fences zombie instances via an epoch) writes to several output partitions *and* commits consumer offsets (`sendOffsetsToTransaction`) in one transaction coordinated by a transaction coordinator using commit markers.
- Consumers with `isolation.level=read_committed` only see committed outputs.

Kafka Streams wraps this as `processing.guarantee=exactly_once_v2`. Flink's two-phase commit sinks pre-commit transactions at the barrier and commit when the checkpoint completes. Google Dataflow and VoltDB use similar internal transactional mechanisms. This is like [two-phase commit](09-consistency-and-consensus.md#two-phase-commit) but kept inside the stream framework rather than across heterogeneous systems.

**Idempotence.** Alternatively, make every write safe to apply more than once. Setting a key to a value is idempotent; incrementing a counter is not, but can be made so by storing the input offset with the write and skipping any write whose offset was already applied. For this to work, replays must occur in the same order, processing must be deterministic, and no other writer may update the same value concurrently. A zombie node that resumes after being declared dead must be fenced (see [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens)).

**Rebuilding state after failure.** State lives either in a remote store (slow per event), in local state replicated by writing a changelog topic (Kafka Streams), or in periodic snapshots to durable storage (Flink). Flink 2.0 introduced disaggregated state storage that keeps state primarily in object storage.

### Tradeoffs

| Mechanism | Latency | Covers external side effects | Cost |
|---|---|---|---|
| Microbatching | Batch interval (≥ hundreds of ms) | Only with transactional/idempotent sinks | Scheduling overhead |
| Checkpoint barriers | Low processing latency; output latency = checkpoint interval with 2PC sinks | With 2PC sinks | Snapshot I/O, alignment stalls |
| Kafka transactions | Commit interval | Only Kafka (and transaction-aware readers) | Coordinator overhead |
| Idempotent writes | Lowest | Yes, if the sink supports conditional writes | Design effort, offset storage |

### Proper Use Cases

- Billing and metering pipelines where double-counted usage means overcharging customers.
- Kafka-to-Kafka transformation and aggregation with Kafka Streams exactly-once v2.
- Flink jobs writing to Iceberg, Delta or a database with two-phase-commit or upsert sinks.
- Payment event processing where downstream writes are keyed by payment ID and applied idempotently.
- Real-time feature computation for ML where duplicated counts would skew features.

### When Not to Use / Pitfalls

- "Exactly-once" is not end-to-end by default; it covers the framework's state and transactional sinks only. An HTTP call to a payment API from inside an operator is still at-least-once unless it carries an idempotency key.
- `read_uncommitted` consumers see aborted output.
- Nondeterministic operators (wall clock, random, unordered iteration) break replay-based recovery.
- Long checkpoint intervals delay 2PC sink visibility; short ones increase overhead.
- If a cheap, idempotent at-least-once design will do (upserts by key), that is often simpler and faster than transactional machinery.

### Real-World Systems

Apache Flink (checkpoints, savepoints, two-phase-commit sinks), Kafka and Kafka Streams (idempotent producers, transactions, `exactly_once_v2`), Spark Structured Streaming (microbatches with checkpointed offsets and idempotent or transactional sinks), Google Cloud Dataflow (exactly-once by default via internal deduplication), Apache Beam, Materialize and RisingWave (consistent checkpointed dataflows), and Stripe-style idempotency keys at API boundaries.

### Related Patterns

- [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit): transactional sinks are a contained form of it.
- [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens): fencing zombie producers.
- [End-to-End Argument](12-future-of-data-systems.md#end-to-end-argument): exactly-once must ultimately be enforced end to end.
- [Dataflow Engines](10-batch-processing.md#dataflow-engines): lineage recomputation, the batch counterpart.
- EIP: Idempotent Receiver (see the `enterprise-integration-patterns` skill): idempotence at the consumer.

---

## Stream Processing Engines Compared

The concepts above are implemented with different emphases. This is a practical snapshot, not a ranking.

| Engine | Model | State and fault tolerance | Time semantics | Joins | Best fit | Watch out for |
|---|---|---|---|---|---|---|
| **Apache Flink** | True streaming dataflow (also batch); DataStream, Table/SQL APIs | Local RocksDB or heap state; Chandy-Lamport-style checkpoints and savepoints to object storage; disaggregated state in 2.x | Full event time, watermarks, allowed lateness, side outputs | Interval, windowed, regular, temporal and lookup joins; CEP | Large, stateful, low-latency pipelines; streaming SQL at scale | Operational complexity (state size, checkpoint tuning, upgrades with savepoints) |
| **Kafka Streams** | Library embedded in your JVM app; no cluster | RocksDB state stores backed by Kafka changelog topics; exactly-once via Kafka transactions | Stream time, grace periods, versioned stores | KStream-KStream windowed, KStream-KTable, KTable-KTable, foreign-key | Kafka-centric microservices that need stateful processing without a separate cluster | Kafka-only I/O; scaling capped by partitions; state restoration time on rebalance |
| **Spark Structured Streaming** | Microbatch by default (continuous mode experimental); DataFrame/SQL API shared with batch | Checkpointed offsets and state (RocksDB state store option) on durable storage | Event time with `withWatermark`; session windows | Stream-static and stream-stream joins with watermarks | Teams already on Spark/Databricks wanting one API for batch and streaming into Delta/Iceberg | Microbatch latency (typically seconds); more limited low-latency stateful patterns |
| **Materialize / RisingWave** | Streaming databases: define SQL materialised views, maintained incrementally (Materialize on Differential/Timely Dataflow; RisingWave with its own engine and S3-backed state) | Managed by the system; durable state on object storage; consistent results | Event-time windows and temporal filters | Arbitrary SQL joins maintained incrementally, including table-table | Real-time views over CDC streams expressed in plain SQL, served via the PostgreSQL wire protocol | Cost of keeping large joined state; less control over custom per-event logic |
| **Apache Beam** | Portable SDK (Java, Python, Go) implementing the Dataflow model; runs on Dataflow, Flink, Spark | Delegated to the runner (Dataflow is fully managed) | The reference model for event time, watermarks, triggers, accumulation | CoGroupByKey, side inputs, windowed joins | One codebase for batch and streaming, especially on Google Cloud Dataflow | Abstraction overhead; runner feature gaps; debugging through the portability layer |

Other notable engines: ksqlDB (SQL over Kafka Streams; Confluent's strategic emphasis has since shifted to managed Flink), Apache Samza (LinkedIn), Apache Storm (historical; at-least-once with acking), Arroyo and Feldera (newer incremental engines), and Bytewax (Python). In practice, Flink has become the default heavyweight engine, and managed Flink is offered by Confluent, AWS and others.

---

[← Back to Overview](00-overview.md)
