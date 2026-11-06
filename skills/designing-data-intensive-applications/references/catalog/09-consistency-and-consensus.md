# Consistency and Consensus

The previous chapter catalogued what goes wrong: lost packets, skewed clocks, paused processes, nodes that can't tell whether they're alive. This chapter asks the constructive question. What *guarantees* can we build on top of that mess, and what does each one cost? The approach is to find general-purpose abstractions such as linearizable registers, causal ordering, total order broadcast, atomic commit, and consensus. Applications can then lean on these instead of re-solving fault tolerance every time. These abstractions turn out to be closely related. Several are formally equivalent to consensus, and knowing which ones need consensus, and which can stay available during a network partition, is the key to choosing a database or designing a replicated service.

**Patterns in this file:**

- [Linearizability](#linearizability)
- [The CAP Theorem](#the-cap-theorem)
- [Causal Consistency](#causal-consistency)
- [Lamport Timestamps](#lamport-timestamps)
- [Total Order Broadcast](#total-order-broadcast)
- [Two-Phase Commit](#two-phase-commit)
- [Fault-Tolerant Consensus](#fault-tolerant-consensus)
- [Coordination Services](#coordination-services)
- Closing synthesis: [Consistency Models Map](#consistency-models-map)

---

## Linearizability

> **Intent:** Make a replicated object behave as if there were a single copy and every operation took effect atomically at one instant between its start and its end.

### Problem

Replication creates multiple copies, and asynchronous replication lets them disagree. A client may write to one replica and then read an older value from another, or two clients may see updates in different orders. Many application invariants (only one leader, a username taken once, a seat sold once) need "the" current value, not "a" recent value. Eventual consistency gives no rule for what "current" means.

### How It Works

**Definition (Herlihy & Wing).** Each operation has an invocation time and a response time. The system is linearizable if every operation can be assigned a single **linearization point** inside its interval, and the resulting sequential history is legal for the object (a read returns the most recent write in that order). This implies **recency**: once any read has returned a new value, every read that *starts* later must return that value or a newer one.

**Register timeline.** Register `x` starts at 0. Client C writes 1 during [10, 30] ms.

```
time (ms):     0    10        20        30        40
Client C:           |------ write(x,1) ------|
Client A:      |--read→0--|                                  ✓ before write began
Client B:                 |--read→1--|                       ✓ overlaps; write may have taken effect
Client A:                              |--read→0--|          ✗ NOT linearizable:
                                                               B already saw 1 and this read
                                                               started after B's read ended
Client D:                                           |--read→1--|  ✓ after write completed
```

Reads concurrent with the write may return either 0 or 1, but once *any* client has observed 1, nobody can go back to 0. This rules out the "flip-flopping" you get when reads hit replicas at different replication lag.

Linearizable systems typically also provide **compare-and-set** (`cas(x, old, new)`), which is what makes them useful for locks and uniqueness.

**Linearizability vs serializability vs strict serializability.**

| Property | Scope | Real-time order? | Question it answers |
|---|---|---|---|
| Serializability | Multi-object *transactions* | No: any serial order is acceptable, even one that "travels back in time" | Do concurrent transactions look like *some* serial execution? |
| Linearizability | Single object, single operations | Yes | Does each read see the latest write, as if there were one copy? |
| Strict serializability (Spanner: "external consistency") | Transactions | Yes | Serializable *and* the serial order respects real-time commit order |

A serializable system may let a read-only transaction see a stale snapshot. That is legal because the transaction can be ordered "before" the write. Snapshot isolation is *not* linearizable by design, since reads come from a point-in-time snapshot. Single-node actual serial execution and two-phase locking are typically strictly serializable. SSI is serializable; whether an implementation is also strict depends on how snapshots relate to real time, especially once it is distributed.

**Where you actually need it.**

- **Leader election and locks.** Every node must agree on who holds the lock. A lease in a linearizable store such as ZooKeeper or etcd gives that. Without linearizability you get split-brain.
- **Uniqueness constraints.** A username, an email, a file path, or "account balance ≥ 0" each need one up-to-date value that all writers agree on, like a CAS on the username key. Seat booking and inventory (don't sell the last item twice) are the same problem.
- **Cross-channel timing dependencies.** The system has two communication paths that can race. Example: a billing service writes `invoice#981` to the database leader, then publishes `invoice.ready(981)` to Kafka. The email service consumes the event and reads the invoice from an *asynchronous follower*, which hasn't applied the write yet, so it sends an email with an empty invoice, or fails. The Kafka message took a faster channel than replication. Fixes: linearizable reads, put the payload in the message, or have the consumer wait for the leader's log position carried in the event.

**Which replication schemes are linearizable?**

| Scheme | Linearizable? | Why |
|---|---|---|
| Single-leader, reads from leader (or synchronous followers) | *Potentially* | Only if the node really is the leader (no delusional deposed leader) and reads go to it; async failover can lose committed writes |
| Consensus (Raft, Zab, Paxos) | Yes, for writes; reads need care | Reads must go through the log, use ReadIndex, or use a valid leader lease. ZooKeeper reads are *not* linearizable without `sync()` |
| Multi-leader | No | Concurrent writes on different leaders; async conflict resolution |
| Leaderless (Dynamo-style) | Probably not | LWW with clocks, sloppy quorums, and even strict quorums with w + r > n can show non-linearizable behaviour (below) |

**Quorums aren't enough.** With n = 3, w = 3, r = 2: a writer sets x = 1 and the update reaches replica 1 first. Reader A reads replicas {1, 2} and sees 1. Reader B, starting after A finished, reads {2, 3} and sees 0, because the write hasn't reached them yet. Quorum overlap holds, yet recency is violated. Making this linearizable requires synchronous read repair (the reader writes back before returning) and quorum reads before writes, and even then it only gives linearizable reads and writes, not CAS.

### Tradeoffs

- **Latency:** linearizable reads and writes need coordination. Attiya and Welch showed that response time must be at least proportional to the uncertainty in network delay. In geo-distributed setups this means cross-region round trips per operation.
- **Availability:** under a partition, replicas cut off from the leader or quorum must refuse requests (see [The CAP Theorem](#the-cap-theorem)).
- **Throughput:** a single ordering point or quorum round limits write scalability. Sharding helps, but cross-shard operations need more machinery.
- Even CPU memory isn't linearizable by default. Multi-core caches trade it away for speed, which is the same trade at a different scale.

### Proper Use Cases

- **Distributed lock / leader election** for a controller, scheduler, or a database primary (Patroni in front of PostgreSQL uses etcd/Consul/ZooKeeper).
- **Unique identifiers:** claiming usernames, short URLs, or idempotency keys with conditional writes (DynamoDB `ConditionExpression` on a strongly consistent table, `INSERT ... ON CONFLICT` on a single primary).
- **Inventory and booking:** decrementing stock or seats with CAS so you never oversell.
- **Configuration and feature flags** where a rollout or rollback must not be seen to "flip back".
- **Financial ledgers:** balance checks before a debit.
- **Cluster metadata:** partition-to-node assignments, schema versions, and Kafka KRaft metadata.

### When Not to Use / Pitfalls

- **Analytics, feeds, counters, carts:** stale-but-available is the better choice, and causal or eventual consistency is cheaper.
- **Believing quorums or "strong consistency" marketing** implies linearizability. Check whether reads go through consensus.
- **Reading from a Raft follower** (etcd's `serializable` read option, ZooKeeper's default reads) and assuming recency.
- **Assuming linearizable single keys give you multi-key transactions.** Linearizability is per object.
- **Async-replicated single-leader failover:** the new leader may be missing acknowledged writes, which breaks linearizability.

### Real-World Systems

- **etcd** (linearizable reads by default, via ReadIndex), **ZooKeeper** (linearizable writes; reads after `sync`), **Consul** (`consistent` read mode).
- **Spanner, CockroachDB, FoundationDB, TiDB, YugabyteDB:** consensus-replicated; Spanner and FoundationDB are strictly serializable. CockroachDB guarantees serializability and single-key linearizability but not strict serializability across unrelated keys.
- **DynamoDB:** strongly consistent reads per item; conditional writes for CAS.
- **Cassandra:** lightweight transactions (Paxos per partition) for linearizable CAS. Ordinary quorum reads are not linearizable.
- **MongoDB:** `readConcern: "linearizable"` combined with `writeConcern: "majority"` on the primary.

### Related Patterns

- [Two-Phase Locking](07-transactions.md#two-phase-locking) and [Actual Serial Execution](07-transactions.md#actual-serial-execution) give strict serializability on a single node.
- [Quorum Reads and Writes](05-replication.md#quorum-reads-and-writes) explains why w + r > n is not sufficient.
- [Total Order Broadcast](#total-order-broadcast) is how linearizable storage is usually built.
- [Read-Your-Writes Consistency](05-replication.md#read-your-writes-consistency) is a weaker per-client guarantee that often suffices.

---

## The CAP Theorem

> **Intent:** Recognize that during a network partition, a replicated system must choose between linearizability and answering every request, and understand how narrow that statement actually is.

### Problem

Engineers want both strong consistency and high availability. Brewer's 2000 conjecture, proved by Gilbert and Lynch in 2002, became a slogan, "pick two of Consistency, Availability, Partition tolerance", and a marketing label ("we're an AP database"). The slogan misleads more than it informs. Partitions aren't optional, and the theorem's definitions are far stricter than the everyday meanings of the words.

### How It Works

**Formal statement (Gilbert & Lynch).** In an asynchronous network where messages between nodes can be lost indefinitely, no read/write register can guarantee both:

- **C:** linearizability, and
- **A:** every request received by a *non-failing node* eventually gets a response (no timeout, no error).

```
   Region East          ✂ partition ✂         Region West
  [Replica 1] ◀────────── X ───────────▶ [Replica 2]
     ▲ write x=5                              ▲ read x
     │                                        │
 Option C: Replica 2 refuses (error/timeout) → linearizable, unavailable in West
 Option A: Replica 2 answers x=old value      → available, not linearizable
```

So the real choice is **C or A *when partitioned***. When the network is healthy, you can have both.

**Why the theorem is narrow.**

- It considers only **one consistency model** (linearizability) and **one fault** (a network partition). It says nothing about node crashes, network delay, disk failures, or performance.
- Its availability is **total availability**: every non-failing node must answer. Real "high availability" (say, 99.99% of requests succeed, clients fail over to the majority side) is achievable with a CP system. Most clients can reach the majority partition.
- It ignores **latency**, which matters every day, while partitions are rare.
- Many systems are neither C nor A in the CAP sense. A single-leader database with async replication and leader-only reads loses availability for clients that can't reach the leader, and it loses linearizability after failover. Labels like "CP" or "AP" hide that.
- Brewer himself revised the framing in 2012: the "2 of 3" formulation is misleading, and designers should manage partitions explicitly (detect, enter a degraded mode, recover).

**PACELC (Abadi).** A more useful classification adds the everyday trade-off:

> If **P**artitioned, choose **A** or **C**; **E**lse (normal operation), choose **L**atency or **C**onsistency.

| System (typical config) | P → | E → | Notes |
|---|---|---|---|
| Cassandra, Riak, DynamoDB (default reads) | A | L | Tunable; quorum reads move toward C at higher latency |
| Spanner, CockroachDB, etcd, ZooKeeper (writes) | C | C | Pay quorum RTTs always |
| MongoDB (majority write concern, primary reads) | C | C (leaning) | Secondary reads make it EL |
| Single-leader async + follower reads (MySQL, PostgreSQL) | — | L | Stale reads in normal operation |

Treat this table as an illustration. Most databases are configurable per operation.

### Tradeoffs

| Choice under partition | You keep | You lose | Typical mitigation |
|---|---|---|---|
| CP | Linearizability, invariants | Requests on minority side fail | Route clients to majority; keep regions independent where possible |
| AP | Every replica answers | Recency; must reconcile conflicts | CRDTs, version vectors, compensating actions |
| (no partition) EC | Consistency | Latency of coordination | Locality-aware leaders, follower reads with bounded staleness |
| (no partition) EL | Low latency | Consistency | Session guarantees (read-your-writes) |

### Proper Use Cases

- **Explaining a design decision:** "During a partition between regions, the minority region rejects writes to account balances (CP) but keeps serving product catalog reads from local replicas (AP)." Choosing per data type is the healthy use of CAP.
- **Geo-distributed shopping cart:** AP with merge-on-conflict (Dynamo's original motivation).
- **Payment authorization:** CP; returning an error is better than double-spending.
- **Mobile/offline-first apps:** effectively an extreme partition, so they are AP by necessity, built on CRDTs or sync with conflict resolution.
- **Evaluating vendor claims:** ask "what does a minority-side client see during a partition?" and "what's my read latency when nothing is wrong?" (PACELC's E half).

### When Not to Use / Pitfalls

- **"We chose CA."** You can't opt out of partitions in a distributed system. CA only describes a single node or a system that loses correctness when partitioned.
- **Using CAP to justify weak consistency for reasons that are really latency.** That's PACELC's E/L trade-off, and you should say so.
- **Classifying a whole database as CP or AP.** Most are tunable per query, and many are neither under some failures.
- **Treating CAP availability as uptime.** A CP system can have five nines in practice.
- **Ignoring weaker-than-linearizable but still useful models.** Causal consistency is achievable under partition (see [Causal Consistency](#causal-consistency)).

### Real-World Systems

- **Dynamo / Cassandra / Riak / ScyllaDB:** availability-first designs with tunable consistency.
- **Spanner, CockroachDB, TiDB, YugabyteDB, FoundationDB:** consistency-first; Brewer's 2017 note on Spanner argues it is "effectively CA" because Google's private network makes partitions very rare. That is a statement about engineering, not a refutation of CAP.
- **ZooKeeper / etcd:** minority partitions can't write; ZooKeeper can serve possibly-stale reads in read-only mode if configured.
- **Couchbase, MongoDB, DynamoDB:** per-operation knobs that move between the poles.

### Related Patterns

- [Linearizability](#linearizability) is the C in CAP.
- [Causal Consistency](#causal-consistency) is the strongest model compatible with A.
- [Leaderless Replication](05-replication.md#leaderless-replication) and [Sloppy Quorums and Hinted Handoff](05-replication.md#sloppy-quorums-and-hinted-handoff) are availability-first mechanisms.
- [Multi-Leader Replication](05-replication.md#multi-leader-replication) is often chosen for partition tolerance across data centers.

---

## Causal Consistency

> **Intent:** Guarantee that if one operation could have influenced another, every node sees them in that order, while letting truly concurrent operations be seen in any order, so the system stays available under partitions.

### Problem

Linearizability imposes a *total* order on all operations, which requires coordination and sacrifices availability. Plain eventual consistency imposes no order, so users see effects before causes: a reply before the question, a comment on a post they can't see, an access-control change applied after the private photo it was meant to hide. Most of what users perceive as "inconsistency" is actually a *causality* violation.

### How It Works

**Causality as a partial order.** Operation A *happens before* B (Lamport's →) if:

1. A and B are on the same process and A came first; or
2. A is sending a message and B is receiving that message; or
3. there's a C with A → C and C → B (transitivity).

If neither A → B nor B → A, they are **concurrent**. Linearizability gives a *total* order: every pair is comparable. Causality gives only a *partial* order: concurrent operations are incomparable, and replicas may apply them in different orders.

```
  Alice:  post P ──────────────▶ (sees comment C) ──▶ like C
                 ╲                     ▲
  Bob:            ╲─▶ reads P ──▶ comment C on P
  Carol:  post Q            (concurrent with everything above)

Causal order requires: P before C, C before "like C".
Q may appear anywhere relative to them on any replica.
```

**Implementation.** A replica must not make a write visible until all writes it causally depends on are visible:

- **Dependency tracking:** each write carries the versions it read or depends on (explicit dependency lists as in COPS/Eiger, or version vectors). Receivers buffer writes until dependencies arrive.
- **Session guarantees:** read-your-writes, monotonic reads, monotonic writes, and writes-follow-reads together make up causal consistency for clients that stick to a session token.
- **Causal tokens / cluster time:** the client remembers the highest logical time it has observed, and servers wait until they've caught up to that time before answering (MongoDB causally consistent sessions use `afterClusterTime`).

**Why it's the strongest available model.** Mahajan, Alvisi and Dahlin proved that no consistency model stronger than (real-time) causal consistency can be both *always available* (in the CAP sense) and convergent. Causal consistency is the ceiling for systems that must keep serving on both sides of a partition. Linearizability implies causality, but you can get causality alone much more cheaply.

**Uniqueness still isn't possible under causality alone.** Two users concurrently claiming the same username are concurrent operations, so both can succeed on different sides of a partition. Constraints that require *deciding a winner before replying* need total order, which means consensus.

### Tradeoffs

| | Eventual | Causal | Linearizable |
|---|---|---|---|
| Available under partition | Yes | Yes | No (minority side) |
| Latency | Local | Local (plus buffering for missing dependencies) | Quorum/leader RTT |
| Prevents effect-before-cause | No | Yes | Yes |
| Prevents concurrent conflicting writes | No | No (needs merge) | Yes |
| Metadata cost | Low | Dependency/vector metadata, can grow with clients | Low per item, but needs coordination |

The practical cost of causal consistency is metadata. Tracking dependencies precisely can mean vectors per client or per key. Many systems approximate it with per-datacenter vectors or HLC timestamps, which may over-approximate dependencies and cause extra waiting.

### Proper Use Cases

- **Social feeds and comments:** never show a reply without its parent, and never show a post to someone just removed from its audience (the access-control-then-post pattern).
- **Collaborative editing and offline-first apps** (Automerge, Yjs): CRDT operations carry causal history; concurrent edits merge.
- **Geo-replicated session stores:** users moving between regions keep their causal session token so they never see their own writes disappear.
- **Chat and messaging:** per-conversation causal ordering, with concurrent messages from different users interleaved arbitrarily.
- **Read-from-secondary scaling with guarantees:** MongoDB causally consistent sessions let you read from secondaries without losing read-your-writes.

### When Not to Use / Pitfalls

- **Enforcing uniqueness or non-negative balances.** Causality can't decide between concurrent operations.
- **Hidden channels.** Causality is only tracked through the system. If Alice tells Bob on the phone, the database doesn't know Bob's later write depends on hers.
- **Unbounded metadata** with many clients. Prune or summarize, or accept false dependencies.
- **Assuming "eventual consistency + read-your-writes" equals causal.** You need all four session guarantees, across all objects.

### Real-World Systems

- **MongoDB:** causally consistent client sessions (since 3.6) using cluster time (HLC).
- **COPS, Eiger** (research), **AntidoteDB** (causal+ with CRDTs, from the SyncFree project).
- **Riak / Dynamo-style stores with version vectors:** detect concurrency and keep siblings, which gives causal tracking per key rather than full causal consistency.
- **Automerge, Yjs, and local-first sync engines:** causal delivery of CRDT operations.
- **Azure Cosmos DB:** its five levels include "session" and "consistent prefix", which sit between eventual and strong and approximate the causal/session family.

### Related Patterns

- [Lamport Timestamps](#lamport-timestamps) extend causal order into a total order.
- [Version Vectors](05-replication.md#version-vectors) are the data structure that detects concurrency.
- [Consistent Prefix Reads](05-replication.md#consistent-prefix-reads) and [Monotonic Reads](05-replication.md#monotonic-reads) are components of causal consistency.
- [The CAP Theorem](#the-cap-theorem) explains why causal is the ceiling for always-available systems.

---

## Lamport Timestamps

> **Intent:** Generate compact logical timestamps that give every operation a unique position in a total order consistent with causality, without physical clocks.

### Problem

Sequence numbers from a single leader give a causally consistent total order, but a single leader is a bottleneck and a single point of failure. Wall-clock timestamps don't respect causality under skew (see [Unreliable Clocks](08-trouble-with-distributed-systems.md#unreliable-clocks)). Per-node counters such as odd/even or preallocated ranges produce unique IDs, but the IDs aren't ordered consistently with causality across nodes.

### How It Works

Each node keeps a counter *c* and has a unique ID. A timestamp is the pair **(c, nodeID)**.

1. On a local event or a write: `c = c + 1`, and stamp the event with `(c, nodeID)`.
2. Send the current `c` with every message and response, including to and from clients.
3. On receiving a message carrying `c'`: `c = max(c, c')`. The next event then increments as in step 1.
4. Order: compare counters; break ties by node ID.

```
Node A (c)                 Client                    Node B (c=4)
 write w1 → c=1, (1,A) ─▶ client max=1
 write w2 → c=2, (2,A)       │── request, max=1 ──▶ c = max(4,1) = 4
                             │                     write w3 → c=5, (5,B)
                             ◀── response, max=5 ──
 request, max=5 ─▶ c = max(2,5) = 5; write w4 → c=6, (6,A)
Order: (1,A) < (2,A) < (5,B) < (6,A)   — w4 causally follows w3 and sorts after it
```

**Key property:** if A → B causally, then `ts(A) < ts(B)`. The converse doesn't hold. `ts(A) < ts(B)` doesn't mean A happened before B; they may be concurrent.

**Lamport timestamps vs version vectors.**

| | Lamport timestamp | Version vector / vector clock |
|---|---|---|
| Size | O(1): one counter + node ID | O(n) entries (per node or per replica) |
| Order produced | **Total** order consistent with causality | **Partial** order equal to causality |
| Detect concurrency? | No: concurrent events get arbitrary order | Yes: incomparable vectors mean concurrent |
| Typical use | Tie-breaking, total ordering, LWW with causal safety | Conflict detection, sibling values, CRDT sync |

**Why Lamport timestamps can't enforce uniqueness.** Suppose two users concurrently request username `ada`. You could give it to whoever has the lower timestamp, but a node only knows it won *after* it has heard from every other node that might hold a lower-timestamped claim. That needs a response from every node, so it isn't fault-tolerant, and one unreachable node blocks everything. The order is only known *after the fact*. To decide at request time you need [Total Order Broadcast](#total-order-broadcast).

**Hybrid logical clocks (HLC).** HLC (Kulkarni et al., 2014) combines a physical timestamp with a Lamport-style logical counter. Timestamps stay close to wall time, which is useful for snapshots "as of 10:00", but they still respect causality and are robust to small skew. This is the modern successor used in distributed SQL.

### Tradeoffs

- Very cheap, both in metadata and computation.
- Silently orders concurrent operations, which is fine for deterministic tie-breaking but loses information about conflicts.
- No relation to real time, so you can't ask "what was the state at 10:00?" HLC fixes that at the cost of depending on a bounded clock offset.
- The total order isn't known in real time, so it can't drive "decide now" decisions.

### Proper Use Cases

- **Deterministic conflict resolution** when causally later writes must win: LWW keyed by Lamport/HLC timestamps instead of wall time, avoiding the skew data-loss scenario.
- **Snapshot timestamps in distributed SQL:** CockroachDB and YugabyteDB use HLC for MVCC versions; MongoDB uses HLC cluster time for causal sessions and oplog ordering.
- **Distributed tracing and debugging:** reconstruct a plausible causal order of log lines across services.
- **Mutual exclusion in textbook algorithms:** Lamport's distributed mutex and Ricart-Agrawala order requests by Lamport timestamp. These are instructive, but not fault-tolerant.
- **Sequence CRDTs** (RGA and similar) use (counter, replicaID) pairs to order inserts deterministically.

### When Not to Use / Pitfalls

- **Detecting concurrent updates** for merging. Use version vectors.
- **Uniqueness and other decide-now constraints.** Use consensus.
- **Expecting gap-free sequences.** Lamport counters jump.
- **Forgetting clients.** Causality through clients is only captured if clients carry and return the max counter.
- **HLC with unbounded clock skew.** A node with a far-future clock drags everyone's logical time forward. Implementations cap accepted offset and reject outliers.

### Real-World Systems

- **CockroachDB, YugabyteDB, MongoDB:** HLC.
- **Cassandra:** wall-clock timestamps, *not* Lamport, which is why LWW skew issues apply.
- **Riak (dotted version vectors), Dynamo:** vectors for concurrency detection.
- **Automerge / Yjs:** Lamport-style (counter, actor) IDs for operation ordering.
- **Kafka:** offsets are leader-assigned sequence numbers per partition, the single-leader alternative.

### Related Patterns

- [Causal Consistency](#causal-consistency) is the partial order these timestamps respect.
- [Version Vectors](05-replication.md#version-vectors) are the concurrency-detecting alternative.
- [Unreliable Clocks](08-trouble-with-distributed-systems.md#unreliable-clocks) is the reason logical clocks exist.
- [Total Order Broadcast](#total-order-broadcast) is what you need when the order must be known as it happens.

---

## Total Order Broadcast

> **Intent:** Deliver every message to every node reliably and in exactly the same order, so replicas that process the same log deterministically end up in the same state.

### Problem

Lamport timestamps give a total order only in hindsight. Single-leader sequence numbers give it in real time, but only until the leader fails, and then you need to agree on who leads. To build replicated state machines, unique constraints, and linearizable storage that survive failures, you need an order that is *fixed as messages are delivered* and *fault-tolerant*.

### How It Works

**Definition (also called atomic broadcast).** A protocol for exchanging messages that guarantees:

1. **Reliable delivery:** if a message is delivered to one correct node, it is delivered to all.
2. **Totally ordered delivery:** all nodes deliver messages in the same order.

Once delivered, a message's position is fixed. Nodes can't insert earlier messages retroactively. This is the difference from Lamport timestamps.

**State machine replication.** If every replica starts from the same state and applies the same log of deterministic commands in the same order, they stay consistent. Database replication logs, Kafka partitions, and Raft logs are all this idea.

**TOB ≡ consensus.** Total order broadcast is equivalent to repeated rounds of consensus: round *k* decides which message is delivered at position *k*. Conversely, given consensus you can build TOB, and given TOB you can solve consensus (everyone proposes, and the first delivered proposal wins). The two problems are interchangeable.

**Linearizable storage from TOB (CAS on a username):**

```
1. Append  CLAIM(username="ada", user=42, msgid=m17)  to the log.
2. Read the log, delivering messages in order, until you see your own m17.
3. If the first CLAIM for "ada" you delivered is yours  → commit, reply success.
   Otherwise                                            → abort, reply "taken".
```

Every node delivers the same first claim, so all agree on the winner, even if the requests arrived at different nodes. Writes are linearizable this way. For **linearizable reads**, choose one:

- Append a read marker to the log and answer when it's delivered (etcd's original approach; costly).
- Get the latest log position, wait until you've applied up to it, then read locally (ZooKeeper `sync()`, Raft **ReadIndex**).
- Read from a replica updated synchronously on write (chain replication's tail).
- Use a leader lease to serve locally (fast, but depends on bounded clock drift).

**TOB from linearizable storage.** Given a linearizable `increment-and-get` register, stamp each message with the next counter value. Nodes deliver strictly in counter order, and because there are no gaps, a node waiting for #6 knows it must wait. That is the reverse direction, and it shows that a linearizable CAS/increment register, TOB, and consensus are all equivalent.

```mermaid
flowchart LR
    C[Consensus] <--> T[Total Order Broadcast]
    T <--> L[Linearizable CAS / increment register]
    L <--> C
    T --> S[State machine replication]
    T --> U[Uniqueness constraints]
```

### Tradeoffs

- **Throughput:** one ordered log is a sequencer bottleneck. Systems shard into many logs (Kafka partitions, Raft groups per range), but then there's no total order *across* shards, and cross-shard operations need 2PC or a global sequencer.
- **Latency:** each append needs a quorum round trip; batching and pipelining amortize it.
- **Availability:** requires a majority of the log's replicas; minority-side clients block.
- **Determinism burden:** state machine replication requires deterministic application logic, with no `now()`, `random()`, or unordered iteration.

### Proper Use Cases

- **Database replication via a consensus log:** every Raft-based database (etcd, CockroachDB per range, TiKV per region) replicates through TOB.
- **Kafka partitions as an ordered event log** with KRaft-managed metadata. Per-partition order lets consumers rebuild state deterministically.
- **Unique usernames, short codes, or account IDs** at scale: partition by key, run TOB per partition, and use the first-claim-wins rule.
- **Serializable transaction processing on a log:** deterministic databases (Calvin, FaunaDB's original design) order transactions first, then execute.
- **Event sourcing:** the event log is the source of truth; read models are deterministic projections.
- **Fencing token generation:** the log position *is* a monotonic token (ZooKeeper's zxid).

### When Not to Use / Pitfalls

- **Assuming Kafka gives total order across partitions.** It doesn't. Choose keys so related events share a partition.
- **Non-deterministic consumers** that diverge when replaying.
- **Treating "message delivered" as "message processed."** Delivery order is fixed, but a consumer crash between processing and recording its offset causes reprocessing, so make effects idempotent.
- **One global log for everything** when the workload could be partitioned.

### Real-World Systems

- **ZooKeeper (Zab), etcd (Raft), Consul (Raft):** TOB underneath their linearizable APIs.
- **Kafka:** a per-partition ordered log; KRaft (sole metadata mode since Kafka 4.0) puts cluster metadata in a Raft log.
- **CockroachDB, TiKV, YugabyteDB:** Raft log per range/tablet.
- **FoundationDB:** a centralized sequencer issues commit versions; resolvers and logs are replicated, with recovery by reconfiguration.
- **Calvin / FaunaDB:** deterministic transaction ordering.
- **Apache BookKeeper / Pulsar:** fenced ledgers forming ordered logs.

### Related Patterns

- [Fault-Tolerant Consensus](#fault-tolerant-consensus) is the algorithm that implements TOB.
- [Log-Based Message Brokers](11-stream-processing.md#log-based-message-brokers) bring the TOB idea to data integration.
- [Event Sourcing](11-stream-processing.md#event-sourcing) applies state machine replication at the application level.
- [Constraints via Logs](12-future-of-data-systems.md#constraints-via-logs) enforces uniqueness through partitioned logs.
- [Replication Log Formats](05-replication.md#replication-log-formats) covers what goes into the log.

---

## Two-Phase Commit

> **Intent:** Make a transaction that spans multiple nodes either commit everywhere or abort everywhere, by first getting every participant to promise it can commit and then broadcasting one irrevocable decision.

### Problem

On one node, atomicity hinges on a single commit record written to the WAL. Across nodes (two shards, or a database plus a message queue), each node commits independently. If one commits and another aborts (a constraint violation, a crash, a timeout), the transaction is half-applied. Sending "commit" to everyone isn't enough, because a node that has committed can't take it back once other transactions have read its data.

### How It Works

Roles: a **coordinator** (transaction manager) and **participants** (resource managers).

1. The application obtains a globally unique transaction ID and does the reads and writes on each participant as an ordinary local transaction.
2. **Phase 1: prepare.** The coordinator sends `PREPARE(txid)` to all participants. Each participant ensures it can commit under all circumstances: it writes all data and a prepare record to durable storage and checks constraints. Then it votes **YES**. A YES is a *promise*. The participant gives up the right to abort unilaterally and must keep the transaction's locks. Any NO, or a timeout, means the coordinator will abort.
3. **Commit point.** If all voted YES, the coordinator writes **COMMIT(txid)** to its own durable log. This is the single point of no return.
4. **Phase 2: commit/abort.** The coordinator sends the decision to all participants and retries forever until each acknowledges.

```mermaid
sequenceDiagram
    participant Co as Coordinator
    participant P1 as Participant 1
    participant P2 as Participant 2
    Co->>P1: prepare(tx7)
    Co->>P2: prepare(tx7)
    P1-->>Co: yes (durably prepared, locks held)
    P2-->>Co: yes
    Note over Co: write COMMIT(tx7) to log ← commit point
    Co--xP1: commit(tx7)  [coordinator crashes here]
    Note over P2: in doubt: holding locks, cannot decide alone
    Note over Co: restart → read log → resend commit
    Co->>P2: commit(tx7)
```

**Coordinator failure and in-doubt transactions.** If the coordinator crashes after participants voted YES but before they receive the decision, those participants are **in doubt** (uncertain). They can't abort, since the coordinator may have logged COMMIT and told someone else. They can't commit either, since it may have decided ABORT. They must wait, *holding row locks*, until the coordinator recovers and reads its log. Other participants don't know the outcome either, so they can't help. If the coordinator's log is lost, a human must resolve it. 2PC is therefore a **blocking** atomic commit protocol.

**Heuristic decisions.** Because indefinitely held locks can freeze an application, XA-style implementations allow a participant to make a **heuristic decision**: an administrator, or a timeout, unilaterally commits or aborts an in-doubt transaction. This explicitly **breaks atomicity**. If the guess is wrong, some participants committed while others aborted (a "heuristic mixed" or "heuristic hazard" outcome), and the inconsistency must be repaired by hand. Heuristics are an escape hatch for catastrophes, not a feature.

**Three-phase commit** adds a pre-commit phase to avoid blocking, but it assumes bounded network delay and node response time, the synchronous model. With unbounded delays it can lose atomicity, so it's rarely used. The real fix is to make the coordinator itself fault-tolerant by replicating its decision via consensus.

**XA.** X/Open XA (1991) is the standard C API for 2PC across heterogeneous resources:

- Resource managers (databases and brokers such as PostgreSQL, MySQL, Oracle, IBM MQ, ActiveMQ) implement `xa_start`, `xa_end`, `xa_prepare`, `xa_commit`, `xa_rollback`, `xa_recover`.
- The transaction manager is usually a **library inside the application process** (Java JTA implementations such as Narayana, Atomikos, Bitronix; app servers). The coordinator log lives on the app server's local disk.
- So if the app server dies or its disk is lost, the coordinator is gone. Participants stay in doubt, and `xa_recover` lists orphaned transactions an admin must resolve.
- XA is a lowest common denominator. It can't detect deadlocks across systems (no lock-graph exchange) and doesn't work with SSI, which would need cross-system conflict detection.

**Database-internal vs heterogeneous.** Distributed databases (Spanner, CockroachDB, VoltDB, MySQL Cluster NDB) run 2PC-like protocols *internally* with replicated coordinators and participants (each a Paxos/Raft group), which avoids the blocking problem and allows protocol optimizations. Heterogeneous XA has none of that.

### Tradeoffs

| | Local transaction | Internal distributed (Spanner/CRDB) | Heterogeneous XA |
|---|---|---|---|
| Atomicity across nodes | n/a | Yes | Yes, until coordinator loss or a heuristic decision |
| Latency | 1 fsync | +1–2 quorum RTTs | +2 RTTs + extra fsyncs on each participant |
| Blocking on coordinator crash | n/a | No (coordinator replicated) | Yes |
| Operational burden | Low | Low | High: orphaned in-doubt transactions, lock pile-ups |

Older industry reports put MySQL distributed transactions at an order of magnitude slower than single-node ones, mostly due to extra fsyncs and lock hold time. 2PC also *amplifies failures*: any participant's slowness stalls everyone.

### Proper Use Cases

- **Cross-shard transactions inside a distributed SQL database:** Spanner, CockroachDB (parallel commits), TiDB (Percolator-style), YugabyteDB. Use these freely; the engine handles the blocking problem.
- **Kafka transactions:** a replicated transaction coordinator writes the decision to an internal log, then writes commit markers to each partition. This gives atomic multi-partition writes and consume-transform-produce.
- **Moving data atomically between two PostgreSQL databases** you control, using `PREPARE TRANSACTION` / `COMMIT PREPARED`, with monitoring of `pg_prepared_xacts`.
- **Legacy enterprise integration** (Java EE with a database and IBM MQ) where XA is already in place and the coordinator log is on reliable storage.
- **Sharded application databases** (Vitess's 2PC mode, Citus) for rare cross-shard writes.

### When Not to Use / Pitfalls

- **Microservice-to-microservice transactions.** Use sagas, outbox + CDC, and idempotent consumers instead of holding locks across services.
- **XA with the coordinator on ephemeral container storage.** A rescheduled pod loses the log, and in-doubt transactions lock rows forever.
- **Leaving prepared transactions lying around.** In PostgreSQL they hold locks and block VACUUM; alert on old entries in `pg_prepared_xacts`.
- **Believing 3PC solves blocking** in real networks.
- **Treating heuristic outcomes as normal.**
- **Assuming 2PC gives isolation.** It provides atomicity. Isolation across participants still needs distributed locking or MVCC with consistent snapshots.

### Real-World Systems

- **PostgreSQL** (`PREPARE TRANSACTION`), **MySQL/InnoDB** (`XA START ... XA PREPARE ... XA COMMIT`), **Oracle**, **SQL Server/MSDTC**.
- **Java JTA:** Narayana, Atomikos; **.NET:** System.Transactions with MSDTC.
- **Spanner:** 2PC across Paxos groups; **CockroachDB:** parallel commits; **TiDB:** Percolator 2PC with a timestamp oracle.
- **Kafka:** transaction coordinator plus commit markers; **Flink:** two-phase-commit sinks aligned with checkpoints.

### Related Patterns

- [ACID Transactions](07-transactions.md#acid-transactions) covers the single-node atomicity that 2PC extends.
- [Fault-Tolerant Consensus](#fault-tolerant-consensus) removes 2PC's single point of failure.
- [Exactly-Once Stream Processing](11-stream-processing.md#exactly-once-stream-processing) uses 2PC-style commits with checkpoints.
- [End-to-End Argument](12-future-of-data-systems.md#end-to-end-argument) gives the alternative of idempotent operations and request IDs instead of distributed transactions.
- EIP: Transactional Client (see the `enterprise-integration-patterns` skill) covers messaging-side transactions, often XA-backed.

---

## Fault-Tolerant Consensus

> **Intent:** Get a group of nodes to agree on a value, or a sequence of values, such that the decision is never contradicted and progress continues as long as a majority are up and can communicate.

### Problem

Leader election, atomic commit, uniqueness constraints, and total order broadcast all reduce to agreeing on something despite crashes and unbounded delays. A naive approach ("the node with the lowest ID is leader") fails under partitions: two sides each elect a leader, and you get split-brain. FLP proves that no deterministic algorithm can guarantee termination in a fully asynchronous system with even one crash, so practical algorithms must lean on partial synchrony for liveness while staying safe always.

### How It Works

**Properties of consensus** (one decision; several nodes propose values):

- **Uniform agreement:** no two nodes decide differently. *(safety)*
- **Integrity:** no node decides twice. *(safety)*
- **Validity:** a decided value was proposed by some node. *(safety, rules out trivial "always decide null")*
- **Termination:** every node that doesn't crash eventually decides. *(liveness, requires a majority alive)*

2PC fails termination: it blocks on coordinator crash.

**Epochs and quorums.** All mainstream algorithms (Raft, Multi-Paxos, Zab, Viewstamped Replication) share one structure:

1. Time is divided into **epochs**: Raft *terms*, Paxos *ballot numbers*, VSR *view numbers*, Zab *epochs*. Each epoch has at most one leader, and epoch numbers increase strictly.
2. A node that suspects the leader is dead starts an election with a higher epoch and asks for votes. It becomes leader only with votes from a **quorum** (a majority).
3. To commit a value, the leader proposes it in its epoch and waits for acknowledgements from a quorum. A node acknowledges only if it hasn't seen a higher epoch.
4. **Two rounds of voting:** one to elect the leader, one to accept each proposal. Because any two majorities overlap in at least one node, a new leader's election quorum always contains someone who saw every committed proposal. The new leader either learns those values or is fenced by a higher epoch.

**Raft, concretely** (5 nodes, tolerates 2 failures):

```
Term 3: Leader L1 replicates entries 1..9; entries 1..8 acked by ≥3 nodes → committed.
        L1 is partitioned with one follower (minority).
Term 4: Three remaining nodes time out; N3 asks for votes. Voters grant only if
        N3's log is at least as up-to-date (last term, last index) as theirs.
        N3 wins 3/5 → leader for term 4. Its log contains 1..8 (guaranteed by overlap).
        L1 (term 3) still thinks it leads, but cannot reach a majority → entry 9 never
        commits. When the partition heals, L1 sees term 4, steps down, and its
        uncommitted entry 9 is overwritten.
```

Terms are the fencing token. A follower rejects AppendEntries from a lower term.

**Algorithm family.**

| Algorithm | Origin | Notes | Used by |
|---|---|---|---|
| Viewstamped Replication | Oki & Liskov 1988; revisited 2012 | View changes, primary-backup framing | Inspired later work; TigerBeetle uses VSR |
| Paxos / Multi-Paxos | Lamport (1989/1998) | Single-decree Paxos plus a stable leader optimization; many variants (Fast, EPaxos, Flexible Paxos) | Chubby, Spanner, Megastore, Cassandra LWT |
| Zab | Yahoo, ZooKeeper | Primary-order atomic broadcast; zxid = (epoch, counter) | ZooKeeper |
| Raft | Ongaro & Ousterhout 2014 | Designed for understandability; strong leader; log matching | etcd, Consul, CockroachDB, TiKV, YugabyteDB, Kafka KRaft, Redpanda, MongoDB's replication protocol (Raft-like) |

Raft has become the default in new systems mostly because it's well specified and has mature libraries (etcd/raft, hashicorp/raft, openraft).

**Limitations.**

- **Synchronous replication cost:** every commit waits for a quorum.
- **Strict majority:** a 3-node cluster tolerates 1 failure; 5 tolerate 2. A minority-side partition can't make progress.
- **Fixed membership by default.** Changes need joint consensus or single-server changes, a common source of bugs.
- **Timeout sensitivity:** in high-latency or flaky networks, spurious elections can stall progress. Raft adds PreVote and CheckQuorum to resist disruptive nodes, and partial partitions can still cause leader flapping.
- **Performance scales with sharding** (many Raft groups), not by adding nodes to one group.

### Tradeoffs

| | Consensus | 2PC | Async primary-backup |
|---|---|---|---|
| Survives coordinator/leader crash without blocking | Yes (majority) | No | Yes, but may lose writes |
| Safety under partition | Yes | Yes (blocks) | Split-brain risk |
| Write latency | 1 quorum RTT + fsync | 2 RTTs + fsyncs | Local fsync |
| Nodes to tolerate f crashes | 2f + 1 | n/a (any crash blocks) | f + 1, unsafe |

### Proper Use Cases

- **Metadata and control planes:** Kubernetes (etcd), Kafka KRaft controllers, HDFS/HBase coordination via ZooKeeper.
- **Replicated databases:** per-range Raft in CockroachDB, TiKV, YugabyteDB; Spanner's Paxos groups.
- **Automatic failover for a single-leader database** without split-brain: Patroni with an etcd/Consul DCS for PostgreSQL; MySQL Group Replication (Paxos-based) and InnoDB Cluster.
- **Linearizable CAS on hot keys:** Cassandra lightweight transactions for "create if not exists".
- **Replicated financial ledgers** with deterministic state machines (TigerBeetle on VSR).
- **Durable job leadership:** a scheduler that must run each job exactly once, elected via consensus with fencing.

### When Not to Use / Pitfalls

- **Implementing your own** consensus, outside of research or with formal verification. Use a proven library or service.
- **Even-sized clusters.** 4 nodes tolerate 1 failure, the same as 3, and add latency.
- **Spreading a Raft group across two data centers.** Losing the larger DC loses the majority. Use three sites, or a witness/tiebreaker.
- **Consensus on the hot data path** for high-volume data that could tolerate eventual consistency.
- **Disks that lie about fsync.** They break the crash-recovery assumption, and nodes "forget" votes.
- **Assuming linearizable reads.** Raft followers serve stale reads unless you use ReadIndex or leases.

### Real-World Systems

- **etcd, Consul, CockroachDB, TiKV/TiDB, YugabyteDB, Kafka (KRaft; ZooKeeper mode removed in 4.0), Redpanda, NATS JetStream, RabbitMQ quorum queues:** Raft.
- **Spanner, Chubby, Megastore, Cassandra LWT, MySQL Group Replication:** Paxos variants.
- **ZooKeeper:** Zab.
- **TigerBeetle:** VSR, with deterministic simulation testing.
- **Cassandra 5.x / trunk:** the Accord protocol (leaderless consensus for general transactions) is under development and rollout. Check your version's status before relying on it.

### Related Patterns

- [Total Order Broadcast](#total-order-broadcast) is what consensus implements in practice.
- [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens) are the same epoch concept exposed to clients.
- [System Models](08-trouble-with-distributed-systems.md#system-models) is the partially synchronous crash-recovery model these algorithms assume.
- [Single-Leader Replication](05-replication.md#single-leader-replication) gains safe failover from consensus.
- [Coordination Services](#coordination-services) package consensus for application use.

---

## Coordination Services

> **Intent:** Package consensus in a small, highly reliable, linearizable key-value service that applications use for leader election, locks, service discovery, membership, and configuration, instead of implementing consensus themselves.

### Problem

Most applications need a handful of decisions made with consensus: who is the leader, which node owns partition 17, what the current configuration is. Few teams should implement Raft. Even with a library, embedding consensus in every service multiplies operational burden. A shared, purpose-built service centralizes the hard part.

### How It Works

**ZooKeeper's toolkit** (etcd's is analogous):

| Feature | ZooKeeper | etcd | Used for |
|---|---|---|---|
| Linearizable atomic ops | `create`, `setData` with version (CAS) | `Txn` with compare on `mod_revision`/value | Locks, uniqueness |
| Total ordering | zxid on every change | Global revision number | Fencing tokens, ordering |
| Failure detection | Sessions + **ephemeral znodes** deleted on session expiry | **Leases** attached to keys | Liveness, auto-release |
| Change notifications | One-shot **watches** (persistent watches in 3.6+) | **Watch** streams from a revision, no missed events | Reacting to leader change, config push |
| Ordered children | Sequential znodes (`lock-0000000042`) | Key prefixes + creation revision | Fair queues, lock recipes |

The ensemble is typically 3 or 5 voting nodes. Data is small (ZooKeeper's default per-node limit is 1 MB; etcd's default backend quota is 2 GB, configurable to 8 GB) and must fit in memory.

**Leader election recipe (ZooKeeper / Curator LeaderLatch):**

```
1. Each candidate creates  /election/n_  as EPHEMERAL_SEQUENTIAL
     → /election/n_0000000031, n_0000000032, n_0000000033
2. The candidate with the lowest sequence number is leader.
3. Each other candidate watches only its immediate predecessor (avoids herd effect).
4. Leader crashes → session expires → its node vanishes → the next candidate's
   watch fires → it re-checks and becomes leader.
5. The leader includes its node's czxid (or a counter) as a fencing token
   on every write to shared resources.
```

**etcd equivalent:** `concurrency.NewElection(session, "/election").Campaign(ctx, id)`. The session holds a lease; the lowest create-revision under the prefix wins. `Leader()` and `Observe()` give the current leader.

**Service discovery.** Instances register under `/services/payments/<instance>` with an ephemeral node or lease. Clients watch the prefix. Strictly, discovery doesn't need linearizability. A slightly stale list is fine, and DNS is often good enough. Consul and Kubernetes Endpoints/EndpointSlices sit between "linearizable registry" and "eventually consistent cache".

**Membership and work allocation.** Live members appear as ephemeral nodes. When membership changes, a leader recomputes partition assignments and writes them to the store. Members watch their assignment. This is how HBase region assignment, Kafka's pre-KRaft controller, and SolrCloud work.

**Scaling reads.** ZooKeeper *observers* and etcd *learners* replicate the log without voting, adding read capacity without enlarging quorums. Reads from them (or ZooKeeper followers) are sequentially consistent, not linearizable, unless preceded by `sync()`.

### Tradeoffs

- **Pros:** a proven consensus implementation, well-tested recipes, and a single place to reason about coordination.
- **Cons:** another critical distributed system to operate, often the most critical one, since everything fails if it does. Writes are slow (quorum + fsync), and data must be small and change slowly.
- **Embedded vs external:** systems increasingly embed Raft (Kafka KRaft, CockroachDB, Redpanda) to remove the external dependency, at the cost of shipping and testing consensus themselves.

| Data pattern | Good fit? |
|---|---|
| Leader identity, locks, config, partition maps (KB–MB, changes per minute) | Yes |
| Membership heartbeats for thousands of clients | Okay, watch session load |
| User data, queues, high-frequency counters | No: use a database or broker |

### Proper Use Cases

- **Controller HA:** Kubernetes kube-controller-manager and scheduler use Lease objects stored in etcd. Custom operators use the same `leaderelection` package.
- **Database failover orchestration:** Patroni (PostgreSQL) stores leader key and cluster state in etcd/Consul/ZooKeeper; Vitess uses a topology service (etcd/ZooKeeper/Consul).
- **Distributed locks with fencing** for cron-like jobs or schema migrations, so only one runner proceeds and its writes carry the lock revision.
- **Dynamic configuration and feature flags** with watches pushing changes to all instances within seconds.
- **Partition ownership** in custom sharded services: a leader assigns shards and workers watch their assignments.
- **Service discovery** in Consul-based or Kubernetes-based estates.

### When Not to Use / Pitfalls

- **Using it as a general database or message queue.** Large values, high write rates, and many watchers degrade the whole cluster. Kubernetes clusters hit etcd limits from overly large or numerous objects.
- **Locks without fencing tokens.** Jepsen's etcd analysis showed etcd's lock API can't by itself guarantee mutual exclusion under pauses and partitions. Use the lock's revision as a token.
- **Ignoring session expiry handling.** Clients must treat "session expired" as "I've lost my leadership" and stop work immediately, not merely reconnect.
- **Thundering herd** from all clients watching the same node; use predecessor watches.
- **Stale reads from followers** assumed to be linearizable.
- **Cross-region ensembles** without care: latency on every write, and a quorum split across regions.

### Real-World Systems

- **Apache ZooKeeper** with **Apache Curator** recipes: HBase, Hadoop HA, Solr, older Kafka, Pulsar/BookKeeper metadata (pluggable now, including etcd).
- **etcd:** Kubernetes, Patroni, Vitess, M3, OpenStack components.
- **HashiCorp Consul:** service discovery, KV, sessions/locks, built on Raft.
- **Google Chubby:** the original coarse-grained lock service used by GFS, Bigtable, and Spanner-era systems.
- **Kafka KRaft, Redpanda, ClickHouse Keeper** (a ZooKeeper-compatible Raft implementation): embedding the coordination layer.

### Related Patterns

- [Fault-Tolerant Consensus](#fault-tolerant-consensus) is the engine underneath.
- [Leases](08-trouble-with-distributed-systems.md#leases) and [Fencing Tokens](08-trouble-with-distributed-systems.md#fencing-tokens) are the primitives these services expose.
- [Request Routing](06-partitioning.md#request-routing) uses coordination services to track partition-to-node mappings.
- EIP: Control Bus (see the `enterprise-integration-patterns` skill) is the configuration and management channel that often rides on these stores.

---

## Consistency Models Map

The guarantees in this chapter and the previous ones form a hierarchy. An arrow means "implies": a system providing the upper model also provides everything below it. The left branch is about **transactions** (isolation of multi-object operations), and the right branch is about **single objects** and real-time order (replica consistency). Strict serializability is where they meet.

```mermaid
flowchart TB
    SS["Strict Serializable<br/>(serializable + real-time order)"]
    SER["Serializable"]
    LIN["Linearizable"]
    RR["Repeatable Read<br/>(ANSI, lock-based)"]
    SI["Snapshot Isolation"]
    SEQ["Sequential"]
    CC["Cursor Stability"]
    MAV["Monotonic Atomic View"]
    RC["Read Committed"]
    RU["Read Uncommitted"]
    CAUS["Causal"]
    PRAM["PRAM"]
    RYW["Read Your Writes"]
    MR["Monotonic Reads"]
    MW["Monotonic Writes"]
    WFR["Writes Follow Reads"]
    EV["Eventual Consistency<br/>(convergence only)"]

    SS --> SER
    SS --> LIN
    SER --> RR
    SER --> SI
    RR --> CC
    SI --> MAV
    CC --> RC
    MAV --> RC
    RC --> RU
    LIN --> SEQ
    SEQ --> CAUS
    CAUS --> PRAM
    CAUS --> WFR
    PRAM --> RYW
    PRAM --> MR
    PRAM --> MW
    RYW --> EV
    MR --> EV
    MW --> EV
    WFR --> EV
    RU --> EV

    classDef unavailable fill:#fde2e1,stroke:#c0392b;
    classDef sticky fill:#fff4d6,stroke:#b9770e;
    classDef total fill:#e2f4e6,stroke:#1e8449;
    class SS,SER,LIN,SEQ,RR,SI,CC unavailable;
    class CAUS,PRAM,RYW,MR,MW,WFR sticky;
    class MAV,RC,RU,EV total;
```

How to read the colours (following the availability classification popularized by Jepsen and Bailis et al.):

- **Red: not available under partition.** Some nodes must refuse or block during a partition. These models need coordination, typically consensus or locking.
- **Yellow: sticky available.** Available as long as each client keeps talking to the *same* replica (or carries a session token that the replica honours). Causal consistency is the strongest model here.
- **Green: totally available.** Any non-failing node can serve any request.

**Shorthand ladder, from weakest to strongest:**

```
eventual → monotonic reads / read-your-writes → consistent prefix → causal
        → sequential → linearizable ─┐
read uncommitted → read committed → snapshot isolation → serializable ─┴→ strict serializable
```

**What real databases actually deliver (Jepsen-informed).** The names on the box often don't match the behaviour under faults. Jepsen's analyses over the past decade have repeatedly found the gap:

- **Isolation-level names are not standardized.** PostgreSQL's REPEATABLE READ is snapshot isolation. Oracle's SERIALIZABLE is snapshot isolation, not serializable. MySQL/InnoDB's default REPEATABLE READ is neither ANSI repeatable read nor snapshot isolation. Jepsen's 2023 MySQL analysis found it permits anomalies such as lost updates that SI forbids.
- **Even "serializable" ships with bugs.** Jepsen's 2020 PostgreSQL analysis found SERIALIZABLE could exhibit G2-item (write-skew-like) anomalies under certain conditions. It was fixed promptly, but it shows that strong claims need adversarial testing.
- **Defaults are weaker than maximums.** MongoDB's analyses found that causal sessions and snapshot transactions only behaved as documented with majority read and write concerns. Defaults such as `w:1` permit lost acknowledged writes on failover. Default PostgreSQL and MySQL run at read committed or weaker. Most applications never opt into serializability.
- **Distributed SQL isn't uniformly strict serializable.** Spanner and FoundationDB are. CockroachDB promises serializability but not strict serializability across unrelated keys, allowing a "causal reverse" between independent transactions. YugabyteDB and TiDB had SI or serializability violations found and fixed during Jepsen testing.
- **Managed services add layers.** A 2025 Jepsen analysis of a managed PostgreSQL multi-AZ cluster configuration reported anomalies (such as long fork) inconsistent with snapshot isolation when reading from replicas. Replica reads change the guarantee even when the engine is sound.
- **Locks from coordination services aren't mutexes** unless fenced. Jepsen's etcd analysis showed this, and the same applies to Redis-based locks.
- **Recurring classes of bugs:** lost writes after leader failover with async replication, stale reads from followers documented as "strongly consistent", and fsync or durability settings that trade safety for benchmarks.

**Practical guidance.**

1. Write down the *invariants* your application needs (uniqueness, non-negative balances, no effect-before-cause). Map each to the weakest model that protects it.
2. Use **linearizable or strict serializable** paths only for those invariants: a conditional write, a consensus-backed lock, a SERIALIZABLE transaction.
3. Use **causal or session guarantees** for user-facing reads that must not go backwards.
4. Use **eventual consistency** with idempotent, commutative updates (CRDTs, append-only events) for everything else.
5. Check the database's actual behaviour under faults: read its Jepsen report if one exists, run your own fault-injection tests, and confirm the isolation level and read/write concern you're *actually* configured with.

---
[← Back to Overview](00-overview.md)
