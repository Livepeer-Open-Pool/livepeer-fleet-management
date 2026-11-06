# Capacity and Latency Math

Back-of-envelope formulas for the numbers that decide data-system designs. Use them to size before choosing, to sanity-check a proposal, and to explain why a design fails at a given load. Every estimate is only as good as its inputs: state the inputs, show the arithmetic, round honestly, and say which assumption would change the answer.

Numbers marked *(catalog)* come from the deep dive's worked examples; the rest are standard arithmetic. Hardware figures drift; treat them as orders of magnitude and measure on the real system.

## 1. Sizing procedure

1. **Name the load parameters** that drive cost (see [Load Parameters](catalog/01-reliability-scalability-maintainability.md#load-parameters)): per-endpoint request rates, read/write ratio, fan-out per request, payload sizes, working-set size, key-popularity skew, peak-to-mean ratio.
2. **Size for the peak**, not the average. Flash sales commonly run 5–10× the mean *(catalog)*.
3. **Convert to per-resource demand**: IOPS, bytes/s, connections, RAM for indexes and filters, per-partition throughput.
4. **Find the serial bottleneck** (one hot key, one leader, one sequence, one consumer). It caps scale-out regardless of node count.
5. **Add headroom** (commonly "stay within SLO at 2× current peak" *(catalog)*) and amplification factors (replication, write amplification, compaction).
6. **State what breaks first** and at what multiple of today's load.

## 2. Concurrency: Little's Law

**L = λ × W** (average items in the system = arrival rate × average time in system).

*(catalog)* 2,000 req/s, each holding a DB connection for 25 ms → 2,000 × 0.025 = **50** connections in use. At 3× peak with latency degraded to 60 ms → 6,000 × 0.06 = **360**. Load raises latency, which raises concurrency, which raises latency: pools and thread pools collapse nonlinearly.

Use it for: connection pool sizing, thread pools, in-flight Kafka messages, outstanding hedged requests, queue depth at a given lag.

## 3. Percentiles and fan-out

- With N samples sorted, p99 is roughly the 0.99·N-th value. You need well over 1,000 samples per window to say anything about p99.9 *(catalog)*.
- **Never average percentiles.** Four hosts at p99 = 20, 20, 20, 500 ms: fleet p99 is ~20 ms if the slow host serves 1% of traffic and ~500 ms if it serves 40%. Merge histograms (HdrHistogram, DDSketch, OpenTelemetry exponential histograms), not percentile values. See [Percentile Latency](catalog/01-reliability-scalability-maintainability.md#percentile-latency).
- **Fan-out amplification.** If each backend exceeds its p99 on 1% of calls independently, a request touching n backends hits at least one slow call with probability **1 − 0.99ⁿ**:

| n | P(≥ 1 tail call) |
|---|---|
| 1 | 1% |
| 10 | 9.6% |
| 100 | 63.4% |
| 1,000 | ≈ 100% |

At n = 100 the backend's p99 is the user's median. Generalize: with per-call tail probability q, P = 1 − (1 − q)ⁿ. To keep the user-facing tail at 1% across n = 100 calls, each leaf needs q ≈ 0.01 % (its p99.99).

- **Hedged requests**: send a duplicate after the p95 latency; costs about 5% extra load, cuts the extreme tail sharply. Only for idempotent operations.
- **Coordinated omission**: closed-loop load generators understate tails by orders of magnitude. Use open-loop (constant arrival rate) generators.

## 4. Availability, SLOs and error budgets

| SLO | Budget over 28 days | Budget at 10M requests/day |
|---|---|---|
| 99% | 6 h 43 min | 2.8M bad requests |
| 99.9% | 40.3 min | 280k |
| 99.95% | 20.2 min | 140k |
| 99.99% | 4.0 min | 28k |

*(catalog)* Burn rate 1 spends the budget exactly over the window; 14.4 sustained for one hour spends about 2% of a 28- or 30-day budget, which justifies a page. Use multi-window rules (page when both the 1 h and 5 min burn rates exceed 14.4). Prefer latency SLIs as ratios ("requests under 300 ms / valid requests"); counters add across hosts and time, percentile values do not. See [Measuring What Matters](catalog/01-reliability-scalability-maintainability.md#measuring-what-matters).

**Redundancy math assumes independence.** Three replicas with 0.1% independent annual loss each → about 10⁻⁹ joint loss; in one rack on one power feed the real figure is the rack's failure rate, perhaps 10⁻², seven orders of magnitude worse *(catalog)*. Quote the correlated case.

Probability that a majority of 3 is up, with independent per-node availability p: **p³ + 3p²(1 − p)**. At p = 0.99 → 0.9997. At p = 0.999 → 0.999997. Correlated failures (same AZ, same deploy) dominate in practice.

## 5. Quorums and replication

| Formula | Meaning |
|---|---|
| **w + r > n** | Read and write sets overlap in at least one replica. Overlap, **not** linearizability. |
| Writes available while ≤ n − w nodes down | Reads available while ≤ n − r nodes down |
| Majority of n = ⌊n/2⌋ + 1 | Consensus group of 2f + 1 tolerates f crashes |
| Even sizes add nothing | 4 nodes tolerate 1 failure, like 3, with more latency |
| Byzantine: n ≥ 3f + 1, quorums of 2f + 1 | Any two quorums share ≥ f + 1 nodes, at least one honest |
| Aurora *(catalog)*: V = 6, Vw = 4, Vr = 3 | 4 + 3 > 6 (overlap) and 4 > 6/2 (no conflicting write quorums) |

| n=3 setting | Write survives | Read survives | Latency driven by |
|---|---|---|---|
| w=1, r=1 | 2 failures | 2 failures | fastest replica; staleness likely |
| w=2, r=2 | 1 | 1 | median replica |
| w=3, r=1 | 0 | 2 | slowest replica on writes |
| w=1, r=3 | 2 | 0 | slowest replica on reads |

Multi-DC: `LOCAL_QUORUM` overlaps only within the DC; `EACH_QUORUM` pays WAN round trips. See [Quorum Reads and Writes](catalog/05-replication.md#quorum-reads-and-writes).

**Commit latency and data loss** ([Synchronous vs Asynchronous Replication](catalog/05-replication.md#synchronous-vs-asynchronous-replication)):

| Mode | Added commit latency | Loss on leader failure (RPO) |
|---|---|---|
| Async | local fsync only | up to replication lag (usually ms, can be minutes) |
| Semi-sync, 1 follower | + RTT to nearest sync follower | none if that follower is promoted; watch silent fallback to async |
| Majority quorum | + RTT to the median replica | none for committed writes |
| All followers sync | + RTT to the slowest follower | none; any single failure blocks writes |
| Cross-region sync | + tens to hundreds of ms per commit | none; usually unaffordable for latency-sensitive paths |

fsync costs roughly 0.05–2 ms on NVMe with power-loss protection and far more on cloud block storage *(catalog)*; group commit amortizes it from hundreds to tens of thousands of commits per second.

## 6. Partitioning arithmetic

- **hash mod N on the node count** moves about N/(N+1) of keys when adding one node: 10 → 11 moves ~91% *(catalog)*. Fixed partitions (P ≫ N) or consistent hashing move ~1/(N+1) (~9%). See [Fixed-Partition Rebalancing](catalog/06-partitioning.md#fixed-partition-rebalancing).
- **Partition size** = total data ÷ P for fixed partitioning; it grows with data. Choose P for the largest expected cluster.
- **Bound partition size** in wide-column stores: Cassandra guidance is well under ~100 MB per partition *(catalog)*; add a time bucket to the partition key: `((sensor_id, day), ts)`.
- **Salting a hot key** ([Hot Spot Mitigation](catalog/06-partitioning.md#hot-spot-mitigation)): k ≥ required write rate ÷ per-partition write capacity, plus headroom. 30,000 writes/s on 1,000 writes/s partitions → k ≥ 30. Reads then cost k lookups (batched) or a periodic rollup.
- **Scatter-gather**: a local-index query over P partitions costs P requests and inherits the fan-out tail from §3.
- **Amdahl's law**: speedup ≤ 1/s for serial fraction s. 5% serial (one global lock, one sequence generator, one hot row) caps speedup at 20× *(catalog)*.

## 7. Feed and fan-out sizing

*(catalog)* Twitter-scale numbers from about 2012:

- Fan-out on write: 4.6k posts/s × 75 average followers ≈ **345k timeline inserts/s**, comparable to the ~300k timeline reads/s it serves.
- A 30M-follower post at 1M inserts/s per fan-out pool takes **30 s** to deliver and delays everyone queued behind it → hybrid push/pull.
- Timeline cache: 200M active users × 800 entries × 8 B ≈ **1.3 TB** before replication and overhead.

Template: write work = post rate × mean fan-out; worst single write = max followers ÷ fan-out throughput; storage = active users × entries × ID size × replication. See [Fan-Out on Write vs Read](catalog/01-reliability-scalability-maintainability.md#fan-out-on-write-vs-read).

## 8. Storage engine arithmetic

**B-tree depth** ([B-Trees](catalog/03-storage-and-retrieval.md#b-trees)): with branching factor b, depth d addresses b^d leaf pages. *(catalog)* 8 KB pages, ~400 children per page: 3 levels → 64M leaf pages ≈ 512 GB; 4 levels ≈ 200 TB. The top two levels (~3 MB) stay cached, so a lookup costs 1–2 disk reads.

**Write amplification** ([SSTables and LSM-Trees](catalog/03-storage-and-retrieval.md#sstables-and-lsm-trees)):

| Engine | Write amp | Space amp | Notes *(catalog)* |
|---|---|---|---|
| B-tree, small updates | up to page ÷ row (16 KB ÷ 100 B = 160×) + WAL + full-page images/doublewrite | 1.0–2.0× (pages 50–100% full) | Random UUIDv4 inserts leave pages ~69% full |
| LSM leveled | 10–30× measured | ~1.1× | ≤ 1 file read per level |
| LSM size-tiered | 4–8× | up to 2× | several file probes per read |

Provision background I/O for 10–30× the logical write rate on leveled LSM engines.

**Hash index RAM** ([Hash Index](catalog/03-storage-and-retrieval.md#hash-index)): keys × (key size + ~40 B overhead). 50M keys of 24 B → ~3.2 GB *(catalog)*. Values can be far larger than RAM; keys cannot.

**Bloom filters** ([Bloom Filters](catalog/03-storage-and-retrieval.md#bloom-filters)):

- False-positive rate p ≈ (1 − e^(−kn/m))^k; optimal k = (m/n)·ln 2; bits per key ≈ 1.44·log₂(1/p).
- 10 bits/key, k = 7 → ~0.82%; 16 bits/key → ~0.046%. Each extra ~4.8 bits/key divides p by ~10.
- 100M keys at 1% → ~120 MB of filter. Overfill hurts: at 2× the planned keys a 1% filter degrades to roughly 15%.

**Column stores** ([Column-Oriented Storage](catalog/03-storage-and-retrieval.md#column-oriented-storage)): reading 4 of 200 columns cuts I/O by ~50×; column compression is typically 5–20×; vectorized execution processes batches of ~1,000–4,000 values.

## 9. Logs, streams and batch

- **Broker retention**: disk ÷ write rate. 6 TB at 150 MB/s fills in ~11 h at peak *(catalog)*; average rates give days or weeks. Alert when consumer lag (in time) approaches retention. See [Log-Based Message Brokers](catalog/11-stream-processing.md#log-based-message-brokers).
- **Consumer parallelism** ≤ partition count. Size partitions for peak consumer parallelism; increasing them later breaks per-key ordering.
- **Stream-stream join state** ≈ event rate × window length × event size, per side. 20k events/s × 3,600 s × 500 B ≈ 36 GB per side for a 1 h window. See [Stream-Stream Joins](catalog/11-stream-processing.md#stream-stream-joins).
- **Watermark latency**: a window closes at end + bounded out-of-orderness; allowed lateness keeps state alive that much longer.
- **Broadcast vs shuffle** ([Broadcast Hash Joins](catalog/10-batch-processing.md#broadcast-hash-joins)): broadcast moves small side × executors; shuffle moves both inputs. *(catalog)* 20 MB × 400 executors = 8 GB, versus ~2 TB for a reduce-side join.
- **Partitioned hash join bucket size** = build side ÷ buckets: 400 GB ÷ 512 ≈ 780 MB per task *(catalog)*.
- **MapReduce task count** = input ÷ block size: 1 TB ÷ 128 MB = 8,000 map tasks; each of R reducers fetches from every mapper.

## 10. Clocks, timeouts and leases

- **Drift**: 200 ppm ≈ 6 ms per 30 s between syncs, ~17 s per day unsynced *(catalog)*. NTP over the internet: tens of ms of error is common. ntpd steps the clock (possibly backwards) above 128 ms offset.
- **Safe timeout**, if bounds existed: 2d + r (max delivery delay twice plus max processing time). They do not; pick above the measured tail, for example 3 s when RTT p99.9 is 400 ms *(catalog)*, and accept false positives.
- **Phi-accrual**: φ = −log₁₀ P(heartbeat later than t). φ = 1 ≈ 10% chance of false suspicion; φ = 8 ≈ 1 in 10⁸. Cassandra's default conviction threshold is 8.
- **TCP minimum RTO on Linux is 200 ms**: one dropped packet turns a 0.3 ms RPC into 200+ ms.
- **Commit wait** (TrueTime) ≈ 2ε per read-write transaction; HLC systems such as CockroachDB rely on a configured maximum clock offset (500 ms by default *(catalog)*).
- **Leases**: holder must stop before its local expiry (timer started before the request, minus a drift margin); renew at ~D/3. No margin is safe against an unbounded pause; fencing makes correctness independent of D.

## 11. Worked example

A notification inbox service: 50M users, 5M daily active, peak 20k notifications/s created, 60k inbox reads/s, 99th-percentile read SLO 50 ms.

1. **Fan-out on write** (recipients per notification ≈ 1–5): 20k × 3 ≈ 60k inbox inserts/s at peak.
2. **Storage**: keep 200 most recent IDs per active user: 5M × 200 × 16 B ≈ 16 GB, ×3 replicas ≈ 48 GB. Fits in RAM across a small cache cluster; a wide-column store keyed `((user_id), created_at)` holds the long tail.
3. **Partitioning**: hash by `user_id`. Assuming ~10k sustained writes/s per node (an assumption: measure yours), 60k inserts/s needs ≥ 6 nodes before replication; plan 12 for headroom.
4. **Tail**: one read = one partition, so no scatter-gather; hydration multi-get of 20 IDs from the notification store fans out to ~20 shards → apply §3 and keep leaf p99.9 well under 50 ms, or batch by shard.
5. **Hot spot**: a broadcast to all users (product announcement) is the celebrity case → store once, fan out on read with a per-user read cursor.
6. **What breaks first**: the broadcast path and hydration fan-out, not raw insert throughput.

## 12. Estimate template

```
Load parameters: <rates by type, peak/mean, fan-out, sizes, skew>
Peak demand: <ops/s, bytes/s, connections (Little's Law), RAM for indexes/filters>
Amplification: <replication ×, write amp ×, fan-out ×>
Serial bottleneck: <component> caps at <number>
Tail: <calls per request> → P(slow) = 1 − (1 − q)^n = <value>
Durability/RPO: <replication mode> → <loss window>
Headroom: <multiple of peak the design survives>
Breaks first at: <load multiple> because <reason>
Assumptions that would change this: <list>
```
