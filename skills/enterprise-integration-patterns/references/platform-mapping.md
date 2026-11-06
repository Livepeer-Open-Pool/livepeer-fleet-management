# Platform mapping

How each family of patterns appears on today's brokers, cloud services, and integration frameworks. Use it to translate a pattern design into concrete constructs (MAP mode, DESIGN step 9) and to name the patterns hiding in existing configuration.

**Verify before asserting.** Product features, defaults, quotas, and size limits change. Everything here reflects the catalog's description at the time it was written. Before stating a number or a newer feature to a user as current fact, check the vendor documentation, or label it "verify current documentation". See [sources.md](sources.md).

## Contents

- [Semantic gaps by platform](#semantic-gaps-by-platform)
- [Channels](#channels)
- [Message construction](#message-construction)
- [Routing](#routing)
- [Transformation](#transformation)
- [Endpoints](#endpoints)
- [System management](#system-management)
- [Apache Camel and Spring Integration DSL](#apache-camel-and-spring-integration-dsl)
- [Limits and windows to verify](#limits-and-windows-to-verify)

## Semantic gaps by platform

Know what a platform does not do before mapping a design onto it.

| Platform | Does not give you (do it yourself) |
|---|---|
| Apache Kafka | Broker-side DLQ (use Spring Kafka `DeadLetterPublishingRecoverer` or Connect `errors.deadletterqueue.*`); broker-side selectors (filter client-side or split topics); per-message ack in classic consumer groups (share groups change this; verify version); per-message TTL; native request-reply |
| RabbitMQ | Replay after ack on classic/quorum queues (Streams add log semantics); per-consumer selectors (selection happens at binding time); ordering across multiple competing consumers |
| AWS SQS | Per-message TTL (queue retention only); fan-out (use SNS or EventBridge); client transactions; replay after delete |
| AWS SNS | Durable buffer for offline HTTP subscribers (subscribe an SQS queue); ordering on standard topics |
| AWS EventBridge | Ordering; correlation field (place it in `detail`); per-message TTL beyond target retry policy |
| Azure Service Bus | Replay of consumed messages (pair with a tap or Event Hubs Capture); transactions across namespaces |
| GCP Pub/Sub | Per-message TTL; client transactions; mutable subscription filters (filters are fixed at creation) |
| Core NATS | Persistence and redelivery (use JetStream) |

## Channels

| Pattern | Kafka | RabbitMQ | AWS | Azure Service Bus | GCP Pub/Sub | NATS |
|---|---|---|---|---|---|---|
| [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) | Topic + one consumer group | Queue with several consumers | SQS standard or FIFO | Queue (peek-lock) | One subscription shared by many subscribers | Queue groups; JetStream work-queue stream |
| [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) | Topic + one group per subscriber | Fanout/topic exchange, queue per subscriber | SNS → SQS per subscriber; EventBridge rules; Kinesis consumers | Topic + subscriptions | Topic + multiple subscriptions | Subjects; JetStream with multiple consumers |
| [Datatype Channel](catalog/03-messaging-channels.md#datatype-channel) | Topic per type + registry subject (`TopicNameStrategy`) | Queue/routing key per type | Queue or SNS topic per type (EventBridge uses `detail-type` on a shared bus instead) | Topic per type, or `Subject` + filtered subscriptions | Topic per type with topic schema | Subject hierarchy per type |
| [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) | `.invalid`/`.DLT` topic via `ErrorHandlingDeserializer` | Publish to invalid exchange, or reject to DLX with reason header | Separate SQS queue, published explicitly | Dead-letter with reason (`DeadLetterAsync(reason, description)`) or separate queue | Separate topic | Separate subject/stream |
| [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) | Client-side DLT (Spring Kafka, Connect) | `x-dead-letter-exchange`; quorum `x-delivery-limit` | SQS redrive policy (`maxReceiveCount`); SNS/EventBridge/Lambda DLQs and on-failure destinations | Built-in `$DeadLetterQueue` + `MaxDeliveryCount` | Dead-letter topic + `maxDeliveryAttempts` | `MaxDeliver` + advisories |
| [Guaranteed Delivery](catalog/03-messaging-channels.md#guaranteed-delivery) | `acks=all`, idempotent producer, RF 3, `min.insync.replicas=2` | Quorum queues, persistent messages, publisher confirms, manual acks | SQS/SNS durable by default; Kinesis replicated | Durable by default | Durable by default | JetStream replication (core NATS is at-most-once) |
| [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter) | Kafka Connect source/sink; Debezium CDC | Shovel (to other brokers), plugins | EventBridge Pipes, DMS CDC, S3 notifications, AppFlow | Logic Apps connectors, Event Grid system topics | Datastream CDC, GCS notifications, Eventarc | Connectors / bridges |
| [Messaging Bridge](catalog/03-messaging-channels.md#messaging-bridge) | MirrorMaker 2, Cluster Linking, Connect source/sink pairs | Shovel, Federation | EventBridge cross-account/region buses, Pipes | Auto-forwarding (within namespace), geo-replication | Cross-project subscriptions (verify) | Leaf nodes, superclusters |
| [Message Bus](catalog/03-messaging-channels.md#message-bus) | Kafka + Schema Registry + Connect + naming rules | Exchanges + conventions (NServiceBus/MassTransit on top) | EventBridge bus with `source`/`detail-type` conventions | Namespaces with topics | Pub/Sub + topic schemas | Subject hierarchy + accounts |
| [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) | Consumer group with committed offsets | Durable queue bound per subscriber; Streams named consumers | SNS → SQS queue per subscriber | Subscriptions (durable; `AutoDeleteOnIdle`) | Every subscription is durable | Durable JetStream consumer |

## Message construction

| Pattern | Kafka | RabbitMQ | AWS | Azure Service Bus | GCP Pub/Sub | NATS |
|---|---|---|---|---|---|---|
| [Command Message](catalog/04-message-construction.md#command-message) | `*.commands` topic, single group (fits events better) | Direct/default exchange to named queue; `type` property | SQS queue per service; Step Functions task states | Queue; `Subject` holds command name | Topic + single subscription | Request subjects; work-queue streams |
| [Event Message](catalog/04-message-construction.md#event-message) | Topic keyed by entity | Topic/fanout exchange | EventBridge (`source`, `detail-type`, `detail`); SNS | Topics; Event Grid for push fan-out | Topics | Subjects + JetStream |
| [Request-Reply](catalog/04-message-construction.md#request-reply) | Spring `ReplyingKafkaTemplate` (no native support) | `reply_to` + `correlation_id`; Direct Reply-to | SQS temporary queue client; Step Functions `.waitForTaskToken` | `ReplyTo` + `CorrelationId`, or sessions with `ReplyToSessionId` | Reply topic by convention | `nc.request()` with auto inbox |
| [Return Address](catalog/04-message-construction.md#return-address) | `reply-topic` header (`KafkaHeaders.REPLY_TOPIC`) | `reply_to` | Task token (return address + correlation in one) | `ReplyTo`, `ReplyToSessionId` | Attribute by convention | `reply` subject |
| [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) | Header (`KafkaHeaders.CORRELATION_ID`); key is for partitioning | `correlation_id` | Message attributes; in `detail` for EventBridge | `CorrelationId` (usable in correlation filters) | Attributes | Headers |
| [Message Sequence](catalog/04-message-construction.md#message-sequence) | Same key → same partition + sequence headers | Single queue + headers | SQS FIFO `MessageGroupId`; Kinesis sequence numbers | Sessions + session state | Ordering keys | Object store chunking |
| [Message Expiration](catalog/04-message-construction.md#message-expiration) | None per message; consumer checks timestamp/header | `expiration` property; `x-message-ttl`; expired → DLX | None per message in SQS; EventBridge `MaximumEventAgeInSeconds` | `TimeToLive` + `DeadLetteringOnMessageExpiration` | None per message; consumer checks | Stream `MaxAge`; per-message TTL header in recent versions (verify) |
| [Format Indicator](catalog/04-message-construction.md#format-indicator) | Registry schema ID prefix; `__TypeId__` header (Spring) | `content_type`, `type` | EventBridge `detail-type`, `version`; Glue Schema Registry | `ContentType`, application properties | Topic schema revisions; attributes | Headers |

CloudEvents (extension) gives a portable envelope for most of these fields across Kafka, AMQP, HTTP, NATS, and MQTT bindings; see [Anatomy of a Well-Formed Message](catalog/04-message-construction.md#anatomy-of-a-well-formed-message).

## Routing

| Pattern | Kafka | RabbitMQ | AWS | Azure | GCP | NATS |
|---|---|---|---|---|---|---|
| [Content-Based Router](catalog/05-message-routing.md#content-based-router) | Kafka Streams `split().branch()`, `TopicNameExtractor` | Direct/topic/headers exchange; alternate exchange as default | EventBridge rules; Step Functions `Choice` | Service Bus subscription rules; Logic Apps `Switch` | Subscription filters; Eventarc | Subject routing |
| [Message Filter](catalog/05-message-routing.md#message-filter) | `KStream.filter()`; Connect `Filter` SMT | Bindings (coarse) | SNS filter policies; EventBridge patterns; Pipes filter step | SQL/correlation filters | Subscription filters (immutable) | Wildcards; `FilterSubjects` |
| [Dynamic Router](catalog/05-message-routing.md#dynamic-router) | `GlobalKTable` of rules from a compacted topic | Bindings managed at runtime | Rules created via IaC/API; AppConfig/DynamoDB lookup | Rules edited at runtime | Lookup table in consumer | Subject mapping |
| [Recipient List](catalog/05-message-routing.md#recipient-list) | Write to several topics (transactions for atomicity) | Multiple matching bindings | SNS + per-subscription filter policies; EventBridge rules with multiple targets | Filtered subscriptions | Filtered subscriptions | Multiple subjects |
| [Splitter](catalog/05-message-routing.md#splitter) | `flatMapValues` | Consumer republishes | Step Functions `Map` / Distributed Map; Lambda `SendMessageBatch` | Logic Apps `splitOn`, `For each` | Dataflow | Consumer republishes |
| [Aggregator](catalog/05-message-routing.md#aggregator) | Kafka Streams windowed `aggregate` with RocksDB + changelog | Consumer + DB repository | Step Functions Map/Parallel; DynamoDB conditional updates; Firehose micro-batching | Sessions + session state; Durable Functions fan-in | Dataflow | Consumer + KV |
| [Resequencer](catalog/05-message-routing.md#resequencer) | Prefer partition key; else state store + punctuator | Single Active Consumer per queue | SQS FIFO groups (avoid needing it) | Sessions + deferral | Ordering keys | `MaxAckPending=1` |
| [Composed Message Processor](catalog/05-message-routing.md#composed-message-processor) | Streams branch + join | Consumers + aggregator | Step Functions `Map` containing `Choice` | Durable Functions fan-out/fan-in | Workflows or Dataflow (verify) | Application code |
| [Scatter-Gather](catalog/05-message-routing.md#scatter-gather) | Request topic, reply topic, Streams aggregation; `AggregatingReplyingKafkaTemplate` | Fanout + reply queue | Step Functions `Parallel`/`Map` with timeouts | Durable Functions | Application code | Request with multiple replies on inbox |
| [Routing Slip](catalog/05-message-routing.md#routing-slip) | Header of remaining topics | Header-driven | Itinerary header; Step Functions once branching appears | Header-driven; `To`/`ReplyTo` | Header-driven | Header-driven |
| [Process Manager](catalog/05-message-routing.md#process-manager) | External engine (Temporal, Camunda) | NServiceBus/MassTransit sagas | Step Functions | Durable Functions, Logic Apps | Workflows (verify) | External engine |
| [Message Broker](catalog/05-message-routing.md#message-broker) | Deliberately minimal routing | Exchanges as routing hub | EventBridge central bus | Azure Integration Services | Eventarc | Subject routing |

## Transformation

| Pattern | Kafka | AWS | Azure | GCP | Other |
|---|---|---|---|---|---|
| [Message Translator](catalog/02-messaging-systems.md#message-translator) | Connect SMTs, Streams `mapValues` | EventBridge input transformer, Pipes enrichment, Lambda | Logic Apps Liquid maps | Dataflow | DataWeave (MuleSoft), Bloblang (Redpanda Connect) |
| [Envelope Wrapper](catalog/06-message-transformation.md#envelope-wrapper) | `HoistField`, `InsertHeader`; Debezium `ExtractNewRecordState` unwraps | SNS raw message delivery toggles the envelope; EventBridge event is an envelope | Event Grid CloudEvents schema | Attributes | CloudEvents SDKs |
| [Content Enricher](catalog/06-message-transformation.md#content-enricher) | Streams join with `KTable`/`GlobalKTable` | EventBridge Pipes enrichment step | Stream Analytics reference joins | Dataflow side inputs | Flink temporal joins |
| [Content Filter](catalog/06-message-transformation.md#content-filter) | `ReplaceField` (use `include` for allowlists), `MaskField` | EventBridge `InputPathsMap`/`InputTemplate` | APIM `set-body`, Stream Analytics projection | Single message transforms (verify) | OpenTelemetry Collector processors |
| [Claim Check](catalog/06-message-transformation.md#claim-check) | Large-message SerDes or app-level pointer (tiered storage is not a claim check) | S3 + SQS/SNS Extended Client | Blob Storage + Service Bus or Event Grid `BlobCreated` | GCS + Pub/Sub notifications | JetStream Object Store |
| [Normalizer](catalog/06-message-transformation.md#normalizer) | Per-source connectors + SMTs into one topic | B2B Data Interchange, per-format Lambdas | Integration Account (X12/EDIFACT) | Healthcare API (HL7v2 → FHIR) | Vector, OTel Collector parsers |
| [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) | Registry-governed topics per domain | Glue Schema Registry | Azure Schema Registry | Topic schemas | Apicurio, AsyncAPI, EventCatalog |

## Endpoints

| Pattern | Kafka | RabbitMQ | AWS | Azure Service Bus | GCP Pub/Sub | NATS |
|---|---|---|---|---|---|---|
| [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway) | `KafkaTemplate`, `ReplyingKafkaTemplate` wrapped in a domain port | `RabbitTemplate` wrapped | SDK clients wrapped in a domain port | `ServiceBusSender` wrapped | `Publisher` wrapped | Client wrapped |
| [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) | `transactional.id`, `sendOffsetsToTransaction`, `exactly_once_v2`; readers `read_committed` | `tx.select` (slow); prefer confirms + acks + idempotency | No client transactions; outbox carries the weight | Transactions within one namespace, send-via | No client transactions; exactly-once subscription feature (scope: verify) | Double-ack (`AckSync`) |
| [Polling Consumer](catalog/07-messaging-endpoints.md#polling-consumer) | `poll()`, `max.poll.records`, `pause()`/`resume()` | `basic.get` (inefficient) | `ReceiveMessage` with long polling | Receiver `ReceiveMessagesAsync` | Pull / StreamingPull | Pull consumers (`Fetch`) |
| [Event-Driven Consumer](catalog/07-messaging-endpoints.md#event-driven-consumer) | `@KafkaListener`, Lambda MSK trigger | `basic.consume` + `basic.qos` | Lambda event source mappings, SNS/EventBridge targets | `ServiceBusProcessor`, Functions trigger | Push subscriptions; `subscribe(callback)` | `Subscribe(subject, handler)` |
| [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers) | Group members split partitions (≤ partitions); share groups (verify) | Many consumers per queue; Single Active Consumer for failover | Many pollers; FIFO one in-flight batch per group | Many receivers; sessions pin per session | Many subscribers on one subscription | Queue groups; shared pull consumer |
| [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) | Confluent Parallel Consumer; consumer + executor with pause/resume | Consumer + pool | Poller + bounded pool | Processor + handlers | Subscriber + executor | Consumer + workers |
| [Selective Consumer](catalog/07-messaging-endpoints.md#selective-consumer) | Client-side only (`RecordFilterStrategy`) | Binding-time (topic/headers exchange) | SNS filter policies (attributes or body) | SQL/correlation rule filters | Subscription `filter` | Subject wildcards, `FilterSubjects` |
| [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) | Idempotent producer covers producer retries only; consumer dedup is yours | App-level dedup | Lambda Powertools idempotency (DynamoDB); SQS FIFO dedup window | `RequiresDuplicateDetection` + window | Exactly-once subscription (verify scope) + app dedup | `Nats-Msg-Id` + stream duplicates window |
| [Service Activator](catalog/07-messaging-endpoints.md#service-activator) | Listener delegating to a service | `@RabbitListener` delegating | Lambda handler delegating to a plain service | Function trigger delegating | Cloud Run push handler | Handler delegating |

## System management

| Pattern | Kafka | RabbitMQ | AWS | Azure | GCP | Frameworks |
|---|---|---|---|---|---|---|
| [Control Bus](catalog/08-system-management.md#control-bus) | Connect REST pause/resume; compacted config topics | Management HTTP API, `rabbitmqctl` | `UpdateEventSourceMapping`, AppConfig, enable/disable rules | App Configuration | Runtime config services | Camel `controlbus`; Spring Integration control bus (named commands); Spring Cloud Bus |
| [Detour](catalog/08-system-management.md#detour) | Branch keyed on a broadcast config stream | Binding switch | EventBridge rule toggle; AppConfig flag | Flag in consumer | Flag in consumer | Camel `choice` on a control bean |
| [Wire Tap](catalog/08-system-management.md#wire-tap) | New consumer group (zero impact) | Extra bound queue; firehose tracer (expensive) | Extra SNS subscription or EventBridge target | Extra subscription | Extra subscription | Camel `wireTap`; Spring Integration `wireTap` |
| [Message History](catalog/08-system-management.md#message-history) | Trace context in headers (OTel) | Trace context in properties | X-Ray `AWSTraceHeader` | `Diagnostic-Id` | Attributes | `@EnableMessageHistory`; Camel message history |
| [Message Store](catalog/08-system-management.md#message-store) | The log itself; Connect sinks to S3/GCS | Tap to store | EventBridge archive/replay; Firehose to S3 | Event Hubs Capture | Retention + seek; BigQuery subscriptions | Spring `MessageStore` (working store, not archive) |
| [Smart Proxy](catalog/08-system-management.md#smart-proxy) | Rewrite reply-topic header | Rewrite `reply_to` (careful with Direct Reply-to) | API Gateway (sync) | APIM (sync) | API gateway (sync) | Camel/Spring routes; meshes for sync protocols |
| [Test Message](catalog/08-system-management.md#test-message) | Test keys/header + branch | Test header + separator | CloudWatch Synthetics; rule filtering test attribute | Synthetic probes | Synthetic probes | Camel `dataset` + `mock` |
| [Channel Purger](catalog/08-system-management.md#channel-purger) | Offset reset; `kafka-delete-records` | `purge_queue` | `PurgeQueue` (all-or-nothing) | Receive-and-delete drain; Explorer purge | Seek to now (snapshot first) | Artemis `removeMessages(filter)` |

## Apache Camel and Spring Integration DSL

| Pattern | Apache Camel | Spring Integration (Java DSL unless noted) |
|---|---|---|
| Content-Based Router | `.choice().when(...).to(...).otherwise().to(...)` | `.route(...)`, `.<T,K>route(...)` with channel mappings |
| Message Filter | `.filter(predicate)` | `.filter(...)` with `discardChannel` |
| Dynamic Router (book sense) | `.recipientList(method(registry, "lookup"))` fed by a control route | Router `setChannelMapping()` via control bus |
| Recipient List | `.recipientList(header("recipients")).parallelProcessing()` | `.routeToRecipients(r -> r.recipient(...))` |
| Splitter | `.split(body()).streaming()`; `.tokenize("\n", 1000)` | `.split()` (sets correlation, sequence number, size) |
| Aggregator | `.aggregate(expr, strategy).aggregationRepository(...).completionSize(...).completionTimeout(...)` | `.aggregate(...)` with `MessageGroupStore`, `groupTimeout`, `sendPartialResultOnExpiry` |
| Resequencer | `.resequence(header("seq")).batch()` / `.stream()` | `.resequence()` |
| Composed Message Processor | `.split(body(), strategy).choice()...` | `.split()` → `.route()` → `.aggregate()` |
| Scatter-Gather | `.multicast(strategy).parallelProcessing().timeout(...)` | `.scatterGather(...)` with `gatherTimeout` |
| Routing Slip | `.routingSlip(header("itinerary"))` | `ROUTING_SLIP` header via `.enrichHeaders(...)` |
| Process Manager | `.saga()` with compensating routes (or an external engine) | External engine; state machine |
| Message Translator | `.transform()`, `.marshal()`/`.unmarshal()`, `xslt:` | `.transform(...)` |
| Content Enricher | `.enrich(uri, strategy)`, `.pollEnrich(...)` | `.enrich(...)`, `.enrichHeaders(...)` |
| Claim Check | `.claimCheck(Push/Pop/Get/Set)` (in-memory, exchange-scoped) | `.claimCheckIn(store)`, `.claimCheckOut(store)` (durable if the store is) |
| Messaging Gateway | `ProducerTemplate`, `@Produce` proxies | `@MessagingGateway` |
| Service Activator | `.bean(Service.class, "method")` | `@ServiceActivator`, `.handle(...)` |
| Idempotent Receiver | `.idempotentConsumer(expr, repo)` | `@IdempotentReceiver` with `MetadataStoreSelector` |
| Dead Letter Channel | `errorHandler(deadLetterChannel(uri).maximumRedeliveries(n).useExponentialBackOff())` | Error channel + retry advice + recoverer |
| Transactional Client | `.transacted()` | Transaction manager on the poller or listener container |
| Message Dispatcher | `.threads(...)`, `.loadBalance()` | `ExecutorChannel` |
| Wire Tap | `.wireTap(uri)` | `.wireTap(channel)` |
| Control Bus | `controlbus:` component | Control bus endpoint (named commands in newer versions) |
| Message History | Message history (on by default in many versions) | `@EnableMessageHistory` |

## Limits and windows to verify

Values below are what the catalog states. They are version- and tier-dependent; confirm in current vendor documentation before quoting them as fact.

| Item | Catalog value | Note |
|---|---|---|
| SQS maximum message size | 1 MiB including attributes, as of October 2026 (raised from 256 KiB in August 2025) | Verified against AWS documentation in October 2026; verify current limits |
| SNS maximum message size | 256 KiB by default; a topic can opt in to up to 1 MiB with the `MaximumMessageSize` attribute (since September 2026). Above 256 KiB the topic accepts only SQS, Lambda and Data Firehose subscriptions, at most 100 | Verified against AWS documentation in October 2026; in SNS-to-SQS fan-out the topic's setting is the effective limit |
| Kafka default max message size | About 1 MB (`max.message.bytes` / `message.max.bytes`) | Configurable; raising it has cluster-wide costs |
| Azure Service Bus message size | 256 KB Standard; up to 100 MB Premium | Tier-dependent |
| GCP Pub/Sub message size | 10 MB | Verify |
| NATS default max payload | 1 MB | Configurable |
| SQS FIFO dedup window | 5 minutes | Producer resends only |
| SQS retention maximum | 14 days | Also caps DLQ retention |
| SQS long-poll wait / batch size | ≤ 20 s / ≤ 10 messages | Verify |
| Pub/Sub unacked retention / topic retention | 7 days default / up to 31 days | Verify |
| EventBridge retry window / targets per rule | Up to 24 hours / up to five targets | Verify |
| SQS `PurgeQueue` | Once per 60 s per queue; up to 60 s to complete | Verify |
| Kafka idempotent producer default | On by default since Kafka 3.0 | Verify for client library in use |
| Kafka share groups (KIP-932) | Kafka 4.x | Maturity and availability vary by version and vendor |
