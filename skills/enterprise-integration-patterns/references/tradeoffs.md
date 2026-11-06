# Tradeoffs

Decision matrices for the choices that come up most often, with "it depends" resolved into explicit criteria. Each section ends with a default and the conditions that override it. Use in DECIDE mode; cite the criteria, not just the verdict.

## Contents

- [1. Integration style](#1-integration-style)
- [2. Point-to-Point vs Publish-Subscribe](#2-point-to-point-vs-publish-subscribe)
- [3. Datatype Channel vs shared channel with Format Indicator](#3-datatype-channel-vs-shared-channel-with-format-indicator)
- [4. Command vs Event vs Document; thin vs fat events](#4-command-vs-event-vs-document-thin-vs-fat-events)
- [5. RPC vs Request-Reply vs command plus follow-up event](#5-rpc-vs-request-reply-vs-command-plus-follow-up-event)
- [6. Orchestration vs choreography vs Routing Slip](#6-orchestration-vs-choreography-vs-routing-slip)
- [7. Which router](#7-which-router)
- [8. Consumer shape](#8-consumer-shape)
- [9. Atomic state change and publish](#9-atomic-state-change-and-publish)
- [10. Idempotency strategy](#10-idempotency-strategy)
- [11. Retry topology](#11-retry-topology)
- [12. Large payloads](#12-large-payloads)
- [13. Translation scope](#13-translation-scope)
- [14. Log-based vs queue-based vs managed event bus](#14-log-based-vs-queue-based-vs-managed-event-bus)
- [15. Observation and control](#15-observation-and-control)

## 1. Integration style

| Criterion | File Transfer | Shared Database | Remote Procedure Invocation | Messaging |
|---|---|---|---|---|
| Temporal coupling | None | None | Both up at once | None |
| Schema coupling | File format only | Total | Interface | Message contract |
| Freshness | Hours | Immediate | Immediate | Sub-second to seconds |
| Failure behavior | Silent (missing file) | Single point of contention | Fragile; ambiguous timeouts | Buffered; retries; DLQ |
| Operating cost | Low | Low | Low to medium | Medium to high (broker, DLQs, schemas) |
| Best at | Bulk, regulated batch | One context's persistence | Decisions the caller waits on | State propagation, deferrable work, fan-out |

Resolve "it depends":

- Caller blocked and cannot proceed without the answer, budget under a few hundred ms → RPC.
- Caller does not need the answer, or more than one party cares → Messaging.
- Volume in GBs per run, or a standard mandates files → File Transfer (with an event on arrival).
- Same team and deployable → Shared Database; across teams → never.

Default: RPC for queries, Messaging for state changes. Catalog: [Comparing the Four Styles](catalog/01-integration-styles.md#comparing-the-four-styles).

## 2. Point-to-Point vs Publish-Subscribe

| Criterion | [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) | [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) |
|---|---|---|
| Who should act | Exactly one owner | Anyone interested |
| Producer knowledge | Knows the owner's channel | Knows nobody |
| Adding a consumer | Not applicable (would compete) | No producer change |
| Typical message | Command, job, request | Event, document broadcast |
| Danger | Used for notifications (only one gets it) | Used for commands (each subscriber executes) |

Rule: the intent decides. Commands → point-to-point. Events → publish-subscribe, with one durable subscription per consuming service whose instances compete inside it. On Kafka, Pub/Sub, Event Hubs, and JetStream the choice is made per subscription, so guard command topics with ACLs. See [Kafka blurs the queue/topic line](catalog/03-messaging-channels.md#kafka-blurs-the-queuetopic-line).

## 3. Datatype Channel vs shared channel with Format Indicator

| Choose a [Datatype Channel](catalog/03-messaging-channels.md#datatype-channel) per type when | Choose one channel + [Format Indicator](catalog/04-message-construction.md#format-indicator) when |
|---|---|
| Types have different consumers | Consumers need most or all types |
| Volume, size, or retention differ sharply | Cross-type order per entity matters (create, update, delete) |
| You want broker or registry schema enforcement per channel | The type set is open-ended or changes often |
| Access control differs by type | Per-channel cost or limits bite |

Default: one channel per aggregate or entity stream (`orders`, keyed by order ID) with a type header. Split a type out when its consumers, volume, or ACLs diverge.

## 4. Command vs Event vs Document; thin vs fat events

| Question | Answer → intent |
|---|---|
| Does the sender need a specific party to do something, and care that it happens? | [Command Message](catalog/04-message-construction.md#command-message) |
| Is the sender reporting a fact and indifferent to who reacts? | [Event Message](catalog/04-message-construction.md#event-message) |
| Is the sender handing over data for the receiver to use as it sees fit? | [Document Message](catalog/04-message-construction.md#document-message) |

Thin vs fat events (Fowler's terms are a later extension; the book calls them pull and push models):

| Criterion | Event notification (thin) | Event-carried state transfer (fat) |
|---|---|---|
| Consumer autonomy | Low: must call back | High: can act and build local replicas |
| Load on source | Callback storms possible | None |
| Contract surface | Small | Every field is a contract |
| Data exposure | Minimal | Wider PII spread |
| Race conditions | State may have moved on before callback | Consumer sees state as of the event |

Default: fat enough to act on, thin enough to stay stable (identifiers, the facts of the change, denormalized fields consumers routinely need). Use thin notifications when consumers are few and need authorized access to details.

## 5. RPC vs Request-Reply vs command plus follow-up event

| Criterion | RPC (REST/gRPC) | [Request-Reply](catalog/04-message-construction.md#request-reply) over messaging | Command + follow-up event |
|---|---|---|---|
| Caller waits | Yes | Yes (sync gateway) or async callback | No |
| Callee must be up | Yes | No (request waits in queue) | No |
| Plumbing | Timeouts, retries, idempotency keys | Return Address, Correlation Identifier, timeouts, late-reply handling, reply routing to the right instance | Idempotent command handler, event subscription |
| Debuggability | Good with tracing | Harder | Good with correlation IDs |
| Best for | Low-latency decisions | Long or unreliable back ends that still need an answer (mainframe over MQ, workflow callbacks) | Outcomes the caller learns about later |

Rule: if the answer is needed within a user's latency budget and the callee is usually up, use RPC honestly. If the answer can arrive later, prefer command plus follow-up event. Use request-reply over messaging when the callee is only reachable by messaging or availability decoupling matters more than latency.

## 6. Orchestration vs choreography vs Routing Slip

| Criterion | Orchestration ([Process Manager](catalog/05-message-routing.md#process-manager)) | Choreography (events) | [Routing Slip](catalog/05-message-routing.md#routing-slip) |
|---|---|---|---|
| Where the flow lives | One definition | Spread across subscribers | Itinerary computed at entry |
| Branching on intermediate results, waits, timers | Natural | Scattered | Poor |
| Compensation | Central and ordered | Each service self-compensates | Reverse via activity log in slip |
| "Where is order 1001?" | Query the engine | Needs tracing | Needs tracing |
| Team autonomy | Lower | Higher | Moderate |
| Main risk | Orchestrator availability, versioning | Hidden workflow, stuck sagas nobody sees | Tampered or stale slips; header loss |

Resolve "it depends":

- Independent reactions, nothing to undo → choreography.
- Compensation path exists, or more than three or four coordinated steps, or human or timer waits → orchestration with a durable-execution engine.
- Linear per-message pipeline known at entry, optional steps, compensation by activity log → Routing Slip.
- Healthy mix: orchestration within a bounded context, choreography between contexts.

Catalog: [Orchestration vs. Choreography](catalog/05-message-routing.md#orchestration-vs-choreography). "Saga" is a later term (extension) for the long-running transaction these patterns coordinate.

## 7. Which router

| Need | Pattern | Tradeoff |
|---|---|---|
| One destination; router knows all destinations | [Content-Based Router](catalog/05-message-routing.md#content-based-router) | Predictive, efficient, observable; router coupled to topology |
| Consumers opt in; producer and router stay ignorant | [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) + [Message Filter](catalog/05-message-routing.md#message-filter) or broker-side subscription filters | Reactive, decoupled; "who handles this" spread across consumers; wasted delivery if filtering is client-side |
| Computed subset of recipients | [Recipient List](catalog/05-message-routing.md#recipient-list) | Explicit control; non-atomic fan-out |
| Destinations churn and self-register | [Dynamic Router](catalog/05-message-routing.md#dynamic-router) | No redeploy; control plane to secure and persist |
| Central routing and translation for many systems | [Message Broker](catalog/05-message-routing.md#message-broker) | Governance and visibility; bottleneck and smart-pipes risk |

Default: broker-side subscription filters (SNS filter policies, Service Bus rules, Pub/Sub filters, RabbitMQ bindings, EventBridge rules) give a distributed recipient list with no router to run. Use a custom router only when rules exceed what the broker can express. See [Choosing a Router](catalog/05-message-routing.md#choosing-a-router).

## 8. Consumer shape

| Criterion | [Polling Consumer](catalog/07-messaging-endpoints.md#polling-consumer) | [Event-Driven Consumer](catalog/07-messaging-endpoints.md#event-driven-consumer) |
|---|---|---|
| Pacing | Consumer decides | Broker pushes; prefetch throttles |
| Latency | Long polling makes it near push | Lowest |
| Fits | Batch windows, rate-limited downstreams, GPU slots | Reactive services, serverless triggers |
| Pitfall | Short polling cost; lease expiry while holding | Missing prefetch; acking before async work |

| Criterion | [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers) | [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) |
|---|---|---|
| Distribution done by | Broker | Application |
| Per-key order inside one partition | No | Yes (hash key to a lane) |
| Crash exposure | Unacked messages return to the queue | In-memory handoff lost unless ack is deferred |
| Default | Yes | When the broker cannot express the policy you need |

## 9. Atomic state change and publish

| Option | Atomicity | Cost | Fits |
|---|---|---|---|
| Transactional outbox + CDC relay (extension) | State and event commit together; relay at-least-once | Outbox table, CDC infra, sub-second lag | Default for services with a relational DB |
| Transactional outbox + polling relay | Same | Polling load and latency; ordering care | When CDC is unavailable |
| Broker-local transaction ([Transactional Client](catalog/07-messaging-endpoints.md#transactional-client)) | Broker operations only | Low | Consume-transform-produce on one broker; Kafka read-process-write |
| XA / two-phase commit | Broker + DB | Latency, in-doubt transactions; unsupported by SQS, Pub/Sub, Kafka | Legacy JEE with XA-capable resources, modest throughput |
| Event sourcing (store events as state) | Event is the state | Paradigm shift | When the domain benefits from event history anyway |
| "Best effort" commit then publish | None | None | Never for business events |

Default: outbox. Catalog: [Outbox and inbox](catalog/07-messaging-endpoints.md#outbox-and-inbox-the-modern-transactional-client--idempotent-receiver).

## 10. Idempotency strategy

| Strategy | Strength | Cost | Use when |
|---|---|---|---|
| Idempotent by design (absolute values, upserts, version guards, state-machine guards) | Strong, no extra store | Requires reshaping operations | Always try first |
| Inbox table in the same DB transaction | Strong | One indexed insert per message | Side effects in your own DB |
| Redis `SET NX` with TTL | Weak (not transactional with DB) | Fast | First-line filter; effects already idempotent |
| DynamoDB conditional put with TTL | Medium-strong | Per-message write | Serverless consumers |
| Broker-side dedup (SQS FIFO, Service Bus duplicate detection, JetStream `Nats-Msg-Id`, Kafka idempotent producer) | Producer resends within a window only | Low | Reduce duplicate volume; never as the only defense |
| Sequence high-water mark per key | Strong for ordered streams | Constant-size state | Per-aggregate ordered events |

Key choice: natural keys catch semantic duplicates and survive producer rebuilds; synthetic message IDs must be generated once and persisted. Window: longer than max retry backoff plus DLQ redrive time plus outage tolerance. Catalog: [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver).

## 11. Retry topology

| Option | Keeps main channel flowing | Preserves order | Complexity |
|---|---|---|---|
| In-place retries (consumer loop, broker redelivery) | No (blocks) | Yes | Low |
| Delayed retry channels (`.retry.1m`, `.retry.10m`) then DLQ | Yes | No | Medium |
| Broker-native delayed redelivery then DLQ | Yes | Usually no | Low to medium |
| Halt partition and page | No | Yes | Low, but needs on-call |

Rule: unordered work → immediate small retries, then delayed retries, then [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel). Ordered per-key work → retry in place briefly, then park the key or halt. Validation and schema errors → [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) immediately.

## 12. Large payloads

| Option | Pros | Cons | Use when |
|---|---|---|---|
| [Claim Check](catalog/06-message-transformation.md#claim-check) | Small messages; payload isolation (PII); routing without fetch | Second system; lifecycle and TTL design; extra PUT/GET | Payloads near or above broker limits; sensitive bodies; outliers in a mostly-small stream |
| [Message Sequence](catalog/04-message-construction.md#message-sequence) | Stays in the broker | Reassembly state, affinity, timeouts, duplicates | No shared store reachable (edge gateways), naturally paged results |
| Raise broker limit | No code change | Throughput, memory, replication cost for everyone; hard caps on managed services | Rarely; small, bounded increases on self-managed brokers |
| Compress | Simple | Bounded gain | Text payloads modestly over the limit |

Broker size limits change; treat any number as "verify current documentation" (see [sources.md](sources.md)).

## 13. Translation scope

| Option | Translators for N systems | Governance | Fits |
|---|---|---|---|
| Pairwise [Message Translator](catalog/02-messaging-systems.md#message-translator)s | Up to N(N-1), usually far fewer in sparse graphs | None central | Few systems, sparse integration graph |
| Enterprise [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) | 2N | Heavy; lock-step change | Rarely succeeds top-down |
| Bounded-context canonical model + published languages + anti-corruption layers (DDD extension) | 2N inside each context; one translator per seam | Per-context owner | Default for multi-team estates |
| Industry standard (FHIR, ISO 20022, ACORD) at boundaries | 2N at the edge | Someone else governs | Regulated or partner-heavy domains |

Rule: if the people who must agree on the model do not share a manager, roadmap, or vocabulary, it is several models. Catalog: [The Enterprise Debate](catalog/06-message-transformation.md#canonical-data-model-the-enterprise-debate).

## 14. Log-based vs queue-based vs managed event bus

| Criterion | Log (Kafka, Kinesis, Event Hubs, Pulsar, JetStream streams) | Queue broker (RabbitMQ, ActiveMQ/Artemis, SQS, Service Bus queues) | Managed event bus (EventBridge, Event Grid, Pub/Sub) |
|---|---|---|---|
| Replay | Native (offset reset, retention) | Generally no after ack | Archive/replay or seek (product-specific) |
| Per-message ack and redelivery | No (offset per partition; DLQ in client code) | Yes | Yes |
| Broker-side routing and filtering | Minimal | Rich (exchanges, selectors, rules) | Rules and filters |
| Ordering | Per partition | Per queue with one consumer, or per group/session | Per key where supported |
| Consumer parallelism | Capped by partitions (classic groups) | Add workers freely | Managed |
| Operating burden | High self-managed; lower managed | Medium | Low |
| Fits | Event backbones, stream processing, many subscribers, replay | Work queues, commands, rich routing | Cross-account or SaaS event routing, low ops |

Default: managed queue or bus for small teams; a log when replay, many independent consumers, or stream processing are central. Verify current product capabilities (for example, Kafka share groups) before relying on them.

## 15. Observation and control

| Need | Choose | Over | Because |
|---|---|---|---|
| Observe without affecting the flow | [Wire Tap](catalog/08-system-management.md#wire-tap) | [Detour](catalog/08-system-management.md#detour) | A tap never delays or gates the main path |
| Extra step must gate messages (validation, approval) | Detour | Wire Tap | The message really passes through the step |
| Path of one message | [Message History](catalog/08-system-management.md#message-history) via trace context | Inline history list | Survives message loss; smaller messages |
| Audit, replay, KPIs | [Message Store](catalog/08-system-management.md#message-store) headers-only | Full payload | Cheaper and less PII; choose full payload only for forensic or replay needs |
| Remove bad messages | Move to quarantine, then purge ([Channel Purger](catalog/08-system-management.md#channel-purger)) | Bulk purge | Purge is irreversible |
| Runtime switches | Feature flags / dynamic config as [Control Bus](catalog/08-system-management.md#control-bus) | Ad hoc admin endpoints per service | Audited, declarative, independent of data-plane backlog |
