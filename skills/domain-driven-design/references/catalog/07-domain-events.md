# Domain Events

Aggregates keep consistency inside a single transaction, but real business rules rarely stop at one aggregate: when a backlog item is committed to a sprint, the sprint, the burndown chart, the team's notifications and possibly another bounded context all need to know. Domain events make "something significant happened" a first-class part of the model, so those reactions can happen without one giant transaction. The four patterns here form a stack. [Domain Events](#domain-events) defines what an event is. [Domain Event Publishing](#domain-event-publishing) gets it reliably to local and remote subscribers. The [Event Store](#event-store) persists every event as an ordered, append-only log. [Event Sourcing](#event-sourcing) goes one step further and makes that log the system of record for aggregate state.

**Patterns in this file:**

- [Domain Events](#domain-events)
- [Domain Event Publishing](#domain-event-publishing)
- [Event Store](#event-store)
- [Event Sourcing](#event-sourcing)

## Domain Events

> **Intent:** Model something that happened in the domain, which domain experts care about, as an explicit, immutable object named in the Ubiquitous Language.
> **Sources:** Vernon ch. 8; DDD Reference (Evans, 2015); prefigured by HandlingEvent in Evans ch. 7

### Problem

Without explicit events, the rule "when X happens, Y must follow" gets buried in whatever code happens to run after X. Typical symptoms:

- An application service that commits a backlog item, then updates the sprint, recalculates the burndown, emails the team and calls the reporting system, all in one transaction. One slow SMTP server rolls back the business change.
- Transactions that modify three or four aggregates at once because there was no other way to propagate the change. This leads to lock contention and to aggregates that grow until they cover the whole workflow.
- Other systems poll `last_modified` columns and diff rows to guess what changed and why.
- Audit tables populated by database triggers that record *that* a row changed but not the business reason.
- Columns like `status_changed_flag` that exist only so a batch job can find work.

### Forces

- Domain experts naturally speak in triggers: "when a backlog item is committed…", "once the cargo is unloaded at its destination…".
- [Aggregates](05-aggregates.md#aggregates) should be small and modified one per transaction, yet many rules span aggregates.
- Decoupling producers from consumers makes the producer simpler, but it makes it harder to see who reacts to what.
- Rich payloads spare subscribers from querying back; they also couple subscribers to the producer's model.
- Events are facts and must not change, yet their schemas will need to evolve.

### Solution

A domain event is a fact recorded in the past tense, using the Ubiquitous Language. Its name usually mirrors the command that caused it: `commitTo(sprint)` on `BacklogItem` produces `BacklogItemCommitted`, and `assignUser` on `Role` produces `UserAssignedToRole`. If you can't find a past-tense business phrase for something, it probably isn't a domain event. It may be a technical notification or a command in disguise.

Vernon's modeling guidance for event properties:

- **When it happened.** An `occurredOn` timestamp, plus an `eventVersion` for schema evolution. Vernon's `DomainEvent` interface requires just these two.
- **Which aggregate it concerns.** The identity of the aggregate that raised it, plus the tenant in a multi-tenant system such as SaaSOvation.
- **What subscribers need.** Include the parameters that caused the event, and any derived state a subscriber would otherwise have to query back for. For `BacklogItemCommitted`, that means the sprint id, and possibly the product id so the sprint can be found without loading the item.
- **Immutability.** All state is set in the constructor and nothing can be changed afterwards. An event is a fact, and you don't edit history.

On **identity**, an event published only inside one bounded context is usually treated like a Value Object, and its properties identify it. Once events cross process boundaries, subscribers need to recognize duplicates, so each event needs a unique identity. That identity can be the event store's sequence number, a generated UUID, or the combination of aggregate id, aggregate version and event type.

Vernon also covers a less common case: **events modeled as aggregates**. Sometimes a client asks directly for an event to be recorded, rather than the event arising as a side effect of aggregate behavior. In that case the event can be a small aggregate with its own repository. The repository is append-only, with no updates or deletes, and the event is still published to messaging once it is stored.

```mermaid
sequenceDiagram
    participant C as Client
    participant AS as BacklogItemApplicationService
    participant BI as BacklogItem (aggregate)
    participant P as DomainEventPublisher
    participant S as Subscribers (event store, local handlers)
    C->>AS: commitBacklogItemToSprint(tenant, itemId, sprintId)
    AS->>BI: commitTo(sprint)
    BI->>BI: enforce invariants, change state
    BI->>P: publish(BacklogItemCommitted)
    P->>S: handleEvent(...)
    AS-->>C: done (one aggregate, one transaction)
```

```java
public interface DomainEvent {
    int eventVersion();
    Instant occurredOn();
}

public record BacklogItemCommitted(
        TenantId tenantId,
        BacklogItemId backlogItemId,
        SprintId committedToSprintId,
        int eventVersion,
        Instant occurredOn) implements DomainEvent {

    public BacklogItemCommitted(TenantId t, BacklogItemId b, SprintId s) {
        this(t, b, s, 1, Instant.now());
    }
}

public class BacklogItem {
    // ...
    public void commitTo(Sprint sprint) {
        assertArgumentNotNull(sprint, "Sprint must not be null.");
        assertArgumentEquals(sprint.tenantId(), tenantId(), "Sprint must be of same tenant.");
        assertArgumentEquals(sprint.productId(), productId(), "Sprint must be of same product.");
        if (!isScheduledForRelease()) {
            throw new IllegalStateException("Must be scheduled for release to commit to sprint.");
        }
        if (isCommittedToSprint() && !sprint.sprintId().equals(sprintId())) {
            uncommitFromSprint();
        }
        elevateStatusWith(BacklogItemStatus.COMMITTED);
        this.sprintId = sprint.sprintId();

        DomainEventPublisher.instance().publish(
            new BacklogItemCommitted(tenantId(), backlogItemId(), sprintId()));
    }
}
```

The aggregate enforces its own invariants transactionally and announces the result. Whatever must happen to `Sprint` happens in a separate transaction triggered by the event; this is [Use Eventual Consistency Outside the Boundary](05-aggregates.md#use-eventual-consistency-outside-the-boundary) made concrete.

### Evans vs. Vernon

The 2003 blue book has no Domain Event pattern. Its closest relative is `HandlingEvent` in the cargo example (ch. 7). That is an Entity recording a real-world occurrence (cargo loaded or unloaded at a location), and a cargo's delivery history is derived from its handling events. This anticipates event sourcing, but it is modeled as ordinary persistent entities, not as a publishing mechanism. Evans added Domain Events as a building block in his talks after the book, and as a named pattern in the 2015 *DDD Reference*. There he frames them as a way to reason about distributed systems and consistency across aggregates.

Vernon turned the idea into a full implementation discipline in ch. 8: naming, properties, identity, publishing, storing and forwarding. In ch. 13 events also became the main way his bounded contexts integrate. Modern practice goes further still. Event Storming treats events as the *starting point* of modeling rather than an implementation detail, and many teams distinguish internal domain events from published integration events.

### Proper Use Cases

- **Cross-aggregate rules in one context.** `BacklogItemCommitted` causes `Sprint` to record the committed item in its own transaction, so neither aggregate grows to contain the other.
- **Propagating identity changes across contexts.** Identity and Access publishes `UserAssignedToRole`, and the Collaboration context reacts by creating or enabling a `Moderator` collaborator. Collaboration never queries IAM's tables.
- **Cargo handling.** Registering a `HandlingEvent` (cargo unloaded in Hong Kong) raises an event that triggers re-inspection of the `Cargo` for misdirection. The DDD Sample app does this asynchronously via a cargo-inspection service.
- **User-facing notifications.** `PostedToDiscussion` in CollabOvation drives email and push notifications outside the transaction that stores the post.
- **Replacing batch synchronization.** A nightly "find changed tenants" job becomes a subscriber to `TenantActivated` and `TenantDeactivated`.
- **Business-meaningful audit.** `UserPasswordChanged` and `TenantAdministratorRegistered` record *why* state changed, not just the before and after rows.

### When Not to Use / Pitfalls

- **CRUD events.** Events like `BacklogItemUpdated` with a field diff carry no domain meaning and push interpretation onto every subscriber. If the only events are Created, Updated and Deleted, the model is probably anemic.
- **Commands in disguise.** `SendWelcomeEmail` is a command. An event states a fact and doesn't tell anyone what to do.
- **Modifying other aggregates synchronously in the same transaction.** Vernon warns explicitly that a local subscriber must not change a second aggregate within the publishing transaction. That silently breaks the one-aggregate-per-transaction rule.
- **Using events to enforce a true invariant.** If two things must always be consistent, they belong inside one aggregate boundary, not on opposite ends of an event.
- **Leaking internal events as the public contract.** Every rename becomes a breaking change for other teams. Publish a curated [Published Language](10-context-mapping.md#published-language) instead.
- **Untraceable chains.** Event A triggers B, which triggers C, and nobody can explain the workflow anymore. Make long flows explicit with a [Long-Running Process](02-architecture.md#long-running-processes).

### Implementation Notes

- Model events as Java records, Kotlin `data class`es with `val`s, C# records, or TypeScript `readonly` types. Keep them free of framework annotations where possible.
- **Collect, then dispatch** is the dominant modern style. The aggregate records events in an internal list, and the repository or unit of work dispatches them after persistence. Examples are Spring Data's `AbstractAggregateRoot` with `registerEvent` and `@DomainEvents`, and an EF Core `SaveChanges` override that dispatches through MediatR. This avoids Vernon's static publisher and makes aggregates trivially testable.
- Decide deliberately whether in-process handlers run before commit (same transaction) or after commit. Spring's `@TransactionalEventListener(phase = AFTER_COMMIT)` makes that choice explicit.
- Unit-test aggregates by asserting on the events they emit, not only on their state.
- For cross-context envelopes, a standard such as CloudEvents gives you id, source, type and time for free.

### Related Patterns

- [Aggregates](05-aggregates.md#aggregates): aggregates raise events, and events carry consequences beyond the aggregate boundary.
- [Use Eventual Consistency Outside the Boundary](05-aggregates.md#use-eventual-consistency-outside-the-boundary): events are the mechanism.
- [Value Objects](03-entities-and-value-objects.md#value-objects): events share their immutability and are often composed of value objects.
- [Event-Driven Architecture](02-architecture.md#event-driven-architecture): the architectural style built on events.
- Domain Event (Microservices Patterns) (see the `microservices-patterns` skill): the same pattern seen from a service-decomposition angle.
- Event Message (EIP) (see the `enterprise-integration-patterns` skill): how an event looks on the wire.

## Domain Event Publishing

> **Intent:** Deliver each domain event from the aggregate that raised it to every interested subscriber, local or remote, without losing it, inventing it or applying it twice.
> **Sources:** Vernon ch. 8, ch. 13; DDD Reference

### Problem

The naive implementation sends to the message broker inside the business transaction. If the database commit then fails, consumers act on an event that never happened. Reversing the order means committing first and then sending. If the process crashes between the two steps, or the broker is down, the event is lost and other contexts drift silently. This is the classic **dual write**. Teams also discover that brokers redeliver: a consumer that charges a card or sends an email on every delivery does it twice. Finally, an aggregate that imports a Kafka client has become impossible to unit-test.

### Forces

- The domain model should not depend on messaging infrastructure.
- The state change and the record that the event happened must be atomic.
- The broker may be unavailable while the database is fine, and vice versa.
- Practical delivery is at-least-once. "Exactly once" only holds within narrow boundaries.
- Consumers want autonomy: some can join your broker, while others can only make HTTP calls.
- Ordering usually matters per aggregate, and rarely globally.

### Solution

**1. Lightweight local publishing.** Vernon's `DomainEventPublisher` is a minimal, thread-confined observer. Each request thread has its own list of subscribers held in a `ThreadLocal`. The application service resets the publisher, registers the subscribers it needs, then invokes the domain. Aggregates call `DomainEventPublisher.instance().publish(event)` without knowing who listens. The publisher also refuses new subscriptions while it is publishing, which prevents re-entrancy surprises.

```java
public class DomainEventPublisher {
    private static final ThreadLocal<DomainEventPublisher> instance =
        ThreadLocal.withInitial(DomainEventPublisher::new);
    private boolean publishing;
    private List<DomainEventSubscriber<?>> subscribers = new ArrayList<>();

    public static DomainEventPublisher instance() { return instance.get(); }

    public <T> void subscribe(DomainEventSubscriber<T> s) {
        if (!publishing) subscribers.add(s);
    }

    @SuppressWarnings("unchecked")
    public <T> void publish(T event) {
        if (publishing) return;
        try {
            publishing = true;
            for (var s : subscribers) {
                var type = s.subscribedToEventType();
                if (type == DomainEvent.class || type == event.getClass()) {
                    ((DomainEventSubscriber<T>) s).handleEvent(event);
                }
            }
        } finally { publishing = false; }
    }

    public void reset() { if (!publishing) subscribers = new ArrayList<>(); }
}
```

**2. Store, then forward.** One subscriber listens to *all* events and appends them to the [Event Store](#event-store) in the same transaction as the aggregate change. Vernon wires this subscriber with an aspect that runs before every application service method. Delivery to remote contexts then happens *out of band*, by reading the store.

```mermaid
flowchart LR
    A[Aggregate] -->|publish| P[DomainEventPublisher]
    P -->|same tx| ES[(Event Store<br/>+ aggregate tables)]
    ES --> F[Forwarder<br/>tracks last published id]
    F --> MQ[[Message broker]]
    ES --> NL[REST notification log<br/>current + archived]
    MQ --> R1[Consumer context<br/>idempotent receiver]
    NL -. polls .-> R2[Consumer context<br/>tracks its position]
```

**3. Two ways to reach remote contexts.**

- **Messaging middleware.** A notification service reads stored events after the last id recorded in a published-notification tracker. It sends them to a broker exchange (Vernon uses RabbitMQ), then advances the tracker. A crash between send and advance causes resends, never losses.
- **REST notification feeds.** The event store is sliced into fixed-size *notification logs* in the style of Atom feeds. The *current log* (e.g. `/notifications`) holds the newest, partially filled slice. *Archived logs* (e.g. `/notifications/41-60`) are full and never change, so they can be cached aggressively by HTTP intermediaries. Each log links to the previous and next slices. Consumers poll, remember the last notification they processed, and walk forward. They can start from the first archived log to catch up from scratch. The producer keeps no subscriber state at all.

**4. The consistency problem.** Vernon lays out three ways to keep the model, the event store and the messaging system consistent:

| Option | How | Trade-off |
|---|---|---|
| Shared datastore | Broker persistence and domain model live in the same database, one local transaction | Rarely possible with real brokers |
| Global (XA) transactions | Two-phase commit across database and broker | Slow, operationally fragile, unsupported by Kafka and most cloud services |
| Event store + forwarding | Events are stored with the model in one local transaction, and a separate process forwards them | Simple and robust. Duplicates are possible, so receivers must be idempotent |

The third option is what the industry now calls the **Transactional Outbox (see the `microservices-patterns` skill)**. The relay is either a poller, which is Vernon's approach, or change data capture tailing the database log (Debezium's outbox event router). Both give at-least-once delivery, with ordering preserved per aggregate if you partition by aggregate id.

**5. Idempotent receivers.** At-least-once delivery means every receiver must tolerate duplicates. Vernon describes two strategies. One is to make operations idempotent by nature: "set status to committed" can be applied twice. The other is de-duplication: record the ids of handled messages, or the highest notification id processed, in the *receiver's* datastore, in the same transaction as the resulting domain change.

```kotlin
@Transactional
fun handle(n: Notification<UserAssignedToRole>) {
    if (processedMessages.existsById(n.notificationId)) return   // duplicate
    val e = n.event
    if (e.roleName == "Moderator") {
        collaboratorService.enableModerator(e.tenantId, e.username)
    }
    processedMessages.save(ProcessedMessage(n.notificationId))     // same tx
}
```

### Evans vs. Vernon

Evans's *DDD Reference* names the pattern but leaves the mechanics open. Vernon supplies concrete mechanisms: the thread-local publisher, store-and-forward, both messaging and REST feeds, an explicit analysis of the consistency options, and de-duplication. Since then the industry has standardized on the outbox, usually with change data capture. The static thread-local publisher has aged badly: it breaks under async/await, coroutines and reactive pipelines, so dependency-injected or collect-and-dispatch approaches have replaced it. Atom itself has faded, but the pull-based feed idea is still sound and shows up in HTTP event-feed APIs.

### Proper Use Cases

- **Broker-based integration.** Identity and Access publishes `UserAssignedToRole` and `TenantDeactivated` through RabbitMQ, and Collaboration and Agile PM subscribe.
- **Feeds for slow-moving consumers.** ProjectOvation exposes a notification feed to a reporting team that cannot or will not join the internal broker. Cached archived logs keep the load trivial.
- **An outbox in a monolith or service.** Postgres plus Debezium plus Kafka for an order or shipping system where a lost event means a lost shipment.
- **Onboarding a new consumer.** A new context replays from notification id 1 of the archived logs and builds its local state before going live.
- **Crash-tolerant forwarding.** The forwarder dies after sending a batch but before updating its tracker. On restart it resends, and receivers discard the duplicates.
- **Cargo handling from the edge.** Port systems submit handling reports, and `HandlingEvent` registrations are forwarded reliably to tracking and customer-notification contexts.

### When Not to Use / Pitfalls

- **Publishing to the broker inside the database transaction** is the dual-write bug, however rarely it bites.
- **Reaching for XA** in a cloud environment where neither side really supports it.
- **Assuming the broker gives "exactly once".** Kafka transactions cover Kafka-to-Kafka processing, not your email provider or payment gateway.
- **Assuming global ordering.** Design for order within an aggregate's stream, and make consumers tolerate interleaving across aggregates.
- **Thread-local publishers in async code.** Subscribers registered on one thread are invisible to a continuation that resumes on another.
- **Publishing everything externally.** A remote consumer should only see a deliberate [Published Language](10-context-mapping.md#published-language).

### Implementation Notes

- **Spring.** Spring Modulith's Event Publication Registry is an outbox for application events, and it can externalize them to Kafka or AMQP.
- **.NET.** MassTransit and NServiceBus offer outboxes, and Wolverine integrates its outbox with Marten.
- **Axon** handles storage and distribution of events through Axon Server.
- **Debezium.** Use the outbox table pattern with a single `outbox` table rather than CDC on business tables. CDC on business tables leaks your schema.
- **Testing.** Use Testcontainers for the broker and the database. Kill the forwarder between send and tracker update, then assert the consumer's state is unchanged by the redelivery. Property-test that handlers are idempotent.

### Related Patterns

- [Event Store](#event-store): the reliable source that forwarding reads from.
- [Open Host Service](10-context-mapping.md#open-host-service): a notification feed is an open host service for events.
- Transactional Outbox (see the `microservices-patterns` skill): the modern name for store-and-forward.
- Idempotent Consumer (see the `microservices-patterns` skill) and Idempotent Receiver (see the `enterprise-integration-patterns` skill): de-duplication on the receiving side.
- [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): receivers translate incoming events into their own model.

## Event Store

> **Intent:** Append every domain event, with a monotonically increasing sequence id, to a durable log that serves as the reliable source for forwarding, notification feeds and audit.
> **Sources:** Vernon ch. 8, ch. 13; Vernon Appendix A

### Problem

If events exist only in memory long enough to be dispatched, nothing can be replayed. You can't rebuild a feed, onboard a new consumer, recover from a broker outage or answer an auditor's question about who changed what and when. Teams then build a separate audit table, a separate outbox and a separate integration log, all slightly inconsistent with each other.

### Forces

- The log must be written atomically with the model change, which argues for the same database.
- Events are immutable, but their schemas evolve.
- Consumers need a stable position to resume from, so a sequence matters more than a timestamp.
- The log grows without bound, and some of it contains personal data.
- A table that is easy to query invites misuse as a reporting database.

### Solution

Vernon's event store, in its ch. 8 form, is deliberately simple. A `StoredEvent` holds an `eventId` (a database sequence), the event's type name, `occurredOn`, and the serialized body (JSON). The `EventStore` interface appends events and reads ranges of them:

```java
public interface EventStore {
    StoredEvent append(DomainEvent event);
    List<StoredEvent> allStoredEventsSince(long storedEventId);
    List<StoredEvent> allStoredEventsBetween(long lowId, long highId);
    long countStoredEvents();
}
```

```sql
CREATE TABLE stored_event (
    event_id     BIGSERIAL PRIMARY KEY,
    type_name    VARCHAR(200) NOT NULL,
    occurred_on  TIMESTAMPTZ  NOT NULL,
    event_body   JSONB        NOT NULL
);
```

That one table serves three purposes:

1. **Forwarding source.** The forwarder reads `allStoredEventsSince(lastPublishedId)`. Because the store commits with the aggregate, an event exists in the store if and only if the business change committed.
2. **Notification logs.** A log is a fixed range of event ids, such as events 41 to 60. The current log is the trailing partial range. Archived logs never change.
3. **Audit.** Vernon highlights this for Identity and Access, where security-relevant events such as role assignments and password changes need a durable, ordered trail.

Note what this store is *not*. In ch. 8 it records what happened, but the aggregates are still persisted as state, through an ORM or document store. The events are a by-product. In [Event Sourcing](#event-sourcing) the relationship flips and the stream becomes the source of truth.

**The sequence-gap trap.** With concurrent writers, auto-increment ids are assigned at insert but become visible at commit. Event 101 can commit before event 100. A reader that has processed 101 and asks for "events since 101" skips 100 forever. To mitigate this, use a single writer, or read only up to a high-water mark that lags uncommitted transactions (Marten does this), or rely on a store whose global position is assigned at commit (KurrentDB's `$all` position).

### Evans vs. Vernon

Evans has no event store. Persistence in the blue book is all [Repositories](06-factories-and-repositories.md#repositories) of current state. Vernon introduces the store as infrastructure for publishing in ch. 8, uses it as the backbone of integration in ch. 13, and generalizes it into the system of record in Appendix A. Modern practice has split into two camps. One is dedicated event databases (KurrentDB, Axon Server, Marten on Postgres) with per-stream optimistic concurrency. The other uses Kafka as a log. Kafka is good for distribution but a poor event store for aggregates, because it cannot reject an append on an expected-version conflict.

### Proper Use Cases

- **Security audit in Identity and Access.** "Show every role assignment for tenant X in Q3" is a range scan over `UserAssignedToRole` events.
- **Backing the REST notification feeds** that other SaaSOvation contexts consume.
- **Recovering from a broker outage.** The forwarder resumes from its tracker, and nothing is lost.
- **Bootstrapping a new read model or context** by replaying history.
- **Production forensics.** Reconstruct the exact sequence that left a `Cargo` marked misdirected.
- **Analytics export.** Stream the store to a warehouse without touching transactional tables.

### When Not to Use / Pitfalls

- **Two sources of truth.** If you store events *and* state, and some code paths update state without emitting events, the log becomes misleading. Enforce event emission in the domain, never in triggers.
- **Using the store as an OLTP query surface.** Build projections instead.
- **Keeping personal data forever.** Under GDPR or similar law, you need crypto-shredding (per-subject encryption keys you can delete) or must keep PII out of event bodies.
- **Platform-specific serialization.** Java serialization or binary formats you can't read in five years. Use JSON, Avro or Protobuf with explicit versions.
- **Ignoring the sequence-gap problem** in a hand-rolled store.

### Implementation Notes

- A Postgres table with `bigserial` and `jsonb` is enough for Vernon's ch. 8 store. Index `type_name` and `occurred_on` for audit queries.
- Write through the same `EntityManager` or `DbContext` transaction as the aggregate. In EF Core, adding the `StoredEvent` rows in the same `SaveChanges` call gives atomicity for free.
- Archive old ranges to object storage once every consumer has passed them. Keep archived notification logs addressable.
- **Testing.** Integration-test that a rolled-back application service leaves no stored event, and that concurrent writers never cause a reader to skip an id.

### Related Patterns

- [Domain Event Publishing](#domain-event-publishing): the store is the reliable source for forwarding.
- [Event Sourcing](#event-sourcing): the store promoted to system of record.
- [Repositories](06-factories-and-repositories.md#repositories): an event store is a repository of facts rather than of current state.
- Derived Data Integration (DDIA) (see the `designing-data-intensive-applications` skill): the log as the integration spine.

## Event Sourcing

> **Intent:** Persist an aggregate as the ordered stream of events it has produced, and derive its current state by replaying that stream.
> **Sources:** Vernon ch. 4, Appendix A (A+ES)

### Problem

State-based persistence overwrites history. When the business asks "what was committed to this sprint on day three?" or "why was this cargo rerouted?", the answer has been destroyed. Teams bolt on history tables, trigger-based audits and "effective-dated" columns, which are expensive, inconsistent and never quite complete. ORM mapping of rich aggregates fights the object model. Whole-row optimistic locking reports conflicts even when two edits touched unrelated parts of an aggregate.

### Forces

- Full, trustworthy history and temporal queries, against a steeper learning curve.
- Writes are cheap appends, but reads need [CQRS](02-architecture.md#cqrs) projections.
- Events are immutable forever, while the model keeps evolving.
- Read models lag behind writes, and users may notice.
- Regulators may demand both complete history and the right to erasure.

### Solution

**Streams per aggregate.** Each aggregate instance owns one stream, such as `backlogItem-7a1f…`. Loading means reading the stream. Saving means appending the new events with the expected version.

**Apply, when, mutate.** A command method validates against current state and decides which events happen. It never assigns fields directly. Each event goes through `apply`, which calls a `when(event)` handler to mutate state and records the event as uncommitted. Rehydration feeds historical events through the same `when` handlers without recording them. In Vernon's appendix, the aggregate's state lives in a separate state object whose `Mutate` method dispatches to an overloaded `When` per event type. The aggregate is constructed from the event history.

```typescript
type BacklogItemEvent =
  | { type: "BacklogItemPlanned"; id: string; productId: string; summary: string }
  | { type: "BacklogItemScheduled"; id: string; releaseId: string }
  | { type: "BacklogItemCommitted"; id: string; sprintId: string };

class BacklogItem {
  private id!: string;
  private status: "PLANNED" | "SCHEDULED" | "COMMITTED" = "PLANNED";
  private sprintId?: string;
  readonly changes: BacklogItemEvent[] = [];

  constructor(history: readonly BacklogItemEvent[], readonly version = history.length) {
    history.forEach((e) => this.when(e));          // rehydration
  }

  commitTo(sprintId: string): void {               // command: decide
    if (this.status === "PLANNED") throw new Error("Must be scheduled for release first");
    if (this.sprintId === sprintId) return;        // idempotent
    this.apply({ type: "BacklogItemCommitted", id: this.id, sprintId });
  }

  private apply(e: BacklogItemEvent) { this.when(e); this.changes.push(e); }

  private when(e: BacklogItemEvent): void {        // mutate: never fails, no side effects
    switch (e.type) {
      case "BacklogItemPlanned": this.id = e.id; this.status = "PLANNED"; break;
      case "BacklogItemScheduled": this.status = "SCHEDULED"; break;
      case "BacklogItemCommitted": this.status = "COMMITTED"; this.sprintId = e.sprintId; break;
    }
  }
}
```

**Command handlers and lambdas.** Vernon's appendix shows an application service whose methods are a one-line call to a generic `update(id, lambda)`. The helper loads the stream, rebuilds the aggregate, runs the lambda against it, and appends the changes with the expected version:

```typescript
async function update(id: string, action: (item: BacklogItem) => void): Promise<void> {
  const { events, version } = await store.loadStream(`backlogItem-${id}`);
  const item = new BacklogItem(events, version);
  action(item);
  await store.appendToStream(`backlogItem-${id}`, version, item.changes); // throws on conflict
}

// application service
const commitBacklogItemToSprint = (c: CommitToSprint) =>
  update(c.backlogItemId, (item) => item.commitTo(c.sprintId));
```

**Concurrency.** The append fails if the stream's version is no longer the one that was loaded. The handler can then reload and retry. The appendix also describes a finer option: compare the events you were about to append with the events that were committed concurrently, and append anyway if the two sets don't conflict. For example, two different tasks being re-estimated on the same item don't conflict. This is far fewer false conflicts than whole-row locking.

**Snapshots.** If a stream is long enough that replay becomes measurably slow, periodically store a serialized state plus the version it reflects. To load, read the latest snapshot and then the events after it. Snapshots are a cache. They can be discarded and rebuilt.

**Read model projections.** Subscribers fold events into query-shaped tables or documents, such as a `SprintBacklogView` or a burndown series per day. Projections are disposable: fix a bug and rebuild from history.

**Versioning and upcasting.** Events are never edited. Evolve them by, in order of preference:
1. **Additive change** with tolerant readers (a new optional field).
2. **A new event type or version**, such as `BacklogItemCommitted` v2, while still handling v1.
3. **Upcasting.** Transform old event shapes into the current shape as they are read, so domain code only knows the latest version.
4. **Copy-and-transform migration** of the stream, as a last resort.

**Testing with given/when/then.** An event-sourced aggregate is a pure function from (history, command) to new events, so tests read like specifications:

```typescript
it("commits a scheduled item to a sprint", () => {
  given(planned("bi-1"), scheduled("bi-1", "rel-1"))
    .when((item) => item.commitTo("sprint-9"))
    .then({ type: "BacklogItemCommitted", id: "bi-1", sprintId: "sprint-9" });
});

it("rejects commit before scheduling", () => {
  given(planned("bi-1"))
    .when((item) => item.commitTo("sprint-9"))
    .thenThrows(/scheduled for release/);
});
```

**Tools.**
- **EventStoreDB, now KurrentDB.** A purpose-built database with streams, expected-version appends, persistent and catch-up subscriptions, and server-side projections.
- **Marten.** .NET event sourcing and document storage on PostgreSQL, with inline and async projections and upcasting support.
- **Axon Framework with Axon Server.** For the JVM. Aggregates use `@CommandHandler` and `@EventSourcingHandler` (Axon's version of `when`). Its `AggregateTestFixture` supports given/when/expectEvents tests directly.

### Evans vs. Vernon

Evans doesn't discuss event sourcing. His cargo model, where delivery history is derived from `HandlingEvent`s, is suggestive but persists ordinary entities. Vernon surveys event sourcing in his architecture chapter and gives it a full appendix (A+ES). The appendix draws on the .NET community's practice, notably Rinat Abdullin's, and is written in C#. It is the source of the state/mutate split, the lambda-based application service and the conflict-checking concurrency model. Since 2013, tooling has matured a great deal, and community opinion has become more cautious. Greg Young and others stress that event sourcing is a choice made *per aggregate or per context* where history has business value, not a top-level architecture for the whole system.

### Proper Use Cases

- **Agile metrics.** A ProjectOvation burndown or cumulative-flow chart is a projection of `BacklogItemCommitted`, `TaskHoursRemainingEstimated` and similar events. With state-based storage the data needed for these charts is simply gone.
- **Ledgers and billing**, where the balance *is* the sum of postings and corrections are new compensating events.
- **Cargo tracking.** A cargo's handling history is the record, and delivery status, ETA and misdirection are projections.
- **Regulated domains** such as insurance claims or clinical trials that must answer "what did we know at time T?"
- **Collaborative workflows with frequent concurrent edits**, where semantic conflict detection beats row locking.
- **Security-sensitive Identity and Access history**, where tampering must be evident and replay must be exact.

### When Not to Use / Pitfalls

- **Event sourcing everywhere.** Applying it to CRUD-shaped reference data (tenant settings, product catalogs) costs a lot and buys nothing.
- **Field-level events** (`SummaryChanged`, `StatusChanged`) instead of business events.
- **Side effects or validation in `when`.** Replay would resend emails or reject history. `when` must be total and pure.
- **Querying streams for lists or search.** Use projections.
- **Unbounded streams on long-lived aggregates.** Model periodic "closing the books" (e.g. a sprint closes) and start fresh streams.
- **Publishing internal ES events as integration events.** Translate to a stable published language.
- **Underestimating the eventual consistency of read models** in user interfaces. Design UX to tolerate it, for example by returning the new version and waiting on the projection.

### Implementation Notes

- Name streams `<aggregateType>-<id>`, and partition outbound topics by aggregate id to preserve per-stream order.
- Store projection checkpoints in the same transaction as the read model update, so projections are idempotent on restart.
- Add snapshots only after measuring. Most aggregates designed with [Design Small Aggregates](05-aggregates.md#design-small-aggregates) in mind have short streams.
- Keep PII in separate, deletable stores, or use per-subject encryption keys (crypto-shredding).
- **Kotlin and Java.** Sealed interfaces for event types give exhaustive `when` handling, which is quite literally Kotlin's `when`.
- **Testing.** Test aggregates with given/when/then. Test projections by feeding event sequences and asserting on the read model. Test upcasters with stored samples of every historical event version.

### Related Patterns

- [Event Store](#event-store): the persistence that event sourcing promotes to system of record.
- [CQRS](02-architecture.md#cqrs): the read side that makes event-sourced systems queryable.
- [Aggregates](05-aggregates.md#aggregates): the consistency boundary that each stream represents.
- Event Sourcing (Microservices Patterns) (see the `microservices-patterns` skill): the same pattern in a service context.
- Event Sourcing (DDIA) (see the `designing-data-intensive-applications` skill): the log-centric data-systems view.
- Forward and Backward Compatibility (DDIA) (see the `designing-data-intensive-applications` skill): the theory behind event versioning.

## Events as the Backbone of Strategic Design

Domain events started as a tactical device for consistency between aggregates. Their bigger payoff is strategic: they are the most natural connective tissue between [Bounded Contexts](09-bounded-contexts-and-subdomains.md#bounded-context).

**Events connect contexts without sharing models.** In SaaSOvation, Identity and Access never calls Collaboration. It publishes `UserAssignedToRole` through an [Open Host Service](10-context-mapping.md#open-host-service), either a broker exchange or a notification feed, in a [Published Language](10-context-mapping.md#published-language). Collaboration consumes it through an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer) and translates it into its own `Moderator` concept. The [Context Map](10-context-mapping.md#context-map) can be read directly off the event flows: who publishes, who conforms, who translates. Multi-step flows that cross contexts, such as creating a product's discussion in CollabOvation and attaching it back to the product in ProjectOvation, become explicit [Long-Running Processes](02-architecture.md#long-running-processes) driven by events. They no longer need distributed transactions.

**Event Storming puts events first.** Alberto Brandolini's workshop format, which Vernon's *DDD Distilled* brought into mainstream DDD practice, starts by having domain experts and developers place past-tense events (orange stickies) along a timeline. Commands, actors, policies ("whenever X, then Y"), aggregates and read models are added around them. Pivotal events, and places where the language changes, reveal context boundaries. Policies become event subscribers, and clusters of events around a consistency rule become aggregates. The events named in the workshop should appear unchanged in code, which makes Event Storming a direct way to build [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language) and [Knowledge Crunching](01-knowledge-and-language.md#knowledge-crunching) into the event model.

**Choose the payload style deliberately.** Martin Fowler distinguishes two very different uses of events between contexts:

| | Event notification | Event-carried state transfer |
|---|---|---|
| Payload | Thin: "BacklogItem bi-1 committed to sprint-9" | Rich: the state the consumer needs (summary, story points, sprint dates) |
| Consumer behavior | Calls back to the producer for details if needed | Keeps its own local replica and never calls back |
| Coupling | Runtime coupling (the producer must be up for callbacks) | Schema coupling (the consumer depends on the payload's shape) |
| Freshness | Always reads current data | Replica may be stale, but is available offline |
| Good fit | Many diverse consumers, volatile producer model | Autonomy and availability matter, and the data needed is stable |

Vernon's advice to include what subscribers need, so they don't have to query back, leans toward event-carried state transfer. His warnings about coupling are the counterweight. A practical rule: keep internal domain events as rich as the model needs, and publish integration events across context boundaries that are versioned, deliberately shaped, and only as rich as the consumer relationship justifies. Event sourcing, notification and state transfer are distinct uses of events. Conflating them is how teams end up exposing their persistence format as a public API.

---
[← Back to Overview](00-overview.md)
