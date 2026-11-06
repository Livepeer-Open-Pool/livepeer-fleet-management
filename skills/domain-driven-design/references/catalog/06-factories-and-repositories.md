# Factories and Repositories

An aggregate has a life cycle: it is created, stored, retrieved, changed many times, and eventually archived or deleted. Evans's chapter on the life cycle of a domain object pairs two patterns that manage the ends of that cycle without cluttering the model. Factories take on the work of building a complex aggregate whole and valid, while repositories give the illusion of an in-memory collection of aggregates so that persistence stays out of the domain. Vernon devotes a chapter to each and adds most of the practical detail: factory methods on aggregate roots, factories that translate across bounded contexts, and two distinct styles of repository. The file closes with a comparison of the storage strategies an aggregate repository can sit on.

**Patterns in this file:**

- [Factories](#factories)
- [Repositories](#repositories)

## Factories

> **Intent:** Move the creation of complex aggregates and other domain objects into a dedicated element that produces a whole object with all invariants satisfied, in the language of the domain.
> **Sources:** Evans ch. 6; Vernon ch. 11; DDD Reference

### Problem

When creation is left to callers, constructing an aggregate means knowing its internals. Application services do `new BacklogItem(...)`, set eight fields, then add a status, forget the tenant, and save. Symptoms:

- **Invalid objects exist briefly or permanently.** A `Cargo` is constructed without a route specification "for now" and saved that way when an exception interrupts the setup.
- **Creation rules are duplicated.** Three services each assemble a `Discussion` slightly differently; one forgets to copy the forum's tenant.
- **Clients depend on concrete classes and internals.** A refactoring inside an aggregate breaks every caller that builds one.
- **Construction is not in the language.** Domain experts say "plan a backlog item for this product" or "start a discussion in this forum", but the code says `new` with a dozen arguments.

### Forces

- Constructors are simple, and simple creation needs nothing more.
- Complex creation involves several objects, invariants that span them, and information from other aggregates.
- The creator often needs context (tenant, owner, parent identity) that the client should not have to supply manually.
- Reconstituting a stored object is a different job from creating a new one: no new identity, no "creation" events, different validation.

### Solution

A **factory** encapsulates the knowledge needed to create a complex object or aggregate. Evans requires two things of it: each creation operation is **atomic**, producing a complete object with invariants satisfied (or failing with an exception, never returning something half-built), and it is expressed in terms of what the client wants, not of the concrete classes it builds. It comes in several forms.

**1. Factory methods on an aggregate root.** The most common and most expressive form, which Vernon emphasizes. An existing aggregate creates a *different* aggregate, supplying the context it owns. `Product.planBacklogItem(...)` creates a `BacklogItem` that already carries the product's tenant and product identity; the client can't get those wrong because it never passes them.

```java
public class Product extends ConcurrencySafeEntity {
    public BacklogItem planBacklogItem(BacklogItemId newId, String summary, String category,
                                       BacklogItemType type, StoryPoints points) {
        BacklogItem item = new BacklogItem(
            this.tenantId(), this.productId(), newId,
            summary, category, type, BacklogItemStatus.PLANNED, points);
        DomainEventPublisher.instance().publish(
            new ProductBacklogItemPlanned(tenantId(), productId(), newId, summary, type, points));
        return item;
    }
}

// Application service: the factory method creates; the repository stores.
@Transactional
public String planProductBacklogItem(PlanBacklogItemCommand cmd) {
    Product product = productRepository.productOfId(tenant(cmd), productId(cmd));
    BacklogItem item = product.planBacklogItem(
        backlogItemRepository.nextIdentity(), cmd.summary(), cmd.category(),
        BacklogItemType.valueOf(cmd.type()), StoryPoints.valueOf(cmd.points()));
    backlogItemRepository.add(item);
    return item.backlogItemId().id();
}
```

Note that `Product` is not modified; it is only read for context, so the one-aggregate-per-transaction rule still holds. Other SaaSOvation examples follow the same shape: `Forum.startDiscussion(...)` creates a `Discussion`, `Discussion.post(...)` creates a `Post`, `Calendar.scheduleCalendarEntry(...)` creates a `CalendarEntry`, and `Tenant.registerUser(...)` creates a `User` only if the tenant is active and the registration invitation is still available. In each case the parent enforces a precondition (open discussion, active tenant) that a bare constructor couldn't.

**2. Standalone factories.** When no existing aggregate is a natural creator, or creation involves choosing among implementations, use a separate factory object or a static factory on the class. Evans's guidance: put a factory on the aggregate root when creating internal parts (`cargo.newLeg(...)`), use a factory method on a related object when it has the needed information, and use a standalone factory when creation needs to hide a whole family of classes or the choice of strategy. In cargo, constructing a `Cargo` with its `TrackingId`, origin, destination and arrival deadline as a `RouteSpecification` is often done by a booking service or a dedicated factory, since there is no natural parent aggregate.

**3. Factories in domain services that translate across contexts.** Vernon's CollabOvation needs `Author`, `Moderator`, `Participant` and `Owner` value objects, but the people behind them live in the Identity and Access context as `User`s with `Role`s. A domain service interface in Collaboration, such as `CollaboratorService.authorFrom(tenant, identity)`, acts as a factory: its infrastructure implementation calls the Identity and Access open host service, receives a published-language representation, and translates it through an adapter into a local `Author`. The domain sees only a factory that returns value objects in its own language, while the translation is an [anticorruption layer](10-context-mapping.md#anticorruption-layer).

```kotlin
interface CollaboratorService {                       // domain layer
    fun authorFrom(tenant: Tenant, identity: String): Author
    fun moderatorFrom(tenant: Tenant, identity: String): Moderator
}

class UserRoleToCollaboratorService(                  // infrastructure
    private val adapter: UserInRoleAdapter
) : CollaboratorService {
    override fun authorFrom(tenant: Tenant, identity: String): Author =
        adapter.toCollaborator(tenant, identity, roleName = "Author", ::Author)
    override fun moderatorFrom(tenant: Tenant, identity: String): Moderator =
        adapter.toCollaborator(tenant, identity, roleName = "Moderator", ::Moderator)
}
```

**Creation vs. reconstitution.** Evans distinguishes two jobs. *Creation* produces a new object: it assigns a new identity, applies defaults, enforces creation-time rules, and may publish a "created" event. *Reconstitution* rebuilds an existing object from storage: it must **not** assign a new identity, must not publish events, and handles invariant violations differently, because stored data that violates a current rule is a migration or data-repair problem, not a user error. In practice, the ORM or a mapper in the repository performs reconstitution (often via a protected no-argument constructor or reflection), and event-sourced aggregates reconstitute by replaying events through apply methods that never re-check business rules.

```text
Creation:        client --> Product.planBacklogItem() --> new BacklogItem(new id) --> event published
Reconstitution:  repository --> mapper/ORM or event replay --> BacklogItem(existing id) --> no events
```

### Evans vs. Vernon

Evans introduces the pattern in general object-design terms, covering abstract factories, factory methods and builders, where to place them, atomicity, and reconstitution. Vernon narrows the focus to what matters most in practice: factory methods on aggregate roots that express domain actions and preserve context (`planBacklogItem`, `startDiscussion`), and domain services that act as factories across bounded contexts. He treats elaborate abstract factory hierarchies as rarely needed. Modern practice agrees: a well-named static or instance factory method, plus a constructor that enforces invariants, covers most cases, and records/data classes have made simple value construction trivial.

### Proper Use Cases

- **Parent-scoped creation**: `forum.startDiscussion(author, subject)` copies tenant and forum identity and refuses if the forum is closed.
- **Creation with preconditions**: `tenant.registerUser(invitationId, username, password, person)` succeeds only if the tenant is active and the invitation is valid at this moment.
- **Booking a cargo**: a factory or booking service creates `Cargo` with a fresh `TrackingId` and a validated `RouteSpecification`, never a cargo with no destination.
- **Cross-context translation**: building `Author` or `Moderator` values from Identity and Access data, as above.
- **Polymorphic creation**: an insurance quote factory chooses `AutoPolicy` or `HomePolicy` by product line and initializes coverages from the rating tables.
- **Copying/cloning with new identity**: "duplicate this sprint" or "copy this order" as an explicit domain operation that resets status and assigns a new ID.

### When Not to Use / Pitfalls

- **Factories for trivial objects.** A `Money` or `EmailAddress` needs a constructor or static `of(...)`, not a `MoneyFactory`.
- **Factory methods that also modify the parent.** If `forum.startDiscussion` also increments a discussion count on `Forum`, the use case now modifies two aggregates. Keep the parent read-only, and update counts by event if needed.
- **Factories that persist.** A factory creates; the application service decides whether to save it to a repository. Mixing the two hides transactions.
- **Bypassing the factory.** Leaving a public all-arguments constructor next to the factory lets callers skip its rules. Restrict the constructor's visibility.
- **Reconstitution through the creation path.** Running creation validation and event publication when loading from storage causes duplicate events and spurious failures on legacy data.

### Implementation Notes

- Keep constructors that callers use `protected` or package-private; ORMs (JPA, Hibernate, EF Core) can use a protected no-argument constructor for reconstitution.
- Kotlin `companion object` factories and Java static factories (`Cargo.book(...)`) read well; TypeScript can use a private constructor plus `static create(...)`, or a function returning `Result<Cargo, BookingError>` for railway-style error handling.
- In event-sourced systems (Axon, Marten, Kurrent), the "factory" is the command handler or static method that emits the creation event; the aggregate's apply method builds state from it, and reconstitution reuses the same apply methods.
- Test factories by asserting that the created aggregate satisfies its invariants and carries the right context (tenant, parent ID), and that invalid inputs fail without producing an object.

### Related Patterns

- [Aggregates](05-aggregates.md#aggregates): factories produce whole aggregates with invariants intact.
- [Design Small Aggregates](05-aggregates.md#design-small-aggregates): factory methods let a parent create a separate aggregate instead of growing.
- [Repositories](#repositories): factories handle the beginning of the life cycle, repositories the middle.
- [Domain Services](04-services-and-modules.md#domain-services): host factories that need external information or translation.
- [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): what a cross-context factory implementation actually is.
- [Identity Generation](03-entities-and-value-objects.md#identity-generation): where the new identity comes from.

## Repositories

> **Intent:** Provide access to aggregate roots through a collection-like interface defined in the domain, hiding the mechanics of storage and retrieval.
> **Sources:** Evans ch. 6; Vernon ch. 12; DDD Reference

### Problem

Without repositories, persistence leaks everywhere. Domain objects call the database; application services build SQL; any internal entity can be loaded directly with a query, which bypasses its aggregate root. Symptoms: query logic duplicated across services, internal `LineItem`s modified without their `PurchaseOrder`, domain tests that need a database, and a model whose shape is dictated by table design. The opposite failure is just as common: a "repository" that is a thin DAO per table with `findByX` methods for every column, which exposes storage just as badly.

### Forces

- Clients need a way to get aggregates by identity and by meaningful criteria.
- The domain should not depend on a database, ORM, or driver.
- Only aggregate roots should be directly retrievable, to protect boundaries.
- Different stores (relational, document, event store, key-value) behave differently on save.
- Read-heavy screens need data shaped differently from aggregates.

### Solution

A **repository** represents all objects of one aggregate type as a conceptual set, like a collection with richer querying. Clients add and retrieve aggregate roots through it; how they are stored is invisible. Evans's essentials: provide repositories only for aggregate roots that actually need direct access, keep the interface in the domain, and leave transaction control to the client.

**One repository per aggregate.** Each aggregate type gets its own repository: `CargoRepository`, `HandlingEventRepository`, `BacklogItemRepository`, `SprintRepository`. Internal entities (`Leg`, `Task`, `LineItem`) never get one; you reach them through their root.

**Interfaces in the domain, implementations in infrastructure.** The interface lives in the domain module next to the aggregate (Vernon places it in the same module as the aggregate it stores); implementations live in the infrastructure layer and depend inward, which is [Hexagonal Architecture](02-architecture.md#hexagonal-architecture)'s port and adapter.

**Two styles of repository.** Vernon's main contribution is distinguishing them:

| | Collection-oriented | Persistence-oriented |
|---|---|---|
| Interface | `add(item)`, `addAll(items)`, `remove(item)`, `backlogItemOfId(...)` | `save(item)`, `saveAll(items)`, `remove(item)`, `productOfId(...)` |
| Mental model | A `Set` in memory: add once, then just change the object | A key-value map: `put` the whole object again after each change |
| Change tracking | Implicit; the persistence mechanism notices changes (Hibernate/JPA dirty checking, unit of work) | None; you must save explicitly after every modification |
| Typical stores | Hibernate/JPA, EF Core, TopLink-style ORMs | Oracle Coherence, GemFire, MongoDB, Redis, DynamoDB, other document and key-value stores |
| Risk | Forgetting that changes outside a transaction are still tracked; implicit lazy loading | Forgetting to call `save`, silently losing a change |

```java
// Collection-oriented (Hibernate / JPA)
public interface BacklogItemRepository {
    BacklogItemId nextIdentity();
    void add(BacklogItem backlogItem);
    void remove(BacklogItem backlogItem);
    BacklogItem backlogItemOfId(TenantId tenantId, BacklogItemId id);
    Collection<BacklogItem> allBacklogItemsCommittedTo(TenantId tenantId, SprintId sprintId);
}

// Persistence-oriented (Coherence, MongoDB, any document store)
public interface ProductRepository {
    ProductId nextIdentity();
    void save(Product product);            // put the whole aggregate, every time
    void remove(Product product);
    Product productOfId(TenantId tenantId, ProductId productId);
    Collection<Product> allProductsOfTenant(TenantId tenantId);
}
```

With a collection-oriented repository, the application service loads the backlog item, calls `item.commitTo(sprint)`, and commits the transaction; Hibernate's dirty checking writes the change. With a persistence-oriented repository, the same service must call `productRepository.save(product)` after modifying it. Choose the style that matches the store's natural semantics rather than faking one on the other. Wrapping a document store in a collection-oriented interface requires building your own unit of work, and is rarely worth it.

**Identity.** Vernon puts `nextIdentity()` on the repository so new IDs come from the same place that stores them (UUIDs, database sequences, or a hi-lo allocator), which lets a factory method receive the ID before the aggregate exists.

**Transactions in the application layer.** Repositories do not begin or commit transactions. The [application service](04-services-and-modules.md#application-services) defines the unit of work, usually declaratively (`@Transactional`, an EF Core `DbContext` scope, a unit-of-work middleware), because only it knows the boundary of the use case. Committing inside the repository would make it impossible to compose operations correctly and would hide the one-aggregate-per-transaction rule.

**Type hierarchies.** If aggregates form a type hierarchy (say, several kinds of `Calendar` or `Policy`), you can share one repository for the base type, but clients then often need to know subtypes, which leaks the hierarchy. Vernon's advice is to prefer one repository per concrete aggregate type, or design the hierarchy so clients can genuinely work with the base type (for example by distinguishing behavior with a type code value inside one aggregate class rather than subclasses).

**Querying.**

- **Intention-revealing finders** such as `allBacklogItemsCommittedTo(tenant, sprint)` beat generic `findBy(criteria)`, because they name a domain concept.
- **Specification-based querying.** Evans pairs repositories with the [Specification](08-supple-design.md#specification) pattern: `cargoRepository.satisfying(new OverdueCargoSpecification(today))`. The specification expresses the rule in the domain, and the repository translates it into SQL or a query DSL (Spring Data JPA `Specification`, the Ardalis.Specification library for EF Core). This keeps selection rules testable and reusable without an explosion of finder methods.
- **Use-case-optimal queries.** When a screen needs a slice of several aggregates, Vernon allows a repository finder that returns a purpose-built value object directly, rather than loading full aggregates and assembling the view. If many of these accumulate, that's a sign to move to [CQRS](02-architecture.md#cqrs) with dedicated read models.
- **Counts and existence**: `size()` or `exists(id)` are fine; loading a collection to count it is not.

**Event-sourced repositories.** With [event sourcing](07-domain-events.md#event-sourcing), the repository loads an aggregate by reading its event stream and replaying it (optionally starting from a snapshot), and saves by appending the new events with the expected version. It is persistence-oriented by nature, and the expected-version check provides optimistic concurrency.

```typescript
class EventSourcedCargoRepository implements CargoRepository {
  constructor(private readonly store: EventStore) {}

  async cargoOfId(id: TrackingId): Promise<Cargo | null> {
    const { events, version } = await this.store.readStream(`cargo-${id.value}`);
    return events.length === 0 ? null : Cargo.reconstitute(events, version);
  }

  async save(cargo: Cargo): Promise<void> {
    await this.store.appendToStream(
      `cargo-${cargo.trackingId.value}`,
      cargo.pendingEvents(),
      { expectedRevision: cargo.loadedVersion },   // conflict => concurrency error
    );
    cargo.markEventsCommitted();
  }
}
```

### Evans vs. Vernon

Evans defines the repository as a collection-like illusion, restricts it to aggregate roots, recommends specification-based queries, and warns against hiding performance consequences from developers. Vernon keeps all of that and adds what implementers need: the collection-oriented/persistence-oriented split, worked implementations for Hibernate, Coherence and MongoDB, `nextIdentity()`, guidance on type hierarchies and transaction placement, use-case-optimal queries, and a clear contrast with DAOs (a DAO wraps tables, a repository wraps aggregates). Since then, CQRS has taken much of the query load off repositories, and event-sourced repositories have become a common third style.

### Proper Use Cases

- **Loading a cargo for rerouting**: `cargoRepository.find(trackingId)`, assign a new itinerary, commit.
- **Recording a handling event**: `handlingEventRepository.store(event)` as a new aggregate, with the cargo's history derived by `lookupHandlingHistoryOfCargo(trackingId)`.
- **Collection-oriented ProjectOvation on JPA**: load `BacklogItem`, call a command method, and let dirty checking persist it at commit.
- **Persistence-oriented product catalog on MongoDB**: one document per `Product`, `save` on each change, version field for conditional updates.
- **Specification-driven selection**: a nightly job pulls `cargoRepository.satisfying(misdirectedCargoSpec)` and triggers rerouting.
- **Testing with in-memory repositories**: application-service tests use a `HashMap`-backed implementation of the same interface, with no database.

### When Not to Use / Pitfalls

- **Generic repositories.** A `Repository<T, ID>` with `findAll`, `update` and arbitrary `findBy` exposes every entity as a root and turns the domain into table access. Framework base interfaces (Spring Data's `CrudRepository`, EF's `DbSet`) are fine as an *implementation detail* behind a domain-specific interface, but don't expose them to the domain.
- **Repositories for internal entities.** A `TaskRepository` lets code modify tasks without `BacklogItem`, breaking its invariant.
- **Repositories as query engines.** Dozens of screen-specific finders returning aggregates signal a missing read model.
- **Transaction control inside the repository.** It defeats composition and hides the unit-of-work boundary.
- **Injecting repositories into aggregates.** Resolve references in the application service instead (see [Reference Other Aggregates by Identity](05-aggregates.md#reference-other-aggregates-by-identity)).
- **DDD on pure CRUD.** If an entity has no behavior, a plain data-access layer is honest and simpler.

### Implementation Notes

- Spring Data JPA: define a domain interface (`CargoRepository`) and implement it in infrastructure with a `JpaCargoRepository` that delegates to a Spring Data interface kept package-private. Use `@Version` on the root.
- EF Core: one `DbContext` per bounded context, owned types for value objects, a repository per aggregate that exposes only roots, and `SaveChanges` called by the application layer's unit of work.
- Event stores: Kurrent/EventStoreDB, Marten (on PostgreSQL), and Axon provide repository abstractions with expected-version appends and snapshot support.
- Contract-test every implementation: one shared test suite run against the in-memory repository and the real one (Testcontainers) ensures they behave the same, including concurrency conflicts.
- ArchUnit can verify that repository interfaces live in domain packages, implementations in infrastructure, and that no repository exists for a non-root type.

### Related Patterns

- [Aggregates](05-aggregates.md#aggregates): repositories exist only for aggregate roots.
- [Factories](#factories): create aggregates; repositories store and reconstitute them.
- [Specification](08-supple-design.md#specification): domain-expressed query criteria.
- [CQRS](02-architecture.md#cqrs): moves read-heavy queries off repositories.
- [Event Store](07-domain-events.md#event-store): the storage behind event-sourced repositories.
- [Application Services](04-services-and-modules.md#application-services): own transactions and call repositories.

## Persistence Strategies for Aggregates

An aggregate is a consistency boundary, so the ideal store writes one aggregate atomically, versions it as a whole, and loads it in one round trip. Each strategy below approaches that ideal from a different direction.

**Object-relational mapping (JPA/Hibernate, EF Core).** The aggregate maps to a root table plus child tables, and the ORM provides a collection-oriented repository with dirty checking. Strengths: mature tooling, SQL for reporting, foreign keys and constraints, and transactions that also cover an outbox table. Weaknesses: impedance mismatch (value objects become embedded columns or owned types, collections of values need extra tables), lazy-loading surprises, and the child-row-doesn't-bump-root-version trap described under [Aggregates](05-aggregates.md#aggregates). Map value objects as embeddables/owned types, avoid bidirectional associations, and never map object references between aggregates. Best when the team knows SQL well, reporting needs are heavy, and aggregates are moderately shaped.

**Document database (MongoDB, Cosmos DB, Couchbase).** One aggregate becomes one document, which matches the boundary exactly: a single-document write is atomic, and a version field enables conditional updates (`updateOne({_id, version}, ...)`). Repositories are naturally persistence-oriented. Strengths: no mapping layer for nested values, fast whole-aggregate loads, natural partitioning by aggregate ID. Weaknesses: cross-aggregate queries need secondary indexes or read models, schema evolution must be handled in code (versioned documents, upcasting on read), and multi-document transactions, while now available, tempt you to break the one-aggregate rule. Best for aggregates with nested value structure and access by ID.

**Relational with JSON columns (PostgreSQL `jsonb`, SQL Server/MySQL JSON).** A hybrid: each aggregate is one row with a few indexed scalar columns (ID, tenant, version, status) and the full aggregate serialized into a JSON column. You get document-style whole-aggregate atomicity and serialization with relational transactions, constraints on the key columns, and an outbox table in the same transaction. Vernon has written approvingly of this approach for aggregate storage. Weaknesses: serializer configuration must handle private fields and value types, JSON schema evolution is your responsibility, and ad-hoc reporting over JSON is clumsier than over columns (use generated columns or read models). Best when you want document semantics but must stay on a relational platform.

**Event sourcing (Kurrent/EventStoreDB, Marten, Axon Server, or an events table).** The aggregate is stored as its stream of domain events and reconstituted by replay. Repositories append with an expected version. Strengths: full audit history, events for integration come for free, temporal queries, and a perfect fit with the aggregate as unit of publishing. Weaknesses: event schema evolution (upcasters, versioned events), projections required for every query, snapshot management for long streams, and a steeper learning curve. Best for core domains where history and auditability matter (finance, logistics, compliance), and where the team commits to CQRS. See [Event Sourcing](07-domain-events.md#event-sourcing) and DDIA's treatment (see the `designing-data-intensive-applications` skill).

**Key-value stores and data grids (DynamoDB, Redis, Coherence, GemFire/Geode, Hazelcast).** The aggregate is serialized under its ID, which was Vernon's Coherence example of a persistence-oriented repository. Strengths: extreme speed and horizontal scale, with the aggregate ID as partition key. Weaknesses: queries beyond lookup by key need secondary indexes or separate read models; durability and transactions vary widely by product; conditional writes (DynamoDB condition expressions, Redis `WATCH`/Lua) are needed for optimistic concurrency. Best for small, hot aggregates accessed by ID, such as carts, sessions, inventory counters, and rate limits.

**Choosing.**

| Concern | ORM | Document | Relational + JSON | Event sourcing | Key-value |
|---|---|---|---|---|---|
| Matches the aggregate boundary | Partly | Yes | Yes | Yes | Yes |
| Repository style | Collection | Persistence | Persistence | Event stream | Persistence |
| Optimistic concurrency | `@Version` (watch child changes) | Version field + conditional update | Version column | Expected revision | Conditional write |
| Ad-hoc querying | Strong | Moderate | Moderate | Projections only | Weak |
| Schema evolution effort | Migrations | In code | In code | Upcasters | In code |
| Outbox in the same transaction | Yes | With transactions/change streams | Yes | Events are the outbox | Varies |

Whatever the store, the domain should not notice which one you chose: the repository interface stays the same, and the aggregate design (small, identity-referenced, one per transaction) is what makes every one of these strategies workable.

---

[← Back to Overview](00-overview.md)
