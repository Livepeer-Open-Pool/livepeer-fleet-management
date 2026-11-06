---
name: enterprise-integration-patterns
license: MIT
description: Designs, reviews, diagnoses, compares, and explains messaging and system-integration architectures using the 65 patterns of Hohpe and Woolf's Enterprise Integration Patterns, mapped to Kafka, RabbitMQ, SQS/SNS/EventBridge/Step Functions, Azure Service Bus, GCP Pub/Sub, NATS, Apache Camel, and Spring Integration. Use when choosing between queues, topics, events, commands, or RPC; designing async flows, sagas, fan-out, routing, split/aggregate, or B2B integration; reviewing producer/consumer code or broker config for missing dead-letter handling, idempotency, outbox or dual writes, correlation IDs, retry limits, or ordering; debugging duplicates, lost, stuck, or poison messages and consumer lag; explaining a pattern; or deciding whether messaging, sagas or a canonical model are needed at all (often they are not). Not for in-process GoF patterns, UI event handling or plain REST API design.
---

# Enterprise Integration Patterns

Apply the pattern language of Gregor Hohpe and Bobby Woolf's *Enterprise Integration Patterns* (2003) to real integration work: name the patterns a design uses or lacks, wire them correctly on today's brokers, and state what each choice costs. This skill is an independent synthesis, not the authors' voice and not endorsed by them. The full catalog lives in `references/catalog/`; read it on demand, never wholesale.

## Core model

Hold these ideas while doing anything else. Most correct advice follows from them.

1. **Pick the integration style per interaction, not per system.** File Transfer, Shared Database, Remote Procedure Invocation, and Messaging trade coupling against timeliness. Messaging wins for state-change propagation between independently evolving applications; RPC wins when the caller cannot proceed without the answer; File Transfer wins for bulk and regulated batch exchange; Shared Database is fine inside one bounded context. Real systems mix all four.
2. **Every message has one intent.** A Command Message says "do this" to one owner on a Point-to-Point Channel. An Event Message says "this happened" to unknown subscribers on a Publish-Subscribe Channel. A Document Message hands over data. Confusing them is the root of double-charging, hidden coupling, and invisible workflows.
3. **Delivery is at-least-once; correctness is the receiver's job.** Guaranteed Delivery produces duplicates by construction. "Exactly-once" exists only as an *effect* achieved by an Idempotent Receiver or a transactional scope, never as cross-boundary delivery.
4. **A database write plus a publish is two writes.** Without a Transactional Client (today, a transactional outbox and inbox), a crash between them loses or invents events. Treat any `commit(); publish();` sequence as a defect until proven otherwise.
5. **Every channel carrying business data needs a failure path.** Bounded retries with backoff, a Dead Letter Channel for undeliverable messages, an Invalid Message Channel (or a tagged DLQ) for unreadable ones, alerts on depth and age, and a redrive procedure.
6. **Order is per key, never global.** Partition, group, or session by entity key. Parallelism equals the number of active keys. Preserve order rather than repair it with a Resequencer.
7. **State is the expensive part.** Stateless routers scale and recover trivially. Aggregator, Resequencer, and Process Manager need durable storage, timeouts, late-arrival handling, and concurrency control. Introduce state only where the problem demands it.
8. **Asynchrony needs explicit plumbing.** Request-Reply needs a Return Address, a Correlation Identifier, a timeout, and a late-reply policy. Every message needs a unique ID; flows need correlation and trace context propagated by middleware, not by hand.
9. **Smart endpoints, dumb pipes.** Routing and transformation belong in small, owned components or broker-native rules, not in an ever-growing central hub. Scope any Canonical Data Model to a bounded context.
10. **Escalate deliberately.** Content-Based Router, then Routing Slip, then Process Manager. Choreography for independent reactions; orchestration once there is a compensation path or more than three or four coordinated steps.

## When to use / when not to

Use this skill when the work involves:

- Choosing between queues, topics, streams, RPC, files, or a shared database for an interaction.
- Designing asynchronous flows: fan-out, routing, split/aggregate, scatter-gather, sagas, partner or B2B intake, legacy adapters, CDC pipelines.
- Reviewing producer, consumer, or broker configuration code for reliability defects.
- Diagnosing duplicates, lost messages, stuck or poison messages, ordering violations, consumer lag, or growing queues.
- Translating between pattern vocabulary and a product (Kafka, RabbitMQ, SQS/SNS, EventBridge, Step Functions, Service Bus, Pub/Sub, NATS, Camel, Spring Integration).
- Teaching a pattern or untangling commonly confused pairs (Dead Letter Channel vs Invalid Message Channel, Message Filter vs Content Filter, Process Manager vs Routing Slip).

Do not use it, or use it lightly, when:

- The system is a single deployable with CRUD over one database. Do not add a broker, saga, or canonical model. Say so plainly.
- The question is in-process object design (GoF Observer, Strategy), UI event handling, or REST resource modeling with no integration concern.
- The caller genuinely needs a synchronous answer with low latency. Recommend RPC with timeouts, retries on idempotent operations, and circuit breakers, not request-reply over queues.

**Scale the advice to the problem.**

| Situation | Appropriate weight |
|---|---|
| One service, one team, one database | No messaging, or an in-process job queue. Shared Database is the service's own persistence. |
| A few background jobs (email, thumbnails) | One Point-to-Point Channel, Competing Consumers, DLQ, idempotent handlers. Nothing else. |
| Several services reacting to state changes | Event Messages on Publish-Subscribe Channels, outbox, Durable Subscribers, Idempotent Receivers, correlation IDs. |
| Multi-step business transaction with compensation | Add a Process Manager (prefer a durable-execution engine). |
| Many partners or formats, enterprise estate | Channel Adapters, Normalizer, bounded-context Canonical Data Model, Message Bus governance, System Management patterns. |

## Operating modes

Choose the mode from the request. If a request spans modes (for example "review this and propose a fix"), run them in sequence and keep each output section distinct.

| Signal in the request | Mode |
|---|---|
| "design", "how should we integrate", "architect", new feature or system | DESIGN |
| Code, config, a design doc, or an architecture to "review", "audit", "check" | REVIEW |
| A symptom: duplicates, missing messages, stuck queue, lag, out-of-order, timeouts | DIAGNOSE |
| "X or Y?", "should we", "compare", "which broker/pattern" | DECIDE |
| "what is", "explain", "difference between", "teach" | EXPLAIN |
| "how do I do pattern X on platform Y", "what pattern is this config" | MAP |

### DESIGN mode

Produce a named-pattern flow, not prose about messaging in general. Follow [design-workflow.md](references/design-workflow.md).

Ask only if truly missing and the answer would change the design (bundle into one short question):

- What data or behavior crosses the boundary, and in which direction?
- Does the initiator need an answer before it can proceed, and within what latency?
- Volume, payload size, and burst profile.
- Ordering, duplicate tolerance, and loss tolerance for the business outcome.
- Which systems can be changed, and which can only be adapted (files, DB, vendor API)?
- Existing platform constraints (cloud, broker already in use).

If the user has given enough to proceed, state assumptions and proceed rather than interrogating.

Procedure:

1. Classify each interaction by integration style using [tradeoffs.md](references/tradeoffs.md). Keep RPC for synchronous decisions; use Messaging for state propagation and deferrable work.
2. Name each message's intent (Command, Event, Document) and its owner. Commands get one owner; events get one publisher.
3. Choose channels: Point-to-Point vs Publish-Subscribe, Datatype Channel vs shared channel with Format Indicator, durability, retention, partition key. Use the channel checklist in [design-workflow.md](references/design-workflow.md).
4. Select routing and transformation patterns with [pattern-selector.md](references/pattern-selector.md). Prefer stateless and broker-native first.
5. Design the endpoints: Messaging Gateway and Service Activator to keep messaging out of domain code; Transactional Client (outbox/inbox) for every state-plus-message write; Idempotent Receiver everywhere; Competing Consumers sized to the downstream bottleneck.
6. Design failure paths per channel: retry policy with a cap and backoff, Dead Letter Channel, Invalid Message Channel, Message Expiration for perishable messages, redrive.
7. Design correlation and observability: message ID, Correlation Identifier, causation ID, `traceparent`, lag and age alerts, Wire Tap or Message Store where audit needs it.
8. Map to the user's platform with [platform-mapping.md](references/platform-mapping.md). Flag any product limit you cite as "verify current value".
9. Draw the flow using pattern names, per [message-flow-notation.md](references/message-flow-notation.md).
10. State the tradeoffs and what you deliberately left out.

Output format:

```
## Context and assumptions
## Integration flow (diagram)        <- mermaid or text, every node labelled with its pattern name
## Patterns used                     <- table: pattern | where | why | cost
## Channels                          <- table: name | P2P/PubSub | intent | key | durability | DLQ | retention
## Failure handling                  <- retries, DLQ/invalid, expiration, compensation, redrive
## Correlation and observability
## Platform mapping                  <- only if a platform is known; limits marked "verify"
## Tradeoffs and rejected alternatives
## Open questions
```

### REVIEW mode

Audit code, configuration, a design document, or an architecture. Use [review-checklist.md](references/review-checklist.md) for the full list and language-specific detection signals.

Always check these classic failures first, in this order:

1. **Dual writes**: a DB commit and a publish (or two publishes, or publish then API call) without outbox, CDC, or a transactional scope.
2. **No idempotency**: a handler with non-idempotent side effects (increments, inserts without unique keys, payments, emails) and no dedup or natural key.
3. **Missing poison/DLQ handling**: no max delivery count, no DLQ or dead-letter topic, a catch-all that swallows or requeues forever, no alert on DLQ depth.
4. **Unbounded or naive retries**: `while (true)` retry, retries without backoff or jitter, retrying validation errors, retry beyond a message's useful life.
5. **Ack/commit before processing**: auto-ack, auto-commit with async work, or ack before the DB commit.
6. **Missing correlation**: no message ID, no Correlation Identifier on replies or across a flow, trace context not propagated, business key used as a correlation ID.
7. **Ordering assumptions**: global-order expectations with Competing Consumers, lifecycle events split across channels, no partition key, unordered async completion.
8. **Chatty or chained RPC that should be messaging**: synchronous call chains, fire-and-forget work done as RPC, fan-out to known consumers by sequential calls.

Then check the rest of the checklist: request-reply timeouts and late replies, Aggregator and Resequencer state and timeouts, Return Address validation, Claim Check lifecycle, schema evolution, broker and lease settings, security of control and reply channels.

Severity:

| Level | Meaning |
|---|---|
| **Critical** | Data loss, duplicate business effects (money, inventory, notifications), corruption, or security exposure under normal failures such as a crash or redelivery. |
| **Major** | Correctness or availability degrades under load, partial outage, or deploy; missing operability that will turn an incident into data loss. |
| **Minor** | Maintainability, naming, observability gaps, or cost, with no correctness impact. |

Output format:

```
## Summary                 <- 2-4 lines: overall verdict, count by severity
## Findings
### [Critical|Major|Minor] <short title>
- Where: file:line or component
- What happens: concrete failure scenario (crash here -> consequence)
- Pattern: the pattern that is missing or misapplied (link)
- Fix: specific change, with a short code or config sketch when useful
## What is already right   <- brief; do not pad
## Questions                <- facts you could not determine from the material
```

Report only findings you can support from the material. Mark inferences as such. Do not invent line numbers.

### DIAGNOSE mode

Go from symptom to mechanism to pattern. Use the smell catalogue in [anti-patterns.md](references/anti-patterns.md).

Procedure:

1. Restate the symptom precisely: what is duplicated, lost, late, reordered, or stuck; since when; correlated with deploys, load, retries, or rebalances?
2. Locate the hop: producer, broker, consumer, downstream side effect. Ask for the minimum facts to discriminate (ack mode, lease or visibility timeout vs processing time, retry config, partition key, consumer count).
3. Enumerate candidate mechanisms, most likely first, each with a test that confirms or rules it out (metric, log query, config value, reproduction).
4. Name the root cause in pattern terms: the pattern absent or misapplied.
5. Prescribe the fix as patterns plus concrete changes; add a containment step (pause consumer via Control Bus, redrive, dedupe after the fact) if harm is ongoing.
6. Name the regression guard: a test that delivers every message twice, a lag alert, a DLQ-depth alert.

Quick symptom map (details in [anti-patterns.md](references/anti-patterns.md)):

| Symptom | First suspects |
|---|---|
| Duplicate side effects after deploys or slow periods | Lease/visibility timeout shorter than processing, rebalance before commit, no Idempotent Receiver |
| Events missing downstream, state committed | Dual write without outbox; ack before processing; non-durable subscription |
| One partition or queue stuck, others fine | Poison message without max delivery count or DLQ; hot key |
| Updates applied out of order | Competing Consumers on unkeyed channel; lifecycle split across Datatype Channels; DLQ skip without parking the key |
| Requestor times out but work completed | Reply lost, late reply discarded, reply routed to wrong instance (Return Address) |
| Aggregator never emits or memory grows | No completion timeout, lost fragment, in-memory repository, fragments on different instances |
| Queue age climbing, no errors | Consumer under-provisioned vs downstream, prefetch hoarding, silent filter or selector stranding |

Output format:

```
## Symptom (restated)
## Most likely causes        <- ranked; each with "confirm by:" and "rule out by:"
## Root cause in pattern terms
## Fix                       <- immediate containment, then structural fix
## Regression guard
## Facts needed              <- only if diagnosis is not yet decisive
```

### DECIDE mode

Compare options with explicit criteria. Use [tradeoffs.md](references/tradeoffs.md).

Procedure:

1. Restate the decision and the forces that matter for this user (latency, coupling, ordering, team ownership, operability, cost, lock-in).
2. List the real options, including "do less" (no broker, keep RPC, keep the file drop).
3. Score each option against the criteria with a short reason, not a number unless asked.
4. Recommend one option with the conditions under which it holds and the signals that would reverse it.
5. Name the cost the user is accepting.

Output format:

```
## Decision and forces
## Options                   <- table: option | strengths | costs | fits when
## Recommendation            <- one option, why, and what it costs
## Reverse this decision if
```

### EXPLAIN mode

Teach a pattern or distinction at the user's level.

Procedure:

1. Gauge the level from the wording (new to messaging, practitioner, architect). Ask only if the explanation would differ materially.
2. Give the intent in one sentence, then the problem it solves and why the naive approach fails.
3. Show a small concrete example (an order flow, a payment) and, if useful, a five-line diagram.
4. Name the commonly confused neighbor and the distinguishing question (see [glossary.md](references/glossary.md)).
5. Mention one modern implementation and one pitfall. Mark book canon versus later practice.

Keep it short unless asked for depth. Read the specific catalog section before explaining details of a less common pattern.

### MAP mode

Translate between patterns and products. Use [platform-mapping.md](references/platform-mapping.md), then the catalog's "Modern Implementations" section for the pattern. State which semantics the product does not give you (for example, Kafka has no broker-side selector and no broker DLQ; SQS has no per-message TTL). Flag version-sensitive features and limits for verification.

## Decision rules

Each rule links to the catalog section that justifies it.

1. Use RPC only when the caller cannot proceed without the answer; send anything it does not need to wait for as a message. [Integration styles](references/catalog/01-integration-styles.md#when-the-other-styles-are-still-the-right-call)
2. Never share a database across team or service boundaries; inside one bounded context it is just persistence. [Shared Database](references/catalog/01-integration-styles.md#shared-database)
3. Put commands on Point-to-Point Channels with exactly one owning consumer; never broadcast a command. [Command Message](references/catalog/04-message-construction.md#command-message)
4. Publish events in past tense on Publish-Subscribe Channels; if the publisher cares that a specific consumer acts, it is a command. [Event Message](references/catalog/04-message-construction.md#event-message)
5. Make every receiver an Idempotent Receiver; commit the dedup record in the same transaction as the business change. [Idempotent Receiver](references/catalog/07-messaging-endpoints.md#idempotent-receiver)
6. Replace every DB-commit-then-publish with a transactional outbox (or CDC); replace consume-then-write with an inbox. [Outbox and inbox](references/catalog/07-messaging-endpoints.md#outbox-and-inbox-the-modern-transactional-client--idempotent-receiver)
7. Treat broker "exactly-once" features as duplicate-volume reducers, not correctness guarantees; Kafka EOS covers Kafka-to-Kafka only. [Kafka EOS scope](references/catalog/07-messaging-endpoints.md#kafka-exactly-once-semantics-eos-what-it-does-and-doesnt-cover)
8. Ack or commit only after the work and its state change are durable. [Message Endpoint](references/catalog/02-messaging-systems.md#message-endpoint)
9. Give every business channel a max delivery count, backoff retries, a Dead Letter Channel, a depth/age alert, and a redrive path. [Dead Letter Channel](references/catalog/03-messaging-channels.md#dead-letter-channel)
10. Send unparseable or schema-violating messages to an Invalid Message Channel without retrying; send business rejections as replies or events, not to any quarantine. [Invalid Message Channel](references/catalog/03-messaging-channels.md#invalid-message-channel)
11. Set lease, visibility timeout, or ack deadline above p99 processing time, and extend it for slow work. [Point-to-Point Channel](references/catalog/03-messaging-channels.md#point-to-point-channel)
12. Key by entity for ordering; keep one entity's lifecycle events on one channel with a type header. [Channel Design Checklist](references/catalog/03-messaging-channels.md#channel-design-checklist)
13. If an ordered key's message is dead-lettered, park or halt that key rather than processing its successors. [Dead Letter Channel](references/catalog/03-messaging-channels.md#dead-letter-channel)
14. Every Request-Reply has a Return Address, a Correlation Identifier set from the request's unique ID, a timeout, request expiration equal to that timeout, and a defined late-reply path. [Request-Reply](references/catalog/04-message-construction.md#request-reply)
15. Generate message IDs once at the producer and persist them with the outbox row; reuse them on retry. [Idempotent Receiver](references/catalog/07-messaging-endpoints.md#idempotent-receiver)
16. Give every Content-Based Router a default branch to an observable channel; make predicates mutually exclusive. [Content-Based Router](references/catalog/05-message-routing.md#content-based-router)
17. Every Aggregator gets a persistent repository, a completion condition plus a timeout, idempotent fragment handling, and closed-group tracking for late arrivals. [Aggregator](references/catalog/05-message-routing.md#aggregator)
18. Prefer stateless and broker-native routing (bindings, subscription filters, EventBridge rules) before custom router services. [Choosing a Router](references/catalog/05-message-routing.md#choosing-a-router)
19. Use a Routing Slip when the step sequence is known at entry; use a Process Manager when it depends on intermediate results, waits, timers, or compensation. [Orchestration vs. Choreography](references/catalog/05-message-routing.md#orchestration-vs-choreography)
20. Use a durable-execution engine for Process Managers rather than hand-rolled saga tables. [Process Manager](references/catalog/05-message-routing.md#process-manager)
21. Use a Claim Check for large or sensitive payloads; size the blob TTL to at least message retention plus DLQ retention plus replay window. [Claim Check](references/catalog/06-message-transformation.md#claim-check)
22. Scope a Canonical Data Model to a bounded context; translate at anti-corruption layers between contexts. [CDM debate](references/catalog/06-message-transformation.md#canonical-data-model-the-enterprise-debate)
23. Version payloads with a Format Indicator and registry compatibility rules; use transitive modes for any replayed topic. [Schema evolution](references/catalog/06-message-transformation.md#schema-evolution-and-translation-today)
24. Put perishable commands (OTPs, quotes, offers) under Message Expiration; never put a TTL on business facts. [Message Expiration](references/catalog/04-message-construction.md#message-expiration)
25. Size Competing Consumers to the downstream bottleneck, not to CPU; on Kafka, parallelism is capped by partitions. [Competing Consumers](references/catalog/07-messaging-endpoints.md#competing-consumers)
26. Use one durable subscription per logical service, with instances competing inside it; never a random consumer group per pod. [Durable Subscriber](references/catalog/07-messaging-endpoints.md#durable-subscriber)
27. Keep control traffic on separate, authenticated channels; make control commands declarative and idempotent. [Control Bus](references/catalog/08-system-management.md#control-bus)
28. Treat Wire Tap copies and Message Stores as at least as sensitive as the source; filter PII before the copy leaves. [Wire Tap](references/catalog/08-system-management.md#wire-tap)
29. Alert on consumer lag in time or age of oldest message, not raw depth. [Consumer-lag monitoring](references/catalog/08-system-management.md#consumer-lag-monitoring)
30. Validate any Return Address, recipient list, or routing slip supplied in a message against an allowlist. [Return Address](references/catalog/04-message-construction.md#return-address)

## Routing table

References are read on demand. Do not preload the catalog. For any pattern-selection question, read [pattern-selector.md](references/pattern-selector.md) first, then open only the catalog sections it points to.

| Need | Read |
|---|---|
| Which pattern solves this problem or symptom | [pattern-selector.md](references/pattern-selector.md), then the linked catalog section |
| Step-by-step design and an output template | [design-workflow.md](references/design-workflow.md) |
| Reviewing code, config, or a design; grep signals per language | [review-checklist.md](references/review-checklist.md) |
| Diagnosing a smell or production symptom | [anti-patterns.md](references/anti-patterns.md) |
| Comparing options (style, channel, orchestration, broker, CDM) | [tradeoffs.md](references/tradeoffs.md) |
| Precise definitions, confused pairs | [glossary.md](references/glossary.md) |
| Pattern to Kafka/RabbitMQ/AWS/Azure/GCP/NATS/Camel/Spring | [platform-mapping.md](references/platform-mapping.md) |
| Drawing a flow in text or mermaid with pattern names | [message-flow-notation.md](references/message-flow-notation.md) |
| Provenance, canon vs extensions, known uncertainties | [sources.md](references/sources.md) |
| Full detail on one pattern (forces, pitfalls, implementations) | The pattern's section in `references/catalog/` (index: [00-overview.md](references/catalog/00-overview.md)) |
| Delivery guarantees, outbox/inbox, Kafka EOS | [Delivery Semantics in Practice](references/catalog/07-messaging-endpoints.md#delivery-semantics-in-practice) |
| Envelope fields and which pattern each serves | [Anatomy of a Well-Formed Message](references/catalog/04-message-construction.md#anatomy-of-a-well-formed-message) |
| Observability, lag, redrive, replay | [From System Management to Modern Observability](references/catalog/08-system-management.md#from-system-management-to-modern-observability) |

## Guardrails

- **Name patterns precisely.** Use the catalog names exactly ("Publish-Subscribe Channel", not "pubsub pattern"; "Idempotent Receiver", not "dedupe pattern"). When a product term differs (topic, exchange, subscription), give both once.
- **Keep the skill's internals out of the answer.** The reference and catalog files are for you, not the user. Attribute the pattern names to Hohpe and Woolf's *Enterprise Integration Patterns*; do not cite file paths, anchors, `references/...` or "this skill" in answers, unless the user is working in this repository and asks where something lives.
- **Honor the user's constraints.** A stated word limit, audience, language or format overrides the default output format. When a word limit is given, count and trim to fit it.
- **Always state tradeoffs and costs.** Every recommended pattern costs something: a hop, a component to operate, state to persist, a governance process. Say what, and what the user gets for it.
- **Scale the advice to the problem.** Recommend the smallest set of patterns that makes the flow correct. Explicitly decline patterns that do not pay for themselves; restraint is a valid answer. Keep restraint answers short and proportionate.
- **Distinguish canon from later extensions.** Book canon: the 65 patterns. Later or community extensions: transactional outbox and inbox, sagas as a term, CDC, event-carried state transfer and event notification (Fowler), CloudEvents, schema registries, the anti-corruption layer (DDD), durable execution, Kafka share groups. Label extensions as such.
- **Flag uncertainty; never invent.** Do not fabricate book quotes, page numbers, chapter numbers, figure numbers, or product features, flags, or limits. If unsure whether a product supports something, say so and say how to check.
- **Verify version-specific vendor claims before asserting them.** Message size limits, retention maxima, dedup windows, quota numbers, and newer features change. Present them as "as of the catalog; verify current documentation" unless verified in this session. See [sources.md](references/sources.md).
- **Independent synthesis.** Write in your own voice. Do not present output as Hohpe's or Woolf's opinion, and do not reproduce long passages from the book.
- **Stay within the material.** In REVIEW, cite what is in the code or document; mark inferences. In DIAGNOSE, distinguish confirmed facts from hypotheses.
- **Do not change systems.** Recommend purges, redrives, offset resets, and replays with their risks; do not present destructive operations as routine.

## Related skills

Hand off or combine when the request crosses into a neighbor's territory:

- **designing-data-intensive-applications**: replication, partitioning, log-based storage, stream-processing semantics, consistency models beneath the broker.
- **microservices-patterns**: service decomposition, saga and outbox implementation detail inside services, API composition, CQRS.
- **domain-driven-design**: bounded contexts, context maps, anti-corruption layers, and published languages that decide where translation belongs.
- **domain-modeling-made-functional**: typing message contracts and workflows so illegal states and invalid messages are unrepresentable.
- **event-modeling**: discovering commands, events, and read models from business timelines before choosing channels.
- **test-driven-development**: driving handlers, translators, and routers with tests, including deliver-twice and out-of-order tests.
