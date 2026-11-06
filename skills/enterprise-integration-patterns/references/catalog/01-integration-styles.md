# Integration Styles

Before you choose any routing or transformation pattern, you have to decide how two applications will share data and behavior in the first place. Hohpe and Woolf describe four basic styles, roughly in order of increasing sophistication. File Transfer, Shared Database, Remote Procedure Invocation, and Messaging each make a different trade between coupling, timeliness, and operational complexity. The rest of the book argues for Messaging, but a good architect still reaches for each of the other three deliberately, and this file explains when.

**Patterns in this file:**

- [File Transfer](#file-transfer)
- [Shared Database](#shared-database)
- [Remote Procedure Invocation](#remote-procedure-invocation)
- [Messaging](#messaging)
- [Comparing the Four Styles](#comparing-the-four-styles)

---

## File Transfer

> **Intent:** Integrate applications by having one produce files of shared data that others consume on their own schedule.

### Problem

You have several applications, often built by different teams in different languages and on different platforms, that need to exchange data. Each has its own internal model and persistence. You want them to cooperate, but you cannot ask every team to adopt a common runtime or API technology, and some systems (mainframes, packaged ERP, partner systems) can only read and write files. The problem is to find an integration mechanism that is universal, simple, and minimally invasive to each application.

### Forces

- Every platform can read and write files. No other mechanism is as universally available.
- Producers and consumers should not need to know about each other's internals, only the file format.
- Integration teams often cannot modify the applications; they can only add jobs around them.
- Business processes increasingly want fresh data, but frequent file production is costly and awkward.
- Someone has to own file naming, locking, cleanup, and failure handling, and that work is easy to underestimate.

### Solution

The producing application periodically exports data into a file of an agreed format (CSV, fixed-width, XML, JSON Lines, Parquet, Avro). The file is placed in an agreed location: a shared filesystem, an SFTP server, or an object store. Consumers pick it up, parse it, and import it into their own stores. The contract is the file format plus conventions for naming, timing, and completion signaling.

```
+-----------+   export    +----------------+   import   +-----------+
|  App A    | ----------> |  orders_2026-  | ---------> |  App B    |
| (producer)|   nightly   |  10-13.csv     |   poll/    | (consumer)|
+-----------+             |  + .done flag  |   cron     +-----------+
                          +----------------+
                          shared dir / SFTP / S3
```

The key mechanical details are atomic publication (write to a temp name, then rename, or drop a `.done`/manifest marker), idempotent import (track which files have been processed), and retention or archival.

### Proper Use Cases

- A nightly export of the general ledger from a mainframe to a data warehouse, where the mainframe batch window is the only time data is consistent.
- Bank-to-bank or bank-to-processor settlement files (NACHA/ACH, SWIFT MT940 statements, card network clearing files) that are file-based by regulation or industry convention.
- Loading clickstream or transaction extracts into a data lake as Parquet partitions in S3 or GCS, consumed by Spark, Trino, or Snowflake.
- B2B EDI exchange (X12 850 purchase orders, 856 ship notices) with trading partners over AS2 or SFTP.
- Bulk reference-data distribution, such as a product catalog of 10 million SKUs pushed weekly to regional storefronts.
- Machine-learning pipelines that publish training datasets or model artifacts as versioned files that downstream jobs pick up.

### When Not to Use / Pitfalls

- When consumers need data within seconds. Shrinking the batch interval to minutes produces a flood of tiny files and fragile scheduling; at that point you want Messaging.
- When data must stay consistent across systems in near real time. Between file drops, the systems diverge, and users see stale or contradictory information.
- Partial-file reads: a consumer starts reading before the producer finishes writing. Always use atomic rename or completion markers.
- Silent format drift: a producer adds a column and every downstream parser breaks or, worse, silently misaligns fields. Version the format and validate on ingest.
- No ownership of the directory: files accumulate forever, reprocessing happens by accident, and nobody knows which files were consumed.

### Design Considerations

- **Granularity versus freshness.** Large files are efficient but stale; small files are fresh but create metadata overhead (the "small files problem" in data lakes).
- **Full versus incremental.** Full snapshots are easy to reason about and self-healing; deltas are cheaper but require ordering and a way to recover from a missed delta.
- **Idempotency.** Record processed file names or checksums so that re-delivery does not double-apply.
- **Schema.** Prefer self-describing formats (Avro, Parquet) or a published schema registry over undocumented CSV.
- **Observability.** Alert on missing files ("the 02:00 file has not arrived by 03:00"), not just on parse errors. Absence is the most common failure.
- **Security.** Encrypt at rest and in transit (PGP for partner files is still common), and lock down the drop location.

### Modern Implementations

- **Object storage plus events:** S3, GCS, or Azure Blob as the drop zone, with S3 Event Notifications, EventBridge, or Event Grid emitting an event when a file lands. This combines File Transfer for the payload with Messaging for the trigger.
- **Managed transfer:** AWS Transfer Family (SFTP/AS2), Azure Data Factory, GCP Storage Transfer Service.
- **Apache Camel:** the `file:` and `sftp:` components, with options such as `readLock=changed`, `move=.done`, and `idempotent=true`.
- **Spring Integration:** `Files.inboundAdapter(...)` and `Sftp.inboundAdapter(...)` with a persistent `AcceptOnceFileListFilter`.
- **MuleSoft:** File, FTP, and SFTP connectors with watermarking.
- **Data platforms:** Airflow sensors, dbt sources over external tables, Snowflake Snowpipe auto-ingest, Databricks Auto Loader.

```java
from("sftp://partner@host/outbound?readLock=changed&move=.done&idempotent=true")
    .unmarshal().csv()
    .split(body())
    .to("jms:queue:invoices");
```

### Related Patterns

- [Shared Database](#shared-database): the next step up when consumers need the same data without copying it.
- [Messaging](#messaging): the style to move to when file intervals become too short to manage.
- [Channel Adapter](03-messaging-channels.md#channel-adapter): bridges a file drop into a messaging system.
- [Claim Check](06-message-transformation.md#claim-check): keeps a large file in storage while a small message references it.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): the same discipline that prevents double-importing a file.

---

## Shared Database

> **Intent:** Integrate applications by having them read and write the same database, so all of them see one consistent copy of the data.

### Problem

File Transfer leaves systems out of sync between transfers, and each consumer has to translate the file into its own model. When several applications all need the same customers, orders, or inventory, the lag and duplication cause real business errors: an order accepted against stock that another system already sold. You want every application to see the same data at the same moment, with transactional consistency.

### Forces

- Consistency is easiest when there is literally one copy of the data.
- Relational databases offer mature transactions, constraints, and SQL that every platform can use.
- A single schema has to satisfy every application's needs, which forces difficult compromises.
- Packaged applications often ship their own schemas and cannot be pointed at someone else's.
- A shared database becomes both a performance bottleneck and a coordination bottleneck between teams.

### Solution

All participating applications connect to one database (or one logical schema) and treat it as the system of record. Integration happens implicitly: when App A commits an order row, App B sees it on its next query. Transactions and constraints enforce consistency across application boundaries.

```
   +--------+     +--------+     +--------+
   | App A  |     | App B  |     | App C  |
   +---+----+     +---+----+     +---+----+
       \              |              /
        \   SQL       |   SQL       /  SQL
         v            v            v
        +--------------------------------+
        |   Shared schema (customers,    |
        |   orders, inventory, ...)      |
        +--------------------------------+
```

In practice teams soften the coupling with views or stored procedures per consumer, so that the physical tables can evolve behind a more stable interface.

### Proper Use Cases

- Several modules of one deployable application or a single bounded context (an order-management team's API, batch jobs, and admin UI) that share a Postgres schema they all own.
- A reporting replica or read-only warehouse that BI tools and analysts query directly, where the writing system is the sole owner and readers never write.
- An outbox table: a service writes business rows and an outbox row in the same transaction, and a relay process (Debezium, a poller) reads the outbox to publish events. The database is shared only between the service and its own relay.
- Legacy estates where a packaged ERP's database is the integration point and the vendor publishes supported read views for other systems.
- Small internal tools (a support console, an ops dashboard) built by the same team that owns the database.
- Feature stores or reference-data stores that are explicitly designed as shared, read-mostly infrastructure with a managed schema.

### When Not to Use / Pitfalls

- Across independently deployed teams or microservices. A shared schema means every schema change requires coordinated releases, so you lose independent deployability.
- As a hidden integration channel: when App B polls App A's tables for changes, it is depending on A's internal implementation details without any declared contract.
- Contention: long-running reports locking rows that the transactional application needs, or one team's heavy batch job degrading everyone's latency.
- "God schema" design, where a single customer table carries columns for six different applications, many nullable, with conflicting semantics.
- Using triggers as an event system. Triggers that call out to other systems turn the database into an untestable, unobservable message broker.

### Design Considerations

- **Ownership.** Make one application the writer of each table. Others read through views. Multi-writer tables are where consistency bugs live.
- **Interface layer.** Views, stored procedures, or a database API schema decouple consumers from physical tables, buying room to refactor.
- **Distribution.** Geographically distributed consumers suffer latency against one central database. Replication helps reads but reintroduces lag, which was the problem you were avoiding.
- **Change data capture.** CDC turns a shared database's commit log into an event stream, which is often the cleanest way to migrate from Shared Database toward Messaging without rewriting the writers.
- **Scaling.** Vertical scaling hits limits. Sharding a shared schema across consumers is extremely difficult, because every consumer's queries have to respect the shard key.

### Modern Implementations

- **Relational databases:** PostgreSQL, MySQL, SQL Server, and Oracle, with role-based access to views per consumer.
- **Change data capture:** Debezium (on Kafka Connect), AWS DMS, GCP Datastream, Azure SQL CDC. These are the standard bridges out of a shared database.
- **Transactional outbox:** the Debezium outbox event router, or a polling publisher in Spring Modulith or similar frameworks.
- **Analytical sharing:** Snowflake data sharing, BigQuery authorized views, and Databricks Delta Sharing. These are shared databases for read-only analytics, and they work well because consumers never write.
- **Apache Camel / Spring Integration:** `sql:` and `jdbc:` components, or `Jdbc.inboundAdapter(...)`, to poll tables. Treat these as a migration aid, not a target architecture.

### Related Patterns

- [File Transfer](#file-transfer): the looser alternative that copies data rather than sharing it.
- [Messaging](#messaging): what CDC and the outbox pattern ultimately feed.
- [Canonical Data Model](06-message-transformation.md#canonical-data-model): the shared-schema idea applied to messages instead of tables, with the same governance challenges.
- [Transactional Client](07-messaging-endpoints.md#transactional-client): how to make a database write and a message send commit together.
- [Polling Consumer](07-messaging-endpoints.md#polling-consumer): what table-polling integrations actually are.

---

## Remote Procedure Invocation

> **Intent:** Integrate applications by having one call a procedure exposed by another, so behavior and data stay encapsulated behind an interface.

### Problem

Sharing data through files or a database exposes raw data structures, but what applications often need is behavior: "price this cart", "authorize this payment", "check credit". Duplicating that logic in every consumer is wrong, and letting consumers write into another application's tables bypasses its rules. You want each application to own its data and logic, and to expose operations that others can call.

### Forces

- Encapsulation: the owning application should enforce its invariants, and others should not touch its data directly.
- Developers know how to write and call functions; a remote call that looks like a local one is attractive.
- Remote calls are not local calls. They are slower, they fail partially, and they can time out with unknown outcomes.
- Synchronous calls couple the caller's availability and latency to the callee's.
- Interface changes require coordinating callers and callees.

### Solution

The provider exposes an interface (an IDL, an OpenAPI spec, a protobuf service). A client-side stub marshals arguments, sends a request over the network, waits, and unmarshals the response or error. Historically this was CORBA, DCOM, Java RMI, and SOAP; today it is REST over HTTP, gRPC, GraphQL, and similar mechanisms.

```mermaid
sequenceDiagram
    participant C as Checkout Service
    participant P as Pricing Service
    C->>P: priceCart(cartId, customerId)
    Note over C: thread blocked / awaiting
    P-->>C: { total: 129.40, currency: "USD" }
```

The caller blocks (or awaits a future) until a reply arrives or a timeout fires. The two parties must both be running at the same time.

### Proper Use Cases

- A synchronous query the user is waiting on: a product page calling an inventory service for "in stock?" before rendering.
- Authorization and authentication checks (an OAuth token introspection endpoint, an OPA policy decision) where the answer gates the next step immediately.
- Payment authorization against a card processor's API, where the result decides whether the checkout succeeds in the current request.
- Internal service-to-service reads in a microservice estate over gRPC, such as a recommendations service fetching user preferences.
- Public partner APIs (Stripe, Twilio, shipping-rate APIs) where REST is the expected contract.
- Command-and-validate operations where the caller must know immediately whether a request was rejected, such as validating an address before saving it.

### When Not to Use / Pitfalls

- Long call chains: A calls B calls C calls D synchronously. Availability multiplies (four services at 99.9% yield roughly 99.6%), and latency adds up. This is the "distributed monolith".
- Fire-and-forget notifications sent as RPC. If the caller does not need the answer, making it wait for one only adds coupling.
- Fan-out to many consumers. The caller must know every consumer and call each one, so adding a new consumer means changing the caller.
- Treating remote calls as local: no timeouts, no retries with backoff, no idempotency keys, chatty fine-grained calls in loops.
- Ambiguous failures: a timeout does not mean the operation failed. Retrying a non-idempotent "charge card" call can charge twice.

### Design Considerations

- **Timeouts, retries, circuit breakers.** These are mandatory. Use deadlines that propagate (gRPC deadlines), retries with jittered backoff only for idempotent operations, and circuit breakers to shed load from a failing dependency.
- **Idempotency keys.** For mutating calls, accept a client-supplied key so retries are safe (Stripe's `Idempotency-Key` header is the canonical example).
- **Coarse-grained interfaces.** Design operations around use cases, not object getters, to avoid chatty round trips.
- **Versioning.** Additive changes only; protobuf field numbering and OpenAPI compatibility checks in CI help.
- **Asynchronous RPC.** Futures and reactive clients free the caller's thread but not its temporal coupling; the callee still has to be up.
- **Observability.** Distributed tracing (OpenTelemetry) is essential. Without it, latency in call chains is very hard to diagnose.

### Modern Implementations

- **gRPC** for internal, typed, low-latency calls with streaming and deadlines.
- **REST/HTTP + OpenAPI** for public and cross-organization APIs; **GraphQL** for client-driven aggregation.
- **Service meshes** (Istio, Linkerd, Consul) add retries, timeouts, mTLS, and circuit breaking to RPC without changing code.
- **AWS:** API Gateway plus Lambda, or direct Lambda `Invoke` with `RequestResponse`; **Azure:** API Management, Functions HTTP triggers.
- **Apache Camel:** `rest()` DSL to expose operations, and `http:`/`grpc:` components to call them.
- **Spring:** `RestClient`, `WebClient`, Spring Cloud OpenFeign; **Resilience4j** for resilience.
- **Messaging-based RPC:** RabbitMQ direct reply-to, NATS request/reply. These implement RPC semantics over Messaging, which is the [Request-Reply](04-message-construction.md#request-reply) pattern.

### Related Patterns

- [Messaging](#messaging): the asynchronous alternative that removes temporal coupling.
- [Request-Reply](04-message-construction.md#request-reply): RPC semantics built on top of messaging channels.
- [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway): hides messaging behind a method call, giving RPC ergonomics without RPC coupling.
- [Command Message](04-message-construction.md#command-message): the messaging equivalent of invoking a remote procedure.
- [Service Activator](07-messaging-endpoints.md#service-activator): lets one service implementation answer both RPC and message requests.

---

## Messaging

> **Intent:** Integrate applications by exchanging small, self-contained messages through channels managed by a messaging system, so senders and receivers are decoupled in time and location.

### Problem

File Transfer is decoupled but slow. Shared Database is timely but couples everything to one schema. Remote Procedure Invocation encapsulates behavior but requires both sides to be up at once and couples the caller's reliability to the callee's. You want integration that is frequent and timely like RPC, decoupled like File Transfer, and reliable even when parts of the system are down.

### Forces

- Senders should not have to wait for, or even know about, receivers.
- Data should move as soon as it is produced, in small units.
- The network and participating systems will fail; the integration must survive that without losing data.
- Applications have different data formats and should not have to agree on one internal model.
- Asynchrony is harder to program, test, and debug than a blocking call.

### Solution

Applications send messages (a header plus a body) to named channels hosted by a messaging system. The messaging system stores and forwards each message, retrying delivery until a receiver accepts it. Senders continue as soon as the message is handed off; receivers consume when they are ready. Because the channel sits between them, either side can be down temporarily, scaled independently, or replaced.

```
+---------+   send    +--------------------------+  receive  +----------+
| Sender  | --------> |  Messaging system        | --------> | Receiver |
| (app A) |           |  [channel: orders]       |           | (app B)  |
+---------+           |  store & forward, retry  |           +----------+
                      +--------------------------+
     continues immediately          buffers while B is down
```

On top of this foundation the rest of the book layers routing, transformation, and endpoint patterns, so that integration logic lives in the messaging layer rather than inside each application.

### Proper Use Cases

- An order service publishes `OrderPlaced`; billing, fulfilment, loyalty, and analytics each consume it independently, and a new consumer can be added without touching the order service.
- Smoothing load spikes: a ticketing site enqueues purchase requests during a flash sale, and workers drain the queue at a rate the payment gateway can sustain.
- Background work offloaded from a web request: image thumbnailing, PDF generation, sending emails.
- Integrating systems with different availability windows, such as a cloud storefront that keeps accepting orders while the on-premises ERP is in a maintenance window.
- IoT telemetry from thousands of devices flowing into stream processors for alerting and storage.
- Cross-region or cross-organization event distribution, such as sharing shipment status events with partners through EventBridge or Pub/Sub.
- Long-running business processes (loan origination, claims handling) coordinated through commands and events over hours or days.

### When Not to Use / Pitfalls

- When the user is waiting for the answer and there is nothing useful to do in the meantime. Forcing a synchronous query through queues adds latency and complexity for no gain.
- Bulk data movement of terabytes. Use File Transfer or a data pipeline, and possibly a [Claim Check](06-message-transformation.md#claim-check).
- Ignoring duplicates and ordering. Most brokers deliver at least once; consumers that are not idempotent will double-process.
- "Event soup": publishing every internal state change as an event, creating implicit dependencies on fields no one meant to make public.
- Hidden synchronous coupling through request-reply over queues everywhere, which reproduces RPC's coupling with worse debuggability.
- Unbounded queues masking a dead consumer until the backlog is days old.

### Design Considerations

- **Delivery semantics.** At-least-once with idempotent consumers is the practical default. Exactly-once exists only in narrow scopes (Kafka transactions within Kafka, for example).
- **Ordering.** Global ordering kills parallelism. Order per key (a partition, a session, a message group) is usually what the business actually needs.
- **Contracts.** Treat message schemas as public APIs: use a schema registry, compatibility rules, and versioning.
- **Transactions.** Writing to a database and publishing a message are two resources. Use the outbox pattern or a transactional client rather than hoping both succeed.
- **Backpressure and capacity.** Monitor queue depth and consumer lag; set retention and alert on age of the oldest message.
- **Observability.** Propagate trace context in message headers; keep dead-letter channels and make them visible.

### Modern Implementations

| Platform | Notes |
|---|---|
| Apache Kafka | Partitioned, replicated log; consumer groups; retention-based replay; strong per-partition ordering. |
| RabbitMQ / AMQP | Exchanges and queues, flexible routing, acknowledgements, quorum queues, streams. |
| JMS / ActiveMQ / Artemis | Queues and topics with a standard Java API; transacted sessions. |
| AWS | SQS (queues), SNS (pub-sub), EventBridge (event bus with rules), Kinesis (streams), MSK (managed Kafka). |
| Azure | Service Bus (queues, topics, sessions), Event Grid (event routing), Event Hubs (streams). |
| GCP | Pub/Sub, with ordering keys and dead-letter topics. |
| NATS / JetStream | Lightweight subjects with optional persistence and request/reply. |
| Apache Pulsar | Topics with tiered storage and multiple subscription modes. |
| Integration frameworks | Apache Camel, Spring Integration / Spring Cloud Stream, MuleSoft implement the book's patterns on top of these brokers. |

### Related Patterns

- [Message Channel](02-messaging-systems.md#message-channel): the virtual pipe that Messaging is built on.
- [Message](02-messaging-systems.md#message): the unit of data that flows through channels.
- [Message Endpoint](02-messaging-systems.md#message-endpoint): how applications connect to the messaging system.
- [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery): the store-and-forward property that makes Messaging reliable.
- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): the mechanism behind one-to-many event distribution.
- [Remote Procedure Invocation](#remote-procedure-invocation): the synchronous alternative Messaging is usually compared against.

---

## Comparing the Four Styles

| Dimension | File Transfer | Shared Database | Remote Procedure Invocation | Messaging |
|---|---|---|---|---|
| **Coupling** | Low. Only the file format and drop location are shared. | Very high. Every app is bound to one schema. | Medium to high. Interface coupling plus temporal coupling (both must be up). | Low. Only the channel and message contract are shared; no temporal coupling. |
| **Timeliness** | Poor. Hours or days, set by batch interval. | Immediate. Commits are visible at once. | Immediate. The caller gets the answer in the request. | Near real time. Typically milliseconds to seconds, and the system stays usable when consumers lag. |
| **Data / schema sharing** | Shared file format; each side keeps its own model. | One shared schema for all participants. | Shared interface (IDL/OpenAPI); data stays encapsulated. | Shared message schema; each side keeps its own model, with translators in between. |
| **Reliability** | Good, if files are atomically published and imports are idempotent; failures are often silent (missing files). | As reliable as the database, but it is a single point of failure and contention. | Fragile. Availability multiplies down call chains; timeouts have ambiguous outcomes. | High. Store-and-forward, retries, and dead-letter handling survive partial outages. |
| **Typical modern form** | S3/GCS/ADLS drops, SFTP, Parquet in data lakes, EDI, Snowpipe. | Postgres per bounded context, reporting replicas, Snowflake/BigQuery sharing, CDC sources. | REST/OpenAPI, gRPC, GraphQL, behind service meshes and API gateways. | Kafka, RabbitMQ, SQS/SNS, EventBridge, Service Bus, Pub/Sub, NATS. |

### Why the book argues for Messaging

Hohpe and Woolf present the styles as a progression in which each one fixes the main weakness of the one before it. File Transfer is universal but too slow. Shared Database fixes timeliness but welds every application to one schema. RPC restores encapsulation but couples availability and latency. Messaging is the only style that offers all three properties at once: frequent exchange of small units of data, decoupling in both location and time, and reliability through store-and-forward. It also gives you a place to put integration logic. Routing, transformation, enrichment, and monitoring can live in the channel layer rather than in the applications, which is why nearly every other pattern in the catalog assumes Messaging.

The authors are candid about the cost. Asynchronous programming is harder, testing requires infrastructure, ordering and duplicates are your problem, and you now run a broker. Their argument is that for integration between independently evolving applications, these costs are worth paying, and twenty-plus years of event-driven architecture largely agree.

### When the other styles are still the right call

- **File Transfer for batch analytics and bulk movement.** ETL/ELT into a data lake or warehouse is still fundamentally file-based: Parquet or Iceberg files in object storage, loaded by Spark, dbt, or Snowpipe. Streaming every row through a broker to a warehouse that is queried daily adds cost and failure modes without adding value. File Transfer is also mandatory wherever an industry standard requires it (ACH, EDI, clearing files). A good modern compromise is file payload plus event trigger: the object lands in S3, and an event notifies consumers.
- **Shared Database inside one bounded context.** Within one team's service boundary, sharing a database among the API, workers, and admin tooling is not an anti-pattern; it is simply that service's persistence. The anti-pattern is sharing across team or service boundaries. Read-only shared analytical data (warehouse views, Delta Sharing) also works well because the single-writer rule holds.
- **RPC for synchronous queries and immediate decisions.** When a caller cannot proceed without an answer (render this page, authorize this payment, validate this address), REST or gRPC is simpler and faster than request-reply over queues. Keep call graphs shallow, give every call a timeout, and use messaging for anything the caller does not need to wait for.
- **Mixing styles is normal.** A typical system uses REST/gRPC for queries, Messaging for state-change notifications and commands, a database per service with an outbox and CDC feeding the broker, and file-based ELT into the lakehouse. The architect's job is to pick the style that fits each interaction's coupling and timeliness requirements, rather than standardizing on one style everywhere.

---

[← Back to Overview](00-overview.md)
