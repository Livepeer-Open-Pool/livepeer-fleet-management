# The Trouble with Distributed Systems

A program on one computer either works or fails outright. It is deterministic enough that a bug usually shows up as a crash, not as a subtle lie. Once state is spread across machines that talk over a network, that guarantee is gone. Messages vanish or arrive late, clocks disagree, processes freeze for seconds without noticing, and no node can tell whether its peers are dead or just slow. This chapter asks a pessimistic but practical question: what can a node actually *know*, and how do you build correct systems when every observation is delayed, partial, or possibly wrong? The patterns below are the vocabulary for answering it. They are the assumptions you must state, the mechanisms that bound the damage, and the models that let you prove an algorithm correct in spite of all this.

**Patterns in this file:**

- [Partial Failure](#partial-failure)
- [Timeouts and Failure Detection](#timeouts-and-failure-detection)
- [Unreliable Clocks](#unreliable-clocks)
- [Process Pauses](#process-pauses)
- [Leases](#leases)
- [Fencing Tokens](#fencing-tokens)
- [Byzantine Fault Tolerance](#byzantine-fault-tolerance)
- [System Models](#system-models)
- Closing synthesis: [Designing Under Uncertainty](#designing-under-uncertainty)

---

## Partial Failure

> **Intent:** Accept that some components of a networked system will fail while the others keep running, and design so the system as a whole keeps making correct progress anyway.

### Problem

A single machine is built to be all-or-nothing on purpose. If the hardware detects an internal fault such as a memory parity error, the kernel panics rather than return a wrong answer. Distributed systems cannot get that property. A request can reach a remote node, be processed, and have its response dropped. A node can be up but unreachable from half the cluster. A disk can be slow but not failed. These failures are *nondeterministic*: the same operation may succeed, fail, or succeed-but-look-failed, and the caller often cannot tell which happened. Software written with single-machine intuitions, where a call either returns or throws, quietly corrupts data under partial failure.

### How It Works

There are two broad philosophies for large-scale computing:

| | HPC / supercomputer | Cloud / internet services |
|---|---|---|
| Hardware | Specialized, reliable, shared memory or RDMA | Commodity, higher failure rate |
| Network | Specialized topology (torus, dragonfly), low jitter | IP/Ethernet, Clos fabrics, shared and congested |
| Failure strategy | Checkpoint the whole job to durable storage; if any node fails, stop everything and restart from the checkpoint | Keep serving; route around failed nodes; replace them online |
| Availability need | Batch jobs can be paused | Users expect 24/7 low-latency service |
| Effective model | Turns partial failure into total failure | Must tolerate partial failure |

The HPC approach makes a distributed computation behave like a single node: a 10,000-node simulation that checkpoints every hour loses at most an hour when one node dies. That is fine for weather simulation and useless for a checkout service.

Internet-scale systems instead build fault tolerance out of unreliable parts. The mechanisms are:

1. **Redundancy.** Replicate data and run stateless workers behind load balancers so one node's loss is absorbed.
2. **Explicit uncertainty in every remote call.** Each RPC has three outcomes, not two: success, failure, or *unknown*. The unknown outcome must be handled, usually with idempotent retries.
3. **Detection plus reconfiguration.** Timeouts suspect failed nodes; consensus or leases decide who takes over.
4. **Rolling operations.** Upgrades, rebalancing, and node replacement happen while serving traffic, so the system is *always* partially degraded somewhere.

```
Client ──req──▶ Server        Possible realities when no reply arrives:
   │                           (a) request lost in network
   │  (timeout)                (b) server crashed before processing
   ▼                           (c) server is paused (GC) and will process later
 "failed?"                     (d) server processed it; reply lost
                               (e) reply is merely delayed and will arrive
```

The client cannot tell (a) through (e) apart. The only safe assumption is that the operation *may or may not* have taken effect.

### Tradeoffs

- Tolerating partial failure costs complexity: idempotency keys, retry budgets, dedup tables, and consensus for coordination.
- It costs latency, because you wait for quorums or acknowledgements instead of one node.
- In return you get continuous availability and the ability to run on cheap, heterogeneous, or preemptible hardware.
- The checkpoint/restart model is simpler and has higher throughput for tightly coupled computation, but its availability is bounded by the reliability of the *least* reliable node, which gets worse as the cluster grows.

### Proper Use Cases

- **Payment APIs.** Every charge request carries an idempotency key, because a timed-out "charge $40" may have succeeded. Stripe-style idempotency keys exist precisely for outcome (d).
- **Microservice call graphs.** A service calling five dependencies sets per-call deadlines, propagates them (gRPC deadlines), and degrades gracefully, for example by showing a cached recommendation list when the recommender is slow.
- **Training jobs on GPU clusters.** Large ML training is effectively HPC-style: synchronous all-reduce, periodic checkpoints to object storage, and restart on node loss. Partial-failure tolerance is deliberately avoided because elastic training adds complexity.
- **Rolling Kubernetes deployments.** Readiness probes and PodDisruptionBudgets assume some replicas are always down.
- **Spot/preemptible fleets.** Batch frameworks like Spark re-execute lost tasks from lineage rather than restarting the job.

### When Not to Use / Pitfalls

- **Treating timeout as failure.** Retrying a non-idempotent operation after a timeout double-applies it.
- **Assuming the network is reliable inside one data center.** Studies of production data centers report frequent partitions, including partial ones where A can reach B and B can reach C but A cannot reach C.
- **Gray failure.** A node that answers health checks but fails real requests (a full disk, a degraded NIC dropping 5% of packets) is the hardest partial failure. Health checks should exercise the real code path.
- **Over-engineering for small scale.** A single-node PostgreSQL with good backups is often more available in practice than a badly operated five-node cluster.

### Real-World Systems

- **AWS, GCP, Azure** design around fault domains (AZs, zones) and expose partial failure directly. An AZ can degrade without the region failing.
- **MPI-based HPC (Slurm clusters)** and **PyTorch/DeepSpeed training** use checkpoint/restart.
- **Spark** and **Flink** sit in between: Spark recomputes lost partitions from lineage, and Flink restores from distributed snapshots (Chandy-Lamport-style checkpoints) but keeps the job alive.
- **Jepsen** exists to test databases under partial failure: partitions, clock skew, and process pauses.

### Related Patterns

- [Timeouts and Failure Detection](#timeouts-and-failure-detection) is how a node *suspects* that part of the system has failed.
- [Fault Tolerance](01-reliability-scalability-maintainability.md#fault-tolerance) gives the general reliability framing that this pattern makes concrete for networks.
- [Exactly-Once Stream Processing](11-stream-processing.md#exactly-once-stream-processing) handles the "unknown outcome" in stream processing via idempotence and atomic commit.
- EIP: Idempotent Receiver (see the `enterprise-integration-patterns` skill) is the messaging-side answer to retries after ambiguous failure.

---

## Timeouts and Failure Detection

> **Intent:** Decide when to stop waiting for a remote node and treat it as failed, choosing timeouts that balance fast recovery against false suspicion.

### Problem

Datacenter and internet networks are **asynchronous packet networks**. A sender gets no guarantee about when a packet arrives, or whether it arrives at all. There is no upper bound on delay, so no timeout value is ever "correct". Too short, and you declare live nodes dead, triggering failovers that add load to an already struggling system and can cascade. Too long, and users wait while a truly dead node holds a leader role.

### How It Works

**Why delays are unbounded.** Variable delay comes almost entirely from queueing:

- **Switch queues.** Several senders target the same destination port; packets wait in the switch buffer and are dropped when it fills (incast).
- **Receiver OS queues.** All CPU cores are busy, so the kernel queues the packet until the application thread is scheduled.
- **Hypervisor queues.** In a VM, the guest may be descheduled for tens of milliseconds while incoming packets are buffered by the hypervisor.
- **TCP flow and congestion control.** The sender throttles itself before data even reaches the network.
- **TCP retransmission.** A lost packet is retransmitted after a retransmission timeout (RTO). Linux's minimum RTO is 200 ms, so a single drop turns a 0.3 ms RPC into a 200+ ms one. The application sees only the delay, not the loss.

**TCP vs UDP.** TCP gives reliable, ordered delivery by retransmitting, which converts loss into *delay*. UDP gives no retransmission and no flow control, so loss stays loss. For latency-sensitive data where a late packet is worthless (VoIP, video conferencing, game state), UDP is better. The application drops stale data or uses forward error correction instead of stalling the stream. QUIC (HTTP/3) runs over UDP, adding its own reliability per stream to avoid TCP's head-of-line blocking.

**Circuit vs packet switching.** A telephone circuit reserves fixed bandwidth end to end, so latency is bounded. Ethernet/IP shares bandwidth dynamically, which uses links far better for bursty traffic but gives up bounded delay. Datacenters choose utilization; unbounded delay is the price.

**Choosing a fixed timeout.** If you somehow knew max delivery delay *d* and max processing time *r*, then `2d + r` would be a safe timeout. Neither bound exists, so in practice you measure the round-trip distribution (p99, p99.9) and pick a value above the tail, for example a 3 s timeout when p99.9 is 400 ms. Then you accept occasional false positives.

**Adaptive detection: phi-accrual.** Instead of a binary alive/dead verdict, the phi-accrual detector (Hayashibara et al.) outputs a *suspicion level* that rises continuously:

1. Record heartbeat inter-arrival times in a sliding window (say the last 1,000).
2. Fit a distribution to them (normal in the original paper; Cassandra uses an exponential approximation).
3. When time *t* has elapsed since the last heartbeat, compute `φ = -log10(P(next heartbeat arrives later than t))`.
4. Act when φ crosses a threshold. φ = 1 means a ~10% chance of a false suspicion; φ = 8 means about 1 in 100 million.

Worked example: heartbeats normally arrive every 1,000 ms ± 50 ms. At 1,100 ms of silence φ is already high, because two standard deviations is unusual. If the network gets jittery and the spread widens to ± 400 ms, the same 1,100 ms gap yields a low φ. The detector automatically becomes more patient when the network is noisy, which a fixed timeout cannot do.

```mermaid
sequenceDiagram
    participant A as Node A (monitor)
    participant B as Node B
    B->>A: heartbeat t=0
    B->>A: heartbeat t=1000
    B->>A: heartbeat t=2010
    Note over A: window learns mean≈1000ms, σ small
    Note over B: GC pause / partition
    Note over A: t=3100 φ=2 (suspect lightly)
    Note over A: t=3600 φ=9 (convict → trigger failover)
```

**Other detection signals.** Some failures are reported positively: a TCP RST when the process has died but the OS is up, or a script on the node notifying peers when a process crashes (HBase does this). A switch management interface can confirm link-down. These help, but you still need a timeout for the case where nothing reports at all.

### Tradeoffs

| Timeout choice | Benefit | Cost |
|---|---|---|
| Short (e.g., 1 s) | Fast failover, low unavailability | False positives; duplicate work; failover storms under load |
| Long (e.g., 30 s) | Rare false suspicion | Long outages when a node really dies |
| Adaptive (phi-accrual, Jacobson RTT estimation) | Tracks real network behaviour | More state and tuning; can adapt *to* a slowly degrading network and hide it |

Remember also that a false-positive failover is not free. The new leader must replay logs, caches are cold, and clients reconnect. If the "dead" node was only slow from overload, failover moves the load elsewhere and can topple the next node.

### Proper Use Cases

- **Cluster membership in Cassandra/ScyllaDB.** Gossip plus phi-accrual (`phi_convict_threshold`, default 8) decides when to stop routing reads to a replica.
- **Akka Cluster** uses phi-accrual to mark members unreachable before downing them.
- **Raft election timeouts** are randomized (e.g., 150–300 ms in the paper; often 1 s+ in WAN deployments of etcd) so followers rarely start elections simultaneously.
- **Client RPC deadlines** set from measured p99.9, with hedged requests (send a second request after p95 latency) to cut tail latency without declaring anything dead.
- **Load balancer health checks** use several consecutive failures (e.g., 3 × 5 s) before ejecting a backend, trading speed for stability.

### When Not to Use / Pitfalls

- **Equating "no response" with "not executing."** The suspected node may still be running and may still write. You need [Fencing Tokens](#fencing-tokens).
- **Retrying on timeout without backoff and jitter.** This creates retry storms that turn a slowdown into an outage.
- **Using one global timeout** for operations with very different latency profiles (a point read vs a 10 GB scan).
- **Partial partitions.** A can see B, B can see C, A cannot see C. Naive leader election can flap. Raft's PreVote and CheckQuorum extensions exist for this reason.
- **Assuming UDP is "faster" in general.** It only avoids retransmission delay; congestion still causes loss.

### Real-World Systems

- **Cassandra, ScyllaDB, Akka, Hazelcast** use phi-accrual or variants.
- **etcd/Raft:** heartbeat interval plus election timeout, plus PreVote and CheckQuorum.
- **ZooKeeper:** session timeouts (tick time × N). Ephemeral znodes vanish when a session expires.
- **Kubernetes:** node lease heartbeats; `node-monitor-grace-period` before marking a node NotReady.
- **SWIM / memberlist (Consul, Serf):** indirect probing through k random peers to distinguish a failed node from a bad link.

### Related Patterns

- [Partial Failure](#partial-failure) explains why detection is necessary at all.
- [Process Pauses](#process-pauses) covers the main source of false positives from the monitored side.
- [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus) relies on timeouts only for liveness, never for safety.
- [Request Routing](06-partitioning.md#request-routing) depends on membership views built by failure detectors.

---

## Unreliable Clocks

> **Intent:** Use physical clocks only for what they can actually guarantee, measure durations with monotonic clocks, and never order events across nodes by wall-clock timestamps without explicit error bounds.

### Problem

Every machine has a quartz oscillator that drifts, and a synchronization protocol (NTP, PTP) that corrects it imperfectly over a variable-latency network. Code that compares timestamps from different machines, or even from the same machine before and after an NTP adjustment, makes silent ordering errors. The worst part is that clock bugs rarely crash anything. They lose data quietly.

### How It Works

**Two kinds of clocks.**

| | Time-of-day (wall clock) | Monotonic |
|---|---|---|
| API | `clock_gettime(CLOCK_REALTIME)`, Java `System.currentTimeMillis()` | `clock_gettime(CLOCK_MONOTONIC)`, Java `System.nanoTime()` |
| Meaning | Seconds since epoch, comparable across machines (in theory) | Arbitrary origin, meaningful only as a difference on one machine |
| Can jump backwards? | Yes: NTP steps, manual changes, leap seconds | No; NTP may only *slew* its rate slightly |
| Use for | Timestamps shown to humans, coarse cross-node ordering *with error bounds* | Timeouts, elapsed time, rate limiting, lease countdowns |

**Drift and NTP.** Quartz drift depends on temperature and hardware. Google's design assumption for its servers is 200 ppm, which is about 6 ms of error if you resync every 30 s, or 17 s per day without sync. NTP corrects a clock in two ways:

- **Slewing:** speeding up or slowing down the clock (ntpd limits this to 500 ppm) to converge gradually.
- **Stepping:** jumping the clock when the offset is large (ntpd's default step threshold is 128 ms). A step can move time *backwards*.

NTP accuracy is limited by network round-trip asymmetry. Over the public internet, tens of milliseconds of error is common, and much more under congestion. A misconfigured firewall blocking NTP can let a node drift for weeks without anyone noticing. Some nodes refuse a large correction and just stay wrong.

**Leap seconds.** UTC occasionally inserted a 61st second (23:59:60). Software that assumes minutes have 60 seconds broke: the June 2012 leap second triggered a Linux kernel timer bug that pinned CPUs on many Java and MySQL servers, and a 2017 leap second made Cloudflare's DNS code compute a negative duration and fail. Large providers now **smear** the second over 24 hours (Google, AWS), running clocks slightly slow so no 23:59:60 is ever observed. Smeared and non-smeared clocks then disagree by up to 1 s during the window. In 2022 the CGPM voted to stop adding leap seconds by 2035. The general lesson still applies: wall time is a convention, not physics.

**LWW clock-skew data loss.** Last-write-wins conflict resolution with wall-clock timestamps silently drops writes:

```
Real time →        0 ms          5 ms              8 ms
Node A clock:      100.000       100.005
Node B clock (skewed −10 ms):                       099.998

Client 1 → A:  SET x = "blue"   ts=100.005  (real t=5)
Client 2 → B:  SET x = "green"  ts=099.998  (real t=8, causally AFTER reading "blue")

Replication: both replicas receive both writes.
LWW keeps max(ts) = 100.005 → x = "blue"
"green" — the later write, which saw "blue" — is discarded with no error.
```

Client 2's write happened *after*, and even depended on, client 1's write, but a 10 ms skew made it look older. Every replica converges, so nothing looks broken. A write was simply lost. Logical clocks ([Lamport Timestamps](09-consistency-and-consensus.md#lamport-timestamps), [Version Vectors](05-replication.md#version-vectors)) avoid this because they track causality, not elapsed seconds.

**Clock readings as confidence intervals.** Since a reading of "10:00:00.000" is really "somewhere in [09:59:59.990, 10:00:00.010]", the honest API returns the interval. **Google Spanner's TrueTime** does exactly this: `TT.now()` returns `[earliest, latest]`, with uncertainty ε derived from GPS receivers and atomic clocks in each datacenter plus the time since the last sync and an assumed drift rate. The paper reported ε typically within a few milliseconds.

**Commit-wait.** To give transactions timestamps that respect real-time order (external consistency), Spanner does:

1. Acquire locks and choose commit timestamp `s = TT.now().latest`.
2. **Wait** until `TT.now().earliest > s`, which takes about 2ε.
3. Only then release locks and make the commit visible.

If transaction T2 starts after T1's commit becomes visible, T2's `TT.now().latest` is guaranteed to be greater than `s1`, because the two intervals cannot overlap. Commit wait converts clock uncertainty into latency, so Google invests heavily in keeping ε small.

```
T1:  [---ε---]s1 ......wait 2ε...... | visible
T2:                                     [---ε---]s2   → s2 > s1 guaranteed
```

### Tradeoffs

| Approach | Ordering guarantee | Cost |
|---|---|---|
| NTP wall-clock timestamps | None under skew | Cheap; silent data loss with LWW |
| Logical clocks (Lamport, vectors) | Causal (vectors detect concurrency) | Metadata per item; no relation to real time |
| Hybrid logical clocks (HLC) | Causal, close to physical time | Must bound max offset; reads may restart on uncertainty |
| TrueTime + commit wait | Real-time (external consistency) | Specialized hardware; ~ε added to write latency |
| PTP / hardware timestamping | Sub-microsecond sync on good networks | NIC and switch support; operational care |

### Proper Use Cases

- **Timeouts, retries, lease countdowns:** always use the monotonic clock.
- **Distributed SQL snapshot timestamps:** CockroachDB and YugabyteDB use HLC plus a configured maximum clock offset (CockroachDB default 500 ms). Nodes whose clocks drift beyond that self-terminate rather than risk anomalies.
- **Externally consistent transactions:** Spanner with TrueTime. AWS now exposes clock error bounds (ClockBound with the Amazon Time Sync Service), so TrueTime-like designs are possible outside Google.
- **Financial timestamping:** MiFID II requires some trading systems to stay within 100 µs of UTC, which is achieved with PTP and GPS, not NTP.
- **Log correlation and tracing:** wall-clock timestamps are fine for humans if you accept ms-level misordering across hosts.
- **TTL expiry:** acceptable when a few seconds' error is harmless, such as cache eviction.

### When Not to Use / Pitfalls

- **LWW with wall clocks for anything users care about** (Cassandra's default cell-level resolution behaves this way).
- **Measuring elapsed time with `currentTimeMillis()`.** A backwards NTP step yields negative durations.
- **Trusting a timestamp's precision.** Nanosecond resolution says nothing about accuracy.
- **Generating "unique ordered IDs" from wall time alone** without a node ID and sequence component.
- **Assuming cloud VMs have good time.** A paused or migrated VM resumes with a stale clock until resynced.

### Real-World Systems

- **Spanner:** TrueTime with GPS and atomic clocks, plus commit wait.
- **CockroachDB, YugabyteDB, MongoDB (cluster time):** hybrid logical clocks.
- **Cassandra:** client- or coordinator-supplied microsecond timestamps with LWW per cell.
- **AWS Time Sync / ClockBound, Google public NTP (smeared), chrony, PTP (IEEE 1588)** provide the infrastructure.
- **DynamoDB global tables:** last-writer-wins reconciliation between regions.

### Related Patterns

- [Lamport Timestamps](09-consistency-and-consensus.md#lamport-timestamps) give causal ordering without physical time.
- [Conflict Resolution](05-replication.md#conflict-resolution) explains where LWW comes from and its alternatives.
- [Leases](#leases) are only as safe as the clocks and pauses underneath them.
- [Event Time vs Processing Time](11-stream-processing.md#event-time-vs-processing-time) applies the same clock-distrust in stream processing.

---

## Process Pauses

> **Intent:** Assume any thread can be suspended at any instruction for an unbounded time without knowing it, and make correctness independent of how long a step takes.

### Problem

Code often checks a condition and then acts on it, assuming little time passes in between: "my lease has 10 s left, so I can safely write." But a process can be frozen between the check and the act for seconds or minutes. When it resumes, it has no idea it was gone. Its local view is stale, and the rest of the cluster may have declared it dead and moved on.

### How It Works

Sources of pauses, all observed in production:

| Cause | Typical duration | Notes |
|---|---|---|
| Stop-the-world garbage collection | ms to minutes | Old JVM collectors on large heaps (CMS/Parallel) could pause for tens of seconds. ZGC and Shenandoah now target sub-millisecond pauses, but allocation stalls still happen. Go, .NET, and Node have their own pauses. |
| VM suspension / live migration | ms to seconds | Hypervisor snapshots memory and moves the guest; the guest's clock jumps afterwards. |
| CPU steal time | Continuous slowdowns | Noisy neighbours on an oversubscribed host; visible as `%st` in `top`. Burstable instances (credit-based) can throttle hard. |
| Swapping / page faults | ms per fault; minutes when thrashing | A memory access becomes a disk read. Thrashing makes a node *look* alive but useless, so many server deployments disable swap. |
| Synchronous disk I/O | ms to seconds | Including surprise I/O: lazy class loading, `fsync` stalls on a busy disk, network filesystems. |
| Laptop sleep, `SIGSTOP`, debugger | Unbounded | Operator actions are pauses too. |
| cgroup CPU throttling | Up to the CFS period (100 ms) repeatedly | Containers with low CPU limits stall in bursts. |

**Why the process can't notice.** A thread that is not scheduled executes no instructions, so it cannot check the clock. When it resumes, it continues from the next instruction. If that instruction is a write, the write happens with stale assumptions. Even checking the clock right before acting doesn't help, because the pause can fall between the check and the write.

**Mitigations.**

- **Treat GC as planned downtime.** Some latency-sensitive systems warn the runtime ahead of a collection and drain traffic from the node first, similar to rolling restarts. Others use short-lived objects only and restart processes before a full GC is needed.
- **Pause-less runtimes.** Generational ZGC (JDK 21+), Shenandoah, Azul C4, or Rust/C++ with no GC.
- **Real-time OS and language guarantees** (hard real-time) bound pauses but cost throughput and require restricted programming. This is standard in avionics and robotics, not in databases.
- **Design for correctness regardless.** Fence writes ([Fencing Tokens](#fencing-tokens)), keep critical sections idempotent, and verify freshness at the *receiver*, not the sender.

```
Thread T:  check(lease valid) ──▶ [ ...... 20 s GC pause ...... ] ──▶ write(file)
Cluster:                lease expires at +10 s; node B takes lease, writes at +12 s
Result:   T's write lands at +20 s on top of B's. T believed it was safe.
```

### Tradeoffs

- Low-pause collectors trade some throughput, memory overhead (colored pointers, barriers), and CPU for pause predictability.
- Disabling swap converts "slow" into "OOM-killed". That is usually better, because a dead process is easy to detect.
- Real-time scheduling gives bounded latency at large engineering cost.
- Receiver-side checks (fencing) add a little metadata and state at storage, but they make correctness independent of timing. That is the only approach that scales across *all* pause sources.

### Proper Use Cases

- **JVM data stores (Cassandra, Elasticsearch, Kafka, HBase):** tune heap size and GC choice, alert on GC pause duration, and set failure-detector timeouts above the worst observed pause.
- **Kubernetes services:** set CPU *requests* properly and be cautious with tight CPU *limits*, because CFS throttling looks like random pauses.
- **Trading and real-time bidding:** pin threads to isolated cores, pre-allocate memory, and use off-heap buffers to avoid GC.
- **Long-running batch workers:** checkpoint progress and make each step idempotent so a frozen-then-resumed worker can't double-commit.
- **Chaos testing:** inject `SIGSTOP`/`SIGCONT` (Jepsen does this) to prove the system survives pauses.

### When Not to Use / Pitfalls

- **"We use a low-pause GC, so pauses are solved."** VM steal, swapping, and I/O still pause you.
- **Checking `remaining_time > safety_margin` before acting.** No margin is safe against an unbounded pause.
- **Huge heaps "to avoid GC."** Larger heaps can mean rarer but longer pauses.
- **Ignoring the receiving side.** The defence belongs where the effect lands.

### Real-World Systems

- **HBase** had a well-known class of bugs where a region server paused by GC kept writing after its ZooKeeper session expired.
- **Elasticsearch** documents long GC as a leading cause of nodes leaving the cluster.
- **Kafka** brokers and clients set `session.timeout.ms` to tolerate GC; long consumer pauses trigger rebalances and "zombie" consumers.
- **OpenJDK ZGC/Shenandoah, Azul Prime** are the runtime-level responses.

### Related Patterns

- [Leases](#leases) are the canonical victim of pauses.
- [Fencing Tokens](#fencing-tokens) are the canonical fix.
- [Timeouts and Failure Detection](#timeouts-and-failure-detection) must use timeouts above the realistic pause distribution.
- [In-Memory Databases](03-storage-and-retrieval.md#in-memory-databases) are especially sensitive to GC and swapping.

---

## Leases

> **Intent:** Grant a node time-bounded exclusive authority (leadership, a lock, ownership of a shard) that expires automatically if the holder dies, so the system can recover without waiting for a crashed node.

### Problem

A plain lock held by a crashed node blocks everyone forever. You want locks that free themselves: "you own this for 10 seconds; renew or lose it." But expiry depends on time, and time is measured by two parties (grantor and holder) with different clocks and possible pauses. The holder may believe it still holds the lease after the grantor has given it to someone else.

### How It Works

1. Holder requests a lease of duration *D* from a lease service (ZooKeeper session, etcd lease, Chubby lock, or a leader with a quorum).
2. The grantor records expiry = `grant_time + D` *on its own clock*.
3. The holder computes its own conservative expiry. It starts its monotonic timer *before* sending the request, so its view expires no later than the grantor's, and it subtracts a margin for clock drift.
4. The holder renews periodically, for example at *D/3*.
5. If renewal fails, the holder must stop acting before its local expiry.
6. After expiry *plus* a safety margin, the grantor may grant the lease to someone else.

This is correct **only if** the holder's local timer advances no slower than the grantor's (bounded drift) and the holder actually checks before every action, with no pause between check and action. The second condition cannot be guaranteed.

**A broken lease with a GC pause.** Consider a request-processing loop like this pseudocode:

```python
while True:
    req = get_incoming_request()
    if lease.remaining_ms() < 5_000:      # keep a safety margin
        lease = lease.renew()
        if lease is None:
            stop_processing(); break
    if lease.is_valid():
        process(req)                       # writes to shared storage
```

Bugs:

- If `remaining_ms()` compares a grantor-supplied absolute expiry with the *local wall clock*, any clock skew is directly subtracted from safety.
- Even with monotonic time, the following timeline breaks it:

```
t=0      Client 1 acquires lease (D = 30 s) for file F
t=25     Client 1 checks: remaining 5 s  → is_valid() == True
t=25.01  Client 1 enters a stop-the-world GC pause
t=30     Lease expires at the lock service
t=31     Client 2 acquires lease, reads F, writes F (v2)
t=55     Client 1 resumes, still "inside" process(req), writes F (v1')
         → overwrites Client 2's update; F corrupted / lost update
```

Client 1 did nothing wrong by its own reckoning. Lease checks are *advisory from the holder's perspective*. They reduce the window, but they cannot close it.

### Tradeoffs

| Lease duration | Recovery after holder crash | Renewal load | Pause-safety window |
|---|---|---|---|
| Short (2–5 s) | Fast | High; renewals compete with real traffic | Small margin; pauses more likely to exceed it |
| Long (30–60 s) | Slow unavailability after crash | Low | Larger, but still not safe |

Leases avoid the need for a consensus round on every operation. Leader leases let a Raft leader serve linearizable reads locally without a quorum round trip. The price is a correctness dependency on bounded clock drift. Without fencing, leases are a performance optimization, not a mutual-exclusion guarantee.

### Proper Use Cases

- **Leader leases for local reads.** Spanner's Paxos leaders and CockroachDB range leaseholders serve reads without consulting followers, relying on bounded clock uncertainty.
- **Session liveness.** ZooKeeper ephemeral znodes and etcd leases attached to keys mark service-instance liveness; when the lease lapses the key disappears and watchers react.
- **Shard/partition ownership** in stream processors and actor systems (e.g., one worker owns a Kinesis shard via a DynamoDB lease table).
- **Kubernetes leader election** for controllers (`coordination.k8s.io/Lease` objects with `leaseDurationSeconds` and `renewTime`).
- **Cache-coherence leases** (as in the original Gray & Cheriton work): a server promises not to change data for *D* seconds without notifying, and clients cache freely within the lease.

### When Not to Use / Pitfalls

- **Using a lease alone to protect a shared resource** that doesn't check fencing tokens. Redlock-style "distributed locks" over Redis are the famous example: they assume bounded pauses and drift, which real systems violate.
- **Computing expiry with wall clocks** on either side.
- **Renewal on the same thread that does heavy work.** One slow request starves renewal.
- **Forgetting that "lost lease" must stop in-flight work,** including requests already handed to a thread pool.
- **Lease services with non-linearizable reads** can grant overlapping leases after a failover.

### Real-World Systems

- **Chubby** (Google): coarse-grained lock leases with sequencers (fencing).
- **ZooKeeper:** session timeouts and ephemeral nodes; Apache Curator recipes for locks and leader latch.
- **etcd:** `LeaseGrant` / `LeaseKeepAlive`; the `concurrency` package builds mutexes and elections on leases plus revisions.
- **CockroachDB:** range leases (epoch-based, tied to node liveness, and newer leader leases).
- **Kubernetes:** Lease objects for kube-controller-manager and scheduler HA.
- **AWS KCL:** DynamoDB-backed shard leases.

### Related Patterns

- [Fencing Tokens](#fencing-tokens) are what makes a lease safe for writing to shared storage.
- [Process Pauses](#process-pauses) are why holder-side checks are insufficient.
- [Coordination Services](09-consistency-and-consensus.md#coordination-services) are where leases are usually granted.
- [Single-Leader Replication](05-replication.md#single-leader-replication) uses leader leases to avoid split-brain.

---

## Fencing Tokens

> **Intent:** Attach a monotonically increasing number to every grant of a lock or lease, and have the protected resource reject requests carrying an older number, so stale holders cannot do damage no matter how long they were paused.

### Problem

Leases and timeouts let the system *move on* from a node it thinks is dead, but they can't stop that node from coming back and acting on stale authority. The "zombie" holder (a paused process, a partitioned old leader, a delayed packet) is a split-brain risk. The holder cannot reliably detect its own staleness, so the check has to happen somewhere else.

### How It Works

1. Every time the lock service grants the lock/lease, it returns a **token** strictly greater than any previously issued token.
2. The client includes the token in every write to the protected resource.
3. The resource remembers the **highest token it has seen** (per object or per lock) and rejects any request with a lower token. Writes with an equal token are allowed for the current holder.

```
Lock service          Client 1              Client 2            Storage (max_seen)
    │── grant tok=33 ──▶│                                              (0)
    │                   │  [GC pause...]
    │   lease expires   │
    │── grant tok=34 ─────────────────────────▶│
    │                   │                      │── write(F, tok=34) ──▶ ok (34)
    │                   │  [resumes]
    │                   │── write(F, tok=33) ─────────────────────────▶ REJECT 33<34
```

**Getting tokens from ZooKeeper.** Every ZooKeeper state change gets a **zxid**, a 64-bit transaction ID whose high 32 bits are the leader epoch and low 32 bits a counter. It is totally ordered and monotonic across leader changes. When a client acquires a lock by creating an ephemeral sequential znode, the creation zxid (`czxid` in the znode's `Stat`) or the sequence number in the node name serves as a fencing token. The znode version (`version`, `cversion`) works too. Example: client A creates `/locks/f-0000000033` with `czxid = 0x500000012`. After A's session expires, client B's lock node has `czxid = 0x500000047`. Storage that saw `0x500000047` rejects anything bearing `0x500000012`.

**Storage-side checks.** The resource must participate. The check and the write must be atomic at the storage layer:

- **Conditional writes / compare-and-set:** `UPDATE files SET data=?, fence=? WHERE id=? AND fence <= ?`.
- **etcd transactions:** `Txn(If(mod_revision(lockKey) == myRev)).Then(Put(...))` ties the write to the still-current lock revision. This works when the protected data lives in etcd itself.
- **Object storage conditional puts** (`If-Match` ETags; S3 added conditional writes in 2024) can implement a per-object version check.
- **Log/journal epochs:** HDFS's Quorum Journal Manager makes each new active NameNode obtain a higher epoch number from a majority of JournalNodes, which then refuse writes from lower epochs. Kafka fences zombie transactional producers with a **producer epoch** bumped on each `initTransactions()`, and fences stale controllers with a controller epoch.

If the resource is something you can't modify, such as a legacy file server or a third-party API, you can't fence, and you should design so only one writer can reach it (e.g., a single proxy that itself is fenced).

### Tradeoffs

- **Cost:** one extra integer per request and per protected object, plus an atomic compare at the storage layer. This is cheap.
- **Benefit:** correctness no longer depends on pause bounds or clock drift. Leases go back to being a liveness mechanism, which is all they were good for anyway.
- **Limits:** fencing assumes non-Byzantine clients. A malicious client can just send a large token. It also requires every writer path to carry the token, and one forgotten code path reopens split-brain.
- **Granularity:** per-lock tokens are simple. Per-object tokens need the storage to track many maxima.

### Proper Use Cases

- **Leader-written shared storage:** a primary writing to a shared disk or object store includes its epoch; the store rejects writes from deposed primaries.
- **Exactly-once producers:** Kafka transactional producers; a restarted instance with the same `transactional.id` fences its predecessor.
- **Distributed cron / job schedulers:** a worker claiming a job gets a token; the job table update is conditional on it, so a paused worker that wakes late can't overwrite results.
- **Database failover with shared WAL storage:** disaggregated databases (Aurora-style, Neon) reject log writes from an old compute node's term.
- **Coordinator handoff in stream processors:** checkpoint commits are tagged with the job manager's leadership session ID.

### When Not to Use / Pitfalls

- **"Our lock service is very reliable, so we skip tokens."** Reliability of the lock service doesn't help; the failure is in the *holder*.
- **Checking the token in the client** before writing. That is the same check-then-act race again.
- **Non-monotonic tokens** such as UUIDs or timestamps from skewed clocks.
- **Multiple storage replicas that each check independently but aren't linearizable.** A stale replica may accept a lower token.
- **Using Redis `SET NX PX` locks** for correctness-critical work without tokens. Kleppmann's 2016 critique of Redlock rests on this point.

### Real-World Systems

- **Chubby** "sequencers": an opaque byte string with lock name, mode, and generation number that servers can validate.
- **ZooKeeper:** zxid, czxid, and znode versions used as tokens by HBase, Kafka (pre-KRaft controller epoch via ZK), and Curator recipes.
- **etcd:** revision numbers and lease IDs; Kubernetes uses `resourceVersion` for optimistic concurrency.
- **HDFS QJM epochs, Kafka producer/leader/controller epochs, Raft terms** (a follower rejects AppendEntries from a lower term, which is fencing built into the protocol).

### Related Patterns

- [Leases](#leases) produce the authority that tokens fence.
- [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus) uses epoch/term numbers as the same idea internally.
- [Preventing Lost Updates](07-transactions.md#preventing-lost-updates) uses compare-and-set, the storage primitive that implements the check.
- EIP: Idempotent Receiver (see the `enterprise-integration-patterns` skill) is a receiver-side defence of the same "check where the effect lands" kind.

---

## Byzantine Fault Tolerance

> **Intent:** Reach agreement even when some nodes behave arbitrarily, through bugs, corruption, or malice, by sending conflicting or forged messages, as long as fewer than a third of them misbehave.

### Problem

All the patterns above assume nodes are *unreliable but honest*: slow, paused, or crashed, but never lying. A Byzantine node can claim to have received a message it didn't, tell different peers different values, or forge a vote. Crash-tolerant protocols like Raft fail badly under such behaviour. One malicious Raft leader can make followers commit conflicting logs.

### How It Works

**The bound.** With *f* Byzantine nodes, you need *n ≥ 3f + 1* nodes. Quorums must be *2f + 1*, so any two quorums intersect in at least *f + 1* nodes, at least one of which is honest. Compare crash-tolerance, where *n ≥ 2f + 1* with majority quorums suffices.

**PBFT-style protocol (Castro & Liskov), sketched for n = 4, f = 1:**

1. **Pre-prepare:** the primary assigns sequence number *s* to request *m* and broadcasts it.
2. **Prepare:** each replica broadcasts PREPARE(s, digest(m)). A replica is *prepared* after seeing 2f matching prepares plus the pre-prepare, which ensures no conflicting *m'* can be prepared for *s* in this view.
3. **Commit:** replicas broadcast COMMIT. After 2f + 1 commits, execute and reply.
4. **Client** accepts a result once *f + 1* replicas return the same answer.
5. **View change:** if the primary is faulty or slow, replicas time out and elect the next primary, carrying over prepared certificates.

Messages are authenticated with signatures or MACs. Communication is O(n²) per decision. Newer protocols (HotStuff, used by Diem/Aptos-style chains, and Tendermint/CometBFT) reduce this to linear communication with threshold signatures and pipelining.

**Permissionless variants.** Bitcoin-style Nakamoto consensus replaces "count votes from known nodes" with "count proof-of-work", because in an open network identities are free (Sybil attacks). It gives only probabilistic finality. Proof-of-stake chains (e.g., Ethereum's Gasper) combine stake-weighted BFT finality with a fork-choice rule.

**Where Byzantine faults matter.**

- **Mutually distrusting parties:** blockchains, cross-organization ledgers, and certificate transparency logs (which use Merkle-tree audit proofs rather than BFT consensus).
- **Aerospace and safety-critical control:** radiation can flip bits in memory or CPU registers, making a computer produce wrong but well-formed outputs. Flight-control systems use redundant computers (often triple or quadruple) with voting, and spacecraft use radiation-hardened parts plus cross-checking.

**Where they mostly don't.** In a datacenter run by one organization, all nodes run your code. A software bug is replicated to all replicas identically, so BFT does nothing for it. Insider attackers who compromise one node often can compromise all. Authentication, authorization, and encryption are the right tools there.

**Cheap partial defences** against "weak lying" that are worth deploying everywhere:

- Application-level checksums (TCP's 16-bit checksum misses some corruption; Ethernet CRCs only cover individual links).
- Validate all external input: sizes, ranges, and protocol states.
- NTP clients query several servers and discard outliers.
- End-to-end checksums in storage (ZFS, HDFS block checksums, Kafka record CRCs).

### Tradeoffs

| | Crash fault tolerant (Raft/Paxos) | Byzantine fault tolerant (PBFT/HotStuff) |
|---|---|---|
| Nodes to tolerate f faults | 2f + 1 | 3f + 1 |
| Message complexity | O(n) per decision | O(n²) classic; O(n) with threshold signatures |
| Crypto | Optional (TLS) | Required: signatures on votes |
| Latency | 1 RTT from leader (steady state) | 2–3 phases |
| Protects against software bugs? | No | Only if replicas run *diverse* implementations |

### Proper Use Cases

- **Permissioned blockchains** among competing firms (Hyperledger Fabric's BFT orderer, CometBFT-based chains).
- **Public blockchains** (Bitcoin PoW, Ethereum PoS) where participants are anonymous and adversarial.
- **Avionics and spacecraft** with redundant voting computers and radiation-induced faults.
- **Multi-cloud or multi-operator key management** where no single operator is trusted (threshold signing, MPC custody).
- **Defence against corrupt storage:** end-to-end checksums and Merkle trees (Git, IPFS, ZFS) give tamper-evidence without full BFT.

### When Not to Use / Pitfalls

- **Inside one organization's datacenter** for ordinary databases. You pay 50% more nodes and cryptographic overhead for threats you don't have.
- **Expecting BFT to fix bugs.** Identical replicas fail identically; you need N-version programming for that.
- **Ignoring Sybil resistance.** BFT's *f < n/3* is meaningless if attackers can create identities freely.
- **Confusing gray failures with Byzantine ones.** A flaky link that drops some messages is not malice, but it can still break crash-fault protocols in surprising ways. Cloudflare titled its 2020 write-up of an etcd/Raft outage from a partially failed switch "A Byzantine failure in the real world".

### Real-World Systems

- **PBFT** and descendants: BFT-SMaRt, HotStuff, Tendermint/CometBFT, Aptos/Diem-BFT.
- **Bitcoin, Ethereum:** Nakamoto consensus and PoS finality gadgets.
- **ZFS, HDFS, Kafka, Parquet:** checksums as lightweight corruption detection.
- **Certificate Transparency (RFC 6962), Git:** Merkle-tree tamper evidence.

### Related Patterns

- [System Models](#system-models) shows where the Byzantine failure model fits.
- [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus) is the crash-tolerant counterpart.
- [Auditability](12-future-of-data-systems.md#auditability) gives integrity checking through cryptographic logs without full BFT.
- [Fencing Tokens](#fencing-tokens) assume honest clients; the BFT model doesn't.

---

## System Models

> **Intent:** State precisely what you assume about timing and failures, so an algorithm can be proven correct for that model and you know which real-world violations would break it.

### Problem

"Distributed algorithm X is correct" means nothing without saying *under what assumptions*. Does it assume messages arrive within 1 s? That crashed nodes stay crashed? That disks survive a crash? Real systems violate whatever assumption you pick, sometimes. A system model lets you reason about the common case precisely and name the rare cases explicitly.

### How It Works

**Timing models.**

| Model | Assumption | Realism |
|---|---|---|
| Synchronous | Bounded network delay, bounded pauses, bounded clock error | Unrealistic for IP networks; holds for some hardware buses and real-time systems |
| Partially synchronous | Behaves synchronously *most* of the time, but bounds can be exceeded for unbounded periods (formalized by Dwork, Lynch & Stockmeyer) | The realistic model for datacenters; Raft and Paxos are designed for it |
| Asynchronous | No timing assumptions at all, no clocks, no timeouts | Very restrictive; FLP (Fischer, Lynch & Paterson, 1985) proves deterministic consensus can't guarantee termination if even one node may crash |

**Failure models.**

| Model | Nodes may… | Survives across failure |
|---|---|---|
| Crash-stop | Halt at any moment and never return | Nothing |
| Crash-recovery | Halt and later restart | Stable storage persists; in-memory state lost |
| Byzantine | Do anything, including lying and colluding | n/a |

Most practical consensus algorithms assume **partially synchronous + crash-recovery**. That is why Raft persists `currentTerm`, `votedFor`, and the log to disk *before* replying. Losing them on restart could let a node vote twice in one term.

**Correctness properties: safety vs liveness.**

- **Safety:** "nothing bad happens." If it's violated, you can point to the moment it broke, and it can't be undone. Examples: uniqueness (two nodes never both hold the lock with the same token), monotonic sequence (tokens increase), linearizability.
- **Liveness:** "something good eventually happens." At any finite moment it might still be satisfied later. Examples: availability (a request eventually gets a response), termination of consensus, eventual consistency.

For a fencing-token lock service the specification reads:

- *Uniqueness* (safety): no two requests for a token return the same value.
- *Monotonic sequence* (safety): if request x completed before y began, then token_x < token_y.
- *Availability* (liveness): a node that requests a token and doesn't crash eventually gets a response.

The standard design rule is that **safety must hold in all executions of the model**, even if every node crashes or the network is down for a week. Liveness may be conditional: "if a majority is up and the network stabilizes for long enough." Raft never commits conflicting entries (safety), and it makes progress only when a leader can be elected (liveness).

```
                 Safety (always)        Liveness (eventually, conditionally)
Timeouts         never used             used to trigger elections/retries
Clocks           never relied upon      used for leases as optimization
Quorums          intersection proof     need majority alive
```

**Model vs reality.** Models abstract away things that do happen: disks that lose fsynced data after power loss, firmware bugs, a node that recovers with *amnesia* (wiped disk) and rejoins as if it had voted, and network equipment that corrupts packets despite checksums. Production algorithms add defences: checksums, node identity incarnation numbers, and careful membership change. Proofs (TLA+, formal verification) tell you the algorithm is right *for the model*. Testing (Jepsen, deterministic simulation) tells you whether the implementation and model match reality.

### Tradeoffs

- Stronger assumptions (synchronous) allow simpler, faster algorithms but fail catastrophically when violated.
- Weaker assumptions (asynchronous) are robust but make some problems impossible or force randomization.
- Partial synchrony is the practical compromise: always safe, live when the network behaves.
- Byzantine models cost 3f+1 replicas and crypto; crash models are cheaper but trust every node.

### Proper Use Cases

- **Designing a replication protocol:** write the model first (partially synchronous, crash-recovery, f of 2f+1 may fail), then the safety invariants, then the algorithm.
- **Specifying with TLA+ or P:** AWS has used TLA+ for S3, DynamoDB, and others. MongoDB and CockroachDB model-check their protocols.
- **Deterministic simulation testing:** FoundationDB, TigerBeetle, and others run the real code in a simulated network/disk/clock with injected faults to explore the model's edge cases.
- **Postmortem analysis:** classify the incident. Was it a model violation (fsync lied) or an algorithm bug within the model?
- **Choosing a database:** check the vendor's stated model against your environment, for example whether it assumes clock offset below 500 ms.

### When Not to Use / Pitfalls

- **Making safety depend on timing.** If correctness requires "GC pauses < 10 s", you are in the synchronous model whether you admit it or not.
- **Assuming stable storage is stable.** Fsync errors, firmware lies, and misconfigured write caches break crash-recovery assumptions.
- **Treating FLP as "consensus is impossible."** It rules out *guaranteed* termination in a fully asynchronous model; partial synchrony or randomization gets around it in practice.
- **Liveness-only testing.** "It eventually recovered" says nothing about whether data was corrupted along the way.

### Real-World Systems

- **Raft (etcd, Consul, CockroachDB, TiKV, Kafka KRaft), Multi-Paxos (Spanner, Chubby), Zab (ZooKeeper):** partially synchronous, crash-recovery.
- **PBFT/HotStuff family:** partially synchronous, Byzantine.
- **FoundationDB, TigerBeetle:** deterministic simulation; TigerBeetle explicitly models storage faults beyond crash-recovery.
- **Jepsen:** empirical checking of safety claims under partitions, pauses, and clock skew.

### Related Patterns

- [Fault-Tolerant Consensus](09-consistency-and-consensus.md#fault-tolerant-consensus) is the main algorithm family designed within these models.
- [Byzantine Fault Tolerance](#byzantine-fault-tolerance) covers the strongest failure model.
- [Timeouts and Failure Detection](#timeouts-and-failure-detection) supply liveness, never safety.
- [Linearizability](09-consistency-and-consensus.md#linearizability) is a safety property you will want to prove within a model.

---

## Designing Under Uncertainty

The patterns in this chapter add up to a set of working rules for any system that spans more than one machine:

1. **A node cannot trust its own judgment.** It can't know whether it's been paused, whether its clock is right, or whether the cluster still considers it the leader. Decisions about who is alive, who leads, and who owns a lock must be made by a **quorum**, not by any individual node, and each node must defer to the quorum's verdict.

2. **Safety must not depend on time; liveness may.** Use timeouts, leases, and clocks to *make progress* and to *suspect* failures. Never use them as the only thing preventing corruption. Put an epoch, term, or fencing token on every authority, and check it **where the effect lands**: the storage, the log, the downstream service.

3. **Every remote call has three outcomes.** Success, failure, unknown. Design the unknown path deliberately: idempotency keys, conditional writes, deduplication, and reconciliation.

4. **Order with logic, not with wall time.** Use logical clocks, version vectors, consensus-assigned sequence numbers, or HLC with explicit uncertainty bounds. If you need real-time ordering, pay for it explicitly (TrueTime commit wait, or a single linearizable sequencer).

5. **Name your model.** Write down your timing assumptions, failure model, and safety and liveness properties. Then test the implementation against faults *outside* the happy path: Jepsen-style partitions, `SIGSTOP` pauses, clock jumps, disk faults, and deterministic simulation.

6. **Choose your faults.** Crash-tolerance is enough for most single-organization systems. Byzantine tolerance is for mutually distrusting parties and radiation-exposed hardware. Cheap integrity checks such as checksums and input validation are worth adding everywhere.

7. **Prefer boring, proven building blocks.** Few teams should implement consensus or failure detection from scratch. Use etcd, ZooKeeper, a Raft library, or a database that embeds one, and spend your effort on fencing at the edges where your application meets them.

The next chapter, [Consistency and Consensus](09-consistency-and-consensus.md), turns these constraints into guarantees: linearizability, ordering, and fault-tolerant agreement built on top of an unreliable world.

---
[← Back to Overview](00-overview.md)
