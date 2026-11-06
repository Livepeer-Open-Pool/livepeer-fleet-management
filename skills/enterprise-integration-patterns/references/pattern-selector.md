# Pattern selector

Use this file first for any "which pattern?" question. Walk the decision trees from the top, collect the patterns they name, then open only the linked catalog sections you need. The final section indexes all 65 catalog patterns so nothing is out of reach.

Conventions: pattern names are exact catalog names. "Canon" means the 2003 catalog. Items marked *(extension)* are later practice that grew out of a canonical pattern.

## Contents

- [1. Start: which integration style?](#1-start-which-integration-style)
- [2. What does the message mean?](#2-what-does-the-message-mean)
- [3. Which channel?](#3-which-channel)
- [4. Where does it go next? (routing)](#4-where-does-it-go-next-routing)
- [5. What shape must it have? (transformation)](#5-what-shape-must-it-have-transformation)
- [6. How do applications attach? (endpoints)](#6-how-do-applications-attach-endpoints)
- [7. How do we run it? (system management)](#7-how-do-we-run-it-system-management)
- [8. Symptom to pattern](#8-symptom-to-pattern)
- [9. Goal to composition](#9-goal-to-composition)
- [10. Complete index of the 65 patterns](#10-complete-index-of-the-65-patterns)

## 1. Start: which integration style?

Decide per interaction, not per system.

```
Does the caller need the answer before it can continue?
├─ yes, within a user-facing latency budget ──────────────► Remote Procedure Invocation
│                                                            (timeouts, idempotency keys, shallow call graph)
└─ no
   ├─ Bulk data (GBs), batch window, or a regulated file format (EDI, ACH)?
   │   └─ yes ────────────────────────────────────────────► File Transfer
   │                                                        (+ event trigger on arrival, Claim Check)
   ├─ Same team, same bounded context, same deployable?
   │   └─ yes ────────────────────────────────────────────► Shared Database (it is just persistence)
   └─ Independent applications, state changes, deferrable work
       └─ ────────────────────────────────────────────────► Messaging (rest of this file)
```

| Pattern | Reach for it when | Avoid when |
|---|---|---|
| [File Transfer](catalog/01-integration-styles.md#file-transfer) | Bulk/batch, partner or regulator mandates files, lakehouse loads | Consumers need data within seconds |
| [Shared Database](catalog/01-integration-styles.md#shared-database) | One bounded context; read-only analytical sharing; outbox table read by its own relay | Across independently deployed teams |
| [Remote Procedure Invocation](catalog/01-integration-styles.md#remote-procedure-invocation) | Synchronous queries and immediate decisions (authorize, price, validate) | Long call chains, fire-and-forget, fan-out to many |
| [Messaging](catalog/01-integration-styles.md#messaging) | State propagation, load leveling, availability decoupling, long-running processes | User waits for an answer and nothing else can happen; terabyte bulk moves |

Mixing styles is normal: REST/gRPC for queries, messaging for state changes and commands, outbox/CDC feeding the broker, file-based ELT into the lakehouse. See [Comparing the Four Styles](catalog/01-integration-styles.md#comparing-the-four-styles).

Once Messaging is chosen, six root patterns frame everything else:

| Root pattern | Question it answers | Expanded in |
|---|---|---|
| [Message Channel](catalog/02-messaging-systems.md#message-channel) | Where does the sender write without knowing the receiver? | Section 3 |
| [Message](catalog/02-messaging-systems.md#message) | What is the unit (header + body) that travels? | Section 2 |
| [Pipes and Filters](catalog/02-messaging-systems.md#pipes-and-filters) | How do I compose independent processing steps? | Sections 4, 5 |
| [Message Router](catalog/02-messaging-systems.md#message-router) | Who decides the next channel? | Section 4 |
| [Message Translator](catalog/02-messaging-systems.md#message-translator) | How do different formats interoperate? | Section 5 |
| [Message Endpoint](catalog/02-messaging-systems.md#message-endpoint) | What code connects an app to a channel? | Section 6 |

## 2. What does the message mean?

```
Is the sender asking a specific owner to do something, and does it care that it happens?
├─ yes ─► Command Message ─► Point-to-Point Channel, one owner, Idempotent Receiver
│         └─ needs the outcome? ─► Request-Reply + Return Address + Correlation Identifier
└─ no
   ├─ Announcing that something happened, consumers unknown ─► Event Message ─► Publish-Subscribe Channel
   │     ├─ consumers need the data to act autonomously ─► carry state (event-carried state transfer, extension)
   │     └─ consumers rarely need details ─► thin notification (beware callback storms)
   └─ Handing over a unit of data, receiver decides what to do ─► Document Message
         (full snapshot + revision number beats deltas)
```

| Need | Pattern |
|---|---|
| "Do X" with one intended actor | [Command Message](catalog/04-message-construction.md#command-message) |
| "Here is the current state of X" | [Document Message](catalog/04-message-construction.md#document-message) |
| "X happened" to whoever cares | [Event Message](catalog/04-message-construction.md#event-message) |
| An answer over messaging | [Request-Reply](catalog/04-message-construction.md#request-reply) |
| Tell the replier where to answer | [Return Address](catalog/04-message-construction.md#return-address) |
| Match a reply (or any related message) to its origin | [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) |
| Data too big or naturally multi-part, reassembled by receiver | [Message Sequence](catalog/04-message-construction.md#message-sequence) (but prefer Claim Check for blobs) |
| Message is worthless after a deadline (OTP, quote, offer, timed-out request) | [Message Expiration](catalog/04-message-construction.md#message-expiration) |
| Formats evolve; receiver must pick a parser or upcaster | [Format Indicator](catalog/04-message-construction.md#format-indicator) |

Envelope fields that implement these (ID, correlation, causation, replyTo, type, schema version, expiry, sequence, partition key, `traceparent`) are mapped in [Anatomy of a Well-Formed Message](catalog/04-message-construction.md#anatomy-of-a-well-formed-message).

## 3. Which channel?

```
Delivery semantic
├─ exactly one handler must act (command, job) ──────────► Point-to-Point Channel
│    └─ need throughput ─► + Competing Consumers (order per key only)
└─ many parties may care (event, fact) ──────────────────► Publish-Subscribe Channel
     ├─ subscriber must not miss messages while offline ─► + Durable Subscriber
     └─ each subscribing service scales out ─► one durable subscription per service, competing inside it

What goes on the channel?
├─ distinct types, distinct consumers/volume/ACLs ───────► Datatype Channel (one schema family per channel)
└─ one entity's lifecycle needing cross-type order ──────► shared channel + Format Indicator (type header), keyed by entity

What happens when things go wrong?
├─ receiver cannot parse / schema violation ─────────────► Invalid Message Channel (no retry)
├─ delivery keeps failing, expired, rejected ────────────► Dead Letter Channel (after bounded retries)
└─ message must survive broker or consumer crash ────────► Guaranteed Delivery (+ Idempotent Receiver)

What sits at the edges?
├─ an app that cannot speak messaging (DB, files, SaaS) ─► Channel Adapter (CDC is the modern inbound form)
├─ two messaging systems must share channels ────────────► Messaging Bridge
└─ many apps plug into shared channels + shared schemas ─► Message Bus
```

| Need | Pattern | Watch out for |
|---|---|---|
| One consumer per message | [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) | Lease shorter than processing time; "exactly one" means "one at a time, at least once" |
| Copy to every subscriber | [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) | Commands disguised as events; unknown subscribers block schema change |
| Receivers know what they get | [Datatype Channel](catalog/03-messaging-channels.md#datatype-channel) | Splitting an entity's lifecycle destroys cross-type order |
| Quarantine unreadable input | [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) | Using it for business rejections or transient failures |
| Park undeliverable messages | [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) | No alerting; blind redrive; skipping one key's message breaks order |
| Survive crashes | [Guaranteed Delivery](catalog/03-messaging-channels.md#guaranteed-delivery) | Durable queue with transient messages; ack-before-process; dual write |
| Connect a non-messaging app | [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter) | Writing into an app's tables; business logic in the adapter |
| Connect two brokers | [Messaging Bridge](catalog/03-messaging-channels.md#messaging-bridge) | Loops without origin header; ack on source before durable on target |
| Enterprise backbone | [Message Bus](catalog/03-messaging-channels.md#message-bus) | Smart-ESB trap; ungoverned topics |

Before creating any channel, run the [Channel Design Checklist](catalog/03-messaging-channels.md#channel-design-checklist). On Kafka and similar logs, queue-vs-topic is a property of the subscription, not the channel: see [Kafka blurs the queue/topic line](catalog/03-messaging-channels.md#kafka-blurs-the-queuetopic-line).

## 4. Where does it go next? (routing)

```
Is the message itself a composite (batch, order with lines)?
├─ yes ─► Splitter ─► (route parts) ─► need parts back together? ─► Aggregator
│                                       need them in order?       ─► Resequencer
└─ no
   Need replies or results combined into one?
   ├─ same request to many providers, best/merged answer ──────► Scatter-Gather
   ├─ different parts to different processors, one answer ────► Composed Message Processor
   └─ no
      Multi-step processing?
      ├─ sequence known when the message enters ───────────────► Routing Slip
      ├─ sequence depends on results; waits, timers, undo ─────► Process Manager
      └─ single hop: how many destinations?
          ├─ zero or one (pass/drop) ─────────────────────────► Message Filter
          ├─ exactly one, chosen by content
          │    ├─ rules static, owned centrally ──────────────► Content-Based Router
          │    └─ rules registered by recipients at runtime ──► Dynamic Router
          ├─ a computed subset ───────────────────────────────► Recipient List
          └─ all subscribers ─────────────────────────────────► Publish-Subscribe Channel
Many systems need central routing and translation ────────────► Message Broker (prefer federated, config-driven)
```

| Pattern | Destinations | State | Use when | Key pitfall |
|---|---|---|---|---|
| [Content-Based Router](catalog/05-message-routing.md#content-based-router) | one | none | Pick one channel by header/body | No default branch; overlapping predicates |
| [Message Filter](catalog/05-message-routing.md#message-filter) | 0 or 1 | none (or dedup) | Drop irrelevant messages | Silent loss; dropped message not acked |
| [Dynamic Router](catalog/05-message-routing.md#dynamic-router) | one | rule table | Destinations churn and self-register | Stale or lost registrations |
| [Recipient List](catalog/05-message-routing.md#recipient-list) | many | none | Computed subset per message | Non-atomic fan-out; untrusted lists |
| [Splitter](catalog/05-message-routing.md#splitter) | many parts | none | Process elements independently | Losing parent context; eager split of huge payloads |
| [Aggregator](catalog/05-message-routing.md#aggregator) | one | durable groups | Combine related messages | In-memory repo; no timeout; late arrivals |
| [Resequencer](catalog/05-message-routing.md#resequencer) | one | buffer per key | Restore order you could not keep | Global sequences; no gap timeout |
| [Composed Message Processor](catalog/05-message-routing.md#composed-message-processor) | many then one | aggregation | Heterogeneous parts, one answer | Processors not echoing correlation/index |
| [Scatter-Gather](catalog/05-message-routing.md#scatter-gather) | many then one | aggregation | Best quote, federated search | Unbounded wait; fan-out storms |
| [Routing Slip](catalog/05-message-routing.md#routing-slip) | sequence | in message | Per-message itinerary known at entry | Steps that strip headers; tampering |
| [Process Manager](catalog/05-message-routing.md#process-manager) | any | central, durable | Branching, waiting, compensation | Business logic creeping in; versioning |
| [Message Broker](catalog/05-message-routing.md#message-broker) | any | varies | Hub for many systems | Smart-pipes monolith; central-team bottleneck |

Rules of thumb: prefer stateless; prefer broker-native routing; prefer preserving order to repairing it; climb router, then slip, then process manager only when branching, waiting, or compensation appear. See [Choosing a Router](catalog/05-message-routing.md#choosing-a-router) and [Orchestration vs. Choreography](catalog/05-message-routing.md#orchestration-vs-choreography).

## 5. What shape must it have? (transformation)

```
Is the difference only in format/structure between two parties? ─► Message Translator
Does infrastructure need headers, encoding, or security around the payload? ─► Envelope Wrapper
Is data missing that the receiver needs? ─► Content Enricher (lookup or stream-table join)
Is there data the receiver must not see or does not need? ─► Content Filter (allowlist)
Is the payload large or sensitive and not needed by intermediate steps? ─► Claim Check
Do many sources send the same meaning in different formats? ─► Normalizer
Do more than a handful of systems share the same concepts? ─► Canonical Data Model (bounded-context scope)
```

| Pattern | Use when | Do not use when |
|---|---|---|
| [Message Translator](catalog/02-messaging-systems.md#message-translator) | Two formats or models must interoperate | Translating at every hop; mapping hides business rules |
| [Envelope Wrapper](catalog/06-message-transformation.md#envelope-wrapper) | Transport needs metadata, encryption, CloudEvents | Receiver needs a different structure (that is translation) |
| [Content Enricher](catalog/06-message-transformation.md#content-enricher) | Sender lacks data the receiver needs | Synchronous lookups on a hot path; enriching with current data when event-time data is required |
| [Content Filter](catalog/06-message-transformation.md#content-filter) | Data minimization, partner egress, PII removal | Filtering the shared source stream in place |
| [Claim Check](catalog/06-message-transformation.md#claim-check) | Payloads near or over broker limits; PHI/PCI isolation | Small payloads (extra PUT/GET per message) |
| [Normalizer](catalog/06-message-transformation.md#normalizer) | Many partner/device formats, one internal model | Variants differ semantically, not just syntactically |
| [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) | Many systems share concepts within one context | Two or three systems; enterprise-wide top-down models |

Schema evolution and anti-corruption layers: [Schema Evolution and Translation Today](catalog/06-message-transformation.md#schema-evolution-and-translation-today). CDM scope: [The Enterprise Debate](catalog/06-message-transformation.md#canonical-data-model-the-enterprise-debate).

## 6. How do applications attach? (endpoints)

```
Sending side
├─ keep broker APIs out of domain code ──────────────────► Messaging Gateway (+ Messaging Mapper)
└─ state change + message must commit together ──────────► Transactional Client (outbox, extension)

Receiving side
├─ consumer controls pace (batch, rate limit, GPU slot) ─► Polling Consumer
├─ framework pushes on arrival ──────────────────────────► Event-Driven Consumer (set prefetch!)
├─ scale out one queue ──────────────────────────────────► Competing Consumers
├─ one consumer, in-process fan-out to workers by key/type ► Message Dispatcher
├─ receive only matching messages from a shared channel ─► Selective Consumer
├─ pub-sub subscriber must not miss while offline ───────► Durable Subscriber
├─ duplicates must have no extra effect ─────────────────► Idempotent Receiver (always)
└─ invoke a plain service from a message ────────────────► Service Activator
```

| Pattern | Use when | Key pitfall |
|---|---|---|
| [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway) | Domain code should call `placeOrder()`, not a producer API | Synchronous gateway pretending messaging is RPC; swallowed send failures |
| [Messaging Mapper](catalog/07-messaging-endpoints.md#messaging-mapper) | Wire contract must be stable while domain refactors | Serializing ORM entities; native serialization |
| [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) | Receive-process-send atomicity; DB + publish | Assuming a broker transaction covers the DB; request-reply inside one transaction |
| [Polling Consumer](catalog/07-messaging-endpoints.md#polling-consumer) | Consumer-paced work, batch windows | Short polling loops; exceeding `max.poll.interval.ms` or visibility timeout |
| [Event-Driven Consumer](catalog/07-messaging-endpoints.md#event-driven-consumer) | React immediately, serverless triggers | No prefetch; acking before async work completes |
| [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers) | Throughput on a queue | Global ordering expectations; scaling past partitions or the DB |
| [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) | Per-key order with cross-key parallelism; handler registry | Acking on dispatch; unbounded handoff queue |
| [Selective Consumer](catalog/07-messaging-endpoints.md#selective-consumer) | Broker-side filtering on headers | Stranded messages on queues; Kafka has no broker selector |
| [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) | Business events to services that restart | Abandoned subscriptions filling disks; random group IDs per pod |
| [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) | Every consumer with side effects | Dedup store outside the business transaction; marking processed before success |
| [Service Activator](catalog/07-messaging-endpoints.md#service-activator) | Same service reachable via HTTP and messaging | Fat handlers; retrying validation errors |

Guarantees and their mechanics: [Delivery Semantics in Practice](catalog/07-messaging-endpoints.md#delivery-semantics-in-practice). Platform scaling knobs: [Consumer Scaling Cheat Sheet](catalog/07-messaging-endpoints.md#consumer-scaling-cheat-sheet).

## 7. How do we run it? (system management)

| Need | Pattern | Modern form |
|---|---|---|
| Pause, resume, reconfigure, collect heartbeats without redeploying | [Control Bus](catalog/08-system-management.md#control-bus) | Feature flags, dynamic config, Connect REST, `UpdateEventSourceMapping` |
| Switch extra validation/logging on for one flow, at runtime | [Detour](catalog/08-system-management.md#detour) | Flag-driven router branch; mesh header match |
| Observe a point-to-point flow without stealing messages | [Wire Tap](catalog/08-system-management.md#wire-tap) | Extra subscription; Camel `wireTap`; mesh mirroring |
| Know the path a message took; detect loops | [Message History](catalog/08-system-management.md#message-history) | OpenTelemetry trace context in headers |
| Audit, report, replay flows | [Message Store](catalog/08-system-management.md#message-store) | Log retention, EventBridge archive, Connect sinks |
| Measure and police request-reply with caller-chosen reply addresses | [Smart Proxy](catalog/08-system-management.md#smart-proxy) | Sidecars, API gateways (for sync protocols) |
| Check live correctness, not just liveness | [Test Message](catalog/08-system-management.md#test-message) | Synthetic canaries |
| Remove leftover or poisoned messages | [Channel Purger](catalog/08-system-management.md#channel-purger) | `PurgeQueue`, offset reset; move to quarantine first |

Pick Wire Tap over Detour when you only observe; Detour when the extra step must gate. See [From System Management to Modern Observability](catalog/08-system-management.md#from-system-management-to-modern-observability).

## 8. Symptom to pattern

| Symptom or requirement | Pattern(s) |
|---|---|
| Duplicate charges, emails, or inventory decrements | [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver); check lease vs processing time ([Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel)) |
| Event missing although DB row exists (or vice versa) | [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) via outbox |
| One bad message blocks a queue or partition | [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel), [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) |
| Messages vanish with no error | Missing default route ([Content-Based Router](catalog/05-message-routing.md#content-based-router)); unacked/unwatched filter ([Message Filter](catalog/05-message-routing.md#message-filter)); stranded selector ([Selective Consumer](catalog/07-messaging-endpoints.md#selective-consumer)); non-durable subscription ([Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber)) |
| Out-of-order updates after scaling out | Per-key partitioning ([Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers)); last resort [Resequencer](catalog/05-message-routing.md#resequencer) |
| Stale work processed hours later | [Message Expiration](catalog/04-message-construction.md#message-expiration) |
| Replies reach the wrong instance or nowhere | [Return Address](catalog/04-message-construction.md#return-address), [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) |
| Payload exceeds broker limit | [Claim Check](catalog/06-message-transformation.md#claim-check); otherwise [Message Sequence](catalog/04-message-construction.md#message-sequence) |
| New consumer version breaks on old messages | [Format Indicator](catalog/04-message-construction.md#format-indicator), [Message Translator](catalog/02-messaging-systems.md#message-translator) upcaster |
| Producer changes whenever a consumer is added | [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) + [Event Message](catalog/04-message-construction.md#event-message) |
| "Where is order 1001 right now?" cannot be answered | [Process Manager](catalog/05-message-routing.md#process-manager); [Message History](catalog/08-system-management.md#message-history), [Message Store](catalog/08-system-management.md#message-store) |
| Twenty partners, twenty formats | [Normalizer](catalog/06-message-transformation.md#normalizer) → [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) |
| Legacy DB or FTP must feed the bus without code change | [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter) (CDC) |
| Domain code full of broker calls | [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway), [Service Activator](catalog/07-messaging-endpoints.md#service-activator), [Messaging Mapper](catalog/07-messaging-endpoints.md#messaging-mapper) |
| Need to stop a consumer during a downstream outage | [Control Bus](catalog/08-system-management.md#control-bus) |
| Mapping produces wrong output silently in production | [Test Message](catalog/08-system-management.md#test-message), [Detour](catalog/08-system-management.md#detour) |

## 9. Goal to composition

| Goal | Composition |
|---|---|
| Notify many services of a state change | Transactional Client (outbox) → Event Message → Publish-Subscribe Channel → Durable Subscriber per service → Competing Consumers → Idempotent Receiver |
| Background jobs | Messaging Gateway → Command Message → Point-to-Point Channel → Competing Consumers → Service Activator, with Dead Letter Channel |
| Async call needing an answer | Request-Reply + Return Address + Correlation Identifier + Message Expiration, behind an asynchronous Messaging Gateway |
| Batch item-by-item with one batch report | Splitter → Content-Based Router → processors → Aggregator (Composed Message Processor) |
| Best of several providers | Recipient List (or Publish-Subscribe Channel) → Aggregator with timeout (Scatter-Gather) |
| Long-running business transaction with undo | Process Manager issuing Command Messages, correlating replies, durable timers, compensations |
| Partner intake | Channel Adapter → Normalizer (Content-Based Router + Message Translators) → Canonical Data Model channel, Invalid Message Channel for unknown formats |
| Large payloads | Claim Check (store-then-send, TTL ≥ retention + DLQ + replay) + Content Enricher at checkout |
| Audit and replay | Wire Tap → Message Store (with Content Filter for PII); Message History via trace context |

Worked composition: [Order Fulfillment as a Pattern Composition](catalog/00-overview.md#worked-example-order-fulfillment-as-a-pattern-composition).

## 10. Complete index of the 65 patterns

| # | Pattern | Category | Reach for it when |
|---|---|---|---|
| 1 | [File Transfer](catalog/01-integration-styles.md#file-transfer) | Style | Bulk or regulated batch exchange |
| 2 | [Shared Database](catalog/01-integration-styles.md#shared-database) | Style | One context shares one schema |
| 3 | [Remote Procedure Invocation](catalog/01-integration-styles.md#remote-procedure-invocation) | Style | Caller needs the answer now |
| 4 | [Messaging](catalog/01-integration-styles.md#messaging) | Style | Decouple in time and location, reliably |
| 5 | [Message Channel](catalog/02-messaging-systems.md#message-channel) | Root | Address without knowing the receiver |
| 6 | [Message](catalog/02-messaging-systems.md#message) | Root | Package data as header + body |
| 7 | [Pipes and Filters](catalog/02-messaging-systems.md#pipes-and-filters) | Root | Compose independent processing steps |
| 8 | [Message Router](catalog/02-messaging-systems.md#message-router) | Root | Choose the next channel by conditions |
| 9 | [Message Translator](catalog/02-messaging-systems.md#message-translator) | Root | Convert between formats |
| 10 | [Message Endpoint](catalog/02-messaging-systems.md#message-endpoint) | Root | Isolate messaging code at the edge |
| 11 | [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) | Channel | One consumer per message |
| 12 | [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) | Channel | Copy to every subscriber |
| 13 | [Datatype Channel](catalog/03-messaging-channels.md#datatype-channel) | Channel | One schema family per channel |
| 14 | [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) | Channel | Receiver cannot interpret content |
| 15 | [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel) | Channel | System cannot deliver after limits |
| 16 | [Guaranteed Delivery](catalog/03-messaging-channels.md#guaranteed-delivery) | Channel | Survive crashes via store-and-forward |
| 17 | [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter) | Channel | Attach a non-messaging application |
| 18 | [Messaging Bridge](catalog/03-messaging-channels.md#messaging-bridge) | Channel | Connect two messaging systems |
| 19 | [Message Bus](catalog/03-messaging-channels.md#message-bus) | Channel | Shared backbone with shared contracts |
| 20 | [Command Message](catalog/04-message-construction.md#command-message) | Construction | Ask one owner to act |
| 21 | [Document Message](catalog/04-message-construction.md#document-message) | Construction | Transfer data, receiver decides |
| 22 | [Event Message](catalog/04-message-construction.md#event-message) | Construction | Announce a fact |
| 23 | [Request-Reply](catalog/04-message-construction.md#request-reply) | Construction | Two-way conversation over one-way channels |
| 24 | [Return Address](catalog/04-message-construction.md#return-address) | Construction | Request names its reply channel |
| 25 | [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) | Construction | Tie replies and related messages together |
| 26 | [Message Sequence](catalog/04-message-construction.md#message-sequence) | Construction | Multi-part payload with position and size |
| 27 | [Message Expiration](catalog/04-message-construction.md#message-expiration) | Construction | Stale after a deadline |
| 28 | [Format Indicator](catalog/04-message-construction.md#format-indicator) | Construction | Evolve formats safely |
| 29 | [Content-Based Router](catalog/05-message-routing.md#content-based-router) | Routing | One destination by content |
| 30 | [Message Filter](catalog/05-message-routing.md#message-filter) | Routing | Drop what is irrelevant |
| 31 | [Dynamic Router](catalog/05-message-routing.md#dynamic-router) | Routing | Recipients register rules at runtime |
| 32 | [Recipient List](catalog/05-message-routing.md#recipient-list) | Routing | Computed set of destinations |
| 33 | [Splitter](catalog/05-message-routing.md#splitter) | Routing | One composite into many messages |
| 34 | [Aggregator](catalog/05-message-routing.md#aggregator) | Routing | Many related messages into one |
| 35 | [Resequencer](catalog/05-message-routing.md#resequencer) | Routing | Release in sequence order |
| 36 | [Composed Message Processor](catalog/05-message-routing.md#composed-message-processor) | Routing | Split, route parts, aggregate |
| 37 | [Scatter-Gather](catalog/05-message-routing.md#scatter-gather) | Routing | Broadcast request, aggregate replies |
| 38 | [Routing Slip](catalog/05-message-routing.md#routing-slip) | Routing | Itinerary carried in the message |
| 39 | [Process Manager](catalog/05-message-routing.md#process-manager) | Routing | Stateful central coordination |
| 40 | [Message Broker](catalog/05-message-routing.md#message-broker) | Routing | Hub-and-spoke routing and translation |
| 41 | [Envelope Wrapper](catalog/06-message-transformation.md#envelope-wrapper) | Transformation | Infrastructure metadata around payload |
| 42 | [Content Enricher](catalog/06-message-transformation.md#content-enricher) | Transformation | Add missing data from a resource |
| 43 | [Content Filter](catalog/06-message-transformation.md#content-filter) | Transformation | Remove unneeded or sensitive fields |
| 44 | [Claim Check](catalog/06-message-transformation.md#claim-check) | Transformation | Store payload, send reference |
| 45 | [Normalizer](catalog/06-message-transformation.md#normalizer) | Transformation | Many formats into one |
| 46 | [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) | Transformation | Shared app-independent model |
| 47 | [Messaging Gateway](catalog/07-messaging-endpoints.md#messaging-gateway) | Endpoint | Domain interface over messaging |
| 48 | [Messaging Mapper](catalog/07-messaging-endpoints.md#messaging-mapper) | Endpoint | Domain objects to and from messages |
| 49 | [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) | Endpoint | Atomic send/receive with other work |
| 50 | [Polling Consumer](catalog/07-messaging-endpoints.md#polling-consumer) | Endpoint | Consumer pulls when ready |
| 51 | [Event-Driven Consumer](catalog/07-messaging-endpoints.md#event-driven-consumer) | Endpoint | Framework pushes to a handler |
| 52 | [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers) | Endpoint | Parallel consumers on one queue |
| 53 | [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) | Endpoint | One consumer, many performers |
| 54 | [Selective Consumer](catalog/07-messaging-endpoints.md#selective-consumer) | Endpoint | Receive only matching messages |
| 55 | [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) | Endpoint | Keep messages while subscriber is offline |
| 56 | [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) | Endpoint | Duplicates have no extra effect |
| 57 | [Service Activator](catalog/07-messaging-endpoints.md#service-activator) | Endpoint | Message invokes a plain service |
| 58 | [Control Bus](catalog/08-system-management.md#control-bus) | Management | Manage components over messaging |
| 59 | [Detour](catalog/08-system-management.md#detour) | Management | Switchable extra steps |
| 60 | [Wire Tap](catalog/08-system-management.md#wire-tap) | Management | Copy traffic without disturbing it |
| 61 | [Message History](catalog/08-system-management.md#message-history) | Management | Record the path taken |
| 62 | [Message Store](catalog/08-system-management.md#message-store) | Management | Central copies for audit and replay |
| 63 | [Smart Proxy](catalog/08-system-management.md#smart-proxy) | Management | Intercept request-reply via return address |
| 64 | [Test Message](catalog/08-system-management.md#test-message) | Management | Verify live correctness |
| 65 | [Channel Purger](catalog/08-system-management.md#channel-purger) | Management | Remove leftover or poisoned messages |
