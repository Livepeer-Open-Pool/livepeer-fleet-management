# Message Routing

Routing patterns decide *where a message goes next* without making the sender or the receiver responsible for that decision. They are refinements of the generic [Message Router](02-messaging-systems.md#message-router): some pick one destination, some pick many, some break messages apart or stitch them back together, and the most powerful ones keep state across many messages to coordinate a whole business process. This chapter gets used more than any other in the book because every integration that grows past two systems eventually has to answer "who should get this, in what order, and how do I put the results back together?"

**Patterns in this file:**

- [Content-Based Router](#content-based-router)
- [Message Filter](#message-filter)
- [Dynamic Router](#dynamic-router)
- [Recipient List](#recipient-list)
- [Splitter](#splitter)
- [Aggregator](#aggregator)
- [Resequencer](#resequencer)
- [Composed Message Processor](#composed-message-processor)
- [Scatter-Gather](#scatter-gather)
- [Routing Slip](#routing-slip)
- [Process Manager](#process-manager)
- [Message Broker](#message-broker)
- [Choosing a Router](#choosing-a-router)
- [Orchestration vs. Choreography](#orchestration-vs-choreography)

---

## Content-Based Router

> **Intent:** Inspect each message and forward it to exactly one of several output channels based on data in its body or headers.

### Problem

A single logical operation, say "fulfil this order", is implemented by several physical systems. Digital goods are fulfilled by a licensing service, physical goods by a warehouse system, and gift cards by a third-party API. The sender knows only that it has an order; it should not have to know which back end handles which product line, and it certainly should not have to change when a fourth fulfilment system appears. Yet *something* has to make the decision, and it has to make it per message, based on what is inside.

### Forces

- Senders should stay ignorant of the topology of receivers, or every topology change ripples back into producers.
- Pushing the decision into every receiver (each one ignoring what it does not handle) wastes bandwidth and makes "nobody handled it" invisible.
- Centralising the decision creates a component that must know about every destination, which is a coupling point of its own.
- The routing rule may need fields deep in the payload, which means parsing, which costs CPU and ties the router to a schema.
- Routing must be fast and deterministic; a router that occasionally sends a message nowhere is worse than no router.

### Solution

Insert a router between the producer and the candidate consumers. The router reads one or more attributes (a header, a field, a type indicator), evaluates an ordered set of predicates, and publishes the message unchanged to the channel attached to the first matching rule. A default branch catches everything else, usually feeding an [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel) or a human review queue.

```mermaid
flowchart LR
    P[Order Service] --> R{Content-Based Router}
    R -- "type = digital" --> A[Licensing Queue]
    R -- "type = physical" --> B[Warehouse Queue]
    R -- "type = giftcard" --> C[Gift Card Queue]
    R -- otherwise --> D[Invalid Message Channel]
```

The router is stateless: the decision depends only on the current message (and possibly on static configuration). That makes it trivially horizontally scalable with [Competing Consumers](07-messaging-endpoints.md#competing-consumers).

### Proper Use Cases

- **Product-line fulfilment:** an `OrderPlaced` command is routed to warehouse, licensing, or gift card processing based on `lineItem.fulfilmentType`.
- **Regional data residency:** customer records with `region = EU` go to an EU-hosted processing queue, everything else to the US cluster, satisfying GDPR placement rules without the producer knowing.
- **Priority lanes:** support tickets with `tier = enterprise` or `severity = P1` go to a low-latency queue with dedicated consumers; everything else lands in the standard queue.
- **Version routing during migrations:** messages carrying `schemaVersion = 2` go to the new consumer while `v1` messages continue to the legacy one, allowing a gradual cutover.
- **Insurance claims triage:** claims under a monetary threshold go to straight-through automated adjudication; larger or flagged claims go to an adjuster work queue.
- **Payment method dispatch:** card payments to the PSP adapter, ACH to the bank-file batcher, wallets to the wallet gateway.

### When Not to Use / Pitfalls

- **The router as a god object.** When rules grow to dozens of branches with business logic embedded in predicates, the router becomes an unowned business-rules engine. Push rules into configuration or a rules service, or split routing by domain.
- **Routing on payload when a header would do.** Deep-parsing large XML or JSON bodies to read one field costs real CPU. Have producers promote routing keys into headers (or use a [Format Indicator](04-message-construction.md#format-indicator)).
- **No default branch.** Unmatched messages silently dropped are the classic failure. Always route the "else" somewhere observable.
- **Overlapping predicates.** If two rules can match, the outcome depends on evaluation order, which is a bug waiting for a config reorder. Make rules mutually exclusive or explicitly ordered and tested.
- **When the consumers are really subscribers.** If more than one system legitimately cares, you want a [Recipient List](#recipient-list) or a [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel), not a router that picks one.

### Design Considerations

- **Predictive vs. reactive routing.** A content-based router is *predictive*: it must know every destination's capabilities up front. The alternative is broadcasting and letting each receiver filter (a [Message Filter](#message-filter) on each leg). Predictive routing is efficient and observable; reactive filtering is more decoupled but pushes the "who handles this" knowledge into many places.
- **Rule storage.** Hard-coded rules are fine for three branches that change annually. Beyond that, externalise them (a table, a feature flag, a DMN decision) and consider a [Dynamic Router](#dynamic-router).
- **Ordering.** If the input is ordered (e.g., a Kafka partition) and the outputs are separate queues, cross-branch ordering is lost. Usually that is fine because different branches are different concerns; if not, route by key so related messages share a branch.
- **Observability.** Emit a metric per branch. A sudden spike in the default branch is the earliest signal that a producer changed its schema.
- **Transactions.** Consume-and-forward should be atomic (a local transaction on a single broker, or Kafka's transactional consume-produce) or else idempotent downstream; otherwise a crash between ack and publish loses or duplicates the message.

### Modern Implementations

| Platform | Mechanism |
|---|---|
| Apache Camel | `.choice().when(header("type").isEqualTo("digital")).to(...).otherwise().to(...)` |
| Spring Integration | `@Router`, `HeaderValueRouter`, `PayloadTypeRouter`, `ExpressionEvaluatingRouter`; Java DSL `.route(...)` |
| RabbitMQ | Direct exchange (exact routing key), topic exchange (wildcard keys), headers exchange (match on header values); an *alternate exchange* acts as the default branch |
| Kafka Streams | `stream.split().branch((k, v) -> ..., Branched.withConsumer(...)).defaultBranch(...)`; or `to(TopicNameExtractor)` to compute the topic per record |
| AWS | EventBridge rules with content patterns; Step Functions `Choice` state; SNS filter policies (when only one subscriber should match) |
| Azure | Service Bus topic subscriptions with SQL or correlation filters; Logic Apps `Switch`/`Condition` |
| MuleSoft | `Choice` router |
| Apache NiFi | `RouteOnAttribute`, `RouteOnContent` processors |

```java
from("kafka:orders")
  .choice()
    .when(simple("${header.fulfilmentType} == 'digital'")).to("jms:licensing")
    .when(simple("${header.fulfilmentType} == 'physical'")).to("jms:warehouse")
    .otherwise().to("jms:invalid-orders");
```

### Related Patterns

- [Message Router](02-messaging-systems.md#message-router): the general pattern this specialises.
- [Message Filter](#message-filter): a degenerate router with one output and a discard.
- [Recipient List](#recipient-list): use instead when more than one destination may apply.
- [Dynamic Router](#dynamic-router): same idea, but the rule table is maintained at runtime by the recipients.
- [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel): the right home for the default branch.
- [Format Indicator](04-message-construction.md#format-indicator): a cheap header to route on instead of parsing the body.

---

## Message Filter

> **Intent:** Let a component drop messages it does not care about so that only relevant messages continue down a channel.

### Problem

A consumer subscribes to a channel that carries more than it needs. A promotions service listens to a product-updates topic, but only cares about price changes on items in active campaigns. The producer publishes for many audiences and should not tailor its output to each one. Without some way to discard irrelevant traffic, every consumer has to wrap its business logic in "is this for me?" checks, and those checks get duplicated, drift apart, and hide inside handlers where nobody can see what was thrown away.

### Forces

- Publishers want to emit once, generically; subscribers want only what is relevant.
- Filtering early saves bandwidth and processing; filtering late keeps the channel generic.
- Discarding data is irreversible. Silent discards make debugging miserable.
- Filters at the broker are cheap but limited in expressiveness; filters in code are expressive but cost a network hop and a deserialisation.

### Solution

Place a filter with one input and one output in the pipeline. It evaluates a predicate against each message; matches pass through unchanged, non-matches are dropped (or diverted to a discard channel). A filter is a [Content-Based Router](#content-based-router) with exactly one meaningful exit.

```
 product-updates        +---------------------------+        promo-price-changes
 ────────────────────▶  │ filter: changeType=PRICE  │ ────────────────────▶ Promotions Svc
                        │   AND sku IN activePromos │
                        +-------------+-------------+
                                      │ (no match)
                                      ▼
                                  discarded / metric
```

The filter can be *stateless* (predicate on the message alone) or *stateful*. The most common stateful filter is deduplication: drop a message whose ID was seen in the last N minutes, which is the core of an [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver).

### Proper Use Cases

- **Subscriber-side event selection:** a fraud service subscribes to all `PaymentAuthorized` events but only processes those above a risk-score threshold or from new devices.
- **Noise suppression in telemetry:** drop health-check pings and debug-level logs before they hit the expensive analytics pipeline.
- **Tenant isolation in a shared stream:** a per-tenant consumer filters a multi-tenant event topic down to `tenantId = X`.
- **Deduplication:** discard redeliveries from an at-least-once broker based on a message ID cache.
- **CDC trimming:** a Debezium change stream is filtered to drop updates where only `last_modified` changed, so downstream caches are not invalidated for no reason.
- **Feature-gated rollouts:** a new consumer only processes messages for customers in a beta cohort while the old consumer handles the rest (paired with the inverse filter on the old path).

### When Not to Use / Pitfalls

- **Filtering what should never have been published.** If every subscriber filters out the same 95%, the topic is too coarse. Split it into finer-grained [Datatype Channels](03-messaging-channels.md#datatype-channel) instead.
- **Silent loss.** Count what you drop, and in regulated flows, log or divert it. "Where did my message go?" is the top filter support ticket.
- **Inverted filter pairs that are not exact complements.** When two filters split a stream between old and new consumers, a gap or overlap in predicates loses or double-processes messages. Use a single router with two branches instead.
- **Stateful dedup with an unbounded window.** A dedup set that never expires is a memory leak; one that expires too soon lets duplicates through. Size the window to the broker's maximum redelivery horizon.

### Design Considerations

- **Where to filter.** Broker-side filtering (SNS filter policies, Service Bus SQL filters, Pub/Sub subscription filters, JMS selectors) avoids delivering unwanted messages at all, which is cheaper and reduces consumer load. Code-side filtering is more expressive. Prefer broker-side when the predicate fits on headers or attributes.
- **Filter vs. [Selective Consumer](07-messaging-endpoints.md#selective-consumer).** A filter is a separate pipeline step that removes messages from the flow. A selective consumer leaves unselected messages on the channel for someone else. On a queue, a selector can strand messages nobody selects; on a pub/sub channel, filtering is the natural model.
- **Filter vs. [Content Filter](06-message-transformation.md#content-filter).** A Message Filter drops whole messages; a Content Filter removes fields from a message. They are often confused.
- **Acknowledgement.** A dropped message must still be acked, or the broker redelivers it forever.
- **Ordering.** Filtering preserves the relative order of what passes, which is a nice property; downstream resequencing usually is not needed.

### Modern Implementations

- **Apache Camel:** `.filter(header("changeType").isEqualTo("PRICE")).to(...)`; `.idempotentConsumer(header("msgId"), repo)` for the dedup variant.
- **Spring Integration:** `@Filter`, `MessageFilter` with `discardChannel`; Java DSL `.filter(...)`.
- **AWS SNS:** subscription filter policies on message attributes or the payload body; non-matching messages are never delivered to that subscriber.
- **AWS EventBridge / EventBridge Pipes:** event patterns on rules; Pipes have an explicit filter step before enrichment.
- **Azure Service Bus:** SQL filters and correlation filters on topic subscriptions.
- **GCP Pub/Sub:** subscription filters on message attributes (set at subscription creation, immutable).
- **Kafka:** `KStream.filter()` / `filterNot()`; the Kafka Connect `Filter` SMT combined with predicates such as `TopicNameMatches` or `HasHeaderKey`.
- **JMS:** message selectors (an SQL-92 subset over headers and properties).
- **NATS:** the subject hierarchy and wildcards act as coarse filters; JetStream consumers add `filter_subject(s)`.

### Related Patterns

- [Content-Based Router](#content-based-router): a filter is the one-branch special case.
- [Selective Consumer](07-messaging-endpoints.md#selective-consumer): consumer-side filtering that leaves messages on the channel.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): stateful filtering of duplicates.
- [Content Filter](06-message-transformation.md#content-filter): removes data from a message, not messages from a stream.
- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): filters are what make broad pub/sub topics practical.
- [Recipient List](#recipient-list): the predictive alternative to broadcast-plus-filter.

---

## Dynamic Router

> **Intent:** Route messages using rules that the destinations themselves register and update at runtime, rather than rules baked into the router.

### Problem

A [Content-Based Router](#content-based-router) has to know every destination and what each one accepts. That is fine until destinations come and go: new regional processors are added, a partner integration is enabled for some customers, a tenant is migrated to a dedicated cluster. Every change means editing and redeploying the router, which is now a bottleneck owned by a team that has nothing to do with the destinations. We want the efficiency of predictive routing without hard-wiring its knowledge.

### Forces

- Routing must stay efficient (one hop, no broadcast) even as destinations churn.
- Destinations know best what they can handle; the router knows least.
- Runtime configurability introduces a second source of truth that can disagree with reality.
- Conflicting or stale registrations must resolve deterministically.
- The control plane must not become a single point of failure for the data plane.

### Solution

Give the router two inputs: the normal data channel and a **control channel**. Each potential recipient announces itself and its routing criteria on the control channel when it starts (and withdraws or updates when it changes). The router stores these registrations in a rule base and consults it for each incoming message. The router is still stateless with respect to *messages*; its state is the routing table.

```mermaid
flowchart LR
    subgraph Control Plane
      A1[Processor EU] -- "register: region=EU" --> CC[(Control Channel)]
      A2[Processor US] -- "register: region=US" --> CC
      A3[Processor APAC] -- "register: region=APAC" --> CC
    end
    CC --> RT[(Rule Base)]
    IN[Inbound Messages] --> DR{Dynamic Router}
    RT -. lookup .-> DR
    DR --> A1
    DR --> A2
    DR --> A3
```

Conflict resolution must be explicit: first registrant wins, last wins, most specific wins, or the router rejects ambiguous registrations.

### Proper Use Cases

- **Tenant-to-cluster mapping in SaaS:** when a large tenant is moved to a dedicated cell, the cell registers `tenantId = acme`; the router begins sending Acme's messages there without a deploy.
- **Partner onboarding:** each EDI partner adapter registers the trading-partner IDs it handles; new partners go live by deploying an adapter, not by editing a central router.
- **Plugin-style processors:** document-processing workers register the MIME types they support (PDF OCR, DOCX conversion, image thumbnailing); new formats are supported by adding a worker.
- **Canary and blue/green routing:** a control plane shifts specific customers or a percentage of keys to a new consumer version and back, as in service-mesh traffic splitting.
- **Geographic failover:** when a regional processor goes unhealthy it deregisters (or its lease expires) and the router redirects that region's traffic to a fallback.

### When Not to Use / Pitfalls

- **A handful of stable destinations.** The control plane is pure overhead if the rules change once a year. A config-driven content-based router is simpler.
- **Lost registrations.** If the router restarts and the control channel is not durable or replayable, it starts with an empty table. Persist the rule base, or use a compacted topic or KV store so it can be rebuilt.
- **Stale entries.** A recipient that crashes without deregistering keeps receiving traffic into a dead queue. Use leases and heartbeats with TTLs.
- **Undebuggable routing.** When rules come from many places, "why did this go there?" becomes hard. Log the matched rule ID with each routing decision and expose the current table on a [Control Bus](08-system-management.md#control-bus).
- **Confusing it with Camel's `dynamicRouter`.** In Camel, `.dynamicRouter()` calls a bean repeatedly to compute the *next* hop until it returns null, which is closer to a computed [Routing Slip](#routing-slip). The book's Dynamic Router is about a self-configuring rule table.

### Design Considerations

- **Rule base storage.** Options are in-memory with replay from a compacted Kafka topic, a KV store (etcd, Consul, Redis), or a database. Compacted topics are elegant: the latest registration per recipient key is the current table, and any router replica can rebuild it.
- **Consistency across replicas.** Multiple router instances must converge on the same table. Eventual consistency usually suffices, but during convergence messages may go to the old destination; make destinations idempotent or tolerant.
- **Security.** A control channel that anyone can write to is a hijack vector. Authenticate registrations.
- **Fallback.** Always define a default destination for keys no one has claimed.
- **Relation to service discovery.** In request/response systems this pattern is everywhere under other names: Envoy xDS, Consul service registration, Kubernetes Endpoints. Messaging just applies the same idea to channels.

### Modern Implementations

- **Apache Camel:** `.recipientList(method(registryBean, "lookup"))` backed by a registry populated from a control route is the closest match to the book's meaning; `.dynamicRouter(method(bean))` implements a computed next-hop loop instead.
- **Spring Integration:** routers support runtime mapping changes via `setChannelMapping()` and can be manipulated over a Control Bus; Java DSL `.route(..., m -> m.channelMapping(...))`.
- **Kafka Streams:** a `GlobalKTable` built from a compacted `routing-rules` topic, joined against the stream and used in `to(TopicNameExtractor)` to pick the output topic.
- **AWS:** EventBridge rules created and updated by consumers through infrastructure-as-code or API calls; AppConfig or DynamoDB-backed lookup tables read by a Lambda router.
- **Service meshes (Istio, Linkerd, Envoy):** control-plane-driven routing tables are the synchronous cousin of this pattern.
- **Feature-flag platforms (LaunchDarkly, Unleash, OpenFeature providers):** often serve as the rule base for which consumer handles which cohort.

### Related Patterns

- [Content-Based Router](#content-based-router): same routing behaviour, static rules.
- [Control Bus](08-system-management.md#control-bus): the natural home for the control channel and for inspecting the rule table.
- [Recipient List](#recipient-list): can also be dynamic when its list is computed from registrations.
- [Routing Slip](#routing-slip): what Camel's `dynamicRouter` actually resembles.
- [Message Broker](#message-broker): brokers frequently embed dynamic routing tables.

---

## Recipient List

> **Intent:** Send a copy of each message to a set of destinations computed per message, where the set may contain zero, one, or many recipients.

### Problem

Some messages matter to more than one consumer, but not to every consumer and not to the same consumers every time. A purchase order for an industrial part might need quotes from three of a dozen approved suppliers, chosen by category and region. A [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel) delivers to all subscribers indiscriminately; a [Content-Based Router](#content-based-router) picks exactly one. Neither expresses "these particular N, decided now."

### Forces

- The sender should not have to know the recipients or send N times.
- Pub/sub plus per-subscriber filters works but spreads routing knowledge across subscribers and wastes delivery effort.
- The recipient set may depend on message content, on external configuration, or on both.
- Delivery to N destinations is not atomic; partial failure must be handled.
- Some recipients may need to be guaranteed, others best-effort.

### Solution

The Recipient List inspects the message, computes the list of target channels (from content, a lookup table, or a header the producer supplied), and then sends a copy to each. Conceptually it is two steps: compute the list, then iterate and dispatch.

```
                         ┌──▶ supplier-A.quotes
 rfq.requests ─▶ [ Recipient List ]──▶ supplier-D.quotes
     (category=valves,   └──▶ supplier-K.quotes
      region=EMEA)        (lookup: approved valve suppliers in EMEA)
```

The list can be:

- **Computed by the router** from rules or a lookup ("all suppliers registered for category X").
- **Carried in the message** as a header supplied by the producer (useful when the producer genuinely owns the decision, e.g., a user picked which channels to notify).

### Proper Use Cases

- **Order fan-out with conditional legs:** `OrderPlaced` always goes to billing and shipping, goes to the loyalty service only if the customer is a member, and goes to the export-compliance service only for cross-border shipments.
- **Multi-channel notifications:** a notification request is delivered to email, SMS, push, or Slack queues according to the user's stored preferences.
- **RFQ to selected suppliers:** a request for quote is sent to the subset of suppliers approved for the product category and delivery region.
- **Regulatory reporting:** a trade event goes to the reporting adapters for every jurisdiction it touches (EMIR, MiFID II, CFTC), computed from counterparty domiciles.
- **Cache invalidation:** a product change is sent only to the regional edge caches that actually hold that SKU.
- **Webhook dispatch:** a SaaS platform delivers an event to every customer endpoint subscribed to that event type for that account.

### When Not to Use / Pitfalls

- **Everyone always gets it.** If the list is static and complete, use a pub/sub channel; a recipient list adds a component without adding value.
- **Hidden coupling in the router.** A recipient list that hard-codes twenty destinations is the predictive coupling of a content-based router multiplied by twenty. Externalise the list.
- **Assuming atomic fan-out.** If the router sends to A and B, then crashes before C, a redelivery will resend to A and B. Recipients must be idempotent, or the router must checkpoint which legs succeeded.
- **One slow recipient blocking the others.** Sequential dispatch to a synchronous endpoint stalls the whole list. Dispatch asynchronously or in parallel with per-leg timeouts.
- **Producer-supplied lists from untrusted sources.** Allowing a header to name arbitrary destination channels is an injection risk. Validate against an allow-list.

### Design Considerations

- **Static vs. dynamic list.** A static list is effectively a configured fan-out. A dynamic list, populated by recipients subscribing through a control channel, merges this pattern with the [Dynamic Router](#dynamic-router).
- **Parallel vs. sequential dispatch.** Parallel improves latency but increases resource pressure; sequential preserves a deterministic order of side effects.
- **Delivery semantics per leg.** Decide what happens when one leg fails: retry that leg alone, dead-letter that leg, or fail the whole message. The simplest robust design is to publish to durable queues per recipient and let each queue's consumer own its retries.
- **Recipient List + Aggregator = Scatter-Gather.** If you need replies, see [Scatter-Gather](#scatter-gather).
- **Observability.** Record the computed list in the message history so you can answer "who received this?" later.

### Modern Implementations

| Platform | Mechanism |
|---|---|
| Apache Camel | `.recipientList(header("recipients")).parallelProcessing().stopOnException()`; can take an `AggregationStrategy` to combine replies |
| Spring Integration | `RecipientListRouter` with per-recipient selector expressions; Java DSL `.routeToRecipients(r -> r.recipient("billing").recipient("loyalty", "payload.member"))` |
| AWS SNS | A topic plus per-subscription filter policies yields "each subscriber whose policy matches" |
| AWS EventBridge | Multiple rules matching the same event, each with up to five targets |
| Azure Service Bus | Topic with filtered subscriptions; Event Grid subscriptions with advanced filters |
| RabbitMQ | Topic or headers exchange with multiple matching bindings; one publish, many queues |
| Kafka | Producer or Streams app writing the same record to several topics (use transactions for atomicity), or one topic with consumer-side filters |
| MuleSoft | `Scatter-Gather` (with replies) or a `For Each` over a computed list of flows |

Note that the broker-side options (SNS, Service Bus, RabbitMQ) implement Recipient List as *subscription-side* filtering: the list is distributed across subscriptions rather than computed centrally. That is often the best of both worlds: one publish, durable per-recipient queues, and rules owned by each subscriber.

### Related Patterns

- [Content-Based Router](#content-based-router): the single-destination counterpart.
- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): the unconditional, all-subscribers alternative.
- [Dynamic Router](#dynamic-router): supplies a runtime-maintained recipient registry.
- [Scatter-Gather](#scatter-gather): recipient list plus aggregator for collecting responses.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): protects recipients from duplicate legs after partial failures.
- [Message History](08-system-management.md#message-history): records who actually received a given message.

---

## Splitter

> **Intent:** Break a composite message into a sequence of smaller messages, one per element, so each can be processed independently.

### Problem

Messages often arrive as batches or aggregates: an order with fifty line items, a nightly file of ten thousand transactions, an API response with a page of records. Downstream services frequently want to work with one element at a time, because each element may be routed differently, processed by different systems, or retried independently. Processing the whole aggregate as a unit means one bad item fails everything, and one slow item delays everything.

### Forces

- Element-level processing gives finer-grained routing, retry, and parallelism.
- Breaking a message apart loses its context (header data, totals, the fact that items belong together) unless that context is carried along.
- Large inputs can exhaust memory if split eagerly.
- Downstream steps may need to reassemble results, which requires correlation metadata.
- Splitting multiplies message count and therefore broker load and per-message overhead.

### Solution

The Splitter consumes one composite message and emits N child messages. Each child typically carries:

- The element payload.
- Any common context copied from the parent (customer ID, order date) so the child is self-contained.
- A [Correlation Identifier](04-message-construction.md#correlation-identifier) linking it to the parent.
- Sequence metadata: index and total size (and sometimes a "last" flag), forming a [Message Sequence](04-message-construction.md#message-sequence).

```
 Order #1001                     ┌─▶ Item 1/3  (corr=1001, seq=1, size=3, cust=42)
 ├ customer 42     ─▶ [Splitter] ├─▶ Item 2/3  (corr=1001, seq=2, size=3, cust=42)
 └ items: A, B, C                └─▶ Item 3/3  (corr=1001, seq=3, size=3, cust=42)
```

An *iterating* splitter walks a known collection field. A *static* splitter breaks a message into fixed, differently-typed parts (e.g., header, line items, shipping block) that go to different channels.

### Proper Use Cases

- **Order line-item routing:** split a multi-item order so each item goes to the warehouse that stocks it.
- **Batch file ingestion:** split a 2 GB CSV or a bank's BAI2 statement into individual transaction messages, streaming rather than loading into memory.
- **Bulk API fan-out:** a "send campaign" request with 50k recipients is split into per-recipient messages so a failure for one address does not block the rest.
- **EDI interchange processing:** split an X12 interchange into functional groups and then into individual transaction sets (850, 856, 810).
- **Event unbundling:** a CDC transaction containing multiple row changes is split into per-row events.
- **Document processing:** a multi-page scanned PDF is split into pages for parallel OCR.

### When Not to Use / Pitfalls

- **The whole is the unit of work.** If the batch must succeed or fail atomically (a balanced ledger posting), splitting introduces partial-commit problems. Keep it whole or use a [Process Manager](#process-manager) with compensation.
- **Eager splitting of huge payloads.** Loading a multi-gigabyte document into a DOM before splitting is an OOM outage. Use streaming parsers (StAX, Jackson streaming, SAX) and a streaming splitter.
- **Losing parent context.** Children without a correlation ID and sequence data cannot be reassembled or audited. Always stamp them.
- **Message explosion.** Splitting into very fine pieces can overwhelm brokers and consumers with per-message overhead. Consider chunking (groups of 100 rows) rather than per-row messages.
- **Unknown size when streaming.** If you stream, you may not know the total until the end, so emit a "last element" marker or a trailing control message so the aggregator can tell when it is complete.

### Design Considerations

- **Streaming vs. in-memory.** Streaming keeps memory flat but means the total count may be unknown until the end.
- **Order and parallelism.** Children processed in parallel will finish out of order. If order matters, add a [Resequencer](#resequencer) downstream or partition by a key.
- **Transactions.** Splitting a message from one queue into many on another should be a single transaction (consume parent, produce children, commit), or the splitter must be idempotent on retry. Kafka's transactional producer handles this cleanly; with SQS you need deterministic child IDs and dedup.
- **Large children.** For big elements, combine with a [Claim Check](06-message-transformation.md#claim-check) so the broker carries references, not blobs.
- **Error isolation.** Decide whether a failed child poisons the parent result. Typically: failed children go to a dead-letter channel and the aggregator is told how many to expect anyway.

### Modern Implementations

- **Apache Camel:** `.split(body()).streaming().parallelProcessing()`; `.split().tokenize("\n", 1000)` for line chunking; `.split(xpath("//item"))`; `.split(jsonpath("$.items"))`. Exchange properties `CamelSplitIndex`, `CamelSplitSize`, `CamelSplitComplete` carry sequence metadata.
- **Spring Integration:** `@Splitter`, `AbstractMessageSplitter`, `FileSplitter`; Java DSL `.split()`; sets `correlationId`, `sequenceNumber`, `sequenceSize` headers automatically.
- **Kafka Streams:** `flatMapValues(order -> order.items())` or `flatMap` to re-key each element.
- **AWS Step Functions:** `Map` state iterates over an array; *Distributed Map* reads items directly from S3 (CSV, JSON lines, object listings) and runs up to thousands of child executions in parallel.
- **AWS Lambda with SQS:** a splitting Lambda writes children with `SendMessageBatch` (max 10 per call).
- **Azure Logic Apps:** `For each` loops and the `splitOn` trigger property, which debatches an array into separate runs.
- **MuleSoft:** `For Each`, `Parallel For Each`, and `Batch Job` for large-volume record processing.
- **Apache NiFi:** `SplitRecord`, `SplitJson`, `SplitText`, which also write `fragment.identifier`, `fragment.index`, `fragment.count` attributes for later `MergeContent`.

### Related Patterns

- [Aggregator](#aggregator): the inverse; reassembles children into a whole.
- [Message Sequence](04-message-construction.md#message-sequence): the metadata a splitter emits.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): ties children back to the parent.
- [Composed Message Processor](#composed-message-processor): splitter, router, and aggregator combined.
- [Resequencer](#resequencer): restores order after parallel processing of split children.
- [Claim Check](06-message-transformation.md#claim-check): keeps large split elements off the broker.

---

## Aggregator

> **Intent:** Collect related messages and, once a defined completeness condition is met, combine them into a single message.

### Problem

Distributed processing produces fragments: line items processed by different warehouses, quotes from several suppliers, page results from parallel OCR workers. Something has to recognise which fragments belong together, decide when "together" is enough, combine them into a meaningful result, and survive crashes while doing so. Unlike most routing patterns, this one is inherently **stateful**: it must remember what it has seen across many messages, possibly for a long time.

### Forces

- Fragments arrive out of order, interleaved with fragments of other groups, and sometimes not at all.
- Waiting for every fragment maximises completeness but risks waiting forever.
- Releasing early bounds latency but may produce incomplete results.
- State must survive restarts, or in-flight groups are lost.
- Multiple aggregator instances need consistent access to the same group state.
- Late fragments arriving after a group was released need a defined fate.

### Solution

An aggregator has four moving parts. Getting each one right is the difference between a reliable aggregator and a memory leak that drops data.

```mermaid
flowchart LR
    IN[Incoming fragments] --> C{Correlate<br/>by key}
    C --> R[(Aggregation<br/>Repository)]
    R --> D{Complete?<br/>size / timeout / predicate}
    D -- no --> R
    D -- yes --> S[Aggregation Strategy<br/>combine]
    S --> OUT[Aggregated message]
    S --> X[Mark group closed /<br/>remove from repo]
```

**1. Correlation.** Every incoming message is mapped to a group key. Typical keys are a [Correlation Identifier](04-message-construction.md#correlation-identifier) set by a splitter or requester (`orderId`, `batchId`, `requestId`), a business key (customer ID for "all events for this customer in this window"), or a composite (`tenantId + date`). Correlation must be deterministic and cheap. If the key is missing, route the message to an [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel) rather than inventing a group.

**2. Completeness condition.** This decides when to release a group. Common strategies, often combined:

| Strategy | Releases when | Good for | Risk |
|---|---|---|---|
| **Size / count** | N messages received, where N is known up front (from `sequenceSize`) or fixed | Splitter outputs with known size; fixed-size batching (e.g., 500 records per bulk insert) | A missing fragment means the group never completes on its own |
| **Wait for all** | Every expected participant has replied, by identity not just count | Scatter-gather to a known recipient set | Same as above; one dead participant blocks the group |
| **Timeout (inactivity)** | No new message for T since the last one | Bursty inputs where the end is unknown | Slow-but-alive producers get cut off |
| **Timeout (absolute)** | T elapsed since the group opened | SLAs: "best quote within 2 seconds" | Fast groups wait unnecessarily unless combined with size |
| **First best / threshold** | A message meets a quality bar ("a quote under $X") | Latency-sensitive auctions | Might miss a better answer |
| **Predicate** | An arbitrary expression on the group or the latest message is true, e.g., a `last=true` flag, a closing event, a running total reaching a target | Streaming splitters, business-defined "done" | Bugs in the predicate stall or prematurely release groups |
| **External trigger** | A control message ("close batch 17") arrives | End-of-day settlement, manual cutover | Depends on the trigger being sent |

Production aggregators nearly always pair a primary condition (size or predicate) with a **timeout as a safety valve**, plus a policy for what a timed-out group means: release partial result flagged `complete=false`, discard it to a dead-letter channel, or trigger compensation.

**3. Aggregation strategy.** This is the function that folds fragments into a result: concatenate into a list, sum or average numeric fields, pick the min/max (lowest quote), merge maps, rebuild the original document in sequence order, or compute a summary (count of successes and failures). Strategies should be **associative** where possible, so you can fold incrementally as messages arrive rather than buffering all of them and combining at the end. Incremental folding keeps state small: store a running total, not ten thousand line items.

**4. Aggregation repository.** Group state lives somewhere. In-memory maps are fine for tests and for short-lived, loss-tolerant aggregations. Anything that matters needs a **persistent repository**:

- **Database-backed** (JDBC tables keyed by correlation ID, holding the serialised partial aggregate). Updates must be atomic with consuming the message, or use optimistic locking on a version column to handle concurrent instances.
- **Distributed caches/grids** (Hazelcast, Infinispan, Redis), giving shared state across instances; check their durability guarantees carefully.
- **Embedded state stores with changelogs** (Kafka Streams RocksDB stores backed by compacted changelog topics; Flink keyed state with checkpoints). State is co-partitioned with input so each instance owns a slice of groups, which avoids distributed locking entirely.
- **Broker-native sessions** (Azure Service Bus sessions, SQS FIFO message groups) that pin all messages for a key to one consumer, which simplifies concurrency even if state lives elsewhere.

The repository must also handle **recovery**: on restart, reload open groups and re-arm their timeouts, and for released-but-not-yet-delivered aggregates, redeliver them (Camel's recoverable repositories do exactly this). It must handle **closed-group tracking** too: remember recently closed correlation IDs so a late fragment is recognised and routed to a late-arrivals channel instead of opening a zombie group that never completes.

### Proper Use Cases

- **Order reassembly:** after splitting an order and reserving each item at different warehouses, aggregate reservation results into a single `OrderReserved` or `OrderPartiallyReserved` message, completing on `sequenceSize` with a 5-minute timeout.
- **Best-quote selection:** collect insurance or freight quotes for a request, release after all carriers respond or 3 seconds elapse, and keep the lowest price.
- **Micro-batching for efficiency:** gather events into batches of 1,000 or 10 seconds, whichever comes first, before a bulk write to a data warehouse or Elasticsearch.
- **Windowed metrics:** count failed logins per user per 5-minute tumbling window to feed a security alert.
- **Multi-part upload completion:** a file arrives as chunks; release when the chunk carrying `final=true` has arrived *and* all lower indices are present.
- **Daily settlement:** accumulate card transactions per merchant and close each group on an end-of-day control message to produce a settlement file.

### When Not to Use / Pitfalls

- **In-memory repositories in production.** A rolling deploy silently drops every open group. This is the single most common aggregator bug.
- **No timeout.** One lost fragment pins a group in memory forever; over months the repository grows without bound.
- **Buffering when folding would do.** Storing every fragment when you only need a sum turns a small state problem into a large one.
- **Aggregating across partitions without co-partitioning.** If fragments for the same key land on different instances, each instance sees half a group. Partition or session by correlation key.
- **Using an aggregator as a database.** Long-lived groups spanning days with complex business rules are really a [Process Manager](#process-manager). Model them explicitly.
- **Ignoring late arrivals.** Without a closed-group record, a late fragment creates a new group that times out as garbage, or worse, is released as a bogus result.

### Design Considerations

- **Idempotency.** Brokers redeliver. The aggregator must not count the same fragment twice; key fragments by `(correlationId, sequenceNumber)` or message ID within the group.
- **Transactions.** "Read fragment, update group state, ack" should be atomic. With Kafka Streams, exactly-once processing (`processing.guarantee=exactly_once_v2`) gives this; with JMS plus a database, you need XA or the transactional-outbox style "update state and record offset in the same DB transaction."
- **Concurrency.** Two instances updating the same group race. Solve it by partition ownership (Kafka, Flink), sessions (Service Bus), or optimistic locking (versioned rows).
- **Timeout machinery.** Timeouts require a scheduler that survives restarts. Persist deadlines with the group and rescan on startup, or use stream-processor timers (Flink timers, Kafka Streams punctuators, windows with grace periods).
- **Event time vs. processing time.** For windowed aggregation, decide which clock defines the window. Event time with watermarks is correct for late, out-of-order data; processing time is simpler but wrong under replay.
- **Output semantics.** Kafka Streams emits updated aggregates continuously; use `suppress(untilWindowCloses(...))` or windowed emit-final when downstream wants one final result per group.
- **Observability.** Expose number of open groups, age of oldest open group, and counts of timed-out and late fragments. Those four metrics catch almost every aggregator incident early.

### Modern Implementations

- **Apache Camel:** the reference implementation.

  ```java
  from("jms:reservations")
    .aggregate(header("orderId"), new ReservationAggregationStrategy())
      .aggregationRepository(jdbcAggregationRepository)   // persistent, recoverable
      .completionSize(header("CamelSplitSize"))
      .completionTimeout(300_000)
      .completionPredicate(simple("${body.allReserved}"))
      .closeCorrelationKeyOnCompletion(10_000)             // reject late arrivals
      .discardOnCompletionTimeout()                        // or route partials
    .to("jms:order-reserved");
  ```

  Repositories include `JdbcAggregationRepository`, `LevelDBAggregationRepository`, Hazelcast, Infinispan, and others. `completionInterval`, `completionFromBatchConsumer`, and `eagerCheckCompletion` cover further cases.
- **Spring Integration:** `@Aggregator` with `CorrelationStrategy`, `ReleaseStrategy`, a `MessageGroupStore` (`JdbcMessageGroupStore`, `RedisMessageStore`, `MongoDbMessageStore`), `groupTimeout`, `sendPartialResultOnExpiry`, and `expireGroupsUponCompletion`.
- **Kafka Streams:** `groupByKey().windowedBy(TimeWindows.ofSizeAndGrace(...)).aggregate(init, adder, Materialized.as("store"))`; state in RocksDB with a changelog topic for recovery.
- **Apache Flink:** keyed state plus timers, or window operators with watermarks and allowed lateness; checkpoints give exactly-once state.
- **AWS:** Step Functions `Map`/`Parallel` aggregate child outputs implicitly; for message-driven aggregation, DynamoDB with conditional updates as the repository plus a Lambda consumer; SQS FIFO message groups or Kinesis shard keys for co-location; Firehose for size-or-time micro-batching.
- **Azure:** Service Bus sessions keyed by correlation ID with session state (`SetSessionState`) as a built-in repository; Durable Functions fan-in (`Task.WhenAll`).
- **MuleSoft:** Aggregators module (group-based, size-based, time-based aggregators) with persistent object stores.
- **Apache NiFi:** `MergeContent` / `MergeRecord` using fragment attributes, bin size, and max bin age.

### Related Patterns

- [Splitter](#splitter): the usual source of fragments and their sequence metadata.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): the key that drives grouping.
- [Scatter-Gather](#scatter-gather) and [Composed Message Processor](#composed-message-processor): the main composites that end in an aggregator.
- [Resequencer](#resequencer): a specialised aggregator that releases in order rather than combining.
- [Process Manager](#process-manager): what an aggregator becomes when the "group" is really a long-running business process.
- [Message Store](08-system-management.md#message-store): conceptually the same storage concern, used for audit rather than combination.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): guards against double-counting redelivered fragments.

---

## Resequencer

> **Intent:** Buffer messages that arrive out of order and release them in their correct sequence.

### Problem

Messaging systems trade ordering for throughput and resilience. Parallel consumers, retries with backoff, multiple network paths, and split-then-process pipelines all scramble order. Yet some consumers need it: applying account ledger updates, replaying document edits, or reconstructing a file from chunks. The receiver cannot simply process whatever arrives next, but it also cannot wait forever for a message that may have been lost.

### Forces

- Order matters for correctness; throughput matters for cost and latency.
- A gap in the sequence may be a delayed message or a lost one, and you cannot tell which.
- Buffering consumes memory proportional to how far out of order things get.
- Holding messages adds latency to every message behind the gap.
- The sequence number must be assigned at a point where the true order is known.

### Solution

Each message carries a sequence number (assigned by the producer or by a [Splitter](#splitter)) and usually a correlation key that scopes the sequence. The resequencer keeps a buffer per key and a "next expected" counter. When a message arrives:

1. If its number equals the next expected, release it, then release any directly following messages already buffered.
2. If it is ahead of the expected number, buffer it.
3. If it is behind (a duplicate or a late arrival after a skip), discard it or divert it.

```
 arrivals:  3  1  4  2  6  5
 buffer:   [3] → release 1 → [3] → [3,4] → release 2,3,4 → [6] → release 5,6
 output:          1                 2  3  4                5  6
```

A **batch** resequencer collects a window of messages and sorts them before release. A **stream** resequencer releases continuously as gaps fill, with a capacity limit and a gap timeout. The gap timeout is the critical policy: when it fires, the resequencer skips the missing number, emits what it has, and records the gap.

### Proper Use Cases

- **Reassembling parallel-processed splits:** after pages of a document are OCR'd in parallel, put them back in page order before building the final PDF.
- **Ledger or balance updates per account:** events for account 123 must apply in order even though a retry delayed one of them.
- **Ordered delivery to legacy systems:** a mainframe interface requires transactions in sequence, but the upstream pipeline uses competing consumers for throughput.
- **Collaborative editing operations:** operation logs per document are resequenced before being applied to a server-side model.
- **Market data and telemetry:** per-instrument ticks or per-device readings are resequenced by sequence number within a small window before computing derived values.

### When Not to Use / Pitfalls

- **Ordering you could have kept for free.** Kafka partitions, SQS FIFO message groups, Service Bus sessions, Pub/Sub ordering keys, and RabbitMQ single active consumer all preserve order per key. Design for per-key ordering rather than scrambling and repairing it.
- **Global ordering.** Resequencing an entire high-volume stream serialises it through one buffer. Scope sequences by entity key.
- **No gap timeout.** One lost message blocks everything after it indefinitely.
- **Timestamps as sequence numbers.** Clock skew across producers makes wall-clock time a weak ordering key. Use producer-assigned monotonic counters per key.
- **Unbounded buffers.** A stuck gap with fast arrivals behind it exhausts memory. Cap capacity and decide what overflow means.

### Design Considerations

- **Where sequence numbers come from.** Only the component that knows the true order can assign them: the source system, an outbox table's auto-increment per aggregate, or a splitter's index.
- **Persistence.** An in-memory resequencer loses buffered messages on crash unless it acks only after release. The common safe pattern is "don't ack until released", which keeps unreleased messages on the broker, but that interacts badly with broker redelivery timeouts and prefetch limits.
- **Idempotency on restart.** After a restart, "next expected" must be restored (persisted per key) or messages will be re-released or blocked.
- **Gap handling policy.** Options are skip and continue, skip and emit a gap event, or halt the key and alert. Financial flows usually halt; telemetry skips.
- **Latency vs. completeness.** A longer gap timeout yields fewer gaps but more tail latency. Tune it to the observed reordering distance, not a guess.
- **Event-time processing.** Stream processors generalise resequencing via watermarks: Flink and Kafka Streams can sort within a window bounded by allowed lateness.

### Modern Implementations

- **Apache Camel:** `.resequence(header("seqnum")).batch().size(100).timeout(1000)` or `.resequence(header("seqnum")).stream().capacity(5000).timeout(2000)`.
- **Spring Integration:** `Resequencer` endpoint (Java DSL `.resequence()`), using `sequenceNumber` and `correlationId` headers, with `releasePartialSequences` and a `MessageGroupStore`.
- **Kafka / Kafka Streams:** prefer partition-key ordering; when you must reorder, a processor with a state store buffering per key and a punctuator for gap timeouts.
- **Apache Flink:** event-time windows with watermarks, or a `KeyedProcessFunction` that buffers in state and emits on timers.
- **AWS:** SQS FIFO with `MessageGroupId` to avoid needing resequencing; Kinesis shard keys likewise.
- **Azure Service Bus:** sessions plus message deferral, so out-of-order messages can be deferred and retrieved later by sequence number.
- **GCP Pub/Sub:** ordering keys for per-key order at the source.

### Related Patterns

- [Message Sequence](04-message-construction.md#message-sequence): provides the sequence numbers resequencing depends on.
- [Splitter](#splitter): a common source of sequence metadata.
- [Aggregator](#aggregator): structurally similar stateful buffer that combines instead of releasing in order.
- [Competing Consumers](07-messaging-endpoints.md#competing-consumers): the usual cause of the disorder a resequencer repairs.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): scopes independent sequences.

---

## Composed Message Processor

> **Intent:** Process a composite message whose elements need different handling by splitting it, routing each element to the right processor, and aggregating the results back into one message.

### Problem

An incoming message contains several heterogeneous parts that different systems must handle. An order contains items that must be validated against different inventory systems depending on product type; a loan application contains sections that go to separate credit, employment, and collateral checks. The caller wants one answer for the whole message, but no single system can produce it.

### Forces

- Each element needs routing to its own specialist system.
- The caller wants a single coherent response.
- Elements may be processed in parallel for latency, but then their results arrive out of order.
- Partial failure must be represented in the final result.
- Composing three patterns adds moving parts that must share correlation and sequence metadata.

### Solution

Chain a [Splitter](#splitter), a [Content-Based Router](#content-based-router) (or a set of routers), and an [Aggregator](#aggregator). The splitter emits one message per element stamped with the parent correlation ID and the total count. The router dispatches each element to the right processor. Each processor replies to a common channel, and the aggregator correlates by parent ID and releases when it has every element (or a timeout fires).

```mermaid
flowchart LR
    O[Order] --> S[Splitter]
    S --> R{Router by item type}
    R --> W1[Widget Inventory]
    R --> W2[Gadget Inventory]
    R --> W3[Software Licensing]
    W1 --> A[Aggregator<br/>corr=orderId, size=N]
    W2 --> A
    W3 --> A
    A --> V[Validated Order]
```

Treated as a whole, the composed processor looks like a single filter in a [Pipes and Filters](02-messaging-systems.md#pipes-and-filters) pipeline: one message in, one message out.

### Proper Use Cases

- **Order validation across inventory systems:** each line item is checked against the inventory system for its product category, and the results are combined into one "order validated" message with per-line status.
- **Loan application assessment:** applicant, employment, and collateral sections each go to the appropriate verification service; the aggregator builds an assessment dossier.
- **Shipment rating by leg:** a multi-leg shipment is split into legs, each leg priced by the carrier for that mode (ocean, rail, truck), and the totals aggregated.
- **Claims with mixed line types:** a healthcare claim's service lines route to different adjudication engines (pharmacy, dental, medical) and are reassembled into a remittance.
- **Bulk enrichment:** a batch of addresses is split, routed to country-specific validation services, and reassembled in original order.

### When Not to Use / Pitfalls

- **All elements go to the same place.** If no routing is needed, it is just split-and-aggregate (or not even that: a bulk API call may be simpler).
- **Long-running elements.** If an element can take hours or require human input, the aggregator becomes a long-lived process; use a [Process Manager](#process-manager) with explicit state.
- **Losing element identity.** If processors do not echo the correlation ID and element index, the aggregator cannot reassemble. Every processor must preserve those headers.
- **Unbounded fan-out per message.** A 100k-item message spawns 100k sub-messages, overloading downstream systems. Chunk the split, or throttle.

### Design Considerations

- **Ordering of results.** If the output must preserve the input order, aggregate by index rather than arrival order.
- **Partial results.** Decide up front whether a timeout yields an error, a partial result with per-item status, or a retry of the missing elements.
- **Synchronous vs. asynchronous.** In-process implementations (Camel's split with an aggregation strategy) are simple but hold resources for the duration. Across queues, it scales better but requires a persistent aggregator.
- **Idempotency.** Element processors may be invoked twice on redelivery; the aggregator must deduplicate by element index.
- **Observability.** Trace the whole composite under one trace ID with a child span per element so slow legs are obvious.

### Modern Implementations

- **Apache Camel:** `.split(body(), new MyAggregationStrategy()).parallelProcessing().choice()...end().end()`. The splitter's optional aggregation strategy turns it into a composed message processor in one construct.
- **Spring Integration:** `.split()` → `.route()` → `.aggregate()` in the Java DSL, relying on automatic `correlationId`/`sequenceNumber`/`sequenceSize` headers.
- **AWS Step Functions:** a `Map` state whose iterator contains a `Choice` state; the Map collects each iteration's output into an array.
- **Azure Durable Functions:** fan-out/fan-in with an orchestrator that routes per item to different activity functions and awaits all.
- **MuleSoft:** `Parallel For Each` containing a `Choice` router, with results collected automatically.
- **Temporal / Camunda:** a workflow loops over items, starts per-item activities or child workflows chosen by type, and awaits all results; in BPMN, a multi-instance subprocess with an exclusive gateway inside.

### Related Patterns

- [Splitter](#splitter), [Content-Based Router](#content-based-router), [Aggregator](#aggregator): the three building blocks.
- [Scatter-Gather](#scatter-gather): sends the *same* message to many recipients rather than *different parts* to different processors.
- [Pipes and Filters](02-messaging-systems.md#pipes-and-filters): the composite behaves like a single filter.
- [Process Manager](#process-manager): the right choice when element processing is long-running or conditional.

---

## Scatter-Gather

> **Intent:** Broadcast a request to multiple recipients, then collect and combine their replies into a single response.

### Problem

You need the best (or a combined) answer from several independent providers: quotes from multiple carriers, availability from multiple hotels, search results from multiple shards. Asking them one at a time is too slow; asking them all and dealing with replies ad hoc is messy. You want one request in and one consolidated response out, with a bounded wait even if some providers are slow or down.

### Forces

- Parallel requests minimise latency, but the result can only be as fast as the slowest participant you wait for.
- Some participants will fail or time out, and the consolidated answer must still be useful.
- The set of participants may be fixed or determined per request.
- Replies must be correlated back to the originating request among many concurrent ones.
- Fan-out multiplies load on downstream systems.

### Solution

Combine a fan-out with an [Aggregator](#aggregator). There are two variants:

- **Distribution** via a [Recipient List](#recipient-list): the requester controls exactly who is asked.
- **Auction** via a [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): anyone subscribed can bid, and the requester does not know who is listening.

Each request carries a [Correlation Identifier](04-message-construction.md#correlation-identifier) and a [Return Address](04-message-construction.md#return-address). Participants reply to the return address with the correlation ID. The aggregator groups by correlation ID and completes on "all expected replies", a timeout, or a "good enough" predicate, then applies a strategy (best price, merged list, ranked results).

```mermaid
sequenceDiagram
    participant C as Requester
    participant S as Scatter (Recipient List)
    participant A as Carrier A
    participant B as Carrier B
    participant D as Carrier D
    participant G as Gather (Aggregator)
    C->>S: QuoteRequest (corr=77)
    par
      S->>A: request
      S->>B: request
      S->>D: request
    end
    A-->>G: quote $120 (corr=77)
    D-->>G: quote $95 (corr=77)
    Note over G: B silent; timeout at 2s
    G-->>C: best quote $95 (2 of 3 replied)
```

### Proper Use Cases

- **Freight and shipping rate shopping:** request rates from five carriers and return the cheapest within a 2-second SLA.
- **Travel search:** query multiple airline and hotel inventory providers and merge results for display.
- **Federated search:** send a query to several shards or knowledge bases and merge ranked results.
- **Credit scoring with multiple bureaus:** query all bureaus, combine scores, and record which responded.
- **Bid solicitation in ad tech or procurement:** auction-style broadcast to registered bidders with a strict deadline.
- **Health aggregation:** poll a fleet of services for status and build a composite health report.

### When Not to Use / Pitfalls

- **You only need one answer from a designated provider.** That is [Request-Reply](04-message-construction.md#request-reply) plus a router.
- **Unbounded waits.** Without a timeout, one dead participant hangs every request.
- **Fan-out storms.** Scatter-gather multiplies load; a traffic spike to the requester becomes N spikes to providers. Add rate limits and circuit breakers per participant.
- **Auction mode with unknown participant counts but size-based completion.** If you do not know how many will reply, size-based completion is meaningless; use time or quality thresholds.
- **Late replies ignored silently.** Track them; they are a leading indicator that your timeout is too tight.

### Design Considerations

- **Completion strategy.** "All replied" for completeness, "first N" or "first acceptable" for latency, an absolute timeout as the backstop. Return metadata on who did not reply.
- **Synchronous facade.** Many implementations expose scatter-gather behind a synchronous API. Hold the client connection only as long as the aggregation timeout, and make sure the aggregator state is cleaned up if the client disconnects.
- **Hedged requests.** A cousin technique sends duplicate requests to replicas and takes the first reply, trading load for tail latency.
- **Idempotency.** Quotes are usually safe to repeat; side-effecting scatters (reserve a seat at every hotel) need compensation for the losers.
- **Observability.** Per-participant latency histograms and response-rate metrics are essential to tune timeouts and drop chronically slow participants.

### Modern Implementations

| Platform | Mechanism |
|---|---|
| Apache Camel | `.multicast(strategy).parallelProcessing().timeout(2000).to("direct:a", "direct:b")` for fixed recipients; `.recipientList(header("carriers")).aggregationStrategy(strategy).parallelProcessing().timeout(2000)` for dynamic ones |
| Spring Integration | `ScatterGatherHandler`; Java DSL `.scatterGather(scatterer -> scatterer.applySequence(true).recipientFlow(...), gatherer -> gatherer.releaseStrategy(...), sg -> sg.gatherTimeout(2000))` |
| MuleSoft | `Scatter-Gather` router with a timeout and an aggregated result map |
| AWS Step Functions | `Parallel` state for fixed branches; `Map` for dynamic lists; `TimeoutSeconds` and `Catch` per branch |
| Azure | Durable Functions fan-out/fan-in; Logic Apps parallel branches |
| Temporal | Start activities concurrently and await with a timer race (e.g., `Promise.all` with a deadline, or `Workflow.await` with timeout) |
| Kafka | Request topic consumed by multiple groups, replies to a reply topic with a correlation header, aggregation in Kafka Streams; or Spring Kafka `AggregatingReplyingKafkaTemplate` |
| NATS | Publish a request and collect multiple replies on the inbox subject until a count or deadline |

### Related Patterns

- [Recipient List](#recipient-list): the controlled-distribution scatter.
- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): the auction-style scatter.
- [Aggregator](#aggregator): the gather.
- [Correlation Identifier](04-message-construction.md#correlation-identifier) and [Return Address](04-message-construction.md#return-address): how replies find their way back.
- [Composed Message Processor](#composed-message-processor): splits different parts instead of broadcasting the same request.

---

## Routing Slip

> **Intent:** Attach the sequence of processing steps to the message itself so that each step forwards it to the next without a central controller.

### Problem

Messages need to pass through a series of processing steps, but which steps and in what order varies per message. A standard order might go validate → price → ship, while an international order adds customs and a high-value one adds fraud review. Hard-wiring each combination as a separate pipeline explodes combinatorially. A central coordinator that dispatches each step and waits for the result works, but it is a stateful component that every step must call back into.

### Forces

- The sequence varies per message but is knowable at the start.
- Steps should be reusable and unaware of each other.
- Central coordination adds a hop per step and a stateful bottleneck.
- Without central state, it is harder to see where a given message is and what has already run.
- Failure in the middle of the sequence must be handled, and earlier steps may need to be undone.

### Solution

At the entry point, compute the itinerary and attach it to the message as a header: an ordered list of step addresses. Each step does its work, removes (or advances past) its own entry, and forwards the message to the next address on the slip. When the slip is empty, the message goes to a final destination. Each step is wrapped by a small generic "slip-aware" router so that the business component itself stays ignorant of the mechanism.

```
 Entry: compute slip = [validate, fraud-check, customs, price, ship]
 msg{slip=[validate,fraud-check,customs,price,ship]} ─▶ validate
 msg{slip=[fraud-check,customs,price,ship]}          ─▶ fraud-check
 msg{slip=[customs,price,ship]}                      ─▶ customs
 msg{slip=[price,ship]}                              ─▶ price
 msg{slip=[ship]}                                    ─▶ ship ─▶ done
```

Variants include a slip with a pointer instead of a shrinking list (preserving history), slips that carry per-step arguments, and slips paired with compensation logs.

### Proper Use Cases

- **Order handling with optional steps:** domestic orders skip customs; high-risk orders get fraud review; digital orders skip shipping. The entry service computes the itinerary once.
- **Document processing pipelines:** an uploaded document's slip might be `virus-scan → OCR → redact-PII → index` or `virus-scan → thumbnail` depending on type.
- **Distributed transactions with compensation:** MassTransit Courier's routing slips execute activities in order and, on failure, run compensations for completed activities in reverse using the log carried in the slip.
- **Configurable ETL per data source:** each source's records carry a slip naming the normalisation, validation, and enrichment steps relevant to that feed.
- **Media transcoding:** a video's slip lists the renditions and post-processing steps chosen from the customer's plan.

### When Not to Use / Pitfalls

- **The sequence depends on intermediate results.** If step 3 decides whether step 4 runs, a static slip cannot express it; you need a [Process Manager](#process-manager) (or a dynamic routing-slip variant where steps may rewrite the slip, which gets confusing quickly).
- **Need for central visibility.** Answering "where is order 1001 right now?" requires tracing, because no single component knows. If operations staff need a live view, prefer orchestration.
- **Parallel steps.** A slip is fundamentally sequential. Parallel branches require a process manager or nested scatter-gathers.
- **Trusting the slip.** A slip in a header can be tampered with by a misbehaving step. Validate destinations against an allow-list, or sign the itinerary.
- **Steps that strip unknown headers.** Any step that rebuilds the message without copying headers breaks the chain.

### Design Considerations

- **Failure handling.** Decide whether a failed step dead-letters the message, retries in place, or triggers compensation of completed steps. Carrying an activity log in the message enables reverse compensation without central state.
- **History.** Keep an append-only log of executed steps alongside the remaining slip; it doubles as [Message History](08-system-management.md#message-history).
- **Payload growth.** Each step may enrich the payload; combine with a [Claim Check](06-message-transformation.md#claim-check) if messages grow large.
- **Idempotency.** On redelivery, a step may run twice. Steps should be idempotent, or the slip should record completion so a step can recognise a replay.
- **Versioning.** In-flight messages carry old slips naming old step addresses. Keep old endpoints alive or alias them until in-flight work drains.

### Modern Implementations

- **Apache Camel:** `.routingSlip(header("itinerary"))` with a configurable URI delimiter. Camel's `.dynamicRouter()` is a computed slip where the next hop is evaluated after each step.
- **Spring Integration:** the `IntegrationMessageHeaderAccessor.ROUTING_SLIP` header with `RoutingSlipRouteStrategy` entries (channel names or expressions), configured via `HeaderEnricher` `.routingSlip(...)`.
- **MassTransit Courier (.NET):** first-class routing slips with activities, compensations, and an event stream of slip progress.
- **AWS:** an itinerary header carried through SQS/SNS hops with a small library in each consumer; Step Functions is usually the better fit once branching appears.
- **Kafka:** a header listing remaining topics, with each processor producing to the next topic in the header.
- **Azure Service Bus:** the same header-driven approach; `ReplyTo` and `To` properties can carry the next hop.

### Related Patterns

- [Process Manager](#process-manager): the centralised alternative that handles branching, parallelism, and visibility.
- [Pipes and Filters](02-messaging-systems.md#pipes-and-filters): a routing slip is a per-message, dynamically assembled pipeline.
- [Content-Based Router](#content-based-router): often used at the entry point to choose which slip to attach.
- [Message History](08-system-management.md#message-history): pairs naturally with a slip to record what has run.
- [Dynamic Router](#dynamic-router): Camel's implementation of it is effectively a computed routing slip.

---

## Process Manager

> **Intent:** Route a message through a sequence of steps that is not known in advance, using a central component that keeps per-instance state and decides each next step from the results so far.

### Problem

Real business processes branch, loop, run steps in parallel, wait for external events (a payment confirmation, a human approval), and must undo partial work when something fails. A [Routing Slip](#routing-slip) cannot express a decision that depends on an intermediate result, and a [Content-Based Router](#content-based-router) has no memory. Someone has to remember that order 1001 has been paid but not yet shipped, that it is waiting for a warehouse callback, and that if the callback does not arrive in 48 hours a refund must be issued.

### Forces

- Flow logic should live in one place so that it can be understood, changed, and audited.
- Centralising flow creates a stateful component that must be durable, scalable, and highly available.
- Steps should stay reusable and unaware of the process they participate in.
- Long-running instances (minutes to months) must survive deployments and code changes.
- Concurrency across thousands or millions of in-flight instances must not corrupt state.

### Solution

A Process Manager receives a trigger message, creates a **process instance** with its own state, and sends a command to the first step. Each step replies (or emits an event) to the process manager, which correlates the reply to its instance, updates state, evaluates the process definition, and sends the next command(s). Steps never talk to each other directly; this is a hub-and-spoke topology at the level of a single process instance.

```mermaid
flowchart TB
    T[OrderPlaced] --> PM
    subgraph PM[Process Manager]
      ST[(Instance state:<br/>order 1001 = AWAITING_PAYMENT)]
      DEF[Process definition]
    end
    PM -- ReserveInventory --> INV[Inventory]
    INV -- InventoryReserved --> PM
    PM -- ChargePayment --> PAY[Payments]
    PAY -- PaymentFailed --> PM
    PM -- ReleaseInventory<br/>(compensate) --> INV
    PM -- NotifyCustomer --> N[Notifications]
```

Three ingredients define it: a **process definition** (code, a state machine, or BPMN), **instance state** keyed by a correlation ID, and **correlation** of every incoming reply to its instance. The book distinguishes the process definition (template) from the instance (one execution), the same split modern workflow engines make between workflow type and workflow execution.

### Proper Use Cases

- **Order-to-cash:** reserve inventory, charge payment, create shipment, send invoice; on payment failure release inventory; on shipment delay notify the customer and offer cancellation.
- **Customer onboarding / KYC:** collect documents, call identity verification, branch to manual review on a mismatch, wait days for user uploads, and time out abandoned applications.
- **Loan origination:** run credit checks in parallel, route to underwriting based on score, wait for human approval, generate documents, and schedule funding.
- **Travel booking saga:** book flight, hotel, and car; if the car fails, cancel the hotel and flight bookings.
- **Infrastructure provisioning:** create a network, then a database and compute in parallel, then DNS, with retries and rollback on failure.
- **Subscription lifecycle:** trial start, reminder before expiry, conversion or downgrade, dunning on failed renewals over weeks.

### When Not to Use / Pitfalls

- **Simple linear flows.** A pipeline or routing slip is lighter and has no central state to operate.
- **Everything in the orchestrator.** When the process manager starts doing business logic (computing prices, validating addresses) instead of coordinating, it becomes a distributed monolith. Keep domain logic in the services.
- **Hand-rolled engines.** Building durable timers, retries, versioning, and state persistence from scratch on top of a database and a queue is a multi-year project. Use an engine unless you have a specific reason not to.
- **Non-idempotent steps.** The manager will retry commands after crashes. Steps must tolerate duplicates.
- **Ignoring versioning.** Changing a process definition while instances are in flight is the hardest operational problem here; plan for side-by-side versions or deterministic replay-aware code.

### Design Considerations

- **State persistence.** Either a state snapshot per instance (classic sagas in NServiceBus, MassTransit, Axon) or event-sourced history with replay (Temporal, Azure Durable Functions). Replay requires deterministic workflow code.
- **Correlation.** Every reply must carry the instance ID. Use a [Correlation Identifier](04-message-construction.md#correlation-identifier) and reject or dead-letter uncorrelatable replies.
- **Timeouts and timers.** Durable timers are first-class requirements: "if no payment confirmation in 30 minutes, cancel."
- **Compensation.** Model the undo path for each step explicitly. Compensations must themselves be idempotent and retryable.
- **Concurrency per instance.** Two replies for the same instance arriving simultaneously must be serialised (optimistic concurrency on the instance row, or single-threaded execution per workflow ID).
- **Scaling.** Partition instances by ID across workers; the engine's persistence becomes the scaling bottleneck to watch.
- **Visibility.** A central manager is also a central source of truth for "what state is order 1001 in?", one of its biggest operational benefits.

### Modern Implementations

| Platform | Style |
|---|---|
| Temporal / Cadence | Workflows as durable code with event-sourced replay; activities, signals, timers, child workflows, versioning APIs |
| AWS Step Functions | JSON/YAML state machines (Amazon States Language): `Task`, `Choice`, `Parallel`, `Map`, `Wait`, `.waitForTaskToken` for callbacks |
| Camunda 8 (Zeebe) / Camunda 7 | BPMN 2.0 process models with gateways, timers, message correlation, user tasks, compensation events; DMN for decisions |
| Azure Durable Functions / Logic Apps | Orchestrator functions with replay; Logic Apps for low-code workflows |
| NServiceBus Sagas, MassTransit State Machines, Axon Sagas | Message-driven saga classes with persisted state and timeouts |
| Netflix Conductor / Orkes, Restate, DBOS | Alternative durable-execution engines |
| Apache Camel | `.saga()` EIP with compensating routes coordinated via an LRA coordinator or in-memory service |

### Related Patterns

- [Routing Slip](#routing-slip): the decentralised alternative when the sequence is known up front.
- [Message Broker](#message-broker): hub-and-spoke at the system level; the process manager is hub-and-spoke at the process level.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): how replies find their instance.
- [Aggregator](#aggregator): a narrow, single-purpose stateful router; often embedded within a process.
- [Command Message](04-message-construction.md#command-message) and [Event Message](04-message-construction.md#event-message): the manager sends commands and reacts to events.
- [Control Bus](08-system-management.md#control-bus): for administering running instances.

---

## Message Broker

> **Intent:** Decouple many applications from one another by routing all their messages through a central hub that owns destination, transformation, and routing logic.

### Problem

As the number of integrated applications grows, point-to-point connections grow quadratically. Each application ends up knowing the address, format, and protocol of everything it talks to. Changing one system ripples through every integration. You want the routing patterns in this chapter, but placed in one manageable location rather than scattered across dozens of applications.

### Forces

- Point-to-point integration is simple for two systems and unmanageable for twenty.
- Centralisation simplifies management and governance but creates a bottleneck and a single point of failure.
- A hub can accumulate business logic until it is the most fragile system in the enterprise.
- Teams want autonomy; a central integration team becomes an organisational bottleneck.

### Solution

Introduce a hub that receives messages from all participants and routes (and often translates) them to their destinations, using the other patterns in this chapter internally: content-based routers, recipient lists, splitters, aggregators. Participants only know the hub. To avoid a single monolithic hub, the book suggests a **hierarchy of brokers**: departmental or domain brokers that connect to each other.

```
        ┌────────┐   ┌────────┐   ┌────────┐
        │  CRM   │   │  ERP   │   │ Billing│
        └───┬────┘   └───┬────┘   └───┬────┘
            │            │            │
          ┌─▼────────────▼────────────▼─┐
          │       Message Broker         │
          │ routing • translation • rules│
          └─▲────────────▲────────────▲─┘
            │            │            │
        ┌───┴────┐   ┌───┴────┐   ┌───┴────┐
        │  WMS   │   │  Portal│   │ Partner│
        └────────┘   └────────┘   └────────┘
```

Note the overloaded term: the book's Message Broker is an *architectural pattern* (a routing and transformation hub), not merely the messaging middleware (RabbitMQ, ActiveMQ) that vendors also call a "broker." Kafka is a broker in the middleware sense but deliberately does almost no routing; the logic lives in clients and stream processors.

### Proper Use Cases

- **Enterprise application integration hub:** connect ERP, CRM, WMS, and finance systems through one integration platform that owns the mappings.
- **B2B gateways:** a partner hub routes inbound EDI/AS2/API messages from hundreds of trading partners to internal systems and translates formats.
- **Event routing across accounts:** an EventBridge bus in a central account receives events from many teams and routes them via rules to consumers in other accounts.
- **Healthcare integration engine:** an HL7 interface engine (Rhapsody, Mirth/NextGen Connect) routes ADT, lab, and order messages between EHRs, labs, and billing.
- **Mainframe modernisation:** a hub mediates between legacy COBOL/MQ systems and new microservices during a strangler-fig migration.

### When Not to Use / Pitfalls

- **The smart-pipes trap.** The ESB era showed that business logic accreting in the hub creates a monolith that no team owns and everyone fears to change. "Smart endpoints, dumb pipes" was the backlash.
- **Single point of failure.** A hub outage stops the enterprise. Cluster it, and avoid synchronous dependencies on it for critical paths.
- **Central-team bottleneck.** If every new integration waits on the integration team's backlog, teams will bypass the hub. Self-service configuration helps.
- **Small systems.** Three services do not need a broker; direct messaging or pub/sub suffices.

### Design Considerations

- **Federation.** Domain-aligned brokers (per business unit, per region) connected by [Messaging Bridges](03-messaging-channels.md#messaging-bridge) balance autonomy and governance.
- **Canonical model.** Hubs pair naturally with a [Canonical Data Model](06-message-transformation.md#canonical-data-model) so N systems need N translators, not N².
- **Configuration over code.** Routing rules as declarative config (EventBridge rules, subscription filters) age better than code in the hub.
- **Observability.** The hub is the ideal place for [Wire Taps](08-system-management.md#wire-tap), message tracking, and SLA monitoring; that is often its strongest justification.
- **Throughput.** Size and partition the hub for peak aggregate load; hubs fail during exactly the moments everything spikes.

### Modern Implementations

- **iPaaS / ESB:** MuleSoft Anypoint, Boomi, TIBCO BusinessWorks, IBM App Connect, Azure Integration Services (Logic Apps + Service Bus + API Management), WSO2.
- **Event buses:** AWS EventBridge (rules, cross-account buses, schema registry), Azure Event Grid, GCP Eventarc.
- **Integration engines:** Apache Camel (often on Camel K or Quarkus), Spring Integration, Apache NiFi, Redpanda Connect (formerly Benthos).
- **Healthcare:** Mirth/NextGen Connect, Rhapsody, InterSystems HealthShare.
- **RabbitMQ:** exchanges and bindings provide a routing hub in the middleware itself, often deployed as the central broker for an organisation.

### Related Patterns

- [Message Bus](03-messaging-channels.md#message-bus): a shared communication backbone; the broker adds central routing and translation logic.
- [Canonical Data Model](06-message-transformation.md#canonical-data-model): reduces the hub's translation burden.
- [Content-Based Router](#content-based-router), [Recipient List](#recipient-list): the routing primitives inside a broker.
- [Message Translator](02-messaging-systems.md#message-translator): the hub's other main job.
- [Process Manager](#process-manager): hub-and-spoke for a single business process rather than the whole enterprise.
- [Messaging Bridge](03-messaging-channels.md#messaging-bridge): connects brokers in a hierarchy.

---

## Choosing a Router

Most routing questions reduce to four axes: how many destinations, whether the rules are static or runtime-determined, whether the router needs memory across messages, and whether the step sequence is fixed in advance or decided as you go.

| Need | Destinations | Rules | State | Sequence | Pattern |
|---|---|---|---|---|---|
| Pick one channel by content | One | Static | Stateless | n/a | [Content-Based Router](#content-based-router) |
| Pass or drop | Zero or one | Static | Stateless (or dedup state) | n/a | [Message Filter](#message-filter) |
| Pick one channel; rules registered by recipients | One | Dynamic | Stateless per message (rule table) | n/a | [Dynamic Router](#dynamic-router) |
| Send copies to a computed subset | Many | Static or dynamic | Stateless | n/a | [Recipient List](#recipient-list) |
| Everyone gets it | All subscribers | None | Stateless | n/a | [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel) |
| One message into many | Many (parts) | Structural | Stateless | n/a | [Splitter](#splitter) |
| Many messages into one | One | Correlation + completion | Stateful | n/a | [Aggregator](#aggregator) |
| Restore order | One | Sequence numbers | Stateful | n/a | [Resequencer](#resequencer) |
| Different parts to different processors, one result | Many, then one | Static | Stateful (aggregation) | Fixed shape | [Composed Message Processor](#composed-message-processor) |
| Same request to many, best/combined reply | Many, then one | Static or dynamic | Stateful (aggregation) | Fixed shape | [Scatter-Gather](#scatter-gather) |
| Sequence varies per message but known at entry | One at a time | Computed once | Stateless (state in message) | Predefined per message | [Routing Slip](#routing-slip) |
| Sequence depends on intermediate results, branching, waits | Any | Dynamic | Stateful (central) | Runtime-determined | [Process Manager](#process-manager) |
| Many systems, central routing and translation | Any | Mixed | Varies | Varies | [Message Broker](#message-broker) |

```mermaid
flowchart TD
    Q0{Is the message itself<br/>a composite?} -- yes --> SP[Splitter<br/>then route parts] --> Q5
    Q0 -- no --> Q1{Need replies or results<br/>combined into one?}
    Q1 -- "yes, same request to many" --> SG[Scatter-Gather]
    Q1 -- "yes, different parts to different processors" --> CMP[Composed Message Processor]
    Q1 -- no --> Q2{Multi-step processing?}
    Q2 -- yes --> Q3{Is the sequence known<br/>when the message enters?}
    Q3 -- yes --> RS[Routing Slip]
    Q3 -- "no: branches, waits, compensation" --> PM[Process Manager]
    Q2 -- no --> Q4{How many destinations?}
    Q4 -- "zero or one, pass/drop" --> MF[Message Filter]
    Q4 -- one --> Q6{Rules change at runtime<br/>or owned by recipients?}
    Q6 -- no --> CBR[Content-Based Router]
    Q6 -- yes --> DR[Dynamic Router]
    Q4 -- "several, chosen per message" --> RL[Recipient List]
    Q4 -- "all subscribers" --> PS[Publish-Subscribe Channel]
    Q5{Need the parts back<br/>together or in order?} -- together --> AG[Aggregator]
    Q5 -- "in order" --> RQ[Resequencer]
```

A few rules of thumb:

- **Prefer stateless.** Stateless routers scale horizontally and recover trivially. Introduce state (aggregator, resequencer, process manager) only where the problem demands it, and then put that state in a durable store.
- **Prefer broker-native routing for simple cases.** Exchange bindings, subscription filters, and EventBridge rules are cheaper to operate than a custom router service.
- **Prefer preserving order to repairing it.** Partition by key before reaching for a resequencer.
- **Escalate deliberately.** Router → routing slip → process manager is a ladder. Climb it when branching, waiting, or compensation appear, not before.

---

## Orchestration vs. Choreography

The [Process Manager](#process-manager) and the [Routing Slip](#routing-slip) are the book's two answers to multi-step coordination, and they map directly onto today's **saga** debate. A saga is a long-running business transaction broken into local transactions, each with a compensating action, used where a distributed ACID transaction is impractical.

### Orchestrated sagas (Process Manager)

A central orchestrator holds the saga state and issues commands: "reserve inventory", "charge card", "on failure, release inventory." Temporal, AWS Step Functions, Camunda, Azure Durable Functions, NServiceBus/MassTransit sagas are all Process Manager implementations with durable state, timers, retries, and history built in.

```mermaid
sequenceDiagram
    participant O as Orchestrator (Temporal / Step Functions / Camunda)
    participant I as Inventory
    participant P as Payments
    participant S as Shipping
    O->>I: ReserveInventory
    I-->>O: Reserved
    O->>P: Charge
    P-->>O: Declined
    O->>I: ReleaseInventory (compensate)
    I-->>O: Released
    Note over O: Saga ends: OrderRejected
```

### Choreographed sagas (events, plus Routing Slip as a middle ground)

No one is in charge. Each service reacts to events and emits its own: `OrderPlaced` → inventory emits `InventoryReserved` → payments emits `PaymentDeclined` → inventory reacts by releasing stock. The flow exists only as the sum of subscriptions. A routing slip sits between the two: no central runtime state, but the itinerary is still decided centrally at the start and carried with the message (MassTransit Courier is the clearest modern example, carrying both the itinerary and the compensation log).

```mermaid
sequenceDiagram
    participant Ord as Orders
    participant Inv as Inventory
    participant Pay as Payments
    Ord-)Inv: OrderPlaced (event)
    Inv-)Pay: InventoryReserved (event)
    Pay-)Inv: PaymentDeclined (event)
    Pay-)Ord: PaymentDeclined (event)
    Inv-)Ord: InventoryReleased (event)
    Note over Ord: Orders marks itself Rejected
```

### Tradeoffs

| Concern | Orchestration (Process Manager) | Choreography (events) | Routing Slip |
|---|---|---|---|
| Where the flow lives | One definition, readable in one place | Spread across subscribers; emergent | In the itinerary built at entry |
| Coupling | Orchestrator knows every participant's commands | Services know only event contracts | Entry point knows all steps; steps know nothing |
| Visibility ("where is order 1001?") | Built in; query the engine | Requires distributed tracing and event correlation | Requires tracing; slip log helps |
| Branching, waits, timers | Natural | Possible but scattered, hard to reason about | Poor; sequence is fixed |
| Compensation | Explicit and centrally ordered | Each service must listen for failure events and undo itself | Carried in the slip; reverse-ordered by activity log |
| Failure modes | Orchestrator availability and versioning | Cyclic event chains, lost events, nobody noticing a stuck saga | Tampered or stale slips; header loss |
| Change cost | Change one workflow definition (with versioning) | Change several services in lockstep | Change entry logic; steps unchanged |
| Team autonomy | Lower: orchestrator owner is a dependency | Higher: teams publish and subscribe freely | Moderate |
| Best fit | Complex, long-running, regulated, or human-in-the-loop flows | Simple flows with few steps, loose ownership, high-volume fan-out | Linear, per-message pipelines with compensation |

### Opinionated guidance

- **Start with choreography for notification-style flows** where downstream reactions are independent ("order placed → send email, update analytics, warm cache"). Nothing needs to be undone, and pub/sub is the simplest thing that works.
- **Switch to orchestration once there is a compensation path or more than three or four coordinated steps.** The moment someone draws a state diagram on a whiteboard to explain what happens on failure, that diagram should exist as code in Temporal, Step Functions, or Camunda rather than implied across five services.
- **Use durable-execution engines rather than hand-built saga tables.** Timers, retries, idempotent replay, and versioning are the hard part, and engines solve them.
- **Mix the two.** A common and healthy shape is orchestration *within* a bounded context (the order saga in the Orders domain) and choreography *between* contexts (Orders publishes `OrderCompleted`; other domains react on their own terms).
- **Make every step idempotent regardless.** Both styles deliver at least once; neither excuses non-idempotent participants.
- **Instrument choreography from day one.** Without a correlation ID propagated through every event and a trace backend, a choreographed saga that stalls is invisible until a customer complains.

---

[← Back to Overview](00-overview.md)
