# Sources, provenance, and verification

## Provenance and scope

This skill is an independent synthesis based on Gregor Hohpe and Bobby Woolf, *Enterprise Integration Patterns: Designing, Building, and Deploying Messaging Solutions* (Addison-Wesley, 2003), and on a companion deep dive written for this package (`references/catalog/`). It is not an official product of the authors or publisher and is not endorsed by them. The instructions, decision rules, checklists, worked examples, and notation conventions are original adaptations.

The book itself is not included. The catalog summarizes each of the 65 patterns in its own words and maps them to modern platforms; it is not the book's text and may differ from the authors' wording or emphasis. When exact wording or the authors' own position matters, consult the book or the companion site, and do not present the catalog's phrasing as a quotation.

## Canon vs later extensions

Distinguish these explicitly when explaining or recommending.

| Canon (the 2003 catalog) | Later or community extension | Relationship |
|---|---|---|
| [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) | Transactional outbox and inbox | Outbox/inbox implement DB-plus-messaging atomicity without XA |
| [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) | Inbox tables, Lambda Powertools idempotency, broker dedup windows | Implementations and partial substitutes |
| [Process Manager](catalog/05-message-routing.md#process-manager), [Routing Slip](catalog/05-message-routing.md#routing-slip) | Sagas (term), durable execution engines (Temporal, Step Functions, Durable Functions) | Orchestrated and choreographed sagas map onto these patterns |
| [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter) | Change data capture (Debezium, DMS, Datastream) | CDC is a modern inbound adapter |
| [Event Message](catalog/04-message-construction.md#event-message) push/pull models | Event notification and event-carried state transfer (Martin Fowler's terms) | Renamed and refined vocabulary |
| [Message Store](catalog/08-system-management.md#message-store) | Event sourcing, log retention, archive/replay | Store becomes system of record in event sourcing |
| [Message History](catalog/08-system-management.md#message-history) | OpenTelemetry trace context, W3C `traceparent` | Out-of-band tracing replaces in-message history |
| [Envelope Wrapper](catalog/06-message-transformation.md#envelope-wrapper), [Format Indicator](catalog/04-message-construction.md#format-indicator) | CloudEvents, schema registries, compatibility modes | Standardized envelopes and foreign-key format indicators |
| [Message Translator](catalog/02-messaging-systems.md#message-translator), [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model) | Anti-corruption layer, published language, bounded contexts (Domain-Driven Design) | Modern placement and scoping of translation |
| [Control Bus](catalog/08-system-management.md#control-bus), [Detour](catalog/08-system-management.md#detour), [Test Message](catalog/08-system-management.md#test-message) | Feature flags, dynamic configuration, synthetic monitoring, canaries | Platform capabilities carrying the same intent |
| [Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers), [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) | Log-based consumer groups, Kafka share groups (KIP-932) | The book predates log-based brokers; mappings are interpretive |
| [Message Bus](catalog/03-messaging-channels.md#message-bus), [Message Broker](catalog/05-message-routing.md#message-broker) | ESB backlash, "smart endpoints, dumb pipes", data mesh ownership | Later guidance on governance and placement |

"Beyond the 2003 catalog" in [00-overview.md](catalog/00-overview.md#beyond-the-2003-catalog) also notes Hohpe's planned second volume on conversation patterns, partly published as essays on the companion site. Treat those as related but outside the 65-pattern canon.

## Concept map to the catalog

| Book area (by category) | Catalog file | Main skill references |
|---|---|---|
| Integration styles | [01-integration-styles.md](catalog/01-integration-styles.md) | tradeoffs, pattern-selector §1 |
| Messaging systems (root patterns) | [02-messaging-systems.md](catalog/02-messaging-systems.md) | pattern-selector §1, glossary |
| Messaging channels | [03-messaging-channels.md](catalog/03-messaging-channels.md) | design-workflow step 4, review-checklist |
| Message construction | [04-message-construction.md](catalog/04-message-construction.md) | design-workflow step 3, message-flow-notation |
| Message routing | [05-message-routing.md](catalog/05-message-routing.md) | pattern-selector §4, tradeoffs §6-7 |
| Message transformation | [06-message-transformation.md](catalog/06-message-transformation.md) | pattern-selector §5, tradeoffs §12-13 |
| Messaging endpoints | [07-messaging-endpoints.md](catalog/07-messaging-endpoints.md) | review-checklist, anti-patterns |
| System management | [08-system-management.md](catalog/08-system-management.md) | design-workflow step 8 |

Refer to book content by pattern and category names. Do not cite page, chapter, or figure numbers unless the user supplies the book and you have checked them.

## How the catalog is organized

Every pattern entry in `references/catalog/` has the same sections, so you can jump to the part a question needs instead of reading the whole entry:

| Section | Read it for |
|---|---|
| Intent | One-sentence definition (EXPLAIN mode) |
| Problem, Forces | Why the naive approach fails; what the pattern trades off |
| Solution | Mechanics, usually with a diagram |
| Proper Use Cases | Concrete scenarios to match against the user's situation |
| When Not to Use / Pitfalls | Review findings and anti-patterns |
| Design Considerations | Ordering, idempotency, state, and variant choices |
| Modern Implementations | Product and framework constructs (verify version-specific details) |
| Related Patterns | Neighbors and compositions |

Cross-cutting essays worth knowing by name:

| Essay | Location | Use for |
|---|---|---|
| Comparing the Four Styles | [01-integration-styles.md](catalog/01-integration-styles.md#comparing-the-four-styles) | Style decisions; when non-messaging styles still win |
| Channel Design Checklist | [03-messaging-channels.md](catalog/03-messaging-channels.md#channel-design-checklist) | Creating a channel: semantics, naming, retention, ownership |
| Kafka blurs the queue/topic line | [03-messaging-channels.md](catalog/03-messaging-channels.md#kafka-blurs-the-queuetopic-line) | Mapping channel semantics onto log-based brokers |
| Anatomy of a Well-Formed Message | [04-message-construction.md](catalog/04-message-construction.md#anatomy-of-a-well-formed-message) | Envelope fields and the pattern each serves |
| Choosing a Router | [05-message-routing.md](catalog/05-message-routing.md#choosing-a-router) | Router decision table and tree |
| Orchestration vs. Choreography | [05-message-routing.md](catalog/05-message-routing.md#orchestration-vs-choreography) | Saga style decisions |
| Schema Evolution and Translation Today | [06-message-transformation.md](catalog/06-message-transformation.md#schema-evolution-and-translation-today) | Registries, compatibility modes, anti-corruption layers |
| Canonical Data Model: The Enterprise Debate | [06-message-transformation.md](catalog/06-message-transformation.md#canonical-data-model-the-enterprise-debate) | CDM scope decisions |
| Delivery Semantics in Practice | [07-messaging-endpoints.md](catalog/07-messaging-endpoints.md#delivery-semantics-in-practice) | Guarantees, outbox/inbox, Kafka EOS limits |
| Consumer Scaling Cheat Sheet | [07-messaging-endpoints.md](catalog/07-messaging-endpoints.md#consumer-scaling-cheat-sheet) | Per-platform parallelism, ordering scope, backpressure knobs |
| From System Management to Modern Observability | [08-system-management.md](catalog/08-system-management.md#from-system-management-to-modern-observability) | Tracing, lag, redrive, replay testing |

## Known uncertainties

These are the places where the skill's material is most likely to be wrong, outdated, or contested. Flag them when they matter to an answer.

1. **Product limits and quotas change.** Message size limits, retention maxima, dedup windows, batch sizes, throughput quotas, and default settings vary by version, tier, and region, and vendors revise them. Example: the SQS maximum message size was long 256 KiB and older material still cites it. AWS raised it to 1 MiB (1,048,576 bytes, attributes included) for standard and FIFO queues on 4 August 2025 ([announcement](https://aws.amazon.com/about-aws/whats-new/2025/08/amazon-sqs-max-payload-size-1mib/)). Verified on 14 October 2026 against the [SQS message quotas page](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/quotas-messages.html); the catalog now states 1 MiB throughout. Verify again before relying on it.
2. **Newer platform features.** Kafka share groups (KIP-932), the KIP-848 consumer rebalance protocol, Pub/Sub exactly-once delivery and single message transforms, NATS per-message TTL, and RabbitMQ default delivery limits on quorum queues depend on version and maturity. Check release notes for the version in use.
3. **Framework APIs evolve.** Spring Integration's control bus moved from expressions toward named commands; Spring's `ChainedTransactionManager` is deprecated; Kafka Streams renamed `branch()` to `split()`; tool names change (Benthos became Redpanda Connect). Check the user's library version.
4. **"Exactly-once" marketing.** Vendor features named exactly-once have specific scopes. Never extend them to side effects outside that scope without checking the documentation.
5. **Interpretive mappings.** The book was written for JMS, MSMQ, TIBCO, and WebSphere MQ. Mapping its patterns onto logs (Kafka, Kinesis), serverless triggers, and workflow engines involves judgment; reasonable practitioners differ, for example on whether a Kafka consumer group "is" a Durable Subscriber.
6. **Overloaded terms.** "Broker", "bus", "dynamic router", and "saga" each have several meanings across books and products. Define the sense in use.
7. **Catalog wording is not the book's.** The catalog is a secondary summary and may contain errors.
8. **Security-sensitive defaults.** Defaults such as auto-commit, auto-ack, requeue-on-reject, and topic auto-creation differ between clients and versions. Confirm in the code or configuration before reporting a default as a finding.

### Confidence by kind of claim

Calibrate how firmly to state something by what kind of claim it is.

| Kind of claim | Confidence | How to state it |
|---|---|---|
| Pattern definitions, forces, and the problems they solve | High (stable since 2003) | State directly; attribute the pattern language to the book |
| Delivery-semantics reasoning (at-least-once, duplicates, dual writes, Two Generals) | High (follows from failure analysis) | State directly; offer a failure scenario as evidence |
| Design heuristics (outbox by default, orchestration once compensation appears, bounded-context CDMs) | Medium-high (widely shared practice, still judgment) | State as a recommendation with its conditions |
| Which product construct implements a pattern | Medium (products evolve; mappings are interpretive) | State with the product name; note semantic gaps |
| Product defaults, limits, quotas, and newer features | Low until verified | Label "verify current documentation" or check first |
| What the authors personally meant or would recommend today | Low without the book | Avoid; describe the catalog's synthesis instead |

### Version-sensitive claims used in this skill

The references rely on these facts. Each is plausible as of the catalog but should be re-checked before it decides anything.

| Claim | Where the skill uses it | What to check |
|---|---|---|
| SQS message size limit of 1 MiB (verified 14 October 2026) | Claim Check guidance, platform limits | AWS SQS quotas page |
| SNS message size: 256 KiB default, opt-in up to 1 MiB per topic via `MaximumMessageSize` since 18 September 2026 (verified 14 October 2026) | Claim Check guidance, platform limits | [SNS large message payloads](https://docs.aws.amazon.com/sns/latest/dg/large-message-payloads.html) |
| SQS FIFO dedup window of 5 minutes | Idempotency tradeoffs | AWS SQS FIFO documentation |
| SQS retention maximum of 14 days; DLQ retention measured from original enqueue time | DLQ retention advice | AWS SQS dead-letter queue documentation |
| Lambda event source mapping visibility-timeout guidance | Config review signals | AWS Lambda with SQS documentation |
| Kafka idempotent producer on by default since 3.0 | Producer review | Kafka and client-library release notes |
| Kafka share groups (KIP-932) availability | Competing Consumers mapping | Kafka release notes and vendor support |
| Pub/Sub retention defaults, filter immutability, exactly-once delivery scope | Pub/Sub mapping | Google Cloud Pub/Sub documentation |
| Service Bus size limits by tier, duplicate detection window | Azure mapping | Azure Service Bus quotas documentation |
| RabbitMQ quorum queue delivery limit default | DLQ config review | RabbitMQ release notes for the deployed version |
| EventBridge retry window and targets per rule | EventBridge mapping | Amazon EventBridge quotas |
| NATS default max payload, per-message TTL support | NATS mapping | NATS server documentation |
| Celery, kafka-go, Spring AMQP acknowledgement defaults | Language detection signals | Library documentation for the version in use |

## How to verify

- **Vendor limits and features**: read the current vendor documentation page for quotas or limits and the release notes for the version in use. If you cannot check, say "verify current documentation" next to the number.
- **Client defaults**: read the configuration or the client library's documented defaults for the exact version in the lockfile or build file.
- **Behavior under failure**: propose a small experiment (kill a consumer mid-handler, deliver every message twice, pause a consumer past its lease) rather than asserting behavior.
- **Book content**: consult the book or the companion site; summarize in your own words; do not fabricate quotations, page numbers, or figure references.
- **Extensions**: cite their originators by name when relevant (Fowler for event notification and event-carried state transfer; Domain-Driven Design for anti-corruption layers and published languages).

## Public references

These support attribution and further reading; they are not runtime dependencies.

- Gregor Hohpe and Bobby Woolf. *Enterprise Integration Patterns: Designing, Building, and Deploying Messaging Solutions*. Addison-Wesley, 2003.
- [Enterprise Integration Patterns companion site](https://www.enterpriseintegrationpatterns.com/): pattern summaries and later essays by Gregor Hohpe.
- [Apache Camel: Enterprise Integration Patterns](https://camel.apache.org/components/latest/eips/enterprise-integration-patterns.html): Camel's EIP reference.
- [Spring Integration reference documentation](https://docs.spring.io/spring-integration/reference/).
- Martin Fowler. [What do you mean by "Event-Driven"?](https://martinfowler.com/articles/201701-event-driven.html), 2017. Event notification and event-carried state transfer.
- Chris Richardson. [Pattern: Transactional outbox](https://microservices.io/patterns/data/transactional-outbox.html).
- [CloudEvents specification](https://cloudevents.io/).
- [W3C Trace Context](https://www.w3.org/TR/trace-context/).
- [OpenTelemetry semantic conventions for messaging](https://opentelemetry.io/docs/specs/semconv/messaging/).
- [Amazon SQS message quotas](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/quotas-messages.html): check current size and retention limits here.

## Optional consultation of the book

If the user supplies a copy of the book or a passage, consult only the part a question needs: a disputed definition, the authors' rationale, or exact attribution. Search by pattern name, then read enough surrounding text to capture qualifications. Summarize in your own words; quote only short excerpts when the user needs exact wording, and cite them by pattern and section name. Do not assume a personal file path exists on another machine, and do not search unrelated folders for a copy.

When the book and the catalog disagree, prefer the book for what the authors said and the catalog (with verification) for how products behave today. Say which you are relying on.

## Attribution

The pattern names and the structure of the pattern language come from Hohpe and Woolf's book. This package's guidance, wording, examples, and conventions are independent work licensed under the repository's MIT license. That license does not cover the book or third-party works referenced here. Keep full copies of the book or other copyrighted sources out of the repository.
