# System Management

Getting messages flowing is the easy part. Running a messaging system in production, where flows are asynchronous, spread across processes, and loosely coupled on purpose, raises harder questions: what is happening right now, where did this message go, why is that queue growing, and how do I change behavior without redeploying? The system management patterns are the operational toolkit for a messaging architecture. They cover how to observe it without disturbing it, how to control it at runtime, how to test it while it runs, and how to clean it up when things go wrong. They are also the patterns that changed most in the two decades since the book, because they turned into what we now call observability, platform engineering, and SRE practice.

**Patterns in this file:**

- [Control Bus](#control-bus)
- [Detour](#detour)
- [Wire Tap](#wire-tap)
- [Message History](#message-history)
- [Message Store](#message-store)
- [Smart Proxy](#smart-proxy)
- [Test Message](#test-message)
- [Channel Purger](#channel-purger)
- [From System Management to Modern Observability](#from-system-management-to-modern-observability)

---

## Control Bus

> **Intent:** Manage a distributed messaging system by sending configuration, health, and control traffic over a separate set of channels that use the same messaging infrastructure as the business flows.

### Problem

A messaging solution is a set of independent components (routers, translators, adapters, consumers) spread across many hosts, often written by different teams. Each one has knobs: log levels, routing tables, thresholds, on/off switches. Each one also produces signals: heartbeats, error counts, throughput. Administering them one by one through local config files or per-process consoles does not scale, and it breaks the location independence that messaging was supposed to give you. The obvious fix is a separate management protocol, but that means a second network, a second set of credentials, and a second failure domain.

### Forces

- Components are distributed and loosely coupled, so a central admin needs a way to reach all of them without knowing where they run.
- Management traffic must never be starved or blocked by a backlog of business traffic. You cannot tell a component to stop if the stop command is queued behind a million orders.
- Building a separate management protocol and network doubles the operational surface.
- Control operations are powerful (stop, reroute, reconfigure), so they need stronger authorization than ordinary messages.
- Components should stay simple. Each one should expose a small management interface instead of embedding a whole admin subsystem.

### Solution

Give each component a second set of endpoints connected to dedicated **control channels**. A central console (or automation) publishes command messages on those channels and listens for event messages coming back. The same messaging middleware carries both planes, but the channels are logically separate and can be prioritized, secured, and monitored on their own.

```mermaid
flowchart LR
    subgraph Data plane
      A[Router] --> B[Translator] --> C[Consumer]
    end
    Console[Management Console] -- config / start / stop --> CB((Control Bus))
    CB -.-> A
    CB -.-> B
    CB -.-> C
    A -. heartbeat / stats / errors .-> CB
    B -. heartbeat / stats / errors .-> CB
    C -. heartbeat / stats / errors .-> CB
    CB --> Console
```

Typical message types on the bus are **configuration** (push a new routing table), **heartbeat** (I'm alive), **test messages** (see [Test Message](#test-message)), **exceptions** (structured error events), **statistics** (counts, latencies), and **live console** (requests to snapshot state). In practice the bus mixes [Command Messages](04-message-construction.md#command-message) going down and [Event Messages](04-message-construction.md#event-message) coming up.

### Proper Use Cases

- **Pausing a consumer during a downstream outage.** The ERP system is down for maintenance. Ops sends a "suspend" command to the order-posting consumer so messages accumulate safely in the queue instead of piling into the [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel). A "resume" command restarts it afterward.
- **Hot-swapping routing rules.** A [Content-Based Router](05-message-routing.md#content-based-router) for regional fulfillment gets a new routing table when a warehouse opens, pushed as a configuration message with no redeploy.
- **Fleet-wide config refresh.** Thirty instances of a pricing service subscribe to a broadcast refresh event, so a single publish makes every instance reload its configuration (this is exactly how Spring Cloud Bus works).
- **Turning on a [Detour](#detour) or [Wire Tap](#wire-tap)** for one flow while debugging a production issue, then turning it off again.
- **Centralized health aggregation.** Every adapter emits a heartbeat every 30 seconds. A watchdog raises an alert when a heartbeat goes missing, which catches hung processes that are still technically "up".
- **Throttling a noisy integration.** Lower the concurrency on a partner adapter during that partner's peak hours.

### When Not to Use / Pitfalls

- **Same channel, same backlog.** If the control messages share a queue or partition with business traffic, the control plane fails exactly when you need it. Keep control on separate destinations and ideally separate consumers or threads.
- **Unauthenticated control.** A control bus is a remote "stop everything" button. If any producer on the broker can publish to it, you have built a denial-of-service vector. Lock the control channels down with ACLs and sign the commands where you can.
- **Expression-based control buses.** Older Spring Integration control buses evaluated SpEL expressions from message payloads, and any Groovy-script control bus does the same. That is remote code execution if the channel is exposed. Prefer an allow-list of named commands.
- **Too much traffic on the bus.** Pushing detailed metrics through the control bus turns it into a second data plane. Send statistics to a metrics system and keep the bus for commands and coarse events.
- **Using it where a platform already exists.** On Kubernetes, the control plane (API server, operators, ConfigMaps) usually beats a homegrown command channel.

### Design Considerations

- **Push or pull.** Commands are push. For configuration, a compacted "desired state" topic (each component reads the latest value per key on startup) is more robust than one-shot commands, because a restarted instance still converges.
- **Idempotency and ordering.** "Set concurrency = 4" is safe to replay. "Increment concurrency" is not. Design control commands as declarative state.
- **Acknowledgement.** Ask components to confirm a command with an event, so the console knows which instances actually applied it.
- **Audit.** Record every control command, who sent it, and the result. Control actions are change events and belong in your change log.
- **Blast radius.** Address commands by component ID, group, or tag, and default to narrow targeting.

### Modern Implementations

| Platform | Control Bus incarnation |
|---|---|
| Apache Camel | `controlbus` component, e.g. `controlbus:route?routeId=orders&action=suspend` (also `start`, `stop`, `resume`, `status`, `stats`); JMX and the management REST/Jolokia endpoints |
| Spring Integration | Control Bus endpoint (`<int:control-bus>`, Java DSL `controlBus()`); newer versions use a command registry of named, allowed operations instead of free-form SpEL |
| Spring Cloud Bus | Broadcasts refresh and environment-change events over Kafka or RabbitMQ to all app instances |
| Kafka | Kafka Connect REST API (pause/resume/restart connectors); compacted config topics as desired-state control channels |
| RabbitMQ | Management HTTP API and `rabbitmqctl` for queue, policy, and connection control |
| ActiveMQ / Artemis | JMX MBeans and Jolokia for destination and consumer management |
| AWS | Lambda event source mappings toggled with `UpdateEventSourceMapping` (`Enabled=false`); AppConfig for dynamic config; EventBridge rules enabled or disabled |
| Feature-flag systems | LaunchDarkly, Unleash, OpenFeature-based providers act as a control bus for behavior switches |

### Related Patterns

- [Detour](#detour): the classic thing a control bus switches on and off.
- [Wire Tap](#wire-tap): often enabled through control-bus commands.
- [Test Message](#test-message): injected and verified as one of the control bus's duties.
- [Command Message](04-message-construction.md#command-message): the form control instructions take.
- [Event Message](04-message-construction.md#event-message): the form heartbeats and statistics take.
- [Message Bus](03-messaging-channels.md#message-bus): the control bus is a management-plane message bus that runs beside it.

---

## Detour

> **Intent:** Route messages through extra processing steps such as validation, logging, or debugging only when an administrator switches it on, and bypass those steps otherwise.

### Problem

Some processing is valuable only sometimes. Deep schema validation, verbose logging, payload capture, or a slow consistency check might be essential while you diagnose a problem or onboard a new partner, but too expensive to run on every message all the time. Hardwiring the step into the flow means paying for it permanently. Leaving it out means redeploying when you need it. You want to turn it on at runtime, for one flow, and turn it off again without touching code.

### Forces

- Extra steps cost latency and CPU. Validation of large XML documents or synchronous calls to a checker can dominate a flow's budget.
- Operators need to toggle behavior quickly during incidents, without a release.
- The main path should not have to know about the debugging logic.
- The toggle itself must be reliable. A switch that half-applies across a fleet is worse than none.

### Solution

Put a two-way [Content-Based Router](05-message-routing.md#content-based-router) at the start of the segment. Its decision depends on a control setting, not on message content. When the detour is on, messages go through the extra steps and then rejoin the main path. When it is off, they go straight through. A [Control Bus](#control-bus) command flips the setting.

```mermaid
flowchart LR
    In[Inbound] --> R{Detour on?}
    R -- no --> Next[Main processing]
    R -- yes --> V[Validate] --> L[Log / Inspect] --> Next
    CB((Control Bus)) -. set flag .-> R
```

Detours can be finer-grained than on/off. The router can apply the detour to a percentage of traffic, to one customer, or to messages carrying a debug header, which lets you diagnose one problem without loading the whole system.

### Proper Use Cases

- **Partner onboarding.** For the first two weeks after a new supplier goes live, route its EDI messages through strict validation and a human-review queue, then turn that off once error rates settle.
- **Incident diagnosis.** A downstream system reports corrupted addresses. Turn on a detour that logs full before-and-after payloads around the [Message Translator](02-messaging-systems.md#message-translator) for that one flow.
- **Sampling-based quality checks.** Send 1% of messages through an expensive reconciliation step that compares them with the system of record.
- **Compliance holds.** During an audit window, detour messages above a monetary threshold through an approval step.
- **Canarying a new transformation.** Detour a slice of traffic through a new version of an enrichment step to compare results before you switch everyone over.

### When Not to Use / Pitfalls

- **Permanent detours.** A detour that has been "temporarily" enabled for nine months is just a badly documented part of the main flow. Track detours as flags with owners and expiry dates.
- **Detours with side effects.** If the detour calls external systems or modifies the message, enabling it changes business behavior, not just observability. Keep diagnostic detours read-only.
- **Ordering changes.** A detour with asynchronous hops can reorder messages relative to those that skip it. If ordering matters, the detour must be synchronous or followed by a [Resequencer](05-message-routing.md#resequencer).
- **Inconsistent fleet state.** If the flag lives in local memory per instance, some instances detour and others don't. Use a shared config source with a known propagation time.
- **Using a detour when you need a [Wire Tap](#wire-tap).** If you only want to observe, a tap is cheaper and safer because the main path never waits on the extra step.

### Design Considerations

- **Inline vs. parallel.** A detour is inline: the message really goes through the extra steps and is delayed by them. That is the point when the steps validate or gate. For passive inspection, a wire tap avoids the latency.
- **Granularity of the switch.** A global switch is simplest. Per-tenant or per-header switches are more useful but need a richer configuration model, which in practice means a feature-flag service.
- **Failure handling inside the detour.** Decide whether a failing validation step blocks the message (gate) or just records a finding (advisory). Make that explicit in configuration.
- **Overhead when off.** The router check should be a cheap in-memory lookup, not a remote call per message.

### Modern Implementations

- **Apache Camel:** there is no dedicated DSL; the Camel docs model Detour as `.choice().when(method(controlBean, "isDetour")).to("direct:detour").end().to("direct:main")`, with the bean's flag flipped through JMX or the `controlbus` component.
- **Spring Integration:** a router or a `filter` whose expression reads a property from a refreshable bean, toggled through the control bus or Spring Cloud Config refresh.
- **Feature flags:** OpenFeature, LaunchDarkly, or Unleash flags evaluated in the routing decision, with targeting rules for per-tenant or percentage detours.
- **Service meshes:** Istio `VirtualService` header-match rules (for example `x-debug: true`) send selected requests through a debugging or validating proxy version.
- **AWS:** EventBridge rules toggled on and off to send matching events through a validation Lambda or Step Functions state; AppConfig flags read by the consumer.
- **Kafka Streams / Flink:** a branch keyed on a broadcast config stream (Flink's broadcast state pattern is a clean way to distribute the switch).

### Related Patterns

- [Content-Based Router](05-message-routing.md#content-based-router): the mechanism, with routing driven by control state rather than content.
- [Control Bus](#control-bus): how the detour is switched.
- [Wire Tap](#wire-tap): the non-blocking alternative when you only need to observe.
- [Message Filter](05-message-routing.md#message-filter): a detour often ends in a gate built from a filter.
- [Routing Slip](05-message-routing.md#routing-slip): another way to add optional steps per message.

---

## Wire Tap

> **Intent:** Inspect messages travelling on a point-to-point channel by copying each one to a secondary channel, without changing what the primary receiver sees.

### Problem

On a [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel), observing traffic is trivial: add another subscriber. On a [Point-to-Point Channel](03-messaging-channels.md#point-to-point-channel), it is not, because adding a second consumer makes it compete for messages and steal them from the real receiver. You still need to see what goes across, for debugging, auditing, analytics, or feeding a [Message Store](#message-store), and you cannot change the sender or receiver to do it.

### Forces

- Observation must not alter delivery semantics. The primary receiver must still get every message exactly as before.
- Inspection should add minimal latency to the main path.
- Copies can contain sensitive data and outlive the original message.
- You may want to tap only temporarily, or only a subset of traffic.

### Solution

Insert a simple component with one input and two outputs into the channel. It consumes each message, forwards it unchanged to the primary output, and publishes a copy to a secondary channel. It is in effect a fixed two-recipient [Recipient List](05-message-routing.md#recipient-list).

```
  Sender ──► [ in ] ──► ( Wire Tap ) ──► [ out ] ──► Receiver
                              │
                              └──► [ tap channel ] ──► Logger / Store / Analyzer
```

Because the tap is a consumer and producer on the main path, it adds one hop of latency, and it is a component that can fail. Modern implementations usually copy asynchronously, so a slow tap consumer cannot back-pressure the main flow.

### Proper Use Cases

- **Audit trail for regulated flows.** Tap the payment instruction channel into an immutable store so you can reconstruct exactly what was sent to the bank and when.
- **Live debugging.** Temporarily tap a queue feeding a misbehaving consumer to look at real payloads in a scratch queue, then remove the tap.
- **Feeding analytics without touching producers.** Copy order-confirmation messages to a stream that drives a real-time sales dashboard.
- **Shadow testing a new service.** Mirror production traffic to v2 of a consumer that processes it but whose outputs are discarded or compared, the service-mesh "traffic shadowing" form of the tap.
- **Populating a [Message Store](#message-store)** for later replay or reporting.
- **Security monitoring.** Copy authentication events from a point-to-point integration into a SIEM pipeline.

### When Not to Use / Pitfalls

- **PII and secret leakage.** This is the big one. A tap copies the whole message, including card numbers, health data, and tokens, into a channel that often has weaker access controls and longer retention than the original. Mask or drop fields at the tap (combine with a [Content Filter](06-message-transformation.md#content-filter)) and treat the tap channel as at least as sensitive as the source.
- **Synchronous taps that stall the main flow.** If the copy is sent synchronously and the tap channel is full or its broker is down, the main path stalls. Make the tap asynchronous and best-effort unless the tap is part of a compliance requirement.
- **Shallow copies.** In-process taps that share mutable payload objects let the tap consumer corrupt the main message, or the other way round. Copy deeply or use immutable payloads.
- **Shadow traffic with side effects.** Mirroring requests to a shadow service that writes to the real database, charges cards, or sends emails is a classic outage. Shadows must be sandboxed.
- **Unbounded tap queues.** Nobody consumes the debug tap after the incident ends, and it fills the broker's disk. Give taps TTLs and max lengths.
- **Taps on pub-sub channels.** If the channel is already publish-subscribe (a Kafka topic, an SNS topic), just add a subscriber. A tap component is unnecessary plumbing.

### Design Considerations

- **Where to tap.** A tap in the broker (RabbitMQ firehose, mesh mirroring) needs no application change but sees raw bytes. A tap in the application (Camel, Spring Integration) sees decoded messages and can filter or mask.
- **Sampling.** For high-volume channels, tap a percentage. Istio's `mirrorPercentage` and simple modulo sampling in code are both common.
- **Headers.** Mark tapped copies (`x-tap-source`, original message ID) so downstream consumers can tell a copy from an original and correlate the two.
- **Overhead.** Expect roughly double the broker publish load for a fully tapped channel. RabbitMQ's firehose in particular is expensive and should be on only briefly.

### Modern Implementations

- **Apache Camel:** `.wireTap("direct:audit")`, which sends an asynchronous copy of the exchange on a separate thread; use `copy` and `onPrepare` to control and sanitize the copy.
- **Spring Integration:** `<int:wire-tap channel="auditChannel"/>` as a channel interceptor, or `.wireTap("auditChannel")` in the Java DSL; global wire taps can match channels by name pattern.
- **RabbitMQ:** the firehose tracer (`rabbitmqctl trace_on`) republishes every publish and delivery to the `amq.rabbitmq.trace` exchange with `publish.<exchange>` and `deliver.<queue>` routing keys; the `rabbitmq_tracing` plugin writes traces to log files. Alternatively, bind an extra queue to the same exchange.
- **Kafka:** topics are pub-sub, so a new consumer group is a zero-impact tap; MirrorMaker 2 or a Connect sink copies traffic to another cluster or to storage.
- **AWS:** SNS fan-out to an extra SQS queue; an extra EventBridge rule target; VPC Traffic Mirroring at the packet level.
- **Azure Service Bus / GCP Pub/Sub:** an additional topic subscription; on Service Bus, a subscription filter can select only what you need.
- **Istio / Envoy:** `mirror` plus `mirrorPercentage` in a `VirtualService`, or Envoy `request_mirror_policies`; mirrored requests are fire-and-forget and their responses are discarded.

```yaml
# Istio: shadow 10% of traffic to v2, responses ignored
http:
- route:
  - destination: { host: orders, subset: v1 }
  mirror: { host: orders, subset: v2 }
  mirrorPercentage: { value: 10.0 }
```

### Related Patterns

- [Recipient List](05-message-routing.md#recipient-list): a wire tap is a fixed two-recipient list.
- [Message Store](#message-store): the most common destination for tapped copies.
- [Detour](#detour): the inline alternative when the inspection must gate the message.
- [Content Filter](06-message-transformation.md#content-filter): strip sensitive fields before the copy leaves.
- [Publish-Subscribe Channel](03-messaging-channels.md#publish-subscribe-channel): makes a tap unnecessary when the channel already fans out.

---

## Message History

> **Intent:** Let a message carry a record of every component it has passed through, so its path can be analyzed and debugged.

### Problem

In a loosely coupled system, a message moves through routers, translators, and adapters whose wiring may be dynamic. When a message arrives wrong, or arrives somewhere unexpected, nobody can say which path it took. Logs exist on each component but are scattered and hard to correlate. Loosely coupled designs also make loops possible, where a message bounces between two routers forever, and nothing on a single node can detect that.

### Forces

- Components should stay decoupled. None of them should need a global map of the flow.
- Debugging needs the actual path, not the intended one.
- Recording every hop adds bytes to every message.
- The history must survive across process and protocol boundaries.

### Solution

Each component appends an entry to a list in the message header as the message passes through it: an identifier, usually a timestamp, and sometimes the component type. Because the list travels with the message, any receiver can inspect the full path, and any component can spot itself already in the list and stop a loop.

```
 Header: history = []
   ──► Router A        history = [A]
   ──► Translator B    history = [A, B]
   ──► Enricher C      history = [A, B, C]
   ──► Receiver        inspects [A, B, C]; on error, logs the full path
```

When a message is split, joined, or used to cause new messages (a reply, a follow-up event), copy the history, or a reference to it, into the derived messages. That is the step that turns per-message history into an end-to-end trace.

### Proper Use Cases

- **Root-causing a bad transformation.** A customer record arrives with the wrong currency. The history shows it went through the legacy normalizer rather than the new one because a dynamic routing rule misfired.
- **Loop detection.** Two [Dynamic Routers](05-message-routing.md#dynamic-router) with conflicting rules forward a message back and forth. A component that finds its own ID already in the history twice rejects the message to the [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel).
- **Latency attribution.** Timestamps per hop show that 90% of an order's end-to-end time is spent waiting in the queue in front of the inventory adapter.
- **Error reports with context.** When a message hits the [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel), its history tells the on-call engineer exactly how far it got.
- **Compliance evidence.** A record of which screening steps a payment passed through, attached to the payment itself.

### When Not to Use / Pitfalls

- **Unbounded header growth.** Long pipelines, retries, and loops can make the history larger than the payload, and some brokers cap header size (Kafka's record size; SQS's message limit, which is 1 MiB including attributes as of October 2026; verify current limits). Cap the list or keep only IDs.
- **History lost at boundaries.** Adapters that rebuild messages, or bridges between protocols, silently drop custom headers. History you can't trust is worse than none.
- **Using it as the only observability.** A history in the message is visible only once you have the message. If the message is lost, the history is lost with it. Emit spans or logs too.
- **Leaking topology.** Histories in messages sent to external partners expose your internal component names. Strip them at the edge.

### Design Considerations

- **Inline vs. out-of-band.** The book's form stores the whole path in the message. Modern tracing stores only a trace ID and parent span ID in the message and sends the per-hop records to a collector. That keeps messages small and survives message loss, at the cost of needing a tracing backend.
- **Granularity.** Record components, not every internal method. Long histories hide the signal.
- **Clock skew.** Per-hop timestamps from different hosts are only roughly comparable. Use them for coarse latency, not precise ordering.
- **Derived messages.** Define a convention for how splits, aggregations, and replies inherit or reference history. In tracing terms, a batch consumer uses span links to many parents.

### Modern Implementations

- **Spring Integration:** `@EnableMessageHistory` (or `<int:message-history/>`) adds a `history` header with each tracked component's name, type, and timestamp; you can restrict tracking by component name pattern.
- **Apache Camel:** message history is on by default in many versions and is printed in the error log when an exchange fails; enable or disable it via `camelContext.setMessageHistory(...)`. The Camel Tracer and the `camel-opentelemetry` component give per-step detail.
- **OpenTelemetry:** the direct successor. W3C `traceparent` and `tracestate` go in message headers or attributes, and every hop records a span. See the closing section of this file.
- **AWS:** X-Ray propagates through SQS via the `AWSTraceHeader` system attribute and through SNS, EventBridge, and Lambda; segments are joined into a service map.
- **Kafka:** record headers carry trace context; the OpenTelemetry Java agent and client instrumentations inject and extract it automatically.
- **Azure Service Bus:** the `Diagnostic-Id` application property (W3C trace context) is set by the SDKs and correlated in Application Insights.

### Related Patterns

- [Message Store](#message-store): stores history centrally instead of only in the message.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): links derived messages; trace IDs are a specialized correlation ID.
- [Envelope Wrapper](06-message-transformation.md#envelope-wrapper): the history lives in the envelope, not the body.
- [Routing Slip](05-message-routing.md#routing-slip): the plan for where a message will go; history is the record of where it went.
- [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel): where history pays off most during triage.

---

## Message Store

> **Intent:** Capture information about every message in a central store so you can report on, audit, and reconstruct message flows without losing the decoupled, transient nature of the channels.

### Problem

Messaging is transient by design. Once a message is consumed, it's gone. That is fine for throughput but bad for anyone who needs to answer "how many orders did we send to the warehouse yesterday?", "show me the exact invoice we transmitted to that customer last March", or "what was the average time between order and shipment notice?". [Message History](#message-history) shows the path of one message but gives no aggregate view, and it vanishes when the message is consumed.

### Forces

- Reporting and audit need durable, queryable records.
- Storing every message in full is expensive in disk, I/O, and compliance exposure.
- The store must not become a synchronous dependency of the main path.
- Different message types have different schemas, so a single relational schema for all of them is awkward.

### Solution

Use a [Wire Tap](#wire-tap) (or a pub-sub subscription) on the channels of interest to send copies of each message to a central store. Store at least the key headers (message ID, correlation ID, timestamp, channel, type) and, depending on need, the full payload. Because message ID and correlation ID are recorded, the store can join request and reply, and the parts of a split, into end-to-end flows.

```mermaid
flowchart LR
    P[Producer] --> Q1[Channel A] --> T1((Tap)) --> C1[Consumer 1]
    C1 --> Q2[Channel B] --> T2((Tap)) --> C2[Consumer 2]
    T1 -. copy .-> MS[(Message Store)]
    T2 -. copy .-> MS
    MS --> R[Reports / Audit / Replay]
```

A choice the book flags and is still central: **store headers only, or headers plus payload.** Header-only stores are compact and good for flow metrics. Full-payload stores enable replay and forensic audit but bring storage cost and data-protection obligations.

### Proper Use Cases

- **Regulatory audit.** Financial messaging (payment instructions, trade confirmations) stored immutably for the retention period the regulator mandates, queryable by message ID and counterparty.
- **Dispute resolution with partners.** Retrieve the exact EDI 850 purchase order transmitted on a given date to settle a "we never got it" argument.
- **Flow-level KPIs.** Join order-placed and shipment-confirmed events by correlation ID to measure fulfillment cycle time per region.
- **Replay after a consumer bug.** A consumer mis-parsed messages for three hours. Fix it, then replay that window from the store into the corrected consumer.
- **Rebuilding a read model.** Recompute a search index or reporting table from the full history of events.
- **Debugging intermittent issues** by querying all messages for one customer across all channels in a time window.

### When Not to Use / Pitfalls

- **Unbounded growth.** Storing every payload forever on a high-volume channel quickly reaches terabytes. Define retention per message type up front, tier to cold storage, and delete on schedule.
- **PII and the right to erasure.** A message store full of customer data is a GDPR or CCPA liability. Deleting one person from an immutable store is hard. Consider storing tokenized payloads, encrypting per subject (crypto-shredding), or storing only references.
- **Synchronous write on the main path.** If the producer waits for the store write, the store's latency and availability become the flow's. Write asynchronously.
- **Replaying into live systems carelessly.** Replay from the store re-triggers side effects unless the consumers are [Idempotent Receivers](07-messaging-endpoints.md#idempotent-receiver) or replay goes to an isolated target.
- **Treating the store as the source of truth by accident.** Unless you are deliberately doing event sourcing, the store is a copy. Don't let business processes start reading from it.

### Design Considerations

- **Schema.** A common pattern is a fixed relational or columnar table for headers plus a blob or JSON column for the payload. Search engines (OpenSearch) help with ad hoc queries; object storage (S3, GCS) plus a query engine (Athena, BigQuery) is cheapest at scale.
- **Immutability.** For audit, use WORM storage (S3 Object Lock, immutable blob storage) so the store itself is trustworthy.
- **Indexing by correlation ID** is what makes the store useful for flow reconstruction. Make sure every producer actually sets one.
- **Retention tiers.** For example, hot for 7 days with full payloads, warm for 90 days with headers and compressed payloads, cold for 7 years for regulated types only.
- **Access control.** The store aggregates everything, so it is the most valuable target in the integration estate. Audit who reads it.

### Modern Implementations

- **Apache Kafka:** the log is a message store. Time- or size-based retention (`retention.ms`, `retention.bytes`), compaction for latest-per-key, and tiered storage to object stores extend retention cheaply. Consumers can rewind by offset or timestamp.
- **Kafka Connect sinks** (S3, GCS, Elasticsearch, JDBC) build the classic tapped store from topics with no producer change.
- **AWS:** EventBridge archive and replay (archive matching events, then replay a time window to a bus); Kinesis Data Firehose to S3; SQS message retention up to 14 days.
- **GCP Pub/Sub:** message retention on topics and subscriptions, plus seek to a timestamp or snapshot to replay; BigQuery subscriptions write messages straight into tables.
- **Azure:** Event Hubs Capture writes to Blob or Data Lake storage in Avro; Service Bus doesn't store consumed messages, so pair it with a tap.
- **Spring Integration:** the `MessageStore` abstraction (`JdbcMessageStore`, Redis, MongoDB) backs aggregators, claim checks, and persistent queue channels; it is a working store for in-flight messages, not an audit archive.
- **Event stores:** EventStoreDB, Axon Server, and Marten (on PostgreSQL) for event sourcing, where the store is the source of truth.

### Related Patterns

- [Wire Tap](#wire-tap): the usual feed into the store.
- [Message History](#message-history): the per-message path; the store is the global view.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): the key that turns stored messages into flows.
- [Claim Check](06-message-transformation.md#claim-check): a store used to hold payloads in flight rather than for audit.
- [Idempotent Receiver](07-messaging-endpoints.md#idempotent-receiver): makes replay from the store safe.
- [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery): persistence for delivery, as opposed to persistence for analysis.

---

## Smart Proxy

> **Intent:** Track messages to and from a request-reply service that sends replies to a caller-supplied return address, by intercepting the request, substituting its own reply channel, and forwarding the reply to the original requestor.

### Problem

A [Wire Tap](#wire-tap) works for one-way channels, but request-reply is harder when the service honors a [Return Address](04-message-construction.md#return-address). Every requestor names its own reply channel, so replies scatter across many channels you can't easily tap. You want to measure response times, log request-reply pairs, or enforce SLAs for the service, and you can't modify the service or every client.

### Forces

- The service must keep working unchanged and still reply to "the return address".
- Requestors must still receive their replies on their own channels.
- Correlating requests with replies requires state, and that state must survive at least the time the request is outstanding.
- The proxy sits in the critical path of every call, so its latency and availability matter.

### Solution

Put the proxy in front of the service on the request channel. For each request, it stores the original return address (and the correlation key) and replaces the return address with the proxy's own reply channel. The service replies to the proxy, which looks up the original return address, optionally records metrics, and forwards the reply.

```mermaid
sequenceDiagram
    participant R as Requestor
    participant P as Smart Proxy
    participant S as Service
    R->>P: request (replyTo = R.reply, id = 42)
    Note over P: store 42 -> R.reply, start timer
    P->>S: request (replyTo = P.reply, id = 42)
    S->>P: reply (correlationId = 42)
    Note over P: look up 42, record latency
    P->>R: reply (correlationId = 42) to R.reply
```

The proxy is the place where you can measure true service time (excluding the requestor's own queues), enforce timeouts, and detect replies that never come.

### Proper Use Cases

- **SLA monitoring for a legacy quote service.** A mainframe pricing service accessed over MQ with JMSReplyTo; the proxy records per-request latency and alerts when p99 exceeds the contract.
- **Detecting lost replies.** The proxy notices requests without a reply after N seconds and emits a timeout event, which no individual requestor can do for the fleet.
- **Auditing request-reply pairs** for a credit-check service, writing request and reply together to a [Message Store](#message-store).
- **Transparent version migration.** The proxy sends requests to v1 or v2 of the service while preserving reply routing for callers.
- **Rate limiting and admission control** in front of a fragile backend, with replies still routed correctly.

### When Not to Use / Pitfalls

- **Single point of failure.** A stateful proxy that loses its correlation map on restart strands every in-flight reply. Persist the map, or encode the original return address inside the forwarded message so the proxy can be stateless.
- **Unbounded correlation state.** Replies that never arrive leave entries forever. Expire them with [Message Expiration](04-message-construction.md#message-expiration) semantics.
- **Correlation mismatches.** If the service doesn't copy the message ID into the reply's correlation ID, the proxy can't match. Verify the service's behavior first.
- **When the protocol is synchronous HTTP.** Building a smart proxy by hand for HTTP or gRPC is wasted effort. A sidecar or API gateway already does it.
- **Adding it everywhere.** Each proxy adds a hop and a component to operate. Use it where you genuinely need to see request-reply behavior you can't instrument directly.

### Design Considerations

- **Stateless variant.** Put the original return address in a header of the forwarded request (an envelope field). The service is expected to echo it back, which only works if the service propagates headers. When it doesn't, you need state.
- **Scaling.** Multiple proxy instances need shared correlation state (Redis, a database) or a reply channel per instance so each instance gets back its own replies.
- **Metrics.** The proxy is a natural emitter of RED metrics (rate, errors, duration) and of client spans in a trace.
- **Security.** Rewriting reply addresses is powerful. Validate that the original return addresses are channels the requestor may legitimately use, so the proxy can't be abused to inject replies into arbitrary queues.

### Modern Implementations

- **Service meshes (Envoy, Istio, Linkerd):** the sidecar is a smart proxy for synchronous protocols, giving per-request latency, retries, timeouts, and traces without touching the service.
- **API gateways** (Kong, AWS API Gateway, Azure API Management) play the same role at the edge.
- **JMS / ActiveMQ / IBM MQ:** implement it with a small consumer that rewrites `JMSReplyTo`, keeps a map by `JMSMessageID`, and forwards on `JMSCorrelationID`; Camel or Spring Integration make this a few lines.
- **Apache Camel:** a route that saves `JMSReplyTo` into a header or cache, sets its own reply queue, and a second route that restores the destination using `toD("jms:${header.originalReplyTo}")`.
- **Spring for Apache Kafka:** `ReplyingKafkaTemplate` uses the `KafkaHeaders.REPLY_TOPIC` and `CORRELATION_ID` headers; a proxy rewrites the reply-topic header the same way.
- **RabbitMQ:** the `reply_to` and `correlation_id` properties, including direct reply-to (`amq.rabbitmq.reply-to`), which a proxy must handle carefully because those pseudo-queues are tied to the requesting channel.

### Related Patterns

- [Return Address](04-message-construction.md#return-address): the field the proxy rewrites.
- [Correlation Identifier](04-message-construction.md#correlation-identifier): how replies are matched to stored addresses.
- [Request-Reply](04-message-construction.md#request-reply): the interaction being observed.
- [Wire Tap](#wire-tap): the simpler tool for one-way channels.
- [Control Bus](#control-bus): where the proxy reports its metrics.
- [Message Store](#message-store): where request-reply pairs go for audit.

---

## Test Message

> **Intent:** Verify that a running messaging component is processing correctly by periodically injecting known messages into the live flow and checking the results.

### Problem

Heartbeats tell you a component is alive. They don't tell you it is correct. A translator can be up and responsive while producing garbage because of a bad mapping, a stale reference table, or a dependency returning defaults. Monitoring throughput and errors won't catch it if the outputs look valid but are wrong. You need to check the function of the live system, not just its pulse, and you can't do that with production data because you don't know the right answer for it.

### Forces

- Only known inputs with known expected outputs allow a real correctness check.
- Test messages must flow through the same path as real ones to be meaningful.
- They must not cause real business effects (orders shipped, cards charged, emails sent).
- Results must be separated from real output before it reaches consumers who would act on it.
- Components shouldn't need to know they are being tested, or the test proves less.

### Solution

The book describes four parts:

1. **Test data generator:** creates test messages with known content and expected results.
2. **Test message injector:** inserts them into the live input stream, marked so they can be identified (a header flag, or a reserved data value such as a test customer ID).
3. **Test message separator:** a [Content-Based Router](05-message-routing.md#content-based-router) on the output that diverts test results away from the real consumers.
4. **Test data verifier:** compares actual output with expected output and reports via the [Control Bus](#control-bus).

```
 Generator ─► Injector ─┐
                        ▼
 Real input ─► [ Component under test ] ─► Separator ─┬─► Real consumers
                                                       └─► Verifier ─► Control Bus / alerts
```

Marking choice matters. A header flag is clean but can be stripped by intermediaries. A reserved data value (account `TEST-0001`) survives any transformation but requires every downstream system to recognize it.

### Proper Use Cases

- **Catching silent mapping regressions.** Every five minutes, inject a canned order through the order-to-ERP translator and compare the output field by field with the expected document. A deployment that broke the tax-code mapping is caught within minutes, before customers notice.
- **Validating reference data freshness.** A test message for a known product checks that the enricher returns the current price list, not last quarter's.
- **End-to-end flow probes.** A synthetic shipment event travels through routing, enrichment, and the carrier adapter to a sandbox carrier endpoint, measuring end-to-end latency and correctness.
- **Post-deploy smoke checks.** Immediately after a release, inject a suite of test messages and gate the rollout on the verifier's result.
- **Partner connectivity checks.** Periodic "ping" documents sent to a trading partner's test mailbox through the production adapter confirm certificates and endpoints are still valid.

### When Not to Use / Pitfalls

- **Test data leaking into business systems.** The classic failure is a test order that gets shipped, a test payment that settles, or test sales that inflate revenue dashboards. Every system that might see the test marker must honor it, and analytics pipelines must filter it.
- **Components that behave differently for tests.** If a component short-circuits on the test flag, you are testing the short-circuit, not the real logic. Separate at the output, not inside the component.
- **Stateful components.** Test messages can change state (inventory decremented, aggregates altered). Use dedicated test entities whose state is reset, or components with no lasting side effects.
- **Over-frequent probes.** Test traffic at high frequency adds load and noise. Every few minutes is usually enough.
- **Verifier drift.** Expected results go stale when business rules change legitimately, which produces false alarms that train people to ignore the check. Version expected results with the code.

### Design Considerations

- **Marking strategy:** header flag vs. reserved data; many teams use both for defense in depth.
- **Coverage:** one probe per critical path and per major message variant; don't try to test everything in production.
- **Isolation of effects:** route test outputs to sandbox endpoints, or use tenants or accounts that downstream systems treat as test.
- **Alerting:** a failed test message should page the owning team with the diff, not just "probe failed".
- **Pre-production use:** the same generator and verifier, run against staging with Testcontainers or broker emulators, give you integration tests for free.

### Modern Implementations

- **Synthetic monitoring:** AWS CloudWatch Synthetics canaries, Datadog Synthetic Monitoring, Grafana k6 and Synthetic Monitoring, and Checkly run scripted probes on a schedule; for messaging, a canary publishes a message and polls for the expected effect.
- **Apache Camel:** the `dataset` component generates known messages and the `mock` component asserts expected outputs; `camel-test` and `AdviceWith` replace endpoints in tests.
- **Spring Integration:** `spring-integration-test` with `MockIntegrationContext` and mock message handlers for in-process verification.
- **Kafka:** dedicated test keys or a `test=true` header, with Kafka Streams branches separating test output; Testcontainers Kafka for pre-production.
- **AWS:** Step Functions or EventBridge Scheduler triggering a synthetic event; EventBridge rules can filter out events with a test attribute before production targets.
- **Contract testing:** Pact message contracts verify that producers and consumers agree on message shape; it complements, but doesn't replace, live test messages.

### Related Patterns

- [Control Bus](#control-bus): where test results and alerts are reported.
- [Content-Based Router](05-message-routing.md#content-based-router): the test message separator.
- [Detour](#detour): can route test messages through extra verification.
- [Channel Purger](#channel-purger): cleans up leftover test messages.
- [Message Filter](05-message-routing.md#message-filter): keeps test messages out of systems that must never see them.

---

## Channel Purger

> **Intent:** Remove unwanted messages from a channel, either all of them or a selected subset, so that leftover or poisoned messages don't disturb testing or production.

### Problem

Channels hold state. When a test run is aborted, its leftover messages sit in the queue and break the next run's assertions. When a bug produces thousands of malformed messages, they sit in front of good ones and either fail repeatedly or get processed wrongly. Persistent channels with [Guaranteed Delivery](03-messaging-channels.md#guaranteed-delivery) make this worse, because restarts don't clear anything. Somebody needs a controlled way to empty the channel.

### Forces

- Tests need a known, empty starting state.
- In production, deleting messages is destructive and often irreversible.
- Selective removal requires inspecting messages, which is slower than a bulk purge.
- Discarded messages may still be needed later for analysis or reprocessing.

### Solution

A channel purger is a consumer, or a broker admin operation, that drains a channel. The simple form discards everything. The selective form uses a [Selective Consumer](07-messaging-endpoints.md#selective-consumer) or filter to remove only matching messages, and the careful form moves removed messages to a [Message Store](#message-store) or holding queue rather than deleting them.

```
 [ orders queue: ✓ ✓ ✗ ✗ ✓ ✗ ]
            │
      ( Channel Purger, selector: schemaVersion = 'bad-1.3' )
            ├──► removed ✗ ✗ ✗ ──► [ quarantine / store ]
            └──► leaves  ✓ ✓ ✓  in place
```

### Proper Use Cases

- **Test isolation.** Before each integration test suite, purge the queues the system under test reads from, so earlier failed runs can't leak messages into assertions.
- **Clearing a poison backlog.** A producer bug emitted 50,000 messages with a broken schema version. Selectively move them to a quarantine queue, fix the producer, and later replay or discard them.
- **Resetting an environment.** Wipe a shared staging environment's queues before a performance test so backlog doesn't skew results.
- **Removing expired work after an outage.** After a six-hour outage, price-update messages are obsolete because a full refresh will run. Purging them avoids processing stale data and lets the system catch up.
- **Draining a dead letter queue** after its messages have been triaged, redriven, or archived.

### When Not to Use / Pitfalls

- **Purging production without a copy.** The most common regret. Export or move messages first, then delete. "Purge" should rarely be the first action in production.
- **Purging the wrong environment.** Purge APIs are fast and final. Require explicit confirmation, restrict IAM permissions, and name environments loudly.
- **Purging instead of fixing.** Repeatedly purging a DLQ hides a systemic problem. Investigate why messages land there.
- **Using [Message Expiration](04-message-construction.md#message-expiration) poorly.** If messages naturally become worthless after some time, set a TTL so the broker purges them. A manual purger shouldn't do a TTL's job.
- **Racing active consumers.** Purging while consumers are running can produce surprising results, including in-flight messages that are redelivered after the purge. Pause consumers first.

### Design Considerations

- **Bulk vs. selective.** Bulk purges are broker-native and fast. Selective purges need a consumer that reads, inspects, and either acknowledges (removes) or re-queues each message, which is slower and can reorder messages.
- **Auditability.** Log who purged what, when, and how many messages, through the [Control Bus](#control-bus) or your change log.
- **Log-based systems differ.** Kafka has no queue to purge. "Purging" means moving the consumer group's offset forward or truncating the log, and other consumer groups are unaffected unless you delete records.

### Modern Implementations

- **AWS SQS:** `PurgeQueue` deletes all messages, can take up to 60 seconds to complete, and is limited to once per 60 seconds per queue. There is no selective purge, so receive and delete with a filter in code.
- **RabbitMQ:** `rabbitmqctl purge_queue <name>`, the management UI or HTTP API (`DELETE /api/queues/{vhost}/{name}/contents`), or the AMQP `queue.purge` method; per-queue `x-message-ttl` and `x-max-length` policies bound growth.
- **ActiveMQ Classic / Artemis:** JMX `purge()` on a queue; Artemis supports `removeMessages(filter)` with a selector for selective purges.
- **Azure Service Bus:** historically no single purge call, so you drain with receive-and-delete in batches; Service Bus Explorer in the portal offers purge, and newer SDKs add batch deletion.
- **GCP Pub/Sub:** seek a subscription to the current time to mark all backlog as acknowledged, which is effectively a purge for that subscription; a snapshot taken first makes it reversible.
- **Kafka:** `kafka-consumer-groups.sh --reset-offsets --to-latest --execute` skips a group past the backlog; `kafka-delete-records.sh` truncates partitions up to an offset; temporarily lowering `retention.ms` is the blunt instrument.

### Related Patterns

- [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel): the queue most often purged, after triage.
- [Invalid Message Channel](03-messaging-channels.md#invalid-message-channel): where malformed messages should go so they don't need purging from main channels.
- [Message Store](#message-store): keep a copy before you discard.
- [Selective Consumer](07-messaging-endpoints.md#selective-consumer): the mechanism for selective purges.
- [Test Message](#test-message): purging removes leftover test traffic.
- [Message Expiration](04-message-construction.md#message-expiration): automatic purging by age.

---

## From System Management to Modern Observability

The system management patterns were written when "monitoring" meant a JMX console and log files. Their intent survived, but almost every one has turned into a standard platform capability. If you're designing a messaging system today, you rarely build these components yourself. You configure them, and you need to know which modern tool is which pattern so you can tell when one is missing.

### Message History → OpenTelemetry trace context propagation

[Message History](#message-history) carried the whole path inside the message. Distributed tracing splits that idea in two: the message carries only a small context, and every hop reports a span to a collector, which assembles the path.

- **W3C Trace Context in headers.** The producer injects `traceparent` (`00-<32-hex trace-id>-<16-hex parent span-id>-<flags>`) and optionally `tracestate` into message headers: Kafka record headers, AMQP application properties, SQS message attributes, Service Bus application properties. The consumer extracts it and continues the trace. W3C Baggage carries business context such as tenant ID alongside.
- **Messaging semantic conventions.** OpenTelemetry defines standard span names and attributes for messaging: `messaging.system` (`kafka`, `rabbitmq`, `aws_sqs`, ...), `messaging.destination.name`, `messaging.operation.type` (`create`, `send`, `receive`, `process`, `settle`), `messaging.message.id`, `messaging.consumer.group.name`, plus system-specific ones like Kafka partition and offset. Producer spans use span kind `PRODUCER`, consumer spans `CONSUMER`.
- **Batches use links, not parents.** A consumer that processes 500 messages in one batch can't have 500 parents, so the conventions use span links to each message's creation context. This is the modern answer to how derived messages inherit history.
- **Gaps to watch.** Context is lost wherever an adapter rebuilds messages without copying headers, in [Messaging Bridges](03-messaging-channels.md#messaging-bridge) between protocols, and in brokers that strip unknown properties. Test propagation across every boundary, not just in-process.

What tracing gives you that the book's history didn't: the path survives even if the message is lost, timing is precise per hop, and you get a service map across the whole estate for free. What it doesn't: you can't answer path questions from the message alone, so keep a trace ID in your logs and in your DLQ messages.

### Message Store → event sourcing and log retention

Kafka, Pulsar, Kinesis, and Event Hubs collapsed the line between channel and [Message Store](#message-store). The log is retained by policy (days, forever with tiered storage, or latest-per-key with compaction), so "replay" is just a consumer reading from an earlier offset. Event sourcing goes one step further and makes the store the system of record, with state derived from it. Managed archives such as EventBridge archive and replay, Pub/Sub retention with seek and snapshots, and Event Hubs Capture give the same capability on platforms whose channels are not logs. The old concerns still apply, and they're now bigger: retention cost, PII in immutable logs (crypto-shredding is the standard answer), and schema evolution across years of stored events.

### Consumer-lag monitoring

The book's statistics on the [Control Bus](#control-bus) have a modern centerpiece: **lag**. It is the single most useful health signal for asynchronous systems, because it measures whether consumers are keeping up, independent of whether they report themselves healthy.

- Kafka: per-partition offset lag per consumer group (Burrow, kafka-lag-exporter, Confluent and cloud consoles, client metric `records-lag-max`); alert on *time* lag, not just message count.
- SQS: `ApproximateAgeOfOldestMessage` and `ApproximateNumberOfMessagesVisible` in CloudWatch.
- Pub/Sub: `subscription/oldest_unacked_message_age` and `num_undelivered_messages`.
- Service Bus: active, scheduled, and dead-lettered message counts per entity.
- RabbitMQ: queue depth, unacked counts, and publish vs. deliver rates via the Prometheus plugin.

Lag also drives autoscaling (KEDA scales Kubernetes consumers on lag or queue depth), which is the control bus acting on statistics automatically.

### Test Message → synthetic monitoring and canaries

[Test Message](#test-message) is now synthetic monitoring: scheduled canaries (CloudWatch Synthetics, Datadog, Checkly, k6) that exercise real paths with known inputs and assert on outputs. Canary deployments extend the same idea to releases: send a slice of real traffic to the new version and compare error rates and latency before rollout continues (Argo Rollouts, Flagger). The book's rules about marking test data and separating its effects matter even more, because synthetic traffic now runs constantly. Tag it in a header and in trace baggage so analytics, billing, and fraud systems can exclude it.

### Control Bus → feature flags and dynamic configuration

The [Control Bus](#control-bus) split into several specialized planes. Feature-flag services (LaunchDarkly, Unleash, Flagsmith, with OpenFeature as the vendor-neutral API) handle behavior switches and [Detours](#detour). Dynamic configuration services (AWS AppConfig, Azure App Configuration, Consul, Spring Cloud Config with Spring Cloud Bus) push settings. Kubernetes operators and GitOps controllers reconcile desired state, which is the declarative form of control commands. Broker admin APIs (Kafka Connect REST, RabbitMQ management API) handle pause and resume. The design advice is unchanged: authenticate control, audit it, make commands declarative and idempotent, and keep the control plane independent of the data plane's backlog.

### DLQ redrive tooling

The book's [Dead Letter Channel](03-messaging-channels.md#dead-letter-channel) plus [Channel Purger](#channel-purger) became a managed workflow: inspect, fix, and **redrive**. SQS has native DLQ redrive to the source queue (`StartMessageMoveTask`, also in the console), Service Bus Explorer can resubmit dead-lettered messages, RabbitMQ Shovel moves messages between queues, and Spring Kafka and Kafka Connect support dead-letter topics with headers recording the failure reason. A good redrive practice keeps the original headers and trace context, records the redrive in the message's history, rate-limits the redrive so it doesn't flood a recovering consumer, and relies on [Idempotent Receivers](07-messaging-endpoints.md#idempotent-receiver) because some messages will be processed twice.

### Replay-based testing

Combine [Message Store](#message-store), [Wire Tap](#wire-tap), and [Test Message](#test-message) and you get replay testing. You capture real production traffic and replay it against a new version in an isolated environment, then diff the outputs.

- Kafka: copy a window of a topic to a staging cluster (MirrorMaker 2, or a consumer started at a timestamp offset) and run the new consumer against it.
- EventBridge: replay an archive window to a test bus.
- Pub/Sub: seek a test subscription to a snapshot.
- HTTP and RPC: mesh traffic mirroring (Istio `mirror`) for live shadowing, or capture-and-replay tools such as GoReplay. Diffing proxies such as Twitter's Diffy compare responses between versions.

The rules are the same as for any tap of production data: scrub PII before it leaves production, isolate all side effects, and make the replay target unable to reach real external systems.

The common thread across all of these is that the 2003 patterns describe *what* a well-run messaging system has to do. Modern platforms supply the *how*, but they rarely supply it by default. Trace propagation, lag alerts, retention policies, and redrive procedures are still design decisions that someone has to make on purpose.

---

[← Back to Overview](00-overview.md)
