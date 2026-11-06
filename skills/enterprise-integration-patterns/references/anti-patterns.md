# Anti-patterns

A catalogue of integration smells. Each entry gives the smell, why it hurts, how to diagnose it, and the remedy as named patterns. Use it in DIAGNOSE mode (start from the symptom index) and in REVIEW mode (to explain a finding). Entry numbers are stable identifiers for citing a smell; entries are grouped by theme, so the numbers are not sequential within each group.

## Symptom index

| Production symptom | Likely smells |
|---|---|
| Duplicate charges, emails, shipments | [1](#1-non-idempotent-consumer), [2](#2-lease-shorter-than-processing), [3](#3-ack-after-side-effect-without-dedup-atomicity), [9](#9-command-on-a-publish-subscribe-channel), [21](#21-trusting-exactly-once) |
| Missing events while state is committed (or phantom events) | [4](#4-dual-write), [5](#5-ack-before-processing), [14](#14-non-durable-subscription-for-business-events) |
| A queue or partition stops moving | [6](#6-poison-message-loop), [12](#12-hot-key), [16](#16-aggregator-without-timeout) |
| Messages vanish silently | [7](#7-router-without-default-branch), [8](#8-silent-filter-or-stranding-selector), [11](#11-unwatched-dead-letter-channel) |
| Out-of-order updates | [10](#10-global-order-assumption), [13](#13-lifecycle-split-across-datatype-channels), [11](#11-unwatched-dead-letter-channel) |
| Timeouts, cascading failures, latency | [17](#17-synchronous-call-chain), [18](#18-request-reply-everywhere), [19](#19-chatty-fine-grained-messages) |
| Stale actions (expired OTPs, old prices) | [15](#15-perishable-message-without-expiration) |
| Unexplainable flow behavior | [20](#20-event-chain-as-hidden-workflow), [22](#22-missing-correlation) |
| Every change needs many teams | [23](#23-shared-database-across-teams), [24](#24-enterprise-wide-canonical-model), [25](#25-smart-esb) |
| Broker disk or memory fills | [14](#14-non-durable-subscription-for-business-events) (abandoned durable variant), [26](#26-blobs-through-the-broker), [27](#27-unbounded-retry) |
| Data leaks via copies | [28](#28-wire-tap-without-content-filter) |

## Delivery and duplicates

### 1. Non-idempotent consumer

- **Smell**: handler increments balances, inserts rows without a unique key, sends email, or calls a PSP with no idempotency key.
- **Why it hurts**: at-least-once delivery guarantees duplicates (crash before ack, rebalance, lease expiry, producer retry, redrive). Each one repeats the side effect.
- **Diagnose**: count duplicate side effects by business key; correlate with deploys, rebalances, and redrive events. Deliver every message twice in a test.
- **Remedy**: [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver): absolute state instead of deltas, upserts keyed by business ID, version guards, or an inbox table committed with the business change; pass idempotency keys to external APIs.

### 2. Lease shorter than processing

- **Smell**: SQS visibility timeout, Service Bus lock, Pub/Sub ack deadline, or Kafka `max.poll.interval.ms` shorter than worst-case processing.
- **Why it hurts**: the message becomes visible to another worker mid-processing; two workers do the same work, or a Kafka consumer is evicted and its partition reassigned.
- **Diagnose**: compare p99 handler duration to the lease; look for rebalances or redelivery counts > 1 during slow periods.
- **Remedy**: size leases above p99 and extend them for long work ([Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel), [Polling Consumer](catalog/07-messaging-endpoints.md#polling-consumer)); smaller batches; plus [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver).

### 3. Ack after side effect without dedup atomicity

- **Smell**: "check Redis, process, write Redis" or "mark processed, then process".
- **Why it hurts**: crash windows produce duplicates or permanent skips; concurrent duplicates both pass the check.
- **Diagnose**: inspect the order of check, effect, mark, ack; look for non-atomic check-then-set.
- **Remedy**: insert-first with a unique constraint or `SET NX`, ideally the dedup row in the same DB transaction as the change (transactional inbox, an extension of [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver)).

### 4. Dual write

- **Smell**: `db.commit(); broker.publish();` or the reverse; or two publishes that must both happen.
- **Why it hurts**: a crash between them leaves committed state with no event (consumers never learn) or an event for rolled-back state (phantom).
- **Diagnose**: reconcile counts of state changes versus events per period; grep for commit followed by publish.
- **Remedy**: [Transactional Client](catalog/07-messaging-endpoints.md#transactional-client) as a transactional outbox with a CDC or polling relay (extension), see [Outbox and inbox](catalog/07-messaging-endpoints.md#outbox-and-inbox-the-modern-transactional-client--idempotent-receiver).

### 5. Ack before processing

- **Smell**: auto-ack, auto-commit with async work, ack on dispatch to a thread pool, Celery early ack.
- **Why it hurts**: a crash after ack loses the message, regardless of broker durability.
- **Diagnose**: find where ack/commit happens relative to the DB commit; kill a worker mid-handler in staging.
- **Remedy**: ack after processing ([Message Endpoint](catalog/02-messaging-systems.md#message-endpoint)); in dispatchers, commit only the contiguous completed watermark ([Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher)).

### 6. Poison message loop

- **Smell**: exception → nack with requeue → same exception, forever; or a Kafka consumer stuck retrying one offset.
- **Why it hurts**: one bad message consumes capacity indefinitely and blocks ordered processing behind it.
- **Diagnose**: redelivery counts climbing for the same message ID; partition lag on one partition only; identical stack traces repeating.
- **Remedy**: max delivery count then [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel); route deserialization and schema failures straight to an [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel).

### 27. Unbounded retry

- **Smell**: `while(true)` retry, `UNLIMITED_ATTEMPTS`, `max_retries=None`, retries without backoff, retrying validation errors.
- **Why it hurts**: hammers a recovering dependency, blocks the queue, outlives the message's usefulness, and hides permanent failures.
- **Diagnose**: retry metrics; downstream load spikes during incidents; error classes being retried that can never succeed.
- **Remedy**: bounded retries with jittered backoff for transient errors only, delayed retry channels, then [Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel); respect [Message Expiration](catalog/04-message-construction.md#message-expiration).

### 21. Trusting "exactly-once"

- **Smell**: "we enabled Kafka EOS / SQS FIFO dedup / Service Bus duplicate detection, so handlers need not be idempotent".
- **Why it hurts**: those features cover narrow scopes (Kafka-to-Kafka transactions; producer resends within a window). Database writes, HTTP calls, emails, and redrives fall outside them.
- **Diagnose**: list every side effect outside the broker's transactional scope.
- **Remedy**: [Idempotent Receiver](catalog/07-messaging-endpoints.md#idempotent-receiver) everywhere; see [Why "exactly-once delivery" is a myth](catalog/07-messaging-endpoints.md#why-exactly-once-delivery-is-a-myth-across-boundaries) and [Kafka EOS scope](catalog/07-messaging-endpoints.md#kafka-exactly-once-semantics-eos-what-it-does-and-doesnt-cover).

## Channel and intent

### 9. Command on a Publish-Subscribe Channel

- **Smell**: `ChargeCard` or `ShipOrder` published to a topic.
- **Why it hurts**: adding a second subscriber (analytics, a new service, a random consumer group per pod) executes the command twice.
- **Diagnose**: imperative message names on topics; more than one consumer group on a command topic.
- **Remedy**: [Command Message](catalog/04-message-construction.md#command-message) on a [Point-to-Point Channel](catalog/03-messaging-channels.md#point-to-point-channel) with one owner; restrict consumer ACLs; or publish a past-tense [Event Message](catalog/04-message-construction.md#event-message) and let the owner decide.

### 13. Lifecycle split across Datatype Channels

- **Smell**: `order.created`, `order.amended`, `order.cancelled` on separate topics, consumed by one service that needs them in order.
- **Why it hurts**: no ordering exists across channels; consumers see a cancel before the create.
- **Diagnose**: "entity not found" errors, then later success on retry; version regressions.
- **Remedy**: one channel per entity stream keyed by entity ID with a [Format Indicator](catalog/04-message-construction.md#format-indicator) type header ([Datatype Channel](catalog/03-messaging-channels.md#datatype-channel), "When Not to Use").

### 14. Non-durable subscription for business events

- **Smell**: temporary queues, anonymous consumer groups, core NATS subscriptions for events that must not be missed. Mirror smell: abandoned durable subscriptions filling disk.
- **Why it hurts**: restarts silently lose events; abandoned subscriptions accumulate until the broker hits quota.
- **Diagnose**: gaps after deploys; subscriptions with no active consumers and growing backlog.
- **Remedy**: [Durable Subscriber](catalog/07-messaging-endpoints.md#durable-subscriber) with stable names; subscription inventory; auto-delete-on-idle where supported.

### 15. Perishable message without expiration

- **Smell**: OTPs, quotes, ride offers, or requests whose caller timed out, with no TTL.
- **Why it hurts**: after a backlog drains, stale and sometimes harmful work executes.
- **Diagnose**: actions taken long after `occurredAt`; consumer outage followed by a burst of obsolete processing.
- **Remedy**: [Message Expiration](catalog/04-message-construction.md#message-expiration) checked at broker and consumer; expired to DLQ or counted. Never on business facts.

## Routing and state

### 7. Router without default branch

- **Smell**: a Content-Based Router or switch over message type with no `otherwise`.
- **Why it hurts**: unmatched messages are dropped silently; a producer schema change becomes data loss.
- **Diagnose**: compare input count to sum of branch counts.
- **Remedy**: default branch to an [Invalid Message Channel](catalog/03-messaging-channels.md#invalid-message-channel) with a metric ([Content-Based Router](catalog/05-message-routing.md#content-based-router)).

### 8. Silent filter or stranding selector

- **Smell**: a Message Filter that drops without counting; a Selective Consumer on a queue whose selectors do not cover all messages.
- **Why it hurts**: "where did my message go?" with no evidence; stranded messages sit until expiry.
- **Diagnose**: unmatched messages aging on a queue; filter drop counts absent.
- **Remedy**: count and optionally divert drops ([Message Filter](catalog/05-message-routing.md#message-filter)); exhaustive selectors or a catch-all consumer ([Selective Consumer](catalog/07-messaging-endpoints.md#selective-consumer)).

### 10. Global order assumption

- **Smell**: code assumes messages arrive in publish order while running Competing Consumers, multiple partitions, or async completion.
- **Why it hurts**: updates apply out of order; stale state overwrites fresh state.
- **Diagnose**: version regressions per entity; order violations only after scaling out.
- **Remedy**: key by entity (partition key, `MessageGroupId`, `SessionId`, ordering key) ([Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers)); version guards in the receiver; [Resequencer](catalog/05-message-routing.md#resequencer) only if order cannot be preserved upstream.

### 11. Unwatched Dead Letter Channel

- **Smell**: DLQ exists, nobody alerts on it; or DLQ retention shorter than source; or blind redrive.
- **Why it hurts**: "the system that never loses messages" loses them quietly; redrive without a fix loops; skipping a dead-lettered message in an ordered key corrupts state.
- **Diagnose**: DLQ depth and age; messages expiring from the DLQ; redrive history.
- **Remedy**: alerts, retention above source, context headers, rate-limited redrive after a fix, park-the-key policy for ordered streams ([Dead Letter Channel](catalog/03-messaging-channels.md#dead-letter-channel), [DLQ redrive tooling](catalog/08-system-management.md#dlq-redrive-tooling)).

### 12. Hot key

- **Smell**: one tenant or entity produces most traffic on a single partition or message group.
- **Why it hurts**: that partition lags while others idle; tail latency for everyone sharing it.
- **Diagnose**: per-partition lag skew; per-key throughput.
- **Remedy**: finer keys or key salting where strict per-key order is not needed; [Message Dispatcher](catalog/07-messaging-endpoints.md#message-dispatcher) for per-key parallelism inside a partition ([Competing Consumers](catalog/07-messaging-endpoints.md#competing-consumers)).

### 16. Aggregator without timeout

- **Smell**: completion only by count; in-memory repository; no closed-group record.
- **Why it hurts**: one lost fragment pins a group forever; a deploy drops all open groups; late fragments create zombie groups.
- **Diagnose**: open-group count and age of oldest group rising; memory growth.
- **Remedy**: [Aggregator](catalog/05-message-routing.md#aggregator) with a persistent repository, primary completion condition plus timeout, partial-result policy, dedup by `(correlationId, sequence)`, closed-key tracking.

### 20. Event chain as hidden workflow

- **Smell**: A's event triggers B, whose event triggers C, and the business outcome depends on the whole chain, with compensation scattered across services.
- **Why it hurts**: nobody can see or change the process; stuck flows are invisible until customers complain.
- **Diagnose**: "where is order 1001?" requires grepping five services; compensation logic duplicated.
- **Remedy**: [Process Manager](catalog/05-message-routing.md#process-manager) (prefer a durable-execution engine) once there is compensation or more than three or four steps; keep choreography for independent reactions ([Orchestration vs. Choreography](catalog/05-message-routing.md#orchestration-vs-choreography)).

## Style and coupling

### 17. Synchronous call chain

- **Smell**: A calls B calls C calls D per user request.
- **Why it hurts**: availability multiplies (four services at 99.9% give roughly 99.6%); latency adds; one slow service stalls all.
- **Diagnose**: trace waterfalls; timeouts cascading during a single dependency's incident.
- **Remedy**: keep RPC only for the decision the user waits on; move the rest to [Messaging](catalog/01-integration-styles.md#messaging) with [Event Message](catalog/04-message-construction.md#event-message) or [Command Message](catalog/04-message-construction.md#command-message); see [Remote Procedure Invocation](catalog/01-integration-styles.md#remote-procedure-invocation).

### 18. Request-reply everywhere

- **Smell**: every message waits on a reply with a short timeout.
- **Why it hurts**: RPC coupling with worse debuggability; threads pile up; orphaned late replies.
- **Diagnose**: the caller has nothing to do while waiting; replies are only acknowledgements.
- **Remedy**: use [Request-Reply](catalog/04-message-construction.md#request-reply) only where the answer is needed; otherwise fire a command and react to a follow-up event; or use plain RPC honestly.

### 19. Chatty fine-grained messages

- **Smell**: `setName`, `setEmail`, `save` as separate commands; per-row messages for a million-row batch; fan-out to known consumers by N sequential RPC calls.
- **Why it hurts**: ordering and partial-update hazards, per-message overhead, coupling the sender to every consumer.
- **Diagnose**: many messages per business action; sender code listing consumers.
- **Remedy**: coarse, self-contained [Command Message](catalog/04-message-construction.md#command-message)s; chunked [Splitter](catalog/05-message-routing.md#splitter) output; [Publish-Subscribe Channel](catalog/03-messaging-channels.md#publish-subscribe-channel) instead of sender-side fan-out.

### 22. Missing correlation

- **Smell**: no message ID; replies matched by business key; trace context dropped at a bridge or adapter; handlers copying IDs by hand (and forgetting).
- **Why it hurts**: replies mismatch, dedup is impossible, flows cannot be reconstructed during incidents.
- **Diagnose**: try to follow one order across services from logs alone.
- **Remedy**: [Correlation Identifier](catalog/04-message-construction.md#correlation-identifier) (plus causation ID) propagated by middleware; [Message History](catalog/08-system-management.md#message-history) via OpenTelemetry trace context.

### 23. Shared database across teams

- **Smell**: service B reads or writes service A's tables; triggers used as an event system.
- **Why it hurts**: every schema change requires coordinated releases; hidden contracts; contention.
- **Diagnose**: cross-team grants on tables; migration PRs needing sign-off from several teams.
- **Remedy**: CDC as a [Channel Adapter](catalog/03-messaging-channels.md#channel-adapter) or an outbox to publish events; read models owned by consumers ([Shared Database](catalog/01-integration-styles.md#shared-database)).

### 24. Enterprise-wide canonical model

- **Smell**: one `Customer` schema with hundreds of optional fields for every system; a committee owns it.
- **Why it hurts**: lock-step versioning, superset bloat, semantic disagreement hidden behind shared names.
- **Diagnose**: extension blobs everywhere; months-long change approvals.
- **Remedy**: bounded-context-scoped [Canonical Data Model](catalog/06-message-transformation.md#canonical-data-model), published languages between contexts, anti-corruption layers (DDD extension), canonical identifiers first ([The Enterprise Debate](catalog/06-message-transformation.md#canonical-data-model-the-enterprise-debate)).

### 25. Smart ESB

- **Smell**: routing, orchestration, transformation, and business rules accumulate in a central hub owned by an integration team.
- **Why it hurts**: a monolith nobody owns; every integration waits on one backlog; a single point of failure.
- **Diagnose**: business logic in mapping files; teams bypassing the hub.
- **Remedy**: smart endpoints, dumb pipes; federated [Message Broker](catalog/05-message-routing.md#message-broker)s; broker-native config-driven routing; domain-owned translators ([Message Bus](catalog/03-messaging-channels.md#message-bus)).

## Payload and operations

### 26. Blobs through the broker

- **Smell**: multi-megabyte PDFs, images, or batch files in message bodies; raising broker size limits cluster-wide for outliers.
- **Why it hurts**: hard size limits, throughput loss, replication and retention cost, consumer memory pressure.
- **Diagnose**: message size histograms; produce errors near the limit.
- **Remedy**: [Claim Check](catalog/06-message-transformation.md#claim-check) (store-then-send, lifecycle TTL sized to retention plus DLQ plus replay); [Message Sequence](catalog/04-message-construction.md#message-sequence) only when no shared store exists.

### 28. Wire Tap without Content Filter

- **Smell**: full copies of payment or health messages tapped into a debug queue or store with weaker ACLs and longer retention.
- **Why it hurts**: data exposure and erasure obligations; unbounded debug queues fill disks.
- **Diagnose**: inventory taps, stores, DLQs and their ACLs and retention.
- **Remedy**: [Wire Tap](catalog/08-system-management.md#wire-tap) with an allowlist [Content Filter](catalog/06-message-transformation.md#content-filter), TTLs and max lengths on tap channels, governed [Message Store](catalog/08-system-management.md#message-store).

### 29. Over-engineering a simple system

- **Smell**: Kafka, a saga orchestrator, a schema registry, and a canonical model for a CRUD app with one database and one team.
- **Why it hurts**: operational cost and failure modes with no corresponding benefit; slower delivery.
- **Diagnose**: no independently deployed consumers; no deferrable work; no fan-out.
- **Remedy**: function calls and one database; at most one job queue with Competing Consumers and a DLQ. See [When the other styles are still the right call](catalog/01-integration-styles.md#when-the-other-styles-are-still-the-right-call).
