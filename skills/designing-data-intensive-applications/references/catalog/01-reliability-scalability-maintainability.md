# Reliable, Scalable, and Maintainable Applications

Most modern applications are data-intensive rather than compute-intensive: the hard limits are the amount, complexity, and rate of change of data, not CPU cycles. Such systems are assembled from standard building blocks (databases, caches, search indexes, stream processors, batch jobs), and the engineer's job is to compose them into something that keeps working when parts break, keeps performing as load grows, and can still be changed safely years later. This chapter's central question is how to talk about those three properties precisely enough to design for them. "Reliable", "scalable", and "maintainable" are useless as slogans; they only become engineering tools once you name the faults you tolerate, the load parameters you scale along, and the percentiles you promise.

**Patterns in this file:**

- [Fault Tolerance](#fault-tolerance)
- [Load Parameters](#load-parameters)
- [Percentile Latency](#percentile-latency)
- [Fan-Out on Write vs Read](#fan-out-on-write-vs-read)
- [Scaling Up vs Scaling Out](#scaling-up-vs-scaling-out)
- [Maintainability Principles](#maintainability-principles)
- Closing: [Measuring What Matters](#measuring-what-matters)

---

## Fault Tolerance

> **Intent:** Keep a fault (one component deviating from its spec) from turning into a failure (the system as a whole no longer serving its users).

### Problem

Faults are certain at scale. A hard disk has a mean time to failure of roughly 10 to 50 years, which sounds reassuring until you run 10,000 of them: at a 30-year MTTF that is about one disk death per day. Software faults are worse because they are *correlated*. A bug triggered by a particular input, a leap second, a certificate expiry, or a poisoned configuration push hits every node running the same code at the same moment. Redundancy, the standard answer to hardware faults, does nothing against a fault that every replica shares. Human operators are the third major source, and configuration changes are consistently among the leading causes of large outages.

The hard part is that you cannot prevent faults, you can only bound their blast radius. And the mechanisms that tolerate faults (failover, retries, re-replication) are themselves complex code paths that run rarely and are poorly tested, so they become a source of failures in their own right.

### How It Works

The core move is to separate *fault* from *failure* and insert containment at every layer:

```
            user-visible failure
                    ^
                    | only if every layer below leaks
  +-----------------+------------------------------------+
  | Human layer:    staged rollout, rollback, sandboxes  |
  | Service layer:  timeouts, retries w/ budget, circuit |
  |                 breakers, bulkheads, load shedding   |
  | Data layer:     replication, quorums, WAL, checksums |
  | Infra layer:    multi-AZ, RAID / erasure coding,     |
  |                 dual power, hot-swap                 |
  +------------------------------------------------------+
                    ^
                 a fault (disk, bug, operator, network)
```

1. **Hardware faults.** Assume independence and add redundancy: RAID or erasure coding for disks, dual power supplies, multiple availability zones. In the cloud the unit of failure is the whole instance, which can vanish without warning, so the trend is to tolerate the loss of entire machines in software rather than make each machine more robust. That also enables rolling upgrades: if the system tolerates one node down, you can patch nodes one at a time with no downtime.
2. **Software faults.** Since these are correlated, defenses are about isolation and diversity: process isolation, crash-only design (restart is the recovery path, so it is exercised constantly), bulkheads that partition thread pools and connection pools so one slow dependency cannot starve all requests, retry budgets so that retries cannot multiply load during an incident, and self-checks (for example, a message queue verifying that messages in equals messages out plus messages queued).
3. **Human faults.** Make the right thing easy: well-designed APIs and admin interfaces, non-production sandboxes with realistic data, fast rollback of code and config, gradual rollout (1% of traffic, then one region, then all), and detailed telemetry so problems are spotted before they spread.
4. **Deliberate fault injection.** Most critical bugs live in error handling. Killing processes, partitioning networks, and corrupting disks on purpose (chaos engineering) turns rare paths into routine ones.

Worked example of correlation: three replicas, each with independent 0.1% annual chance of loss, give roughly a 10⁻⁹ joint-loss chance. But if all three sit in one rack on one power feed, the real probability is dominated by the rack's failure rate, perhaps 10⁻², seven orders of magnitude worse. Fault tolerance math only holds when the independence assumption holds.

### Tradeoffs

| Technique | What you buy | What you pay |
|---|---|---|
| Redundant hardware | Survive independent component loss | Cost, no help with shared bugs |
| Multi-node software tolerance | Survive machine loss, rolling upgrades | Distributed-systems complexity (see [Partial Failure](08-trouble-with-distributed-systems.md#partial-failure)) |
| Automatic failover | Low MTTR | Split-brain risk, false positives under load |
| Retries | Mask transient faults | Load amplification, duplicate side effects without idempotency |
| Chaos engineering | Confidence in recovery paths | Real (controlled) incidents, organizational buy-in |
| Cell-based architecture | Bounded blast radius | Duplicate infrastructure, cross-cell routing |

### Proper Use Cases

- A payments service runs in three availability zones with a quorum-replicated database, so the loss of one zone degrades latency but loses no committed writes.
- A storage fleet of tens of thousands of disks uses erasure coding (for example 10 data + 4 parity shards) with automatic re-replication, treating disk death as a routine background event.
- A SaaS platform splits customers into independent cells, each with its own database and queue, so a bad deploy or noisy tenant affects one cell's customers, not everyone.
- A team runs weekly game days that kill a primary database, verifying that failover completes inside the stated RTO and that clients reconnect without manual action.
- An API gateway enforces per-dependency timeouts and circuit breakers so a hung recommendation service returns a degraded page instead of exhausting every request thread.
- A config system canaries every change on 1% of hosts with automatic rollback when error rates rise, because config pushes are a top outage cause.

### When Not to Use / Pitfalls

- **Assumed independence.** Replicas behind the same switch, power feed, kernel version, or config push are not independent.
- **Retry storms.** Unbounded client retries during a brownout can multiply load several times over and turn a partial outage into a total one. Use exponential backoff with jitter and a global retry budget.
- **Untested failover.** A failover path exercised once a year will fail when it matters. If you cannot practice it, assume it does not work.
- **Over-eager failure detection.** Aggressive health checks fail over a node that was merely slow, which adds load to the survivors and can cascade (see [Timeouts and Failure Detection](08-trouble-with-distributed-systems.md#timeouts-and-failure-detection)).
- **Confusing tolerance with prevention.** Some faults, such as a security breach or silently corrupted data replicated everywhere, cannot be tolerated by redundancy; they need prevention, checksums, and backups you have actually restored from.
- **Byzantine expectations.** Ordinary fault tolerance assumes nodes are honest but unreliable; it does not defend against lying nodes.

### Real-World Systems

- **Netflix Chaos Monkey and its successors** pioneered randomly terminating production instances.
- **AWS availability zones and cell-based architecture** are the canonical infrastructure-level fault domains; many AWS services are built as independent cells.
- **Erlang/OTP supervision trees** embody crash-only design: let a process die and have a supervisor restart it.
- **Cassandra, DynamoDB, and Riak** tolerate node loss through leaderless replication and hinted handoff.
- **Spanner, CockroachDB, and etcd** tolerate minority failures through Raft or Paxos replication.
- **FoundationDB** is known for deterministic simulation testing, running the whole cluster in one process with injected faults so rare interleavings become reproducible.
- **Jepsen** analyses repeatedly show that the documented fault tolerance of databases differs from their actual behavior under partitions; treat vendor claims as hypotheses.
- **Amazon S3** reaches its stated durability through erasure coding and continuous background repair.

### Related Patterns

- [Partial Failure](08-trouble-with-distributed-systems.md#partial-failure): the reason software fault tolerance in distributed systems is hard.
- [Single-Leader Replication](05-replication.md#single-leader-replication): the most common redundancy mechanism for databases.
- [Write-Ahead Log](03-storage-and-retrieval.md#write-ahead-log): crash recovery on a single node.
- [ACID Transactions](07-transactions.md#acid-transactions): atomicity is fault tolerance for multi-step writes.
- [Byzantine Fault Tolerance](08-trouble-with-distributed-systems.md#byzantine-fault-tolerance): the stronger model when nodes may lie.
- EIP: Guaranteed Delivery (see the `enterprise-integration-patterns` skill): fault tolerance applied to message channels.

---

## Load Parameters

> **Intent:** Describe the load on a system with the few numbers that actually drive its cost, so that "will it scale?" becomes an answerable question.

### Problem

"Scalable" is meaningless without saying *along which dimension*. A system that comfortably handles 10x more users may fall over at 2x more followers per user, or at 3x more data per tenant, or at a peak-to-mean ratio that doubled because a marketing email went out. If you pick the wrong load parameter, such as total requests per second when the real bottleneck is per-request fan-out, capacity plans are confidently wrong. Averages make this worse because they hide the skew where the expensive cases live.

### How It Works

Choose parameters that map directly to resource consumption. Common ones:

| Parameter | Why it matters |
|---|---|
| Requests/sec, split by type | Different endpoints cost orders of magnitude differently |
| Read/write ratio | Decides whether caching, replicas, or write-optimized storage pays off |
| Fan-out per request | One logical request may become 1 to 30,000,000 physical operations |
| Data volume and working-set size | Decides whether hot data fits in RAM |
| Concurrent connections or sessions | Memory and file-descriptor pressure |
| Distribution shape (skew) | A few hot keys or celebrity users can dominate cost |
| Peak-to-mean ratio | You provision for peaks, not averages |
| Cache hit rate | A 99% to 95% drop means 5x the backend load |

Then ask the two scalability questions:

1. Holding resources fixed, how does performance change as this parameter grows?
2. Holding performance fixed, how much must resources grow as this parameter grows?

A useful bridge between load and resources is **Little's Law**: average concurrency L = arrival rate λ × average time in system W. If an endpoint receives 2,000 req/s and each request holds a database connection for 25 ms, you need on average 2,000 × 0.025 = 50 connections in use. At peak 3x load with latency degrading to 60 ms under contention, you need 6,000 × 0.06 = 360. That is why connection pools collapse nonlinearly: load raises latency, which raises concurrency, which raises latency again.

The classic illustration is the social-media home timeline (worked in depth in [Fan-Out on Write vs Read](#fan-out-on-write-vs-read)). Around 2012 Twitter reported roughly 4.6k tweets/s on average with peaks above 12k/s, against roughly 300k home-timeline reads/s. Those raw rates are not the interesting load parameter. The interesting one is the **distribution of followers per user**, because it determines how much work each write generates.

### Tradeoffs

More parameters give a more faithful model but are harder to measure and reason about. A single "requests/sec" figure is easy to dashboard and almost always insufficient; a full workload model (per-endpoint rates, payload size distributions, key popularity histograms) supports realistic load tests but takes real effort to collect and keep current. The middle ground most teams land on is three to six parameters per service, each tied to a known bottleneck resource.

### Proper Use Cases

- Planning for a retail peak: modeling checkout requests/sec at the expected peak-to-mean ratio (often 5 to 10x for flash sales), not daily average traffic.
- Choosing a partition key: measuring key popularity skew to see whether a hash on `tenant_id` leaves one enterprise tenant on a single overloaded partition.
- Designing a chat product: messages/sec is less important than members per channel, since one message in a 100k-member channel generates 100k deliveries.
- Sizing an IoT ingest pipeline: devices × reporting frequency × payload size gives bytes/sec, and retention gives the storage working set.
- Provisioning DynamoDB or Cassandra: translating item size and access pattern into read/write capacity units or per-partition throughput limits.
- Deciding whether a cache helps: the working-set size relative to RAM and the hit-rate curve matter more than total data size.

### When Not to Use / Pitfalls

- **Averages over skewed distributions.** "Average user has 200 followers" hides the user with 100 million.
- **Static models.** Features change load parameters. A new "reply-all" button or a recommendation widget can change fan-out overnight.
- **Closed-loop load tests.** A load generator that waits for each response before sending the next silently reduces offered load when the system slows, so the test never sees the queueing collapse real users would cause (coordinated omission; see [Percentile Latency](#percentile-latency)).
- **Believing in a generic scalable architecture.** An architecture that scales for 100k small requests/s looks nothing like one for 3 requests/min of 2 GB each, even though both move similar bytes. Design is always for a specific set of load parameters.

### Real-World Systems

- **Twitter's timeline architecture** was famously redesigned around follower-count distribution rather than raw tweet rate.
- **DynamoDB** exposes load parameters directly as RCUs/WCUs and enforces per-partition throughput ceilings, which makes key skew a visible billing and throttling concern.
- **Cassandra and ScyllaDB** publish guidance on partition size and per-partition request rates because those, not cluster-wide QPS, are typical bottlenecks.
- **Kafka** partition counts are sized from per-partition throughput and consumer parallelism.
- **wrk2, k6, Gatling, and Vegeta** support open-loop (constant arrival rate) load generation for realistic tests.

### Related Patterns

- [Fan-Out on Write vs Read](#fan-out-on-write-vs-read): a worked example where the right load parameter decides the architecture.
- [Percentile Latency](#percentile-latency): how to measure the performance side of the scalability question.
- [Hot Spot Mitigation](06-partitioning.md#hot-spot-mitigation): what to do when skew is the dominant load parameter.
- [Scaling Up vs Scaling Out](#scaling-up-vs-scaling-out): the resource side of the scalability question.

---

## Percentile Latency

> **Intent:** Describe response time as a distribution, promise and alert on high percentiles, and engineer specifically for the tail.

### Problem

Response time is not a number, it is a distribution. Identical requests vary because of GC pauses, context switches, TCP retransmits, page faults, cache misses, background compaction, and queueing behind other requests. The arithmetic mean is the worst summary: one 10-second outlier among 99 requests at 10 ms makes the mean 110 ms, describing no request that actually happened. The slowest requests are often the most valuable: customers with the most data, the biggest carts, or the most history do the heaviest queries. Amazon famously set internal targets at p99.9 for this reason.

Note the terms. *Latency* is the time a request waits to be handled; *response time* is what the client sees, including network and queueing. Measure on the client side, because server-side timers miss time spent queued before the server picked up the request.

### How It Works

**Percentiles.** Sort the response times; the pth percentile is the value below which p% of requests fall. With 1,000 samples, p50 (median) is the 500th, p99 the 990th, p99.9 the 999th. The median tells you what a typical user sees; p99 and p99.9 tell you what your unluckiest regular users see.

**Tail-latency amplification under fan-out.** When one user request calls many backends in parallel and waits for all of them, the user experiences the *slowest* backend call:

```mermaid
flowchart LR
    U[User request] --> A[Aggregator]
    A --> B1[Shard 1: 10ms]
    A --> B2[Shard 2: 12ms]
    A --> B3[Shard 3: 11ms]
    A --> B4[Shard ... ]
    A --> B100[Shard 100: 900ms tail]
    B100 --> R[Response time = max of all]
```

If each backend independently exceeds its p99 on 1% of calls, the probability that a request touching n backends hits at least one slow call is 1 − 0.99ⁿ:

| Backends (n) | P(at least one tail call) |
|---|---|
| 1 | 1% |
| 10 | 9.6% |
| 100 | 63.4% |
| 1,000 | 99.996% |

At n = 100, the backend's p99 has become the user's median. That is why search engines, scatter-gather queries, and microservice call graphs care about p99.9 and p99.99 of leaf services.

**Why you cannot average percentiles.** Four servers report p99 of 20, 20, 20, and 500 ms. The average of those, 140 ms, is not the fleet's p99. If the slow server handles 1% of traffic, fleet p99 is about 20 ms; if it handles 40%, fleet p99 is around 500 ms. Percentiles are not linear; the only correct way to combine them is to combine the underlying distributions. The same applies across time: averaging per-minute p99 values does not give the hourly p99.

**Mergeable sketches.** So you record distributions in data structures that can be added together:

- **Fixed-bucket histograms** (Prometheus classic histograms): counts per pre-chosen bucket boundary. Mergeable by summing, cheap, but precision depends entirely on choosing good boundaries.
- **HdrHistogram**: log-linear buckets configured by a range and a number of significant decimal digits (for example 1 µs to 1 hour at 3 significant digits), giving bounded relative error at every magnitude in fixed memory, typically tens of KB. Merging is exact: add the bucket counts. It also supports correcting for coordinated omission when you know the expected interval between requests.
- **t-digest**: clusters values into centroids whose maximum size is governed by a scale function that keeps centroids tiny near q = 0 and q = 1 and large near the median. That spends accuracy where you need it (the tails) and stays compact for unbounded value ranges. Merging is approximate but good in practice.
- **DDSketch and OpenTelemetry exponential histograms**: logarithmic buckets with a guaranteed relative error, fully mergeable.

**Mitigating the tail.** Hedged requests send a second copy to another replica if the first has not answered by, say, the p95 time, which adds a few percent of load and cuts p99.9 sharply. Tied requests let replicas cancel each other's duplicates. Other tools: load shedding, priority queues, avoiding head-of-line blocking, and keeping GC and compaction off the request path.

### Tradeoffs

| Summary method | Mergeable | Accuracy | Cost |
|---|---|---|---|
| Mean | Yes | Misleading for latency | Trivial |
| Client-side quantile summary (e.g., Prometheus Summary) | **No** | Exact per instance | Low |
| Fixed-bucket histogram | Yes | Depends on bucket choice | Low |
| HdrHistogram | Yes, exact | Bounded relative error | Moderate memory |
| t-digest | Yes, approximate | Best in tails | Small |
| DDSketch / exponential histogram | Yes | Guaranteed relative error | Small |

Hedging trades a few percent of extra backend load for a much shorter tail, and is unsafe for non-idempotent operations.

### Proper Use Cases

- A search service that fans out to 200 index shards alerts on leaf-shard p99.9, not p50, because leaf tails become user medians.
- An e-commerce checkout SLO states "99% of checkout requests complete within 800 ms over 28 days", measured from the load balancer.
- A fleet-wide latency dashboard stores HdrHistogram or OpenTelemetry exponential histograms per host per minute and merges them for any region or time range.
- A Cassandra cluster uses speculative retry at a percentile threshold to send a redundant read when a replica is slow.
- A benchmark of a new storage engine uses an open-loop generator with coordinated-omission correction and reports full percentile spectra, not just throughput.
- A product team segments p99 by customer tier to discover that the largest accounts get the worst experience.

### When Not to Use / Pitfalls

- **Averaging percentiles** across hosts or time windows, as shown above.
- **Prometheus Summaries in a multi-instance service.** Their quantiles cannot be aggregated; use histograms.
- **Coordinated omission.** A load generator that pauses while the system stalls records one slow sample instead of the hundreds of requests that would have queued, understating the tail by orders of magnitude.
- **Tiny samples.** p99.9 from 500 requests is noise. You need well over 1,000 samples per window to say anything about p99.9.
- **Server-only measurement** misses queueing in the kernel, load balancer, and client.
- **Hedging non-idempotent writes**, which can execute twice.

### Real-World Systems

- **HdrHistogram** (Java, with ports for C, Go, Rust, and others) underpins wrk2 and many JVM latency tools.
- **Elasticsearch** percentiles aggregation uses t-digest by default, with an HDR option; **ClickHouse** provides `quantileTDigest` among its quantile functions.
- **Prometheus** histograms with `histogram_quantile()`, plus native histograms; **OpenTelemetry** defines exponential histograms in its metrics data model.
- **Datadog** developed DDSketch for distribution metrics.
- **Cassandra** speculative retry and Google's tail-tolerance work ("The Tail at Scale") popularized hedged requests.

### Related Patterns

- [Load Parameters](#load-parameters): the input side; percentiles are the output side.
- [Fan-Out on Write vs Read](#fan-out-on-write-vs-read): fan-out on read multiplies tail effects.
- [Process Pauses](08-trouble-with-distributed-systems.md#process-pauses): a major source of tail latency.
- [Term-Partitioned Secondary Indexes](06-partitioning.md#term-partitioned-secondary-indexes): avoid scatter-gather reads and their tail amplification.
- EIP: Scatter-Gather (see the `enterprise-integration-patterns` skill): the messaging form of the fan-out that amplifies tails.

---

## Fan-Out on Write vs Read

> **Intent:** Decide whether to pay for assembling many-to-many data when it is written (push, precompute) or when it is read (pull, compute on demand), or to mix the two by data shape.

### Problem

A home timeline shows recent posts from everyone a user follows. Logically it is a join of `follows` and `posts`, sorted by time. With 300k timeline reads/s and users following hundreds of accounts, computing that join on every read is expensive. Precomputing every user's timeline is cheap to read but makes each post cost as many writes as the author has followers, and follower counts are wildly skewed: most accounts have dozens, a few have tens of millions. Neither pure approach survives the real distribution.

### How It Works

**Approach 1: fan-out on read (pull).** Store posts once. At read time:

```sql
SELECT p.*
FROM posts p
JOIN follows f ON f.followee_id = p.author_id
WHERE f.follower_id = :me
ORDER BY p.created_at DESC
LIMIT 50;
```

In practice this becomes a k-way merge of each followee's recent-post list. Writes are cheap (one insert); reads touch one partition per followee, so a user following 500 accounts triggers up to 500 lookups, with all the tail-latency amplification described in [Percentile Latency](#percentile-latency).

**Approach 2: fan-out on write (push).** Maintain a per-user timeline cache, essentially a mailbox. When someone posts, look up their followers and append the post ID to each follower's timeline.

```mermaid
sequenceDiagram
    participant A as Author
    participant API as Post API
    participant Q as Fan-out queue
    participant W as Fan-out workers
    participant T as Timeline cache (per user list)
    A->>API: post tweet 9001
    API->>API: persist post 9001
    API->>Q: enqueue fanout(author, 9001)
    Q->>W: deliver
    W->>W: page through follower list
    W->>T: LPUSH timeline:{follower} 9001 (x followers)
    W->>T: LTRIM to ~800 entries
    Note over T: Reader: LRANGE timeline:{me} 0 49, then hydrate IDs
```

Key details of a production design:

- Timelines store only **post IDs** (8 to 16 bytes each), not post bodies, and are **truncated** to a few hundred entries. Reads fetch the ID list, then hydrate bodies and author profiles from separate caches with a multi-get.
- Fan-out runs **asynchronously** from a queue, so posting returns immediately and delivery lags by seconds under load.
- Fan-out skips **inactive users** (no login in N days). Their timelines are rebuilt on demand via pull when they return, which saves a large share of writes.
- The timeline store is replicated in memory (Redis-style lists or sorted sets), sized by active users × entries × ID size. At 200M active users × 800 entries × 8 bytes ≈ 1.3 TB before replication and overhead.

Worked numbers with the 2012-era Twitter figures: 4.6k posts/s × an average of 75 followers ≈ 345k timeline inserts/s, comparable to the 300k reads/s it serves, and reads become a single list fetch. But an account with 30 million followers generates 30 million inserts per post. At 1M inserts/s per fan-out pool, that one post takes 30 seconds to deliver and delays everyone else's posts in the queue.

**Approach 3: hybrid by follower count.** Fan out on write for ordinary accounts; for accounts above a threshold (say 100k to 1M followers), do not fan out at all. At read time, merge the user's precomputed timeline with a pull of recent posts from the handful of celebrities they follow:

```
read timeline(me):
  ids  = timeline_cache[me][0:800]               # pushed, ordinary authors
  for c in celebrities_followed_by(me):          # typically < 50
      ids += recent_posts[c][since=oldest(ids)]  # pulled, per-celebrity list is hot & cached
  return hydrate(top_k(sort_desc(ids), 50))
```

Celebrity post lists are read constantly, so they are always hot in cache and replicated widely, which turns them from a write hot spot into a cheap read. The threshold can be dynamic and can also exclude users who follow too many accounts to push to efficiently.

Modern ranked feeds extend this: rather than one reverse-chronological list, a candidate-generation stage pulls from several sources (pushed follow-graph candidates, pulled celebrity and topic candidates, recommendations), and a ranking model scores them at read time. The push/pull split survives as a choice about which candidate sources are precomputed.

### Tradeoffs

| Dimension | Fan-out on read | Fan-out on write | Hybrid |
|---|---|---|---|
| Write cost | O(1) | O(followers) | O(followers) below threshold |
| Read cost | O(followees) lookups + merge | O(1) list fetch | O(1) + O(celebrities followed) |
| Read latency / tail | High, fan-out amplified | Low, predictable | Low |
| Storage | Posts only | Posts + per-user timelines | Same as push, minus celebrities |
| Freshness | Immediate | Lagged by queue depth | Mixed |
| Celebrity problem | None | Severe | Solved |
| Unfollow / block / delete | Trivial | Must purge from many timelines | Must purge from many timelines |

Fan-out on write is a form of materialized view: you shift work from the read path to the write path (see [Write Path and Read Path](12-future-of-data-systems.md#write-path-and-read-path)).

### Proper Use Cases

- Social home timelines with heavily skewed follower counts: hybrid push plus celebrity pull.
- Notification inboxes ("someone commented on your post"): fan-out on write, since recipient counts are small and reads must be instant.
- Large broadcast channels (100k-member chat rooms, company-wide announcement channels): fan-out on read, storing the message once and tracking a per-user read cursor.
- Fediverse servers: Mastodon pushes incoming statuses into per-user home feeds kept in Redis, a fan-out-on-write design.
- AT Protocol custom feeds: a feed generator returns a skeleton of post URIs, which the AppView then hydrates; this is the "store IDs, hydrate at read" split applied across services.
- SaaS activity streams ("recent activity in your workspace"): fan-out on read is usually enough because workspaces are small and reads are infrequent.

### When Not to Use / Pitfalls

- **Pure push with skewed fan-out.** One celebrity post backs up the queue for everyone.
- **Forgetting negative updates.** Deleting a post, blocking a user, or making an account private must remove entries from many timelines. If that path is weaker than the insert path, you leak content users asked to hide.
- **New-follow backfill.** Following someone should backfill their recent posts into your timeline, which is a fan-out on read for one pair that is easy to forget.
- **Pushing to inactive users** wastes most of the write budget on timelines nobody reads.
- **Storing full objects in timelines** multiplies storage and makes edits impossible to propagate.
- **Pure pull at scale** gives every timeline read the tail latency of its slowest followee partition.

### Real-World Systems

- **Twitter** described the hybrid push/pull timeline (Redis-backed timeline caches, celebrity merge at read) in public talks around 2012 and 2013.
- **Mastodon** fans out on write into per-user Redis home feeds and regenerates feeds for returning inactive users.
- **Facebook's News Feed** has been described as largely pull-based, aggregating from per-user indexes at read time and then ranking.
- **Redis** lists and sorted sets are the default timeline store; **Kafka** or similar logs commonly carry the fan-out work.
- **Bluesky / AT Protocol** feed generators separate skeleton generation from hydration in the AppView.

### Related Patterns

- [Materialized Views and Data Cubes](03-storage-and-retrieval.md#materialized-views-and-data-cubes): a precomputed timeline is a per-user materialized view.
- [Write Path and Read Path](12-future-of-data-systems.md#write-path-and-read-path): the general framing of where to place the boundary.
- [Hot Spot Mitigation](06-partitioning.md#hot-spot-mitigation): celebrities are the canonical hot key.
- [Normalization vs Denormalization](02-data-models-and-query-languages.md#normalization-vs-denormalization): push timelines are denormalized data.
- [Change Data Capture](11-stream-processing.md#change-data-capture): a robust way to drive fan-out from the source-of-truth database.
- EIP: Recipient List (see the `enterprise-integration-patterns` skill): the messaging pattern behind fan-out on write.

---

## Scaling Up vs Scaling Out

> **Intent:** Choose between a bigger machine (vertical, shared-memory) and more machines (horizontal, shared-nothing), and know when the cloud's disaggregated middle ground changes the answer.

### Problem

Every system eventually outgrows its hardware. Buying a bigger machine is operationally simple but costs grow superlinearly, there is a ceiling, and the machine remains a single fault domain. Spreading across many machines removes the ceiling but imports every problem of distributed systems: partitioning, replication lag, distributed transactions, and partial failure. Teams routinely err in both directions, either sharding prematurely or clinging to one giant primary until migrations become emergencies.

### How It Works

Three classic architectures:

```
 Shared-memory (scale up)   Shared-disk              Shared-nothing (scale out)
 +--------------------+     +-----+ +-----+ +-----+   +-----+  +-----+  +-----+
 | CPU CPU CPU CPU    |     |CPU  | |CPU  | |CPU  |   |CPU  |  |CPU  |  |CPU  |
 |   one big RAM      |     |RAM  | |RAM  | |RAM  |   |RAM  |  |RAM  |  |RAM  |
 |   local disks      |     +--+--+ +--+--+ +--+--+   |disk |  |disk |  |disk |
 +--------------------+        +----SAN / shared----+  +--+--+  +--+--+  +--+--+
                                   storage array          +--network--+
```

- **Shared-memory**: one OS, many cores. Simple programming model; limited by NUMA effects, cost curve, and a single fault domain.
- **Shared-disk**: independent compute nodes over shared storage, coordinated by lock managers (Oracle RAC style). Classic shared-disk was limited by lock contention.
- **Shared-nothing**: each node owns its CPU, memory, and disk; coordination happens in software over the network. This is the default for large-scale systems.

**Amdahl's law** bounds scale-out: with serial fraction s, maximum speedup is 1/s. If 5% of each request's work is serialized (a global lock, a single sequence generator, one hot row), no number of nodes yields more than 20x. The **Universal Scalability Law** adds a coherency term (nodes waiting on each other), which makes throughput eventually *decrease* as nodes are added.

**Stateless vs stateful.** Scaling stateless tiers out is trivial: put more instances behind a load balancer. The hard part is always the stateful tier, which is why most architectures keep one carefully scaled database and many disposable app servers.

**Modern correction: disaggregation.** The cloud revived shared-disk in a new form. Systems such as Aurora, Neon, AlloyDB, and Snowflake separate compute from a distributed, replicated storage service (often backed by object storage), so compute scales or even suspends independently while storage scales out underneath. Separately, single machines have become enormous, with hundreds of cores, terabytes of RAM, and millions of NVMe IOPS, so the point at which a single node is insufficient is much further out than it was in 2017.

### Tradeoffs

| | Scale up | Scale out (shared-nothing) | Disaggregated compute/storage |
|---|---|---|---|
| Programming model | Simplest | Partition-aware | Mostly single-node semantics |
| Ceiling | Hardware max | Effectively none | Storage none; write compute often one node |
| Cost curve | Superlinear at the top end | Roughly linear plus coordination overhead | Pay per use, network-bound I/O |
| Fault domain | One machine | Partial failure | Storage replicated; compute fails over |
| Cross-entity transactions | Cheap | Expensive (2PC/consensus) | Cheap within one writer |
| Elasticity | Manual, disruptive | Rebalancing required | Fast compute scaling |

### Proper Use Cases

- A SaaS startup with 500 GB of data runs one large PostgreSQL primary plus read replicas; this scales further than most teams expect and avoids distributed transactions.
- A multi-tenant platform outgrowing its primary shards by tenant with Citus or Vitess, keeping each tenant's transactions single-shard.
- A globally distributed ledger needing strong consistency and horizontal writes uses Spanner, CockroachDB, or TiDB.
- An analytics workload with bursty demand uses Snowflake or BigQuery, scaling compute per query while storage sits in object storage.
- A dev/preview environment fleet uses serverless Postgres (Neon) so idle databases scale to zero.
- Interactive analysis of a 50 GB dataset runs on a single laptop with DuckDB faster than on a small Spark cluster.

### When Not to Use / Pitfalls

- **Premature sharding.** Distributed systems pay a large constant-factor overhead. The "Scalability! But at what COST?" paper showed single-threaded implementations beating clusters of dozens of cores on common graph workloads.
- **Scaling the wrong tier.** Adding app servers when the bottleneck is a single hot database row increases contention.
- **Ignoring the serial fraction.** A global auto-increment ID, a single queue consumer, or a central lock caps scale-out regardless of node count.
- **Autoscaling stateful systems on short signals.** Rebalancing data takes minutes to hours; scaling on a 60-second CPU spike causes thrash.
- **Treating disaggregated storage as free.** Every page miss is a network round trip, so cache sizing on compute nodes matters a lot.

### Real-World Systems

- **PostgreSQL and MySQL**: classic scale-up with read replicas; **Citus** and **Vitess** add sharding on top.
- **Cassandra, ScyllaDB, DynamoDB, Riak**: shared-nothing, hash-partitioned scale-out.
- **Spanner, CockroachDB, TiDB, YugabyteDB**: shared-nothing NewSQL with consensus-replicated ranges and distributed transactions.
- **Aurora, Neon, AlloyDB**: disaggregated OLTP with a replicated storage layer.
- **Snowflake, BigQuery, Databricks on Iceberg/Delta**: separated compute and object storage for analytics.
- **DuckDB**: a deliberate argument for single-node scale-up in analytics.

### Related Patterns

- [Load Parameters](#load-parameters): decide what you are scaling along before choosing how.
- [Hash Partitioning](06-partitioning.md#hash-partitioning) and [Key-Range Partitioning](06-partitioning.md#key-range-partitioning): the mechanics of scaling out data.
- [Single-Leader Replication](05-replication.md#single-leader-replication): the usual first step, scaling reads out.
- [Two-Phase Commit](09-consistency-and-consensus.md#two-phase-commit): the price of cross-node transactions.
- [Partial Failure](08-trouble-with-distributed-systems.md#partial-failure): the new failure mode you inherit when scaling out.

---

## Maintainability Principles

> **Intent:** Design data systems for the people who will operate and change them, using three principles: operability, simplicity, and evolvability.

### Problem

Most of the cost of software is not initial development but ongoing maintenance: fixing bugs, keeping systems running, adapting to new requirements, paying down technical debt, and migrating platforms. Systems decay into big balls of mud through *accidental complexity*, complexity that comes from the implementation rather than the problem being solved. Data systems are especially prone to this because data outlives code: a schema decision from year one constrains every release after it.

### How It Works

**Operability: make life easy for operations.** Good operability means the system cooperates with the people running it:

- Visibility into runtime behavior through metrics, traces, logs, and query plans.
- Support for automation and integration with standard tooling (infrastructure as code, declarative config).
- No dependence on individual machines, so any node can be drained for maintenance.
- Predictable behavior with few surprises, sensible defaults, and the ability to override them.
- Self-healing where safe, with manual control available when automation is wrong.

**Simplicity: manage complexity.** The main tool is *abstraction*: a clean interface that hides an implementation, such as SQL hiding storage engines, concurrency control, and crash recovery. Good abstractions remove accidental complexity while preserving the essential. The test of simplicity is not line count but how many concepts a developer must hold in their head to make a correct change.

**Evolvability: make change easy.** Requirements change, so data systems must support schema evolution, online migrations, and refactoring without downtime. The workhorse technique is the **expand/contract** (parallel change) migration. Worked example, renaming `users.fullname` to `users.display_name` on a live system:

```
 t0  EXPAND    ALTER TABLE users ADD COLUMN display_name text;   (nullable, instant)
 t1  DUAL-WRITE deploy app v2: writes both columns, reads fullname
 t2  BACKFILL  UPDATE users SET display_name = fullname
                 WHERE display_name IS NULL  -- in batches of 10k, throttled
 t3  SWITCH    deploy app v3: reads display_name, still writes both
 t4  VERIFY    compare columns; monitor errors for a release cycle
 t5  CONTRACT  deploy app v4: stops writing fullname; then DROP COLUMN fullname
```

Every step is independently deployable and reversible until t5, and old and new code versions can run side by side during rolling deploys, which is exactly the forward/backward compatibility property in [Forward and Backward Compatibility](04-encoding-and-evolution.md#forward-and-backward-compatibility).

Modern practice has turned these principles into disciplines: SRE toil budgets for operability, platform engineering and paved roads for simplicity, and feature flags, schema registries, and online schema-change tools for evolvability.

### Tradeoffs

- **Abstractions leak.** An ORM simplifies the common case and makes the N+1 query case invisible until it is a production incident.
- **Automation amplifies.** An automated failover or rebalancer can fix problems faster than a human, and also make them worse faster. Rate limits and manual override are part of the design.
- **Flexibility vs simplicity.** A schemaless store or a plugin system makes some changes easy and makes reasoning about correctness harder.
- **Evolvability costs steps.** Expand/contract turns a one-line rename into five deploys. That is the price of zero downtime.

### Proper Use Cases

- A database team publishes a runbook-backed operator (Kubernetes operator or similar) that encodes backups, failover, and version upgrades, with an override flag for manual control.
- A payments company requires every schema change to go through expand/contract with automated checks that reject destructive DDL in a single release.
- A platform team offers one supported pattern for "service plus database plus queue" with built-in OpenTelemetry instrumentation, reducing the number of concepts each product team must learn.
- An event-driven system uses a schema registry with compatibility rules so producers cannot deploy breaking changes.
- A large MySQL table is altered online with gh-ost rather than a blocking `ALTER TABLE`.
- An on-call team tracks toil hours per week and funds automation when toil exceeds an agreed share.

### When Not to Use / Pitfalls

- **Automation without an off switch.** Self-healing that cannot be paused during an incident turns a recoverable situation into an unrecoverable one.
- **Confusing easy with simple.** A framework that makes the first week easy can add enormous accidental complexity later.
- **Résumé-driven architecture.** Adding a stream processor, a graph database, and a service mesh to a CRUD app multiplies operational surface for no user benefit.
- **Dashboards without objectives.** Hundreds of graphs and no definition of "good" is not operability (see [Measuring What Matters](#measuring-what-matters)).
- **One-shot migrations** that cannot be rolled back after the first irreversible step.

### Real-World Systems

- **PostgreSQL** `EXPLAIN (ANALYZE, BUFFERS)` and `pg_stat_statements` are exemplary operability features; PostgreSQL 11+ adds columns with defaults without rewriting the table.
- **gh-ost and pt-online-schema-change** (MySQL), **pg_repack** (PostgreSQL) for online table changes.
- **Spanner and CockroachDB** perform online, asynchronous schema changes across the cluster, following the multi-state approach described in Google's F1 work.
- **Flyway, Liquibase, Atlas** for versioned migrations; **Terraform** and Kubernetes operators for infrastructure.
- **Confluent Schema Registry** and similar registries enforce evolvability for event schemas.
- **OpenTelemetry** standardizes traces, metrics, and logs across vendors.

### Related Patterns

- [Forward and Backward Compatibility](04-encoding-and-evolution.md#forward-and-backward-compatibility): the formal basis of evolvability.
- [Schema-on-Read vs Schema-on-Write](02-data-models-and-query-languages.md#schema-on-read-vs-schema-on-write): where schema changes are enforced.
- [Declarative Queries](02-data-models-and-query-languages.md#declarative-queries): a primary simplicity-giving abstraction.
- [Unbundling the Database](12-future-of-data-systems.md#unbundling-the-database): evolvability at the architecture level.
- EIP: From System Management to Modern Observability (see the `enterprise-integration-patterns` skill): the operability lineage in messaging systems.

---

## Measuring What Matters

The chapter's ideas (faults are inevitable, load must be named, latency is a distribution, operators need visibility) became an operational discipline under the name Site Reliability Engineering. Its core vocabulary turns "reliable" and "fast enough" into numbers that both engineers and the business can act on.

**Service Level Indicator (SLI).** A carefully defined measurement of user-visible behavior, best expressed as a ratio of good events to valid events:

- Availability SLI: `successful requests / valid requests` (excluding, say, 4xx caused by the client).
- Latency SLI: `requests served faster than 300 ms / valid requests`.
- Freshness SLI for a pipeline: `rows whose source-to-warehouse lag < 10 min / rows`.
- Correctness or durability SLI: `objects passing checksum audit / objects audited`.

Expressing latency as a *ratio of requests under a threshold* rather than as a percentile value is more than a stylistic choice. Threshold counts are plain counters, which add across hosts and time windows exactly. That sidesteps the "cannot average percentiles" trap in [Percentile Latency](#percentile-latency), provided the threshold matches a histogram bucket boundary or you use a high-resolution sketch.

**Service Level Objective (SLO).** A target for an SLI over a window, for example "99.9% of checkout requests succeed within 800 ms, measured over a rolling 28 days." A good SLO sits where users start to notice, not at 100%. A **Service Level Agreement (SLA)** is a contractual SLO with penalties, and is usually set looser than the internal SLO so the team gets a warning first.

**Error budget.** The complement of the SLO is the amount of unreliability you are allowed to spend:

| SLO | Budget over 28 days (time-based) | Budget at 10M requests/day (request-based) |
|---|---|---|
| 99% | 6 h 43 min | 2.8M bad requests |
| 99.9% | 40.3 min | 280k bad requests |
| 99.95% | 20.2 min | 140k bad requests |
| 99.99% | 4.0 min | 28k bad requests |

The budget is a shared currency between feature velocity and reliability work. While budget remains, teams ship, run chaos experiments, and do risky migrations. When it is exhausted, policy shifts effort to reliability until it recovers. This turns the abstract tension from [Maintainability Principles](#maintainability-principles) into an explicit, negotiated rule.

**Burn-rate alerting.** Rather than alerting on instantaneous error rate, alert on how fast the budget is being consumed. A burn rate of 1 spends exactly the budget over the window; a burn rate of 14.4 sustained for one hour spends roughly 2% of a 28- or 30-day budget, which justifies paging someone. Multi-window, multi-burn-rate rules (for example, page if the 1-hour *and* 5-minute burn rates both exceed 14.4; open a ticket if the 6-hour and 30-minute rates both exceed 6) catch fast outages quickly and slow leaks eventually, while the short window stops alerts from firing long after recovery.

**Mapping the chapter onto SLO practice:**

| Chapter concept | Operational form |
|---|---|
| Fault tolerance | Availability SLI; error budget pays for chaos experiments and failover drills |
| Load parameters | Capacity SLOs and load tests at the stated peak, with SLIs segmented by load class |
| Percentile latency | Threshold-ratio latency SLIs computed from mergeable histograms |
| Fan-out | Separate SLOs per dependency, with leaf SLOs tighter than the aggregate |
| Scaling | Headroom targets, such as staying within SLO at 2x current peak |
| Maintainability | Toil budgets, change-failure rate, and time-to-restore as operability SLIs |

Two cautions. First, SLOs measure what users experience, so place the measurement point as close to the user as possible (load balancer logs or real-user monitoring), not deep inside the service. Second, an SLO on a component that users never touch directly is only useful if it feeds a user-facing SLO's budget; otherwise it becomes one more dashboard nobody acts on.

---

[← Back to Overview](00-overview.md)
