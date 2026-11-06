# Design workflow

A step-by-step procedure for designing a new integration or messaging feature with the pattern language. It ends with a worked mini-example and a fill-in template. Scale it: a single background-job queue needs steps 1, 3, 5, and 6 only; a multi-team event backbone needs all of them.

## Contents

- [Step 0: Decide whether messaging is warranted](#step-0-decide-whether-messaging-is-warranted)
- [Step 1: Inventory interactions](#step-1-inventory-interactions)
- [Step 2: Choose a style per interaction](#step-2-choose-a-style-per-interaction)
- [Step 3: Name message intents and owners](#step-3-name-message-intents-and-owners)
- [Step 4: Design channels](#step-4-design-channels)
- [Step 5: Design endpoints](#step-5-design-endpoints)
- [Step 6: Design failure paths](#step-6-design-failure-paths)
- [Step 7: Add routing and transformation](#step-7-add-routing-and-transformation)
- [Step 8: Correlation, observability, operations](#step-8-correlation-observability-operations)
- [Step 9: Map to the platform](#step-9-map-to-the-platform)
- [Step 10: Draw, state tradeoffs, and stop](#step-10-draw-state-tradeoffs-and-stop)
- [Worked mini-example: returns and refunds](#worked-mini-example-returns-and-refunds)
- [Fill-in template](#fill-in-template)

## Step 0: Decide whether messaging is warranted

Answer three questions before drawing a single channel.

| Question | If "no" |
|---|---|
| Do two or more independently deployed applications exchange data or behavior? | Single deployable: use function calls and one database. Stop. |
| Is any interaction deferrable, fan-out, load-leveling, or availability-decoupling? | All interactions are synchronous decisions: use RPC with timeouts, retries on idempotent calls, circuit breakers. |
| Is the team prepared to operate a broker (DLQs, lag alerts, schema governance)? | Prefer a managed service (SQS, Pub/Sub, Service Bus, EventBridge) or postpone. |

If the answer to the first question is "no", say so and recommend the simpler design. Restraint is a valid design output. See [When the other styles are still the right call](catalog/01-integration-styles.md#when-the-other-styles-are-still-the-right-call).

## Step 1: Inventory interactions

List every interaction as a row. One row per "A needs something from B" or "A tells others about X".

| Field | Example |
|---|---|
| Initiator → target(s) | Returns service → Payments, Warehouse, Notifications |
| What crosses | Refund instruction; return-received fact |
| Needs answer before continuing? | No (customer sees "refund pending") |
| Latency budget | Minutes acceptable |
| Volume / burst / payload size | 2k/day, 10x on post-holiday peak, < 4 KB |
| Ordering need | Per return: received before inspected before refunded |
| Duplicate tolerance | None for refunds; harmless for emails if deduped |
| Loss tolerance | None |
| Can target change code? | Payments yes; warehouse WMS no (only REST API) |

## Step 2: Choose a style per interaction

| Interaction looks like | Style | Notes |
|---|---|---|
| Caller blocks on a decision (authorize, validate, price) | [Remote Procedure Invocation](catalog/01-integration-styles.md#remote-procedure-invocation) | Deadline, retries only for idempotent calls, idempotency keys on mutations |
| State change others react to | [Messaging](catalog/01-integration-styles.md#messaging) with events | Outbox at the publisher |
| Deferrable work for one owner | [Messaging](catalog/01-integration-styles.md#messaging) with commands | Point-to-point, competing consumers |
| Bulk or regulated data | [File Transfer](catalog/01-integration-styles.md#file-transfer) | Atomic publish, idempotent import, missing-file alerts |
| Same context, same team | [Shared Database](catalog/01-integration-styles.md#shared-database) | Single writer per table |

## Step 3: Name message intents and owners

For each messaging interaction, fill in:

- **Intent**: [Command Message](catalog/04-message-construction.md#command-message) (imperative, one owner), [Event Message](catalog/04-message-construction.md#event-message) (past tense, one publisher, any subscribers), or [Document Message](catalog/04-message-construction.md#document-message) (data, receiver decides).
- **Name**: `IssueRefund` (command), `ReturnReceived` (event), `ReturnDocument` (document).
- **Owner**: the single service that handles the command or publishes the event.
- **Payload thickness**: for events, decide notification (IDs only) versus event-carried state transfer *(extension, Fowler's term)*. Default: fat enough to act on, thin enough to stay stable.
- **Reply needed?**: if yes, add [Request-Reply](catalog/04-message-construction.md#request-reply), [Return Address](catalog/04-message-construction.md#return-address), [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier), and a timeout. Often a follow-up event (`RefundIssued`) is better than a reply.
- **Perishable?**: if the message is worthless after a deadline, add [Message Expiration](catalog/04-message-construction.md#message-expiration).

Test: if the publisher of an "event" would be upset that nobody acted on it, it is a command.

## Step 4: Design channels

Run this checklist per channel (full version: [Channel Design Checklist](catalog/03-messaging-channels.md#channel-design-checklist)).

1. **Semantic**: [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) for commands and jobs; [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) for events.
2. **Content**: [Datatype Channel](catalog/03-messaging-channels.md#datatype-channel) per schema family with distinct consumers; or one channel per entity stream with a [Format Indicator](catalog/04-message-construction.md#format-indicator) type header when cross-type order matters.
3. **Key**: the partition, message-group, session, or ordering key (usually the aggregate ID). Parallelism equals active keys.
4. **Durability**: [Guaranteed Delivery](catalog/03-messaging-channels.md#guaranteed-delivery) for business data (producer confirms, replicated storage, ack after processing); non-durable only for ephemeral signals.
5. **Subscriptions**: one [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) per consuming service, instances competing within it.
6. **Retention**: queues short (sized to the longest plausible outage); event logs as notification stream (days) or system of record (long or compacted); DLQs longer than the source.
7. **Naming**: `<domain>.<entity>.<event-or-purpose>[.v<major>]`; suffixes `.dlq`, `.invalid`, `.retry.<delay>`, `.replies`; environment in the cluster or namespace, not the name.
8. **Ownership and ACLs**: one owning team, documented schema, known consumers; restrict who may consume command channels.
9. **Created by infrastructure as code**: never auto-created on first publish.

## Step 5: Design endpoints

| Concern | Pattern | Decision to record |
|---|---|---|
| Keep broker APIs out of domain code (send side) | [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway) | Sync or async gateway; how send failures surface |
| Stable wire contract | [Messaging Mapper](catalog/07-messaging-endpoints.md#messaging-mapper) | Contract-first schema; which fields go to headers |
| State change plus publish | [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) | Outbox table + relay (CDC or poller) *(outbox is an extension)* |
| Receive style | [Polling Consumer](catalog/07-messaging-endpoints.md#polling-consumer) / [Event-Driven Consumer](catalog/07-messaging-endpoints.md#event-driven-consumer) | Prefetch or max in-flight; long polling |
| Throughput | [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers) | Instance count bounded by downstream capacity and partitions |
| Per-key order with parallelism inside one consumer | [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) | Offset watermark commit |
| Duplicates | [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) | Natural or synthetic key; dedup store in the same transaction (inbox); window |
| Invoke the service | [Service Activator](catalog/07-messaging-endpoints.md#service-activator) | Exception classification: transient → retry, permanent → DLQ or error reply |

Acknowledge or commit only after the business transaction (including the inbox row) commits.

## Step 6: Design failure paths

For every consuming endpoint, specify:

| Item | Default to propose |
|---|---|
| Immediate retries | 2-3 in-process with jittered backoff, transient errors only |
| Delayed retries | Retry channels (`.retry.1m`, `.retry.10m`) or broker-native delayed redelivery |
| Max delivery count | Finite (for example 5), then [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) |
| Unparseable / schema violation | [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) immediately, no retry |
| Business rejection | Reply or event (`RefundRejected`), never a quarantine channel |
| Ordered key with a dead-lettered message | Park subsequent messages for that key, or halt the partition and page |
| Perishable messages | [Message Expiration](catalog/04-message-construction.md#message-expiration) checked by broker and consumer; expired to DLQ or counted |
| Context on parked messages | Original channel, offset or ID, error class and message, attempt count, first/last failure time, trace ID |
| Alerting | Any non-zero DLQ/invalid depth for money paths; age of oldest message on source |
| Redrive | Documented tool, rate-limited, after the cause is fixed; receivers idempotent |
| Compensation | For multi-step flows, the undo command per step, idempotent and retryable |

## Step 7: Add routing and transformation

Use [pattern-selector.md](pattern-selector.md) sections 4 and 5. Apply in this order of preference:

1. Broker-native routing (exchange bindings, subscription filters, EventBridge rules) over custom routers.
2. Stateless routers ([Content-Based Router](catalog/05-message-routing.md#content-based-router), [Recipient List](catalog/05-message-routing.md#recipient-list), [Message Filter](catalog/05-message-routing.md#message-filter)) with a default branch.
3. Stateful patterns only when required ([Aggregator](catalog/05-message-routing.md#aggregator), [Resequencer](catalog/05-message-routing.md#resequencer), [Process Manager](catalog/05-message-routing.md#process-manager)), each with a durable store, a timeout, and a late-arrival policy.
4. Translate once at the edge ([Message Translator](catalog/02-messaging-systems.md#message-translator), anti-corruption layer *(DDD extension)*); add [Normalizer](catalog/06-message-transformation.md#normalizer) for many inbound formats; scope any [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) to the bounded context.
5. [Claim Check](catalog/06-message-transformation.md#claim-check) for large or sensitive payloads; [Content Filter](catalog/06-message-transformation.md#content-filter) (allowlist) at partner or analytics egress; [Content Enricher](catalog/06-message-transformation.md#content-enricher) only when consumers cannot reasonably get the data otherwise.

Choreography or orchestration: start with events for independent reactions; introduce a Process Manager once a compensation path or more than three or four coordinated steps exist. See [Orchestration vs. Choreography](catalog/05-message-routing.md#orchestration-vs-choreography).

## Step 8: Correlation, observability, operations

- Envelope: `messageId` (generated once, persisted with the outbox row), `correlationId`, `causationId`, `type`, `schemaVersion`, `occurredAt`, `traceparent`; `replyTo` and `expiresAt` where relevant. Reference: [Anatomy of a Well-Formed Message](catalog/04-message-construction.md#anatomy-of-a-well-formed-message).
- Propagate IDs and trace context in shared producer and consumer middleware, never by hand in handlers.
- Metrics: consumer lag in time or age of oldest message, DLQ depth, duplicates detected, per-route counts, aggregator open groups and timeouts.
- Audit: [Wire Tap](catalog/08-system-management.md#wire-tap) to a [Message Store](catalog/08-system-management.md#message-store) if regulators or disputes need it (filter PII first).
- Runtime control: [Control Bus](catalog/08-system-management.md#control-bus) equivalents for pause/resume, [Detour](catalog/08-system-management.md#detour) for switchable validation, [Test Message](catalog/08-system-management.md#test-message) canaries on critical paths.

## Step 9: Map to the platform

Use [platform-mapping.md](platform-mapping.md). For each pattern, name the concrete construct (topic, queue, exchange, subscription, rule, state machine) and note any semantic gap (no broker DLQ on Kafka, no per-message TTL on SQS, no broker-side selectors on Kafka). Mark every size limit, retention maximum, and dedup window as "verify current documentation".

## Step 10: Draw, state tradeoffs, and stop

- Draw the flow with pattern names on every node and edge, using [message-flow-notation.md](message-flow-notation.md).
- List what each pattern costs (hop, component, state, governance) and what it buys.
- List alternatives you rejected and why.
- Stop at the smallest correct design. Do not add a Message Bus, Canonical Data Model, or Message Broker unless the inventory in step 1 shows the scale that pays for them.

## Worked mini-example: returns and refunds

**Brief.** An e-commerce company adds returns. The Returns service records a return request. When the warehouse confirms receipt and inspection, Payments must refund, and the customer must be notified. The warehouse WMS is a vendor product with a REST API and webhooks. Refunds must never be duplicated. Platform: AWS.

**Interactions and styles.**

| Interaction | Style | Intent |
|---|---|---|
| Customer submits return (UI waits for confirmation number) | RPC | n/a |
| Returns tells world a return was requested | Messaging | Event `ReturnRequested` |
| WMS reports inspection result (webhook) | Messaging via Channel Adapter | Event `ReturnInspected` |
| Returns asks Payments to refund | Messaging | Command `IssueRefund` |
| Payments reports outcome | Messaging | Event `RefundIssued` / `RefundRejected` |
| Notify customer | Messaging | Subscriber to events |

**Flow.**

```mermaid
flowchart LR
  UI[Storefront] -->|"RPC: POST /returns"| RS[Returns service<br/>Transactional Client: outbox]
  RS -->|"Event Message ReturnRequested"| T1{{returns.events<br/>Publish-Subscribe Channel<br/>key=returnId}}
  WMS[WMS webhook] --> CA[Channel Adapter<br/>Message Translator]
  CA -->|"Event Message ReturnInspected"| T1
  T1 --> RS2[Returns: Durable Subscriber<br/>Idempotent Receiver]
  RS2 -->|"Command Message IssueRefund<br/>via outbox"| Q1[(payments.commands<br/>Point-to-Point Channel)]
  Q1 --> PAY[Payments: Competing Consumers<br/>Idempotent Receiver key=returnId<br/>Service Activator]
  PAY -->|"Event Message RefundIssued / RefundRejected"| T2{{payments.events}}
  T2 --> RS2
  T1 --> N[Notifications: Durable Subscriber<br/>Idempotent Receiver]
  T2 --> N
  Q1 -. "max 5 deliveries" .-> DLQ[(payments.commands.dlq<br/>Dead Letter Channel)]
  CA -. "unparseable" .-> INV[(returns.invalid<br/>Invalid Message Channel)]
```

**Key decisions.**

- Returns acts as a small choreography participant: two steps and no compensation, so no Process Manager. If partial refunds, restocking fees, and carrier claims arrive later, promote it to a Process Manager (Step Functions or Temporal).
- `IssueRefund` is a command with one owner; Payments dedups on `returnId` in the same transaction as the ledger entry and passes `Idempotency-Key: returnId` to the PSP.
- All return lifecycle events share `returns.events` keyed by `returnId` (Format Indicator in the type header), so per-return order holds.
- AWS mapping: outbox relayed by a poller or DynamoDB Streams to SNS FIFO → SQS FIFO per subscriber (message group = `returnId`); `payments.commands` is an SQS FIFO queue with redrive policy; webhook adapter is API Gateway + Lambda. FIFO throughput quotas and dedup window: verify current documentation.

**Costs accepted.** Outbox table and relay per service; FIFO throughput ceilings; two extra channels to monitor; eventual consistency in the UI ("refund pending").

## Fill-in template

```
## Context and assumptions
- Systems involved:
- Constraints (platform, team, compliance):
- Assumptions made (state them so the user can correct):

## Interaction inventory
| Initiator → target | Style | Intent + name | Owner | Needs reply? | Order key | Dup/loss tolerance |
|---|---|---|---|---|---|---|

## Integration flow
<mermaid or text diagram, every node and edge labelled with a pattern name>

## Patterns used
| Pattern | Where | Why | Cost |
|---|---|---|---|

## Channels
| Channel | P2P / Pub-Sub | Message types | Key | Durability | Retention | DLQ / invalid | Owner |
|---|---|---|---|---|---|---|---|

## Endpoints
| Endpoint | Receive style | Concurrency | Idempotency key + store | Ack point | Outbox? |
|---|---|---|---|---|---|

## Failure handling
- Retry policy:
- Dead Letter Channel / Invalid Message Channel:
- Expiration:
- Ordered-key failure policy:
- Compensation:
- Redrive procedure:

## Correlation and observability
- Envelope fields:
- Propagation mechanism:
- Alerts:
- Audit / replay:

## Platform mapping
| Pattern | Construct | Semantic gaps | Limits to verify |
|---|---|---|---|

## Tradeoffs and rejected alternatives

## Open questions
```
