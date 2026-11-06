# Entities and Value Objects

Every domain model is built from two kinds of object. Some things matter because of *who* they are: a shipment that must be tracked from booking to claim, or a user whose name and password change but whose account stays the same. Others matter only because of *what* they are: ten US dollars, a postal address, a date range. Evans introduced this split in chapter 5 of the blue book as Entities and Value Objects. Vernon devotes a chapter to each in the red book and turns the distinction into concrete guidance on identity generation, equality, validation and persistence. These patterns form a chain: Entities need a deliberate identity strategy, Value Objects should be your default building block, and Standard Types are a special kind of value for enumerated concepts. The file closes with a decision guide for the question teams argue about most: is this an entity or a value?

**Patterns in this file:**

- [Entities](#entities)
- [Identity Generation](#identity-generation)
- [Value Objects](#value-objects)
- [Standard Types](#standard-types)
- [Entity or Value? A Decision Guide](#entity-or-value-a-decision-guide)

## Entities

> **Intent:** Model objects that are defined by a continuous identity rather than by their attributes, so that they can be tracked through state changes, persistence and distribution.
>
> **Sources:** Evans ch. 5; Vernon ch. 5; DDD Reference

### Problem

When a team doesn't decide which objects carry identity, the codebase usually shows it:

- `equals()` compares every field, so a `Cargo` whose destination was rerouted is suddenly "a different cargo". A `HashSet` holding it loses track of it, and a cache returns stale entries.
- Identity lives only in an auto-increment database column. Before the first save the object has no identity, so it can't be put in a set, referenced by another object or announced in a `CargoBooked` event.
- Every class is annotated `@Entity` because the ORM requires it, and "entity" comes to mean "row in a table". The model ends up as a schema mirror with public setters, which is the classic anemic domain model.
- Natural keys such as an email address are used as identity, and then users want to change their email.

### Forces

- Real things change over their lifetime but must remain *the same thing*. A cargo can be rerouted and a user can rename themselves without becoming different objects.
- Identity has to survive persistence, serialization, messaging, archiving and being handed to other systems.
- Equality semantics drive collections, caching, ORM dirty-checking and deduplication.
- Entities are expensive. They are mutable, need tracking and repositories, and demand care in concurrent updates. Making something an entity that doesn't need to be costs you on every axis.
- Database schemas and ORMs push you to treat every table as an entity, whether or not the domain cares about its identity.

### Solution

An Entity is an object whose definition rests on a thread of continuity and identity. Its attributes can change, sometimes completely, while it stays the same object. The identity must be meaningful in the domain, not just a technical handle.

Evans's cargo system is the standard illustration. Two cargoes can have identical contents, origin and destination and still be different shipments. The customer tracks theirs by a tracking ID, and the company is liable for each one separately. Over its lifetime a `Cargo` is booked, routed, loaded, unloaded, perhaps rerouted to a new destination, and finally claimed. Every attribute except its identity can change.

```
TrackingId ABC123 ──────────────────────────────────────────────────────▶ (same object)
   booked         routed            in transit      rerouted           claimed
   spec: HKG→ATL  itinerary: 3 legs  at USNYC        spec: HKG→DAL      at USDAL
```

Compare the *address* of a `Location`. In a booking system, "123 Harbor Road, Long Beach" carries no identity of its own. Two identical addresses are interchangeable, and nobody tracks an address across time. It is a value. Evans stresses that this depends on context. For a postal service organizing delivery routes, or a utility company billing a physical dwelling, the address (or the place it names) can be an entity. The *Location* itself, identified by its UN/LOCODE, is an entity in the cargo model. That's the point: the domain decides, not the data shape.

Evans also tells you to keep entities lean. Strip each one down to the attributes that define its identity and the behavior that is essential to it, and move clusters of related attributes into Value Objects. That is why `Cargo` holds a `RouteSpecification`, an `Itinerary` and a `Delivery` (all values) instead of thirty loose fields.

```java
public class Cargo {
    private final TrackingId trackingId;           // identity: immutable, meaningful
    private final Location origin;
    private RouteSpecification routeSpecification; // what the customer asked for (value)
    private Itinerary itinerary;                   // how we plan to satisfy it (value)
    private Delivery delivery;                     // derived status snapshot (value)

    public Cargo(TrackingId trackingId, RouteSpecification spec) {
        this.trackingId = Objects.requireNonNull(trackingId, "trackingId");
        this.origin = spec.origin();
        this.routeSpecification = spec;
        this.delivery = Delivery.derivedFrom(spec, null, HandlingHistory.EMPTY);
    }

    public void specifyNewRoute(RouteSpecification newSpec) {   // rerouting
        this.routeSpecification = Objects.requireNonNull(newSpec);
        this.delivery = delivery.updateOnRouting(newSpec, itinerary);
    }

    public void assignToRoute(Itinerary itinerary) {
        this.itinerary = Objects.requireNonNull(itinerary);
        this.delivery = delivery.updateOnRouting(routeSpecification, itinerary);
    }

    public TrackingId trackingId() { return trackingId; }

    @Override public boolean equals(Object o) {
        return o instanceof Cargo other && trackingId.equals(other.trackingId);
    }
    @Override public int hashCode() { return trackingId.hashCode(); }
}
```

Three things to notice. Equality uses the identity only. There are no setters, only intention-revealing operations named in the ubiquitous language. And the identity is itself a Value Object (`TrackingId`), not a raw `String`.

Vernon adds a discipline for *finding* entities. Start from the ubiquitous language, not from tables. In the Identity and Access context, `Tenant` and `User` are entities because the business talks about activating a tenant or a user changing their password, and those statements need a subject that persists. Then give each entity its intrinsic behavior: `tenant.activate()`, `user.changePassword(current, new)`, not `setActive(true)` and `setPassword(...)`. He also layers validation: guard clauses inside self-encapsulated setters for single attributes, whole-object validation run by a separate validator that reports through a Notification, and validation across several objects handled by a domain service or the aggregate.

### Evans vs. Vernon

Evans defines the concept. Identity is about continuity, equality is by identity, and you should keep entities minimal and push attributes into values. Vernon keeps all of this and adds implementation detail. He covers the four identity-generation strategies (see [Identity Generation](#identity-generation)), surrogate keys for ORMs, three levels of validation, and change tracking through Domain Events. He also warns that "entity" in the DDD sense is not the same thing as a JPA `@Entity`. Modern practice has moved further toward small entities that hold values, and in event-sourced systems toward entities whose state is a fold over events, with identity as the stream ID.

### Proper Use Cases

- A **Cargo** tracked by tracking ID through booking, routing, handling events and rerouting, where customers and claims refer to it for months.
- A **User** in the Identity and Access context, whose personal name, email and password change but whose permissions, history and audit trail must stay attached.
- A **BacklogItem** in ProjectOvation that moves from planned to scheduled to committed to done, and between sprints, while keeping its tasks and history.
- A bank **Account** whose balance changes thousands of times while statements, regulators and customers refer to the same account.
- A **Voyage** whose schedule is revised as delays happen, while cargo itineraries keep referring to the same voyage.
- An insurance **Policy** that is endorsed, renewed and lapsed, where each claim must reference the policy, not a snapshot of it.

### When Not to Use / Pitfalls

- **Entity by default.** Making `Address`, `Money` or `DateRange` entities adds identity, mutability, repositories and lifecycle concerns you don't need.
- **Equality on mutable state.** Field-by-field `equals` on an entity breaks hashed collections as soon as it changes. Kotlin `data class` and C# `record` give you exactly that structural equality, so don't use them for entities.
- **Database identity as domain identity.** `@GeneratedValue` IDs are null before flush, which breaks `equals` and makes it hard to publish events.
- **Setter-driven entities.** Public setters turn the entity into a data bag and push the rules into services. That is the anemic domain model.
- **God entities.** A `Customer` with 60 fields and 15 collections is a sign you are missing values and [Aggregate](05-aggregates.md#aggregates) boundaries.
- **Mutable natural keys.** Usernames, emails and SKUs that the business may want to change make poor identities.

### Implementation Notes

- **JPA/Hibernate:** make the domain ID an `@EmbeddedId` or an `@Embeddable` value assigned in the constructor, and base `equals`/`hashCode` on it. Use `instanceof` rather than `getClass()` so Hibernate proxies compare correctly. The no-arg constructor JPA requires can be `protected`.
- **EF Core:** use strongly-typed IDs (`readonly record struct CargoId(Guid Value)`) with value converters, and private setters with backing fields.
- **Kotlin:** use a regular `class` with `override equals/hashCode` on the ID, and `@JvmInline value class TrackingId(val value: String)` for the ID.
- **TypeScript:** use branded ID types (`type TrackingId = string & { readonly __brand: 'TrackingId' }`) and classes with private fields and behavior methods.
- **Testing:** test that equality survives every state change and that each lifecycle transition enforces its rules. Given-when-then tests on entity methods need no database.

### Related Patterns

- [Identity Generation](#identity-generation): decides where the entity's identity comes from and when.
- [Value Objects](#value-objects): where most of an entity's attributes should live.
- [Aggregates](05-aggregates.md#aggregates): entities cluster under a root that guards invariants.
- [Repositories](06-factories-and-repositories.md#repositories): how entities are found again by identity.
- [Domain Events](07-domain-events.md#domain-events): record meaningful changes in an entity's life.
- Domain Model (Microservices Patterns) (see the `microservices-patterns` skill): the object-oriented business-logic style that entities belong to.

## Identity Generation

> **Intent:** Decide deliberately who creates an entity's identity and when, so that identities are unique within the right scope, stable for life, and available when the domain first needs them.
>
> **Sources:** Vernon ch. 5; Evans ch. 5 (identity operations)

### Problem

- Domain events are published with `aggregateId = null` because the database hasn't assigned a key yet.
- Two services generate `order_id = 10045` independently, and the merge or the event stream collides.
- Users typed the identity (a forum title, a product code), made a typo, and now nothing can fix it because every reference uses it.
- Sequential integer IDs in URLs let anyone enumerate `/invoices/1..n`.
- Random UUIDv4 primary keys fragment a clustered B-tree index, and insert throughput collapses at scale.
- A `Collaborator` in one context silently drifts out of sync with the `User` it was copied from in another.

### Forces

- **Scope of uniqueness:** global, per tenant, or per bounded context.
- **Timing:** does the identity have to exist before persistence (for events, set membership, client-side commands)?
- **Human factors:** some IDs are read aloud, printed on labels or typed in, so readability and check digits matter.
- **Storage performance:** index locality, key size, sequential vs random inserts.
- **Security:** guessable IDs leak volume and invite enumeration.
- **Legal requirements:** invoice numbers often have to be gapless and sequential.
- **Ownership:** sometimes another bounded context is the real source of identity.

### Solution

Vernon names four strategies. Choose per entity type and write the choice down.

| Strategy | How | Good for | Watch out for |
|---|---|---|---|
| **User-supplied** | A person enters it | Usernames, merchant SKUs, human-chosen codes | Typos, uniqueness checks, requests to rename. Vernon suggests treating user input as a *property* with an approval workflow, not as the identity itself |
| **Application-generated** | UUID (v4/v7), ULID, Snowflake-style, or a formatted hash | Most aggregates; distributed and offline creation; event sourcing | Key size; v4 randomness hurts index locality (prefer v7 or ULID) |
| **Persistence-generated** | Database sequence or identity column | Gapless or short human-friendly numbers, legacy schemas | Late availability; a database round-trip; coupling to one store |
| **Assigned by another Bounded Context** | Looked up or received from an upstream context | `Collaborator` derived from an IAM `User`; a team member identified by tenant plus username | Synchronization. Subscribe to upstream events to keep local copies consistent, and keep the dependency minimal |

Vernon's preferred placement for generated identity is a `nextIdentity()` method on the repository. The domain asks for an ID without knowing how it is made:

```java
public interface ProductRepository {
    ProductId nextIdentity();
    void add(Product product);
    Product productOfId(TenantId tenantId, ProductId productId);
}

// Infrastructure implementation: application-generated
public ProductId nextIdentity() {
    return new ProductId(UuidCreator.getTimeOrderedEpoch().toString()); // UUIDv7
}

// Application service: identity exists before the entity does
ProductId productId = productRepository.nextIdentity();
Product product = new Product(tenantId, productId, productOwnerId, name, description);
productRepository.add(product);
```

A persistence-generated variant can implement the same method by selecting from a sequence. That restores *early* generation at the cost of a database round-trip.

**Early vs. late generation.** Early generation assigns the identity before or during construction. Late generation lets persistence assign it on insert. Vernon recommends early generation whenever the entity takes part in events or collections before it is saved:

```mermaid
sequenceDiagram
    participant AS as Application Service
    participant R as ProductRepository
    participant P as Product
    AS->>R: nextIdentity()
    R-->>AS: ProductId
    AS->>P: new Product(tenantId, productId, ...)
    P-->>P: registers ProductCreated(productId)
    AS->>R: add(product)
    Note over AS,R: The event, set membership and equality all work before commit
```

With late generation, `equals` on an unsaved entity is undefined, two new entities in a `Set` can collide, and creation events carry no ID.

**Surrogate identity.** Some ORMs, Hibernate in the book's era especially, want a simple primitive primary key, while the domain wants a rich identity such as `ProductId` or `TenantId`. Vernon keeps both. A layer supertype holds a private surrogate `long id` for the ORM, hidden from clients, while the domain identity is a value used in all model logic and equality.

```java
public abstract class IdentifiedDomainObject {
    private long id = -1;                 // surrogate key, mapped by the ORM only
    protected long id() { return id; }
    protected void setId(long id) { this.id = id; }
}

public class Product extends IdentifiedDomainObject { // domain identity below
    private ProductId productId;
    private TenantId tenantId;
    // equality uses tenantId + productId, never the surrogate
}
```

**Identity stability.** An identity never changes after assignment. Hide setters, and guard the one place the identity is set:

```java
protected void setUsername(String username) {
    if (this.username != null) {
        throw new IllegalStateException("The username may not be changed.");
    }
    this.username = requireValid(username);
}
```

### Evans vs. Vernon

Evans covers identity conceptually. It must be unique and meaningful within the system, it can come from attributes, a generated number or an external source, and he warns that external identifiers such as national ID numbers are less reliable than they look. Vernon turns this into the four-strategy catalog, the timing question, the repository `nextIdentity()` convention and the surrogate-key technique. Since then UUIDv7 (RFC 9562, 2024) has made application-generated IDs index-friendly. Event sourcing has made client-side generation close to mandatory, since stream IDs exist before the first event. And idempotent APIs now commonly accept a client-supplied ID as both the identity and the idempotency key.

### Proper Use Cases

- **Order IDs as UUIDv7 generated in the application service** (or by the client) so that a retried `PlaceOrder` command with the same ID is idempotent.
- **Cargo tracking IDs** generated by the application in a short, uppercase, human-readable format printed on documents and read over the phone.
- **Usernames supplied by the user**, unique within a tenant, with a separate immutable internal identity so that a rename policy remains possible.
- **Invoice numbers from a database sequence** where tax law requires gapless numbering. The invoice also carries an application-generated ID for internal references.
- **A `Collaborator`'s identity in the Collaboration context derived from the IAM `User`**, kept in sync by consuming `UserAssignedToRole` and similar events.
- **Tenant IDs generated by the application** at provisioning, then stamped on every aggregate to scope uniqueness.

### When Not to Use / Pitfalls

- **Email address as identity.** It changes, and it is personal data that you may be required to erase.
- **Exposing surrogate keys** in URLs or events. They leak volume and couple consumers to one database.
- **UUIDv4 as a clustered primary key** on InnoDB or SQL Server at high insert rates. Use v7, ULID, or a separate clustered surrogate.
- **Calling `UUID.randomUUID()` inside the entity constructor.** It is non-deterministic and hard to test. Inject the identity via the repository or an `IdGenerator`.
- **Surrogate key leaking into equality**, which brings back the late-identity bugs.
- **Over-engineering:** a reference-data table edited only by admins doesn't need a distributed ID scheme.

### Implementation Notes

- **JPA/Hibernate 6:** `@EmbeddedId ProductId`, or `@UuidGenerator(style = TIME)` if you must let Hibernate generate it. A sequence with the pooled optimizer avoids one round-trip per insert. PostgreSQL 18 ships a native `uuidv7()` function.
- **EF Core:** strongly-typed IDs with `HasConversion`. Avoid `ValueGeneratedOnAdd` for domain IDs.
- **Event stores** (EventStoreDB/Kurrent, Marten, Axon): stream and aggregate IDs come from the application, and Axon's `@AggregateIdentifier` expects them on the creating command.
- **TypeScript:** `crypto.randomUUID()` gives v4. Libraries such as `uuid` (v7) or `ulid` give sortable IDs. Wrap them in branded types.
- **Testing:** use a deterministic `IdGenerator` fake in tests, and property-test that rename operations never alter identity.

### Related Patterns

- [Entities](#entities): the objects that need these identities.
- [Value Objects](#value-objects): wrap every identity in a typed value such as `ProductId` or `TenantId`.
- [Repositories](06-factories-and-repositories.md#repositories): the conventional home of `nextIdentity()`.
- [Domain Events](07-domain-events.md#domain-events): need the identity at creation time, which favors early generation.
- [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): translates identities assigned by another context.
- Idempotent Consumer (Microservices Patterns) (see the `microservices-patterns` skill): client-generated IDs double as deduplication keys.

## Value Objects

> **Intent:** Model descriptive concepts that have no identity as immutable, self-validating values compared by their attributes, and make them the default building block of the model.
>
> **Sources:** Evans ch. 5; Vernon ch. 6; DDD Reference

### Problem

- **Primitive obsession.** `BigDecimal amount` and `String currency` travel as separate fields. Someone adds USD to EUR, and validation is copied into twelve places.
- **Aliasing bugs.** Two customers share one mutable `Address` instance. One moves, and both move.
- **Bloated entities.** A `User` with `firstName`, `middleInitial`, `lastName`, `street1`, `street2`, `city`, `postalCode`, `phoneType`, `phoneNumber` and so on, each with its own setter and validation.
- **Rounding drift.** Money stored as `double` loses cents on every calculation.
- Null checks everywhere, because nothing guarantees that a constructed object is valid.

### Forces

- Expressiveness and safety pull toward more small types, while fear of "too many classes" pulls back.
- Immutability is safer, but older ORMs expect mutable objects with no-arg constructors.
- Allocating new instances is (nearly always negligibly) more expensive than mutating in place.
- Relational schemas handle single embedded values well but collections of values poorly.
- Values cross process boundaries in events and APIs, so serialization formats and versioning matter.

### Solution

A Value Object describes, measures or quantifies something. Vernon lists its characteristics:

1. **Measures, quantifies or describes** a thing in the domain. It isn't a thing itself.
2. **Immutable.** It is fully valid once constructed and never changes afterward.
3. **Conceptual whole.** Related attributes form one concept. "50,000,000" means nothing; "50,000,000 US dollars" does. Amount and currency belong together.
4. **Replaceable.** When the description changes, you replace the whole value. You don't edit its parts.
5. **Value equality.** Two values are equal when all their attributes are equal.
6. **Side-effect-free behavior.** Its methods compute and return new values and never mutate anything. This is Evans's [Side-Effect-Free Functions](08-supple-design.md#side-effect-free-functions) applied at the type level.

**Money:**

```java
public record Money(BigDecimal amount, Currency currency) {
    public Money {
        Objects.requireNonNull(currency);
        amount = amount.setScale(currency.getDefaultFractionDigits(), RoundingMode.HALF_EVEN);
    }
    public static Money of(String amount, String currencyCode) {
        return new Money(new BigDecimal(amount), Currency.getInstance(currencyCode));
    }
    public Money plus(Money other) {
        requireSameCurrency(other);
        return new Money(amount.add(other.amount), currency);
    }
    public Money times(BigDecimal factor) { return new Money(amount.multiply(factor), currency); }
    public boolean isGreaterThan(Money other) {
        requireSameCurrency(other);
        return amount.compareTo(other.amount) > 0;
    }
    private void requireSameCurrency(Money other) {
        if (!currency.equals(other.currency))
            throw new IllegalArgumentException("Currency mismatch: " + currency + " vs " + other.currency);
    }
}
```

Note that setting the scale in the compact constructor matters: `BigDecimal.equals` treats `10.0` and `10.00` as different.

**FullName and replaceability.** In Identity and Access, a person's name is a value. Changing it means swapping the whole value. The entity never edits name fragments:

```java
public record FullName(String firstName, String lastName) {
    public FullName {
        if (firstName == null || firstName.isBlank()) throw new IllegalArgumentException("First name is required");
        if (lastName == null || lastName.isBlank()) throw new IllegalArgumentException("Last name is required");
    }
    public FullName withChangedFirstName(String first) { return new FullName(first, lastName); }
    public FullName withChangedLastName(String last)   { return new FullName(firstName, last); }
    public String asFormattedName() { return firstName + " " + lastName; }
}

// In the Person entity:
public void changeName(FullName name) {
    this.name = Objects.requireNonNull(name);
    DomainEventPublisher.instance().publish(new PersonNameChanged(tenantId, username, name));
}
```

**BusinessPriority and side-effect-free behavior.** In ProjectOvation, a backlog item's priority is a value built from four ratings: benefit, penalty, cost and risk. Its methods compute percentages and an overall priority *relative to totals* that are passed in. Vernon's lesson is about what you pass in. A value method should take other values (here a `BusinessPriorityTotals` computed elsewhere, by a domain service), not an entity such as `Product`. Passing an entity couples the value to it and invites hidden side effects.

```java
public final class BusinessPriority {
    private final BusinessPriorityRatings ratings;    // benefit, penalty, cost, risk

    public BusinessPriority(BusinessPriorityRatings ratings) { this.ratings = Objects.requireNonNull(ratings); }

    public float totalValue()                               { return ratings.benefit() + ratings.penalty(); }
    public float valuePercentage(BusinessPriorityTotals t)  { return 100f * totalValue() / t.totalValue(); }
    public float costPercentage(BusinessPriorityTotals t)   { return 100f * ratings.cost() / t.totalCost(); }
    public float riskPercentage(BusinessPriorityTotals t)   { return 100f * ratings.risk() / t.totalRisk(); }
    public float priority(BusinessPriorityTotals t) {
        return valuePercentage(t) / (costPercentage(t) + riskPercentage(t));
    }
    // equals/hashCode over ratings
}
// Avoid: businessPriority.priorityOf(product)   (an entity parameter in a value method)
```

**Persisting values.** Vernon's rule is to reject undue influence from the data model. The domain model decides that something is a value, and persistence adapts. There are three main techniques:

```
1. EMBEDDED (single value)          2. SERIALIZED (collection)         3. ORM-AS-ENTITY "join table" trick
   tbl_person                          tbl_cargo                          tbl_group          tbl_group_member
   ┌────────────┬──────────┐           ┌──────────┬──────────────┐       ┌────┬──────┐      ┌────┬──────────┬──────┬──────┐
   │ name_first │name_last │           │ tracking │ legs (JSON)  │       │ id │ name │◀─FK──│ id │ group_id │ type │ name │
   └────────────┴──────────┘           └──────────┴──────────────┘       └────┴──────┘      └────┴──────────┴──────┴──────┘
   value's columns live in the         whole collection in one column;   values get their own table with a hidden
   owner's table                       hard to query or index            surrogate key; the domain still treats them as values
```

1. **Embedded:** one value's attributes are mapped as columns of the owning entity's table (`@Embeddable`, EF Core owned or complex types). This is the default.
2. **Serialized:** a collection of values is stored in one column as JSON, text or a binary format. It's simple and loads atomically, but you can't easily query inside it, and the stored format needs a versioning strategy.
3. **ORM-as-entity:** when a collection of values must be queryable or is large, map each value to its own table *as if* it were an entity, with a surrogate key and a foreign key to the owner. Vernon hides the surrogate in a layer supertype (`IdentifiedValueObject`) so that the domain never sees it. Equality stays value-based, and a change replaces the element: clear and re-add, with orphan removal. The Identity and Access `Group` holding a set of `GroupMember` values is persisted this way.

**Prefer values over entities.** Vernon pushes hard on this: model a concept as a value unless it truly needs identity. Even entities are mostly made of values, and their identities are values too. Values are easier to test, easier to reason about, safe to share and cache, and safe to pass between bounded contexts. Evans adds that immutable values can be shared freely (the Flyweight pattern) and that associations *between* values should not be bidirectional, because two values have no identity to point back to.

### Evans vs. Vernon

Evans introduces the pattern and allows exceptions to immutability for performance. These are values that change often, that are expensive to create or replace, or that are rarely shared. In those cases the value must not be shared. Vernon is stricter. Values are immutable, period. He adds the characteristics list, the warning against entity parameters, minimal integration (pass values, not entities, across contexts), the standard-types treatment, and detailed persistence recipes. Modern languages make values cheap: Java records, C# `record struct`, Kotlin `@JvmInline value class`, and Jakarta Persistence 3.2 accepts records as embeddables. Project Valhalla's value classes may eventually remove the allocation argument on the JVM.

### Proper Use Cases

- **Money** in billing, pricing and ledger contexts, with currency-safe arithmetic and correct rounding.
- **FullName, EmailAddress, Telephone and PostalAddress** in the Identity and Access context, each validating itself on construction.
- **RouteSpecification, Itinerary and Leg** in the cargo model. An itinerary is replaced wholesale when the cargo is rerouted.
- **BusinessPriority** in ProjectOvation, computing relative priority from ratings and product totals.
- **DateRange or TimeSpan** for a `Sprint` or `Release`, with `overlaps`, `contains` and `durationInDays`.
- **Quantity with UnitOfMeasure** in inventory, preventing kilograms from being added to pieces.
- **Typed identifiers** (`TenantId`, `ProductId`, `TrackingId`) so that IDs of different types can't be mixed up.

### When Not to Use / Pitfalls

- **Mutable "values" with setters.** Once they are shared, every aliasing bug comes back.
- **Values holding references to entities.** The value then depends on the entity's mutable state. Reference by ID, or not at all.
- **DTOs mislabeled as values.** A value has invariants and behavior. A bag of nullable fields is not a value.
- **Wrapping every string.** Wrap where there is an invariant or a meaning. `Comment(text: String)` with no rules is noise.
- **Floating point for money**, and `BigDecimal.equals` with inconsistent scales.
- **Value collections that need identity.** If users edit "the third line" of something and you need to track that line across edits, it is probably an entity.

### Implementation Notes

- **Java:** records with validation in compact constructors. JPA `@Embeddable` (records are supported in Jakarta Persistence 3.2 and Hibernate 6.2+), `@AttributeOverrides` for multiple instances of the same value, and `@JdbcTypeCode(SqlTypes.JSON)` for serialized collections.
- **EF Core:** `OwnsOne` for single values. `OwnsMany` maps a collection to its own table with a shadow key, which is the ORM-as-entity trick done for you. Complex types (EF Core 8+) are true value semantics. JSON columns suit serialized collections.
- **Kotlin:** `data class` with `init` validation for multi-field values, and `@JvmInline value class` for single-field wrappers.
- **TypeScript:** classes with `readonly` private fields, static factory functions returning `Result`, an explicit `equals`, and `Object.freeze` if values are shared. The Temporal API gives you good built-in date and time values.
- **Testing:** test values first, since they are the cheapest tests in the system. Property-based tests suit algebraic laws such as `a.plus(b).equals(b.plus(a))` and round-trip serialization.

### Related Patterns

- [Entities](#entities): own values and swap them on change.
- [Standard Types](#standard-types): enumerated values.
- [Side-Effect-Free Functions](08-supple-design.md#side-effect-free-functions): the behavioral discipline values embody.
- [Closure of Operations](08-supple-design.md#closure-of-operations): `Money.plus(Money)` returns `Money`.
- [Standalone Classes](08-supple-design.md#standalone-classes): good values have no dependencies on other model objects.
- Forward and Backward Compatibility (DDIA) (see the `designing-data-intensive-applications` skill): values that are serialized in columns or events need versioning.

## Standard Types

> **Intent:** Represent a domain's fixed, enumerable descriptive types (currencies, statuses, member kinds) as values, usually type-safe enums with behavior, rather than as entities or magic strings.
>
> **Sources:** Vernon ch. 6; Evans ch. 5 (values) and ch. 16 (Knowledge Level, for configurable types)

### Problem

- Status checks such as `if ("COMMITTED".equals(status) || "commited".equals(status))` are scattered around, typos included.
- A `PhoneType` lookup table is modeled as an entity, complete with a repository, lazy loading and an N+1 query on every user list.
- The same `switch (status)` is repeated in a dozen services, and adding a status means hunting down every switch.
- Enums persisted by ordinal silently corrupt data when someone reorders the constants.

### Forces

- **Closed or open set:** does a developer or a business administrator add new members?
- **Ownership:** a currency list might come from ISO or from a reference-data context, not from this model.
- **Behavior:** different members often behave differently, such as whether a handling event requires a voyage.
- **Persistence and wire format:** names, codes or ordinals; evolution as members are added.
- **Simplicity:** a full State pattern hierarchy for a three-value flag is overkill.

### Solution

A Standard Type is a descriptive type that classifies something: `PhoneNumberType` (home, mobile, work), `Currency`, `GroupMemberType` (user, group), `BacklogItemStatus`. Vernon treats these as *values* in the consuming model and gives three options:

1. **Entity in its own context.** If the set is maintained by the business (for example a reference-data context that curates currencies or country codes), it is an entity *there* and is consumed downstream as a value, through a Published Language or a cached lookup.
2. **Value object in the consuming context.** This is a small value holding a code and description, perhaps enriched from the owning context.
3. **Enum.** For a small set that changes only when code changes, a language enum is the simplest correct choice. Vernon favors this for closed sets.

Vernon also points out that an enum whose constants carry their own behavior is a lightweight form of the **State pattern**. The full Gang of Four State pattern needs a class per state plus a context class. That gets heavy, and Vernon is skeptical of using it everywhere, but an enum gives you state-specific behavior with almost no ceremony:

```java
public enum BacklogItemStatus {
    PLANNED   { public boolean isPlanned()   { return true; } },
    SCHEDULED { public boolean isScheduled() { return true; } },
    COMMITTED { public boolean isCommitted() { return true; } },
    DONE      { public boolean isDone()      { return true; } },
    REMOVED   { public boolean isRemoved()   { return true; } };

    public boolean isPlanned()   { return false; }
    public boolean isScheduled() { return false; }
    public boolean isCommitted() { return false; }
    public boolean isDone()      { return false; }
    public boolean isRemoved()   { return false; }
}
```

The cargo model shows the same idea with real domain behavior. A handling event's type knows whether it involves a voyage:

```java
public enum HandlingEventType {
    LOAD(true), UNLOAD(true), RECEIVE(false), CLAIM(false), CUSTOMS(false);
    private final boolean voyageRequired;
    HandlingEventType(boolean voyageRequired) { this.voyageRequired = voyageRequired; }
    public boolean requiresVoyage() { return voyageRequired; }
    public boolean prohibitsVoyage() { return !voyageRequired; }
}
```

In TypeScript or Kotlin, a sealed type or a discriminated union adds exhaustiveness checking, so the compiler tells you every place that has to handle a new member:

```typescript
type BacklogItemStatus = 'PLANNED' | 'SCHEDULED' | 'COMMITTED' | 'DONE' | 'REMOVED';
const canCommit = (s: BacklogItemStatus): boolean => {
  switch (s) {
    case 'PLANNED': case 'SCHEDULED': return true;
    case 'COMMITTED': case 'DONE': case 'REMOVED': return false;
    default: { const _exhaustive: never = s; return _exhaustive; }
  }
};
```

When the set is open, meaning that business users add members at runtime, an enum is the wrong tool. Model the types as data instead. Evans's [Knowledge Level](12-large-scale-structure.md#knowledge-level) is the heavyweight version of this, and a reference-data context is the lighter one.

### Evans vs. Vernon

Evans doesn't name Standard Types. They fall under Value Objects, and his Knowledge Level covers the case where types themselves are configurable. Vernon names the pattern, lists the entity, value and enum options, and discusses persisting enum-as-state objects (store the name, not the ordinal). Modern languages have overtaken the book's Java 6-era enums. Sealed interfaces with records, exhaustive `switch` pattern matching in Java 21, Kotlin sealed classes and TypeScript unions give you State-pattern behavior with compile-time completeness checks.

### Proper Use Cases

- **`BacklogItemStatus`** driving which operations a `BacklogItem` allows (only scheduled or planned items can be committed to a sprint).
- **`GroupMemberType`** (user or group) in Identity and Access, deciding how group membership is resolved recursively.
- **`HandlingEventType`** in cargo, enforcing that LOAD and UNLOAD events need a voyage while RECEIVE and CLAIM must not have one.
- **`Currency`**, using the platform's ISO 4217 type, or a value fed from a reference-data context if you support custom currencies.
- **`PhoneNumberType` or `ContactChannel`** on a person's contact information.
- **`RoutingStatus` and `TransportStatus`** derived on a cargo's `Delivery` value.

### When Not to Use / Pitfalls

- **Enums for business-maintained lists** such as product categories or claim reasons. Every change then needs a deployment. Use data instead.
- **Persisting ordinals.** Reordering constants corrupts history.
- **Behavior in switches instead of on the type.** It recreates the scattered conditionals the pattern exists to remove.
- **Mutable state inside enum constants.** Enums are singletons shared across threads.
- **A class per state** for trivial distinctions, which makes the model heavier for no benefit.
- **Adding enum members to published events** without a compatibility plan. Older consumers fail on unknown values.

### Implementation Notes

- **JPA:** `@Enumerated(EnumType.STRING)`, or an `AttributeConverter` mapping to stable short codes. Hibernate 6 can map native PostgreSQL enums.
- **EF Core:** `HasConversion<string>()` for enums, and owned types for code-plus-description values.
- **Wire formats:** serialize by name or code, and tell consumers to tolerate unknown values. Protobuf and Avro both have enum evolution rules to respect.
- **TypeScript:** prefer string-literal unions over `enum`. They erase cleanly and narrow well.
- **Testing:** use a parameterized test over every member, asserting that its behavior matches the domain rule table. Exhaustive switches let the compiler catch missing cases.

### Related Patterns

- [Value Objects](#value-objects): Standard Types are values.
- [Knowledge Level](12-large-scale-structure.md#knowledge-level): use it when types must be configurable at runtime.
- [Published Language](10-context-mapping.md#published-language): how a reference-data context shares its standard types.
- [Intention-Revealing Interfaces](08-supple-design.md#intention-revealing-interfaces): `requiresVoyage()` beats `type == LOAD || type == UNLOAD`.
- [Entities](#entities): an entity's lifecycle state is often a standard type.

## Entity or Value? A Decision Guide

Ask these questions in order. The first decisive answer wins.

```mermaid
flowchart TD
    A[New concept in the model] --> B{Does the business track it over time<br/>and refer to *this one* specifically?}
    B -- Yes --> E[Entity]
    B -- No --> C{Would two instances with identical<br/>attributes be interchangeable?}
    C -- No --> E
    C -- Yes --> D{Is it a fixed classification<br/>known at build time?}
    D -- Yes --> S[Standard Type: enum or sealed type]
    D -- No --> V[Value Object]
    E --> F[Then move its descriptive attribute<br/>clusters into Value Objects]
```

| Question | Points to Entity | Points to Value |
|---|---|---|
| Does it have a lifecycle (created, changed, archived)? | Yes | No, it is just replaced |
| Do users or other systems refer to it by an ID? | Yes | No |
| Does changing an attribute keep it "the same thing"? | Yes | No, a changed value is a different value |
| Can instances be safely shared and cached? | Rarely | Always |
| Is it mainly measurement, quantity or description? | No | Yes |
| Would an audit trail of *its own* changes make sense? | Yes | No |

The same concept can land differently depending on context:

| Concept | As a Value | As an Entity |
|---|---|---|
| Address | A cargo `Location`'s address in booking, or a customer's shipping address | A postal service's delivery point, or a utility's serviced dwelling |
| Seat | General-admission tickets (any seat in the section) | Assigned-seat tickets (seat 14C specifically) |
| Person in a context | `Collaborator`/`Author` in CollabOvation: a value derived from IAM | `User` in Identity and Access: the system of record |
| Money | An amount on an invoice line | A physical banknote tracked by serial number at a central bank |
| Leg vs. Voyage | `Leg` in an itinerary, replaced on reroute | `Voyage`, a scheduled sailing that many cargoes reference |

Default to a value and promote to an entity only when the domain proves it needs identity. Going from value to entity later is easy. Undoing an unnecessary entity, with its repository, table and identity scheme, is not.

---

[← Back to Overview](00-overview.md)
