# Batch Processing

Online systems answer requests while a user waits; batch systems take a large, bounded input, run a job over all of it, and produce a derived output some minutes or hours later. The central question of this chapter is how to turn a pile of immutable input files into useful derived datasets (indexes, aggregates, recommendation models, key-value stores) at a scale where any machine can fail mid-job, without the programmer having to reason about that failure. The answer runs from Unix pipes through MapReduce to dataflow engines and graph processors, and the recurring ideas are the same throughout: immutable inputs, deterministic functions, explicit partitioning by key, and output that you can throw away and regenerate. Modern practice has moved the storage layer from HDFS to cloud object storage with lakehouse table formats (Iceberg, Delta Lake, Hudi) and moved much of the logic into SQL warehouses and dbt, but the join algorithms and fault-tolerance reasoning are unchanged.

**Patterns in this file:**

- [Unix Pipeline Philosophy](#unix-pipeline-philosophy)
- [MapReduce](#mapreduce)
- [Sort-Merge Joins](#sort-merge-joins)
- [Broadcast Hash Joins](#broadcast-hash-joins)
- [Partitioned Hash Joins](#partitioned-hash-joins)
- [Skew Handling](#skew-handling)
- [Immutable Batch Outputs](#immutable-batch-outputs)
- [Dataflow Engines](#dataflow-engines)
- [Bulk Synchronous Parallel Graph Processing](#bulk-synchronous-parallel-graph-processing)

---

## Unix Pipeline Philosophy

> **Intent:** Compose small, single-purpose programs over a uniform interface so that each stage reads an input stream, transforms it, and writes an output stream that the next stage can consume.

### Problem

Analytical questions such as "what are the five most-requested URLs on this web server?" show up constantly, and writing a bespoke program for each one is slow and error-prone. A bespoke program also tends to hold everything in memory: a Ruby or Python script that builds a hash map of URL to count works until the number of distinct URLs exceeds RAM, then it falls over. You want tools that can be recombined freely, that handle data larger than memory, and that let you inspect intermediate results while you iterate.

### How It Works

The canonical example is log analysis over an nginx access log, where the seventh whitespace-separated field is the request path:

```bash
cat /var/log/nginx/access.log |
  awk '{print $7}' |      # extract the URL
  sort             |      # bring identical URLs together
  uniq -c          |      # collapse runs into "count url"
  sort -r -n       |      # order by count, descending
  head -n 5               # keep the top five
```

Four design properties make this work:

1. **A uniform interface.** Every program reads and writes a sequence of bytes, by convention newline-delimited records. Because `awk` does not need to know who produced its input, any tool can be connected to any other.
2. **Separation of logic and wiring.** Programs read stdin and write stdout; the shell decides where those go. A program never hard-codes its input file or its consumer, which is a form of late binding (and a loose analogue of dependency injection).
3. **Immutable inputs and inspectable intermediates.** The log file is never modified. You can stop the pipeline at any stage, pipe into `less`, and rerun it as many times as you like, which makes experimentation cheap.
4. **Sorting as the scaling primitive.** `sort` is the clever part. GNU `sort` spills sorted runs to disk when the input exceeds memory and merges them (an external merge sort, the same idea as [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees)), and it can use several cores. The in-memory hash-map approach needs memory proportional to the number of distinct keys; the sort-based approach needs only sequential disk I/O, so it degrades gracefully.

```
 access.log ──► awk ──► sort ──► uniq -c ──► sort -rn ──► head
   (immutable)  map     group     reduce      order        limit
```

Read left to right, this is already a map, a shuffle (sort), and a reduce, all on one machine. MapReduce is essentially this pipeline distributed across thousands of machines.

### Tradeoffs

| Aspect | Unix pipeline | Custom program with in-memory hash map |
|---|---|---|
| Memory | Bounded; sort spills to disk | Proportional to distinct keys |
| Reuse | High; tools are generic | Low; one-off code |
| Structured data | Weak; text parsing is fragile | Strong; native types |
| Scale | One machine | One machine |
| Multiple inputs/outputs | Awkward (named pipes, `tee`) | Natural |

The main cost is that the uniform interface is untyped text. Fields are positional, escaping is ad hoc, and a field containing a space silently breaks `awk '{print $7}'`. Pipelines also run on a single host, so a 10 TB log is out of reach.

### Proper Use Cases

- Triage during an incident: counting status codes or top client IPs from a few gigabytes of logs on the affected host.
- One-off data cleanups such as deduplicating a CSV export with `sort -u` before loading it into a database.
- Prototyping the logic of a larger batch job on a sample, then porting the same map/sort/reduce shape to Spark.
- Build and CI glue: piping `jq`, `grep` and `sort` together to diff dependency manifests or test results.
- Small ETL on a laptop with modern single-node tools in the same spirit (DuckDB over Parquet files, `xsv`/`qsv`, `jq`), which often beat a cluster for inputs under a few hundred gigabytes.

### When Not to Use / Pitfalls

- Inputs larger than one machine's disk or patience; that is the point at which you need a distributed framework.
- Data with nested structure or embedded delimiters. Text parsing with `awk` and `cut` is a common source of silent corruption; use a schema-aware tool.
- Locale surprises: `sort` order depends on `LC_ALL`, so `LC_ALL=C sort` is often what you actually want for byte-wise grouping.
- Treating a pipeline that "works on my sample" as production code without error handling. By default a failing stage in the middle does not fail the pipeline (use `set -o pipefail`).

### Real-World Systems

GNU coreutils (`sort`, `uniq`, `cut`, `join`), `awk`, `jq`. DuckDB and Polars bring the same composable, out-of-core style to columnar data on a single node. Conceptually, Hadoop Streaming let you plug any Unix executable in as a mapper or reducer, making the lineage explicit.

### Related Patterns

- [MapReduce](#mapreduce): the same map, sort and reduce shape, distributed across a cluster.
- [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees): the external merge sort behind `sort` is the same mechanism.
- [Immutable Batch Outputs](#immutable-batch-outputs): pipelines never mutate their input, which is what makes reruns safe.
- EIP: Pipes and Filters (see the `enterprise-integration-patterns` skill): the messaging-world generalisation of the same composition idea.

---

## MapReduce

> **Intent:** Run a user-supplied map function and reduce function over files in a distributed filesystem, with the framework handling partitioning, sorting, data movement and retries.

### Problem

The Unix pipeline stops at one machine. Once the input is tens of terabytes you need hundreds of machines reading in parallel, which brings partial failure, data placement, network bottlenecks and coordination. Asking application developers to handle all of that for every job is unworkable. You need a programming model narrow enough that the framework can parallelise and recover it automatically.

### How It Works

**Storage: HDFS and shared-nothing.** MapReduce reads from and writes to a distributed filesystem such as HDFS, the open-source counterpart of the Google File System. HDFS is shared-nothing: each machine contributes its local disks, a DataNode daemon serves blocks, and a central NameNode keeps the metadata mapping file paths to block locations. Files are split into large blocks (128 MB by default) that are replicated (three copies by default) or, since Hadoop 3, erasure-coded (Reed-Solomon) for lower storage overhead. This differs from the NAS/SAN shared-disk approach because no special hardware is required, and because computation can be shipped to the machine that already holds the data.

**Execution.** A job has two user functions:

- `map(record) → [(k, v), ...]` is called once per input record and is stateless.
- `reduce(k, [v1, v2, ...]) → output` is called once per distinct key with an iterator over all of that key's values.

The framework does the rest:

```
 HDFS block 1 ─► Mapper 1 ─┐ hash(k) mod R        ┌─► Reducer 1 ─► part-00000
 HDFS block 2 ─► Mapper 2 ─┼──── shuffle ─────────┼─► Reducer 2 ─► part-00001
 HDFS block 3 ─► Mapper 3 ─┘ (sorted runs fetched)└─► Reducer 3 ─► part-00002
```

1. **Map phase.** The scheduler starts one map task per input block, preferring a node that holds a replica (data locality). The mapper's output is buffered in memory, partitioned by `hash(key) mod R` across R reducers, sorted within each partition, and spilled to local disk as sorted files.
2. **Shuffle.** When a mapper finishes, each reducer fetches its partition from every mapper over the network. This all-to-all transfer is the shuffle, and it is usually the most expensive step.
3. **Reduce phase.** The reducer merges the sorted runs (a merge sort again), so all values for one key arrive contiguously, and calls `reduce` once per key. Output is written to HDFS, one file per reducer, replicated like any other file.

**Workflows.** One MapReduce job does little, so real pipelines chain dozens of jobs, each reading the previous job's output directory. Schedulers such as Oozie, Azkaban, Luigi and later Airflow manage the dependency graph. A job's output becomes visible only when the job completes successfully.

**Fault tolerance.** Because map and reduce are deterministic and inputs are immutable, a failed task is simply rerun, and its partial output is discarded. Google designed for this because its batch jobs ran at low priority on shared clusters and were preempted often. At that preemption rate, retrying a task was cheaper than making it robust.

Worked example: counting page views per URL over 1 TB of logs with 8,000 blocks of 128 MB yields 8,000 map tasks. With 200 reducers, each mapper writes 200 sorted partitions; each reducer fetches 8,000 small files, merges them, and emits about 1/200 of the URL counts.

### Tradeoffs

- **Throughput over latency.** Jobs take minutes at best because of task startup, materialisation to disk and the full sort.
- **Forced materialisation.** Every job writes its complete output to replicated HDFS, even when the next job will read it once and delete it.
- **Mandatory sort.** Sorting happens whether or not the reducer needs ordered input.
- **Simple recovery.** Task-level retry is the payoff: no checkpoint protocol, no distributed transactions.
- **Low-level API.** Joins, filters and aggregations are all hand-written, which led to Pig, Hive and Cascading.

### Proper Use Cases

- Understanding the execution model behind any modern shuffle-based engine (Spark stages, BigQuery's shuffle tier, Snowflake joins).
- Legacy Hadoop estates still running nightly Hive-on-MapReduce ETL that must be maintained or migrated.
- Very large, embarrassingly parallel transforms where throughput matters and latency does not, such as re-encoding a petabyte archive.
- Teaching and reasoning about data movement costs: any GROUP BY or JOIN on a non-partition key implies a shuffle.
- Batch jobs on preemptible or spot capacity, where cheap task-level retries are worth the materialisation cost.

### When Not to Use / Pitfalls

- Iterative algorithms (machine learning, graph traversal) that would reread and rewrite the full dataset per iteration; use a dataflow engine or BSP system.
- Interactive analytics; a column store or MPP warehouse answers in seconds.
- Nondeterministic map or reduce functions (random numbers, wall-clock time, unordered hash-map iteration) break retry semantics, because a rerun produces different output from the original attempt.
- Side effects inside tasks, such as calling an external API per record: retries duplicate the calls.
- Many small files: HDFS keeps per-file metadata in NameNode memory, so millions of tiny files hurt.

### Real-World Systems

Google MapReduce and GFS (the 2004 and 2003 papers), Hadoop MapReduce with HDFS and YARN, Amazon EMR. Hadoop MapReduce is now largely legacy: Spark replaced it as the execution engine, and S3, GCS or ADLS replaced HDFS in most cloud deployments, with object storage giving durability without a NameNode. The shuffle survives everywhere, including Spark's external shuffle service, Google Dataflow's shuffle service and Snowflake's distributed join.

### Related Patterns

- [Unix Pipeline Philosophy](#unix-pipeline-philosophy): the single-machine ancestor.
- [Sort-Merge Joins](#sort-merge-joins): the main join algorithm the shuffle enables.
- [Dataflow Engines](#dataflow-engines): remove forced materialisation and unnecessary sorts.
- [Hash Partitioning](06-partitioning.md#hash-partitioning): the shuffle is hash partitioning applied to intermediate data.
- [Fault Tolerance](01-reliability-scalability-maintainability.md#fault-tolerance): task retry is the batch form of tolerating faults.

---

## Sort-Merge Joins

> **Intent:** Join two large datasets by partitioning and sorting both on the join key so that matching records arrive together at the same reducer, which then merges them in a single streaming pass.

### Problem

A batch job often needs to combine a large event log with a reference dataset, for example user activity events (who clicked what) with user profiles (date of birth, country). The naive approach of querying the profile database once per event is hopeless: millions of random-access network round trips, a production database hammered by analytics traffic, and nondeterministic results because the database changes while the job runs. Neither dataset fits in memory, so a simple hash join is not an option.

### How It Works

**Reduce-side sort-merge join.** Take a copy of the profile database (from a nightly dump or a [change data capture](11-stream-processing.md#change-data-capture) stream) into the distributed filesystem next to the event log. Then run one job with two sets of mappers:

```
 Activity events (user_id, url, ts) ─► Mapper A: emit (user_id, event)
 User profiles   (user_id, dob)     ─► Mapper B: emit (user_id, profile)
                      │
          shuffle: partition by hash(user_id), sort by (user_id, tag)
                      ▼
 Reducer receives for user 104:  [profile(dob=1989), event(/a), event(/b), event(/c)]
                      ▼
 emit (url=/a, age=37), (url=/b, age=37), (url=/c, age=37)
```

The key detail is a **secondary sort**: the composite sort key is `(user_id, source_tag)`, arranged so the profile record sorts before that user's events. The reducer then reads the one profile record into a local variable and streams the events, emitting joined records without buffering more than one record per input. Memory use is constant regardless of how many events a user has. A downstream job can then group by `(url, age_bucket)` to compute, say, which pages are popular with which age groups.

This pattern also does `GROUP BY`: sessionisation (gather each user's events, sort by timestamp, cut sessions at 30-minute gaps) is the same shuffle with a different reducer.

**Map-side merge join.** If both inputs are already partitioned the same way *and* sorted by the join key, typically because both were produced by earlier jobs with the same reducer count and key, the join needs no shuffle. Each mapper opens partition *i* of both inputs and merges them sequentially, exactly as a reducer would. Hive calls this a sort-merge-bucket (SMB) join.

### Tradeoffs

| | Reduce-side sort-merge | Map-side merge | Broadcast hash |
|---|---|---|---|
| Assumptions about inputs | None | Co-partitioned and sorted | One side fits in memory |
| Shuffle | Both inputs | None | None |
| Memory | Constant per reducer | Constant | Size of small side |
| Robustness | Highest | Depends on layout metadata | Fails if small side grows |

The reduce-side join is the general fallback: it works for any sizes and any layout, at the cost of sorting and shuffling both inputs across the network. The map-side merge join is much cheaper but couples the job to how upstream datasets were written.

### Proper Use Cases

- Joining a day of clickstream events (billions of rows) with a full user dimension table (hundreds of millions of rows) where neither fits in executor memory.
- Sessionising web or app events per user, which is a group-by on user ID followed by a time-ordered scan.
- Building a customer 360 view by joining orders, support tickets and marketing touches by customer ID.
- Joining two large fact tables already bucketed and sorted on the same key in Hive or Iceberg, using a map-side merge to skip the shuffle.
- Deduplicating a large dataset by a natural key: sort by key, keep the first record per key.

### When Not to Use / Pitfalls

- One input is small; a [broadcast hash join](#broadcast-hash-joins) avoids shuffling the big side entirely.
- Heavily skewed keys (a celebrity user with 50 million events) make one reducer take hours; see [Skew Handling](#skew-handling).
- Getting the secondary sort wrong so that events arrive before the profile forces buffering and can run out of memory.
- Assuming a map-side merge is valid when the two inputs were written with different partition counts or hash functions; you get silently wrong results unless the engine checks the layout metadata.
- Joining against a live database instead of a snapshot makes the job nondeterministic.

### Real-World Systems

Hadoop MapReduce, Pig and Hive (common join, SMB join). Spark SQL uses `SortMergeJoin` as the default strategy for large equi-joins. Most MPP warehouses (Redshift, Snowflake, BigQuery, Trino) pick between sort-merge and hash joins in the optimizer, and Iceberg-based layouts in Spark can enable storage-partitioned joins that avoid the shuffle.

### Related Patterns

- [MapReduce](#mapreduce): provides the shuffle and sort that this join relies on.
- [Partitioned Hash Joins](#partitioned-hash-joins): the other co-partitioned, map-side variant.
- [Skew Handling](#skew-handling): sort-merge joins are the ones most hurt by hot keys.
- [Stream-Table Joins](11-stream-processing.md#stream-table-joins): the streaming analogue of enriching events with a profile table.
- [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees): the same merge of sorted runs.

---

## Broadcast Hash Joins

> **Intent:** Join a large input with a small one by loading the small input into an in-memory hash table on every worker, so the large input is scanned once with no shuffle.

### Problem

A reduce-side join shuffles and sorts both inputs. When one input is a 50 MB dimension table (country codes, product categories, a currency rate table) and the other is a 5 TB fact table, shuffling 5 TB to meet 50 MB is enormously wasteful. You want the small side to travel to the data, not the other way round.

### How It Works

1. The framework distributes the small input to every task (via distributed cache, broadcast variable, or each mapper reading it from the filesystem).
2. Each map task builds an in-memory hash table keyed on the join key.
3. Each map task then streams its block of the large input, probes the hash table for each record, and emits joined output.

```
           small: countries (250 rows) ──broadcast──┐
                                                    ▼
 large block 1 ─► [hash table] probe ─► joined part 1
 large block 2 ─► [hash table] probe ─► joined part 2
 large block 3 ─► [hash table] probe ─► joined part 3
```

There is no reduce phase and no sort. Output partitioning follows the large input's partitioning.

Worked example: 2 TB of transactions in 16,000 blocks joined with a 20 MB merchant table. A reduce-side join would move roughly 2 TB across the network. A broadcast join moves 20 MB × number of executors; with 400 executors that is 8 GB, and the 2 TB is read locally.

A variant keeps the small input in a read-only on-disk index (for example a local key-value file) rather than RAM; the hot parts stay in the OS page cache, so lookups are nearly as fast.

### Tradeoffs

- **Pays:** memory on every worker equal to the small side, plus the broadcast cost (which grows with the number of executors).
- **Saves:** the entire shuffle and sort of the large side, usually the dominant cost.
- **Risk:** if the "small" side grows past executor memory, the job fails with out-of-memory errors or the driver chokes on collecting it.
- Outer joins are restricted: a broadcast join naturally supports inner and left-outer joins with the large side as the left input, but a full outer join needs to know which small-side rows matched anywhere, which requires extra coordination.

### Proper Use Cases

- Enriching a large event table with a small dimension such as country, currency, device model or product category.
- Applying a blocklist or allowlist (fraud-flagged card BINs, banned IP ranges) to billions of records.
- Star-schema queries in a warehouse where a fact table is joined with several small dimension tables after filtering.
- Joining against a filtered dimension, for example only the 5,000 SKUs on promotion this week, even when the full dimension is large.
- Map-side lookups of reference data in Spark Structured Streaming micro-batches.

### When Not to Use / Pitfalls

- Statistics that lie: an optimizer that thinks a table is 5 MB because stats are stale may broadcast a 5 GB table. Keep statistics fresh or rely on runtime adaptivity.
- Do not raise the broadcast threshold to gigabytes to avoid shuffles; driver and executor memory pressure and broadcast time will make the job worse.
- A small side that is small today but grows linearly (a "users" table at a startup) will eventually break the job.
- Full outer joins with the large side on the wrong side do not fit the pattern.

### Real-World Systems

Pig calls it a replicated join and Hive a MapJoin. Spark SQL uses `BroadcastHashJoin` automatically below `spark.sql.autoBroadcastJoinThreshold` (10 MB by default), honours `/*+ BROADCAST(t) */` hints, and with Adaptive Query Execution can switch a planned sort-merge join to a broadcast join at runtime once it sees actual sizes. Trino, Presto, Snowflake, BigQuery, Redshift (`DS_BCAST_INNER`) and Databricks Photon all implement broadcast joins.

### Related Patterns

- [Partitioned Hash Joins](#partitioned-hash-joins): when neither side fits in memory but both are partitioned the same way.
- [Sort-Merge Joins](#sort-merge-joins): the general fallback.
- [Skew Handling](#skew-handling): broadcasting the small side of a hot key is a core skew technique.
- [Stream-Table Joins](11-stream-processing.md#stream-table-joins): the streaming version keeps a local copy of the table for the same reason.

---

## Partitioned Hash Joins

> **Intent:** When both inputs are partitioned identically on the join key, join each pair of matching partitions independently with a per-partition hash table, avoiding a full shuffle.

### Problem

A broadcast join needs the small side to fit in memory on every worker. Often neither side is small: a 400 GB user table and a 3 TB orders table. A reduce-side sort-merge join works but shuffles and sorts both. If the data was already laid out sensibly, you should be able to exploit that layout.

### How It Works

If both inputs were written with the same number of partitions, by the same key, using the same hash function, then every record with key *k* is in partition `hash(k) mod N` of *both* inputs. So partition *i* of A only ever joins partition *i* of B:

```
 users   bucket 0 ┐            orders bucket 0 ┐
                  ├─► task 0: build hash(users_0), probe orders_0
 users   bucket 1 ┐            orders bucket 1 ┐
                  ├─► task 1: build hash(users_1), probe orders_1
   ...                              ...
 users   bucket 31┐            orders bucket 31┐
                  └─► task 31
```

Each task loads one partition of the smaller side into a hash table (400 GB / 32 = 12.5 GB is still too big, so in practice you choose more buckets, say 512, giving about 780 MB) and streams the matching partition of the larger side. No data crosses the network beyond reading the files.

If the partitions are also sorted by key, the task can use a streaming merge instead of a hash table; that is the map-side merge join described under [Sort-Merge Joins](#sort-merge-joins).

The prerequisite is layout metadata: the engine must know that both tables are bucketed on the same column into the same number of buckets with a compatible hash function. Hive stores this as bucketing metadata in the metastore; Iceberg expresses it as a partition spec with a `bucket(N, col)` transform.

Bucket counts that are multiples of one another (256 and 512) can still be joined: bucket *i* of the 256-way table matches buckets *i* and *i+256* of the other, provided the hash function is the same.

### Tradeoffs

- **Pays:** upfront cost and rigidity at write time. Every producer must agree on key, bucket count and hash function, and a bad bucket count is expensive to change because it requires rewriting the table.
- **Saves:** the shuffle on every subsequent join, which pays off when the same large tables are joined repeatedly.
- **Memory:** bounded by the largest partition of the build side, not the whole table.
- **Interop risk:** different engines (Hive, Spark, Trino) historically used different bucket hash functions, so a layout written by one was not guaranteed to be usable as bucketed by another.

### Proper Use Cases

- Two large tables joined every night on the same key, such as `orders` and `order_items` both bucketed by `order_id`.
- Data products where a central team controls the layout of core entity tables (customers, accounts) and many downstream jobs join on that entity's key.
- Incremental pipelines that join today's partition of events with a bucketed snapshot of the user table, keeping per-task memory predictable.
- Iceberg tables in Spark using storage-partitioned joins, where both sides use the same `bucket(N, key)` transform.
- Large self-joins (for example, pairing each session with the previous one per user) on a table bucketed by user ID.

### When Not to Use / Pitfalls

- Ad hoc joins on columns other than the bucketing key gain nothing.
- Too few buckets make each partition too large for memory; too many produce small-file problems.
- Skew still applies: if one bucket holds a hot key, that task becomes the straggler.
- Silently wrong results if the engine trusts stale or incorrect bucketing metadata, for example after someone appended unbucketed files.

### Real-World Systems

Hive bucketed map joins and SMB joins, Spark bucketed tables (`bucketBy`) and storage-partitioned joins on Iceberg (Spark 3.3 and later), Trino's co-located joins on bucketed Hive and Iceberg tables. Distributed SQL warehouses achieve the same effect with distribution keys: Redshift `DISTKEY`, Greenplum `DISTRIBUTED BY`, and Citus co-located distributed tables.

### Related Patterns

- [Broadcast Hash Joins](#broadcast-hash-joins): when one side is small enough to replicate.
- [Sort-Merge Joins](#sort-merge-joins): the map-side merge join is the sorted sibling.
- [Hash Partitioning](06-partitioning.md#hash-partitioning): the same partitioning function must be used on both sides.
- [Immutable Batch Outputs](#immutable-batch-outputs): bucketed layouts are a property of how outputs are written.

---

## Skew Handling

> **Intent:** Prevent a small number of very hot keys from turning one task into a straggler that dominates job runtime.

### Problem

Partitioning by key assumes keys are roughly uniformly loaded. Real data is not. A celebrity with 100 million followers, a "null" country code on 30% of records, or a single bot generating half the traffic all hash to one reducer. Since a stage cannot finish until its slowest task finishes, a job with 999 tasks finishing in 2 minutes and one task taking 3 hours takes 3 hours. That task may also spill to disk repeatedly or run out of memory. In the social graph literature these hot keys are called *linchpin objects*.

### How It Works

**Detect the hot keys.** Either sample the input before the join (Pig), declare them in metadata (Hive), or measure partition sizes at runtime after the shuffle map stage (Spark AQE).

**Pig skewed join.** Pig first runs a sampling job to find which keys are hot. In the join, records for a hot key from one input are sent to one of several reducers chosen at random, and records for that key from the *other* input are replicated to all of those reducers. The work for the hot key is spread over *k* reducers at the cost of copying the smaller side's records *k* times. Crunch's sharded join is the same idea but asks you to name the hot keys.

```
 hot key "u42": 90M events, 1 profile
   events  ──random──► R1, R2, R3, R4     (22.5M each)
   profile ──replicate─► R1, R2, R3, R4   (1 row each)
```

**Hive skewed join.** Hot keys are declared in table metadata (`SKEWED BY (col) ON (values)`), and Hive can store those values in separate files. At query time, with skew-join optimization enabled (`hive.optimize.skewjoin`), Hive processes hot keys separately using a map-side join and the remaining keys with an ordinary join, then unions the results.

**Two-stage aggregation for GROUP BY.** For aggregation the fix is to salt the key: stage one groups by `(key, random(0..N))` and produces partial aggregates; stage two groups by `key` and combines N partials per key. This works for any associative aggregate (sum, count, max, HyperLogLog sketches) and is what map-side combiners do in MapReduce.

**Spark Adaptive Query Execution (AQE).** Since Spark 3.0 (enabled by default since 3.2), AQE uses statistics from completed shuffle map stages to re-plan the rest of the query. Its skew-join optimization detects partitions much larger than the median (by default, more than five times the median and over 256 MB) and splits them into smaller sub-partitions, replicating the matching partition of the other side to each. AQE also coalesces many tiny partitions and can convert a sort-merge join to a broadcast join when one side turns out to be small.

### Tradeoffs

| Technique | Requires | Cost |
|---|---|---|
| Sampling (Pig) | Extra pre-pass over data | One additional job |
| Declared hot keys (Hive, Crunch) | Human knowledge, kept up to date | Stale metadata misses new hot keys |
| Salting (two-stage aggregate) | Associative aggregate | Extra shuffle stage |
| Runtime splitting (AQE) | Shuffle statistics | Replication of the other side's partition |

All approaches trade extra data movement or an extra pass for bounded per-task work.

### Proper Use Cases

- Joining clickstream with users where a handful of accounts (bots, internal test accounts, celebrities) produce disproportionate events.
- Group-bys on columns with a dominant default value, such as `country = 'unknown'` or `campaign_id IS NULL`.
- Social graph jobs that compute per-user features where follower counts follow a power law.
- Marketplace analytics where one mega-merchant accounts for a large share of orders.
- Any Spark job whose UI shows one task with 50 times the median input size in a stage.

### When Not to Use / Pitfalls

- Salting a non-associative aggregate (exact median, distinct count without a sketch) gives wrong results.
- Many skewed joins are actually data-quality bugs: millions of null join keys should usually be filtered out before the join, not distributed cleverly.
- Replicating the "small" side of a hot key across too many reducers can cost more than the skew did.
- Relying on AQE when the skew is inside a single key in an aggregation rather than in a join; AQE's skew-join splitting does not help a skewed `GROUP BY`.

### Real-World Systems

Apache Pig (`USING 'skewed'`), Apache Crunch sharded join, Hive skewed tables and `hive.optimize.skewjoin`, Spark AQE (`spark.sql.adaptive.skewJoin.enabled`), Databricks skew hints, Flink's two-phase local/global aggregation for streaming group-bys, and Google BigQuery's dynamic repartitioning.

### Related Patterns

- [Hot Spot Mitigation](06-partitioning.md#hot-spot-mitigation): the same problem in online partitioned databases, with the same key-salting fix.
- [Sort-Merge Joins](#sort-merge-joins): the join type most sensitive to skew.
- [Broadcast Hash Joins](#broadcast-hash-joins): skew handling broadcasts the small side for hot keys only.
- [Percentile Latency](01-reliability-scalability-maintainability.md#percentile-latency): stragglers are tail latency at the task level.

---

## Immutable Batch Outputs

> **Intent:** Have batch jobs write complete, new output datasets (indexes, key-value files, tables) that are atomically swapped in, rather than mutating live systems record by record.

### Problem

The point of a batch job is usually a derived artifact that serves traffic: a search index, a recommendation lookup table, a feature store, a reporting table. The obvious approach is to have each mapper or reducer write directly to the production database. That approach breaks badly: a network round trip per record throttles the job, thousands of parallel tasks can overwhelm the database and degrade online traffic, a failed task leaves partial writes visible, and a retried task writes duplicates. It also destroys the "all or nothing" property that makes batch jobs easy to reason about.

### How It Works

**Build the artifact in the batch job, then swap.** Treat the output as an immutable file set:

```
 input ─► batch job v42 ─► /indexes/products/v42/part-*  (immutable)
                                     │
                        atomic pointer swap: current → v42
                                     │
 servers ─────────── load v42 files, keep v41 for rollback
```

- **Search indexes.** Google's original use of MapReduce was building its web search index. Mappers partition documents, each reducer builds a Lucene-style index segment for its partition (a term dictionary pointing to postings lists), and writes immutable files. Since index files never change, serving nodes can memory-map them. A full rebuild is simple; incremental indexing appends new segments and merges them in the background, which is just LSM compaction.
- **Key-value stores.** The job writes database files in the serving store's native format, sorted by key, and the store bulk-loads them. Voldemort's read-only stores, Terrapin (Pinterest), ElephantDB, and HBase bulk loading via HFiles all follow this route. Loading is a file move and an index open, not millions of individual writes.
- **Tables.** In a lakehouse, a job writes new Parquet files and then commits a new snapshot of the table's metadata in one atomic operation. Readers see either the old snapshot or the new one, never a mixture.

This gives **human fault tolerance**: if a bug produces a bad output, you point readers back at the previous version and rerun the job with fixed code. Compare an online database, where a bad deploy that corrupts rows cannot be undone by redeploying the old code. It also supports a principle of **minimising irreversibility**, which makes teams faster because mistakes are cheap.

**The modern lakehouse version.** Apache Iceberg, Delta Lake and Apache Hudi store data as immutable Parquet or ORC files on S3, GCS or ADLS, plus a transaction log or metadata tree recording which files make up each snapshot. Commits use an atomic compare-and-swap on a catalog pointer (Iceberg via a catalog such as a REST catalog, Glue, Nessie or Polaris) or an atomic log append (Delta). You get time travel (`SELECT ... AS OF VERSION 41`), rollback, and concurrent readers for free. Snapshot expiry and compaction are the garbage collection.

**dbt and SQL warehouses.** Much batch work today is SQL `SELECT` statements run by dbt in Snowflake, BigQuery, Databricks or Redshift. A dbt model materialised as a table is a full rebuild with an atomic swap (create a temporary relation, then rename), which is precisely this pattern, expressed declaratively. Incremental models trade some of that simplicity for cost by merging only new partitions.

### Tradeoffs

- **Pays:** storage for multiple versions; latency, since outputs are as fresh as the last run (hours, typically); full rebuild cost if you do not implement incremental builds.
- **Gains:** atomic visibility, trivial retries, rollback, no load on online databases during the build, and reproducibility from inputs plus code.
- Incremental merge (`MERGE INTO`, Hudi upserts) recovers freshness and cost but reintroduces mutation, and with it concurrency conflicts and the need for compaction.

### Proper Use Cases

- Nightly rebuild of an e-commerce product search index from the catalog, swapped into Elasticsearch or OpenSearch via an index alias.
- Generating per-user recommendations in Spark and bulk-loading them into a read-only key-value store that serving reads at low latency.
- Feature engineering for ML: daily feature snapshots written as Iceberg tables so training can time-travel to the exact features available at a past date.
- dbt pipelines that rebuild reporting marts in Snowflake every hour with atomic swaps so dashboards never see half-built tables.
- Regulatory reports that must be reproducible: retain the input snapshot IDs and code version that produced each output.
- Backfilling a corrected metric by rerunning a job over historical partitions and swapping in the new output.

### When Not to Use / Pitfalls

- Data that must be fresh within seconds; use [stream processing](11-stream-processing.md#change-data-capture) to maintain derived state continuously.
- Writing to the production OLTP database from inside batch tasks, which is the anti-pattern this pattern exists to avoid.
- Forgetting snapshot expiry and file compaction in a lakehouse: metadata and small files grow until planning becomes slow.
- Concurrent writers to the same Iceberg or Delta table are optimistic; heavy concurrent `MERGE` jobs will conflict and retry.
- Deletion requirements (GDPR erasure) conflict with immutable history; you need explicit rewrite and expiry procedures.

### Real-World Systems

Lucene/Solr/Elasticsearch index segments and index aliases, Voldemort read-only stores, HBase bulk load, Terrapin, Apache Iceberg, Delta Lake, Apache Hudi, dbt, Snowflake zero-copy clones and time travel, BigQuery table snapshots, AWS S3 Tables.

### Related Patterns

- [Materialized Views and Data Cubes](03-storage-and-retrieval.md#materialized-views-and-data-cubes): batch outputs are materialised views that are rebuilt rather than maintained.
- [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees): immutable sorted files plus merging, the same design.
- [Kappa Architecture](12-future-of-data-systems.md#kappa-architecture): reprocessing into a new output and switching readers over.
- [Write Path and Read Path](12-future-of-data-systems.md#write-path-and-read-path): batch outputs move work to the write path.

---

## Dataflow Engines

> **Intent:** Express a whole multi-stage job as a single directed acyclic graph of operators, so the engine can pipeline data between stages, skip unnecessary sorts and materialisation, and recover from failures by recomputation.

### Problem

A realistic MapReduce workflow is 50 chained jobs, each writing its full output to replicated HDFS so the next can read it. That materialisation is mostly wasted, since intermediate state is read once and deleted. Every job also waits for the previous job to finish completely, so a single straggler stalls the pipeline, mappers often just reread what a reducer wrote, and every reduce stage pays for a sort whether it needs one or not. Iterative algorithms make all of this worse.

### How It Works

Spark, Apache Tez and Apache Flink model a job as a DAG of **operators** connected by edges that describe how data moves between them:

- **Repartition and sort** (MapReduce's shuffle).
- **Repartition without sort**, for hash joins and aggregations that do not need order.
- **Broadcast**, for the small side of a join.
- **One-to-one / forward**, so a filter can feed a map in the same task with no network hop.

```mermaid
flowchart LR
  A[read events] --> B[filter] --> C[map: extract key]
  D[read users] --> E[broadcast]
  C --> F[hash join]
  E --> F
  F --> G[shuffle by country] --> H[aggregate] --> I[write Iceberg]
```

Advantages over chained MapReduce:

1. Sorts happen only where an operator needs them.
2. Operators connected by one-to-one edges are fused into a single task (Spark calls a run of fused operators a stage), eliminating needless map tasks.
3. Intermediate state stays in memory or on local disk instead of replicated distributed storage.
4. Downstream operators can start as soon as upstream output is available (pipelining).
5. The scheduler sees the whole graph, so it can place consumers next to producers.
6. Executors are long-lived (JVMs reused), reducing startup overhead.

**Fault tolerance by recomputation.** Without materialised intermediates, a lost partition must be regenerated. Spark tracks **lineage**: each resilient distributed dataset (RDD) or DataFrame partition records the parent partitions and transformation that produced it, so a lost partition is recomputed from its ancestors. Flink checkpoints operator state instead. Recomputation requires **determinism**: if an operator's output depends on hash-map iteration order, random numbers or the clock, a recomputed partition may differ from what downstream operators already consumed, and the only safe fix is to also kill and rerun the downstream tasks. Where recomputation would be expensive (a large shuffle, or many iterations), you checkpoint or cache the intermediate explicitly.

Some operators still force materialisation: a sort cannot emit anything until all input has arrived.

**High-level APIs and declarative optimizers.** Writing raw map and reduce functions was tedious, so Pig, Hive, Cascading, Crunch and FlumeJava added relational-style operators on top of MapReduce, then moved to Tez and Spark as backends. Spark SQL and DataFrames go further: because the program is declarative, the Catalyst optimizer can reorder joins, push filters and projections down into Parquet scans (reading only the needed columns and row groups), choose between broadcast, shuffled hash and sort-merge joins using cost estimates, and generate code for whole stages. Vectorised, columnar execution engines (Databricks Photon, Velox, DataFusion through Apache Comet, Gluten) now replace row-at-a-time JVM execution under the same APIs. The result is that batch processing increasingly looks like an MPP database while keeping the ability to run arbitrary code (UDFs, ML libraries) inside the dataflow.

**Where it went.** Today the dominant shape is SQL or DataFrame code running on Spark, Flink, Trino or a cloud warehouse, reading and writing lakehouse tables on object storage, orchestrated by Airflow, Dagster or dbt. Separation of storage and compute (S3 plus ephemeral clusters or serverless warehouses) has replaced the Hadoop model of co-locating compute with HDFS disks.

### Tradeoffs

| | Chained MapReduce | Dataflow engine |
|---|---|---|
| Intermediate state | Replicated on HDFS | Memory/local disk |
| Recovery | Rerun failed task from materialised input | Recompute from lineage or checkpoint |
| Latency | High (minutes per stage) | Lower (seconds) |
| Sort | Always | Only when required |
| Determinism required | For retries | For lineage recomputation, more strictly |

You trade cheap, simple recovery for speed. A failure late in a long lineage chain can trigger expensive recomputation, and memory pressure becomes a new failure mode.

### Proper Use Cases

- Multi-stage ETL in Spark that joins several sources, aggregates and writes Iceberg tables in one job.
- Iterative ML feature computation and model training where datasets are cached in memory across iterations.
- Large backfills expressed as Spark SQL over years of partitioned event data.
- Unified batch and streaming pipelines in Flink or Beam where the same operator graph runs over bounded and unbounded inputs.
- Interactive, ad hoc exploration on data-lake files via Trino or Spark SQL notebooks.

### When Not to Use / Pitfalls

- UDFs written in Python without Arrow vectorisation can dominate runtime and block the optimizer's pushdowns.
- Calling `collect()` to the driver on large data.
- Long lineage chains in iterative jobs cause slow recovery and stack overflows during planning; checkpoint periodically.
- Nondeterministic operations (`rand()` without a seed, `monotonically_increasing_id()` used as a key, `now()`) produce different results on recomputation.
- For datasets under a few hundred gigabytes, a single-node engine (DuckDB, Polars) or a warehouse query is usually faster and much cheaper.

### Real-World Systems

Apache Spark (RDDs, DataFrames, Catalyst, AQE), Apache Tez (Hive and Pig backend), Apache Flink (batch and streaming in one runtime), Google Cloud Dataflow/Apache Beam, Trino and Presto, Databricks Photon, Snowflake and BigQuery, which are internally distributed dataflow engines with a SQL interface.

### Related Patterns

- [MapReduce](#mapreduce): the predecessor whose limitations dataflow engines fix.
- [Declarative Queries](02-data-models-and-query-languages.md#declarative-queries): why high-level APIs allow optimization.
- [Column-Oriented Storage](03-storage-and-retrieval.md#column-oriented-storage): Parquet and vectorised execution underpin modern engines.
- [Exactly-Once Stream Processing](11-stream-processing.md#exactly-once-stream-processing): Flink's checkpointing is the streaming counterpart to lineage recovery.
- [Bulk Synchronous Parallel Graph Processing](#bulk-synchronous-parallel-graph-processing): a specialised dataflow for iterative graph algorithms.

---

## Bulk Synchronous Parallel Graph Processing

> **Intent:** Run iterative graph algorithms as a sequence of synchronised supersteps in which each vertex processes incoming messages, updates its state and sends messages along its edges.

### Problem

Many graph algorithms (PageRank, connected components, single-source shortest paths, label propagation) iterate until convergence, and each iteration propagates information one hop along the edges. Expressing this as chained MapReduce jobs means rereading and rewriting the entire graph on every iteration even when only a few vertices changed. A dataflow DAG has no cycles, so "repeat until done" has to be driven from outside.

### How It Works

The **bulk synchronous parallel (BSP)** model, popularised by Google's Pregel, is vertex-centric:

1. Vertices are partitioned across workers. Each vertex has a value and outgoing edges.
2. In each **superstep**, the framework calls `compute(vertex, messages)` for every active vertex with the messages sent to it in the previous superstep.
3. `compute` may update the vertex value, send messages to other vertices (usually neighbours), and **vote to halt**.
4. A global **barrier** separates supersteps: all messages from superstep *n* are delivered before superstep *n+1* begins.
5. A halted vertex is reactivated if it receives a message. The job ends when all vertices have halted and no messages are in flight.

```
 superstep 0        barrier       superstep 1        barrier      superstep 2
 A: dist=0 ─msg 1─► B             B: dist=1 ─msg 2─► C            C: dist=2, halt
           ─msg 4─► C             C: dist=4→ min(4, …)            ...
```

Worked example, single-source shortest paths from A with edges A→B (1), A→C (4), B→C (1): superstep 0, A sends 1 to B and 4 to C. Superstep 1, B sets its distance to 1 and sends 2 to C; C sets its distance to 4. Superstep 2, C receives 2, updates to 2, and has no outgoing edges, so it halts. Only vertices whose values changed send messages, so the work shrinks as the algorithm converges.

**Fault tolerance.** Workers periodically checkpoint all vertex state at the end of a superstep. On failure, the whole job rolls back to the last checkpoint (or, if messages are logged, only the lost partition is recomputed). Because messages are delivered exactly once per superstep and processing is deterministic, the result is the same as a failure-free run.

**Partitioning.** Frameworks usually partition vertices by hashing the vertex ID, with no attempt to keep connected vertices together, because good graph partitioning is hard. As a result most messages cross the network, and the intermediate message volume can exceed the graph size. This is why a well-written single-machine graph engine, or even a single-threaded program, often beats a cluster on graphs that fit on one machine's disk. McSherry, Isard and Murray's "Scalability! But at what COST?" paper made this point bluntly.

### Tradeoffs

- **Gains:** a simple programming model ("think like a vertex"), deterministic results, incremental work as vertices halt, and fault tolerance without user code.
- **Pays:** the barrier makes every superstep as slow as its slowest worker (skew again: high-degree vertices); heavy network traffic from random partitioning; poor fit for algorithms that are not naturally local.
- Asynchronous models (GraphLab/PowerGraph) remove barriers for faster convergence but lose determinism and are harder to reason about.

### Proper Use Cases

- Computing PageRank or other centrality scores over a web or social graph with billions of edges.
- Connected components for identity resolution: clustering device IDs, emails and cookies that co-occur into a single customer identity.
- Fraud ring detection via label propagation over a transaction graph between accounts.
- Shortest paths or reachability over road or network topology graphs in a batch precomputation.
- Graph feature generation (degree, triangle counts, community labels) for ML models.

### When Not to Use / Pitfalls

- The graph fits on one machine: use a single-node library (NetworkX for small graphs, graph-tool, or a DuckDB recursive query) before reaching for a cluster.
- Interactive, OLTP-style traversals ("friends of friends who live in Lisbon") belong in a graph database, not a batch BSP job.
- Power-law degree distributions create skewed supersteps unless the engine splits high-degree vertices (PowerGraph's vertex-cut approach).
- Algorithms requiring global coordination each step become many supersteps with little work each.

### Real-World Systems

Google Pregel, Apache Giraph (used at Facebook for trillion-edge graphs), Spark GraphX and GraphFrames, Flink Gelly (now largely unmaintained), GraphLab/Turi and PowerGraph. Graph-specific batch processing has become niche; many teams now express iterative graph algorithms as recursive SQL, iterative Spark jobs, or use GPU libraries such as NVIDIA cuGraph.

### Related Patterns

- [Property Graph Model](02-data-models-and-query-languages.md#property-graph-model): the data model being processed.
- [Dataflow Engines](#dataflow-engines): BSP is a specialised, iterative dataflow.
- [Skew Handling](#skew-handling): high-degree vertices are hot keys.
- [Fault Tolerance](01-reliability-scalability-maintainability.md#fault-tolerance): checkpoint and rollback at superstep boundaries.

---

[← Back to Overview](00-overview.md)
