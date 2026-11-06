# Glossary

Precise definitions for the vocabulary of integration and messaging, followed by the pairs people confuse most. Terms marked *(extension)* come from later practice rather than the 2003 catalog. Pattern names link to their catalog sections.

## Contents

- [Delivery and acknowledgement](#delivery-and-acknowledgement)
- [Channels, consumers, and ordering](#channels-consumers-and-ordering)
- [Messages and contracts](#messages-and-contracts)
- [Coordination and transactions](#coordination-and-transactions)
- [Architecture and governance](#architecture-and-governance)
- [Platform vocabulary](#platform-vocabulary)
- [Commonly confused pairs](#commonly-confused-pairs)

## Delivery and acknowledgement

| Term | Definition |
|---|---|
| At-most-once | Ack before processing or send without retry. A crash can lose a message; it is never duplicated. |
| At-least-once | Process then ack; producers retry until confirmed. Nothing is lost within retention; duplicates occur. The practical default. |
| Effectively-once | At-least-once delivery plus idempotent or transactional processing, so duplicates have no additional effect. What "exactly-once" can honestly mean. |
| Exactly-once delivery | Not achievable across two independent failure domains, because the acknowledgement itself can be lost (Two Generals). Vendor "exactly-once" features are scoped; ask "between which two points?" |
| Ack / settle / commit | The consumer's signal that a message is done. Queues ack per message; logs commit an offset per partition. |
| Nack / reject / abandon | Negative acknowledgement: return the message for redelivery or, with requeue off, route it to dead-lettering. |
| Lease | Time a consumer holds a message invisibly: SQS visibility timeout, Service Bus lock duration, Pub/Sub ack deadline. Expiry makes the message available to another consumer. |
| Prefetch / max in-flight | How many unacked messages a consumer may hold. The push-side backpressure knob. |
| Poison message | A message that fails every time it is processed. Without a max delivery count it loops forever and can block ordered processing. |
| Redrive | Moving messages from a dead-letter channel back to their source after fixing the cause. Redriven messages are duplicates of earlier attempts. |
| Publisher confirm | Broker acknowledgement to a producer that a message is durably stored (RabbitMQ confirms, Kafka `acks=all`). |
| Idempotency key | A stable identifier that lets a receiver or external API recognize a repeat (message ID, natural business key, `Idempotency-Key` header). |
| Dedup window | How long a dedup store or broker remembers keys. Duplicates arriving after it pass through. |
| Consumer lag | How far a consumer is behind: offsets or, better, time (age of oldest unprocessed message). The primary health signal. |

## Channels, consumers, and ordering

| Term | Definition |
|---|---|
| Queue | A channel with [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) semantics. |
| Topic | A channel with [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) semantics; in Kafka, the only channel primitive, with semantics set by consumer groups. |
| Subscription | A named attachment of a consumer to a topic that receives its own copy; durable subscriptions retain messages while offline. |
| Consumer group | Kafka (and similar) unit of subscription: members split partitions (competing); different groups each get every record (pub-sub). |
| Partition | Ordered shard of a log topic. Order holds within a partition; it caps classic consumer-group parallelism. |
| Offset | Position of a record in a partition; the cursor a consumer group commits. |
| Ordering key / message group / session | Per-key ordering units on other platforms: Pub/Sub ordering key, SQS FIFO `MessageGroupId`, Service Bus `SessionId`, JMS `JMSXGroupID`. |
| Hot key | A key carrying disproportionate traffic, pinning one partition or group. |
| Retention | How long a channel keeps messages for storage reasons (Kafka `retention.ms`, SQS retention period). Not the same as expiration. |
| Log compaction | Keeping only the latest record per key in a log; turns a topic into a replayable current-state table. |
| Fan-out / fan-in | One message to many destinations / many messages combined into one. |
| Backpressure | Mechanisms that slow producers or consumers to match capacity (prefetch, pause/resume, long polling). |
| Share group *(extension)* | Kafka feature (KIP-932) adding queue-like per-record acknowledgement with many consumers per partition. Version-dependent; verify availability. |

## Messages and contracts

| Term | Definition |
|---|---|
| Header / body | Metadata used by infrastructure and integration logic / application payload. See [Message](catalog/02-messaging-systems.md#message). |
| Message ID | Unique identity of one message, generated at the producer; the dedup key and the target of reply correlation. |
| Correlation ID | Value shared by related messages: a reply and its request, or all messages in one business transaction. See [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier). |
| Causation ID *(extension of the book's chaining)* | ID of the message that directly caused this one, for rebuilding causal trees. |
| Trace context | W3C `traceparent`/`tracestate` headers for distributed tracing; observability, not business protocol. |
| Envelope | Stable outer structure middleware can read without understanding the payload. See [Envelope Wrapper](catalog/06-message-transformation.md#envelope-wrapper). |
| CloudEvents *(extension)* | Vendor-neutral event envelope spec (`id`, `source`, `type`, `specversion`, plus extensions); binary mode puts attributes in protocol headers, structured mode in one JSON document. |
| Schema registry *(extension)* | Service storing versioned schemas, issuing IDs carried in messages, and enforcing compatibility. A modern [Format Indicator](catalog/04-message-construction.md#format-indicator) (foreign-key style). |
| Compatibility mode | Registry rule: BACKWARD (new reader reads old data; upgrade consumers first), FORWARD (old reader reads new data; upgrade producers first), FULL (both), `_TRANSITIVE` variants check all prior versions. |
| Upcasting | Converting an old message version to the current shape in one place, so handlers see only the latest. |
| Tolerant reader | A consumer that ignores unknown fields and defaults missing optional ones. |
| Event notification *(extension, Fowler)* | Thin event carrying IDs and the fact; the book's pull model. |
| Event-carried state transfer *(extension, Fowler)* | Fat event carrying the relevant state; the book's push model, an event that is also a document. |
| Published language *(extension, DDD)* | A producer-owned, versioned, documented contract offered to other contexts. |

## Coordination and transactions

| Term | Definition |
|---|---|
| Dual write | Updating two resources (DB and broker, two brokers, DB and API) without a shared transaction; a crash between them diverges state. |
| Transactional outbox *(extension)* | Writing state and an outbox row in one local DB transaction; a relay publishes the row. The modern form of [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) for DB-plus-publish. |
| Transactional inbox *(extension)* | Recording the processed message ID in the same transaction as the state change; the modern form of [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver). |
| CDC *(extension)* | Change data capture: reading a database's commit log (Debezium, DMS, Datastream) and publishing changes; a modern inbound [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter). |
| XA / two-phase commit | Distributed transaction across resources via a coordinator. Unsupported by most cloud-native brokers. |
| Zombie fencing | Kafka transactional mechanism that blocks a stale producer instance sharing a `transactional.id`. |
| Saga *(term is an extension)* | A long-running business transaction split into local transactions with compensating actions; implemented by a [Process Manager](catalog/05-message-routing.md#process-manager) (orchestrated) or by events (choreographed). |
| Compensation | An action that semantically undoes a completed step (refund, release reservation). Must itself be idempotent and retryable. |
| Orchestration | One coordinator holds state and issues commands: [Process Manager](catalog/05-message-routing.md#process-manager). |
| Choreography | No coordinator; services react to each other's events. The flow is emergent. |
| Process definition / instance | Template of a process versus one execution with its own state, keyed by correlation ID. |
| Durable execution *(extension)* | Engines (Temporal, Step Functions, Durable Functions, Restate) that persist workflow progress and replay or resume it after crashes. |

## Architecture and governance

| Term | Definition |
|---|---|
| Temporal coupling | Both parties must be available at the same time (RPC). Messaging removes it. |
| Smart endpoints, dumb pipes *(extension slogan)* | Logic belongs in services and small owned components, not in a central hub. |
| ESB | Enterprise service bus product category; often a [Message Bus](catalog/03-messaging-channels.md#message-bus) plus [Message Broker](catalog/05-message-routing.md#message-broker) plus orchestration in one product, prone to the smart-hub trap. |
| Bounded context *(extension, DDD)* | A boundary within which a model and its terms have one meaning. The right scope for a [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model). |
| Anti-corruption layer *(extension, DDD)* | Consumer-owned translators and adapters at a model boundary; a modern framing of [Message Translator](catalog/02-messaging-systems.md#message-translator) placement. |
| Predictive vs reactive routing | Router knows destinations ([Content-Based Router](catalog/05-message-routing.md#content-based-router)) versus broadcast with receiver-side filtering ([Message Filter](catalog/05-message-routing.md#message-filter)). |
| Control plane / data plane | Management traffic ([Control Bus](catalog/08-system-management.md#control-bus)) versus business traffic; keep the former independent of the latter's backlog. |
| Load leveling | Using a queue to absorb bursts so consumers process at a sustainable rate. |
| Head-of-line blocking | One stuck message (poison, slow, gap) delaying everything behind it in an ordered channel or partition. |
| Callback storm | Many consumers of a thin event calling back to the source at once. |
| Fan-out storm | A request multiplied across many recipients, multiplying downstream load (Scatter-Gather, Recipient List). |
| Deadline propagation | Passing the remaining time budget downstream instead of resetting a fresh timeout at each hop. |
| Circuit breaker | RPC resilience mechanism that stops calling a failing dependency for a while. Not a messaging pattern, but the RPC counterpart to bounded retries and DLQs. |

## Platform vocabulary

Product terms and the pattern each corresponds to. Version-specific behavior: verify.

| Term | Platform | Meaning and pattern |
|---|---|---|
| Exchange (direct, topic, fanout, headers) | RabbitMQ | Broker-side router a publisher sends to; bindings decide queues. Implements Content-Based Router, Recipient List, or Publish-Subscribe Channel. |
| Binding / routing key | RabbitMQ | Rule connecting an exchange to a queue; selection at bind time rather than per consumer. |
| Alternate exchange | RabbitMQ | Where unroutable messages go: the default branch of a router. |
| DLX (dead-letter exchange) | RabbitMQ | Exchange receiving rejected, expired, or over-limit messages: Dead Letter Channel. |
| Quorum queue | RabbitMQ | Raft-replicated queue; supports a delivery limit for poison handling. |
| Single Active Consumer | RabbitMQ | Only one consumer receives at a time; failover rather than competition. |
| Publisher confirms | RabbitMQ | Broker acknowledgement of durable receipt to the producer. |
| `acks`, ISR, `min.insync.replicas` | Kafka | Producer durability settings: how many in-sync replicas must persist a write before it is acknowledged. |
| Rebalance | Kafka | Reassignment of partitions among group members; a duplicate source if offsets were not committed. |
| `read_committed` / last stable offset | Kafka | Consumer isolation that hides aborted transactional records; consumers cannot read past open transactions. |
| Tombstone | Kafka | Null-value record that deletes a key under compaction. |
| Visibility timeout | AWS SQS | The lease on a received message. |
| Redrive policy / `maxReceiveCount` | AWS SQS | Max delivery count and DLQ target. |
| Message group ID | AWS SQS FIFO | Ordering and single-in-flight unit. |
| Filter policy | AWS SNS | Subscription-side filter: a distributed Recipient List or Selective Consumer. |
| Raw message delivery | AWS SNS | Delivers the payload without the SNS JSON envelope (Envelope Wrapper toggle). |
| Rule / event pattern / target | AWS EventBridge | Content-based routing on JSON fields to up to several targets. |
| Pipes | AWS EventBridge | Source → filter → enrichment → target: Pipes and Filters with Message Filter and Content Enricher. |
| Task token | AWS Step Functions | Callback handle combining Return Address and Correlation Identifier. |
| Peek-lock / lock duration | Azure Service Bus | Lease-based receive. |
| Session | Azure Service Bus | Ordered, single-receiver unit with session state; used for ordering, aggregation, and reply routing. |
| Deferral | Azure Service Bus | Setting a message aside to retrieve later by sequence number; useful for resequencing. |
| `$DeadLetterQueue` | Azure Service Bus | Built-in dead-letter sub-queue on every entity. |
| Auto-forwarding | Azure Service Bus | Chaining entities within a namespace. |
| Ack deadline | GCP Pub/Sub | The lease on a delivered message. |
| Push vs pull subscription | GCP Pub/Sub | Event-Driven Consumer over HTTPS versus Polling Consumer. |
| Seek / snapshot | GCP Pub/Sub | Replay or skip by moving a subscription's position. |
| Subject / wildcard (`*`, `>`) | NATS | Hierarchical addressing that doubles as coarse routing and filtering. |
| Queue group | NATS | Competing Consumers in core NATS. |
| JetStream stream / consumer | NATS | Persistence layer and durable cursor over it. |
| Inbox subject | NATS | Auto-created reply address for request/reply. |
| Exchange / route | Apache Camel | Camel's `Exchange` carries in/out messages through a route (a pipeline of processors). |
| `MessageChannel` / `MessageHandler` | Spring Integration | In-process channels and endpoints implementing the catalog directly. |

## Commonly confused pairs

| Pair | Distinguishing question | Answer |
|---|---|---|
| [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) vs [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) | Who decides the message is unusable? | Messaging system after delivery attempts, expiry, or rejection → DLC. Receiver judging content malformed → Invalid. Business rejections belong in neither. |
| [Message Filter](catalog/05-message-routing.md#message-filter) vs [Content Filter](catalog/06-message-transformation.md#content-filter) | Is a whole message removed, or fields within it? | Whole messages → Message Filter. Fields → Content Filter (always emits a message). |
| [Message Filter](catalog/05-message-routing.md#message-filter) vs [Selective Consumer](catalog/07-messaging-endpoints.md#selective-consumer) | Is filtering a separate pipeline step, or a receiver's subscription criterion? | Intermediary drops → Filter. Receiver declares a selector and unmatched messages stay for others → Selective Consumer. |
| [Content-Based Router](catalog/05-message-routing.md#content-based-router) vs [Recipient List](catalog/05-message-routing.md#recipient-list) vs [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) | How many destinations, and who picks? | Exactly one, router picks → CBR. Computed subset → Recipient List. Everyone subscribed → Pub-Sub. |
| Book [Dynamic Router](catalog/05-message-routing.md#dynamic-router) vs Camel `dynamicRouter()` | Is the rule table maintained by recipients, or is the next hop recomputed after each step? | Self-registering rule table → book's Dynamic Router. Computed next hop loop → closer to a [Routing Slip](catalog/05-message-routing.md#routing-slip). |
| [Routing Slip](catalog/05-message-routing.md#routing-slip) vs [Process Manager](catalog/05-message-routing.md#process-manager) | Is the step sequence known when the message enters? | Yes → Routing Slip (state travels in the message). No (depends on results, waits, compensation) → Process Manager (central state). |
| [Aggregator](catalog/05-message-routing.md#aggregator) vs [Resequencer](catalog/05-message-routing.md#resequencer) | Combine, or release in order? | Many into one → Aggregator. Same messages out, reordered → Resequencer. |
| [Splitter](catalog/05-message-routing.md#splitter) vs [Message Sequence](catalog/04-message-construction.md#message-sequence) | Pattern that acts, or metadata it stamps? | Splitter is the component; Message Sequence is the ID/position/size marking on the parts. |
| [Scatter-Gather](catalog/05-message-routing.md#scatter-gather) vs [Composed Message Processor](catalog/05-message-routing.md#composed-message-processor) | Same request to many, or different parts to different processors? | Same request → Scatter-Gather. Different parts → Composed Message Processor. |
| [Message Bus](catalog/03-messaging-channels.md#message-bus) vs [Message Broker](catalog/05-message-routing.md#message-broker) vs "broker" product | Shared backbone and contracts, central routing hub, or middleware? | Bus = shared channels + canonical data + conventions. Broker pattern = hub with routing and translation logic. RabbitMQ or Kafka "broker" = middleware; Kafka does almost no routing. |
| [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter) vs [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway) | Can you change the application's code? | No → Channel Adapter sits beside it. Yes → the app codes against a Messaging Gateway. |
| [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway) vs [Service Activator](catalog/07-messaging-endpoints.md#service-activator) | Which direction? | Method call → message (send side) is a Gateway. Message → method call (receive side) is a Service Activator. |
| [Messaging Mapper](catalog/07-messaging-endpoints.md#messaging-mapper) vs [Message Translator](catalog/02-messaging-systems.md#message-translator) | Where does conversion happen? | Domain object ↔ message at the endpoint → Mapper. Message ↔ message inside the messaging layer → Translator. |
| [Envelope Wrapper](catalog/06-message-transformation.md#envelope-wrapper) vs [Content Enricher](catalog/06-message-transformation.md#content-enricher) | Is data added around the payload or into it? | Around (infrastructure metadata) → Envelope Wrapper. Into (business data) → Content Enricher. |
| [Normalizer](catalog/06-message-transformation.md#normalizer) vs [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) | Mechanism or target? | Normalizer = router plus per-format translators. CDM = the shared model they usually produce. |
| [Guaranteed Delivery](catalog/03-messaging-channels.md#guaranteed-delivery) vs [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) | Surviving crashes, or surviving disconnection from a topic? | Persistence across broker or participant failure → Guaranteed Delivery. Retaining pub-sub messages for an offline subscriber → Durable Subscriber. Business events usually need both. |
| [Message Expiration](catalog/04-message-construction.md#message-expiration) vs retention | Is age a business validity rule or a storage policy? | Per-message validity deadline → Expiration. Storage lifetime (Kafka `retention.ms`) → retention; it does not stop a consumer acting on old records. |
| Correlation ID vs trace ID | Business protocol or observability? | Correlation ID matches replies and groups a transaction and must not depend on tracing infrastructure. Trace ID may be sampled or reset. They may share a value. |
| Message ID vs correlation ID vs idempotency key | What does each identify? | Message ID: this message. Correlation ID: the conversation it belongs to. Idempotency key: the operation that must not repeat (often a natural business key, sometimes the message ID). |
| [Command Message](catalog/04-message-construction.md#command-message) vs [Event Message](catalog/04-message-construction.md#event-message) | Does the sender care that a particular party acts? | Yes → command (imperative, one owner). No → event (past tense, any subscribers). |
| [Document Message](catalog/04-message-construction.md#document-message) vs [Event Message](catalog/04-message-construction.md#event-message) | Is the emphasis the data or the occurrence? | Data handed over → document. Occurrence → event. A published full-state event is both (event-carried state transfer). |
| [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) vs transactional outbox | Canon or extension? | Transactional Client is the book's pattern (client controls transaction scope). Outbox is a later implementation for DB-plus-publish without XA. |
| [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers) vs [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) | Who distributes work? | Broker → Competing Consumers. One consumer handing off in-process → Dispatcher. |
| [Polling Consumer](catalog/07-messaging-endpoints.md#polling-consumer) vs [Event-Driven Consumer](catalog/07-messaging-endpoints.md#event-driven-consumer) | Who owns the receive loop? | Application → Polling. Framework calls your handler → Event-Driven (often polling underneath). |
| [Wire Tap](catalog/08-system-management.md#wire-tap) vs [Detour](catalog/08-system-management.md#detour) | Does the extra step sit in the main path? | No, it gets a copy → Wire Tap. Yes, switchable → Detour. |
| [Wire Tap](catalog/08-system-management.md#wire-tap) vs [Smart Proxy](catalog/08-system-management.md#smart-proxy) | One-way channel, or request-reply with caller-chosen reply addresses? | One-way → Wire Tap. Request-reply → Smart Proxy (rewrites the Return Address). |
| [Message History](catalog/08-system-management.md#message-history) vs [Message Store](catalog/08-system-management.md#message-store) | Path of one message, or central record of many? | Per-message path in headers → History. Central queryable copies → Store. |
| Message Store vs [Claim Check](catalog/06-message-transformation.md#claim-check) store | Management copy or in-flight payload? | Store holds copies for audit and replay. Claim Check holds the live payload the flow will retrieve. |
| [Test Message](catalog/08-system-management.md#test-message) vs heartbeat | Correctness or liveness? | Heartbeat says "alive". Test Message proves "producing correct output". |
| Retry channel vs [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) | Temporary or terminal? | Retry channel delays and returns to processing. DLC parks for humans or tooling. |
