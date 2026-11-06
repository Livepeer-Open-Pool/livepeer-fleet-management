# Messaging Systems (the Root Patterns)

Once you have chosen [Messaging](01-integration-styles.md#messaging) as the integration style, six basic concepts describe every messaging solution: data is packaged as messages, carried on channels, processed by composable filters, steered by routers, reshaped by translators, and connected to applications through endpoints. These are the root patterns of the language. Each later chapter of the book takes one of them and expands it into a family of more specific patterns, so understanding these six well makes the remaining 50-odd patterns read as refinements rather than as a list to memorize.

**Patterns in this file:**

- [Message Channel](#message-channel)
- [Message](#message)
- [Pipes and Filters](#pipes-and-filters)
- [Message Router](#message-router)
- [Message Translator](#message-translator)
- [Message Endpoint](#message-endpoint)

**How the root patterns expand into later chapters:**

| Root pattern | Expanded in | What that chapter adds |
|---|---|---|
| Message Channel | [Messaging Channels](03-messaging-channels.md) | Point-to-point vs. publish-subscribe, datatype channels, dead-letter and invalid-message channels, guaranteed delivery, adapters, bridges, the bus. |
| Message | [Message Construction](04-message-construction.md) | Message intent (command, document, event), request-reply, return addresses, correlation, sequences, expiration, format indicators. |
| Pipes and Filters | (the architectural style underlying routing and transformation) | Composition of the router and translator families into pipelines. |
| Message Router | [Message Routing](05-message-routing.md) | Content-based routing, filters, recipient lists, splitters, aggregators, resequencers, routing slips, process managers, brokers. |
| Message Translator | [Message Transformation](06-message-transformation.md) | Envelopes, enrichment, content filtering, claim checks, normalizers, canonical data models. |
| Message Endpoint | [Messaging Endpoints](07-messaging-endpoints.md) | Gateways, mappers, transactional, polling, and event-driven consumers, competing consumers, durable subscribers, idempotent receivers, service activators. |

---

## Message Channel

> **Intent:** Connect applications through a named, logical pipe in the messaging system, so a sender writes to an address rather than to a specific receiver.

### Problem

An application wants to send data to another application using messaging. It cannot just throw bytes onto the network and hope; it needs a way to say where the data goes without knowing which process, host, or instance will receive it. Without some addressable intermediary, the sender is coupled to the receiver's location and availability, which defeats the point of messaging.

### Forces

- Senders and receivers must agree on something, and that something should be as small and stable as possible.
- Receivers come and go, scale out, and move hosts; senders should not notice.
- Channels cost resources in the broker and in operational attention, so you cannot create one per message type per consumer without thought.
- Channel design is effectively an API design decision, and it is hard to change later.

### Solution

The messaging system provides named channels (queues, topics, subjects, streams). A sender writes a message to a channel; a receiver reads from a channel. Neither knows the other. The channel is a logical address managed by the messaging system, which handles storage, delivery, and retries.

```
  Sender ──► [ channel: "orders.placed" ] ──► Receiver(s)
              (logical address, owned by
               the messaging system)
```

Channels are generally set up ahead of time, as part of deployment, rather than invented on the fly. Applications are configured with channel names, and the set of channels together with the message formats on each one forms the contract of the integration.

### Proper Use Cases

- A dedicated `payments.requests` queue that the checkout service writes to and a pool of payment workers reads from.
- A `customer.events` topic carrying customer lifecycle events to CRM, marketing, and support systems.
- Separate channels per message type (`invoice.created`, `invoice.paid`) so that consumers subscribe only to what they handle.
- A `reply.checkout-7f3a` temporary queue used as a reply destination for a specific requester.
- Per-environment and per-tenant channel naming (`prod.eu.orders`, `staging.us.orders`) to keep traffic isolated.

### When Not to Use / Pitfalls

- One giant "everything" channel carrying many unrelated types. Every consumer has to inspect and discard most messages, and you lose per-type monitoring and access control.
- Channel explosion: a channel per customer or per entity ID. Most brokers are not built for millions of queues; use partition keys or message selectors instead.
- Encoding routing logic in ad hoc channel names created at runtime, which nobody can find or monitor.
- Assuming a channel gives ordering or exactly-once semantics without checking what the specific broker actually guarantees.

### Design Considerations

- **Channel semantics** are the first decision: one consumer gets each message ([Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel)) or every subscriber gets a copy ([Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel)).
- **One type per channel** is the usual rule ([Datatype Channel](03-messaging-channels.md#datatype-channel)), relaxed when a [Format Indicator](04-message-construction.md#format-indicator) or event-type header lets consumers dispatch.
- **Naming.** Use a hierarchical, documented convention (`domain.entity.event.version`) that supports wildcard subscriptions where the broker allows them.
- **Persistence and retention.** Decide per channel whether messages survive broker restarts and how long they are kept (queue-until-consumed versus log retention).
- **Ordering and partitioning.** In Kafka, Kinesis, or Event Hubs, the partition count of a channel caps consumer parallelism and fixes the ordering scope.
- **Governance.** Channels are an API surface. Catalog them (AsyncAPI is a good format), assign owners, and apply access control per channel.

### Modern Implementations

- **Kafka:** topics with partitions; **Pulsar:** topics with subscriptions.
- **RabbitMQ:** exchanges plus bound queues; the queue is the point-to-point channel and a fanout or topic exchange gives publish-subscribe.
- **JMS / ActiveMQ / Artemis:** `Queue` and `Topic` destinations.
- **AWS:** SQS queues, SNS topics, EventBridge buses, Kinesis streams. **Azure:** Service Bus queues and topics, Event Hubs. **GCP:** Pub/Sub topics and subscriptions.
- **NATS:** subjects with wildcards (`orders.*.placed`); JetStream streams for persistence.
- **Apache Camel:** endpoint URIs (`kafka:orders`, `jms:queue:orders`, and `direct:`/`seda:` for in-process channels).
- **Spring Integration:** `MessageChannel` implementations (`DirectChannel`, `QueueChannel`, `PublishSubscribeChannel`), bound to brokers via Spring Cloud Stream bindings.

### Related Patterns

- [Message](#message): what travels on a channel.
- [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel) and [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): the two fundamental channel semantics.
- [Datatype Channel](03-messaging-channels.md#datatype-channel): the guideline for what goes on each channel.
- [Message Endpoint](#message-endpoint): how applications attach to a channel.
- [Message Bus](03-messaging-channels.md#message-bus): a coordinated set of channels shared across an enterprise.

---

## Message

> **Intent:** Package the data being exchanged into a discrete, self-describing record with headers and a body, so the messaging system can carry it as one unit.

### Problem

A channel moves something, but applications hold data as in-memory object graphs, database rows, or streams. That data cannot travel through a pipe as-is: pointers are meaningless on another machine, and a continuous byte stream gives the messaging system no unit to store, acknowledge, retry, or route. Applications need a way to cut their data into units the infrastructure understands.

### Forces

- The messaging system needs metadata (ID, destination, timestamps, priority) that is separate from business data.
- Messages should be small enough to move efficiently but complete enough to be useful without extra lookups.
- Senders and receivers may use different languages, so the body must be serialized in a neutral format.
- The same mechanism must carry commands, documents, and events, which have different meanings.

### Solution

A message has two parts. The **header** holds information used by the messaging system and by integration logic: message ID, correlation ID, timestamps, reply-to, content type, expiration, and trace context. The **body** (payload) holds the application data, serialized to bytes. The sender builds a message, the channel carries it whole, and the receiver gets back exactly that unit.

```
+-------------------------------------------+
| HEADER                                    |
|  id: 7c1e...   type: OrderPlaced v2       |
|  correlationId: ...   replyTo: ...        |
|  timestamp: ...   traceparent: ...        |
+-------------------------------------------+
| BODY                                      |
|  { "orderId": "A-1009", "lines": [...],   |
|    "total": 129.40, "currency": "USD" }   |
+-------------------------------------------+
```

Large data is split across several messages or referenced indirectly. The book's catalog of message types ([Command Message](04-message-construction.md#command-message), [Document Message](04-message-construction.md#document-message), [Event Message](04-message-construction.md#event-message)) describes what a message means; this pattern describes what it physically is.

### Proper Use Cases

- An `OrderPlaced` event with the order ID, line items, and totals in the body and the event type, schema version, and trace context in headers.
- A `ChargeCard` command carrying an idempotency key in the header and amount, currency, and payment token in the body.
- A customer document snapshot sent nightly to a CRM, one message per customer.
- A telemetry reading from an IoT device with device ID and timestamp as headers, used for partitioning and windowing.
- A request message carrying a reply-to address and correlation ID so the response can find its way back.

### When Not to Use / Pitfalls

- Stuffing large binaries (videos, multi-megabyte PDFs) into message bodies. Brokers have size limits (1 MiB on SQS, raised from 256 KiB in August 2025, and about 1 MB by default on Kafka, as of October 2026; verify current limits) and throughput suffers. Use a [Claim Check](06-message-transformation.md#claim-check).
- Shipping internal domain objects through language-specific serialization (Java serialization, pickle). This couples consumers to your classes and is a security risk.
- Messages so thin that every consumer has to call back to the source for details. This reintroduces RPC coupling and load.
- Putting business data that consumers depend on into ad hoc headers, where it escapes schema validation.
- No message ID, which makes duplicate detection and tracing impossible.

### Design Considerations

- **Serialization format.** JSON is easy and readable; Avro and Protobuf give compactness and schema evolution with a registry. Choose deliberately and record the choice in a content-type header.
- **Fat versus thin.** "Event-carried state transfer" (full data in the event) decouples consumers; "notification" (ID only) keeps messages small but couples consumers to the source's API.
- **Identity.** Give every message a unique ID at creation, used for deduplication, tracing, and audit.
- **Standard envelopes.** CloudEvents is the de facto cross-platform header vocabulary (`id`, `source`, `type`, `specversion`, `time`).
- **Immutability.** Treat messages as immutable facts once sent; transformations produce new messages.
- **Security.** Headers often leak into logs and monitoring; keep secrets and personal data out of them.

### Modern Implementations

- **Kafka:** record = key + value + headers + timestamp; the key drives partitioning.
- **AMQP / RabbitMQ:** properties (`message_id`, `correlation_id`, `reply_to`, `content_type`, `expiration`) plus custom headers and body.
- **JMS:** `Message` with standard `JMS*` headers, properties, and typed bodies (`TextMessage`, `BytesMessage`).
- **AWS SQS/SNS:** body plus up to 10 message attributes; **EventBridge:** a JSON envelope with `detail-type`, `source`, and `detail`.
- **Azure Service Bus:** `ServiceBusMessage` with `MessageId`, `SessionId`, `CorrelationId`, application properties. **GCP Pub/Sub:** data plus attributes and ordering key.
- **Apache Camel:** `Exchange` with an in `Message` (headers + body). **Spring Integration / Spring Messaging:** `Message<T>` with `MessageHeaders`.
- **CloudEvents** bindings exist for Kafka, AMQP, HTTP, NATS, and MQTT.

### Related Patterns

- [Message Channel](#message-channel): carries messages.
- [Command Message](04-message-construction.md#command-message), [Document Message](04-message-construction.md#document-message), [Event Message](04-message-construction.md#event-message): the three intents a message can express.
- [Correlation Identifier](04-message-construction.md#correlation-identifier) and [Return Address](04-message-construction.md#return-address): header fields that enable request-reply.
- [Envelope Wrapper](06-message-transformation.md#envelope-wrapper): wrapping messages to cross systems with different header conventions.
- [Claim Check](06-message-transformation.md#claim-check): keeps big payloads out of the message.

---

## Pipes and Filters

> **Intent:** Break complex message processing into a chain of independent processing steps (filters) connected by channels (pipes), so steps can be reordered, reused, and scaled separately.

### Problem

Real integration flows do several things to each message: decrypt it, authenticate the sender, validate it, remove duplicates, transform it, enrich it, and route it. Writing all of that as one monolithic component makes it hard to test, impossible to reuse a step elsewhere, and impossible to scale the expensive step without scaling everything.

### Forces

- Individual steps are often reusable across flows (decrypt, validate, deduplicate).
- Different steps have different cost profiles; one may be CPU-heavy and another I/O-bound.
- Requirements change: steps get added, removed, or reordered.
- Each additional hop adds latency, serialization overhead, and another failure point.
- Debugging a distributed pipeline is harder than debugging a single function.

### Solution

Each processing step is a **filter** with a uniform interface: it receives a message on an inbound pipe, does one job, and publishes the result to an outbound pipe. **Pipes** are message channels. Because every filter has the same shape, filters can be composed in any order, and any filter can be replaced or run as several parallel instances.

```
 inbound ──► [Decrypt] ──► [Authenticate] ──► [De-dup] ──► [Transform] ──► outbound
          pipe         pipe              pipe         pipe             pipe
```

Pipes may be real broker channels, giving you persistence and independent scaling between steps, or in-memory channels within one process, giving you composition without network overhead. The pattern is the same either way; only the deployment differs.

### Proper Use Cases

- An inbound B2B order pipeline: decrypt PGP, verify signature, validate against the X12 schema, translate to the canonical order, then route.
- A log and telemetry pipeline: parse, drop noisy fields, mask personal data, enrich with geo-IP, ship to storage (Logstash, Vector, Fluent Bit).
- Media processing: upload event, virus scan, transcode, thumbnail, publish, with transcoding scaled separately on GPU nodes.
- Stream processing in Kafka Streams or Flink: filter, map, join with a reference table, aggregate per window.
- A reusable validation and deduplication front end shared by several integration flows.
- ETL stages (extract, cleanse, conform, load) as separate jobs connected by intermediate topics or tables.

### When Not to Use / Pitfalls

- Over-decomposition: a dozen trivial filters each running as a microservice with its own broker hop. Latency, cost, and operational burden balloon. Keep cheap steps in-process.
- Steps that must share a transaction. Splitting them across pipes means partial failure leaves the flow half-done unless you design compensations.
- Hidden coupling through message shape: every filter assumes the previous filter's output format, so the "independent" steps cannot actually be reordered.
- Losing end-to-end visibility. Without correlation IDs and tracing, nobody can tell where a message stalled.

### Design Considerations

- **Granularity.** Put a durable pipe where you need independent scaling, isolation of failure, or a buffer; use in-memory pipes elsewhere.
- **Parallelism.** Scale a slow filter with [Competing Consumers](07-messaging-endpoints.md#competing-consumers), but note that this can break ordering; [Resequencer](05-message-routing.md#resequencer) or per-key partitioning restores it.
- **Error handling.** Each filter needs a defined failure path (retry, dead-letter) so that one bad message does not block the pipe.
- **Idempotency.** With at-least-once pipes, filters with side effects must tolerate duplicates.
- **Observability.** Propagate trace context through every filter, emit per-stage throughput and latency metrics, and use a [Wire Tap](08-system-management.md#wire-tap) for debugging.
- **Contract between stages.** Define the message format between filters explicitly so that stages remain substitutable.

### Modern Implementations

- **Apache Camel:** a route is a pipeline by default; `.pipeline()` makes it explicit, with `direct:`/`seda:` for in-process pipes and `kafka:`/`jms:` for durable ones.
- **Spring Integration:** `IntegrationFlow` DSL chains (`.filter()`, `.transform()`, `.handle()`); Spring Cloud Stream and Spring Cloud Data Flow for distributed pipelines.
- **Kafka Streams / ksqlDB / Apache Flink / Beam (Dataflow):** topologies of stateless and stateful operators.
- **AWS:** Kinesis + Lambda chains, EventBridge Pipes (source, filter, enrichment, target), Step Functions for orchestrated steps. **Azure:** Logic Apps, Stream Analytics. **GCP:** Dataflow.
- **NATS / Benthos (Redpanda Connect) / Vector:** declarative processing pipelines.
- **MuleSoft:** flows composed of processors.

```java
from("kafka:orders.inbound")
    .process(new DecryptProcessor())
    .to("bean:signatureVerifier")
    .idempotentConsumer(header("messageId"), repo)
    .to("xslt:x12-to-canonical.xsl")
    .to("kafka:orders.canonical");
```

### Related Patterns

- [Message Channel](#message-channel): the pipes.
- [Message Router](#message-router) and [Message Translator](#message-translator): the two most common kinds of filter.
- [Competing Consumers](07-messaging-endpoints.md#competing-consumers): scales an individual filter.
- [Routing Slip](05-message-routing.md#routing-slip): decides the filter sequence per message at runtime.
- [Process Manager](05-message-routing.md#process-manager): coordinates steps when the flow is not a simple linear pipeline.

---

## Message Router

> **Intent:** Insert a component that consumes a message and republishes it to one of several output channels based on a set of conditions, so senders do not need to know the final destination.

### Problem

Pipes and Filters assumes a fixed sequence of steps, but real flows branch. Orders over a certain value need manual approval; orders for one region go to a different warehouse system. If you push that branching logic into the sender, every sender must know every possible destination and the rules for choosing among them. If you push it into each receiver, every receiver must inspect and discard messages that are not meant for it.

### Forces

- Senders should stay ignorant of how many destinations exist and how they are chosen.
- Routing rules change more often than application logic.
- Routing should not alter the message; that is a different concern.
- A central router is a single place to change logic, but it also concentrates knowledge about destinations and can become a bottleneck.

### Solution

A router is a special filter with one input channel and multiple output channels. It consumes each message, evaluates conditions (on header or body content, external state, or configuration), and publishes the message unchanged to the chosen channel or channels. Senders and receivers remain unaware of the router's existence.

```mermaid
flowchart LR
    In[orders.in] --> R{Order Router}
    R -->|total > 10k| A[orders.approval]
    R -->|region = EU| B[orders.eu-warehouse]
    R -->|otherwise| C[orders.us-warehouse]
```

The root pattern covers a family of variants: [Content-Based Router](05-message-routing.md#content-based-router), [Message Filter](05-message-routing.md#message-filter), [Dynamic Router](05-message-routing.md#dynamic-router), [Recipient List](05-message-routing.md#recipient-list), [Splitter](05-message-routing.md#splitter), [Aggregator](05-message-routing.md#aggregator), and composite forms such as [Scatter-Gather](05-message-routing.md#scatter-gather) and [Process Manager](05-message-routing.md#process-manager).

### Proper Use Cases

- Sending insurance claims below a threshold to straight-through processing and others to a human adjuster queue.
- Routing support tickets to regional or language-specific queues based on customer locale.
- Directing orders to different fulfilment providers by product category (digital goods vs. physical vs. drop-ship).
- Sending payment requests to different payment service providers based on card type or currency.
- Sending messages with an unknown version or type to an [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel) rather than to the main consumer.
- Shadow routing during a migration: route a percentage of traffic to the new system based on a feature flag.

### When Not to Use / Pitfalls

- A router whose rules encode the full list of downstream systems becomes a central point of coupling; every new consumer requires a router change. Consider [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel) with consumer-side filtering when consumers should opt in.
- Routers that also transform, enrich, or call services. Keep routing pure, and put other work in separate filters.
- Rules that depend on slow external lookups, which turns the router into a latency bottleneck and a hidden RPC dependency.
- No default route: messages matching no condition vanish silently. Always have an `otherwise` branch, even if it only goes to an invalid-message or dead-letter channel.
- Deep router cascades that make the effective path of a message impossible to reason about.

### Design Considerations

- **Stateless vs. stateful.** Most routers are stateless and scale easily; aggregators and resequencers hold state and need persistence and partitioning.
- **Predictive vs. reactive.** A router can route based on fixed knowledge of the destinations (predictive) or let destinations announce interest ([Dynamic Router](05-message-routing.md#dynamic-router)).
- **Where to route.** Broker-side routing (RabbitMQ topic exchanges, SNS filter policies, EventBridge rules) avoids running a component at all; application-side routing gives full expressiveness.
- **Ordering.** Routing to different channels splits the stream; order is preserved only within each output channel.
- **Testing.** Routing rules should be unit-tested as a decision table.
- **Observability.** Count messages per route and emit the routing decision as a header or [Message History](08-system-management.md#message-history) entry.

### Modern Implementations

- **Apache Camel:** `.choice().when(...).otherwise()`, `.filter()`, `.recipientList()`, `.dynamicRouter()`, `.routingSlip()`.
- **Spring Integration:** `.route(...)`, `.<T,K>route(...)` with channel mappings, `RecipientListRouter`.
- **RabbitMQ:** direct, topic, and headers exchanges perform routing inside the broker.
- **AWS:** SNS subscription filter policies; EventBridge rules with event patterns; Step Functions `Choice` state. **Azure:** Service Bus topic subscription rules (SQL filters); Event Grid subscription filters. **GCP:** Pub/Sub subscription filters.
- **Kafka Streams:** `split().branch(...)` (formerly `branch()`); Kafka Connect single-message transforms with predicates.
- **NATS:** subject hierarchies and wildcards give lightweight routing.
- **MuleSoft:** the `Choice` router and `Scatter-Gather`.

```java
from("jms:queue:orders.in")
    .choice()
        .when(simple("${body.total} > 10000")).to("jms:queue:orders.approval")
        .when(simple("${body.region} == 'EU'")).to("jms:queue:orders.eu")
        .otherwise().to("jms:queue:orders.us");
```

### Related Patterns

- [Pipes and Filters](#pipes-and-filters): a router is a filter with several outbound pipes.
- [Content-Based Router](05-message-routing.md#content-based-router): the most common concrete router.
- [Message Filter](05-message-routing.md#message-filter): a router with one output that drops non-matching messages.
- [Recipient List](05-message-routing.md#recipient-list): routes to several destinations at once.
- [Message Broker](05-message-routing.md#message-broker): centralizes routing for an enterprise.

---

## Message Translator

> **Intent:** Insert a filter that converts a message from one data format to another, so applications using different formats can communicate without changing each other.

### Problem

Messaging decouples systems in time and location, but they still have to understand each other's data. The CRM calls it `customer_id` and stores dates as strings; the ERP calls it `KUNNR` with a different date encoding and splits names into separate fields. Making either application adopt the other's format couples them tightly, and every new partner would demand yet another change.

### Forces

- Each application's internal model is optimized for its own needs and should not be dictated by integration partners.
- Formats differ at several levels: transport, data representation (XML vs. JSON vs. fixed-width), data types and encodings, and structure or semantics.
- Translation logic placed inside applications multiplies with every new partner.
- Translation can be lossy; target formats may lack fields the source has, or require fields it does not.

### Solution

A translator is a filter that takes a message in format A and emits an equivalent message in format B. It sits between sender and receiver on the channel, so neither application changes. Translation can happen at several layers, and real translators often handle more than one:

| Layer | Example |
|---|---|
| Transport | HTTP to AMQP, file to message (often handled by [Channel Adapter](03-messaging-channels.md#channel-adapter)) |
| Data representation | XML to JSON, EBCDIC to UTF-8, CSV to Avro |
| Data types | `"2026-10-13"` string to epoch millis; cents to decimal |
| Data structure | flatten nested address; rename `KUNNR` to `customerId`; map status codes |

```
 CRM ──► [crm.customer.v1] ──► [Translator: CRM→ERP] ──► [erp.debtor] ──► ERP
```

Translators can be chained (decode, then map structure, then encode), which is just [Pipes and Filters](#pipes-and-filters) again.

### Proper Use Cases

- Translating SAP IDoc XML into JSON events for cloud services.
- Converting partner EDI (X12, EDIFACT) into the internal order schema, and back for acknowledgements.
- Mapping a legacy fixed-width mainframe record into a typed Avro record at the integration edge.
- Upcasting old event versions (`OrderPlaced` v1 to v2) so consumers only handle the current version.
- Converting between two SaaS products' models, such as Salesforce Account to NetSuite Customer.
- Translating many partner formats into one [Canonical Data Model](06-message-transformation.md#canonical-data-model) via a [Normalizer](06-message-transformation.md#normalizer).

### When Not to Use / Pitfalls

- Point-to-point translator explosion: with N systems each translating to each other, you get up to N(N-1) mappings. Introduce a canonical model once there are more than a handful of participants.
- Translators that quietly encode business rules (pricing adjustments, eligibility decisions). Those belong in a service, not a mapping.
- Silent data loss when a source field has no target. Make dropped fields explicit and log or reject when they matter.
- Huge, untested mapping files (thousands of lines of XSLT or DataWeave) that nobody dares change. Treat mappings as code with unit tests and fixture messages.
- Translating at every hop; translate once at the edge where possible.

### Design Considerations

- **Where to translate.** At the sender (outbound), at the receiver (inbound), or in a central broker. Edge translation keeps domain teams in control; central translation keeps formats consistent but creates a bottleneck team.
- **Canonical vs. pairwise.** A canonical model trades N(N-1) mappings for 2N, at the cost of governing a shared model.
- **Schema evolution.** Use registries with compatibility rules, and write translators that tolerate unknown fields.
- **Performance.** Translation of large messages can be CPU-heavy; streaming parsers help, and so does moving payloads by [Claim Check](06-message-transformation.md#claim-check).
- **Testing.** Use golden-file tests: fixed input, expected output, run in CI.
- **Observability.** Count translation failures and route them to an [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel) with the original payload preserved.

### Modern Implementations

- **Apache Camel:** `.transform()`, `.convertBodyTo()`, `.marshal()`/`.unmarshal()` with data formats (JSON, Avro, CSV, Bindy), `xslt:`, `jolt:`, and `atlasmap:` components.
- **Spring Integration:** `.transform(...)`, `ObjectToJsonTransformer`, `XsltPayloadTransformer`.
- **MuleSoft:** DataWeave, which is largely a translation language.
- **Kafka:** Kafka Connect single-message transforms and converters; Kafka Streams `mapValues`; Schema Registry for format management.
- **AWS:** EventBridge input transformers, EventBridge Pipes enrichment, Lambda functions, AWS Glue for batch. **Azure:** Logic Apps with Liquid maps and Integration Account (EDI). **GCP:** Dataflow, Application Integration data mapping.
- **Benthos / Redpanda Connect:** Bloblang mappings.

```java
from("kafka:sap.idoc.orders")
    .unmarshal().jacksonXml(IdocOrder.class)
    .bean(IdocToCanonicalMapper.class)
    .marshal().json()
    .to("kafka:orders.canonical");
```

### Related Patterns

- [Pipes and Filters](#pipes-and-filters): translators are filters and are routinely chained.
- [Envelope Wrapper](06-message-transformation.md#envelope-wrapper), [Content Enricher](06-message-transformation.md#content-enricher), [Content Filter](06-message-transformation.md#content-filter): specialized translators that wrap, add, or remove data.
- [Normalizer](06-message-transformation.md#normalizer) and [Canonical Data Model](06-message-transformation.md#canonical-data-model): scale translation across many formats.
- [Messaging Mapper](07-messaging-endpoints.md#messaging-mapper): translation between domain objects and messages at the endpoint.
- [Channel Adapter](03-messaging-channels.md#channel-adapter): handles transport-level translation.

---

## Message Endpoint

> **Intent:** Connect an application to a messaging channel through a dedicated layer of code that sends and receives messages on the application's behalf.

### Problem

The messaging system and the application are separate worlds. The application deals in domain objects, transactions, and method calls; the messaging system deals in channels, messages, headers, acknowledgements, and connections. If messaging API calls are scattered throughout business logic, the application becomes tied to one broker's API, hard to test without a broker, and full of duplicated connection and error-handling code.

### Forces

- Business logic should not need to know which broker, protocol, or client library is in use.
- Someone still has to manage connections, sessions, serialization, acknowledgements, retries, and transactions.
- Sending and receiving have very different concerns: receiving involves threading, concurrency, and flow control.
- Endpoints are where the reliability guarantees of the channel either hold or break (a message acknowledged before processing is a lost message).

### Solution

The endpoint is the client-side code that bridges the application and the messaging system. A sending endpoint converts application data into a message and sends it to a channel. A receiving endpoint takes messages from a channel, converts them to application data, and invokes the application. The endpoint encapsulates the messaging API so the rest of the application does not see it.

```
+------------------------- Application -------------------------+
|  domain logic  <──>  [ Endpoint: mapper + client + ack/tx ]   |
+--------------------------------------│--------▲---------------+
                                       ▼        │
                              [ channel ]   [ channel ]
```

Each endpoint is typically bound to a single channel and either sends or receives, not both. An application that talks to several channels has several endpoints.

### Proper Use Cases

- An `OrderEventsPublisher` class that is the only place in the order service that touches the Kafka producer API.
- A `@KafkaListener` or `@RabbitListener` method in a Spring service that receives `PaymentCompleted` and calls the domain service.
- An AWS Lambda function subscribed to an SQS queue, where the Lambda event source mapping is the receiving endpoint.
- A legacy application with no messaging support wrapped by a sidecar or [Channel Adapter](03-messaging-channels.md#channel-adapter) that acts as its endpoint.
- A worker pool consuming a job queue, with concurrency, prefetch, and retry configured at the endpoint.

### When Not to Use / Pitfalls

- Leaking broker types (`ConsumerRecord`, `javax.jms.Message`) into domain code, which makes the domain untestable without a broker and ties it to one vendor.
- Acknowledging messages before the work is committed. If the process crashes in between, the message is lost.
- Processing then acknowledging without idempotency. If the acknowledgement fails, the message is redelivered and processed twice.
- One endpoint juggling many unrelated channels and message types, becoming a dispatch god-class.
- Neglecting consumer flow control (unbounded prefetch or `max.poll.records`), leading to memory pressure or rebalance storms.

### Design Considerations

- **Consumption model.** [Polling Consumer](07-messaging-endpoints.md#polling-consumer) (the application pulls when ready) vs. [Event-Driven Consumer](07-messaging-endpoints.md#event-driven-consumer) (the framework pushes on arrival).
- **Concurrency.** [Competing Consumers](07-messaging-endpoints.md#competing-consumers) for throughput; [Message Dispatcher](07-messaging-endpoints.md#message-dispatcher) for in-process fan-out to handlers.
- **Transactions.** [Transactional Client](07-messaging-endpoints.md#transactional-client) for consume-process-produce atomicity; outbox for database-plus-publish.
- **Duplicates.** Assume at-least-once and make the endpoint an [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver).
- **Subscriptions.** [Durable Subscriber](07-messaging-endpoints.md#durable-subscriber) for pub-sub consumers that must not miss messages while offline; [Selective Consumer](07-messaging-endpoints.md#selective-consumer) for filtering at the endpoint.
- **Encapsulation.** [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway) hides sending behind a domain interface; [Service Activator](07-messaging-endpoints.md#service-activator) invokes a plain service from a message.
- **Observability.** Instrument endpoints with consumer lag, processing time, failure counts, and trace propagation, since this is where most messaging bugs show up.

### Modern Implementations

- **Kafka:** `KafkaProducer` / `KafkaConsumer` clients; Spring Kafka `@KafkaListener` and `KafkaTemplate`; Kafka Streams applications as combined endpoints.
- **RabbitMQ:** Spring AMQP `@RabbitListener` and `RabbitTemplate`; client channels with manual acks and prefetch.
- **JMS:** `MessageProducer`, `MessageConsumer`, message-driven beans (MDBs), Spring `@JmsListener`.
- **AWS:** SQS SDK `ReceiveMessage`/`DeleteMessage`, Lambda event source mappings for SQS, Kinesis, and DynamoDB Streams. **Azure:** Service Bus `ServiceBusProcessor`, Functions triggers. **GCP:** Pub/Sub streaming pull subscribers, push subscriptions to Cloud Run.
- **Apache Camel:** the `from(...)` consumer endpoint and `.to(...)` producer endpoint of any component URI.
- **Spring Integration / Spring Cloud Stream:** inbound and outbound channel adapters and gateways; functional `Supplier`/`Function`/`Consumer` bindings.
- **NATS:** subscriptions and JetStream pull consumers. **Dapr:** pub/sub building block, where the sidecar acts as the endpoint.

### Related Patterns

- [Message Channel](#message-channel): what every endpoint attaches to.
- [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway) and [Messaging Mapper](07-messaging-endpoints.md#messaging-mapper): keep messaging and serialization out of domain code.
- [Polling Consumer](07-messaging-endpoints.md#polling-consumer) and [Event-Driven Consumer](07-messaging-endpoints.md#event-driven-consumer): the two receiving styles.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): makes at-least-once delivery safe.
- [Channel Adapter](03-messaging-channels.md#channel-adapter): an endpoint for applications that cannot speak messaging natively.

---

[← Back to Overview](00-overview.md)
