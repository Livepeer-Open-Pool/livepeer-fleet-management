# Database Selection

Go from workload characteristics to a storage engine, data model, replication scheme and partitioning scheme, and only then to products. Choosing a product first and discovering its guarantees later is the most common source of data-system incidents.

Product facts below come from the catalog and change between versions. Name the product *and* the version when recommending, and tell the user to verify isolation defaults, replication defaults and durability settings against current documentation.

## 1. Questions to answer before naming a product

Ask only for what is missing and material; otherwise state an assumption.

1. **What is the system of record**, and which stores are derived from it? ([Derived Data Integration](catalog/12-future-of-data-systems.md#derived-data-integration))
2. **Data shape:** whole aggregates, many-to-one references, or variable-depth connections? ([Choosing a Data Model](catalog/02-data-models-and-query-languages.md#choosing-a-data-model))
3. **Access patterns:** point reads, range scans, ad hoc joins, full scans of few columns, text search, traversals? Are they known and fixed?
4. **Load parameters:** peak reads/s and writes/s by type, read/write ratio, payload sizes, working set vs RAM, key skew, growth rate. ([Load Parameters](catalog/01-reliability-scalability-maintainability.md#load-parameters))
5. **Invariants:** uniqueness, non-negative balances, no double booking, referential integrity. Each needs a named mechanism. ([Write Skew and Phantoms](catalog/07-transactions.md#write-skew-and-phantoms))
6. **Read guarantees:** may users see stale data? Must they see their own writes? Must reads never go backward?
7. **Write locality and availability:** single region? Writes during region loss? Offline clients?
8. **Durability:** acceptable loss on failover (RPO) and recovery time (RTO).
9. **Latency SLOs:** which percentile, measured where.
10. **Team and operations:** who runs it, what they already operate well, managed vs self-hosted.

## 2. The default, and when to leave it

**Default:** one relational database (PostgreSQL or MySQL class) on a B-tree engine, single leader with semi-synchronous or quorum commit inside one region, an async replica for disaster recovery, JSON columns for flexible attributes, read replicas with explicit session guarantees. Single machines now reach hundreds of cores and terabytes of RAM, so this default covers far more than it did in 2017 ([Scaling Up vs Scaling Out](catalog/01-reliability-scalability-maintainability.md#scaling-up-vs-scaling-out)).

Leave the default only for a **measured** reason:

| Trigger (measured, not anticipated) | Move toward |
|---|---|
| Write rate or data size exceeds one primary even after tuning, archiving and vertical scaling | Sharding by tenant/entity (Citus, Vitess) or distributed SQL |
| Users on several continents need low-latency *writes* with invariants | Consensus per shard with geo-placed leaders (Spanner, CockroachDB, YugabyteDB) |
| Sustained small-record ingest with fixed access patterns, data ≫ RAM | LSM-based wide-column (Cassandra, ScyllaDB, HBase, Bigtable) |
| Aggregations over billions of rows on few columns | Columnar warehouse or real-time OLAP |
| Relevance-ranked text search, facets, typo tolerance | Search engine fed by CDC |
| Variable-depth traversals dominate | Graph database, or SQL/PGQ, AGE, recursive CTEs first |
| Sub-millisecond reads, rich in-memory structures, loss-tolerant | In-memory store |
| Offline or collaborative editing | Local-first / CRDT sync engine |

Every added store is derived data fed from the system of record through a log. It is never a second writable source of truth.

## 3. Workload profiles

| Workload | Model | Engine | Replication | Partitioning | Consistency notes | Representative systems |
|---|---|---|---|---|---|---|
| General OLTP system of record | Relational (+ JSON) | B-tree + WAL | Single leader; semi-sync/quorum in region; async DR | None until measured; then tenant/entity hash | SERIALIZABLE (where real) or constraints + atomic ops; session guarantees on replicas | PostgreSQL, MySQL/InnoDB, SQL Server, Oracle |
| Multi-tenant SaaS outgrowing one primary | Relational, tenant in every key | B-tree per shard | Native replication per shard | Hash by `tenant_id`, co-located tables, big tenants isolated | Transactions stay single-shard; cross-tenant analytics via CDC to a warehouse | Citus, Vitess |
| Global writes with strong invariants | Relational | LSM (Pebble/RocksDB) under Raft/Paxos ranges | Consensus per range | Dynamic range splits by size and load | Serializable (Spanner strict); expect retry errors; cross-region commit latency | Spanner, CockroachDB, TiDB, YugabyteDB |
| Region-local per-user data, writable in every region | Document or KV | Any | Multi-leader with home regions, LWW fallback | Hash by user | Conflicts on rehoming; no global invariants | DynamoDB Global Tables, Cosmos DB multi-region writes |
| Time series, telemetry, IoT | Wide-column, key `((entity, bucket), ts)` | LSM with time-window compaction + TTL | Leaderless, `LOCAL_QUORUM` or `ONE` for write-once data | Hash of `(entity, bucket)` | Write-once makes LWW safe; schedule repair | Cassandra, ScyllaDB, HBase, Bigtable; ClickHouse for query-heavy |
| Messaging history, inboxes, feeds | Wide-column / KV | LSM | Leaderless or leader per partition | Hash by conversation/user; time buckets | Co-partition causally related writes (consistent prefix) | Cassandra, ScyllaDB, Redis for hot timelines |
| Massive KV with known access patterns | Key-value, single-table design | Managed (leader per partition in DynamoDB) | Leader per partition | Partition key + sort key | Strong reads go to the leader; GSIs are eventually consistent only | DynamoDB, Bigtable |
| Cache, sessions, leaderboards, rate limits | In-memory structures | Hash / skiplist in RAM; AOF/RDB | Async primary/replica | Hash slots | Async failover loses acknowledged writes; not a system of record by default | Redis, Valkey, Memcached, Dragonfly |
| Full-text and faceted search | Documents | Inverted index segments (LSM-like) | Primary + replicas per shard | Document-partitioned (scatter-gather) | Derived via CDC; refresh lag; no read-your-writes with the DB | Elasticsearch, OpenSearch, Solr |
| BI / warehouse | Star schema | Columnar (Parquet/ORC, proprietary) | Storage service / object storage | Micro-partitions, sort/cluster keys | Snapshot reads; freshness = load cadence | Snowflake, BigQuery, Redshift, Iceberg/Delta + Spark/Trino |
| User-facing real-time analytics | Wide denormalized tables | Columnar with LSM-style parts | Per-shard replicas | Time + key | Seconds-level freshness; ingest-time rollups | ClickHouse, Druid, Pinot |
| Ad hoc local analytics (< a few hundred GB) | Relational over files | Vectorized columnar, in process | None | None | — | DuckDB, Polars |
| Graph traversals | Property graph / RDF | Index-free adjacency or SQL tables | Usually replication, not sharding | Hard; scale up | Bound traversal depth; handle supernodes | Neo4j, Neptune, Memgraph, Apache AGE |
| Event backbone / integration | Append-only log | Segmented log | Leader + ISR per partition (`acks=all`, `min.insync.replicas`) | Partition by entity key | Order per partition only; consumers idempotent | Kafka, Redpanda, Pulsar, Kinesis |
| Ledger / payments | Append-only entries + balances | B-tree OLTP or purpose-built | Quorum/consensus commit | By account | Serialized per account; idempotency keys end to end; reconciliation job | PostgreSQL SERIALIZABLE, TigerBeetle |
| Offline-first, collaborative | Documents + CRDTs | Local embedded DB | Multi-leader (each device a leader) | Per document | Converges; cannot enforce global invariants | Automerge, Yjs, CouchDB/PouchDB, ElectricSQL, PowerSync |
| Coordination metadata (leaders, locks, config) | Small KV | B-tree (bbolt) / in-memory tree | Raft/Zab | None | Linearizable writes; reads need ReadIndex/`sync`; fence locks | etcd, ZooKeeper, Consul |
| Embedded, single writer | Relational | B-tree, WAL mode | None or file sync | None | Serializable by construction | SQLite, LMDB |
| Vector similarity | Embedding column | ANN index (HNSW, IVF) | As host database | As host database | Recall vs latency knob; derived from source documents | pgvector, Elasticsearch/OpenSearch, MongoDB Atlas |

## 4. Characteristic → choice

### Storage engine ([LSM vs B-Tree Decision Guide](catalog/03-storage-and-retrieval.md#lsm-vs-b-tree-decision-guide))

| Characteristic | B-tree | LSM | Columnar | In-memory |
|---|---|---|---|---|
| Read/write ratio above ~3:1, strict p99 | ✔ | | | |
| Sustained small writes, data ≫ RAM, flash endurance | | ✔ | | |
| Blind upserts, no read-before-write | | ✔ | | |
| Frequent arbitrary deletes | ✔ | (tombstones hurt) | | |
| Native key-range locks for serializable booking checks | ✔ | above the engine | | |
| Scans of few columns over many rows | | | ✔ | |
| Working set fits RAM; µs latency; rich structures | | | | ✔ |

### Data model ([Choosing a Data Model](catalog/02-data-models-and-query-languages.md#choosing-a-data-model))

| Data shape | Model |
|---|---|
| Trees loaded whole, few cross-aggregate joins | Document (or JSONB in relational) |
| Many-to-one references, cross-entity invariants, unknown future queries | Relational |
| Variable-depth paths | Graph, or relational with graph extensions |
| Massive keyed writes, fixed queries | Wide-column / KV, query-first modeling |

### Replication ([Replication Topology Decision Guide](catalog/05-replication.md#replication-topology-decision-guide))

| Requirement | Choice | Watch out for |
|---|---|---|
| Invariants, one region | Single leader + semi-sync/quorum | Fencing on failover; replica-read anomalies |
| Invariants, multi-region writers | Consensus per shard | Cross-region commit latency |
| Region-local writes, no invariants | Multi-leader with home regions | LWW loss when rehoming |
| Offline devices | Multi-leader + CRDTs | Metadata growth, invariants |
| Write-once, huge volume | Leaderless, tunable quorums | Repair discipline |
| Cheap read scaling | Async replicas | Read-your-writes, monotonic reads |

### Partitioning ([Partitioning + Replication Together](catalog/06-partitioning.md#partitioning--replication-together))

| Key and query traits | Choice |
|---|---|
| Range scans by key, time slices per entity | Key-range with compound keys `(entity, ts)` |
| Point access, skewed raw keys | Hash partitioning |
| Unknown or wildly varying data size | Dynamic splitting |
| Stable key mapping, rebalance by moving units | Fixed partitions, P ≫ N |
| Secondary lookups always scoped by partition key | Local (document-partitioned) indexes |
| High-QPS global lookups or uniqueness by secondary key | Global (term-partitioned) index, transactional if uniqueness matters |
| Tenant-scoped SaaS | Partition by tenant, isolate whales |

## 5. Product reality checks

Surface these when a product is named. Each comes from the catalog; verify for the version in use.

- **DynamoDB is not Dynamo.** Each partition is a leader-based replication group; strongly consistent reads go to the leader. GSIs are eventually consistent only and can throttle base-table writes.
- **Cassandra resolves conflicts per cell with last-write-wins timestamps** (client or coordinator supplied). Quorum reads are not linearizable; lightweight transactions (Paxos) give CAS per partition. Repair must run more often than `gc_grace_seconds`.
- **MySQL/InnoDB default REPEATABLE READ** has no lost-update detection and permits write skew.
- **Oracle SERIALIZABLE is snapshot isolation.** PostgreSQL REPEATABLE READ is also SI; PostgreSQL SERIALIZABLE is real (SSI).
- **Redis** default persistence can lose minutes of writes; async replication loses acknowledged writes on failover. `MULTI/EXEC` has no rollback. Redis locks need fencing tokens.
- **MongoDB** guarantees (causal sessions, snapshot transactions, no rollback) hold with majority read and write concerns; `w:1` can lose acknowledged writes on failover.
- **Elasticsearch dynamic mapping** fixes a field's type from its first value.
- **Kafka** orders only within a partition; increasing partitions breaks key-to-partition mapping. Kafka 4.0 removed ZooKeeper mode.
- **ZooKeeper** reads are not linearizable without `sync()`; etcd follower reads in `serializable` mode are stale.
- **Spanner and FoundationDB** are strictly serializable; **CockroachDB** is serializable but not strictly serializable across unrelated keys.
- **Aurora/Neon/AlloyDB** keep single-writer semantics over a replicated log/storage service; compute caching matters because page misses are network round trips.
- **PostgreSQL logical replication** does not carry DDL or sequence values; inactive replication slots retain WAL until the disk fills.

## 6. Adding a second store safely

1. Name the system of record and the derived store.
2. Feed the derived store from the source's log (CDC or transactional outbox), never by dual writes. ([Change Data Capture](catalog/11-stream-processing.md#change-data-capture))
3. Key change events by primary key so per-row order holds.
4. Bootstrap with a consistent snapshot at a known log position.
5. Make consumers idempotent and deterministic so replay is safe.
6. State the staleness users will see and where read-your-writes is needed (route those reads to the source or wait for the log position).
7. Plan deletes (tombstones), schema evolution (registry), replay (retention), and a reconciliation check ([Auditability](catalog/12-future-of-data-systems.md#auditability)).

## 7. Recommendation template

```
Workload summary: <shape, access patterns, load parameters, invariants, SLOs>
System of record: <product + version> — model, engine, replication mode, isolation level
Derived stores: <store> ← <log/CDC path>, staleness <bound>, purpose
Partitioning: <key, scheme, rebalancing>, hot-key plan
Read guarantees: <which reads need RYW/monotonic/linearizable and how>
Invariant enforcement: <invariant → mechanism>
Durability: RPO <x>, RTO <y>, via <replication/backup>
Rejected alternatives: <option → reason>
Revisit when: <measured trigger>
Verify: <docs/Jepsen/version checks, load test, fault test>
```
