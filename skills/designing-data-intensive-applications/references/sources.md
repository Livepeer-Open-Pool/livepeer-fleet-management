# Sources and Verification

## Provenance and scope

This skill is an independent synthesis based on Martin Kleppmann's *Designing Data-Intensive Applications* (O'Reilly, 1st edition 2017; a 2nd edition co-authored with Chris Riccomini exists), together with a companion deep dive (the `catalog/` directory) that restates the book's mechanisms as 106 patterns and adds notes on where practice has moved since 2017. It is not an official or endorsed product of Martin Kleppmann, Chris Riccomini or O'Reilly Media. The instructions, decision tables, checklists, worked examples and evaluation cases are original adaptations.

The book itself is not included and is not required. Do not reproduce passages from it, and do not attribute quotations or page numbers to it: this package contains none, and any that appear in an answer would be invented.

## Canon versus extensions

Distinguish these three layers in answers. Say which layer a claim comes from when it matters.

| Layer | What it contains | How to cite in answers |
|---|---|---|
| **Canon (the book, 1st edition structure)** | The mechanisms and arguments: reliability/scalability/maintainability, data models, storage engines, encoding, replication, partitioning, transactions, distributed-systems faults, consistency and consensus, batch, streams, derived data and ethics | "DDIA describes…", "In Kleppmann's framing…" |
| **Primary research the book builds on** | Papers and talks listed below (Dynamo, Spanner, Raft, SSI, CAP proof, end-to-end argument, and others) | Name the paper and authors |
| **Later and community extensions (catalog "modern notes")** | Developments after 2017 or outside the book: Raft as the default, KRaft and Kafka 4.0, lakehouse table formats, streaming databases, incremental view maintenance engines, local-first sync engines, UUIDv7, ZGC, SQL/PGQ and GQL, S3 conditional writes, recent Jepsen findings, product version details | "Since the book was written…", "Current practice…", with a version caveat |

The skill's own heuristics (for example "scale gate before distribution", severity levels, the decision rules in SKILL.md) are synthesis, not quotations.

### Canon versus extension, topic by topic

| Topic | Canon (book) | Later or community extension (catalog modern notes) | Verify before asserting |
|---|---|---|---|
| Reliability vocabulary | Faults vs failures, load parameters, percentiles, fan-out, maintainability | SRE practice: SLIs as ratios, error budgets, burn-rate alerting; HdrHistogram, DDSketch, OpenTelemetry exponential histograms | Tool features per version |
| Scaling | Shared-nothing scale-out; avoid premature distribution | Disaggregated compute/storage (Aurora, Neon, AlloyDB, Snowflake); much larger single machines | Product architecture claims |
| Data models | Relational vs document vs graph; declarative queries; schema-on-read/write | Convergence: JSONB, `$lookup`, SQL/PGQ (SQL:2023), GQL (2024), vector columns | Standard and extension support per product |
| Storage engines | Logs, hash indexes, SSTables/LSM, B-trees, WAL, column stores, in-memory | UUIDv7/ULID, Ribbon/xor filters, Parquet/Iceberg/Delta, DuckDB, object-storage-native engines | Engine defaults and file-format features |
| Encoding | Thrift, Protobuf, Avro, compatibility, dataflow modes | Protobuf Editions, Buf, registry modes, safetensors, durable execution (Temporal, Restate) | Library versions |
| Replication | Leader/multi-leader/leaderless, quorums, session guarantees, version vectors | Raft-based failover as default, Aurora/Neon log shipping, local-first CRDT engines | Failover behaviour per product version |
| Partitioning | Range vs hash, secondary indexes, rebalancing, routing | Load-based splits, hash-sharded indexes, KRaft metadata, Cassandra transactional cluster metadata | Feature status |
| Transactions | ACID, weak isolation anomalies, serial execution, 2PL, SSI | Per-vendor matrix (CockroachDB RC, Spanner RR option, MariaDB snapshot setting), Jepsen MySQL and PostgreSQL findings | Isolation defaults and anomaly fixes per version |
| Distributed faults | Partial failure, timeouts, clocks, pauses, leases, fencing, Byzantine faults, system models | ZGC/Shenandoah, ClockBound/Time Sync, leap-second smearing and the 2035 leap-second decision, S3 conditional writes | Cloud service features |
| Consensus | Linearizability, CAP, causality, Lamport clocks, TOB, 2PC, consensus, coordination services | Raft dominance, Kafka 4.0 KRaft-only, Cassandra Accord, ClickHouse Keeper | Release status |
| Batch | Unix philosophy, MapReduce, joins, skew, dataflow engines, Pregel | Spark AQE, storage-partitioned joins, lakehouse commits, dbt | Engine settings and defaults |
| Streams | Brokers, CDC, event sourcing, joins, windows, time, exactly-once | KIP-405 tiered storage, share groups, Flink 2.x disaggregated state, streaming databases (Materialize, RisingWave, Feldera) | KIP and release status |
| Derived data | Unbundling, Lambda/Kappa, end-to-end argument, constraints via logs, timeliness vs integrity, auditability, ethics | Sync engines (Replicache/Zero, ElectricSQL, PowerSync), pg_ivm, transparency logs (Sigstore), EU AI Act, QLDB end of support | Regulatory and product status |

### Claims this skill deliberately does not make

- Exact wording, quotations or page numbers from either edition of the book.
- That a named product is "CP", "AP", "ACID" or "strongly consistent" in general; guarantees are per operation, configuration and version.
- That a benchmark number from the catalog applies to the user's hardware.
- That a Jepsen result for one version applies to another.
- That the 2nd edition reorganizes or revises any specific topic in a particular way.
- That any mechanism is universally best; every recommendation carries its cost and its revisit trigger.

## Concept map

The catalog follows the 1st edition's twelve-chapter structure.

| Book part / chapter | Catalog file | Main skill references |
|---|---|---|
| Part I, Ch 1: Reliable, Scalable, Maintainable Applications | `catalog/01-reliability-scalability-maintainability.md` | capacity-and-latency-math, design-workflow |
| Ch 2: Data Models and Query Languages | `catalog/02-data-models-and-query-languages.md` | database-selection, tradeoffs |
| Ch 3: Storage and Retrieval | `catalog/03-storage-and-retrieval.md` | database-selection, capacity-and-latency-math |
| Ch 4: Encoding and Evolution | `catalog/04-encoding-and-evolution.md` | review-checklist, tradeoffs |
| Part II, Ch 5: Replication | `catalog/05-replication.md` | isolation-and-consistency-guide, tradeoffs |
| Ch 6: Partitioning | `catalog/06-partitioning.md` | capacity-and-latency-math, tradeoffs |
| Ch 7: Transactions | `catalog/07-transactions.md` | isolation-and-consistency-guide |
| Ch 8: The Trouble with Distributed Systems | `catalog/08-trouble-with-distributed-systems.md` | anti-patterns, review-checklist |
| Ch 9: Consistency and Consensus | `catalog/09-consistency-and-consensus.md` | isolation-and-consistency-guide |
| Part III, Ch 10: Batch Processing | `catalog/10-batch-processing.md` | tradeoffs |
| Ch 11: Stream Processing | `catalog/11-stream-processing.md` | tradeoffs, anti-patterns |
| Ch 12: The Future of Data Systems | `catalog/12-future-of-data-systems.md` | design-workflow, tradeoffs |

## Primary research and talks referenced by the catalog

Cite by author and title; locate the current copy yourself rather than trusting a remembered URL.

- **Reliability and latency:** Dean and Barroso, "The Tail at Scale"; McSherry, Isard and Murray, "Scalability! But at what COST?".
- **Storage:** O'Neil et al. (LSM-tree); Bayer and McCreight (B-tree); Lehman and Yao (B-link trees); Mohan et al. (ARIES); Bloom (Bloom filters); Kirsch and Mitzenmacher (double hashing for Bloom filters); Stonebraker et al., "The End of an Architectural Era" (2007); H-Store / VoltDB anti-caching work.
- **Replication:** DeCandia et al., "Dynamo: Amazon's Highly Available Key-value Store" (2007); van Renesse and Schneider, chain replication (2004); CRAQ; Shapiro et al. (CRDTs); dotted version vectors (Riak).
- **Partitioning:** Karger et al., consistent hashing (1997); Lamping and Veach, jump consistent hash; Google Maglev.
- **Transactions:** Berenson et al., "A Critique of ANSI SQL Isolation Levels" (1995); Adya's isolation formalism; Cahill, Röhm and Fekete, "Serializable Isolation for Snapshot Databases" (2008); Ports and Grittner, SSI in PostgreSQL; Härder and Reuter (ACID, 1983).
- **Distributed systems:** Fischer, Lynch and Paterson (FLP, 1985); Dwork, Lynch and Stockmeyer (partial synchrony); Hayashibara et al., phi-accrual failure detector; Castro and Liskov, PBFT; Gray and Cheriton, leases; Corbett et al., Spanner and TrueTime; Kulkarni et al., hybrid logical clocks (2014).
- **Consistency and consensus:** Herlihy and Wing, linearizability; Brewer, CAP (2000, revisited 2012 and 2017); Gilbert and Lynch, CAP proof (2002); Abadi, PACELC; Mahajan, Alvisi and Dahlin, causal consistency limits; Lamport, "Time, Clocks, and the Ordering of Events" and Paxos; Ongaro and Ousterhout, Raft (2014); Oki and Liskov, Viewstamped Replication; Junqueira et al., Zab; Burrows, Chubby; Hunt et al., ZooKeeper; Attiya and Welch (latency lower bounds).
- **Batch:** Dean and Ghemawat, MapReduce (2004); Ghemawat et al., GFS (2003); Malewicz et al., Pregel; Zaharia et al., Spark RDDs.
- **Streams:** Akidau et al., "The Dataflow Model" and MillWheel; Chandy and Lamport, distributed snapshots; Kreps, "The Log" and "Questioning the Lambda Architecture" (2014); Marz, Lambda Architecture.
- **Derived data and correctness:** Saltzer, Reed and Clark, "End-to-End Arguments in System Design" (1984); Kleppmann, "Turning the Database Inside Out" (2014 talk); Kleppmann, "How to do distributed locking" (2016, the Redlock critique); Helland, "Memories, Guesses, and Apologies"; Bailis et al., coordination avoidance and invariant confluence; Hellerstein and Alvaro, CALM.

## Public references

These support attribution and further reading; they are not runtime dependencies.

- Martin Kleppmann. [Designing Data-Intensive Applications book site](https://dataintensive.net/).
- Martin Kleppmann. [How to do distributed locking](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html), 2016.
- Jepsen. [Analyses](https://jepsen.io/analyses) and [Consistency models](https://jepsen.io/consistency).
- The Raft authors. [The Raft consensus algorithm](https://raft.github.io/).

## Known uncertainties

State these when they affect an answer.

1. **Edition.** The structure follows the 1st edition (2017). 2nd-edition specifics (new chapters, changed examples, revised terminology or ordering) are not claimed. If a user cites the 2nd edition, say the skill is organized around the 1st and verify the specific point.
2. **Vendor isolation behaviour changes between versions.** Named isolation levels, defaults, retry error codes and anomaly fixes differ across releases (for example, newer CockroachDB and Spanner releases added weaker opt-in levels; MariaDB added a snapshot-isolation setting MySQL lacks). Verify against current documentation for the exact version and configuration.
3. **Jepsen and other test findings are version-specific.** A reported anomaly may be fixed; absence of a report is not evidence of correctness.
4. **Product facts drift.** Defaults, limits and feature status (Kafka KRaft-only since 4.0, Cassandra Accord rollout, S3 conditional writes, QLDB end of support, Flink 2.x disaggregated state, etc.) come from the catalog's snapshot and may have changed.
5. **Numbers are illustrative.** Worked numbers (Twitter-era rates, fsync latencies, Bloom filter tables, compaction amplification, clock drift) are orders of magnitude for reasoning, not benchmarks. Measure the real system.
6. **Formal anomaly codes.** Correspondences between Berenson P/A codes and Adya G codes in the references are approximate; consult the papers for exact definitions.
7. **Catalog synthesis.** The catalog itself is a secondary source. Where a decision depends on a precise claim from the book or a paper, consult the primary source.
8. **Pattern names are the catalog's.** DDIA explains mechanisms and tradeoffs; it is not a named pattern catalog like *Enterprise Integration Patterns*. The 106 "pattern" names are the deep dive's labels for those mechanisms. Use them for precision, but do not claim the book uses each label as a formal pattern name.

## How to verify a claim

| Claim type | Verify with |
|---|---|
| Isolation level or default of a named database | Current vendor documentation for that version; the database's own `SHOW`/settings output in the user's environment |
| "Strongly consistent", "exactly-once", "ACID" marketing | Formal model name, configuration in force, and the latest Jepsen analysis of that version |
| Replication durability / failover behaviour | Vendor docs plus a failover drill with write verification |
| Throughput or latency numbers | Open-loop load test at peak with percentile histograms |
| Algorithm correctness | The original paper or specification (TLA+ where available) |
| What the book says | The book itself; do not paraphrase from memory as if quoting |

## Citing in answers

| Do | Don't |
|---|---|
| "DDIA's write-skew discussion (Ch 7) uses on-call doctors as the example; here is the interleaving for your booking table." | "As Kleppmann says on page 246, '...'" (invented page and quote) |
| "Snapshot isolation permits write skew; PostgreSQL's REPEATABLE READ is SI. Verify for your version." | "Postgres RR is serializable." |
| "The end-to-end argument (Saltzer, Reed and Clark, 1984) is why the request ID must come from the client." | Attributing the end-to-end argument to DDIA itself |
| "Since the book, Raft has become the default for new systems (catalog note)." | Presenting post-2017 developments as the book's claims |
| "The catalog's sizing example uses 2012-era Twitter numbers; your fan-out distribution decides the design." | Treating illustrative numbers as benchmarks |

## Suggested reading paths through the catalog

Use these when the user wants to learn rather than solve one problem. Read on demand, one chapter at a time.

| Goal | Path |
|---|---|
| Choosing a database for a backend | Ch 2 → Ch 3 → Ch 7 → Ch 5 |
| Designing a globally distributed service | Ch 5 → Ch 6 → Ch 8 → Ch 9 |
| Building data pipelines or event-driven systems | Ch 4 → Ch 11 → Ch 12 → Ch 10 (pair with the `enterprise-integration-patterns` skill) |
| System-design interview preparation | Overview quick-finder → Ch 1 fan-out → Ch 6 → Ch 5 |

## Maintaining this package

- When a vendor changes an isolation default, replication behaviour or error code, update [isolation-and-consistency-guide.md](isolation-and-consistency-guide.md) and [database-selection.md](database-selection.md), and record the change in `CHANGELOG.md` with the version it applies to.
- When a new Jepsen analysis contradicts a statement here, prefer the analysis and note the version range.
- Do not edit `catalog/`; it is the source deep dive. Corrections to it belong upstream.
- Keep the 106 mechanism names identical to the catalog headings so links and vocabulary stay aligned.

## Optional private source consultation

If the user supplies a copy of the book or a companion deep dive, consult a targeted section only when a question exceeds these references, the user asks for a source-grounded explanation, or exact attribution matters. Use the path the user provides; do not search personal folders for a book. Retrieve enough surrounding context to capture qualifications. Keep copyrighted source material out of the skill repository and out of generated outputs beyond brief, attributed excerpts the user explicitly requests.

## Attribution and licensing

- Original skill materials: MIT license, copyright 2026 Mike Zupper (see the repository `LICENSE`).
- The license covers this package only, not the book or the third-party papers and products it discusses.
- Product names are trademarks of their owners and are used for identification.
