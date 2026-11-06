# Messaging Channels

A channel is the one piece of shared infrastructure that sender and receiver both depend on, so deciding what channels exist, what flows through each, and what promises each makes is most of the architecture of a messaging system. The patterns in this category cover the basic delivery semantics (one consumer or many), the discipline of keeping a channel to a single kind of data, what happens to messages that cannot be processed or delivered, how to make delivery survive crashes, and how to connect channels to applications, to other messaging systems, and to the enterprise as a whole. Most production incidents in messaging systems trace back to a channel decision made casually early on: a topic used where a queue belonged, a channel carrying five message types, or no plan for poison messages.

**Patterns in this file:**

- [Point-to-Point Channel](#point-to-point-channel)
- [Publish-Subscribe Channel](#publish-subscribe-channel)
- [Datatype Channel](#datatype-channel)
- [Invalid Message Channel](#invalid-message-channel)
- [Dead Letter Channel](#dead-letter-channel)
- [Guaranteed Delivery](#guaranteed-delivery)
- [Channel Adapter](#channel-adapter)
- [Messaging Bridge](#messaging-bridge)
- [Message Bus](#message-bus)

---

## Point-to-Point Channel

> **Intent:** Make sure each message on a channel is consumed by exactly one receiver, even when several receivers are listening.

### Problem

A sender puts a message on a channel because it wants something done: charge this card, render this PDF, reserve this seat. If several receivers are attached to the channel for throughput or availability, the naive outcome is that each of them sees the message and the work happens several times. The card gets charged twice. The sender needs a way to say "one of you, and only one of you, handle this" without knowing or caring which one does it.

### Forces

- You want horizontal scaling: more consumers should mean more throughput, not more duplicates.
- The sender should stay decoupled from the number and identity of receivers.
- Exactly-one consumption has to hold even when receivers crash mid-processing, which pushes toward acknowledgements and redelivery.
- Redelivery after a crash reintroduces the possibility of duplicates, so "exactly one receiver" in practice means "one receiver at a time, at least once."
- Strict ordering and parallel consumption pull against each other.

### Solution

The channel itself enforces single consumption. When a receiver takes a message, the broker hides it from everyone else (locks it, leases it, or removes it). If the receiver acknowledges, the message is gone; if the receiver dies or the lease expires, the message becomes visible again for another receiver.

```mermaid
flowchart LR
    S[Sender] --> Q[(Queue)]
    Q -->|msg 1| R1[Receiver A]
    Q -->|msg 2| R2[Receiver B]
    Q -->|msg 3| R3[Receiver C]
```

Each message goes to exactly one receiver; the set of receivers collectively drains the queue. This is the substrate that [Competing Consumers](07-messaging-endpoints.md#competing-consumers) builds on.

### Proper Use Cases

- A checkout service enqueues `ChargePayment` commands; a pool of payment workers processes each charge once.
- An image-upload API drops `GenerateThumbnails` jobs onto a queue consumed by an autoscaled worker fleet.
- A nightly batch splits a 2-million-row customer file into chunks, each chunk a message processed by one of twenty workers.
- An insurance quoting front end sends `RateQuote` requests to a pricing engine with three replicas behind one queue, using [Request-Reply](04-message-construction.md#request-reply) to get the answer back.
- A logistics system routes `PrintShippingLabel` commands to a queue per warehouse, where one label printer service consumes them.
- Email sending: a notification service queues `SendEmail` commands so an SMTP outage just builds a backlog instead of failing user requests.

### When Not to Use / Pitfalls

- **Notifying multiple interested parties.** If billing, shipping and analytics all need to know an order was placed, a queue forces you to pick one. Use a [Publish-Subscribe Channel](#publish-subscribe-channel).
- **Assuming exactly-once.** Visibility timeouts and broker failover mean a message can be handed out twice. Receivers must be [Idempotent Receivers](07-messaging-endpoints.md#idempotent-receiver) or run inside a [Transactional Client](07-messaging-endpoints.md#transactional-client).
- **Visibility timeout shorter than processing time.** The classic SQS bug: a slow job outlives its lease, gets redelivered, and now two workers are doing the same work.
- **Expecting global FIFO with many consumers.** Even on a FIFO queue, parallel consumers finish out of order. Partition by key or accept reordering.
- **Using a queue as a database.** Browsing, searching or selectively deleting messages is a smell; the queue should be close to empty most of the time.

### Design Considerations

- **Ordering vs. parallelism:** Use message-group or session keys (SQS FIFO `MessageGroupId`, Azure Service Bus sessions, JMS message groups) to get per-entity ordering while still running many consumers.
- **Acknowledgement mode:** Ack after processing, never before. Auto-ack in RabbitMQ or JMS `AUTO_ACKNOWLEDGE` with async work loses messages on crash.
- **Prefetch:** Large prefetch counts starve other consumers and hold messages hostage in a dead process. Tune it to roughly the number of messages a consumer can finish in a lease period.
- **Backpressure:** Queue depth and age of oldest message are the two metrics that matter. Autoscale on them, and alert on age rather than depth.
- **Retry policy:** Decide max delivery attempts up front and pair it with a [Dead Letter Channel](#dead-letter-channel).

### Modern Implementations

| Platform | Point-to-Point construct |
|---|---|
| RabbitMQ/AMQP | A queue with multiple consumers; round-robin dispatch with `basic.qos` prefetch |
| JMS/ActiveMQ | `javax.jms.Queue` / `jakarta.jms.Queue` |
| AWS | SQS standard or FIFO queues; visibility timeout governs redelivery |
| Azure | Service Bus queues (peek-lock), Storage Queues for simple cases |
| GCP | Pub/Sub with a single subscription shared by many subscriber clients |
| Kafka | A topic consumed by one consumer group; each partition is owned by one member |
| NATS | Queue groups in core NATS; JetStream work-queue retention streams |
| Camel | `jms:queue:orders`, `sqs:orders`, `rabbitmq:...` endpoints |
| Temporal | Task queues: activity and workflow tasks are dispatched to exactly one worker |

```java
// Camel: a point-to-point consumer with 10 concurrent consumers on one queue
from("jms:queue:charge-payment?concurrentConsumers=10")
    .to("bean:paymentService?method=charge");
```

### Related Patterns

- [Message Channel](02-messaging-systems.md#message-channel): the general abstraction this specializes.
- [Publish-Subscribe Channel](#publish-subscribe-channel): the opposite delivery semantic.
- [Competing Consumers](07-messaging-endpoints.md#competing-consumers): the endpoint-side pattern for scaling a queue.
- [Command Message](04-message-construction.md#command-message): the message type that most naturally belongs on a queue.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): makes at-least-once redelivery safe.

---

## Publish-Subscribe Channel

> **Intent:** Deliver a copy of each message to every interested receiver, without the sender knowing who they are.

### Problem

Something happened, and several parts of the enterprise care. When an order is placed, billing wants to invoice, the warehouse wants to pick, analytics wants to count, and a fraud system wants to score. If the order service calls each one, it becomes coupled to all of them, and adding a fifth consumer means changing and redeploying the producer. A point-to-point queue is no better, because only one of the consumers would get each message.

### Forces

- The producer should not change when consumers are added or removed.
- Each subscriber needs its own copy and its own pace; a slow analytics job must not block billing.
- Subscribers that are offline may or may not need to see what they missed.
- Fan-out multiplies load and storage, and a single noisy event type can swamp every subscriber.
- Broadcast makes it hard to know who depends on a given message, which makes schema change risky.

### Solution

The channel keeps a list of subscriptions. When a message arrives, the broker delivers a copy to each subscription. Within a subscription, delivery is typically point-to-point again, so each subscriber can itself scale out with competing consumers.

```mermaid
flowchart LR
    P[Order Service] --> T{{OrderPlaced topic}}
    T --> B[Billing subscription]
    T --> W[Warehouse subscription]
    T --> A[Analytics subscription]
    T --> F[Fraud subscription]
```

Whether a subscriber that was disconnected receives the messages it missed depends on whether its subscription is durable; see [Durable Subscriber](07-messaging-endpoints.md#durable-subscriber).

### Proper Use Cases

- Order service publishes `OrderPlaced`; billing, shipping, loyalty points and the analytics pipeline each subscribe independently.
- A product catalog publishes `PriceChanged`, and search indexing, cache invalidation and the mobile push service all react.
- A user service broadcasts `UserDeactivated` so every downstream system can revoke sessions, stop emails and anonymize data.
- Configuration changes pushed to every running instance of a service (each instance has its own non-durable subscription).
- Market-data distribution: one feed handler publishes quotes, dozens of trading and risk applications subscribe.
- IoT telemetry published once and consumed by a real-time alerting service, a time-series store, and a cold archive.

### When Not to Use / Pitfalls

- **Commands disguised as events.** If exactly one system must act, and the publisher cares that it did, you have a command. Publishing `ChargeCard` to a topic invites double charging when someone adds a second subscriber.
- **Hidden coupling.** "Anyone can subscribe" turns into "nobody knows who subscribes." Without a schema registry or subscription inventory, you cannot safely remove a field.
- **Non-durable subscriptions for business events.** A subscriber restart silently loses events. Only use transient subscriptions for things like cache-busting where loss is acceptable.
- **Fan-out to hundreds of fine-grained topics.** Topic sprawl makes routing opaque. Prefer fewer topics plus attribute-based filtering.
- **Using pub-sub to get a reply.** Collecting responses from an unknown set of subscribers is [Scatter-Gather](05-message-routing.md#scatter-gather), which needs explicit aggregation and timeouts.

### Design Considerations

- **Durability per subscription:** Each durable subscription is effectively its own queue. Storage and retention cost scales with subscribers times backlog.
- **Filtering:** Broker-side filters (SNS filter policies, Service Bus SQL filters, Pub/Sub filters, EventBridge rules) prevent subscribers from receiving and discarding irrelevant traffic. Client-side filtering wastes bandwidth.
- **Ordering:** Typically per-partition or per-key at best. Never assume two subscribers see events in the same relative order unless the platform guarantees it (Kafka does within a partition; SNS standard does not).
- **Replay:** Log-based systems (Kafka, Kinesis, Pub/Sub seek, JetStream) let new subscribers start from the beginning. Classic brokers do not. This is often the deciding factor.
- **Observability:** Track per-subscription lag, not just topic throughput. One lagging subscriber is invisible in aggregate metrics.

### Modern Implementations

| Platform | Pub-Sub construct |
|---|---|
| Kafka | Topic with multiple consumer groups; each group gets every record |
| RabbitMQ | Fanout or topic exchange bound to one queue per subscriber |
| JMS/ActiveMQ | `Topic`, with durable subscriptions; ActiveMQ Artemis/Virtual Topics map topic to per-consumer queues |
| AWS | SNS topics fanning out to SQS queues; EventBridge buses with rules; Kinesis with multiple consumers |
| Azure | Service Bus topics + subscriptions with filters; Event Grid for reactive fan-out; Event Hubs consumer groups |
| GCP | Pub/Sub topic with multiple subscriptions |
| NATS | Core subjects (fire-and-forget fan-out); JetStream streams with multiple consumers |
| Camel | `jms:topic:orders`, `.multicast()` for in-route fan-out |
| Spring Integration | `PublishSubscribeChannel` |

```java
// Camel: subscribe to a topic with a durable subscription
from("jms:topic:order-placed?clientId=billing&durableSubscriptionName=billing")
    .to("direct:createInvoice");
```

### Related Patterns

- [Point-to-Point Channel](#point-to-point-channel): the single-consumer alternative.
- [Event Message](04-message-construction.md#event-message): the message type pub-sub is designed for.
- [Durable Subscriber](07-messaging-endpoints.md#durable-subscriber): keeps subscriptions alive across disconnects.
- [Recipient List](05-message-routing.md#recipient-list): fan-out where the sender (or router) chooses recipients explicitly.
- [Message Filter](05-message-routing.md#message-filter): lets subscribers ignore what they do not need.

---

## Datatype Channel

> **Intent:** Dedicate each channel to a single type of message so receivers always know what they are getting.

### Problem

A receiver pulls a message off a channel and has to interpret the bytes. If the channel carries orders, invoices and shipment notices, the receiver must inspect each message to work out what it is, and every receiver must understand every format just to skip the ones it does not want. The channel stops being a meaningful contract.

### Forces

- Receivers want to know the schema in advance and deserialize without guesswork.
- More channels means more infrastructure to create, secure, monitor and document.
- Some flows genuinely mix related types (lifecycle events for one entity) and need to preserve order across them.
- A single channel with a type discriminator is simpler to operate but pushes complexity into every consumer.
- Schema evolution has to be managed whichever way you go.

### Solution

Create a separate channel for each data type. The channel name becomes part of the contract: anything on `orders.placed.v1` is an `OrderPlaced` in the v1 schema. The sender picks the channel based on what it is sending; receivers subscribe to exactly the types they handle.

```
            +--> [ch: orders.placed]     --> Fulfillment
Producer ---+--> [ch: invoices.issued]   --> Accounts Receivable
            +--> [ch: shipments.notice]  --> Customer Notifications
```

If a sender has a mixed stream, a [Content-Based Router](05-message-routing.md#content-based-router) can sort it into datatype channels once, so downstream consumers do not have to.

### Proper Use Cases

- An ERP integration publishes `PurchaseOrder`, `GoodsReceipt` and `VendorInvoice` documents to three separate queues so each downstream team owns one consumer.
- A Kafka-based platform enforces one Avro/Protobuf schema per topic via a schema registry subject (`TopicNameStrategy`).
- A healthcare integration engine splits incoming HL7 traffic into ADT, ORU and ORM channels before routing.
- A payments platform uses separate topics for `PaymentAuthorized` and `PaymentSettled` because they have different consumers, volumes and retention needs.
- A data lake ingestion pipeline lands each upstream table's change stream on its own topic (the Debezium default: one topic per table).

### When Not to Use / Pitfalls

- **When ordering across types matters.** If `OrderCreated`, `OrderAmended` and `OrderCancelled` must be processed in sequence for the same order, splitting them across channels destroys that ordering. Keep an entity's lifecycle on one channel with a [Format Indicator](04-message-construction.md#format-indicator) or type header.
- **Channel explosion.** A channel per minor variant or per version for every type leads to hundreds of near-empty channels. Version in the schema, not the channel, unless the change is breaking.
- **Confusing datatype with routing.** A channel per customer or per region is not a datatype channel; that is a routing decision and usually belongs in message attributes.
- **Not actually enforcing it.** A "datatype channel" without schema validation is a naming convention, and conventions drift.

### Design Considerations

- **Granularity:** "Datatype" is best read as "one schema family with one set of consumers." Group by contract, not by Java class.
- **Enforcement:** Use broker-side or registry-side validation (Confluent Schema Registry with compatibility modes, Pulsar schemas, EventBridge schema registry, Pub/Sub topic schemas) so invalid data is rejected at publish.
- **Versioning:** Backward-compatible changes stay on the same channel. Breaking changes get a new channel (`.v2`) and a migration window where producers dual-publish.
- **Operations:** Each channel needs ACLs, retention settings, alerts and an owner. Automate channel creation (Terraform, Strimzi `KafkaTopic` CRDs) or the cost of the pattern becomes prohibitive.

### Modern Implementations

- **Kafka:** One topic per event type, schema registry subject per topic. The `RecordNameStrategy` setting is the escape hatch for intentionally mixed topics.
- **GCP Pub/Sub:** Topic schemas (Avro or Protobuf) bound to the topic; publishes that do not match are rejected.
- **AWS:** One SNS topic or SQS queue per type; EventBridge uses a shared bus but routes on `detail-type`, which is the Format Indicator approach rather than this one.
- **Azure Service Bus:** Topic per type, or a shared topic with a `Label`/`Subject` property and filtered subscriptions.
- **Camel:** Routing into typed channels with `.choice().when(header("type").isEqualTo("Order")).to("jms:queue:orders")`.
- **Spring Integration:** `MessageChannel` beans can declare `datatype` to reject payloads of the wrong class.

### Related Patterns

- [Format Indicator](04-message-construction.md#format-indicator): the alternative when many types share one channel.
- [Content-Based Router](05-message-routing.md#content-based-router): sorts a mixed stream into datatype channels.
- [Invalid Message Channel](#invalid-message-channel): where messages that violate a channel's type contract go.
- [Canonical Data Model](06-message-transformation.md#canonical-data-model): defines the types that datatype channels carry.
- [Message Translator](02-messaging-systems.md#message-translator): converts between types when crossing channels.

---

## Invalid Message Channel

> **Intent:** Give receivers a designated place to put messages they received successfully but cannot make sense of.

### Problem

A message arrives on a channel and the receiver cannot interpret it: the XML is malformed, a required field is missing, the version is unknown, or the payload is a `RefundRequest` on a channel meant for orders. Throwing it away hides an upstream bug. Throwing an exception and letting the broker redeliver turns it into a poison message that fails forever and blocks the queue. Logging it means someone has to dig it out of the logs.

### Forces

- The receiver should not crash, stall or retry endlessly on bad input.
- Bad messages are evidence of an upstream defect and need to reach someone who can fix it.
- Silently dropping messages violates whatever reliability guarantees the system advertises.
- The receiver may be wrong rather than the message (an outdated consumer schema), so the message should be recoverable.
- Distinguishing "malformed" from "valid but the business rejected it" is important and frequently confused.

### Solution

Each receiver (or each channel) has an associated invalid message channel. When the receiver determines that a message cannot be processed because of its content or format, it moves the message there, typically with headers explaining why, and acknowledges the original. Ops tooling or a support team monitors the invalid channel.

```mermaid
flowchart LR
    S[Sender] --> C[(orders channel)]
    C --> R[Receiver]
    R -->|valid| P[Process order]
    R -->|cannot parse / schema violation| I[(orders.invalid)]
    I --> M[Monitoring / triage UI]
```

The defining feature is that the receiver makes the decision. The messaging system delivered the message fine; the application judged it unusable.

### Proper Use Cases

- A partner EDI feed occasionally sends 850 purchase orders with invalid segment counts; the translator diverts them to an invalid channel and a B2B support team works the queue.
- A consumer receives JSON that fails JSON Schema validation (missing `customerId`) and forwards it to `orders.invalid` with the validation errors as headers.
- A Kafka consumer hits a deserialization exception on an Avro record written with an unregistered schema; Spring Kafka's `ErrorHandlingDeserializer` routes it aside instead of looping.
- A mainframe adapter emits a fixed-width record with a bad packed-decimal field; the adapter quarantines it rather than halting the batch.
- A message carrying an unknown `schemaVersion` reaches an older consumer during a rolling deploy; it is parked so it can be replayed once the consumer is upgraded.

### When Not to Use / Pitfalls

- **For business rule rejections.** An order for an out-of-stock item is valid; it deserves a business response (an `OrderRejected` event or a reply), not a trip to the invalid channel.
- **For transient failures.** A database timeout is not an invalid message. Retry it; if retries are exhausted, that is [Dead Letter Channel](#dead-letter-channel) territory.
- **Write-only quarantine.** An invalid channel nobody watches is a slower way of deleting data. Alert on any non-zero depth.
- **Stripping context.** Forwarding only the payload without the original channel, exception and timestamp makes triage nearly impossible.
- **One global invalid channel for everything.** Fine for small systems, but at scale it mixes owners and makes it hard to route problems to the right team.

### Design Considerations

- **Enrich before parking:** Add headers such as original channel, consumer name, error class, error message, and the time of failure. Preserve the original bytes untouched.
- **Replay path:** Build a tool (or a [Control Bus](08-system-management.md#control-bus) command) to resubmit fixed messages to the original channel. Without it, people hand-edit messages in broker consoles.
- **Validate early:** Validate at the producer or at the broker boundary when possible so invalid data never fans out to multiple subscribers.
- **Separate from DLQ, or at least tag it:** Many platforms only give you one DLQ. If so, use a reason header so dashboards can distinguish "malformed" from "undeliverable."
- **Security:** Invalid messages may contain PII. Apply the same retention and access controls as the source channel.

### Modern Implementations

- **Spring Kafka:** `ErrorHandlingDeserializer` plus `DeadLetterPublishingRecoverer`, configured to route `DeserializationException` to a `.invalid` or `.DLT` topic without retries.
- **Kafka Connect:** `errors.tolerance=all` with `errors.deadletterqueue.topic.name` and `errors.deadletterqueue.context.headers.enable=true`.
- **Camel:** `onException(ValidationException.class).handled(true).to("jms:queue:orders.invalid")` alongside a `.to("validator:order.xsd")` step.
- **RabbitMQ:** Consumer publishes to a dedicated invalid exchange, or `basic.reject` with `requeue=false` into a dead-letter exchange tagged by reason.
- **AWS/Azure/GCP:** No first-class invalid channel; you either publish explicitly to a separate SQS queue / Service Bus queue / Pub/Sub topic, or explicitly dead-letter with a reason (Azure Service Bus `DeadLetterAsync(reason, description)` is the cleanest of these).
- **MuleSoft:** `on-error-propagate` / `on-error-continue` scopes routing `MULE:TRANSFORMATION` or validation errors to a quarantine queue.

### Related Patterns

- [Dead Letter Channel](#dead-letter-channel): the messaging system's counterpart for messages it cannot deliver.
- [Datatype Channel](#datatype-channel): defines what "valid" means for a given channel.
- [Message Store](08-system-management.md#message-store): long-term storage for quarantined messages and their diagnostics.
- [Control Bus](08-system-management.md#control-bus): drives replay and purge of the invalid channel.
- [Channel Purger](08-system-management.md#channel-purger): clears invalid messages after triage, especially in test environments.

---

## Dead Letter Channel

> **Intent:** Have the messaging system move messages it cannot deliver to a separate channel instead of losing them or retrying forever.

### Problem

Sometimes the messaging system itself cannot get a message to its destination. The receiver keeps failing and the message has been redelivered fifteen times. The message expired before anyone consumed it. The target queue was deleted or is full. Leaving the message in place blocks or slows the channel; dropping it loses data with no trace.

### Forces

- Poison messages that always fail must not consume capacity indefinitely or block ordered processing.
- Transient failures deserve retries; permanent failures deserve to be set aside quickly. Telling them apart is not always possible.
- The dead-letter mechanism should be automatic so it works even when application code is buggy.
- Dead-lettered messages need enough context to diagnose and replay.
- Retrying in place versus retrying later on a separate channel trades ordering against throughput.

### Solution

The broker (or the consumer framework acting as the broker's proxy) tracks delivery attempts and other delivery conditions. When a threshold is crossed (max delivery count, TTL expiry, queue length limit, explicit rejection) it moves the message to a configured dead letter channel, usually annotating it with the reason and the original destination.

```mermaid
flowchart LR
    P[Producer] --> Q[(orders)]
    Q --> C[Consumer]
    C -. nack / timeout .-> Q
    Q -->|delivery count > N, TTL expired, rejected| DLQ[(orders.dlq)]
    DLQ --> O[Ops alert + redrive tool]
```

The distinction from the [Invalid Message Channel](#invalid-message-channel) is who decides: here it is the messaging infrastructure, based on delivery outcome, not the application's judgment of content. In practice many platforms funnel both into one DLQ, which is acceptable if reason headers keep them distinguishable.

### Proper Use Cases

- An SQS queue with a redrive policy of `maxReceiveCount: 5` sends repeatedly failing payment jobs to `payments-dlq`, which pages on-call.
- A RabbitMQ queue with `x-message-ttl` and `x-dead-letter-exchange` moves unconsumed time-sensitive offers to a DLX for audit.
- An Azure Service Bus subscription dead-letters messages whose `MaxDeliveryCount` is exceeded or whose filter evaluation throws.
- A Kafka consumer using Spring's `DefaultErrorHandler` with exponential backoff sends a record to `orders.DLT` after retries are exhausted, so the partition can keep moving.
- An EventBridge rule target (a Lambda) fails repeatedly; the rule's DLQ captures the event instead of it vanishing after the retry window.
- A Step Functions or Temporal workflow that exhausts activity retries publishes the input to a DLQ-like channel for manual handling.

### When Not to Use / Pitfalls

- **Max delivery count of 1 or 2 for operations with transient dependencies.** Every brief database blip then dead-letters real traffic. Retry with backoff first.
- **No monitoring.** A DLQ nobody alerts on is the most common way messages are "lost" in systems that never lose messages.
- **Redriving blindly.** Pushing the DLQ back to the source queue before fixing the cause just cycles the messages back into the DLQ, possibly reordered relative to newer messages.
- **DLQ retention shorter than the source.** SQS DLQs keep the original enqueue timestamp for retention purposes, so a message that spent three days retrying may expire from the DLQ almost immediately. Set DLQ retention to the maximum.
- **Breaking ordering silently.** Dead-lettering message 7 of an ordered stream and continuing with 8 can corrupt state downstream (an update applied before the create). If order matters, either stop the partition or park all subsequent messages for that key.

### Design Considerations

- **Retry topology:** Immediate retries in the consumer, then delayed retries (retry topics such as `orders.retry.1m`, `orders.retry.10m`, or broker-native delayed redelivery), then the DLQ. This keeps the main channel flowing while giving transient problems time to clear.
- **Per-channel DLQs:** One DLQ per source channel keeps ownership clear and makes redrive trivial. A shared DLQ needs an original-destination header to be usable.
- **Context headers:** Original topic/partition/offset or queue, exception class and message, attempt count, first and last failure time.
- **Redrive tooling:** SQS has native DLQ redrive; Service Bus Explorer can resubmit; Kafka needs a small replay job. Build or buy it before the first incident.
- **Idempotency:** Redriven messages are, by definition, duplicates of attempts that may have partially succeeded. Receivers must tolerate that.

### Modern Implementations

| Platform | Mechanism |
|---|---|
| AWS SQS | Redrive policy (`deadLetterTargetArn`, `maxReceiveCount`), DLQ redrive API |
| AWS SNS / EventBridge / Lambda | Subscription DLQs, rule-target DLQs, Lambda on-failure destinations |
| RabbitMQ | `x-dead-letter-exchange`, `x-dead-letter-routing-key`; quorum queues add `x-delivery-limit` |
| JMS/ActiveMQ | `ActiveMQ.DLQ` (or per-destination DLQ via policy), `RedeliveryPolicy` |
| Azure Service Bus | Built-in `$DeadLetterQueue` sub-queue on every queue and subscription |
| GCP Pub/Sub | Subscription dead-letter topic with `maxDeliveryAttempts` |
| Kafka | No broker DLQ; client frameworks (Spring Kafka `DeadLetterPublishingRecoverer`, Kafka Connect `errors.deadletterqueue.*`) |
| NATS JetStream | `MaxDeliver` on a consumer plus advisory events to drive a DLQ |
| Camel | `errorHandler(deadLetterChannel("jms:queue:dead").maximumRedeliveries(5).redeliveryDelay(2000).useExponentialBackOff())` |

### Related Patterns

- [Invalid Message Channel](#invalid-message-channel): application-decided quarantine for unreadable content.
- [Guaranteed Delivery](#guaranteed-delivery): DLQs are how guaranteed delivery avoids "guaranteed infinite retry."
- [Message Expiration](04-message-construction.md#message-expiration): expired messages are a primary DLQ source.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): makes redrive safe.
- [Control Bus](08-system-management.md#control-bus): operational commands to inspect and redrive.

---

## Guaranteed Delivery

> **Intent:** Ensure a message, once sent, is not lost even if the messaging system or a participant crashes.

### Problem

By default, many messaging systems keep messages in memory for speed. If the broker restarts, everything in flight is gone. For a price tick that is fine; for a funds transfer it is unacceptable. The sender needs confidence that once its send call returns, the message will eventually reach its receiver even if machines fail between here and there.

### Forces

- Durability costs latency and throughput: every persisted message means disk writes, often fsync, often replication.
- Store-and-forward needs disk space, and backlogs during outages can be large.
- Durability only helps end to end. A persistent queue does not save a message that the producer never successfully handed over, or that the consumer acknowledged before processing.
- Stronger guarantees (synchronous replication across zones) add more latency and reduce availability under partition.
- Not all messages warrant the cost.

### Solution

Persist each message at every hop until the next hop has confirmed it has persisted the message. The sender's client stores or confirms, the broker writes to durable storage (and replicates), and the message is removed only after the consumer acknowledges successful processing.

```
Sender --send--> [Broker A: disk] --forward--> [Broker B: disk] --deliver--> Receiver
  ^                     |                             |                         |
  +---- publisher ack --+                             +------ consumer ack -----+
         (persisted)                                        (processed)
```

The resulting guarantee is at-least-once. Getting to "effectively once" requires the receiver to be idempotent or transactional.

### Proper Use Cases

- Payment and ledger events where every message represents money moving.
- Order submission from a storefront to fulfillment; losing a message means a customer paid and never got goods.
- Healthcare lab results flowing from a lab system to an EHR, where loss is a patient-safety issue.
- Store-and-forward from retail point-of-sale terminals that must keep selling during WAN outages and sync when connectivity returns.
- Audit and compliance event streams that regulators expect to be complete.
- Outbox-based publishing where a service writes a domain event in the same database transaction as its state change, then relays it to the broker.

### When Not to Use / Pitfalls

- **High-volume, low-value, quickly stale data.** Sensor readings at 100 Hz, cursor positions, live dashboards: the next message supersedes the last, and persisting them only adds latency.
- **Durable queue, non-persistent messages.** In RabbitMQ classic setups, a durable queue holding transient messages still loses them on restart. Both settings are required.
- **Fire-and-forget producers.** Kafka with `acks=0` or `acks=1` on a single-replica topic, or RabbitMQ without publisher confirms, can lose messages before they are ever durable.
- **Ack-before-process consumers.** Auto-ack plus a crash equals data loss, regardless of how durable the broker is.
- **The dual-write problem.** Committing a database transaction and then publishing a message is two operations; a crash between them loses the message. Use a transactional outbox or change data capture.

### Design Considerations

- **Producer side:** Kafka `acks=all`, `enable.idempotence=true`, `min.insync.replicas=2` with replication factor 3. RabbitMQ publisher confirms with persistent delivery mode. JMS `DeliveryMode.PERSISTENT`.
- **Broker side:** Replicated storage (RabbitMQ quorum queues, Kafka ISR, Service Bus Premium, Artemis replication). Single-node durability survives restarts, not disk loss.
- **Consumer side:** Manual ack after processing; for exactly-once effects, store an idempotency key or use Kafka transactions for read-process-write within Kafka.
- **Capacity planning:** Size disk for the longest plausible downstream outage at peak rate. Set alerts on disk usage, not just queue depth.
- **Ordering with retries:** Producer retries can reorder unless idempotent producers or max-in-flight of 1 are used.
- **Observability:** Measure end-to-end latency and reconcile counts (messages produced vs. consumed per period) for critical flows. A reconciliation report catches loss that no single component sees.

### Modern Implementations

- **Kafka:** Replicated, append-only log; `acks=all`, idempotent producer, transactions for exactly-once within Kafka.
- **RabbitMQ:** Quorum queues (Raft-replicated), persistent messages, publisher confirms, manual consumer acks.
- **JMS/ActiveMQ:** Persistent delivery mode with KahaDB/JDBC store (Classic) or journal (Artemis); XA or local transacted sessions.
- **AWS:** SQS and SNS are durable by default (replicated across AZs); Kinesis replicates across three AZs; EventBridge retries for up to 24 hours.
- **Azure Service Bus / GCP Pub/Sub:** Durable by default, with at-least-once delivery and settlement/ack semantics.
- **NATS:** Core NATS is at-most-once; JetStream adds persistence, replication (R3) and acks. Choose deliberately.
- **Temporal:** Durable execution persists workflow history, so activity invocations survive worker crashes; it complements rather than replaces messaging durability.
- **Camel:** Transacted routes (`.transacted()`) with a JMS transaction manager.

### Related Patterns

- [Transactional Client](07-messaging-endpoints.md#transactional-client): ties message send/receive to local work atomically.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): the necessary partner of at-least-once delivery.
- [Durable Subscriber](07-messaging-endpoints.md#durable-subscriber): guaranteed delivery for pub-sub consumers that disconnect.
- [Dead Letter Channel](#dead-letter-channel): bounds retries so guaranteed delivery does not become a poison loop.
- [Message Expiration](04-message-construction.md#message-expiration): limits how long a guaranteed message stays relevant.

---

## Channel Adapter

> **Intent:** Connect an application that knows nothing about messaging to a messaging system, so its data and events can flow over channels.

### Problem

Most valuable systems were not built to send or receive messages: packaged ERPs, mainframe CICS programs, SaaS products with only REST APIs, databases, file drops, legacy apps you cannot modify. You still need their data and events to flow through your messaging infrastructure. Rewriting them is out of the question, and teaching each consumer to talk to each system directly brings back point-to-point spaghetti.

### Forces

- The application may expose only a database, files, a UI, or a proprietary API.
- You often cannot change its code, and sometimes cannot even get a vendor's attention.
- The adapter must translate between the application's notion of events or data and messages, which may require polling.
- Adapters sitting at the database or UI layer bypass the application's business logic, which can be dangerous.
- The adapter becomes critical infrastructure and needs the same reliability as the broker.

### Solution

Write (or configure) a component that sits beside the application, talks to it using whatever interface it offers, and talks to the messaging system on the other side. Inbound adapters turn application state changes into messages; outbound adapters turn messages into application calls.

```mermaid
flowchart LR
    subgraph Legacy
      APP[ERP / DB / Files / SaaS API]
    end
    APP <-->|native API, JDBC, SFTP, REST, CDC| AD[Channel Adapter]
    AD -->|publish| CH[(Message Channel)]
    CH2[(Command Channel)] -->|consume| AD
```

Adapters can attach at different layers: the user interface (screen scraping, RPA), business logic (published API), or data (database tables, CDC log, files). The higher the layer, the more business rules are respected; the lower, the less you need from the application.

### Proper Use Cases

- Debezium reads the PostgreSQL write-ahead log of a monolith and publishes row changes to Kafka, without touching the monolith's code.
- An SFTP adapter picks up nightly settlement files from a bank and publishes one message per file (or per record after a [Splitter](05-message-routing.md#splitter)).
- A Salesforce connector subscribes to Change Data Capture or Platform Events and pushes account updates onto an internal topic.
- An outbound adapter consumes `CreateShipment` messages and calls a carrier's SOAP API.
- A Kafka Connect JDBC sink writes a topic into a reporting database for BI tools.
- A mainframe MQ bridge exposes CICS transactions as request-reply over IBM MQ.

### When Not to Use / Pitfalls

- **Database adapters that write into an application's tables.** You bypass validation, triggers and caches the application relies on. Prefer the application's API for writes; reserve data-layer adapters for reads.
- **Polling too aggressively** against production systems, or polling with "last modified" timestamps that miss same-second updates and clock skew. CDC from the log is almost always better.
- **Business logic in the adapter.** Adapters should translate and transport. Once they contain routing rules and enrichment, they become an untested integration hub.
- **Treating SaaS rate limits as someone else's problem.** Outbound adapters need throttling and backoff, or they will trip API quotas and get your org's integration user locked.
- **When the application can already speak messaging natively.** Adding a separate adapter adds a failure point for no benefit.

### Design Considerations

- **Inbound reliability:** Track checkpoints (CDC offsets, file names processed, high-water marks) durably so restarts do not lose or duplicate events. The outbox pattern is a channel adapter built into your own service.
- **Outbound idempotency:** The target system may not be idempotent. Use natural keys or idempotency headers (Stripe-style `Idempotency-Key`) where possible.
- **Mapping:** Separate transport from translation: the adapter emits the application's native shape, and a [Message Translator](02-messaging-systems.md#message-translator) or [Normalizer](06-message-transformation.md#normalizer) converts it to the canonical model.
- **Metadata:** Stamp messages with source system, extraction time and source position for lineage and replay.
- **Scaling:** Many adapters are inherently single-threaded per source (one CDC slot, one file directory). Plan for failover rather than horizontal scale.

### Modern Implementations

- **Kafka Connect:** The canonical modern adapter framework, with hundreds of source and sink connectors; Debezium for CDC.
- **Apache Camel:** Every component is a channel adapter (`file:`, `sftp:`, `jdbc:`, `sql:`, `salesforce:`, `aws2-s3:`, `http:`). Camel K and Kamelets package them as reusable sources and sinks.
- **Spring Integration:** Inbound/outbound channel adapters for file, FTP, JDBC, JPA, mail, and many others (`Files.inboundAdapter(...)`).
- **MuleSoft:** Anypoint Connectors (SAP, Salesforce, Workday, database) are channel adapters with management bolted on.
- **AWS:** EventBridge Pipes and partner event sources, DMS for CDC into Kinesis, S3 event notifications, AppFlow for SaaS.
- **Azure:** Logic Apps connectors, Event Grid system topics (Blob Storage, Resource Manager), Data Factory.
- **GCP:** Datastream for CDC, Pub/Sub notifications for Cloud Storage, Eventarc.

```java
// Camel inbound adapter: poll a directory, publish each file to a queue
from("sftp://bank@host/settlements?delete=true&delay=60000")
    .convertBodyTo(String.class)
    .to("jms:queue:settlement.files");
```

### Related Patterns

- [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway): the in-application equivalent when you can change the code.
- [Message Endpoint](02-messaging-systems.md#message-endpoint): the general concept of code that connects an application to a channel.
- [Message Translator](02-messaging-systems.md#message-translator): converts adapter output into the canonical form.
- [Polling Consumer](07-messaging-endpoints.md#polling-consumer): the mechanism many inbound adapters use.
- [Messaging Bridge](#messaging-bridge): an adapter whose "application" is another messaging system.

---

## Messaging Bridge

> **Intent:** Connect two separate messaging systems so messages on a channel in one appear on a corresponding channel in the other.

### Problem

Enterprises rarely have one messaging system. A legacy IBM MQ estate runs the mainframe integrations, the platform team runs Kafka, a cloud team uses SQS and SNS, and an acquisition brings Azure Service Bus. Applications on one cannot see messages on another. Forcing every application to connect to every system multiplies client libraries, credentials and failure modes.

### Forces

- Different messaging systems have different semantics (queues vs. logs, ordering, header models, size limits, transaction models).
- Re-platforming everything onto one system is expensive and slow, sometimes impossible.
- The bridge must not become the weak link in delivery guarantees.
- Not every channel needs to be bridged; bridging everything doubles cost and exposure.
- Header and property mapping is lossy across products.

### Solution

Run a component that is a client of both systems. For each channel to be shared, it consumes from one side and produces to the matching channel on the other, translating envelope metadata as needed. Each bridged channel pair is configured explicitly.

```
  System A (IBM MQ)                         System B (Kafka)
  +----------------+     +-----------+     +-------------------+
  | Q.ORDERS.OUT   | --> |  Bridge   | --> | orders.placed     |
  | Q.INVOICES.IN  | <-- | (consume, | <-- | invoices.issued   |
  +----------------+     |  map hdrs,|     +-------------------+
                         |  produce) |
                         +-----------+
```

A bridge is a set of [Channel Adapters](#channel-adapter) back to back, with a shared commit protocol so a message is acknowledged on the source only after it is durable on the target.

### Proper Use Cases

- Bridging IBM MQ queues fed by mainframe COBOL programs into Kafka topics so cloud-native services can consume them.
- Replicating Kafka topics from an on-prem cluster to a cloud cluster during a migration (MirrorMaker 2, Confluent Cluster Linking).
- Forwarding RabbitMQ events from edge sites to a central broker using Shovel or Federation.
- Moving events from SNS/SQS in one AWS account into an Azure Service Bus namespace owned by a partner team.
- Feeding a GCP Pub/Sub analytics pipeline from an on-prem ActiveMQ via a Camel route.
- A multi-region active/passive setup replicating critical queues for disaster recovery.

### When Not to Use / Pitfalls

- **As a permanent substitute for consolidation** when consolidation is cheap. Each bridge is a running service with its own on-call burden.
- **Bridging bidirectionally without loop protection.** A message bridged A to B and then back to A cycles forever. Stamp an origin header and filter on it.
- **Ignoring semantic mismatch.** Bridging a Kafka topic with ten partitions into a single FIFO queue can serialize throughput; bridging a JMS queue with selectors into a Kafka topic loses the selector logic.
- **Weakening guarantees.** A bridge that auto-acks on the source and produces with fire-and-forget on the target turns two reliable systems into one unreliable path.
- **Exceeding size limits.** SQS caps messages at 1 MiB (256 KiB before August 2025; as of October 2026, verify current limits), Service Bus Standard at 256 KB, and Kafka defaults to about 1 MB. Large messages need a [Claim Check](06-message-transformation.md#claim-check).

### Design Considerations

- **Delivery semantics:** Source ack only after target confirm. Expect duplicates on bridge restart; carry the source message ID so downstream receivers can deduplicate.
- **Ordering:** Map source ordering keys to target partition keys or session IDs. Single-threaded bridging per ordered stream may be necessary.
- **Metadata mapping:** Define how correlation IDs, reply-to addresses, timestamps, priority and content type translate. Reply-to addresses rarely make sense across systems and often need rewriting.
- **Selective bridging:** Bridge only channels with known cross-system consumers. Keep a list.
- **Observability:** Measure bridge lag, throughput and error counts per channel pair. A stalled bridge looks like a quiet producer to consumers on the far side.
- **Security boundaries:** The bridge holds credentials to both systems. Treat it as a privileged component.

### Modern Implementations

- **Kafka:** MirrorMaker 2 (topic replication with offset translation), Confluent Cluster Linking and Replicator, Kafka Connect source/sink pairs (e.g., the IBM MQ source connector).
- **RabbitMQ:** Shovel (point-to-point move between brokers) and Federation (exchange/queue federation across brokers).
- **ActiveMQ/Artemis:** Network of brokers, core bridges, and JMS bridge for third-party JMS providers.
- **IBM MQ:** Channels between queue managers; MQ Kafka connectors.
- **AWS:** EventBridge cross-account/cross-region buses, EventBridge Pipes (SQS/Kinesis/DynamoDB Streams to targets), Amazon MQ network of brokers.
- **Azure:** Service Bus auto-forwarding (within a namespace), Event Hubs Kafka endpoint, geo-replication.
- **NATS:** Leaf nodes and superclusters with gateways.
- **Camel:** `from("ibmmq:queue:ORDERS").to("kafka:orders.placed")` is a bridge in one line; production versions add transactions and header mapping.

### Related Patterns

- [Channel Adapter](#channel-adapter): the building block of a bridge.
- [Message Translator](02-messaging-systems.md#message-translator): converts formats when the two sides use different data models.
- [Envelope Wrapper](06-message-transformation.md#envelope-wrapper): preserves foreign headers across the bridge.
- [Message Bus](#message-bus): bridges are how a bus spans multiple messaging products.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): absorbs duplicates introduced by bridge restarts.

---

## Message Bus

> **Intent:** Provide a shared messaging backbone, with common data formats and command conventions, so independently built applications can be plugged in and work together.

### Problem

As integrations multiply, each pair of applications gets its own channels, formats and conventions. Adding a new application means negotiating with every system it must talk to. The enterprise wants something like a hardware bus: a standard backplane where any compliant component can be inserted and immediately participate, without bespoke wiring for each pair.

### Forces

- Point-to-point integration grows quadratically; a bus aims for linear growth.
- Applications differ in data models, protocols and technology stacks.
- A shared backbone needs shared agreements (schemas, channel naming, command sets), which require governance.
- Too much governance stalls teams; too little produces a bus that is just a broker with no common language.
- Centralized infrastructure concentrates risk and can become an organizational bottleneck.

### Solution

Combine three things: a common messaging infrastructure (the channels), a common data model (the shared vocabulary, usually a [Canonical Data Model](06-message-transformation.md#canonical-data-model)), and a common set of command and event conventions. Each application connects through an adapter or gateway that speaks its native interface on one side and the bus conventions on the other.

```mermaid
flowchart TB
    subgraph Bus[Message Bus: shared channels + canonical schemas + conventions]
      direction LR
      T1((customer.*)) --- T2((order.*)) --- T3((inventory.*)) --- T4((billing.*))
    end
    CRM[CRM] <-->|adapter| Bus
    ERP[ERP] <-->|adapter| Bus
    WEB[Web Store] <-->|gateway| Bus
    WMS[Warehouse] <-->|adapter| Bus
    BI[Analytics] <-->|connector| Bus
```

The bus is defined as much by its contracts as by its software. A Kafka cluster without schemas or naming rules is a broker; with them, it is a bus.

### Proper Use Cases

- A retailer standardizes on Kafka plus a schema registry, with domain-owned topics (`customer.*`, `order.*`, `inventory.*`) and a canonical `Order` schema, so new channels (a marketplace integration, a returns app) plug in without touching existing ones.
- A bank runs an enterprise service bus over IBM MQ with a canonical ISO 20022-based payment model, connecting core banking, fraud, AML and statements.
- A hospital network uses an HL7/FHIR integration engine as a bus connecting EHR, lab, radiology, pharmacy and billing.
- An AWS-native company uses a central EventBridge bus per environment with standardized `source` and `detail-type` naming and cross-account rules for each domain team.
- A post-merger enterprise builds a bus to integrate two ERPs, two CRMs and a shared data warehouse during a multi-year consolidation.

### When Not to Use / Pitfalls

- **The smart ESB.** Putting routing, orchestration, transformation and business logic into the bus itself creates a centralized monolith owned by an integration team that becomes everyone's bottleneck. Prefer "smart endpoints, dumb pipes": the bus transports, domains own logic.
- **Canonical model overreach.** A single enterprise-wide `Customer` schema that satisfies every system tends to become huge and constantly changing. Scope canonical models to bounded contexts.
- **Small systems.** Three services owned by one team do not need a bus; they need a broker and some discipline.
- **Mandating the bus for synchronous queries.** A user-facing read that needs a 50 ms answer should call an API, not round-trip a bus.
- **Bus without ownership.** Topics with no owner, schemas nobody approves, and no deprecation process decay into the spaghetti the bus was meant to replace.

### Design Considerations

- **Governance model:** Federated is the modern default: a platform team owns the infrastructure, naming rules and tooling; domain teams own their topics and schemas within those rules.
- **Contracts as code:** Schema registry with compatibility enforcement, AsyncAPI documents, and CI checks that block breaking changes.
- **Discoverability:** A catalog of channels, owners, schemas and consumers (Backstage, Confluent Stream Catalog, EventCatalog).
- **Multi-tenancy:** Quotas, ACLs and per-domain namespaces prevent one team's flood from degrading others.
- **Reliability:** The bus is shared fate. Run it as a tier-0 platform with multi-AZ replication, capacity headroom and tested failover.
- **Observability:** Distributed tracing headers (W3C `traceparent`) propagated through every message, plus per-channel lag dashboards.

### Modern Implementations

- **Kafka + Schema Registry (+ Kafka Connect):** The dominant modern bus for event-driven architectures, often marketed as a "data streaming platform."
- **AWS EventBridge:** A managed bus with schema discovery, rules, archive/replay, and cross-account delivery.
- **Azure:** Service Bus namespaces with topics for commands and business events; Event Grid namespaces for high-fanout notifications.
- **GCP Pub/Sub with topic schemas:** Bus infrastructure; conventions are up to you.
- **Classic ESBs:** MuleSoft Anypoint, IBM App Connect/Integration Bus, TIBCO BusinessWorks, WSO2 Micro Integrator. Powerful, but prone to the smart-ESB trap.
- **Lightweight frameworks:** Apache Camel and Spring Integration build bus endpoints; NServiceBus and MassTransit provide bus conventions for .NET over RabbitMQ, Azure Service Bus or SQS.
- **NATS:** Subject hierarchy (`orders.eu.placed`) with JetStream and accounts offers a lightweight multi-tenant bus.

### Related Patterns

- [Canonical Data Model](06-message-transformation.md#canonical-data-model): the shared vocabulary on the bus.
- [Message Broker](05-message-routing.md#message-broker): hub-and-spoke routing, often deployed as part of a bus.
- [Channel Adapter](#channel-adapter): connects non-messaging applications to the bus.
- [Messaging Bridge](#messaging-bridge): extends the bus across messaging products or regions.
- [Messaging](01-integration-styles.md#messaging): the integration style the bus institutionalizes.
- [Control Bus](08-system-management.md#control-bus): manages the bus's components using the same messaging infrastructure.

---

## Channel Design Checklist

Channels are cheap to create and expensive to change, because every producer and consumer encodes their names and semantics. Work through these questions before creating one.

**1. What is the delivery semantic?**

- One handler must act (a command, a job, a request): use a [Point-to-Point Channel](#point-to-point-channel).
- Many parties may care that something happened (a fact, an event): use a [Publish-Subscribe Channel](#publish-subscribe-channel).
- If you find yourself wanting "a queue, but sometimes two consumers," you actually want a topic with one subscription per consuming application, each of which behaves as a queue internally. SNS-to-SQS fan-out, Service Bus topics with subscriptions, and Pub/Sub subscriptions all model exactly this.

**2. One channel per type, or a shared channel with a type indicator?**

| Choose a [Datatype Channel](#datatype-channel) per type when... | Choose a shared channel with a [Format Indicator](04-message-construction.md#format-indicator) when... |
|---|---|
| Different types have different consumers | Consumers need most or all of the types |
| Types have very different volume, size or retention | Ordering across types for the same entity matters (create, update, delete) |
| You want schema enforcement at the broker | The type set is open-ended or changes frequently |
| Access control differs by type | The platform charges or limits per channel |

A good default: one channel per *aggregate or entity stream* (all `Order` lifecycle events on `orders`, keyed by order ID), with a type header for the event kind. This preserves per-entity ordering and keeps channel count proportional to domain concepts rather than event names.

**3. How will you name it?**

- Use a hierarchical, lowercase scheme with a consistent order, for example `<domain>.<entity-or-stream>.<event-or-purpose>[.v<major>]`: `sales.order.placed`, `billing.invoice.v2`.
- Encode the environment in the cluster or namespace, not the channel name; `prod.orders` and `dev.orders` on the same broker is a cross-environment accident waiting to happen.
- Use suffixes for derived channels: `.dlq`, `.invalid`, `.retry.5m`, `.replies`.
- Do not encode producer or consumer names in event channels (`crm-to-erp-customers`); it couples the channel to today's wiring. Command queues may be named for the service that owns them (`shipping.commands`).
- Make names match wildcard subscriptions where the platform supports them (RabbitMQ topic exchanges, NATS subjects, Solace topics).

**4. How long are messages retained?**

- Queues: short. Messages should be consumed within seconds or minutes. Retention is a safety net for outages, typically days, sized to your longest plausible consumer outage.
- Event logs: decide whether the channel is a *notification stream* (retain 7 days, enough to recover consumers) or a *system of record* (retain indefinitely or use log compaction keyed by entity so the latest state per key survives).
- DLQs and invalid channels: retain longer than the source, at least long enough for a human to triage after a holiday weekend (14 days is a reasonable floor; SQS max is 14).
- Compliance: retention is also a data-protection decision. Events containing PII retained forever may conflict with deletion obligations; consider crypto-shredding or keeping PII out of events.

**5. What reliability does it need?**

- Decide durability explicitly per channel: [Guaranteed Delivery](#guaranteed-delivery) for business data, non-persistent for ephemeral signals.
- Every channel that carries business data gets a [Dead Letter Channel](#dead-letter-channel), a max delivery count, a retry policy, and an alert on DLQ depth.
- Decide ordering requirements and the partition or session key now. Changing partition counts or keys later reshuffles ordering.

**6. Who owns it and how is it observed?**

- Every channel has an owning team, a documented schema, and a listed set of known consumers.
- Dashboards: throughput, consumer lag or age of oldest message, DLQ depth, and error rate per subscription.
- Create channels via infrastructure as code, never by auto-creation on first publish (disable `auto.create.topics.enable` in Kafka).

### Kafka blurs the queue/topic line

Kafka has only one channel primitive, the topic, and derives both semantics from consumer groups:

- **Consumers in the same group** split the topic's partitions between them. Each record is processed by one member of the group: point-to-point semantics, with [Competing Consumers](07-messaging-endpoints.md#competing-consumers) built in.
- **Different groups** each receive every record independently, with their own committed offsets: publish-subscribe semantics, with every subscription durable by default.

```
                 topic: orders (3 partitions)
                 P0        P1        P2
                  |         |         |
   group billing: B1 <-P0   B2 <-P1,P2          (queue-like within the group)
   group shipping: S1 <-P0,P1,P2                 (independent copy of every record)
   group analytics: A1 <-P0  A2 <-P1  A3 <-P2
```

The consequences are significant:

- **The choice moves from producer to consumer.** The producer just writes to a topic; whether a message is "for one" or "for many" depends on how many groups subscribe. That is flexible, but it means a command topic can silently gain a second consuming group. Guard command topics with ACLs that restrict which consumer groups may read them.
- **Parallelism is capped by partitions.** A group cannot have more active consumers than partitions, unlike a classic queue where you can add workers freely. Kafka 4.x share groups (KIP-932, "queues for Kafka") relax this by allowing per-record acknowledgement and many consumers per partition, which makes Kafka behave much more like a true point-to-point queue, at the cost of per-partition ordering.
- **No per-message ack or redelivery by default.** Offsets are committed per partition, so one poison record blocks its partition until it is skipped or dead-lettered in client code. Classic queues isolate failures per message.
- **Replay is native.** Any group can reset its offsets and reprocess history, so a new subscriber can bootstrap from the full log. Classic pub-sub brokers deliver only what arrives after subscription.

Similar convergence shows up elsewhere: GCP Pub/Sub subscriptions, Azure Event Hubs consumer groups, Kinesis consumers, NATS JetStream consumers, and Pulsar's subscription types (exclusive, shared, failover, key-shared) all make "queue or topic" a property of the subscription rather than the channel. When using these platforms, apply the checklist at the subscription level: the channel carries the data; each subscription decides the delivery semantic.

---

[← Back to Overview](00-overview.md)
