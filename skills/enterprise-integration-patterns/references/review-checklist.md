# Review checklist

Checklists for reviewing messaging code, broker and cloud configuration, design documents, and architectures. Each item has a severity, the pattern it protects, and what to look for. The second half lists concrete detection signals per language and config format.

Severity definitions:

- **Critical**: data loss, duplicate business effects (money, stock, notifications), corruption, or a security hole under ordinary failures (crash, redelivery, deploy, rebalance).
- **Major**: correctness or availability degrades under load, partial outage, or schema change; or an operability gap that turns an incident into loss.
- **Minor**: observability, maintainability, naming, or cost, with no correctness impact.

Severity can move with context: a missing idempotency check on a cache-invalidation consumer is Minor; on a refund consumer it is Critical. State the context that sets the severity.

## Contents

- [How to run a review](#how-to-run-a-review)
- [Code and endpoint checklist](#code-and-endpoint-checklist)
- [Design document and architecture checklist](#design-document-and-architecture-checklist)
- [Detection signals: TypeScript and JavaScript](#detection-signals-typescript-and-javascript)
- [Detection signals: Rust](#detection-signals-rust)
- [Detection signals: Java and Kotlin](#detection-signals-java-and-kotlin)
- [Detection signals: Python](#detection-signals-python)
- [Detection signals: Go](#detection-signals-go)
- [Detection signals: configuration and infrastructure](#detection-signals-configuration-and-infrastructure)
- [Language-independent grep starters](#language-independent-grep-starters)

## How to run a review

1. Identify every producer, consumer, and channel in the material. Note the broker and client library.
2. For each consumer, trace one message: receive → validate → side effects → state commit → ack/commit → publish follow-ups. Mark where a crash at each arrow would leave the system.
3. Run the eight classic checks (SKILL.md, REVIEW mode) first, then the full lists below.
4. For each finding, write a concrete failure scenario ("worker crashes after `send()` but before `COMMIT`: the event exists, the order does not").
5. Name the missing or misapplied pattern and give a specific fix.
6. Separate confirmed findings from things you cannot see (broker config not shown, retry policy defined elsewhere). Ask about those instead of asserting.

## Code and endpoint checklist

### Producers and transactions

| # | Check | Severity | Pattern |
|---|---|---|---|
| P1 | No DB commit followed by a publish (or publish followed by commit) without an outbox, CDC, or a transaction spanning both | Critical | [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) |
| P2 | Message IDs generated once and persisted with the outbox row, reused on retry | Major (Critical for money) | [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) |
| P3 | Publisher confirms / `acks=all` / persistent delivery for business data; send errors not swallowed | Critical | [Guaranteed Delivery](catalog/03-messaging-channels.md#guaranteed-delivery) |
| P4 | Commands sent to one owning point-to-point channel, not broadcast on a topic | Critical | [Command Message](catalog/04-message-construction.md#command-message) |
| P5 | Partition / group / session key set to the entity whose order matters | Major | [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers) |
| P6 | Payload size bounded; large or sensitive payloads offloaded | Major | [Claim Check](catalog/06-message-transformation.md#claim-check) |
| P7 | Type and schema version in headers; schema registered with a compatibility mode | Major | [Format Indicator](catalog/04-message-construction.md#format-indicator) |
| P8 | No language-native serialization (Java `ObjectMessage`, Python `pickle`) on the wire | Major | [Messaging Mapper](catalog/07-messaging-endpoints.md#messaging-mapper) |
| P9 | Broker APIs confined to gateway/adapter classes, not spread through domain code | Minor | [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway) |

### Consumers and acknowledgement

| # | Check | Severity | Pattern |
|---|---|---|---|
| C1 | Ack/commit happens after the business state change commits, not before; no auto-ack/auto-commit with async work | Critical | [Message Endpoint](catalog/02-messaging-systems.md#message-endpoint) |
| C2 | Handler is idempotent: natural key, upsert, version guard, or dedup record committed in the same transaction | Critical (for side effects) | [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) |
| C3 | Dedup store not checked-then-written outside the business transaction (TOCTOU, crash window) | Critical | [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) |
| C4 | External side effects (PSP, email, partner API) carry an idempotency key or sit behind their own outbox | Critical | [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) |
| C5 | Finite max delivery count and a Dead Letter Channel; no requeue-forever on exception | Critical | [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) |
| C6 | Retries bounded, with backoff and jitter; only transient errors retried | Major | [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) |
| C7 | Deserialization and schema failures go to an Invalid Message Channel (or tagged DLQ) without retry | Major | [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) |
| C8 | Business rejections produce a reply or event, not an exception that dead-letters | Major | [Command Message](catalog/04-message-construction.md#command-message) |
| C9 | Lease / visibility timeout / ack deadline / `max.poll.interval.ms` exceed p99 processing time; long work extends the lease | Critical | [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) |
| C10 | Prefetch / max in-flight / flow control set and bounded | Major | [Event-Driven Consumer](catalog/07-messaging-endpoints.md#event-driven-consumer) |
| C11 | No per-message `spawn`/`Promise.all` that breaks per-key order or acks before work completes | Critical | [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) |
| C12 | Exceptions not swallowed with a log line and an ack | Critical | [Service Activator](catalog/07-messaging-endpoints.md#service-activator) |
| C13 | Ordered streams: a dead-lettered message parks or halts its key rather than letting successors through | Major | [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) |
| C14 | Perishable messages checked against `expiresAt` on receipt | Major | [Message Expiration](catalog/04-message-construction.md#message-expiration) |
| C15 | Consumer group / subscription name is stable per service, not random per instance | Critical | [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) |
| C16 | Handler is a thin Service Activator over a plain service; business logic testable without a broker | Minor | [Service Activator](catalog/07-messaging-endpoints.md#service-activator) |

### Request-reply and correlation

| # | Check | Severity | Pattern |
|---|---|---|---|
| R1 | Every message has a unique ID; replies carry a Correlation Identifier copied from the request ID (not a business key) | Major | [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) |
| R2 | Every request has a timeout and a defined behavior on expiry; request TTL equals the requestor's timeout | Major | [Request-Reply](catalog/04-message-construction.md#request-reply) |
| R3 | Late or unknown-correlation replies are logged and dropped or reconciled, never thrown | Major | [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) |
| R4 | Pending-request maps evict on timeout | Major | [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) |
| R5 | Replies land on the instance holding the pending state (per-instance reply queue or session) | Major | [Return Address](catalog/04-message-construction.md#return-address) |
| R6 | No request-reply inside a single broker transaction (request not sent until commit) | Critical | [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) |
| R7 | Return addresses, recipient lists, and routing slips from messages validated against an allowlist | Critical (security) | [Return Address](catalog/04-message-construction.md#return-address) |
| R8 | Correlation, causation, and `traceparent` propagated by middleware, not per handler | Minor | [Message History](catalog/08-system-management.md#message-history) |

### Routing, transformation, and stateful components

| # | Check | Severity | Pattern |
|---|---|---|---|
| S1 | Routers have a default branch to an observable channel; predicates are exclusive and tested | Major | [Content-Based Router](catalog/05-message-routing.md#content-based-router) |
| S2 | Filters ack what they drop and count it | Major | [Message Filter](catalog/05-message-routing.md#message-filter) |
| S3 | Aggregators: persistent repository, completion condition plus timeout, dedup by `(correlationId, sequence)`, closed-group tracking | Critical | [Aggregator](catalog/05-message-routing.md#aggregator) |
| S4 | Resequencers: scoped per key, gap timeout, bounded buffer, persisted next-expected | Major | [Resequencer](catalog/05-message-routing.md#resequencer) |
| S5 | Splitters stamp correlation ID, index, and size (or last flag); stream large inputs | Major | [Splitter](catalog/05-message-routing.md#splitter) |
| S6 | Recipient List fan-out is idempotent per leg or checkpointed | Major | [Recipient List](catalog/05-message-routing.md#recipient-list) |
| S7 | Process Manager: correlation on every reply, durable timers, idempotent compensations, per-instance concurrency control, versioning plan | Critical | [Process Manager](catalog/05-message-routing.md#process-manager) |
| S8 | Translators have golden-file tests; dropped fields are explicit | Minor | [Message Translator](catalog/02-messaging-systems.md#message-translator) |
| S9 | Content Filters at privacy boundaries use allowlists | Major | [Content Filter](catalog/06-message-transformation.md#content-filter) |
| S10 | Claim Check: store-then-send; blob TTL ≥ retention + DLQ + replay; no delete-on-consume with fan-out; no long-lived presigned URLs in messages | Major | [Claim Check](catalog/06-message-transformation.md#claim-check) |
| S11 | Enricher lookups cached or joined locally; event-time correctness considered | Major | [Content Enricher](catalog/06-message-transformation.md#content-enricher) |

## Design document and architecture checklist

| # | Check | Severity | Pattern |
|---|---|---|---|
| D1 | Each interaction's style justified: RPC only where the caller must wait | Major | [Comparing the Four Styles](catalog/01-integration-styles.md#comparing-the-four-styles) |
| D2 | No synchronous call chains deeper than two or three hops for one user request; availability math considered | Major | [Remote Procedure Invocation](catalog/01-integration-styles.md#remote-procedure-invocation) |
| D3 | Fire-and-forget work and fan-out to known consumers are not done as sequential RPC | Major | [Messaging](catalog/01-integration-styles.md#messaging) |
| D4 | No database shared across team or service boundaries; no polling another team's tables | Major | [Shared Database](catalog/01-integration-styles.md#shared-database) |
| D5 | Every message type has an intent, an owner, and a schema | Major | [Message](catalog/02-messaging-systems.md#message) |
| D6 | Delivery guarantee stated per flow, with the mechanism for effectively-once effects | Critical | [Delivery Semantics in Practice](catalog/07-messaging-endpoints.md#delivery-semantics-in-practice) |
| D7 | Ordering requirements stated per entity, and the key that delivers them | Major | [Channel Design Checklist](catalog/03-messaging-channels.md#channel-design-checklist) |
| D8 | Failure paths: DLQ, invalid channel, redrive, compensation, alerting are in the design, not deferred | Major | [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) |
| D9 | Multi-step flows with compensation have a visible owner (Process Manager) or an explicit choreography map with correlation | Major | [Orchestration vs. Choreography](catalog/05-message-routing.md#orchestration-vs-choreography) |
| D10 | Hidden workflows: event chains where the business outcome depends on the full chain | Major | [Event Message](catalog/04-message-construction.md#event-message) |
| D11 | Central hub accumulating business logic (smart ESB) | Major | [Message Broker](catalog/05-message-routing.md#message-broker) |
| D12 | Canonical model scope: bounded context, owner, extension mechanism | Major | [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) |
| D13 | Schema evolution policy: compatibility mode (transitive for replayed topics), breaking-change process | Major | [Schema Evolution and Translation Today](catalog/06-message-transformation.md#schema-evolution-and-translation-today) |
| D14 | Retention ≥ maximum tolerated consumer outage; DLQ retention > source retention | Major | [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) |
| D15 | Observability: lag-in-time alerts, DLQ alerts, trace propagation across every hop including bridges | Major | [From System Management to Modern Observability](catalog/08-system-management.md#from-system-management-to-modern-observability) |
| D16 | Control plane separate and authenticated | Major | [Control Bus](catalog/08-system-management.md#control-bus) |
| D17 | Copies (taps, stores, DLQs) governed for PII and retention | Major | [Message Store](catalog/08-system-management.md#message-store) |
| D18 | Scale proportionate: no bus, broker, or CDM for a handful of services | Minor | [Message Bus](catalog/03-messaging-channels.md#message-bus) |

## Detection signals: TypeScript and JavaScript

| Look for | Likely finding |
|---|---|
| `await tx.commit()` / `prisma.$transaction(...)` / `await repo.save(...)` followed by `producer.send(` / `sns.send(new PublishCommand` / `channel.publish(` | P1 dual write |
| kafkajs `consumer.run({ eachMessage })` with default `autoCommit` and work handed to an un-awaited promise | C1, C11 |
| `Promise.all(messages.map(handle))` or `eachBatch` processing in parallel without key grouping | C11 ordering |
| amqplib `channel.consume(q, fn, { noAck: true })` | C1 at-most-once |
| amqplib `channel.nack(msg, false, true)` in a catch with no attempt counter or DLX | C5 poison loop |
| No `channel.prefetch(` before `consume` | C10 |
| `ReceiveMessageCommand` without `VisibilityTimeout`/`WaitTimeSeconds`; `DeleteMessageCommand` before the handler finishes | C9, C1 |
| SQS Lambda handler throwing on one record without returning `batchItemFailures` | Whole batch redelivered; C2 |
| `@azure/service-bus` `receiveMode: "receiveAndDelete"` | C1 |
| `catch (e) { console.error(e) }` then ack / return | C12 |
| `while (true)` / recursive `retry()` / `setTimeout(retry, ...)` without max attempts | C6 |
| `crypto.randomUUID()` called inside a retry loop or at send time instead of at outbox insert | P2 |
| Reply handler: `pending.get(id)!.resolve(...)` with no missing-entry branch; `Map` without eviction | R3, R4 |
| `correlationId: order.id` | R1 business key as correlation |
| `JSON.parse(msg.value)` without try/catch routing to an invalid channel | C7 |
| nats.js JetStream `js.publish(subject, data)` with no `msgID` option where dedup is expected | P2 |

## Detection signals: Rust

| Look for | Likely finding |
|---|---|
| `tx.commit().await?;` followed by `producer.send(` / `channel.basic_publish(` / `client.send_message()` | P1 dual write |
| rdkafka `ClientConfig` without `"enable.auto.commit", "false"` while processing asynchronously | C1 (auto-commit is the librdkafka default) |
| `consumer.commit_message(&m, CommitMode::Async)` before the DB write | C1 |
| `tokio::spawn(async move { handle(m).await })` then immediate commit/ack | C1, C11 |
| `loop { match handle(&m).await { Err(_) => continue, ... } }` or retry without attempt cap | C6, C5 |
| `.unwrap()` / `.expect()` on deserialization inside the consume loop | C7 (crash loop on poison) |
| lapin `BasicConsumeOptions { no_ack: true, .. }` | C1 |
| lapin `basic_nack(.. BasicNackOptions { requeue: true, .. })` with no delivery-count check | C5 |
| No `basic_qos(prefetch_count, ..)` before `basic_consume` | C10 |
| `INSERT INTO` side-effect table without `ON CONFLICT` or unique key on the message/business ID | C2 |
| `Uuid::new_v4()` generated at send time on each retry | P2 |
| async-nats `client.request(subject, payload)` without timeout handling or with an unbounded `HashMap` of pending replies | R2, R4 |
| `serde_json::from_slice::<T>(&payload)?` with `?` propagating into the consumer loop | C7, C12 |

## Detection signals: Java and Kotlin

| Look for | Likely finding |
|---|---|
| `@Transactional` method calling `repository.save(...)` then `kafkaTemplate.send(...)` / `rabbitTemplate.convertAndSend(...)` | P1 (two resources; even with Kafka transaction synchronization, it is best-effort) |
| `ChainedTransactionManager` | P1 narrowed, not closed; idempotency still required |
| `spring.kafka.consumer.enable-auto-commit=true` with async processing | C1 |
| `FixedBackOff(..., FixedBackOff.UNLIMITED_ATTEMPTS)` or no `DeadLetterPublishingRecoverer` on `DefaultErrorHandler` | C5, C6 |
| No `ErrorHandlingDeserializer` wrapping the value deserializer | C7 (poison record blocks partition) |
| Spring AMQP `default-requeue-rejected: true` (default) with no DLX on the queue | C5 requeue loop |
| `acknowledge-mode: none` (Spring AMQP) / `Session.AUTO_ACKNOWLEDGE` with hand-off to an executor | C1 |
| `CompletableFuture.runAsync(...)` / Kotlin `GlobalScope.launch` / `scope.launch` inside a listener | C1, C11 |
| `ObjectMessage`, `ObjectOutputStream`, Jackson default typing on the wire | P8 |
| `@KafkaListener(groupId = "#{T(java.util.UUID).randomUUID()}")` | C15 |
| `ReplyingKafkaTemplate` / `JmsTemplate.sendAndReceive` without a reply timeout | R2 |
| `isolation.level` unset while producers use transactions | Consumers see aborted records |
| `catch (Exception e) { log.error(...); }` in `@RabbitListener` / `@JmsListener` / `@SqsListener` | C12 |

## Detection signals: Python

| Look for | Likely finding |
|---|---|
| `session.commit()` / `conn.commit()` followed by `producer.produce(` / `sns.publish(` / `channel.basic_publish(` | P1 dual write |
| confluent_kafka `Consumer({...})` without `'enable.auto.commit': False` where work is async or batched; kafka-python `enable_auto_commit=True` | C1 |
| pika `basic_consume(..., auto_ack=True)` | C1 |
| pika `basic_nack(delivery_tag, requeue=True)` in an `except` with no attempt count | C5 |
| No `basic_qos(prefetch_count=...)` | C10 |
| Celery task with `acks_late` unset (early ack), `autoretry_for=(Exception,)` with `max_retries=None` | C1, C6 |
| boto3 `receive_message` without `VisibilityTimeout`/`WaitTimeSeconds`; `delete_message` before processing | C9, C1 |
| `except Exception: pass` / `except Exception as e: logger.exception(e)` followed by ack | C12 |
| `pickle.loads(` / `pickle.dumps(` on message bodies | P8 (and a security issue) |
| `redis.get(key)` then process then `redis.set(key, ...)` for dedup | C3 TOCTOU; use `SET NX` or DB unique constraint in the same transaction |
| `asyncio.create_task(handle(msg))` then `msg.ack()` | C1, C11 |
| `uuid.uuid4()` called at publish time inside a retry loop | P2 |

## Detection signals: Go

| Look for | Likely finding |
|---|---|
| `tx.Commit()` followed by `writer.WriteMessages(` / `producer.Produce(` / `ch.PublishWithContext(` | P1 dual write |
| segmentio/kafka-go `reader.ReadMessage(ctx)` with `GroupID` set (commits automatically) where processing can fail | C1; prefer `FetchMessage` + `CommitMessages` after success |
| sarama `Consumer.Offsets.AutoCommit.Enable` left true with `MarkMessage` before processing | C1 |
| amqp091-go `ch.Consume(q, "", true, ...)` (autoAck true) | C1 |
| `d.Nack(false, true)` without delivery-count or DLX | C5 |
| No `ch.Qos(prefetch, 0, false)` | C10 |
| `go handle(msg)` inside the receive loop followed by commit/ack | C1, C11 |
| `for { if err := process(m); err != nil { continue } }` without attempt cap | C6 |
| `log.Printf("...%v", err)` then `d.Ack(false)` | C12 |
| nats.go `nc.Request(subj, data, timeout)` result ignored on `nats.ErrTimeout` without a defined fallback | R2 |
| JetStream `js.Publish(subj, data)` without `nats.MsgId(id)` where duplicates matter | P2 |
| `map[string]chan Reply` for pending replies without deletion on timeout | R4 |

## Detection signals: configuration and infrastructure

| Look for | Likely finding |
|---|---|
| Terraform `aws_sqs_queue` without `redrive_policy` (or `aws_sqs_queue_redrive_policy`) | C5 |
| DLQ `message_retention_seconds` ≤ source queue's | DLQ messages can expire early because SQS keeps the original enqueue timestamp for retention (verify) |
| `visibility_timeout_seconds` below the consumer's p99 processing time, or below the Lambda timeout multiple AWS recommends for event source mappings (verify current guidance) | C9 |
| `aws_lambda_event_source_mapping` for SQS without `function_response_types = ["ReportBatchItemFailures"]` and with large `batch_size` | Whole-batch retries amplify duplicates |
| EventBridge target without `dead_letter_config` or `retry_policy` | Events dropped after retry window |
| Step Functions `Task` states without `Retry`, `Catch`, or `TimeoutSeconds`/`HeartbeatSeconds` | Unbounded waits, unhandled failures |
| Kafka producer `acks=0` or `acks=1`; topic `min.insync.replicas=1` with RF 3; `unclean.leader.election.enable=true` | P3 possible loss |
| Kafka broker `auto.create.topics.enable=true` | Channels created by typo, no owner |
| Kafka consumer `max.poll.interval.ms` shorter than worst-case batch processing | Rebalance storms, duplicates |
| Kafka transactional producers but consumers on `isolation.level=read_uncommitted` | Aborted records visible |
| RabbitMQ queue declared without `x-dead-letter-exchange`; quorum queue without an explicit `x-delivery-limit` (defaults vary by version; verify) | C5 |
| RabbitMQ durable queue but publishers using non-persistent delivery mode | P3 loss on restart |
| Azure Service Bus `MaxDeliveryCount` very low for transient dependencies, `LockDuration` below processing time, `DeadLetteringOnMessageExpiration=false` for perishable traffic | C6, C9, C14 |
| GCP Pub/Sub subscription without `dead_letter_policy`; `ack_deadline_seconds` below processing time; ordering expected without `enable_message_ordering` | C5, C9, C11 |
| Subscriptions or durable consumers with no active consumers and growing backlog | C15 abandoned subscription |
| Schema registry subject with `NONE` compatibility on a production topic; non-transitive mode on a replayed topic | D13 |
| KEDA/autoscaler scaling on queue depth only, or max replicas above downstream connection limits | Scale to the bottleneck |

## Language-independent grep starters

Use these to locate code worth reading; a hit is a lead, not a finding.

```
commit\(|\.commit\b|save\(|\$transaction        # then look for a publish within a few lines
send\(|publish|produce\(|PublishCommand|basic_publish|WriteMessages
auto.?commit|autoAck|auto_ack|noAck|no_ack|AUTO_ACKNOWLEDGE|receiveAndDelete
requeue|nack|reject|redeliver|maxReceiveCount|MaxDeliver|delivery.?limit|dead.?letter|DLQ|DLT
retry|backoff|UNLIMITED|max_retries=None|while \(true\)|loop \{
VisibilityTimeout|visibility_timeout|LockDuration|ack_deadline|max.poll.interval
correlation|causation|traceparent|replyTo|reply_to|JMSReplyTo
idempot|ON CONFLICT|SET .* NX|attribute_not_exists|processed_messages|inbox|outbox
prefetch|basic_qos|Qos\(|flowControl|maxMessages|MaxConcurrent
spawn|Promise\.all|go func|create_task|runAsync|launch \{
pickle|ObjectMessage|ObjectOutputStream
```
