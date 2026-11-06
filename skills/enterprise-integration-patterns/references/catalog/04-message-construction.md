# Message Construction

Choosing a channel tells you where a message goes. These patterns tell you what goes in it. Every message carries an intent (do this, here is data, this happened), and the moment you go asynchronous you have to rebuild the conveniences a function call gave you for free: a place to send the answer, a way to match the answer to the question, a way to know when a message is stale, and a way to read a payload whose shape has changed since it was written. The nine patterns below are the vocabulary for those decisions. Most of them end up as header fields, so the file closes with a reference envelope that pulls them together.

**Patterns in this file:**

- [Command Message](#command-message)
- [Document Message](#document-message)
- [Event Message](#event-message)
- [Request-Reply](#request-reply)
- [Return Address](#return-address)
- [Correlation Identifier](#correlation-identifier)
- [Message Sequence](#message-sequence)
- [Message Expiration](#message-expiration)
- [Format Indicator](#format-indicator)
- [Anatomy of a Well-Formed Message](#anatomy-of-a-well-formed-message)

---

## Command Message

> **Intent:** Use a message to ask another application to perform a specific action, so the invocation is decoupled in time and location from the caller.

### Problem

[Remote Procedure Invocation](01-integration-styles.md#remote-procedure-invocation) gives you a clean way to ask another system to do something, but it couples the caller to the callee's availability, latency, and location. If the inventory service is down, the RPC fails and the caller has to own retries, backoff, and partial-failure handling. You want the semantics of "please do X" with the reliability properties of [Messaging](01-integration-styles.md#messaging): the request survives a crash, waits in a queue while the receiver is busy, and is processed exactly once in effect.

The tension is that a method call has a lot of implicit structure (a name, typed arguments, a single target, a return value or exception) that a message does not. You have to encode it explicitly.

### Forces

- The caller wants a specific thing done, not just to share information; there is exactly one intended actor.
- The receiver may be offline, slow, or scaled out; the caller should not have to care.
- Commands are imperative and usually change state, so duplicates are dangerous.
- The caller often needs to know whether the command succeeded, which pulls toward [Request-Reply](#request-reply) and reintroduces coupling.
- Command names and argument shapes form an API contract that must be versioned like any other.

### Solution

Wrap the invocation in a message: the operation name (in a header or as the message type) plus the arguments as the body. Send it on a [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel) so exactly one consumer handles it. On the receiving side a [Service Activator](07-messaging-endpoints.md#service-activator) unpacks the message and calls the real method.

```mermaid
flowchart LR
    A[Order Service] -- "ReserveStock{sku, qty, orderId}" --> Q[(inventory.commands)]
    Q --> B[Inventory Service<br/>Service Activator]
    B -. "optional reply" .-> R[(order.replies)]
```

The command is named in the imperative (`ReserveStock`, `ChargeCard`, `GenerateInvoice`), addressed to a single logical owner, and carries everything the receiver needs to act without calling back.

### Proper Use Cases

- An order service sends `ReserveStock` to the inventory service's command queue; inventory may be redeploying, and the command waits rather than failing the checkout.
- A web tier enqueues `GeneratePdfReport{reportId, params}` to a worker pool behind [Competing Consumers](07-messaging-endpoints.md#competing-consumers) so a slow render never ties up a request thread.
- A saga orchestrator ([Process Manager](05-message-routing.md#process-manager)) issues `ChargePayment`, `ShipOrder`, and `RefundPayment` commands to participant services and waits for replies.
- An admin console sends `RebuildSearchIndex{tenantId}` over a [Control Bus](08-system-management.md#control-bus) to a specific indexer instance.
- A mobile backend enqueues `SendPushNotification{userId, templateId, vars}` to a notification worker that owns provider credentials and rate limits.
- A Temporal workflow schedules an activity `ProvisionTenantDatabase`; the activity task on the task queue is a command message in all but name.

### When Not to Use / Pitfalls

- **Commands broadcast on pub-sub.** If three subscribers all execute `ChargeCard`, you have charged the customer three times. Commands belong on point-to-point channels with a single owner.
- **Disguised events.** `UpdateCustomerRecordInCrm` sent by a service that does not actually care whether the CRM exists is an event dressed as a command. It couples the sender to downstream consumers. Publish `CustomerAddressChanged` instead and let the CRM subscribe.
- **Chatty remote objects.** Translating a fine-grained object API one method per message (`setName`, `setEmail`, `save`) produces ordering and partial-update nightmares. Commands should be coarse-grained and self-contained.
- **Expecting synchronous semantics.** If the caller blocks on a reply with a 2-second timeout every time, you have RPC with extra moving parts. Either embrace asynchrony or use RPC.
- **Non-idempotent handlers.** Brokers redeliver. A command without a stable message ID and an [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver) will eventually execute twice.

### Design Considerations

- **Naming:** use verb-first, domain-meaningful names. The command type is often the [Format Indicator](#format-indicator) too (`com.acme.inventory.ReserveStock.v2`).
- **Idempotency:** give every command a client-generated ID (`commandId` or the message ID) and have the receiver record processed IDs in the same transaction as the state change. For naturally idempotent commands (`SetPrice{sku, 9.99}`) this is cheaper than for incremental ones (`AddToBalance{+10}`).
- **Rejection is normal:** a command can fail for business reasons ("insufficient stock"). Model that as a reply or a follow-up event, not as an exception that sends the message to the [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel). Reserve DLQs for messages the receiver could not process at all.
- **Ownership:** each command type should have one owning service. If two services can handle `CancelOrder`, the contract is ambiguous.
- **Staleness:** commands lose value over time ("send this OTP"). Pair them with [Message Expiration](#message-expiration).
- **Transactional outbox:** when a service changes its own state and then issues a command, write the command to an outbox table in the same DB transaction and relay it, or you will lose or duplicate commands on crash.

### Modern Implementations

| Platform | How command messages appear |
|---|---|
| RabbitMQ/AMQP | Direct exchange or default exchange to a named queue; `type` property carries the command name. |
| JMS/ActiveMQ | Queue destination; `JMSType` or a string property for the operation. `ObjectMessage` works but ties you to Java serialization; avoid it. |
| AWS SQS | Standard or FIFO queue per service; command name in a message attribute. Step Functions task states are command dispatches. |
| Azure Service Bus | Queues; `Subject` (formerly `Label`) commonly holds the command name. |
| Kafka | Workable with a per-service `*.commands` topic and a single consumer group, but Kafka's log semantics fit events better. |
| NATS | Core request subjects (`inventory.reserve`) or JetStream work-queue streams. |
| Temporal | Activities and Workflow Updates are typed commands with built-in retries and idempotency hooks. |
| Camel / Spring Integration | `.to("jms:queue:inventory.commands")`; Spring's `@MessagingGateway` hides the command behind a Java interface. |
| Frameworks | NServiceBus `ICommand`, MassTransit `Send`, Axon `CommandGateway` enforce single-destination routing for commands. |

### Related Patterns

- [Message](02-messaging-systems.md#message): the generic carrier a command specializes.
- [Document Message](#document-message) and [Event Message](#event-message): the other two message intents; choosing between them is a coupling decision.
- [Request-Reply](#request-reply): what you add when the caller needs the outcome.
- [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel): the natural channel for commands.
- [Service Activator](07-messaging-endpoints.md#service-activator): turns the command back into a method call on the receiver.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): makes redelivered commands safe.

---

## Document Message

> **Intent:** Use a message to transfer a unit of data between applications, leaving the receiver to decide what to do with it.

### Problem

Sometimes one system simply needs to hand data to another: a customer record, a price list, a shipping manifest. [File Transfer](01-integration-styles.md#file-transfer) moves data but batches it, delays it, and pushes parsing and change detection onto the receiver. [Shared Database](01-integration-styles.md#shared-database) couples everyone to one schema. A method call (`updateCustomer(...)`) presumes the sender knows what the receiver will do with the data, which it usually does not and should not.

### Forces

- The sender owns the data and wants to share it, but has no opinion on how it is used.
- Data must arrive intact and exactly as sent; partial documents are worse than none.
- Documents can be large, and size limits on brokers are real.
- Multiple receivers may want the same document for different reasons.
- Timing usually matters less than completeness and correctness.

### Solution

Put the data structure itself in the message body as a self-contained document. The message's meaning is "here is the current state of X" rather than "do Y" or "Y happened". The receiver may store it, transform it, index it, or ignore parts of it.

```
 [Product Catalog]                         [Search Indexer]
   PIM system  ---- ProductDocument ---->  [Storefront cache]
                    { sku, title,          [Marketplace feed]
                      attrs, price,
                      media[], rev: 42 }
```

Document messages most often travel on a [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel) (one receiver should own the document) or as the reply in a [Request-Reply](#request-reply) exchange. When published to many subscribers with a change trigger attached, a document message blurs into an [Event Message](#event-message) carrying state, which is exactly what Fowler calls *event-carried state transfer* (covered under Event Message below).

### Proper Use Cases

- A PIM (product information management) system emits a full `ProductDocument` per SKU whenever it changes; search, storefront cache, and marketplace feed builders each consume their own copy.
- A quote service replies to `GetShippingQuote` with a `ShippingQuote` document containing carriers, prices, and validity windows.
- A hospital ADT system ships HL7 FHIR `Patient` resources to a lab system so it has demographics before orders arrive.
- An HR system sends an `EmployeeRecord` document to identity provisioning whenever a record changes, and provisioning decides whether to create, disable, or update accounts.
- A trading desk sends end-of-day `PositionSnapshot` documents to risk, where each snapshot fully replaces the previous one.
- A customer master (MDM) publishes golden `Customer` records keyed by customer ID to a compacted Kafka topic, giving every consumer a replayable, current view.

### When Not to Use / Pitfalls

- **Gigantic payloads.** A 40 MB catalog in a single message breaks broker limits and pins memory. Use a [Claim Check](06-message-transformation.md#claim-check) (store the blob, send a reference) or a [Message Sequence](#message-sequence).
- **Implicit commands.** If the receiver must do one specific thing with the document, and the sender cares that it is done, you have a command. Name it as one.
- **Leaking internal schemas.** Shipping your ORM entity as the document exposes internal structure and freezes it. Publish a deliberately designed contract, ideally aligned to a [Canonical Data Model](06-message-transformation.md#canonical-data-model).
- **Deltas without a base.** Sending only changed fields as a "document" forces receivers to have the prior state and to apply changes in order. Full documents are idempotent and order-tolerant (latest revision wins); deltas are not.
- **Personal data sprawl.** Every document copy is another place PII lives. Publish only what consumers genuinely need.

### Design Considerations

- **Full state vs. delta:** prefer full snapshots with a monotonically increasing `revision` or `version`. Receivers can discard anything older than what they hold, which makes duplicates and reordering harmless.
- **Keying:** give every document a stable business key. On Kafka, make it the record key so log compaction keeps the latest per entity.
- **Schema evolution:** documents live longer than commands and events (they get stored). Version them with a [Format Indicator](#format-indicator) and follow additive-only evolution rules.
- **Reliability:** documents are usually sent with [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery); losing one silently leaves receivers out of sync until the next change.
- **Size budget:** know your broker's limits and pick a cutoff where you switch to Claim Check.
- **Observability:** log the key and revision, not the body, to avoid copying sensitive data into logs.

### Modern Implementations

- **Kafka:** compacted topics keyed by entity ID are the canonical document-distribution mechanism; Kafka Connect source connectors (Debezium CDC) turn table rows into document messages.
- **RabbitMQ / JMS:** `TextMessage` or `BytesMessage` with JSON, XML, Avro, or Protobuf; `content-type` property set.
- **AWS:** SQS for point-to-point delivery; S3 plus SQS/EventBridge notification for large documents (a Claim Check). EventBridge's `detail` field is the document body.
- **Azure Service Bus / GCP Pub/Sub:** body plus `ContentType` / attributes; Pub/Sub topic schemas validate Avro or Protobuf documents at publish time.
- **MuleSoft / Camel:** document payloads flow through DataWeave or `.marshal()` / `.unmarshal()` steps to reach canonical form.
- **Standards:** FHIR resources, EDI X12/EDIFACT documents, UBL invoices, ACORD in insurance. Industry standards are document messages by design.

### Related Patterns

- [Command Message](#command-message): a document with an instruction attached; pick it when the sender cares what happens.
- [Event Message](#event-message): a document published *because* something changed becomes event-carried state transfer.
- [Claim Check](06-message-transformation.md#claim-check): keeps large documents out of the channel.
- [Canonical Data Model](06-message-transformation.md#canonical-data-model): gives documents a shared shape across systems.
- [Message Sequence](#message-sequence): splits a document that is too big for one message.
- [Format Indicator](#format-indicator): lets receivers parse documents written under older or newer schemas.

---

## Event Message

> **Intent:** Use a message to notify interested parties that something happened, reliably and asynchronously, without the sender knowing who they are.

### Problem

The Observer pattern works well inside one process: a subject notifies listeners that its state changed. Across applications, you want the same decoupling, but direct callbacks require the subject to know every observer's address and to keep calling them even when they are down. What you want is to announce a fact once and let any number of interested systems react, now or later, without the publisher accumulating knowledge of them.

### Forces

- The publisher should not depend on, or even know about, its consumers.
- Consumers may join long after the publisher was written.
- Timeliness matters: an event's value is usually in learning of the change soon.
- How much data to include is a real tradeoff: thin events force consumers to call back; fat events couple consumers to the publisher's data model and leak data.
- Events are facts in the past tense; they cannot be refused, only reacted to.

### Solution

Publish a message that names a past-tense occurrence (`OrderPlaced`, `PaymentFailed`, `ShipmentDelivered`) on a [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel). Each subscriber gets its own copy and decides independently what to do.

```mermaid
flowchart LR
    O[Order Service] -- OrderPlaced --> T{{orders.events topic}}
    T --> B[Billing]
    T --> S[Shipping]
    T --> A[Analytics]
    T --> L[Loyalty points]
```

The original book distinguishes a **push model**, where the event carries the changed state, from a **pull model**, where the event only says "X changed" and interested parties query the source for details. Martin Fowler later gave these clearer names, and they are the vocabulary most teams now use:

| Fowler's term | Book's equivalent | Payload | Tradeoff |
|---|---|---|---|
| **Event notification** | Pull model | IDs and the fact (`{orderId, type: OrderPlaced}`) | Small, low coupling to schema, but consumers call back, which adds load and reintroduces runtime coupling and race conditions (the state may have moved on). |
| **Event-carried state transfer** | Push model (event that is also a [Document Message](#document-message)) | The relevant state (`{orderId, lines[], total, customer}`) | Consumers are autonomous and can build local replicas, but the schema is a wider contract and data is duplicated. |

Fowler also lists event sourcing and CQRS as related ideas; those are about how a service stores its own state, not how it constructs messages, but event sourcing often feeds an event-carried state transfer stream.

### Proper Use Cases

- The order service publishes `OrderPlaced`; billing creates an invoice, shipping creates a pick list, analytics updates dashboards, and loyalty awards points, all without the order service knowing any of them exist.
- A user service emits `UserEmailChanged` with the new address (event-carried state transfer) so the notification service updates its local copy without querying users on every send.
- A payments gateway publishes `PaymentFailed{paymentId}` (event notification); the few consumers that care fetch full details from the payments API with proper authorization.
- IoT gateways publish `TemperatureThresholdExceeded` to a topic consumed by alerting, a time-series store, and an ML anomaly model.
- S3 publishes `Object Created` events to EventBridge; one rule invokes a Lambda that generates thumbnails and a separate rule triggers malware scanning.
- A CDC pipeline (Debezium) turns `inventory` table commits into `StockLevelChanged` events for storefront availability badges.

### When Not to Use / Pitfalls

- **Commands in past tense.** `InvoiceShouldBeSent` is a command in disguise. If the publisher needs a specific consumer to act and cares that it does, send a [Command Message](#command-message).
- **Event chains as hidden workflows.** When A's event triggers B, whose event triggers C, and the business outcome depends on the full chain, nobody can see or reason about the process. Use a [Process Manager](05-message-routing.md#process-manager) (orchestration) for flows with SLAs and compensation.
- **Callback storms.** Thin notifications fanned out to 30 consumers that all immediately `GET /orders/{id}` will stampede the source. Either carry the state or accept staggered pulls.
- **Overstuffed events.** Dumping the full aggregate "just in case" makes every field a contract and spreads PII. Include what consumers need to act, plus IDs for the rest.
- **Assuming ordering across topics or partitions.** Events for the same entity must share a partition key, or consumers will see `OrderShipped` before `OrderPlaced`.

### Design Considerations

- **Naming:** past tense, domain language, one fact per event. Avoid generic `EntityUpdated` with a diff; consumers cannot subscribe to meaning.
- **Identity:** every event needs a unique ID for deduplication, the entity key, an occurrence time (distinct from publish time), and ideally a [Correlation Identifier](#correlation-identifier) and causation ID for tracing.
- **Durability:** use [Durable Subscriber](07-messaging-endpoints.md#durable-subscriber) semantics or a log (Kafka, Kinesis, JetStream) so consumers that are down do not miss events. Logs also enable replay for new consumers.
- **Ordering and idempotency:** consumers should be idempotent and version-aware (ignore an event whose entity version is older than what they have).
- **Publishing atomically:** use a transactional outbox or CDC so the state change and the event cannot diverge.
- **Thin vs. fat:** a pragmatic middle ground is "fat enough to act on, thin enough to stay stable": include identifiers, the facts of the change, and denormalized fields consumers routinely need.

### Modern Implementations

- **Kafka / Kinesis / Pub/Sub / Event Hubs:** log-based event streams with retention and replay; partition key per entity for ordering.
- **AWS EventBridge:** content-based routing rules on `source`, `detail-type`, and `detail` fields; schema registry and discovery; archive and replay. SNS for simpler fan-out with filter policies.
- **Azure Event Grid:** push-based event distribution with native CloudEvents 1.0 support; Service Bus topics for heavier pub-sub.
- **RabbitMQ:** topic or fanout exchanges with a queue per subscriber; streams for replay.
- **NATS JetStream:** subjects such as `orders.events.placed` with durable consumers.
- **CloudEvents:** the de facto vendor-neutral envelope for events (`type`, `source`, `id`, `time`).
- **Camel / Spring:** `.multicast()` or a topic endpoint; Spring `ApplicationEventPublisher` in-process, Spring Cloud Stream across processes.
- **Specs:** AsyncAPI documents event channels and payloads the way OpenAPI documents HTTP.

### Related Patterns

- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): the natural transport for events.
- [Document Message](#document-message): an event carrying state is also a document.
- [Command Message](#command-message): the other side of the "who decides what happens" choice.
- [Durable Subscriber](07-messaging-endpoints.md#durable-subscriber): keeps subscribers from missing events while offline.
- [Process Manager](05-message-routing.md#process-manager): makes long event-driven flows explicit.
- [Message Store](08-system-management.md#message-store): retained events become an audit trail and a replay source.

---

## Request-Reply

> **Intent:** Get a response back over messaging by pairing a request message on one channel with a reply message on a separate channel.

### Problem

Channels are one-way. A sender puts a message on a channel and moves on; nothing comes back. Yet many interactions need an answer: a price quote, a credit decision, confirmation that a command succeeded, or the error that explains why it did not. You want two-way conversation without giving up the decoupling and reliability that made you choose messaging in the first place.

### Forces

- The requestor needs a result, but the replier may be slow, busy, or temporarily unavailable.
- Blocking a thread on a reply wastes resources and recreates RPC's failure modes; not blocking means managing state for in-flight requests.
- Many requests may be outstanding at once, and replies may arrive in any order.
- The replier should not need hard-coded knowledge of who is asking.
- Timeouts are inevitable, and a late reply after a timeout must be handled sensibly.

### Solution

Use two channels: the requestor sends on a request channel, and the replier sends the answer on a reply channel. The request carries a [Return Address](#return-address) naming that reply channel and a unique message ID; the reply carries a [Correlation Identifier](#correlation-identifier) set to that request ID.

```mermaid
sequenceDiagram
    participant R as Requestor
    participant Q as request channel
    participant S as Replier
    participant P as reply channel
    R->>Q: Request (msgId=42, replyTo=P)
    Q->>S: deliver
    S->>P: Reply (correlationId=42)
    P->>R: deliver, match 42 to pending request
```

The requestor can consume replies in two ways:

- **Synchronous block:** a thread sends and waits on the reply channel, filtering by correlation ID. Simple but ties up a thread per request.
- **Asynchronous callback:** the requestor keeps a map of pending requests keyed by ID; an [Event-Driven Consumer](07-messaging-endpoints.md#event-driven-consumer) on the reply channel completes the matching future or resumes a workflow.

The book also notes three flavors of reply semantics, which are worth naming explicitly in your contracts: messaging RPC (the reply carries a return value or an error), messaging query (the reply carries query results), and notify/acknowledge (the reply only confirms completion).

### Proper Use Cases

- A checkout service sends `AuthorizeCard` to the payment service and awaits `CardAuthorized` or `CardDeclined` before confirming the order, with a 10-second timeout and a pending state if it expires.
- A loan origination flow requests credit scores from a bureau adapter; the reply may take minutes, so the requestor stores state and resumes on reply.
- A saga orchestrator sends `ReserveInventory` and correlates the `InventoryReserved` reply to the saga instance before issuing `ChargePayment`.
- An API gateway bridges synchronous HTTP to an asynchronous back end: it publishes a request, holds the HTTP connection briefly, and returns `202 Accepted` with a status URL if the reply does not arrive in time.
- A mainframe adapter exposes CICS transactions over MQ: requests on `CICS.REQ`, replies on a per-client reply queue.
- A Step Functions state machine sends a task with a task token to SQS; a worker processes it and calls `SendTaskSuccess` with the token.

### When Not to Use / Pitfalls

- **Request-reply everywhere.** If every message waits for a reply, you have a slower, harder-to-debug RPC. Use it where you genuinely need the answer to proceed; use events otherwise.
- **Unbounded waits.** Every request needs a timeout and a defined behavior when it expires (retry, compensate, surface "pending").
- **Late replies.** After a timeout, the reply may still arrive. Discard it safely, or better, treat it as authoritative and reconcile. Never let it crash the consumer because the pending entry is gone.
- **Shared reply queue with blocking selectors.** Many threads each filtering a shared queue by correlation ID (JMS message selectors) scales poorly. Use one consumer that dispatches to pending futures.
- **Temporary queues on durable flows.** Temporary reply queues vanish when the requestor's connection drops, so replies for in-flight requests are lost. Use durable reply queues for anything that must survive a restart.
- **Chained synchronous requests.** A waits on B, which waits on C: latency and failure compound. Prefer orchestration with persisted state.

### Design Considerations

- **Reply channel strategy:** a temporary queue per requestor (cheap, private, lost on disconnect), a durable queue per requestor instance (survives restarts), or a shared queue with correlation-based dispatch. See [Return Address](#return-address).
- **Error replies:** define a fault reply format; do not let exceptions vanish into a DLQ while the requestor waits for a timeout.
- **Idempotency:** retried requests must not double-execute. Reuse the same request ID on retries so the replier can dedupe and resend the cached reply.
- **Expiration:** set [Message Expiration](#message-expiration) on requests equal to the requestor's timeout; there is no point processing a request nobody is waiting for.
- **Scaling:** the replier side scales with [Competing Consumers](07-messaging-endpoints.md#competing-consumers). The requestor side must make sure a reply lands on the instance that holds the pending state (per-instance reply queues or sticky sessions).
- **Observability:** emit a span per request and reply linked by correlation ID; track reply latency percentiles and timeout rates.

### Modern Implementations

- **JMS:** `JMSReplyTo` plus `JMSCorrelationID`; `TemporaryQueue` and the classic `QueueRequestor` helper. Spring `JmsTemplate.sendAndReceive()`.
- **RabbitMQ:** `reply_to` and `correlation_id` properties; Direct Reply-to via the pseudo-queue `amq.rabbitmq.reply-to` avoids declaring a queue per request.
- **Kafka:** no native support; Spring Kafka's `ReplyingKafkaTemplate` sets `KafkaHeaders.REPLY_TOPIC` and `KafkaHeaders.CORRELATION_ID` and manages pending futures.
- **NATS:** first-class `nc.request(subject, data, timeout)` that creates an `_INBOX.*` subject for the reply automatically.
- **Azure Service Bus:** `ReplyTo` plus `CorrelationId`, or sessions: the requestor sets `ReplyToSessionId` and accepts that session on the reply queue, which routes replies to the right instance.
- **AWS:** SQS has a temporary queue client (virtual queues on a host queue) for request-reply; Step Functions `.waitForTaskToken`; Lambda async invocation with destinations is a one-shot reply.
- **Camel:** `ExchangePattern.InOut`, e.g. `.to(ExchangePattern.InOut, "jms:queue:quotes")` or `.inOut("jms:...")`; JMS component options `replyTo`, `replyToType` (Temporary, Shared, Exclusive), `requestTimeout`.
- **Spring Integration:** gateways with `reply-channel` and `reply-timeout`; `@MessagingGateway` turns it into a method call.
- **MuleSoft:** the Request-Reply scope with JMS or VM connectors.
- **Temporal:** Workflow Updates and Queries give request-reply into a running workflow; the platform handles correlation via workflow ID.
- **HTTP async:** `202 Accepted` plus `Location` polling, or callbacks/webhooks with a callback URL as return address.

### Related Patterns

- [Return Address](#return-address): tells the replier where to send the reply.
- [Correlation Identifier](#correlation-identifier): tells the requestor which request a reply belongs to.
- [Command Message](#command-message), [Document Message](#document-message): the usual request and reply payloads.
- [Messaging Gateway](07-messaging-endpoints.md#messaging-gateway): hides request-reply plumbing behind a method call.
- [Scatter-Gather](05-message-routing.md#scatter-gather): one request, many replies, aggregated.
- [Smart Proxy](08-system-management.md#smart-proxy): intercepts request-reply traffic by rewriting the return address.

---

## Return Address

> **Intent:** Have the request message tell the replier which channel to send its reply to.

### Problem

In [Request-Reply](#request-reply), the replier must send its answer somewhere. If it is hard-wired to a single reply channel, every requestor must share that channel, and the replier ends up coupled to its callers: adding a new requestor means reconfiguring the replier. Worse, if several requestor instances share one reply queue, a reply may be delivered to an instance that has no record of the request.

### Forces

- The replier serves many requestors and should not be reconfigured for each.
- Requestors may want different reply channels: per instance, per tenant, per conversation, or temporary.
- Some replies need to go to a third party, not the original sender (for example, a callback handler or an aggregator).
- Channel addresses should not leak infrastructure details that break when topology changes.
- Security: a replier that sends wherever it is told can be used to inject messages into channels.

### Solution

Put the reply channel's address in the request, typically in a standard header. The replier reads that header and sends the reply there, without any knowledge of who asked.

```
Requestor A ──req(replyTo=A.replies)──┐
                                      ├──> [quotes.requests] ──> Quote Service
Requestor B ──req(replyTo=B.replies)──┘                              │
                                                                     │ reads replyTo
          [A.replies] <── reply(corrId) ─────────────────────────────┤
          [B.replies] <── reply(corrId) ─────────────────────────────┘
```

The return address need not point to the requestor. It can point to an aggregator, a process manager's inbox, or a monitoring proxy, which is what makes the pattern composable.

### Proper Use Cases

- Each instance of a horizontally scaled booking API declares its own reply queue (`booking-api.replies.<podId>`) and stamps it on every request, so replies land on the pod holding the HTTP connection.
- A pricing request fans out to several suppliers in a [Scatter-Gather](05-message-routing.md#scatter-gather); every request names the aggregator's channel as its return address so all quotes converge there.
- A [Process Manager](05-message-routing.md#process-manager) sends commands whose return address is its own inbox, so replies resume the right saga regardless of which worker processed them.
- A partner integration sends a webhook callback URL in its order-submission request; the fulfillment service POSTs status updates to that URL.
- A [Smart Proxy](08-system-management.md#smart-proxy) rewrites the return address to itself to measure latency, then forwards replies to the original address it stored.
- A CLI tool uses a NATS inbox subject as its return address for an interactive admin query, discarded when the CLI exits.

### When Not to Use / Pitfalls

- **Open relays.** A replier that publishes to any address supplied by any caller can be abused to write into arbitrary queues. Validate return addresses against an allowlist or a naming convention, and enforce permissions on the broker.
- **Physical addresses in payloads.** Embedding a broker hostname or a full ARN in the body ties the message to today's topology. Use a logical channel name in a header and resolve it.
- **Temporary destinations that outlive their owner.** If the requestor crashes, replies to its temp queue disappear or pile up in an orphaned queue. Decide which you want.
- **Assuming a reply will come.** Return Address enables a reply; it does not guarantee one. Pair it with timeouts.
- **Fire-and-forget with a return address.** If no one consumes replies, set no reply-to. Otherwise repliers do wasted work and reply queues grow unbounded.

### Design Considerations

- **Granularity:** per-request temporary destinations (maximum isolation, setup cost), per-instance durable queues (good default for services), or a shared queue plus [Correlation Identifier](#correlation-identifier) dispatch (fewest resources, needs routing to the right instance).
- **Third-party replies:** making the return address a component other than the requestor is powerful but obscures the flow. Document it and log the reply-to on both sides.
- **Error routing:** some systems separate a success reply address from a fault address (Spring Integration's `errorChannel` header, WS-Addressing `FaultTo`). Useful when error handling lives elsewhere.
- **Cross-broker replies:** if request and reply cross a [Messaging Bridge](03-messaging-channels.md#messaging-bridge), the return address must be meaningful on the replier's side of the bridge.
- **Lifecycle:** auto-delete or TTL on reply queues (RabbitMQ `x-expires`, Service Bus `AutoDeleteOnIdle`) prevents orphan buildup.

### Modern Implementations

| Platform | Return address field |
|---|---|
| JMS | `JMSReplyTo` header (a `Destination`); `session.createTemporaryQueue()` for private replies. |
| AMQP 0-9-1 / RabbitMQ | `reply_to` basic property; `amq.rabbitmq.reply-to` for Direct Reply-to. |
| AMQP 1.0 | `reply-to` in the message properties section; also `reply-to-group-id`. |
| Azure Service Bus | `ReplyTo` and `ReplyToSessionId`. |
| Kafka | No native field; convention is a `reply-topic` header (`KafkaHeaders.REPLY_TOPIC` in Spring), sometimes plus `REPLY_PARTITION` for instance affinity. |
| NATS | The `reply` subject on every message; `msg.respond()` uses it automatically. |
| AWS | Step Functions task token (the token *is* the return address and correlation in one); SQS virtual queue name in a message attribute. |
| Camel | `JMSReplyTo` header, `replyTo` endpoint option; `CamelJmsReplyTo` style headers in other components. |
| Spring Integration | `MessageHeaders.REPLY_CHANNEL` and `ERROR_CHANNEL`. |
| HTTP / webhooks | A callback URL in the request body or a header; WS-Addressing `ReplyTo` in SOAP. |

### Related Patterns

- [Request-Reply](#request-reply): the conversation Return Address makes routable.
- [Correlation Identifier](#correlation-identifier): the companion field that matches replies to requests.
- [Message Router](02-messaging-systems.md#message-router): Return Address is effectively a router whose rule is "read the header".
- [Routing Slip](05-message-routing.md#routing-slip): generalizes the idea to a list of next destinations carried in the message.
- [Smart Proxy](08-system-management.md#smart-proxy): substitutes its own return address to intercept replies.
- [Scatter-Gather](05-message-routing.md#scatter-gather): uses a shared return address to collect replies.

---

## Correlation Identifier

> **Intent:** Mark each reply with an identifier that ties it to the request it answers.

### Problem

A requestor with many outstanding requests receives replies on a channel, possibly out of order, possibly from several repliers. Without help, it cannot tell which reply answers which request. Matching on payload content ("the reply mentions order 123") is fragile: two requests may concern the same entity, and some replies carry no identifying business data at all.

### Forces

- Many requests can be in flight; replies arrive in any order.
- Business keys are not unique per request (two quote requests for the same order).
- The replier should not have to understand the requestor's internal state to make matching work.
- Matching must be cheap (a map lookup, not a scan).
- The same idea extends beyond single replies: multi-step workflows and tracing need to tie many messages together.

### Solution

The requestor gives each request a unique ID (often its message ID). The replier copies that value into a dedicated correlation field on the reply. The requestor looks up its pending-request table by correlation ID.

```mermaid
sequenceDiagram
    participant R as Requestor
    participant S as Replier
    R->>S: Request msgId=A1
    R->>S: Request msgId=B7
    S-->>R: Reply correlationId=B7
    S-->>R: Reply correlationId=A1
    Note over R: pending[B7].complete(), pending[A1].complete()
```

The book describes chaining: each message has its own ID and also carries the ID of the message it responds to, so a long conversation forms a linked chain. Modern practice splits this into two fields:

- **Correlation ID:** shared by every message in a conversation or business transaction, usually the ID of the first message or a workflow/saga ID.
- **Causation ID:** the ID of the specific message that directly caused this one.

Together with each message's own ID, these let you rebuild the full causal tree of a flow.

### Proper Use Cases

- A booking API correlates `AuthorizeCard` replies to waiting HTTP requests via a `ConcurrentHashMap<correlationId, CompletableFuture>`.
- An [Aggregator](05-message-routing.md#aggregator) groups supplier quotes by the correlation ID of the original quote request and completes when all have arrived or a timeout fires.
- A saga orchestrator uses the saga instance ID as correlation ID on every command and reply, loading saga state from the DB on each reply.
- A support engineer searches logs and traces for `correlationId=ord-8812` and sees the order request, payment, inventory, shipment, and email events in one view.
- An event-sourced system stores `correlationId` and `causationId` metadata on every event, so it can show that `RefundIssued` was caused by `ReturnReceived` within the same customer case.
- A [Splitter](05-message-routing.md#splitter) stamps every fragment with the parent message ID so the downstream aggregator can reassemble them.

### When Not to Use / Pitfalls

- **Using business keys as correlation IDs.** `orderId` collides when the same order triggers multiple requests. Use a business key to group, but a unique request ID to match.
- **Repliers inventing new IDs.** If the replier fails to copy the request ID, or generates its own, matching breaks silently. Make propagation a library concern, not a per-handler chore.
- **Confusing trace ID with correlation ID.** A distributed trace ID (W3C `traceparent`) is about observability and is often sampled or reset at boundaries; a correlation ID is part of the business protocol. They can share a value, but do not let correlation depend on tracing infrastructure.
- **Leaking pending state.** A pending-request map with no timeout eviction is a memory leak. Every entry needs an expiry.
- **Predictable IDs as security tokens.** If a correlation ID also authorizes something (a callback token), it must be unguessable.

### Design Considerations

- **ID generation:** UUIDv4 or UUIDv7 (time-ordered, index-friendly), ULID, or KSUID. Avoid broker-assigned IDs if you need the ID before sending (for an outbox row).
- **Scope:** decide and document whether a correlation ID is per request-reply pair or per business transaction. Many teams use a request-scoped `correlationId` for reply matching and a transaction-scoped `conversationId` or saga ID; just be consistent.
- **Propagation:** carry correlation, causation, and trace context automatically through middleware: inbound interceptor reads, outbound interceptor writes.
- **Persistence:** for long-lived conversations, store pending correlation state durably (DB or workflow engine), not in memory.
- **Indexing:** put correlation IDs into logs, metrics exemplars, and the [Message Store](08-system-management.md#message-store) as indexed fields.
- **Late or duplicate replies:** a reply with an unknown or already-completed correlation ID should be logged and dropped, or routed to a reconciliation queue, never thrown.

### Modern Implementations

- **JMS:** `JMSCorrelationID`; the conventional replier copies the request's `JMSMessageID` into it.
- **AMQP / RabbitMQ:** `correlation_id` basic property; `message_id` for the request's own ID.
- **Azure Service Bus:** `CorrelationId` property, also usable in subscription correlation filters for efficient routing.
- **Kafka:** headers (`KafkaHeaders.CORRELATION_ID` in Spring Kafka); the record key is for partitioning, not correlation.
- **GCP Pub/Sub / SNS / SQS:** message attributes by convention; EventBridge has no correlation field, so place it in `detail` metadata.
- **CloudEvents:** no core attribute; use extension attributes (lowercase alphanumeric names such as `correlationid`, `causationid`) and the distributed tracing extension (`traceparent`) for tracing.
- **Camel:** the `CamelCorrelationId` exchange property links split and multicast exchanges; `.aggregate(header("orderRef"), strategy)` correlates by an expression.
- **Spring Integration:** `IntegrationMessageHeaderAccessor.CORRELATION_ID`, which splitters set automatically and aggregators use by default.
- **Temporal / Step Functions:** workflow ID or execution ARN acts as correlation; signals and task tokens route to the right execution.
- **NServiceBus / MassTransit:** automatic `ConversationId`, `CorrelationId`, and related-to headers.
- **OpenTelemetry:** messaging semantic conventions propagate trace context through headers; span links connect producer and consumer spans for batch processing.

### Related Patterns

- [Request-Reply](#request-reply): the interaction this field makes workable.
- [Return Address](#return-address): routes the reply; correlation identifies it.
- [Aggregator](05-message-routing.md#aggregator): groups related messages by a correlation key.
- [Message Sequence](#message-sequence): reuses correlation to bind fragments together.
- [Message History](08-system-management.md#message-history): records where a message has been; correlation records what it belongs to.
- [Process Manager](05-message-routing.md#process-manager): uses correlation to find the right process instance for each incoming message.

---

## Message Sequence

> **Intent:** Send a large or logically multi-part payload as a set of messages, each marked so the receiver can tell which set it belongs to, where it falls, and when the set is complete.

### Problem

Some data does not fit in one message. Brokers impose size limits (often around 1 MB by default, and managed services enforce hard caps), large messages hurt throughput and memory, and some payloads are naturally multi-part: a query result returned in pages, a file streamed in chunks, a batch of related records. Once the data is split, the receiver has to know that the parts belong together, what order they go in, and whether it has all of them. Messages on most channels can be interleaved with other traffic, reordered across partitions or consumers, or delayed independently.

### Forces

- Message size limits are fixed by the broker; payload sizes are not.
- Parts may arrive out of order, interleaved with parts of other sequences, or duplicated.
- The receiver needs to know when it is done, without waiting forever for a part that was lost.
- Competing consumers can scatter parts of one sequence across different instances.
- Reassembly needs buffering state, and that state must survive restarts for large sequences.

### Solution

Stamp each message in the set with three fields:

- **Sequence identifier:** shared by every part, unique per set (often the original message ID).
- **Position:** this part's index (1-based or 0-based, pick one and document it).
- **Size or end marker:** either the total count on every part, or a flag on the last one.

```
original (12 MB export)
        │  Splitter
        ▼
┌─────────────────────┐ ┌─────────────────────┐ ┌──────────────────────┐
│ seqId=X pos=1 of 3  │ │ seqId=X pos=2 of 3  │ │ seqId=X pos=3 of 3   │
│ bytes 0..4MB        │ │ bytes 4..8MB        │ │ bytes 8..12MB, last  │
└─────────────────────┘ └─────────────────────┘ └──────────────────────┘
        │  (any order, possibly interleaved)        │
        ▼                                           ▼
             Aggregator / Resequencer keyed by seqId
                      ──> reassembled export
```

A total count on every part is more robust than an end marker alone: if the last part arrives first, the receiver already knows how many to wait for. If the sender cannot know the size upfront (streaming), use an end marker that carries the final count.

### Proper Use Cases

- A reporting service splits a 50,000-row export into pages of 1,000 rows, each tagged `exportId`, `page`, `totalPages`; a downstream loader writes pages as they arrive and marks the export complete when all are in.
- A document ingestion pipeline chunks a 200 MB PDF into 1 MB messages for an edge gateway that cannot reach object storage.
- A database query answering a [Request-Reply](#request-reply) returns results as a sequence of reply messages, so the requestor can start rendering early.
- A [Splitter](05-message-routing.md#splitter) breaks an order into line items for per-item processing; each item carries the order ID, index, and count so an [Aggregator](05-message-routing.md#aggregator) can rebuild the confirmed order.
- A firmware update service streams an image to IoT devices over MQTT in numbered chunks; devices request retransmission of missing positions.
- A nightly batch of 5,000 ledger postings is sent as a sequence so the receiver can commit the batch atomically once every posting has arrived.

### When Not to Use / Pitfalls

- **Chunking blobs through the broker by default.** For large binary data, a [Claim Check](06-message-transformation.md#claim-check) (put the object in S3 or Blob Storage, send a URL) is almost always simpler and cheaper than a 200-part sequence.
- **Assuming arrival order.** Unless every part goes to the same partition or session and one consumer, they will be reordered. Partition by sequence ID.
- **Waiting forever.** A lost part leaves an incomplete sequence holding memory. Every reassembly needs a timeout and a policy: fail the set, request a resend, or emit what you have.
- **Competing consumers without affinity.** If parts of one sequence go to different instances, no instance can reassemble it. Use sessions, ordering keys, or shared reassembly storage.
- **Treating sequences as transactions.** A sequence is not atomic on the broker. If partial delivery is unacceptable, stage parts and commit only on completion.

### Design Considerations

- **Affinity:** route all parts of a sequence to one consumer via Kafka key, SQS FIFO `MessageGroupId`, Service Bus `SessionId`, or Pub/Sub ordering key.
- **Idempotent reassembly:** dedupe on `(sequenceId, position)`; duplicate parts are common after retries.
- **Durable buffers:** keep large or long-running reassembly state in a store (Redis, a DB table, the [Message Store](08-system-management.md#message-store)), not in process memory.
- **Integrity:** include a checksum of the whole payload on the last part (or every part) so the receiver can verify the reassembled result.
- **Backpressure:** limit concurrent open sequences; one slow sender can otherwise exhaust reassembly memory.
- **Observability:** emit metrics for open sequences, completion latency, and timeouts; log sequence ID and position on every part.

### Modern Implementations

- **Camel:** `.split(body().tokenize("\n", 1000)).streaming()` stamps `CamelSplitIndex`, `CamelSplitSize`, and `CamelSplitComplete`; `.aggregate(header("seqId"), strategy).completionSize(header("CamelSplitSize"))` reassembles; `.resequence()` restores order.
- **Spring Integration:** splitters set `CORRELATION_ID`, `SEQUENCE_NUMBER`, and `SEQUENCE_SIZE`; the default aggregator release strategy uses them.
- **Kafka:** no native chunking; keep parts on one partition by key and carry sequence headers. Producer idempotence preserves per-partition order on retries.
- **AWS:** SQS FIFO `MessageGroupId` keeps a group ordered; Kinesis sequence numbers order records within a shard. The SQS Extended Client uses S3 as a claim check instead of chunking.
- **Azure Service Bus:** sessions give FIFO, single-consumer handling of a sequence, with session state for partial reassembly.
- **GCP Pub/Sub:** ordering keys preserve per-key order within a region.
- **NATS JetStream:** object store chunks large objects into a stream automatically.
- **CloudEvents:** the `sequence` extension attribute gives a per-source, lexicographically comparable order (zero-pad numeric values); group ID and total size need custom extensions.

### Related Patterns

- [Splitter](05-message-routing.md#splitter): produces the sequence.
- [Aggregator](05-message-routing.md#aggregator): reassembles it.
- [Resequencer](05-message-routing.md#resequencer): restores order when the consumer needs parts in sequence.
- [Correlation Identifier](#correlation-identifier): the sequence ID is a correlation ID with a position attached.
- [Claim Check](06-message-transformation.md#claim-check): the usual better alternative for big blobs.
- [Message Expiration](#message-expiration): bounds how long an incomplete sequence is worth waiting for.

---

## Message Expiration

> **Intent:** Mark a message with a point in time after which it should no longer be delivered or acted on.

### Problem

Messaging buys reliability by holding messages until a consumer is ready. That same property becomes a liability when data goes stale. A price quote valid for 30 seconds, a one-time passcode valid for 5 minutes, or a request whose caller timed out long ago should not be processed hours later when a backlog drains. Without expiration, a consumer outage turns into a flood of obsolete work, and sometimes into harmful actions (executing a trade at a stale price, notifying a user about a sale that ended).

### Forces

- Guaranteed delivery and timeliness pull in opposite directions.
- The sender knows how long a message is useful; the broker and receiver do not, unless told.
- Clocks on sender, broker, and receiver are not perfectly synchronized.
- Silently dropping expired messages hides problems; keeping them clogs queues.
- Different messages on the same channel may have different useful lifetimes.

### Solution

The sender sets a time-to-live (relative) or an expiration timestamp (absolute) on the message. The messaging system, the consumer, or both check it. Expired messages are discarded or rerouted to a [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel) for visibility.

```mermaid
flowchart LR
    S[Sender<br/>expiresAt = now + 30s] --> C[(channel)]
    C -->|before expiresAt| R[Receiver processes]
    C -->|after expiresAt| X{expired}
    X -->|drop| D[discard + metric]
    X -->|or reroute| DLQ[(dead letter channel)]
```

Typically the sender expresses a TTL ("valid for 30 seconds") and the broker converts it to an absolute expiration at send time. Consumers should check again on receipt, because many brokers only evaluate expiry at certain points (for example, when the message reaches the head of the queue).

### Proper Use Cases

- A pricing engine publishes quotes with a 15-second expiration; a quote that has expired by the time the booking service reads it is discarded rather than honored.
- An auth service enqueues `SendOtpSms` with a 5-minute TTL, the same lifetime as the code itself, so an SMS outage does not deliver dead codes later.
- A checkout's [Request-Reply](#request-reply) call to fraud scoring sets request TTL equal to its own 3-second timeout, so a backlogged scorer skips requests nobody is waiting for.
- A ride-hailing dispatcher sends `OfferRide` to a driver with a 20-second expiry; expired offers go to a DLQ that feeds reassignment.
- Telemetry readings with a 60-second TTL feed a live dashboard; after a consumer outage, the dashboard resumes with fresh data instead of replaying an hour of backlog.
- A [Test Message](08-system-management.md#test-message) carries a short TTL so synthetic probes never accumulate if the monitor stops consuming.

### When Not to Use / Pitfalls

- **Expiring business-critical facts.** Do not put TTLs on `PaymentCaptured` or `OrderPlaced`. Facts that change the system of record must be processed eventually, no matter how late.
- **Silent drops.** Expired messages that vanish without a metric or a DLQ hide outages. At least count them; for anything important, dead-letter them.
- **Trusting clocks blindly.** Absolute timestamps across machines with clock skew can expire messages instantly or never. Run NTP/chrony, keep TTLs well above expected skew, and prefer broker-assigned expiration when available.
- **Confusing message TTL with retention.** Kafka's `retention.ms` deletes log segments for storage reasons; it is not per-message expiry and does not stop a consumer from processing old records it reads.
- **Head-of-queue surprises.** In RabbitMQ, per-message TTL is only enforced when a message reaches the head of the queue, so an expired message can sit behind a long-lived one. Use queue-level TTL or consumer-side checks for uniform behavior.

### Design Considerations

- **Relative vs. absolute:** TTL is skew-tolerant on the sender side but needs a reference point (send time); absolute `expiresAt` is unambiguous across hops. Carry the absolute time end to end, and convert to TTL only when handing to a broker that wants one.
- **Where to enforce:** broker-level expiry saves work; consumer-level checks (compare `expiresAt` to now before acting) are the only guarantee. Do both.
- **Deadline propagation:** when a message triggers downstream requests, pass along the remaining time (as gRPC deadlines do) rather than resetting a fresh TTL at every hop.
- **Retries:** a message being retried with backoff should not outlive its expiry; retry policies should consult it.
- **Queue-level vs. message-level:** queue TTL is simple and uniform; message TTL handles mixed traffic. Mixed lifetimes on one queue often indicate the channel should be split ([Datatype Channel](03-messaging-channels.md#datatype-channel)).
- **Observability:** track expired-message counts per channel; a rising count is often the first signal that consumers are falling behind.

### Modern Implementations

| Platform | Mechanism |
|---|---|
| JMS | `producer.setTimeToLive(ms)` sets the absolute `JMSExpiration` header; expired messages are not delivered (ActiveMQ can send them to `ActiveMQ.DLQ`). |
| RabbitMQ | Per-message `expiration` property (string, ms); queue-level `x-message-ttl`; expired messages go to the queue's `x-dead-letter-exchange` if set. |
| Azure Service Bus | `TimeToLive` per message (capped by the entity default); `DeadLetteringOnMessageExpiration` moves expired messages to the DLQ. |
| AWS SQS | No per-message TTL; queue `MessageRetentionPeriod` only. Check `SentTimestamp` or your own `expiresAt` attribute in the consumer. |
| AWS EventBridge | Target retry policy `MaximumEventAgeInSeconds` and `MaximumRetryAttempts`; undeliverable events go to a target DLQ. |
| GCP Pub/Sub | Topic and subscription retention durations, not per-message TTL; consumer-side checks for finer control. |
| Kafka | Topic `retention.ms` only; consumer-side checks against record timestamp or a header. |
| NATS JetStream | Stream `MaxAge`; recent versions also support a per-message TTL header on streams that allow it. |
| Azure Event Grid | `eventTimeToLiveInMinutes` in the subscription retry policy, with dead-lettering to storage. |
| Camel / Spring Integration | JMS endpoint `timeToLive`; Spring Integration `EXPIRATION_DATE` header, honored by aggregators and delayers. |
| CloudEvents | The `expirytime` extension attribute carries an absolute expiry. |

### Related Patterns

- [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel): where expired messages should go if anyone needs to know.
- [Request-Reply](#request-reply): request TTL should match the requestor's timeout.
- [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery): the property expiration deliberately limits.
- [Message Sequence](#message-sequence): incomplete sequences need an expiry too.
- [Channel Purger](08-system-management.md#channel-purger): the manual, blunt instrument when expiration was not set.
- [Message Filter](05-message-routing.md#message-filter): a consumer-side expiry check is a filter on `expiresAt`.

---

## Format Indicator

> **Intent:** Include information in the message that tells the receiver which format or version the payload uses, so formats can evolve without breaking consumers.

### Problem

Message formats change. Fields are added, renamed, split; whole encodings move from XML to JSON to Avro. In a messaging system you cannot upgrade every producer and consumer at the same instant: old messages sit in queues and logs, consumers deploy on their own schedules, and some partners never upgrade. A receiver that assumes one fixed format will misparse or crash on the first message from a newer or older producer.

### Forces

- Producers and consumers evolve independently and deploy at different times.
- Old messages persist (DLQs, retained logs, replays) long after the format moves on.
- Receivers need to choose a parser or translator before they can read the body.
- Embedding full schemas in every message is self-describing but heavy.
- A central schema registry is lightweight per message but becomes a runtime dependency.

### Solution

Put a format indicator in the message, usually a header, that receivers read before parsing the body. The book outlines three styles, each still in wide use:

| Style | What the message carries | Modern example |
|---|---|---|
| **Version number** | A format version string | `schemaVersion: "2.1"`, `Content-Type: application/vnd.acme.order.v2+json` |
| **Foreign key** | A reference to a format document stored elsewhere | Confluent Schema Registry ID in the payload prefix; CloudEvents `dataschema` URI |
| **Format document** | The schema itself, embedded | Avro Object Container File header; XML with inline schema |

```mermaid
flowchart LR
    M[message<br/>type + schemaVersion] --> D{dispatch on<br/>format indicator}
    D -->|v1| T1[upcast v1 to v2] --> H[handler expects v2]
    D -->|v2| H
    D -->|unknown| I[(invalid message channel)]
```

The receiver uses the indicator to select a deserializer, an upcaster, or a [Message Translator](02-messaging-systems.md#message-translator), and routes anything it cannot recognize to the [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel).

### Proper Use Cases

- An order platform moves from `OrderPlaced` v1 (single address) to v2 (separate billing and shipping addresses); consumers read `schemaVersion` and upcast v1 messages from the retained Kafka log during replay.
- Kafka producers using Avro with a schema registry prefix each record with a schema ID; consumers fetch and cache the writer schema and resolve it against their reader schema.
- A B2B gateway accepts both EDI X12 850 and a JSON purchase order on the same endpoint and routes on `Content-Type` to the matching translator.
- A data lake ingestion job reads Avro container files whose embedded schema lets it parse files written years ago by services that no longer exist.
- A partner API uses media-type versioning (`application/vnd.partner.invoice.v3+json`) on webhooks so receivers can support two versions during migration.
- An event-sourced service stores `eventType` and `eventVersion` with every event and runs upcasters at load time, so history never needs rewriting.

### When Not to Use / Pitfalls

- **Versioning by topic name alone.** `orders-v2` as a new topic splits history and forces dual-publishing. It is sometimes right for breaking changes, but do not make it the only indicator.
- **Indicator without a policy.** A version field nobody checks is decoration. Define what consumers do with unknown versions (reject, dead-letter, best-effort parse).
- **Breaking changes under a minor bump.** Version numbers are promises. Use compatibility rules (semver, or a registry's BACKWARD/FORWARD/FULL modes) and enforce them in CI.
- **Registry as a single point of failure.** If consumers cannot reach the registry to resolve an unseen schema ID, they stall. Cache aggressively and run the registry highly available.
- **Embedding full schemas per message on high-volume streams.** Self-describing, but schema bytes can dwarf the data. Reserve it for files and archives.

### Design Considerations

- **Two dimensions:** separate the *type* (what kind of message: `com.acme.orders.OrderPlaced`) from the *version* (which shape). Encode the type in a type header and the version in its own header or a schema URI. Conflating them produces brittle string parsing.
- **Compatibility strategy:** prefer additive change and tolerant readers (ignore unknown fields, default missing ones). Then most version bumps need no consumer code at all.
- **Upcasting at the edge:** convert old versions to the current one in one place (deserializer or an inbound translator), so handlers only see the latest shape.
- **Envelope vs. payload versioning:** the envelope (headers) and the payload version independently. Keep the envelope stable for years.
- **Content type and encoding:** always set media type (`application/json`, `application/avro`, `application/protobuf`) and character encoding where relevant; it is the cheapest format indicator there is.
- **Observability:** emit metrics by `type` and `version` so you know when the last v1 producer is gone and the upcaster can be deleted.

### Modern Implementations

- **Confluent / Apicurio / AWS Glue Schema Registry:** serializers prepend a schema identifier to each record (Confluent uses a magic byte plus a 4-byte schema ID), which is the foreign-key style. Compatibility modes are enforced at registration.
- **Protobuf:** `google.protobuf.Any` carries a `type_url`; the message type plus package version (`acme.orders.v2`) acts as the indicator.
- **CloudEvents:** `type` for the event type, `dataschema` for the schema URI, `datacontenttype` for media type, and `specversion` for the envelope's own format.
- **AWS EventBridge:** `detail-type` and `source` identify the event, the top-level `version` is the envelope version; the schema registry can discover and version `detail` shapes.
- **AMQP / JMS:** `content_type`, `content_encoding`, and `type` properties; JMS `JMSType` plus custom string properties.
- **Azure Service Bus / Event Grid:** `ContentType` and application properties; Event Grid's own schema has `dataVersion`.
- **GCP Pub/Sub:** topic schemas (Avro or Protobuf) with revisions; the `googclient_schemarevisionid` attribute identifies the revision used.
- **Spring Kafka:** `JsonSerializer` writes a `__TypeId__` header the deserializer uses to choose the target class (map it to logical names, not Java class names).
- **Camel:** `.choice().when(header("schemaVersion").isEqualTo("1")).to("direct:upcastV1")` routes on the indicator; `.unmarshal()` picks the data format.

### Related Patterns

- [Message Translator](02-messaging-systems.md#message-translator): converts between formats once the indicator identifies the source format.
- [Normalizer](06-message-transformation.md#normalizer): routes many formats to the right translator by their indicator.
- [Datatype Channel](03-messaging-channels.md#datatype-channel): the alternative of one channel per format, so no indicator is needed.
- [Envelope Wrapper](06-message-transformation.md#envelope-wrapper): the envelope is where format indicators live.
- [Canonical Data Model](06-message-transformation.md#canonical-data-model): versioning the canonical model is the main use of format indicators.
- [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel): where unrecognized formats should go.

---

## Anatomy of a Well-Formed Message

Most of this file's patterns end up as header fields, not code. A team that agrees on one envelope early gets request-reply, tracing, deduplication, expiry, and schema evolution almost for free, because middleware can handle them uniformly. Below is a reference envelope for a command sent mid-saga as part three of a three-part batch. Few messages need every field; the point is to know which pattern each one serves, so you can include it on purpose or leave it out on purpose.

### Plain JSON envelope

```json
{
  "messageId": "01JA4Q8Z7M3K9V2T6XWRB5NCDE",
  "correlationId": "01JA4Q7X2B8F0P4H1YQGS3MTAV",
  "causationId": "01JA4Q8Y1C6D5E7R9ZKNW2HJLP",
  "replyTo": "checkout.replies.pod-7f9c",
  "type": "com.acme.inventory.ReserveStock",
  "schemaVersion": "2.1.0",
  "dataSchema": "https://schemas.acme.example/inventory/ReserveStock/2.1.0.json",
  "contentType": "application/json",
  "source": "urn:acme:checkout-service",
  "occurredAt": "2026-10-13T14:02:11.204Z",
  "sentAt": "2026-10-13T14:02:11.317Z",
  "expiresAt": "2026-10-13T14:02:41.317Z",
  "ttlMs": 30000,
  "sequence": {
    "groupId": "batch-01JA4Q7X2B",
    "position": 3,
    "size": 3,
    "isLast": true
  },
  "partitionKey": "order-88213",
  "traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
  "data": {
    "orderId": "order-88213",
    "lines": [{ "sku": "ABC-123", "qty": 2 }],
    "reservationWindowSec": 900
  }
}
```

### The same message as a CloudEvent (structured JSON mode)

CloudEvents 1.0 standardizes the core (`id`, `source`, `type`, `specversion`) and a few optional attributes. Everything else is an extension attribute, whose names must be lowercase letters and digits. In binary mode, these same attributes travel as protocol headers instead (`ce-id` over HTTP, `ce_id` over Kafka) and `data` becomes the raw body.

```json
{
  "specversion": "1.0",
  "id": "01JA4Q8Z7M3K9V2T6XWRB5NCDE",
  "source": "urn:acme:checkout-service",
  "type": "com.acme.inventory.ReserveStock.v2",
  "subject": "order-88213",
  "time": "2026-10-13T14:02:11.204Z",
  "datacontenttype": "application/json",
  "dataschema": "https://schemas.acme.example/inventory/ReserveStock/2.1.0.json",

  "correlationid": "01JA4Q7X2B8F0P4H1YQGS3MTAV",
  "causationid": "01JA4Q8Y1C6D5E7R9ZKNW2HJLP",
  "replyto": "checkout.replies.pod-7f9c",
  "expirytime": "2026-10-13T14:02:41.317Z",
  "sequence": "0000000003",
  "seqgroup": "batch-01JA4Q7X2B",
  "seqsize": 3,
  "partitionkey": "order-88213",
  "traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",

  "data": {
    "orderId": "order-88213",
    "lines": [{ "sku": "ABC-123", "qty": 2 }],
    "reservationWindowSec": 900
  }
}
```

Notes on the CloudEvents version:

- `sequence`, `partitionkey`, `traceparent`, and `expirytime` come from documented CloudEvents extensions (sequence, partitioning, distributed tracing, expiry time). `correlationid`, `causationid`, `replyto`, `seqgroup`, and `seqsize` are custom extensions; agree on them org-wide.
- The `sequence` extension compares values as strings, so zero-pad numbers. It was designed for per-source ordering; the group and size fields are what turn it into a [Message Sequence](#message-sequence).
- There is no `sentAt` or `ttlMs`; `time` is occurrence time, and the absolute `expirytime` is enough. Brokers record their own receipt timestamps.
- CloudEvents names its type attribute `type`, and putting a major version in it (`...ReserveStock.v2`) while keeping the exact schema in `dataschema` is a common split.

### Field-to-pattern map

| Field (JSON / CloudEvents) | Motivating pattern | Why it is there |
|---|---|---|
| `messageId` / `id` | [Message](02-messaging-systems.md#message), [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver) | Unique identity per message: the dedupe key, and the value a reply's correlation ID points back to. Generate it at the producer (UUIDv7/ULID) so it exists before the outbox write. |
| `correlationId` / `correlationid` | [Correlation Identifier](#correlation-identifier) | Ties replies to requests and groups every message in one business transaction or saga. |
| `causationId` / `causationid` | [Correlation Identifier](#correlation-identifier) (chained form), [Message History](08-system-management.md#message-history) | The ID of the message that directly caused this one, so you can rebuild the causal tree, not just the group. |
| `replyTo` / `replyto` | [Return Address](#return-address), [Request-Reply](#request-reply) | Where the replier sends its answer; absent on events and one-way commands. |
| `type` / `type` | [Command Message](#command-message), [Document Message](#document-message), [Event Message](#event-message), [Format Indicator](#format-indicator) | Names the message's intent and kind (imperative for commands, past tense for events, noun for documents); drives routing and handler selection. |
| `schemaVersion`, `dataSchema` / `dataschema` | [Format Indicator](#format-indicator) | Version-number and foreign-key styles; lets receivers pick a parser or upcaster. |
| `contentType` / `datacontenttype` | [Format Indicator](#format-indicator) | Encoding of the body (JSON, Avro, Protobuf) before any schema applies. |
| `source` / `source` | [Message History](08-system-management.md#message-history), [Event Message](#event-message) | Which producer emitted it; with `id`, makes the message globally unique in CloudEvents. |
| `occurredAt` / `time` | [Event Message](#event-message) | When the business fact happened, distinct from when it was sent; consumers order and window by this. |
| `sentAt` (broker timestamps) | [Message Expiration](#message-expiration), observability | Reference point for TTL and for measuring end-to-end lag. |
| `expiresAt`, `ttlMs` / `expirytime` | [Message Expiration](#message-expiration) | After this instant the message must not be acted on; carry the absolute time across hops and treat a TTL only as a broker hint. |
| `sequence.groupId` / `seqgroup` | [Message Sequence](#message-sequence) | Identifies which set this part belongs to. |
| `sequence.position` / `sequence` | [Message Sequence](#message-sequence), [Resequencer](05-message-routing.md#resequencer) | Where this part falls; lets the receiver reorder. |
| `sequence.size`, `isLast` / `seqsize` | [Message Sequence](#message-sequence), [Aggregator](05-message-routing.md#aggregator) | Lets the receiver know when the set is complete. |
| `partitionKey` / `partitionkey` | [Message Sequence](#message-sequence), [Competing Consumers](07-messaging-endpoints.md#competing-consumers) | Keeps related messages on one partition, session, or ordering key so their order holds under parallel consumption. |
| `traceparent` | [Message History](08-system-management.md#message-history), [Wire Tap](08-system-management.md#wire-tap) | W3C trace context for distributed tracing; observability, not business protocol. |
| `data` | [Document Message](#document-message), [Command Message](#command-message), [Event Message](#event-message) | The payload; its shape is what `type` and `dataschema` describe. |

Taken as a whole, this is an [Envelope Wrapper](06-message-transformation.md#envelope-wrapper): a stable outer structure that middleware can read without understanding the payload. Keep the envelope boring and long-lived, version payloads freely inside it, and push propagation of IDs, trace context, and deadlines into shared producer and consumer libraries. Handlers should never have to remember to copy a correlation ID by hand.

---

[← Back to Overview](00-overview.md)
