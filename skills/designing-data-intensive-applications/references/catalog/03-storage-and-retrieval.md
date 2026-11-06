# Storage and Retrieval

A database has two jobs: when you give it data it should keep it, and when you ask for that data later it should hand it back quickly. Everything in this chapter is a different answer to the tension between those two jobs. Every index speeds up some reads by slowing down writes and consuming space, so a storage engine is a bundle of deliberate tradeoffs over write amplification, read amplification, space amplification and memory. The two dominant families, log-structured engines (LSM-trees) and update-in-place engines (B-trees), make opposite bets. Analytic workloads change the question again: once you scan billions of rows rather than fetch a few by key, the layout on disk matters more than the index. You cannot tune a database you don't understand, and you can't choose one either, which is why the internals are worth learning.

**Patterns in this file:**

- [Append-Only Log](#append-only-log)
- [Hash Index](#hash-index)
- [SSTables and LSM-Trees](#sstables-and-lsm-trees)
- [B-Trees](#b-trees)
- [Write-Ahead Log](#write-ahead-log)
- [Secondary and Covering Indexes](#secondary-and-covering-indexes)
- [Bloom Filters](#bloom-filters)
- [Column-Oriented Storage](#column-oriented-storage)
- [Materialized Views and Data Cubes](#materialized-views-and-data-cubes)
- [In-Memory Databases](#in-memory-databases)
- [LSM vs B-Tree Decision Guide](#lsm-vs-b-tree-decision-guide)

---

## Append-Only Log

> **Intent:** Store every write by appending a record to the end of a file, never modifying earlier bytes, so writes are sequential, crash recovery is trivial and history is preserved until you deliberately discard it.

### Problem

Updating data in place means seeking to a location, overwriting it and hoping the machine doesn't lose power partway through. On spinning disks random writes are slow, because each costs a seek of several milliseconds. On SSDs they are cheaper but still expensive, since the flash translation layer must erase whole blocks and rewrite them, which wears the device and adds hidden amplification. Overwriting also complicates concurrency (readers can see half-written records) and crash recovery (a torn write can leave a record that is neither the old value nor the new one).

### How It Works

The smallest possible database is a function that appends `key,value\n` to a file and a lookup that scans the file and keeps the last match. Real log-structured stores keep that core and harden it:

```
segment-0007.log (immutable)     segment-0008.log (active, append-only)
+-----------------------------+  +--------------------------------+
| crc|ts|klen|vlen|key|value  |  | crc|ts|klen|vlen|key|value     |
| crc|ts|klen|vlen|key|value  |  | crc|ts|klen|vlen|key|TOMBSTONE |  <- delete
| ...                         |  | ...                     ^ tail |
+-----------------------------+  +--------------------------------+
```

1. **Record framing.** Each record carries a length and a checksum (CRC32C is typical). On restart the engine scans the tail and truncates any record whose checksum fails, which removes a torn final write without touching anything earlier.
2. **Segments.** The log is split into files of bounded size, say 64 MB to 1 GB. Only the newest segment is open for appends; older ones are immutable, so they can be read concurrently without locks, copied, cached or uploaded to object storage safely.
3. **Deletes are writes.** A delete appends a *tombstone* record. The old value physically remains until compaction.
4. **Compaction and merging.** A background job reads one or more old segments, keeps only the latest value for each key, drops keys whose latest record is a tombstone, and writes a new, smaller segment. When the new segment is durable it atomically replaces the old ones (via a rename or a manifest update), and the old files are deleted once no reader holds them open.
5. **Single writer, many readers.** Appends are serialized through one writer thread (or one log per partition), which keeps the ordering unambiguous.

The append-only log is the substrate under most of this chapter. A hash index sits on top of it in Bitcask; it becomes a memtable's write-ahead log in an LSM-tree; it is the redo log in a B-tree engine; and it is the storage abstraction itself in Kafka.

### Tradeoffs

| Dimension | Append-only log | Update-in-place |
|---|---|---|
| Write pattern | Sequential, batched, friendly to HDD/SSD/object storage | Random, page-sized |
| Crash recovery | Truncate the torn tail | Needs a WAL or copy-on-write to avoid torn pages |
| Space | Garbage accumulates until compaction | Roughly live data plus fragmentation |
| Reads | Need an index; a raw scan is O(n) | Index structure is the data |
| Background work | Compaction competes for I/O | Vacuum or defragmentation, usually lighter |

The log itself has no read path. Every useful log-structured system pairs it with an index, so the real question is which index you choose.

### Proper Use Cases

- An event or audit store where history is the product, such as payment ledger entries or user activity streams.
- The durability layer under a memtable or an in-memory store, as with an LSM-tree's WAL or Redis's AOF.
- A broker partition that consumers read by offset, where sequential append and sequential read are the entire workload.
- Ingesting write-heavy telemetry such as metrics and logs on cheap disks, where sequential bandwidth is plentiful and IOPS are not.
- Data written to object storage (S3, GCS), which favors write-once immutable objects and therefore suits segment-based designs.

### When Not to Use / Pitfalls

- **Unbounded growth.** Without compaction or retention, the log grows forever. Size disk usage on the worst case between compactions, not on the live data size.
- **Tombstones are not deletion.** For GDPR-style erasure, the data persists until compaction removes it from every segment, every replica and every backup.
- **fsync semantics.** An append that returns from `write()` sits in the page cache, not on disk. Decide explicitly between fsync per write, group commit and periodic fsync, and know what each loses on power failure.
- **Hot single writer.** One log per partition serializes writes. To scale, partition the log; don't add writers to the same file.

### Real-World Systems

- **Kafka, Redpanda, Pulsar/BookKeeper:** partitioned segment logs, with retention or key-based log compaction. Kafka's tiered storage moves sealed segments to object storage.
- **Bitcask (Riak):** an append-only data file plus an in-memory hash index.
- **Redis AOF and the WALs in PostgreSQL, InnoDB, RocksDB and etcd:** append-only logs used for durability.
- **Object-storage-native engines** (SlateDB, WarpStream, Neon's safekeepers and pageserver): log-structured designs rebuilt around immutable objects.

### Related Patterns

- [Hash Index](#hash-index): the simplest way to make an append-only log readable.
- [SSTables and LSM-Trees](#sstables-and-lsm-trees): sorted segments make merging and range scans efficient.
- [Write-Ahead Log](#write-ahead-log): the same structure, used to make update-in-place engines crash-safe.
- [Log-Based Message Brokers](11-stream-processing.md#log-based-message-brokers): a log exposed directly to consumers.
- [Event Sourcing](11-stream-processing.md#event-sourcing): treats the immutable log as the system of record.

---

## Hash Index

> **Intent:** Keep an in-memory hash map from each key to the byte offset of its latest value in an append-only log, so every read takes at most one disk seek and every write is one sequential append.

### Problem

A raw log turns every read into a full scan. You want O(1) point lookups while keeping the sequential-write advantage of appending. A naive on-disk hash table defeats the purpose: it is hard to make crash-safe, it resizes badly, and it turns writes into random I/O.

### How It Works

The Bitcask design, from Riak's original storage backend, is the canonical example.

```
In-memory "keydir" (hash map)                 Data files on disk
+-----------+-----------------------------+   +---------------------------+
| key       | file_id | val_pos | val_sz  |   | 0003.data (immutable)     |
+-----------+---------+---------+---------+   | 0004.data (immutable)     |
| user:17   |   5     |  81920  |   412   |-->| 0005.data (active) @81920 |
| cart:9    |   3     |   2048  |    96   |   +---------------------------+
+-----------+---------+---------+---------+
```

- **Write:** append `crc | timestamp | key_size | value_size | key | value` to the active file, then update the keydir entry to point at the new offset. One sequential write and one memory update.
- **Read:** look up the key in the keydir, then do one `pread(file_id, val_pos, val_sz)`. If the OS page cache holds that block, no disk I/O happens at all.
- **Delete:** append a tombstone and remove the keydir entry.
- **Rotation:** when the active file reaches a size threshold, close it (it is now immutable) and open a new one.
- **Merging (compaction):** a background process reads the immutable files, keeps only the records that the keydir still points to, and writes them into new merged files. For each merged file it also writes a *hint file*, which lists `key -> (offset, size, timestamp)` without the values. It then swaps the keydir pointers and deletes the old files. Reads continue to be served from the old files while the merge runs.
- **Startup:** rebuild the keydir by reading the hint files rather than scanning every data file. This is the difference between seconds and hours of recovery on a large dataset.

**Worked example.** Take 50 million keys averaging 24 bytes, with about 40 bytes of keydir overhead per entry (pointer, offsets, hash-bucket slack). The keydir needs about 50M × 64 B ≈ 3.2 GB of RAM. The values can total 2 TB on disk, because only keys are held in memory. At 100M keys of 100 bytes you need more than 14 GB of RAM before storing a single value, and that limit is the one that matters.

### Tradeoffs

- **Strengths:** predictable single-seek reads, very high write throughput, trivially simple crash recovery, and good performance for workloads that update a small set of keys many times (counters, sessions).
- **Costs:** every key must fit in RAM, and range queries are impossible, since you must probe each key individually and keys have no order. Garbage space accumulates between merges, and merging rewrites live data (write amplification proportional to how much survives).
- **Versus an LSM-tree:** an LSM-tree keeps only a *sparse* index in memory (one entry per block) and supports range scans. It pays for that with multi-level reads.

### Proper Use Cases

- Session stores or shopping carts keyed by ID, where reads are always point lookups and the key count is bounded.
- Per-URL or per-user counters that are overwritten constantly (for example, video view counts), where the merge reclaims nearly everything.
- Object metadata caches in front of blob storage, mapping object IDs to locations.
- Embedded key-value storage in an appliance or edge device, where operational simplicity matters more than features.
- Hybrid log stores such as Microsoft FASTER, which use a hash index over a log that spans memory and disk for very high-rate state updates in stream processors.

### When Not to Use / Pitfalls

- **Key cardinality grows without bound.** Examples include time-series keys and per-event IDs. The day RAM runs out, the system falls over rather than degrading gracefully.
- **Range, prefix or ordered queries** ("all orders for customer 42 this month") need an ordered structure instead.
- **Hash tables on disk** look like a natural extension but behave badly in practice: random I/O on every insert, painful resizing and complicated recovery. PostgreSQL hash indexes were not even WAL-logged before version 10, and B-trees remain the default.
- **Merge scheduling.** A merge that runs during peak traffic competes for disk bandwidth. Bitcask lets you configure merge windows for this reason.

### Real-World Systems

- **Bitcask:** Riak's original backend and the reference design.
- **Microsoft FASTER / Garnet:** a concurrent hash index over a hybrid log, used for state stores and Redis-compatible caching.
- **Aerospike:** holds a primary index of fixed-size digests in RAM (one per record) and reads data from SSD in one I/O. This is the same bet at a much larger scale.
- **InnoDB adaptive hash index:** an in-memory hash built over hot B-tree pages to skip tree traversal.
- **Memcached and Redis:** pure in-memory hash tables, where the log (if any) only provides durability.

### Related Patterns

- [Append-Only Log](#append-only-log): the storage layer under the hash map.
- [SSTables and LSM-Trees](#sstables-and-lsm-trees): the sorted alternative, which lifts the requirement that all keys fit in RAM.
- [In-Memory Databases](#in-memory-databases): the step beyond, with values in memory as well as keys.
- [Hash Partitioning](06-partitioning.md#hash-partitioning): the same hashing idea, applied across machines instead of within one.

---

## SSTables and LSM-Trees

> **Intent:** Buffer writes in a sorted in-memory structure, flush it to immutable sorted files, and continuously merge those files in the background. You get sequential writes, compact sparse indexes and efficient range scans.

### Problem

A hash index needs every key in RAM and cannot do range scans. An update-in-place B-tree supports ranges but turns each small write into a random page write, often several. Write-heavy workloads such as time series, messaging, event ingest and secondary-index maintenance want the write pattern of a log combined with the lookup ability of a sorted index.

### How It Works

**Sorted String Table (SSTable):** an immutable file of key-value pairs sorted by key, with each key appearing at most once per file. It is laid out as compressed data blocks (4 to 64 KB) followed by a *sparse* block index (the first key of each block, plus its offset), a bloom filter and a footer. To find a key you binary-search the block index, read one block and scan within it. One index entry per 16 KB block means a 100 GB file needs only a few megabytes of index.

**Write path:**

```mermaid
flowchart LR
  W[put k,v] --> WAL[(WAL append)]
  W --> MT[Memtable<br/>skiplist / red-black tree]
  MT -- "size > 64 MB" --> IMM[Immutable memtable]
  IMM -- flush --> L0[L0 SSTables<br/>overlapping key ranges]
  L0 -- compaction --> L1[L1: non-overlapping, ~256 MB]
  L1 -- compaction --> L2[L2: ~2.5 GB]
  L2 -- compaction --> L3[L3: ~25 GB ...]
```

1. Append the write to the WAL (for durability) and insert it into the **memtable**, a balanced sorted structure such as a skiplist (RocksDB, LevelDB) or a tree.
2. When the memtable exceeds its threshold, freeze it as an immutable memtable, start a fresh one for new writes, and **flush** the frozen one by iterating it in order and writing an SSTable. After the flush is durable, the corresponding WAL segment can be deleted.
3. **Compaction** merges SSTables using a k-way merge sort. Because the inputs are sorted, it streams with constant memory: the newest version of each key wins, and older versions and shadowed tombstones are dropped. Tombstones may only be discarded when compaction reaches the bottommost level, since otherwise an older value in a lower level would reappear.

**Read path:** memtable, then immutable memtables, then L0 files from newest to oldest, then one file per level from L1 down to Ln. A [bloom filter](#bloom-filters) per file lets most files be skipped without any I/O, and the first hit wins. A range scan opens an iterator on every source and merges them.

**Compaction strategies:**

- **Size-tiered (STCS):** when roughly four SSTables of similar size exist, merge them into one larger file. Writes are cheap, because each byte is rewritten about once per tier, so total write amplification is roughly log_T(N). The costs are that one key can live in many overlapping files (read amplification), and that merging the largest tier needs free space equal to its inputs, which can momentarily double disk usage (space amplification up to 2×).
- **Leveled (LCS):** each level Lk holds non-overlapping files and is about 10× the size of Lk−1. A file promoted from Lk is merged with the roughly 10 overlapping files in Lk+1, so each byte can be rewritten about 10 times per level. Reads touch at most one file per level, and only about 10% of space is wasted on obsolete versions.
- **Hybrids:** RocksDB's universal compaction, ScyllaDB's incremental compaction (STCS behavior in bounded fragments, to avoid the 2× space spike) and time-window compaction for TTL'd time series, which never merges across time windows so that whole expired files can simply be dropped.

**Amplification, with numbers.** For 1 TB under leveled compaction (L1 = 256 MB, fanout 10), there are about five levels. In the worst case a byte is written once to the WAL, once at flush, and up to about 10 times per level transition. Measured production write amplification is commonly 10 to 30×, with space amplification about 1.1×. Size-tiered compaction on the same data might show 4 to 8× write amplification but up to 2× space and several file probes per read. This three-way squeeze is the RUM conjecture in practice: you can optimize two of Read, Update and Memory/space overhead, at the expense of the third.

| Strategy | Write amp | Read amp (point) | Space amp | Best for |
|---|---|---|---|---|
| Size-tiered | Low | High | High (up to 2×) | Write-heavy, few reads, ample disk |
| Leveled | High | Low (~1 file/level) | Low (~1.1×) | Read-heavy or update-heavy, tight disk |
| Time-window | Very low | Low for recent | Low | Append-only time series with TTL |

### Tradeoffs

- **Writes:** high sustained throughput, because I/O is sequential and compression is good (blocks are compressed after sorting, and there is no half-empty-page fragmentation).
- **Reads:** reads probe multiple structures. Point-lookup tail latency depends on bloom filters and cache; range scans must merge many iterators.
- **Background debt:** if writes outpace compaction, L0 fills up and the engine *stalls* writes (RocksDB slows writes, then stops them, at configurable L0 file counts). This produces latency spikes long after the burst that caused them.
- **Deletes are expensive.** Tombstones slow down scans until they are compacted away, and a queue-like workload that deletes from the head of a key range is a classic failure mode.

### Proper Use Cases

- Time-series and metrics ingest at hundreds of thousands of points per second per node, using time-window compaction and TTLs.
- Messaging or chat history, where writes are constant and reads are recent ranges per conversation.
- The storage layer under distributed SQL (CockroachDB on Pebble, TiDB's TiKV on RocksDB, YugabyteDB on a RocksDB fork), where Raft log application produces a steady stream of small writes.
- MySQL replacing InnoDB with MyRocks for write-heavy social-graph data, cutting storage and flash wear.
- Embedded state stores in stream processors, such as Flink's RocksDB state backend and Kafka Streams state stores.
- Wide-column workloads in Cassandra or ScyllaDB, such as IoT readings keyed by device and time.

### When Not to Use / Pitfalls

- **Read-mostly OLTP with heavy point lookups and tight p99 targets** is often better served by a B-tree, which has fewer moving parts and no compaction stalls.
- **Tombstone storms.** Workloads such as deleting a whole range, or Cassandra rows with many TTL'd cells, can make reads scan millions of dead entries. Prefer range deletes, which RocksDB supports, or a time-window layout.
- **Under-provisioned disk with size-tiered compaction.** A large compaction fails for lack of space and the node is stuck. Leave headroom.
- **Assuming compaction is free.** It consumes disk bandwidth and CPU continuously, so size your I/O for 10 to 30× your logical write rate.

### Real-World Systems

- **LevelDB and RocksDB:** the reference LSM libraries. RocksDB adds column families, many compaction styles, partitioned indexes and filters, and BlobDB for separating large values (the WiscKey idea, which reduces write amplification for big values).
- **Pebble:** CockroachDB's Go reimplementation of RocksDB.
- **Cassandra and ScyllaDB:** multiple pluggable compaction strategies. **HBase** and Google **Bigtable**, the originators of SSTable terminology, store their files on HDFS and Colossus respectively.
- **ClickHouse MergeTree:** an LSM-shaped design applied to columnar data, in which each insert creates a sorted "part" and background merges combine parts.
- **Lucene and Elasticsearch:** immutable segments that are periodically merged. This is the same idea applied to inverted indexes.

### Related Patterns

- [Write-Ahead Log](#write-ahead-log): makes the memtable durable.
- [Bloom Filters](#bloom-filters): make negative lookups cheap across many SSTables.
- [B-Trees](#b-trees): the update-in-place alternative. Compare them in the [decision guide](#lsm-vs-b-tree-decision-guide).
- [Key-Range Partitioning](06-partitioning.md#key-range-partitioning): sorted files split naturally into ranges.
- [Sort-Merge Joins](10-batch-processing.md#sort-merge-joins): the same merge of sorted runs, at batch scale.

---

## B-Trees

> **Intent:** Organize data into fixed-size pages that form a shallow, balanced tree and are updated in place, so any key or key range is reachable in O(log n) page reads (in practice three or four).

### Problem

You need a general-purpose index that supports both point lookups and ordered range scans, keeps read latency predictable, and doesn't depend on a background process keeping up. Log-structured engines give up some read predictability for write throughput. Most OLTP workloads want the opposite.

### How It Works

The database is a set of pages (4 KB in SQLite by default, 8 KB in PostgreSQL, 16 KB in InnoDB), each with a page number. Interior pages hold sorted keys and child page references. Leaf pages hold keys plus either values or row pointers. Leaves are usually chained to their neighbours so range scans can walk sideways (strictly speaking this makes them B+-trees, which is what almost every database implements).

```
                        [root: 100 | 500]
                 /             |              \
       [20 | 50 | 80]   [200 | 300 | 400]   [600 | 800]
        /  |   |   \       ...                  ...
 leaf: [1..19] [20..49] [50..79] [80..99]  <-> sibling links
```

**Depth math.** With 8 KB pages and about 400 child references per interior page (8-byte keys and page pointers, plus overhead), three levels address 400³ = 64M leaf pages, about 512 GB. Four levels reach about 200 TB. The root and the second level, around 400 pages or roughly 3 MB, stay permanently cached, so a lookup costs one or two actual disk reads.

**Insert and page split.** Descend to the leaf that owns the key. If the leaf has room, insert the key in sorted position and rewrite the page. If it doesn't:

```
before:  parent [ 50 | 90 ]          leaf L = [50 52 55 61 70 77 84]  (full)
insert 66
after:   parent [ 50 | 66 | 90 ]     L = [50 52 55 61]   L' = [66 70 77 84]
```

Allocate a new page L′, move the upper half of the keys into it, and insert a separator key plus a pointer to L′ into the parent. If the parent is full, it splits too, and the split can propagate up to the root. A root split is the only operation that makes the tree deeper, which is why it stays balanced. Deletions may merge underfull siblings, though many engines tolerate sparse pages instead. Sequential-key inserts, such as auto-increment IDs, always split the rightmost leaf. InnoDB detects this and splits unevenly (leaving the old page full) to avoid half-empty pages. Random keys like UUIDv4 cause splits everywhere and leave pages around 69% full on average, which is one reason time-ordered IDs such as UUIDv7 and ULID became popular.

**Making in-place updates safe.** One logical insert can rewrite a leaf, a new sibling and a parent. A crash midway would leave a corrupted tree. There are two standard solutions:

1. **A [write-ahead log](#write-ahead-log)** records every page modification before the page is written, and recovery replays it.
2. **Copy-on-write (shadow paging).** Never overwrite a page. LMDB writes modified pages to free locations, copies every ancestor up to the root (path copying), and then commits by writing one of two alternating *meta pages* to point at the new root. A crash before the meta write leaves the old tree intact, so no WAL is needed. Readers that hold an old root see a consistent snapshot for free, which gives MVCC without version chains. Freed pages are recycled only when no live reader transaction still references them. The costs are a single writer at a time, every update rewriting the full root-to-leaf path, and a long-running reader that can stop free-space reuse and bloat the file.

**Concurrency.** Threads take short-lived *latches* on pages, descending with latch coupling (crabbing): hold the parent, latch the child, then release the parent if the child is safe from splitting. Lehman–Yao B-link trees add right-sibling pointers so that readers can recover from a concurrent split without locks. PostgreSQL's nbtree is based on this.

**Optimizations.** Interior pages store abbreviated keys (prefix compression or suffix truncation), which raises fanout. Leaf pages are laid out sequentially where possible, and fractal-tree and Bε-tree variants buffer writes inside interior nodes (TokuDB/PerconaFT).

### Tradeoffs

| | B-tree | LSM-tree |
|---|---|---|
| Point read | 1 path, predictable | Multiple structures, bloom-assisted |
| Range scan | Walk leaf chain | Merge iterators across levels |
| Write | Random page writes + WAL; small update rewrites a whole page | Sequential; amortized via compaction |
| Write amp | page_size ÷ row_size worst case (16 KB ÷ 100 B = 160×), plus WAL, plus full-page images or the doublewrite buffer | ~10–30× (leveled) |
| Space | Fragmentation, pages 50–100% full | Compressed and dense; obsolete versions until compaction |
| Tail latency | Steady | Compaction and stall spikes |
| Locking/txns | Key ranges live in one place, which makes range locks natural | Needs extra machinery |

### Proper Use Cases

- General OLTP: orders, accounts, inventory. These are read-heavy, mixed point and range queries with latency SLOs, typically on PostgreSQL, MySQL/InnoDB, SQL Server or Oracle.
- Embedded databases on phones and desktops (SQLite), where predictable reads and a single file matter more than ingest rate.
- Read-dominated key-value configuration or metadata stores that need snapshot reads (etcd's bbolt and LMDB are both copy-on-write B+-trees).
- Workloads that need serializable range locking, such as booking systems that check "no overlapping reservation in [t1, t2)".
- Secondary indexes in OLTP tables where updates are infrequent relative to reads.

### When Not to Use / Pitfalls

- **Very high ingest of small records** (time series, logs), where random page writes and per-page WAL overhead dominate. Use an LSM-tree or a columnar engine.
- **Random primary keys in clustered indexes** such as InnoDB with UUIDv4 primary keys. Expect page splits, fragmentation and poor cache locality.
- **Ignoring bloat.** MVCC engines that store old versions in the heap, like PostgreSQL, need vacuum to reclaim space, and index bloat after mass deletes calls for `REINDEX` or `pg_repack`.
- **Long readers under copy-on-write.** In LMDB and bbolt, a forgotten read transaction pins old pages and the file grows without bound.

### Real-World Systems

- **PostgreSQL** (nbtree with deduplication and suffix truncation), **MySQL/InnoDB** (clustered by primary key), **SQL Server**, **Oracle**, **SQLite**.
- **LMDB** and **bbolt** (etcd): copy-on-write B+-trees with dual meta pages.
- **WiredTiger** (MongoDB): B-tree pages kept in memory in a different format from on disk, written out copy-on-write style through checkpoints plus a journal.
- **Btrfs** and **ZFS**: copy-on-write trees at the filesystem level.
- **Modern twist:** disaggregated databases (Aurora, Neon, AlloyDB) keep the B-tree page format but replace "write pages to local disk" with "ship WAL to a storage service that materializes pages on demand."

### Related Patterns

- [Write-Ahead Log](#write-ahead-log): makes in-place page updates crash-safe.
- [SSTables and LSM-Trees](#sstables-and-lsm-trees): the log-structured alternative.
- [Secondary and Covering Indexes](#secondary-and-covering-indexes): most of these are additional B-trees.
- [Two-Phase Locking](07-transactions.md#two-phase-locking): index-range locks exploit B-tree ordering.
- [Snapshot Isolation](07-transactions.md#snapshot-isolation): copy-on-write B-trees give snapshots structurally.

---

## Write-Ahead Log

> **Intent:** Before modifying any page in place, append a description of the change to a sequential, fsynced log. After a crash, the log can redo committed work and undo uncommitted work, so the on-disk structures always return to a consistent state.

### Problem

Disks guarantee atomicity only at the sector level (512 B or 4 KB), while database pages are 8 to 16 KB. A single logical operation, such as a B-tree split or an update to a row and three indexes, touches several pages. If the machine dies partway through, you get torn pages and structures that disagree with each other. Forcing every modified page to disk at commit would also be ruinously slow, because commits would cost many random writes.

### How It Works

**The rule:** a modified page may not be written to disk until the log records describing its change are durable. That is the *write-ahead* invariant. A commit is durable once its commit record is fsynced to the log; the data pages can be written lazily, much later.

```
Txn T42: UPDATE accounts SET bal=bal-100 WHERE id=7

 WAL (sequential)                               Buffer pool (random, lazy)
 LSN 1001 [T42 update page 88 slot 3: 500->400]   page 88 (dirty, pageLSN=1001)
 LSN 1002 [T42 update idx page 12 ...]            page 12 (dirty, pageLSN=1002)
 LSN 1003 [T42 COMMIT]  <-- fsync here; ack client
          ... later ...
 checkpoint: flush dirty pages, record redo start point
```

- **Log sequence numbers (LSNs)** are monotonically increasing positions in the log. Each page stores the LSN of the last change applied to it (`pageLSN`). During redo, a record is applied only if `record.LSN > pageLSN`, which makes replay idempotent.
- **ARIES-style recovery** proceeds in three steps. *Analysis* scans from the last checkpoint to find dirty pages and in-flight transactions. *Redo* repeats history, replaying everything from the oldest dirty page's recovery LSN. *Undo* rolls back transactions that never committed, writing compensation log records so that undo itself is crash-safe.
- **Checkpoints** bound recovery time by flushing dirty pages and recording where redo must begin. Older log segments can then be recycled, archived for point-in-time recovery, or shipped to replicas.
- **Torn-page protection.** PostgreSQL writes a *full-page image* into the WAL the first time a page is modified after each checkpoint (`full_page_writes`). InnoDB instead writes pages to a *doublewrite buffer* first and then to their final location. Either way, a torn page can be rebuilt.
- **Group commit.** fsync is the expensive part (roughly 0.05 to 2 ms on NVMe with power-loss protection, and far more on cloud block storage). Batching the commit records of many concurrent transactions into one fsync takes throughput from hundreds to tens of thousands of commits per second.
- **Physical vs logical records.** Physical records ("bytes at page 88 offset 412") are precise but tied to a storage format. Logical records ("row 7 changed") are portable. Many engines are *physiological*, meaning physical to a page and logical within it. This choice matters later for [replication log formats](05-replication.md#replication-log-formats) and [change data capture](11-stream-processing.md#change-data-capture).

**In LSM engines** the WAL is simpler: it is a redo-only log of memtable inserts, discarded once the memtable is flushed. **In SQLite** you choose between a rollback journal (copy the old page out, then overwrite in place) and WAL mode (append new pages to `-wal`; readers consult the WAL index first; a periodic checkpoint copies pages back).

### Tradeoffs

- Every change is written at least twice: once to the log and once to the page, or three times with doublewrite or full-page images. This is the main write-amplification cost of B-tree engines.
- Commit latency is bounded by fsync latency, so the log device's sync performance matters more than its bandwidth.
- Relaxing durability helps a lot (`synchronous_commit=off`, `innodb_flush_log_at_trx_commit=2`): you can lose the last few hundred milliseconds of acknowledged commits, but not consistency.
- Copy-on-write B-trees avoid a WAL entirely but serialize writers and rewrite every ancestor page, which makes them a better fit for read-heavy stores.

### Proper Use Cases

- Any update-in-place engine that must survive power loss. This is the default in PostgreSQL, InnoDB, SQL Server and Oracle.
- Feeding physical replicas, since streaming the WAL to standbys is the cheapest way to keep a byte-identical copy.
- Point-in-time recovery, by archiving WAL segments next to base backups (pgBackRest, WAL-G, Barman).
- Logical decoding for change data capture, as with PostgreSQL's logical replication slots feeding Debezium.
- Disaggregated storage, where the log *is* the database: Aurora ships only redo to six storage replicas across three AZs, and Neon's safekeepers replicate the WAL with Paxos while pageservers materialize pages.

### When Not to Use / Pitfalls

- **fsync lies.** Consumer disks without power-loss protection, virtualized storage and misconfigured RAID controllers can acknowledge a sync before the data is durable. PostgreSQL's 2018 "fsyncgate" showed that retrying a failed fsync could silently lose data on Linux, and PostgreSQL now panics on fsync failure rather than retrying.
- **WAL as an unbounded queue.** An inactive logical replication slot retains WAL indefinitely and can fill the disk. Monitor slot lag and set `max_slot_wal_keep_size`.
- **Putting the WAL on slow or shared storage** raises commit latency for every transaction.
- **Assuming the WAL makes you crash-proof against bugs.** It protects against crashes, not against corruption that is faithfully logged and replayed.

### Real-World Systems

- **PostgreSQL** (WAL with full-page writes; physical streaming and logical decoding), **MySQL/InnoDB** (redo log, undo logs and doublewrite buffer, plus the separate binlog for replication with two-phase commit between them), **SQLite** WAL mode, and the **RocksDB/LevelDB** memtable WAL.
- **etcd, ZooKeeper, Kafka KRaft:** the Raft or ZAB log is effectively a replicated WAL for a state machine.
- **Aurora, Neon, Socrates (Azure SQL Hyperscale):** log-centric disaggregated architectures.

### Related Patterns

- [Append-Only Log](#append-only-log): the WAL is one.
- [B-Trees](#b-trees): the main consumer of the WAL, with copy-on-write as the alternative.
- [Replication Log Formats](05-replication.md#replication-log-formats): shipping the WAL is one of the options.
- [ACID Transactions](07-transactions.md#acid-transactions): the WAL implements atomicity and durability.
- [Change Data Capture](11-stream-processing.md#change-data-capture): reads the log as a change stream.

---

## Secondary and Covering Indexes

> **Intent:** Maintain additional sorted structures over non-primary columns, optionally carrying extra columns, so queries can find rows by any attribute and sometimes answer entirely from the index without touching the table.

### Problem

The primary key index answers only "find row by ID." Real queries filter by email, by `(tenant_id, created_at)`, by geography or by text. Without a supporting index each of them becomes a full scan. Every index, though, is another structure that each write must update, and badly chosen ones cost write throughput and memory without helping reads.

### How It Works

**Secondary index basics.** Keys are not unique, so either each index entry maps a key to a list of row identifiers (a postings list, as in an inverted index), or the row identifier is appended to the key to make each entry unique (`(email, rowid)`). Most B-tree engines do the latter.

**Where the row lives:**

```
Heap-organized (PostgreSQL)                  Index-organized / clustered (InnoDB)
idx_email: email -> (page,slot) TID          PRIMARY: id -> full row  (clustered B-tree)
             |                               idx_email: email -> id   (secondary)
             v                                            |
heap page 412 slot 7: full row                            v
                                             second B-tree descent on PRIMARY
```

- **Heap file + pointer.** Indexes point at a physical location. An update that grows a row and moves it must either update every index or leave a forwarding pointer. PostgreSQL's HOT (heap-only tuple) updates avoid touching indexes when no indexed column changes and the new version fits on the same page.
- **Clustered index.** The table *is* the primary-key B-tree. Secondary indexes store the primary key, so a secondary lookup costs two tree descents (InnoDB). A wide primary key therefore bloats every secondary index.
- **Covering index.** The index carries enough columns to answer the query on its own. You get this either by making those columns part of the key or by attaching them as non-key payload: `INCLUDE` in PostgreSQL 11+ and SQL Server, or the implicit PK columns in InnoDB secondaries.

**Worked example.** The query is `SELECT email FROM users WHERE tenant_id = 42 AND created_at >= '2026-09-01' ORDER BY created_at`.

- An index on `(tenant_id)` alone: seek to 42, then for each of 2M tenant rows fetch the heap page and filter by date. That is about 2M random reads.
- An index on `(tenant_id, created_at)`: seek to `(42, 2026-09-01)` and scan forward through the 30K matching rows in order, with no sort. That is still 30K heap fetches.
- An index on `(tenant_id, created_at) INCLUDE (email)`: the same seek, and the answer comes straight from the leaf pages. PostgreSQL can use an *index-only scan* only for heap pages marked all-visible in the visibility map, so vacuum frequency affects this plan.

**Multi-column and multidimensional.** A concatenated index on `(a, b, c)` serves predicates on `a`, on `a, b` and on `a, b, c`, but not on `b` alone (the leftmost-prefix rule). For genuinely 2-D queries such as latitude/longitude bounding boxes or time × value ranges, use an R-tree (PostGIS via GiST), a space-filling curve (Z-order or Hilbert) that maps 2-D to 1-D, or hierarchical cells (geohash, S2, H3).

**Fuzzy and full-text.** Inverted indexes map terms to postings lists. Lucene keeps its term dictionary as a finite-state transducer, so a Levenshtein automaton can intersect with it to find all terms within edit distance 2 without scanning the dictionary.

**Vector indexes**, a modern addition, store embeddings in approximate nearest-neighbor structures (HNSW graphs, IVF partitions, DiskANN). pgvector, Elasticsearch, OpenSearch and dedicated vector databases expose them as just another secondary index, with recall-versus-latency knobs.

### Tradeoffs

- Each index adds a write and WAL record on every insert, plus an update whenever an indexed column changes. Five indexes on a table can multiply the cost of each insert several times over and generate proportionally more WAL.
- Covering indexes duplicate column data, so they are larger and fewer of them fit in cache, and they must be updated when the included columns change.
- Clustered tables make primary-key range scans fast and secondary lookups slower; heap tables do the reverse.
- In LSM engines a secondary index is another key range. Updating it requires reading the old value to delete the old index entry, which adds a read to every write (MyRocks mitigates this with single-delete and merge operators).

### Proper Use Cases

- Multi-tenant SaaS tables, where `(tenant_id, …)` composite indexes keep each query inside one tenant's slice.
- Hot dashboard queries such as "latest N orders for a customer," served entirely by an index-only scan on `(customer_id, created_at DESC) INCLUDE (status, total)`.
- Uniqueness enforcement on natural keys such as email or external IDs through unique secondary indexes.
- Geospatial "nearby" queries with PostGIS GiST or H3-cell indexes.
- Product search with typo tolerance and facets in Elasticsearch or OpenSearch.
- Partial indexes for skewed predicates (`WHERE status = 'pending'`), indexing only the 1% of rows a queue worker polls.

### When Not to Use / Pitfalls

- **Indexing everything.** Unused indexes cost writes, memory and vacuum time. Audit them with `pg_stat_user_indexes` or `sys.schema_unused_indexes`.
- **Low-selectivity indexes** on boolean or enum columns rarely beat a scan, unless the index is partial or the engine uses bitmaps.
- **Wrong column order** in composite indexes: put equality predicates first and range or sort columns last.
- **Expecting covering scans after a mass update** in PostgreSQL. The visibility map is stale until vacuum runs.
- **Distributed secondary indexes** have their own consistency problems. See the partitioning patterns.

### Real-World Systems

- **PostgreSQL:** B-tree, hash, GiST, SP-GiST, GIN, BRIN (block-range min/max, tiny and suited to append-ordered tables), `INCLUDE`, partial and expression indexes.
- **MySQL/InnoDB:** clustered primary key, secondary indexes holding the PK, and functional indexes since 8.0.
- **SQL Server:** clustered and nonclustered indexes with `INCLUDE`, filtered indexes, and columnstore indexes.
- **MongoDB:** compound, multikey (array), partial, wildcard and TTL indexes.
- **Elasticsearch/Lucene:** inverted indexes, BKD trees for numbers and geo, and HNSW for vectors.
- **DynamoDB:** global and local secondary indexes, which are asynchronously maintained projections, essentially covering indexes with eventual consistency.

### Related Patterns

- [B-Trees](#b-trees): the usual structure behind each index.
- [Document-Partitioned Secondary Indexes](06-partitioning.md#document-partitioned-secondary-indexes) and [Term-Partitioned Secondary Indexes](06-partitioning.md#term-partitioned-secondary-indexes): what happens when the data is distributed.
- [Materialized Views and Data Cubes](#materialized-views-and-data-cubes): a covering index is a narrow, automatically maintained materialized view.
- [Normalization vs Denormalization](02-data-models-and-query-languages.md#normalization-vs-denormalization): covering indexes are controlled denormalization.

---

## Bloom Filters

> **Intent:** Use a compact bit array and k hash functions to answer "is this key definitely absent?" in memory, accepting a tunable false-positive rate, so the engine can skip disk reads for keys that aren't there.

### Problem

In an LSM-tree, a lookup for a missing key must check the memtable and every SSTable that could contain it, which can mean a disk read per level. The same issue appears in distributed joins (shipping rows that won't match), caches (filling with one-hit wonders) and remote lookups. Keeping every key in memory is too expensive; you want a probabilistic summary that costs a few bits per key.

### How It Works

A bloom filter is an array of m bits, initially all zero, plus k independent hash functions mapping keys to positions 0…m−1.

```
insert("apple"): h1=3  h2=11  h3=17  -> set bits 3, 11, 17
insert("pear"):  h1=6  h2=11  h3=21  -> set bits 6, 11, 21

bit: 0 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23
     0 0 0 1 0 0 1 0 0 0  0  1  0  0  0  0  0  1  0  0  0  1  0  0

query("plum"): h=3, 6, 21 -> all set -> "maybe present" (false positive)
query("fig"):  h=3, 9, 17 -> bit 9 is 0 -> "definitely absent"
```

- **No false negatives:** an inserted key always has all of its bits set.
- **False positives:** other keys may have collectively set all k bits of a key that was never inserted.
- **Practical hashing:** compute two hashes and derive the rest as gᵢ(x) = h₁(x) + i·h₂(x) (Kirsch–Mitzenmacher). This performs as well as k independent hashes at a fraction of the cost.

**False-positive math.** After inserting n keys, the probability that a given bit is still 0 is (1 − 1/m)^(kn) ≈ e^(−kn/m). A false positive requires all k probed bits to be 1:

  **p ≈ (1 − e^(−kn/m))^k**

That expression is minimized at **k = (m/n)·ln 2**, giving **m/n = −ln p / (ln 2)² ≈ 1.44·log₂(1/p)** bits per key.

**Worked example.** Take 1M keys and 10M bits (10 bits/key, 1.2 MB). The optimal k = 10 × 0.693 ≈ 7, so p = (1 − e^(−0.7))^7 = 0.5034^7 ≈ **0.82%**. For a store with 100M keys and a 1% target you need 100M × 9.6 bits ≈ 120 MB of filter with k = 7. Each extra 4.8 bits per key divides the FP rate by about 10.

| Bits/key | Optimal k | False-positive rate |
|---|---|---|
| 5 | 3–4 | ~9.2% |
| 8 | 5–6 | ~2.2% |
| 10 | 7 | ~0.82% |
| 16 | 11 | ~0.046% |
| 20 | 14 | ~0.0067% |

**In an LSM read path,** each SSTable (or each partition of one) carries a filter. A point lookup for an absent key probes about L filters in memory and does near-zero disk reads. With 1% FP across 6 levels, an absent-key lookup costs about 0.06 expected wasted block reads.

**Variants:**

- **Blocked bloom filters** confine all k bits to one 64-byte cache line, giving one cache miss per probe at a slightly higher FP rate.
- **Counting bloom filters** support deletion by using small counters in place of bits.
- **Cuckoo filters** support deletion and beat bloom filters on space below about 3% FP.
- **Xor, binary fuse and Ribbon filters** are static, built once over a known key set, and roughly 15 to 30% smaller than a bloom filter at the same FP rate. That suits immutable SSTables: RocksDB offers Ribbon filters.
- **Prefix bloom filters** hash only a key prefix so that prefix-bounded scans can skip files. **Range filters** (SuRF, Rosetta) target arbitrary ranges.

### Tradeoffs

- Memory scales linearly with key count. At 10 bits per key, a 10B-key store needs about 12 GB of filters, which compete with the block cache.
- The filters help negative lookups, and positive lookups only to the extent that they skip files that don't hold the key. They do nothing for full range scans.
- A standard filter cannot shrink or delete, and resizing means rebuilding. The insert count must be estimated in advance or the FP rate degrades.
- Hashing costs CPU on every probe, which is negligible next to I/O but visible in fully cached workloads.

### Proper Use Cases

- **LSM point lookups:** Cassandra's `bloom_filter_fp_chance` per table, and RocksDB's `bits_per_key` (10 is the classic default) with filters partitioned for large SSTables.
- **Insert-if-absent workloads** (deduplication, idempotency checks) where most keys are new, so most lookups are negative.
- **Distributed join pruning:** build a filter over the small side's join keys and push it to the scan of the big side (Spark runtime filters, Impala and Trino dynamic filtering) to drop non-matching rows before the shuffle.
- **Parquet and ORC column bloom filters** for high-cardinality equality predicates (for example `WHERE user_id = ?`), where min/max statistics are useless.
- **CDN cache admission:** only cache an object on its second request, using a filter to remember first sightings and keep one-hit wonders out of the cache.
- **Avoiding remote calls:** a client-side filter of known-bad URLs or revoked tokens, checking the server only on a hit.

### When Not to Use / Pitfalls

- **When a false positive is unacceptable** (authorization decisions) without an exact second check. The filter can only short-circuit a "no."
- **Range-heavy workloads** need prefix or range filters, or nothing at all, rather than whole-key filters.
- **Underestimating n:** the FP rate climbs steeply as the filter overfills. At twice the planned keys, a 1% filter degrades to roughly 15%.
- **Memory-constrained deployments:** sometimes it's better to disable filters on the bottommost LSM level, which RocksDB supports through `optimize_filters_for_hits`, because most hits are found there anyway.

### Real-World Systems

- **RocksDB, LevelDB, Cassandra, ScyllaDB, HBase, Bigtable:** per-SSTable filters.
- **Parquet** (split-block bloom filters per column chunk) and **ORC**.
- **Spark, Trino, Impala:** runtime and dynamic filters for joins.
- **PostgreSQL `bloom` extension:** a multi-column signature index.
- **Redis Stack and Valkey modules:** bloom and cuckoo filter data types.

### Related Patterns

- [SSTables and LSM-Trees](#sstables-and-lsm-trees): the primary consumer.
- [Column-Oriented Storage](#column-oriented-storage): filters and zone maps are complementary pruning tools.
- [Broadcast Hash Joins](10-batch-processing.md#broadcast-hash-joins): runtime filters extend the "ship the small side" idea.
- EIP: Idempotent Receiver (see the `enterprise-integration-patterns` skill): a bloom filter in front of an exact dedup store reduces lookups.

---

## Column-Oriented Storage

> **Intent:** Store each column of a table contiguously rather than each row, so analytic queries read only the columns they reference, compress them heavily, and process them in CPU-efficient batches.

### Problem

Transaction processing and analytics have opposite access patterns:

| | OLTP | OLAP |
|---|---|---|
| Typical query | Fetch or update a few rows by key | Aggregate over millions to billions of rows |
| Columns touched | Most columns of a row | 3–10 of 100+ columns |
| Writes | Small, random, low-latency | Bulk loads or streams |
| Users | End users through an application | Analysts, BI tools, ML pipelines |
| Data size | GB–TB of current state | TB–PB of history |
| Bottleneck | Seek latency, concurrency | Disk/network bandwidth, CPU per row |

A fact table might have 200 columns and 10 billion rows. A query such as "revenue by store for fruit sales in Q3" touches four columns. A row store must read every byte of every row it scans, which is about 50× more I/O than necessary, and it decodes whole tuples one at a time.

### How It Works

**Layout.** Each column is stored separately, and all columns keep rows in the *same order*, so the 7th value in `store_id` and the 7th value in `amount` belong to the same row. Reconstructing a row means reading position *i* from each column.

```
Row store:    [d1,s3,p69,q1,$4.50][d1,s3,p69,q3,$13.5][d1,s7,p74,q1,$2.0]...
Column store: date:    d1 d1 d1 d1 ...
              store:   3  3  3  7  7  3  3  3  3  9  9  9
              product: 69 69 74 31 31 ...
              amount:  4.5 13.5 2.0 ...
```

**Compression.** A column holds values of one type, often with low cardinality or long runs, so it compresses far better than rows. Typical ratios are 5 to 20×.

- *Dictionary encoding:* replace strings with small integer codes.
- *Bitmap encoding:* for a column with n distinct values, keep one bitmap per value. Take the `store` column above (12 rows):

  ```
  store=3: 1 1 1 0 0 1 1 1 1 0 0 0
  store=7: 0 0 0 1 1 0 0 0 0 0 0 0
  store=9: 0 0 0 0 0 0 0 0 0 1 1 1
  ```

- *Run-length encoding* of those bitmaps, as alternating run lengths starting with zeros: `store=3 → 0,3,2,4,3`, `store=7 → 3,2,(rest 0)`, `store=9 → 9,3`. Sparse bitmaps collapse to a few bytes.
- *Predicates become bitwise operations:* `WHERE store IN (3, 9)` is `bitmap3 OR bitmap9 = 111001111111`, and `AND product = 31` intersects with another bitmap. These are word-at-a-time or SIMD operations over compressed data. Roaring bitmaps (chunked containers that are either arrays, bitmaps or runs) are the modern standard.
- *Others:* delta encoding for sorted timestamps, frame-of-reference and bit-packing for small integers, and general-purpose codecs (LZ4, Zstd) on top.

**Sort order.** Choose a sort key based on the common filters, for example `(date, store_id)`. Sorting is applied to whole rows, so every column is permuted identically. The first sort column then becomes long runs (millions of identical dates compress to almost nothing), the second compresses well within each run, and later columns gain less. Range filters on the sort key read only a contiguous slice. Some systems store *different sort orders on different replicas* (C-Store, Vertica projections) and route each query to the best one. Zone maps (min/max per block or granule) give coarse pruning on every column for free.

**Writes.** Inserting into sorted, compressed columns in place is impractical, so column stores use an LSM-like approach. Writes land in a row-oriented or in-memory buffer and are periodically merged into new sorted column files (Vertica's WOS/ROS, ClickHouse *parts*, Snowflake micro-partitions, Delta and Iceberg data files plus delete files). Queries combine both.

**Vectorized execution.** Classic engines pull one tuple at a time through an iterator tree (the Volcano model), paying a virtual call and type-dispatch overhead per value. Vectorized engines pass *batches* of about 1,000 to 4,000 column values between operators. Each operator runs a tight, branch-light loop over a primitive array that fits in L1 cache and auto-vectorizes to SIMD. Filters produce selection vectors or bitmaps instead of copying rows, and *late materialization* defers stitching columns into rows until after filtering. The alternative is query compilation: HyPer/Umbra and Spark's whole-stage codegen JIT-compile the pipeline into fused loops. Both approaches beat Volcano by an order of magnitude on analytic queries.

**Modern developments.**

- **Parquet and ORC on object storage** are the de facto open columnar formats. A file is split into *row groups* (around 128 MB); each holds a *column chunk* per column, divided into compressed, encoded *pages*, with a footer carrying schema and per-chunk min/max statistics. Engines fetch the footer, prune row groups by statistics, then issue byte-range GETs for only the needed column chunks. That is column pruning across the network.
- **Lakehouse table formats** (Iceberg, Delta Lake, Hudi) add a transactional metadata layer over those files: snapshots, manifests with per-file stats, schema evolution and row-level deletes. This lets many engines (Spark, Trino, Snowflake, DuckDB, Flink) share one copy of the data.
- **ClickHouse MergeTree** writes each insert as an immutable part of column files sorted by `ORDER BY` and indexed by a *sparse primary index* with one entry per 8,192-row granule. Background merges combine parts, an LSM-tree for columns. Variants (Replacing, Summing, Aggregating) apply logic during merges.
- **DuckDB** is an in-process, vectorized columnar engine (the "SQLite for analytics") that queries local files and Parquet on S3 directly. It shows that a single laptop handles surprisingly large analytics.

### Tradeoffs

- Point lookups and single-row updates are slow, because reconstructing a row touches every column file and updates rewrite blocks.
- Write paths are batch-friendly but row-at-a-time unfriendly. Many tiny inserts cause part or file explosion, as with ClickHouse's "too many parts" error or the small-files problem in data lakes.
- Sort order is a design decision with lasting consequences. Re-sorting large tables is expensive, and only the first one or two sort columns get the big benefit.
- In return, analytic scans need 10 to 100× less I/O and run 10 to 100× faster on CPU.

### Proper Use Cases

- Enterprise data warehouses for BI dashboards over years of sales, clickstream or finance facts (Snowflake, BigQuery, Redshift, Synapse).
- Real-time product analytics (event counts, funnels, p99 latency by endpoint) in ClickHouse, Druid or Pinot, with second-level freshness.
- Observability backends storing logs, traces and metrics in columns for cheap compression and fast aggregation.
- Data-lake feature stores and ML training sets as Parquet on S3 managed by Iceberg or Delta.
- Ad-hoc local analysis of multi-GB CSV or Parquet exports with DuckDB, with no cluster at all.
- HTAP: a columnar replica alongside the row store (TiDB TiFlash, SQL Server columnstore, SingleStore, AlloyDB's columnar engine) so operational and analytic queries don't contend.

### When Not to Use / Pitfalls

- **OLTP** with frequent single-row reads and writes.
- **Confusing "wide-column" with "columnar."** Cassandra and Bigtable column families are stored row-wise within each family; they are not column stores for analytics.
- **`SELECT *` habits** throw away the main advantage.
- **Small-file and too-many-parts problems** from streaming tiny batches. Buffer inserts, or rely on compaction services (Iceberg rewrite actions, Delta OPTIMIZE).
- **Ignoring sort and cluster keys,** which leaves you with zone maps that prune nothing.

### Real-World Systems

- **Warehouses:** Snowflake, BigQuery (Capacitor format), Redshift, Vertica, Teradata columnar, SAP HANA.
- **Real-time OLAP:** ClickHouse, Apache Druid, Apache Pinot, StarRocks, Apache Doris.
- **Engines:** DuckDB, DataFusion, Velox, Databricks Photon, Polars.
- **File and table formats:** Parquet, ORC, Arrow (in-memory columnar interchange), Iceberg, Delta Lake, Hudi.

### Related Patterns

- [Materialized Views and Data Cubes](#materialized-views-and-data-cubes): star schemas and precomputed aggregates over columnar facts.
- [SSTables and LSM-Trees](#sstables-and-lsm-trees): the same buffered-then-merged write strategy.
- [Bloom Filters](#bloom-filters): complementary pruning for equality predicates.
- [Dataflow Engines](10-batch-processing.md#dataflow-engines): Spark and Flink read and write these formats.
- [Immutable Batch Outputs](10-batch-processing.md#immutable-batch-outputs): Parquet and Iceberg files are written once and swapped atomically.

---

## Materialized Views and Data Cubes

> **Intent:** Precompute and store query results, from a single aggregate up to a full grid of aggregates over several dimensions, so frequent analytic queries read a small stored answer instead of rescanning raw facts.

### Problem

Even a fast column store pays per row scanned. Dashboards that refresh every minute, run the same `SUM(revenue) GROUP BY day, region` for thousands of users, and must answer in under 100 ms cannot afford to scan billions of fact rows each time. Normalized warehouse schemas also force joins on every query.

### How It Works

**Warehouse schemas.** Analytic data is usually modelled as a **star schema**: a central *fact table* where each row is one event (a sale line, a click, a shipment), holding numeric measures and foreign keys to *dimension tables* that describe the who, what, where and when.

```
                 dim_date(date_key, day, week, month, quarter, is_holiday)
                         |
dim_store ---- fact_sales(date_key, store_key, product_key, customer_key,
(store_key,     |         promo_key, qty, net_price, discount)
 city, region)  |
                dim_product(product_key, sku, name, brand, category)
                         |
           (snowflake: category_key -> dim_category(category, department))
```

A **snowflake schema** normalizes dimensions further into sub-dimensions (product → category → department). That saves space and keeps hierarchies consistent but adds joins, so star schemas dominate in practice because analysts and BI tools find them simpler. Fact tables are long and wide; dimension tables are comparatively small and get denormalized aggressively. Date dimensions in particular carry precomputed attributes such as holiday flags and fiscal periods.

**Materialized views.** A view is a stored query. A *materialized* view stores the query's *result* as a table and must be kept up to date when the base data changes:

- *Full refresh:* recompute everything on a schedule (PostgreSQL `REFRESH MATERIALIZED VIEW [CONCURRENTLY]`). This is simple and its staleness is bounded by the schedule.
- *Incremental maintenance:* apply deltas. For distributive aggregates (SUM, COUNT, MIN/MAX on inserts only), an inserted row updates one group. AVG keeps SUM and COUNT. COUNT DISTINCT keeps sketches (HyperLogLog) or exact sets. Joins require delta rules for each side, which is where differential and incremental view maintenance research comes in.
- *Query rewriting:* the optimizer transparently answers a query from a matching view (Oracle, Snowflake, BigQuery, Redshift).

**Data cubes (OLAP cubes).** A materialized view that is a grid of aggregates grouped by *every* combination of a set of dimensions:

```
Cube over (date, product, store), measure SUM(net_price):

            store=1   store=2   ...  ALL
product=31   ...       ...           Σ over stores
product=32   ...       ...
...
ALL          Σ over products ...     grand total      (one 2-D slice per date)
```

`GROUP BY CUBE(date, product, store)` produces 2³ = 8 groupings, from the full detail down to the grand total. Querying "sales of product 31 across all stores yesterday" becomes a single cell read. **Worked example:** with 1,095 days, 50,000 products and 2,000 stores the full cube has about 1.1 × 10¹¹ potential cells. Because most combinations never occur it is sparse, which is why real systems materialize only selected groupings (aggregation groups in Kylin, rollup tables in Druid and Pinot, and partial cubes).

### Tradeoffs

| | Query raw facts | Materialized view | Full cube |
|---|---|---|---|
| Query latency | Seconds–minutes | ms–seconds | ms |
| Flexibility | Any question | Questions matching the view | Only cube dimensions and measures |
| Freshness | Live | Refresh lag or incremental cost | Usually batch-built |
| Storage | 1× | + view size | Can explode combinatorially |
| Write cost | None extra | Maintenance per change | Rebuild or incremental per change |

You trade flexibility and write-time cost for read speed. A cube cannot answer "revenue for customers who bought X and then Y" unless it was built for that question.

### Proper Use Cases

- Executive and operational dashboards with fixed KPIs (daily revenue by region and channel) served from rollup tables.
- Multi-tenant SaaS usage metering: per-tenant hourly counters maintained incrementally from an event stream, so billing reads small tables.
- ClickHouse `AggregatingMergeTree` targets fed by materialized views (insert triggers) to keep per-minute p50/p99 latency sketches for monitoring.
- Druid or Pinot ingest-time rollup of ad impressions to `(minute, campaign, country)`, reducing raw volume by 10 to 100×.
- dbt incremental models that rebuild only the newest partitions of derived tables in Snowflake or BigQuery each hour.
- Streaming materialized views (Materialize, RisingWave, Flink SQL) that keep join-plus-aggregate results continuously fresh for low-latency serving.

### When Not to Use / Pitfalls

- **Ad-hoc exploration.** Analysts need the raw facts; cubes constrain the questions they can ask.
- **Non-decomposable metrics** (exact distinct counts, medians) cannot be rolled up from lower-level aggregates. Store sketches (HLL, t-digest, KLL), not finished numbers.
- **High-cardinality cube dimensions** such as user ID cause combinatorial explosion.
- **Silent staleness.** Dashboards should show a "data as of" time, and full refreshes of large views can lock or contend with base tables.
- **View maintenance on hot OLTP tables,** where synchronous incremental maintenance moves analytic cost onto the write path.

### Real-World Systems

- **Oracle, SQL Server (indexed views), PostgreSQL, Snowflake, BigQuery, Redshift:** materialized views, with automatic query rewrite in several of them.
- **ClickHouse:** insert-triggered materialized views writing into Summing or Aggregating MergeTree tables.
- **Apache Kylin, SSAS Multidimensional:** precomputed cubes. **Druid and Pinot:** ingest-time rollup and star-tree indexes.
- **Materialize, RisingWave, Feldera, Flink SQL:** incrementally maintained streaming views.

### Related Patterns

- [Column-Oriented Storage](#column-oriented-storage): the substrate under most warehouses and cubes.
- [Normalization vs Denormalization](02-data-models-and-query-languages.md#normalization-vs-denormalization): star versus snowflake is that tradeoff.
- [Derived Data Integration](12-future-of-data-systems.md#derived-data-integration): views are derived data.
- [Stream-Table Joins](11-stream-processing.md#stream-table-joins): how streaming views stay fresh.
- [Write Path and Read Path](12-future-of-data-systems.md#write-path-and-read-path): materialization shifts work from reads to writes.

---

## In-Memory Databases

> **Intent:** Keep the entire dataset in RAM as the primary copy and use disk only for durability (logs and snapshots), eliminating the cost of encoding data into disk-oriented structures and enabling data models that are impractical on disk.

### Problem

Disk-oriented engines are designed around the assumption that most data isn't in memory: buffer pools, page layouts, latching, pointer swizzling and serialization to disk formats. When the working set (or the whole dataset) fits in RAM, which is common now that servers hold 1 to 4 TB, that machinery dominates CPU time. Studies of classic OLTP engines found that only a small fraction of instructions did "useful work"; buffer management, locking, latching and logging consumed most of the rest.

### How It Works

**The speedup is not mainly from avoiding disk reads.** A disk-based engine with enough RAM already serves reads from its buffer pool or the OS page cache. The win comes from *not having to encode in-memory data structures into a page-based on-disk form*. An in-memory engine can use pointer-rich structures (skiplists, hash tables, adaptive radix trees, Bw-trees) and direct references, with no buffer pool indirection.

**Durability options:**

- An append-only command log or WAL (Redis AOF, VoltDB command logging) plus periodic snapshots (Redis RDB via `fork()` and copy-on-write) to bound replay time.
- Replication to other in-memory nodes, possibly across AZs, treating a single machine's RAM as volatile.
- Battery-backed or non-volatile memory. Intel Optane persistent memory is now discontinued, but CXL-attached memory is reviving tiered-memory designs.

**Data models only practical in memory.** Redis offers sorted sets (a skiplist plus hash, giving O(log n) rank queries), priority queues, HyperLogLog, streams and geo indexes. These are awkward to map to pages but trivial with pointers.

**Concurrency.** VoltDB and H-Store run each partition single-threaded and execute stored procedures serially, with no locks or latches at all (see Actual Serial Execution). Hekaton uses lock-free MVCC with optimistic validation. SingleStore uses lock-free skiplists.

**Anti-caching (larger-than-memory).** Rather than a disk database caching hot pages in RAM, an in-memory database *evicts cold records* to disk and pulls them back on access:

```
access(rec 9182)
   -> in-memory index lookup
   -> record evicted? -> tombstone in memory points to anti-cache block on disk
   -> abort/park txn, fetch block asynchronously, merge back into memory
   -> restart txn
```

Unlike OS swapping, eviction works at the granularity of *records* tracked with an LRU chain or sampling, not 4 KB pages that mix hot and cold rows. The database also knows which transaction needs the data and can avoid blocking a worker thread on I/O. H-Store pioneered the term. Similar ideas appear in SQL Server Hekaton's Project Siberia research, Aerospike (index in RAM, records on SSD) and Redis on Flash.

### Tradeoffs

- **Cost:** RAM costs roughly 20 to 50× more per GB than NVMe SSD. Paying that for cold data is waste, which is what anti-caching and tiering address.
- **Recovery time:** restarting means reloading the snapshot plus replaying the log, which takes minutes for hundreds of GB. Replicas or fast restart from shared memory are needed for availability.
- **Fork snapshots** double memory usage in the worst case under write-heavy load, because every page touched during the snapshot gets copied.
- **In return:** microsecond-level latency, 100K to 1M+ operations per second per core for simple operations, and rich data structures.

### Proper Use Cases

- Leaderboards and rate limiters in Redis or Valkey sorted sets and counters, updated thousands of times per second.
- Session stores, feature flags and hot caches in front of a primary database, where losing the last second of writes is tolerable or the data is reconstructible.
- High-frequency OLTP with short transactions (telecom billing, ad bidding, fraud scoring) on VoltDB or SingleStore rowstore.
- SAP HANA for combined ERP transactions and analytics on one in-memory columnar copy.
- Real-time feature serving for ML models, where p99 under 2 ms requires RAM-resident data (Redis, Aerospike, Dragonfly).
- Anti-caching or tiered designs where the hot set is about 10% of a multi-TB dataset, such as a recent-orders hot tier plus a cold archive.

### When Not to Use / Pitfalls

- **Treating Redis as a durable system of record by default.** Default persistence (periodic RDB) can lose minutes of writes, and asynchronous replication loses acknowledged writes on failover.
- **Datasets growing faster than RAM budgets.** Plan tiering or sharding before memory runs out, not after the OOM killer acts.
- **Ignoring fork cost and transparent huge pages,** which cause latency spikes during snapshots.
- **Assuming in-memory means strongly consistent.** Replication and failover semantics, not RAM, determine correctness.

### Real-World Systems

- **Redis and Valkey** (single-threaded command execution, AOF/RDB), **Dragonfly** and **KeyDB** (multi-threaded Redis-compatible), and **Memcached** (cache only, no persistence).
- **VoltDB/Volt Active Data**, **SingleStore** (in-memory rowstore plus disk columnstore), **SAP HANA**, **SQL Server In-Memory OLTP (Hekaton)**, **Oracle TimesTen**.
- **Aerospike:** hybrid, with the index in DRAM and data on SSD (anti-caching in spirit). **Apache Ignite** and **Hazelcast:** in-memory data grids with disk persistence.

### Related Patterns

- [Hash Index](#hash-index): the in-memory index pattern, before values move into memory too.
- [Write-Ahead Log](#write-ahead-log): command logs and AOF provide durability.
- [Actual Serial Execution](07-transactions.md#actual-serial-execution): single-threaded in-memory partitions remove locking entirely.
- [Single-Leader Replication](05-replication.md#single-leader-replication): the usual way to survive a node losing its RAM.

---

## LSM vs B-Tree Decision Guide

Neither family wins universally. Benchmark with *your* key sizes, value sizes, read/write mix and hardware, and measure p99 under sustained load, not just short bursts, because LSM compaction debt shows up minutes later.

| Factor | Favors LSM-tree | Favors B-tree |
|---|---|---|
| Write rate | Sustained high ingest of small records | Moderate writes |
| Read pattern | Recent-key or range-by-prefix; negative lookups (with bloom filters) | Random point reads with strict p99; mixed scans |
| Update pattern | Blind writes or upserts with no read-before-write | Read-modify-write on existing rows |
| Write amplification sensitivity | Lower *device* write amp on flash with sequential writes (better SSD endurance) | Acceptable when updates are infrequent |
| Space efficiency | Better compression, no page fragmentation (leveled ~1.1×) | 50–100% page fill and bloat from MVCC |
| Latency predictability | Tolerates compaction spikes and write stalls | Needs steady latency, no background debt |
| Deletes | Infrequent, or whole-range/TTL-based | Frequent arbitrary deletes |
| Transactions / range locking | Implemented above the engine (Percolator-style MVCC in TiKV and CockroachDB) | Native key-range locks in the tree |
| Tuning surface | Willing to tune compaction style, levels, filters, rate limits | Prefer few knobs |
| Typical engines | RocksDB, Pebble, Cassandra, ScyllaDB, HBase, MyRocks, TiKV | PostgreSQL, InnoDB, SQL Server, SQLite, WiredTiger, LMDB/bbolt |

**Rules of thumb:**

- Choose a **B-tree** for a general-purpose OLTP database on one or a few nodes, where the read/write ratio is above about 3:1 and p99 predictability matters. That covers most applications.
- Choose an **LSM-tree** when writes dominate, the data is large relative to RAM, storage cost or flash wear matters, or you are building a distributed store on top of an embedded KV engine. That is why most NewSQL systems (CockroachDB, TiDB, YugabyteDB) and wide-column stores use LSM engines.
- Choose **columnar** (Parquet/ORC, ClickHouse MergeTree, DuckDB, a cloud warehouse) when queries aggregate many rows over few columns. Neither row-oriented family is the right answer there.
- **Modern storage blurs the line.** NVMe SSDs make random I/O cheap enough that the old seek-time argument for LSM-trees has faded, but write amplification still governs throughput and flash endurance. Object storage favors immutable files, which suits LSM and columnar designs (SlateDB, Iceberg, Neon's layer files). Disaggregated OLTP (Aurora, Neon, AlloyDB) keeps the B-tree page format and moves durability into a log service.

---
[← Back to Overview](00-overview.md)
