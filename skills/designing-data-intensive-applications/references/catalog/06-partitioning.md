# Partitioning (Sharding)

Replication puts the same data on several machines. Partitioning splits the data so that each machine holds only a piece, which is the only way to scale storage and write throughput beyond one node. The central question is how to assign records to partitions so that both data and query load spread evenly, while the queries you care about still touch as few partitions as possible. Every scheme has to answer four follow-on questions: how keys map to partitions, how secondary indexes work when records are scattered, how partitions move when nodes join or leave, and how a client finds the node that owns a key. Systems call the unit of partitioning a shard (MongoDB, Elasticsearch, Vitess), region (HBase, TiKV), range (CockroachDB), tablet (Bigtable, YugabyteDB), vnode (Cassandra, Riak), or vBucket (Couchbase). The ideas are the same under all of these names.

**Patterns in this file:**

- [Key-Range Partitioning](#key-range-partitioning)
- [Hash Partitioning](#hash-partitioning)
- [Consistent Hashing](#consistent-hashing)
- [Hot Spot Mitigation](#hot-spot-mitigation)
- [Document-Partitioned Secondary Indexes](#document-partitioned-secondary-indexes)
- [Term-Partitioned Secondary Indexes](#term-partitioned-secondary-indexes)
- [Fixed-Partition Rebalancing](#fixed-partition-rebalancing)
- [Dynamic Partitioning](#dynamic-partitioning)
- [Request Routing](#request-routing)
- [Partitioning + Replication Together](#partitioning--replication-together)

## Key-Range Partitioning

> **Intent:** Assign each partition a contiguous, sorted range of keys, like volumes of an encyclopedia, so that range scans touch only the partitions covering the requested interval.

### Problem

Splitting data at random spreads it evenly but makes every query a broadcast, since you cannot know where a key lives without asking everyone. Many workloads need ordered access: "all events for sensor 17 between 09:00 and 10:00", "users with names starting with `Ma`", "the next page after cursor X". A partitioning scheme that preserves key order makes those queries cheap, but data is rarely uniform across the key space, so evenly spaced boundaries produce uneven partitions.

### How It Works

The key space is cut at **boundary keys**. Each partition owns `[lower, upper)` and keeps its keys sorted, typically in an [LSM-tree or B-tree](03-storage-and-retrieval.md#sstables-and-lsm-trees).

```
 Partition:   P1            P2             P3              P4
 Range:     [−∞, "f")    ["f", "m")     ["m", "s")      ["s", +∞)
 Node:       node-1        node-2         node-3          node-1

 Scan "ma".."mz"  → only P3
 Get  "kiwi"      → binary search boundaries → P2
```

**Boundary selection.** Boundaries must follow the *data distribution*, not the alphabet. One partition may cover only `"t"` to `"u"` if many keys start with `t`. They can be set by an administrator (pre-splitting) or automatically, by splitting a range when it grows too large or too busy (see [Dynamic Partitioning](#dynamic-partitioning)).

**Lookup.** The router keeps the sorted list of boundaries (a small metadata table) and binary-searches it. Bigtable, HBase, and CockroachDB store this metadata itself as a special range (`hbase:meta`, CockroachDB's meta ranges).

**The monotonic-key hot spot.** If the key is a timestamp, autoincrement ID, or other monotonically increasing value, all new writes go to the *last* partition:

```
key = event_time
 P1 [Jan]  P2 [Feb]  ...  P10 [Oct → +∞]  ← 100% of writes today
```

Fixes:
- **Prefix with a high-cardinality dimension**: key = `(sensor_id, timestamp)`. Writes spread across sensors, and a per-sensor time-range scan stays contiguous. A cross-sensor time query becomes one scan per sensor.
- **Hash-prefix (bucketed) keys**: key = `(hash(id) % 16, timestamp)`. Writes spread over 16 ranges, and a time-range query fans out to 16 scans. CockroachDB's hash-sharded indexes (`USING HASH`) automate this.
- **Non-monotonic IDs**: use UUIDv4 or bit-reversed sequences (Spanner offers `bit_reversed_positive` sequences) instead of a sequential primary key. **Modern note:** UUIDv7 is time-ordered, which suits B-tree locality on a single node but recreates the tail hot spot on range-partitioned distributed databases.

### Tradeoffs

| Property | Key-range | Hash |
|---|---|---|
| Range scans | Efficient, contiguous | Scatter to all partitions |
| Load balance | Depends on key choice | Uniform for distinct keys |
| Sequential-write hot spot | Yes | No |
| Boundary management | Needed (splits and merges) | Fixed or ring-based |
| Locality for related keys | Excellent with good prefixes | Only within compound-key partitions |

Range partitioning also gives natural *data locality*: a tenant's rows, or a user's timeline, sit physically together, which helps caching and prefetching.

### Proper Use Cases

- Time-series by `(metric_id, timestamp)` in HBase or Bigtable for per-metric range queries.
- Cursor-based pagination over sorted keys in CockroachDB or Spanner.
- Geo data keyed by geohash or S2 cell ID: neighbouring cells share prefixes, so a bounding-box query is a few range scans.
- Multi-tenant SaaS with key prefix `tenant_id/...`, giving each tenant a contiguous range that can be split or moved independently.
- Secondary indexes that need ordered access (term-partitioned by range, for `price BETWEEN ...`).
- Sorted analytical storage: ClickHouse `ORDER BY` keys and Iceberg sort orders benefit from the same idea at the file level.

### When Not to Use / Pitfalls

- Sequential primary keys on a range-partitioned distributed database: one node takes all inserts.
- Manually chosen boundaries that are never revisited as the data skews.
- Prefixing with a low-cardinality field (`country`), which leaves a few large hot ranges.
- Assuming range partitioning implies global secondary-index ordering. Only the primary key is ordered.
- Expecting cross-partition range scans to be atomic snapshots without MVCC timestamps.

### Real-World Systems

- **Bigtable / HBase**: tablets and regions over sorted row keys; row-key design is the main performance lever.
- **Spanner, CockroachDB, TiKV/TiDB, YugabyteDB (range sharding option)**: ranges split automatically by size and load.
- **MongoDB** ranged shard keys (chunks over shard-key ranges).
- **FoundationDB**: ordered key space split into shards automatically.
- **RethinkDB** (historical), **Accumulo**.

### Related Patterns

- [Hash Partitioning](#hash-partitioning): the alternative when uniformity beats ordering.
- [Dynamic Partitioning](#dynamic-partitioning): how ranges split and merge.
- [Hot Spot Mitigation](#hot-spot-mitigation): fixing skewed or monotonic keys.
- [SSTables and LSM-Trees](03-storage-and-retrieval.md#sstables-and-lsm-trees): sorted storage inside each partition.

## Hash Partitioning

> **Intent:** Map each key through a well-distributed hash function and assign partitions by ranges of hash values, so that keys (and load) spread uniformly regardless of how skewed the raw keys are.

### Problem

Real keys are skewed: timestamps cluster at "now", usernames cluster around common prefixes, IDs are sequential. Any order-preserving scheme inherits that skew. We want a deterministic function that scatters similar keys far apart, so that every partition gets about the same share of data and writes. It also has to be stable across processes, languages, and versions, because every client and node must compute the same answer forever.

### How It Works

Compute `h = H(key)`, then assign each partition a range of hash values (or `h mod P` for a fixed number of partitions P, *not* `mod` the number of nodes; see [Fixed-Partition Rebalancing](#fixed-partition-rebalancing)).

```
 H: key → [0, 2^64)
 P1: [0, 2^62)   P2: [2^62, 2^63)   P3: [2^63, 3·2^62)   P4: [3·2^62, 2^64)

 "user:1001" → 0x1F3A... → P1
 "user:1002" → 0xC804... → P4   (adjacent keys land far apart)
```

**What makes a hash function suitable:**
- **Uniformity and avalanche**: flipping one input bit flips about half the output bits, so near-identical keys scatter.
- **Determinism across processes, machines, languages, and releases**: the mapping is effectively part of your on-disk format.
- **Speed**: it runs on every request. Cryptographic strength is unnecessary.

Good choices: **MurmurHash3** (Cassandra's `Murmur3Partitioner`), **xxHash**, **CityHash/FarmHash**, **CRC16/CRC32** for small slot spaces (Redis Cluster, Couchbase), **MD5** (Cassandra's older `RandomPartitioner`, MongoDB hashed shard keys). It is slow but well distributed and universally available. **SipHash** is keyed and resists hash-flooding attacks, but a secret key must then be shared by every router.

**Why Java `hashCode()` (and similar language hashes) is a poor choice:**
- `Object.hashCode()` defaults to an identity hash tied to the object instance, so the same logical key gets a different value in another JVM.
- `String.hashCode()` is deterministic but statistically weak: `s[0]·31^(n−1) + … + s[n−1]` in 32 bits. Short or similar strings land close together, and collisions are easy (`"Aa"` and `"BB"` both hash to 2112). Java's `HashMap` compensates with an extra bit-spreading step, which tells you the raw value was never meant for distribution.
- Other runtimes randomize per process on purpose: Python's `hash()` for strings (`PYTHONHASHSEED`), Ruby's `Object#hash`, Go map hashing. That is excellent for DoS resistance and useless for partitioning.
- Implementations can change between versions or platforms.

**Compound primary keys: hashing part of the key.** Hashing destroys ordering, so range queries over the hashed key need every partition. Cassandra's compromise is to hash only the *partition key* and sort the remaining *clustering columns* within each partition:

```sql
CREATE TABLE timeline (
  user_id   uuid,
  posted_at timeuuid,
  post_id   uuid,
  body      text,
  PRIMARY KEY ((user_id), posted_at)        -- (partition key), clustering column
) WITH CLUSTERING ORDER BY (posted_at DESC);

-- One partition, contiguous sorted slice:
SELECT * FROM timeline WHERE user_id = ? AND posted_at < ? LIMIT 50;
```

`hash(user_id)` picks the node, and inside the partition rows are stored sorted by `posted_at` in SSTables. This one-to-many layout fits "all X for one entity, ordered by Y". To keep partitions bounded (Cassandra guidance is to keep partitions well under about 100 MB), add a bucket to the partition key: `PRIMARY KEY ((sensor_id, day), ts)`. DynamoDB's *partition key + sort key* is the same design, and its "item collection" is the set of items sharing a partition key.

### Tradeoffs

| Gain | Cost |
|---|---|
| Uniform distribution of distinct keys | Range queries on the hashed component become scatter-gather |
| No sequential-write hot spot | A single hot key is still hot |
| No boundary tuning | Repartitioning needs a scheme other than mod N |
| Simple routing (compute hash) | Hash function is frozen forever (changing it means moving everything) |

### Proper Use Cases

- User-centric OLTP data keyed by `user_id` or `account_id` where access is almost always by exact key.
- Cassandra or ScyllaDB timelines, inboxes, and IoT readings with `((entity_id, bucket), ts)` compound keys.
- DynamoDB single-table designs: partition key = entity or tenant, sort key = type#timestamp for one-query fetches.
- Kafka topic partitioning by key (`murmur2(key) mod partitions`) to preserve per-entity ordering.
- Distributed caches and session stores (Redis Cluster slots, Memcached client hashing).
- Spark and Flink shuffles: `hash(key) mod parallelism` for joins and aggregations.

### When Not to Use / Pitfalls

- Using language-default hashes, or changing the hash function after data is placed.
- Hashing an entire composite key when you need range scans on part of it.
- Unbounded partitions (a celebrity's timeline, a never-bucketed sensor), which give huge partitions, slow compaction, and heap pressure.
- Expecting hashing to fix skew in *access* frequency. One key still lives in one partition.
- Low-cardinality partition keys (`status`, `country`), which give few, uneven partitions.

### Real-World Systems

- **Cassandra / ScyllaDB**: Murmur3 tokens, compound keys.
- **DynamoDB**: internal hash of the partition key, sort key within the partition.
- **MongoDB**: hashed shard keys (MD5-derived 64-bit).
- **Redis Cluster**: CRC16 mod 16384 slots, with `{hash tags}` to co-locate keys.
- **Couchbase**: CRC32 into 1024 vBuckets. **Elasticsearch**: murmur3 of `_routing` mod shard count.
- **Kafka**: murmur2 default partitioner. **Citus / Vitess**: hash of the distribution column or primary vindex.

### Related Patterns

- [Key-Range Partitioning](#key-range-partitioning): the order-preserving alternative.
- [Consistent Hashing](#consistent-hashing): one way to assign hash ranges to nodes.
- [Hot Spot Mitigation](#hot-spot-mitigation): what hashing cannot fix.
- [Partitioned Hash Joins](10-batch-processing.md#partitioned-hash-joins): the same idea in batch shuffles.

## Consistent Hashing

> **Intent:** Place nodes and keys on the same hash ring so that adding or removing a node moves only the keys in its immediate neighbourhood, about 1/N of the data, instead of reshuffling everything.

### Problem

With `node = H(key) mod N`, changing N remaps almost every key. For a cache cluster that means a near-total miss storm. For a database it means moving nearly all data. Karger et al. (1997) introduced consistent hashing for distributed web caches so that membership changes cause minimal remapping, without central coordination.

### How It Works

Map hash outputs onto a circle. Each node is placed at one or more points (**tokens**) on the circle. A key belongs to the first node clockwise from `H(key)`. In replicated stores, the next n−1 distinct nodes clockwise hold the replicas (the "preference list").

```
                 0
          N3(t=0.92)   N1(t=0.10)
        /                    \
   k(0.85) → N3          k(0.05) → N1
       |                        |
  N2(t=0.70)               N1'(t=0.35)  ← virtual node of N1
        \                    /
          N2'(t=0.55)   k(0.40) → N2'
```

**Adding a node** inserts its tokens. Each token takes over the arc between its predecessor and itself, which is roughly 1/(N+1) of keys in total. Nothing else moves.

**Virtual nodes.** With one token per node, arcs are wildly uneven, and a new node relieves only one neighbour. Giving each physical node many tokens (vnodes) averages out arc sizes, spreads a joining node's intake across many donors, and allows heterogeneous hardware (more tokens for bigger machines). Cassandra historically used `num_tokens: 256`. Version 4.0 lowered the default to 16 with a token-allocation algorithm that places tokens deliberately, which also reduces repair and streaming overhead.

**Related algorithms:**
- **Rendezvous (highest-random-weight) hashing**: for each key, compute `H(key, node)` for every node and pick the max. Minimal disruption, no ring, O(N) per lookup.
- **Jump consistent hash** (Lamping and Veach): O(log N) time, no memory, perfectly balanced, but nodes are numbered buckets that can only be added or removed at the end. Good for sharded storage with managed numbering.
- **Maglev hashing**: a lookup table filled by per-backend permutations, used in Google's load balancers and in Envoy.

**Why the book prefers "hash partitioning".** "Consistent" here has nothing to do with replica consistency or ACID consistency, so the name invites confusion. In practice, databases rarely use the original algorithm as published. Riak and Dynamo-derived systems use a fixed number of ring partitions assigned to nodes, and Cassandra uses per-node token ranges. "Hash partitioning" describes what matters, namely partitioning by ranges of a hash, and leaves the rebalancing strategy as a separate decision.

### Tradeoffs

| Scheme | Keys moved on +1 node (N→N+1) | Balance | Lookup | Notes |
|---|---|---|---|---|
| `mod N` | ≈ N/(N+1) (≈91% at 10→11) | Perfect | O(1) | Unusable for elastic clusters |
| Ring, 1 token/node | ≈ 1/(N+1) but from one neighbour | Poor | O(log T) | Uneven arcs |
| Ring with vnodes | ≈ 1/(N+1) from many | Good | O(log T) | Metadata grows with tokens |
| Rendezvous | ≈ 1/(N+1) | Good | O(N) | Simple, no ring state |
| Jump hash | ≈ 1/(N+1) | Excellent | O(log N) | Only append or remove-last |

With vnodes, more tokens means better balance but more ranges to repair, stream, and track.

### Proper Use Cases

- Client-side sharding across a memcached or Redis cache fleet (ketama-style rings) so a node replacement invalidates only about 1/N of keys.
- L7 load balancing with session affinity (Envoy ring-hash or Maglev, NGINX `hash ... consistent`).
- Dynamo-style stores choosing replica sets (Cassandra, ScyllaDB, Riak).
- CDN or object-cache routing where cache nodes come and go frequently.
- Sharding work across a dynamic pool of stateless consumers that keep per-key in-memory state (rendezvous hashing).

### When Not to Use / Pitfalls

- One token per node: severe imbalance and single-donor bootstraps.
- Assuming consistent hashing balances *load*; hot keys still overload one node (consider bounded-load variants).
- Rings where clients disagree on membership, so they route the same key to different nodes and create split writes or cache inconsistency.
- Using it where a fixed partition count with an explicit assignment table would be simpler and more controllable.
- Too many vnodes in Cassandra with RF-aware repair, which brings repair overhead and availability risk when several nodes are down.

### Real-World Systems

- **Cassandra / ScyllaDB**: token ring with vnodes (Scylla also shards per CPU core inside a node).
- **Riak**: ring of fixed partitions (`ring_creation_size`, default 64) claimed by vnodes.
- **Amazon Dynamo** (paper): ring with virtual nodes and preference lists.
- **Memcached clients (ketama)**, **Envoy / NGINX / HAProxy** consistent-hash load balancing, **Akamai** (origin of the technique).
- **Discord-style and Orleans-style actor placement** using hash rings or rendezvous.

### Related Patterns

- [Hash Partitioning](#hash-partitioning): the more accurate general framing.
- [Fixed-Partition Rebalancing](#fixed-partition-rebalancing): the approach many "rings" actually implement.
- [Leaderless Replication](05-replication.md#leaderless-replication): uses the ring to choose replicas.
- [Request Routing](#request-routing): every party must agree on the ring.

## Hot Spot Mitigation

> **Intent:** Relieve a partition overloaded by a few very popular keys, by splitting one logical key's traffic over several physical keys or by absorbing it in caches, while keeping reads correct.

### Problem

Hashing spreads *distinct* keys evenly but cannot split a single key. In skewed workloads, where a celebrity posts, a viral product launches, a global counter increments, or a big tenant runs a batch job, one key can receive more traffic than one node handles. Its partition becomes a bottleneck, raises tail latency for every other key on the same node, and may trigger throttling (DynamoDB per-partition limits) or cascading failures.

### How It Works

**1. Key salting (write splitting).** Append a small random suffix to a known-hot key so that writes spread over k sub-keys on different partitions:

```
logical key:  "post:9001:likes"
physical:     "post:9001:likes#00" … "post:9001:likes#99"     (k = 100)

write: INCR "post:9001:likes#" + rand(0..99)
read:  SUM over GET "post:9001:likes#00..#99"   (100 lookups, batched/parallel)
```

Writes scale about k-fold. Reads cost k lookups, so apply salting **only to keys known to be hot**, and keep a small registry ("which keys are salted, with what k") that writers and readers both consult. Choose k from measured throughput: if a partition handles 1,000 writes/s and the key needs 30,000 writes/s, k ≥ 30, with headroom.

A variant is **deterministic suffixing** such as `suffix = hash(writer_id) % k`, which keeps each writer's updates ordered within a sub-key.

**2. Aggregate on read, or periodically.** A background job rolls the k sub-keys into a cached total every second, and readers fetch the rollup. This trades exactness for read cost. Firestore's "distributed counter" pattern and DynamoDB write-sharding guidance work this way.

**3. Absorb reads.** For read-hot keys, put a cache in front (Memcached or Redis), replicate the hot item to many cache nodes, and use **request coalescing** (single-flight, memcache leases) so a cache miss does not stampede the database.

**4. Let the system split by load.** Range-partitioned systems can split a hot range at the hot key's boundary and move halves apart (CockroachDB load-based splitting, DynamoDB "split for heat" and adaptive capacity, Bigtable tablet splits). This helps when heat is spread across *adjacent* keys. It cannot split one key.

**5. Change the key design.** Monotonic keys get hash prefixes or reversed bits. Unbounded partitions get time buckets. A big tenant gets its own shard (see the multi-tenant note at the end of this file).

**6. Fan-out redesign.** For the celebrity problem in social feeds, use a hybrid: fan-out-on-write for normal users and fan-out-on-read for celebrities. See [Fan-Out on Write vs Read](01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read).

### Tradeoffs

| Technique | Fixes | Cost |
|---|---|---|
| Salting (k sub-keys) | Write-hot keys | k× read fan-out, bookkeeping, no atomic read |
| Periodic rollup | Read cost after salting | Staleness |
| Caching + coalescing | Read-hot keys | Invalidation complexity, stale reads |
| Load-based splits | Hot *ranges* | Not single keys; split churn |
| Dedicated shard | Hot tenants | Ops overhead, placement logic |
| Hybrid fan-out | Celebrity timelines | Two code paths |

### Proper Use Cases

- Global counters (likes, views, votes) on a viral item: salted counters with a one-second rollup.
- DynamoDB tables with a hot partition key (a popular game leaderboard or a flash-sale SKU): write sharding with suffixes `#0..#N`.
- Kafka topics where one key dominates (one huge customer): sub-key that customer's traffic, accepting per-sub-key ordering.
- Time-series ingestion into HBase or Bigtable: salt row keys with a hash bucket prefix to avoid the "now" hot spot.
- Product pages for a launch event: CDN plus application cache plus request coalescing in front of the catalog database.
- A single tenant with 40% of traffic in a multi-tenant SaaS: move it to dedicated shards.

### When Not to Use / Pitfalls

- Salting every key "just in case"; all reads then pay the fan-out.
- Salted keys that require transactional reads (balance checks): sums across sub-keys are not atomic without a snapshot.
- Forgetting to un-salt when a key cools down, or changing k without migrating readers first.
- Relying on automatic splitting to fix a single hot key.
- Hiding hot keys behind a cache without stampede protection; the first miss takes down the partition.

### Real-World Systems

- **DynamoDB**: adaptive capacity, split for heat, documented write-sharding pattern.
- **CockroachDB / TiKV / Spanner**: load-based range splitting and rebalancing.
- **Firestore**: distributed counters. **HBase/Bigtable**: salted row-key prefixes.
- **Facebook's memcache/TAO**: leases and hot-key replication.
- **Redis Cluster**: client-side or proxy-side hot-key detection (`redis-cli --hotkeys`).

### Related Patterns

- [Hash Partitioning](#hash-partitioning): spreads distinct keys but not single-key heat.
- [Skew Handling](10-batch-processing.md#skew-handling): the same problem in batch joins.
- [Fan-Out on Write vs Read](01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read): the celebrity case.
- [Dynamic Partitioning](#dynamic-partitioning): load-based splits.

## Document-Partitioned Secondary Indexes

> **Intent:** Have each partition maintain secondary indexes only over its own records (a local index), keeping writes single-partition at the cost of querying every partition for index lookups.

### Problem

Partitioning by primary key makes "get by ID" a single-partition operation, but applications also query by other attributes, such as `color = 'red'`, `status = 'open'`, or `email = ?`. Records matching a secondary value are scattered across all partitions. Something must index them, and either writes or reads will have to touch more than one partition.

### How It Works

Each partition indexes only the documents it stores. The index is **local**: updating a record updates the index in the same partition, often in the same local transaction.

```
 Partition 0 (ids 0–499)            Partition 1 (ids 500–999)
 docs: 191 {color:red, make:honda}  docs: 768 {color:red, make:ford}
       306 {color:blue,make:ford}         893 {color:silver,make:audi}
 local index:                       local index:
   color:red   → [191]                color:red    → [768]
   color:blue  → [306]                color:silver → [893]
   make:ford   → [306]                make:ford    → [768]

 Query color=red → scatter to P0, P1, … Pn → gather [191, 768]
```

**Scatter-gather reads.** A query on a secondary attribute must go to every partition (unless it also constrains the partition key), wait for all responses, then merge, sort, and apply limits. With top-k queries, each partition returns its top k and the coordinator merges them. Elasticsearch's "query then fetch" phases follow this structure.

**Tail-latency amplification.** The query is as slow as the slowest partition. If each partition independently exceeds its p99 latency 1% of the time, a query over 100 partitions hits at least one slow partition with probability `1 − 0.99^100 ≈ 63%`. The fan-out query's *median* becomes roughly the single-partition p99. Mitigations: hedged or backup requests, fewer and larger partitions, caching, and above all including the partition key in the query so it can be routed to one partition. See [Percentile Latency](01-reliability-scalability-maintainability.md#percentile-latency).

**Partition pruning.** Design queries so that secondary filters are combined with the partition key: `WHERE tenant_id = ? AND status = 'open'` goes to one partition, uses the local index, and avoids the scatter.

### Tradeoffs

| | Local (document-partitioned) | Global (term-partitioned) |
|---|---|---|
| Write cost | One partition, synchronous, cheap | Multiple partitions; async or distributed txn |
| Index consistency | Same as the data (often transactional) | Often eventually consistent |
| Read cost | Scatter to all partitions | Targeted to term's partition(s) |
| Read latency | Bounded by slowest partition | One (or few) partitions |
| Scaling reads | Adding partitions makes it *worse* | Scales with partitions |

### Proper Use Cases

- Full-text search in Elasticsearch, OpenSearch, or Solr: each shard holds a local inverted index, and scatter-gather with relevance merge is the core design.
- Multi-tenant SaaS with secondary filters always scoped by `tenant_id` (the partition key), so the local index is enough.
- MongoDB collections with secondary indexes where most queries include the shard key, accepting occasional broadcast queries for admin tooling.
- DynamoDB Local Secondary Indexes: alternate sort orders within a partition key ("orders for customer X by total"), with strongly consistent reads.
- Cassandra SAI (storage-attached indexes) for filtering *within* a known partition or on low-QPS analytics.
- Log analytics over time-bucketed shards, where queries scan many shards anyway.

### When Not to Use / Pitfalls

- High-QPS, low-latency lookups by a secondary attribute across all partitions (find user by email). Every lookup hits every node, so throughput does not scale with nodes.
- Uniqueness constraints on secondary attributes; local indexes cannot enforce global uniqueness.
- Deep pagination over scatter-gather results (each shard must return `offset + limit` rows); use search-after cursors.
- Cassandra legacy secondary indexes on high-cardinality columns queried without a partition key.
- DynamoDB LSIs, which cap each item collection (10 GB) and must be defined at table creation.

### Real-World Systems

- **Elasticsearch / OpenSearch / Solr**: per-shard Lucene indexes, coordinating node gathers.
- **MongoDB**: per-shard indexes; `mongos` broadcasts queries lacking the shard key.
- **Cassandra / ScyllaDB**: local secondary indexes and SAI (Scylla also offers global indexes).
- **Riak 2i**, **VoltDB**, **DynamoDB LSIs**.
- **Citus / Vitess**: per-shard PostgreSQL or MySQL indexes, with scatter queries routed through the coordinator or vtgate.

### Related Patterns

- [Term-Partitioned Secondary Indexes](#term-partitioned-secondary-indexes): the opposite trade.
- [Secondary and Covering Indexes](03-storage-and-retrieval.md#secondary-and-covering-indexes): the index structure inside each partition.
- [Percentile Latency](01-reliability-scalability-maintainability.md#percentile-latency): why scatter-gather hurts tails.
- EIP: Scatter-Gather (see the `enterprise-integration-patterns` skill): the same messaging shape.

## Term-Partitioned Secondary Indexes

> **Intent:** Build a global secondary index that is itself partitioned by the indexed value (the term), so a lookup goes to one index partition, at the cost of writes that update index partitions elsewhere.

### Problem

Scatter-gather reads do not scale: adding partitions makes every secondary lookup more expensive. For high-volume queries on a non-key attribute, such as "find account by email" or "orders by SKU", the reads need to be targeted. That means the index entries for one term must live together, independent of where the underlying records live.

### How It Works

The index covers all data, but it is partitioned by the **term**, either by range of the term (supports range queries over the index) or by hash of the term (more even load).

```
 Data partitions (by id)                Global index partitions (by term)
 P0: 191 {color:red}                    IdxA (terms a–r):  color:blue → [306]
     306 {color:blue}                                      color:red  → [191, 768]
 P1: 768 {color:red}                    IdxB (terms s–z):  color:silver → [893]
     893 {color:silver}

 Query color=red → IdxA only → [191, 768] → fetch rows from P0, P1 (targeted)
 Write  768 color red→silver → update P1, delete from IdxA, insert into IdxB
```

**The write problem.** One document write can touch several index partitions, one per indexed field that changed, plus a delete and an insert when a value changes. Keeping them atomically consistent requires a [distributed transaction](09-consistency-and-consensus.md#two-phase-commit) across partitions. Most systems avoid that and update global indexes **asynchronously**:

```mermaid
sequenceDiagram
    participant C as Client
    participant T as Base table partition
    participant S as Index propagation (async)
    participant G as GSI partition
    C->>T: PutItem(id=768, color=silver)
    T-->>C: 200 OK (base committed)
    T->>S: change record
    S->>G: delete color=red→768, insert color=silver→768
    Note over C,G: Window (typically < 1 s) where a GSI query<br/>on color=red still returns 768
```

**DynamoDB Global Secondary Indexes.** These are separate internally partitioned tables keyed by the index's partition and sort key, fed asynchronously from the base table. Consequences:
- GSI reads are **eventually consistent only**; strongly consistent reads are not supported on GSIs.
- A GSI has its own write capacity. If it is under-provisioned or has a hot index key, its throttling **back-pressures writes on the base table**.
- GSI keys need not be unique. Uniqueness must be enforced separately, for example with a transactional write to a uniqueness item.

**Transactionally maintained global indexes (modern practice).** NewSQL systems treat an index as just another key range, so updating a row and its index entries is an ordinary distributed transaction. Spanner, CockroachDB, TiDB, and YugabyteDB do this, giving consistent global indexes and unique constraints, at the cost of a cross-range commit (often two-phase commit over Raft or Paxos groups) on every indexed write. Vitess implements global "lookup vindexes" as separate tables updated with the base write.

### Tradeoffs

| Approach | Read | Write | Consistency |
|---|---|---|---|
| Local index (scatter-gather) | Fan-out to all | Local | Same as data |
| Global, async (DynamoDB GSI) | Targeted | Base local + async fan-out | Eventually consistent; brief false positives and negatives |
| Global, transactional (Spanner/CockroachDB) | Targeted | Distributed transaction | Strongly consistent; unique constraints possible |

Write amplification grows with the number of global indexes, so each GSI multiplies write cost and capacity planning.

### Proper Use Cases

- Login or lookup by email or phone across a user table partitioned by `user_id` (global index, transactional if uniqueness matters).
- DynamoDB access patterns such as "orders by status for a warehouse" via a GSI with `PK=warehouse#status`, tolerating sub-second lag.
- Inverse relationships: "which documents reference tag X" in a large document store.
- CockroachDB or Spanner `UNIQUE` constraints on non-primary columns.
- Vitess lookup vindexes to route queries by a secondary key (order ID to customer shard).
- Sparse GSIs in DynamoDB that index only items with an attribute set (open tickets), making "list open items" cheap.

### When Not to Use / Pitfalls

- Read-after-write on a GSI (insert then query by the index); the item may not be there yet.
- Assuming async global indexes are free: every GSI consumes write capacity, and a throttled GSI stalls the base table.
- Low-cardinality index keys (`status`) in a hash-partitioned global index, which create hot index partitions.
- Many global indexes on write-heavy tables in transactional systems, which adds cross-range commit latency to every write.
- Relying on a GSI for uniqueness.

### Real-World Systems

- **DynamoDB**: GSIs (async), LSIs (local, for contrast).
- **Spanner, CockroachDB, TiDB, YugabyteDB**: global, transactional secondary indexes.
- **Vitess**: lookup vindexes. **Couchbase**: Global Secondary Index service.
- **Riak Search**, **Oracle** global partitioned indexes.
- **ScyllaDB**: global secondary indexes backed by materialized views.

### Related Patterns

- [Document-Partitioned Secondary Indexes](#document-partitioned-secondary-indexes): the local alternative.
- [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit): needed for synchronous global index maintenance.
- [Derived Data Integration](12-future-of-data-systems.md#derived-data-integration): async indexes are derived data.
- [Change Data Capture](11-stream-processing.md#change-data-capture): the mechanism behind async index propagation.

## Fixed-Partition Rebalancing

> **Intent:** Create many more partitions than nodes up front and move whole partitions between nodes when the cluster changes, never changing the key-to-partition mapping.

### Problem

Clusters change: data grows, nodes fail, and machines are added or retired. Load must be moved so it stays balanced, without downtime and without moving more data than necessary. The naive approach, `node = hash(key) mod N`, couples the key mapping to the node count, so any change in N relocates nearly every key.

**Why hash-mod-N is bad.** Going from 10 to 11 nodes, a key stays put only if `h mod 10 = h mod 11`, which holds for 10 of every 110 hash values, or about 9%. **About 91% of keys move**, even though the ideal is about 9% (1/11 of the data moving to the new node). Each later change triggers another near-total reshuffle.

### How It Works

Pick a partition count **P ≫ N** (for example P = 1,000 for 10 nodes). Keys map to partitions with a function that never changes: `partition = hash(key) mod P`. Partitions map to nodes with an **assignment table** that can change.

```
 Before (10 nodes, 1000 partitions, 100 each)
   node-1: p0..p99   node-2: p100..p199  ...  node-10: p900..p999

 Add node-11: it steals ≈ 1000/11 ≈ 91 partitions (≈9 from each node)
   node-1: p0..p90   ...  node-11: {p91..p99, p191..p199, ...}

 Only those 91 partitions (≈9% of data) are copied; key→partition never changes.
```

**Mechanics of a move.** Copy the partition to the new node (snapshot plus catch-up from the partition's log). Meanwhile the old owner keeps serving reads and writes. When the copy is caught up, switch ownership in the assignment table and redirect clients. With replication, "moving" usually means adding a new replica and then removing an old one.

**Choosing P.** The partition count is usually fixed for the dataset's lifetime, so pick a number that suits the *largest* expected cluster. Each partition's size is total data ÷ P, so it grows with the data:
- Too few partitions: each is huge, so rebalancing and recovery are slow and you cannot spread across more than P nodes.
- Too many: per-partition overhead (file handles, Raft groups, metadata, small-file inefficiency) dominates.

Some systems relax the "fixed forever" rule with **split** operations that multiply P by an integer factor (Elasticsearch `_split` with `index.number_of_routing_shards`) or with reindexing.

**Automatic vs manual rebalancing.** Fully automatic rebalancing combined with automatic failure detection is dangerous. An overloaded, slow node is declared dead, its partitions are moved onto others, which become overloaded too, and the cascade spreads. Many systems therefore compute a proposed plan automatically but require an operator to approve it (Couchbase, Riak, and Voldemort historically), or throttle moves heavily.

### Tradeoffs

| | hash mod N | Fixed partitions (P ≫ N) |
|---|---|---|
| Data moved on +1 node | ≈ N/(N+1) | ≈ 1/(N+1) |
| Key mapping stable | No | Yes |
| Max cluster size | Unbounded | ≤ P nodes |
| Partition size | N/A | Grows with data |
| Metadata | None | Assignment table (P entries) |
| Fit for key-range | N/A | Poor; boundaries must adapt to data |

Fixed partitions suit hash partitioning. For key-range partitioning, fixed boundaries risk all data piling into a few ranges, so dynamic splitting is the better fit.

### Proper Use Cases

- Redis Cluster with 16,384 hash slots migrated between primaries with `CLUSTER SETSLOT` / `MIGRATE`.
- Couchbase's 1,024 vBuckets, rebalanced across nodes on topology change.
- Elasticsearch indices with a primary shard count sized for the index lifetime (or time-based indices with rollover).
- Kafka topics with a partition count sized for peak consumer parallelism. Increasing it later breaks key-to-partition mapping.
- Citus distributed tables with a fixed `shard_count` (for example 32 or 64) that the rebalancer moves between workers.
- Riak rings (`ring_creation_size` 64, 128, 256) chosen for the eventual cluster size.

### When Not to Use / Pitfalls

- Using `mod N` on the node count anywhere: application-level sharding, cache clients, job schedulers.
- Choosing P = N "for now"; you cannot scale past it without a reshard.
- Increasing Kafka partitions on a keyed topic and expecting per-key ordering to survive.
- Highly variable dataset sizes where any fixed P is wrong at some point in the lifecycle; prefer dynamic splitting.
- Auto-rebalancing triggered by flapping failure detection.

### Real-World Systems

- **Redis Cluster** (16,384 slots), **Couchbase** (1,024 vBuckets), **Riak** (fixed ring), **Voldemort**.
- **Elasticsearch / OpenSearch**: fixed primary shard count with split and shrink.
- **Kafka**: fixed partitions per topic.
- **Citus**: fixed shard count per distributed table, online rebalancer.
- **Vitess**: fixed keyspace ID space with ranges, resharded via VReplication (closer to dynamic in practice).

### Related Patterns

- [Dynamic Partitioning](#dynamic-partitioning): partitions that adapt to data size.
- [Consistent Hashing](#consistent-hashing): an alternative way to bound movement.
- [Request Routing](#request-routing): clients must learn the new assignment.
- [Timeouts and Failure Detection](08-trouble-with-distributed-systems.md#timeouts-and-failure-detection): why automatic rebalancing is risky.

## Dynamic Partitioning

> **Intent:** Let the number of partitions follow the data, splitting partitions that grow too large or too hot and merging ones that shrink, so partition size stays roughly constant as the dataset changes.

### Problem

With fixed partitions, an empty database and a 100 TB one have the same number of partitions. That is wrong at both ends. For key-range partitioning it is worse: fixed boundaries cannot follow a skewed, evolving key distribution, so some ranges swell while others stay empty. We want partition count, and partition boundaries, to adapt automatically.

### How It Works

**Size- and load-based splits (key-range).** When a partition exceeds a threshold, it is split at a median key into two halves. One half can then move to another node. When a partition shrinks below a threshold (after deletions), it can merge with a neighbour. This is the B-tree node-split idea applied at cluster scale.

```
 Range [m, s) 11 GB  > 10 GB threshold
    → split at median key "p"
 [m, p) 5.5 GB on node-3    [p, s) 5.5 GB → moved to node-5
```

Typical thresholds: HBase regions around 10 GB by default. CockroachDB ranges split at a configurable maximum (512 MiB by default in recent versions) and *also* on sustained load (load-based splitting). MongoDB chunks default to 128 MB in recent versions, with the balancer moving data between shards by data size. Bigtable, Spanner, and TiKV split by size and load as well.

**Pre-splitting.** An empty database starts with one partition, so all early writes hit one node until the first split. If you know the key distribution, create initial split points (HBase pre-split regions, `ALTER TABLE ... SPLIT AT` in CockroachDB, DynamoDB's initial partitions based on provisioned capacity or warm throughput).

**Dynamic partitioning with hashing.** Dynamic splitting also works over *hash* ranges. MongoDB hashed shard keys create chunks over hash-value ranges that split and migrate. DynamoDB splits a partition when it exceeds about 10 GB or its throughput limits, entirely behind the scenes.

**Partitions proportional to nodes (the third strategy).** Cassandra (and Ketama-style rings) fix the number of partitions *per node*. Each node owns `num_tokens` ranges. When a node joins, it picks tokens that split existing ranges and takes half of each:

```
 Strategy                     # partitions              Partition size
 Fixed (Riak, Couchbase)      constant P                ∝ dataset size
 Dynamic (HBase, CRDB)        ∝ dataset size            ~constant (threshold)
 Per-node (Cassandra vnodes)  ∝ number of nodes         ∝ dataset / nodes
```

With per-node partitioning, partition size grows with data while the node count is constant, and shrinks again as nodes are added. More data generally means more nodes, so size stays fairly stable. Random token choice can produce unfair splits; Cassandra 3.0+ (and the 4.0 defaults) use an allocation algorithm that chooses tokens to balance ownership given the replication factor.

### Tradeoffs

| Strategy | Pros | Cons |
|---|---|---|
| Fixed partitions | Simple, predictable, cheap metadata | Must guess P; partitions bloat or are tiny |
| Dynamic (split/merge) | Adapts to data and load; ideal for key-range | Split churn, cold-start single partition, more metadata |
| Per-node proportional | Balanced as cluster grows; no global P | Random splits can be uneven; rebalancing tied to topology changes |

Every split or move consumes I/O, network, and (with consensus groups) leadership changes, so aggressive thresholds cause churn. Merges are often disabled or conservative for that reason.

### Proper Use Cases

- HBase or Bigtable tables with unpredictable growth: auto-split regions, pre-split at creation for known hot prefixes.
- CockroachDB, TiDB, or YugabyteDB OLTP where some tables grow to terabytes and others stay tiny, with ranges split and rebalanced automatically.
- MongoDB sharded collections where the balancer migrates chunks as tenants grow.
- DynamoDB on-demand tables absorbing unpredictable growth, with partitions split automatically by size and heat.
- Cassandra clusters scaled from 6 to 60 nodes, where each new node takes a proportional share via vnodes.

### When Not to Use / Pitfalls

- Bulk-loading into an empty, un-pre-split range-partitioned table; one node takes everything.
- Range-partitioned sequential keys: the last range splits repeatedly but the hot tail stays on whichever node owns the newest range.
- Too-small split thresholds, which give millions of tiny partitions and Raft or metadata overhead.
- Balancer moves during peak hours; schedule or throttle them.
- Assuming merges reclaim space promptly after mass deletes; many systems merge lazily or not at all.

### Real-World Systems

- **HBase / Bigtable**: region and tablet splits; HBase region normalizer for merges.
- **CockroachDB / TiKV / Spanner / YugabyteDB**: size- and load-based range or tablet splits.
- **MongoDB**: chunk splits and balancer migrations.
- **DynamoDB**: automatic partition splits by size and throughput.
- **Cassandra / ScyllaDB**: partitions proportional to nodes via vnodes or tokens.
- **Iceberg / Delta** (modern analogue): file compaction and clustering keep data files near a target size instead of sharding nodes.

### Related Patterns

- [Key-Range Partitioning](#key-range-partitioning): the main beneficiary of dynamic splits.
- [Fixed-Partition Rebalancing](#fixed-partition-rebalancing): the static alternative.
- [B-Trees](03-storage-and-retrieval.md#b-trees): the same split/merge idea at the page level.
- [Hot Spot Mitigation](#hot-spot-mitigation): load-based splitting.

## Request Routing

> **Intent:** Get each request to the node that currently owns the relevant partition, and keep every router's view of the partition map correct as partitions move.

### Problem

Once data is partitioned and rebalanced, "which IP do I connect to for key K?" has an answer that changes over time. Every client, proxy, and node must agree on it, or requests go to nodes that no longer own the data, causing errors, extra hops, or writes accepted by the wrong owner. This is an instance of **service discovery**, with the extra requirement that the map is updated consistently during moves.

### How It Works

**Three placements of routing logic:**

```
 (1) Any node forwards           (2) Routing tier               (3) Partition-aware client
 client → random node            client → router(s) → owner     client (has map) → owner
          ↳ forward to owner                ↑
                                       map from ZK/etcd
```

1. **Contact any node.** If it owns the partition it serves the request; otherwise it forwards the request and relays the reply. Cassandra and ScyllaDB coordinators, Riak, Elasticsearch coordinating nodes, and CockroachDB gateway nodes all work this way.
2. **Dedicated routing tier.** A partition-aware proxy layer that holds no data: MongoDB `mongos` (with config servers), Vitess `vtgate`, Twemproxy or Envoy for caches, Citus coordinators.
3. **Partition-aware clients.** The driver caches the partition map and connects directly to the owner, avoiding an extra hop: Cassandra token-aware drivers, Kafka clients (metadata requests), Redis Cluster clients, Couchbase smart clients (cluster map), HBase clients (cached `hbase:meta`).

**Where the map comes from:**

- **Coordination service (ZooKeeper, etcd).** Nodes register themselves, and the authoritative partition-to-node assignment is stored in the coordination service. Routers *watch* it and update immediately on change. HBase, SolrCloud, and pre-KRaft Kafka used ZooKeeper. LinkedIn's Helix (Espresso) builds on ZooKeeper. Vitess stores topology in etcd, ZooKeeper, or Consul. Because ZooKeeper and etcd are linearizable, ownership changes take effect in a single, agreed order. See [Coordination Services](09-consistency-and-consensus.md#coordination-services). **Modern note:** Kafka's KRaft mode replaced ZooKeeper with a Raft-replicated metadata log inside the controller quorum, and brokers consume that log as their source of truth.
- **Gossip.** Nodes exchange membership and token ownership peer to peer (Cassandra, ScyllaDB, Riak). There is no external dependency and the protocol is robust, but it is only *eventually* consistent: during changes, nodes can briefly disagree. Cassandra is moving toward Transactional Cluster Metadata to make topology changes linearizable.
- **Metadata stored in the database itself.** CockroachDB keeps range descriptors in replicated "meta ranges". The `DistSender` caches them and refreshes on errors. Spanner and Bigtable use similar location hierarchies.

**Handling stale routing.** Routers' maps are caches, so the protocol must detect staleness:
- **Redirects with epochs**: Redis Cluster replies `MOVED <slot> <host>` (update your map) or `ASK` (one-off redirect during an in-progress slot migration). CockroachDB returns `NotLeaseHolderError` with a hint.
- **Versioned metadata**: Kafka leader epochs and MongoDB shard versions are attached to requests, and a node rejects a request whose version is stale.
- **Fencing**: the owner checks a lease or epoch before accepting writes, so a deposed owner cannot accept them. See [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens).

**Finding the routers.** DNS, a load balancer, or seed lists in client config. These change rarely, so plain DNS is adequate.

**Parallel query execution.** Analytical engines (MPP warehouses, Citus, Vitess scatter queries, Spark SQL) go beyond single-key routing: the planner decomposes a query into per-partition fragments, routes each to its owner, and merges results in stages.

### Tradeoffs

| Approach | Hops | Client complexity | Consistency of map | Ops burden |
|---|---|---|---|---|
| Any node forwards | 1 extra | None | Gossip (eventual) or consensus | Low |
| Routing tier | 1 extra | None | Watches ZK/etcd (strong) | Extra tier to scale and HA |
| Partition-aware client | 0 | High (smart driver) | Cached, needs redirect handling | Driver upgrades across languages |

### Proper Use Cases

- Cassandra apps using token-aware, DC-aware load-balancing policies to send each query straight to a local replica.
- MongoDB sharded clusters with `mongos` co-located on app servers to keep the extra hop on localhost.
- Vitess fronting hundreds of MySQL shards: apps speak the MySQL protocol to `vtgate`, which routes by vindex.
- Kafka producers that fetch topic metadata and send directly to each partition's leader.
- Redis Cluster clients caching slot maps and following `MOVED`/`ASK` during resharding.
- Internal sharded services using etcd watches (or Helix) to publish shard-to-host assignments to routers.

### When Not to Use / Pitfalls

- Hard-coding shard maps in application config; every rebalance becomes a deploy.
- Routers that never invalidate their cache on redirect errors, causing a storm of misrouted requests.
- Treating gossip-propagated ownership as instantly consistent during topology changes. Make topology changes one at a time.
- Making the coordination service part of the per-request data path; use it for metadata and watches only.
- Forgetting fencing: a router with a stale map plus an old owner that still accepts writes produces split-brain writes.

### Real-World Systems

- **ZooKeeper-based**: HBase, SolrCloud, Kafka (legacy), Helix/Espresso.
- **etcd/Consul-based**: Vitess topology, Kubernetes-hosted sharded services.
- **Gossip**: Cassandra, ScyllaDB, Riak, Redis Cluster (cluster bus).
- **Routing tier**: MongoDB `mongos`, Vitess `vtgate`, Citus coordinator, Twemproxy/Envoy.
- **Smart clients**: Cassandra/Scylla drivers, Kafka, Couchbase SDKs, HBase client.
- **Self-hosted metadata**: CockroachDB meta ranges, Spanner location service, Bigtable METADATA tablets.

### Related Patterns

- [Coordination Services](09-consistency-and-consensus.md#coordination-services): authoritative partition maps.
- [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens): protect against stale owners.
- [Fixed-Partition Rebalancing](#fixed-partition-rebalancing) and [Dynamic Partitioning](#dynamic-partitioning): what changes the map.
- EIP: Content-Based Router (see the `enterprise-integration-patterns` skill): routing by message content, the same idea.

## Partitioning + Replication Together

Partitioning and replication are almost always combined. Each partition is replicated (for fault tolerance), and each node hosts replicas of many partitions, acting as leader for some and follower for others. The replication schemes from [Replication](05-replication.md) apply independently *per partition*.

```
            Node 1           Node 2           Node 3           Node 4
 P1      [LEADER]         follower         follower
 P2                       [LEADER]         follower         follower
 P3      follower                          [LEADER]         follower
 P4      follower         follower                          [LEADER]
```

Each node leads about 1/N of the partitions, so write load is spread evenly and a node failure moves only *its* leaderships, one election per affected partition, rather than failing over the whole database.

**How the modern stack composes this:**

| System | Partition unit | Replication per partition | Notes |
|---|---|---|---|
| Kafka | Topic partition | Leader + ISR (followers fetch) | KRaft controller assigns leaders |
| CockroachDB | Range (key-range, dynamic) | Raft group per range | Leaseholder serves reads; ranges split and rebalance |
| TiKV / TiDB | Region | Raft group per region | PD (placement driver) schedules |
| Spanner | Split | Paxos group per split | TrueTime for cross-split transactions |
| YugabyteDB | Tablet (hash or range) | Raft per tablet | DocDB on RocksDB |
| Cassandra / ScyllaDB | Token range | Leaderless, RF replicas on ring | Quorums, repair |
| MongoDB | Chunk → shard | Each shard is a replica set | Config servers hold chunk map |
| Elasticsearch | Shard | Primary + replicas | Master node allocates shards |
| Vitess / Citus | Shard (MySQL / PostgreSQL) | Native MySQL or PostgreSQL replication | Topology service / coordinator metadata |

**Design points that arise only from the combination:**

- **Placement constraints.** Spread replicas of one partition across failure domains (racks, AZs, regions). Pin some partitions near their users (geo-partitioning in CockroachDB and YugabyteDB, Spanner placements) to satisfy latency or data-residency requirements.
- **Leader balancing.** Even data balance is not enough; leaderships, and therefore writes and leaseholder reads, must also be balanced.
- **Cross-partition transactions** need an atomic-commit protocol across independent replication groups (two-phase commit over Raft/Paxos groups, Percolator-style protocols in TiDB, Calvin-style deterministic ordering). See [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit).
- **Per-partition consistency is not global consistency.** Reads across partitions from followers can violate [consistent prefix](05-replication.md#consistent-prefix-reads) unless the system offers snapshot timestamps.
- **Scale of metadata.** Hundreds of thousands of Raft groups require heartbeat coalescing and quiescing of idle groups, which CockroachDB and TiKV both implement.
- **Modern disaggregation.** Some cloud databases separate the layers: compute nodes are stateless or partition-agnostic, and replication happens in a shared storage service (Aurora, Neon, AlloyDB) or in object storage (Snowflake, lakehouse tables on Iceberg or Delta). Partitioning then becomes a matter of file and micro-partition layout and pruning rather than node ownership.

### Note: Multi-Tenant Sharding (Citus, Vitess)

SaaS systems often partition by **tenant** instead of by an arbitrary entity key. The appeal is that nearly every query is scoped to one tenant, so routing by `tenant_id` makes queries single-shard, and joins, foreign keys, and transactions within a tenant stay local.

- **Citus (PostgreSQL)**: `create_distributed_table('orders', 'tenant_id')` hash-distributes tables on the tenant column. **Co-location** ensures that all tables distributed on `tenant_id` with matching shard counts place a given tenant's rows on the same worker, so multi-table joins and transactions for a tenant run on one node. Small shared lookup tables become **reference tables** replicated to every worker. A huge tenant can be moved to its own shard (tenant isolation), and newer versions add schema-based sharding (one schema per tenant, each schema on a node). The shard rebalancer moves shards online.
- **Vitess (MySQL)**: a **keyspace** is sharded by a **primary vindex**, typically a hash of `customer_id` or `tenant_id`, which maps rows to a keyspace ID and then to a shard range. **Lookup vindexes** act as global indexes to route by other keys. `vtgate` routes queries, sending single-shard queries directly and scatter queries to all shards. **VReplication** powers online resharding (split `-80` into `-40` and `40-80`) and `MoveTables`. Slack and several other large MySQL users run Vitess in production.

**Multi-tenant pitfalls:**

- **Tenant-size skew follows a power law.** A few tenants can outgrow a shard. Plan for isolating large tenants from day one, not as a migration project later.
- **Noisy neighbours.** One tenant's batch job can degrade others on the same shard. Use per-tenant rate limits, resource groups, or dedicated shards for premium tiers.
- **Cross-tenant queries** (internal analytics, admin search) become scatter-gather. Route them to a warehouse via [CDC](11-stream-processing.md#change-data-capture) instead.
- **Tenant ID must appear in every query and every primary key** (composite keys such as `(tenant_id, order_id)`), or the router cannot prune shards.
- **Residency and compliance**: map tenants to regional shards, which combines tenant sharding with geo-partitioned replication.
- **Alternatives across the isolation spectrum**: database-per-tenant (strong isolation, heavy operations at thousands of tenants), schema-per-tenant (middle ground), shared tables with a tenant column (densest, needs the strongest discipline). Cell or pod architectures, where a whole stack is deployed per tenant group, apply the same idea at the infrastructure level.

---
[← Back to Overview](00-overview.md)
