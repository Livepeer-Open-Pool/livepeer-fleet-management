# Aggregates

Most of the hard bugs in a domain model are not about what an object *is* but about which objects must change together. Every interesting business rule spans more than one object, so every model has to decide where one transaction stops and the next begins. Evans names the solution the Aggregate: a cluster of entities and value objects, guarded by a single root, that is loaded, changed, and saved as one unit. Vernon spends a full chapter showing how easy aggregates are to get wrong and distills the fix into four design rules, each treated here as its own pattern. The file closes with a design checklist and a section on why the aggregate became the basic unit of microservice architecture.

**Patterns in this file:**

- [Aggregates](#aggregates)
- [Model True Invariants in Consistency Boundaries](#model-true-invariants-in-consistency-boundaries)
- [Design Small Aggregates](#design-small-aggregates)
- [Reference Other Aggregates by Identity](#reference-other-aggregates-by-identity)
- [Use Eventual Consistency Outside the Boundary](#use-eventual-consistency-outside-the-boundary)

## Aggregates

> **Intent:** Group entities and value objects into a cluster with one root entity and a clear boundary, so that the cluster's invariants hold after every change.
> **Sources:** Evans ch. 6, ch. 7; Vernon ch. 10; DDD Reference

### Problem

An object graph with no boundaries has no safe place to enforce a rule. Take Evans's purchase order: a `PurchaseOrder` has `LineItem`s, each pointing to a `Part`, and the business rule is that the total of the line items may not exceed the order's approved limit. Without aggregates, the familiar symptoms appear:

- **Concurrent edits break invariants that each edit preserved on its own.** Two users each add a line item to the same order. Each change checks the limit against what that user loaded, finds room, and commits. Both commits succeed, and together they exceed the limit. Locking only the line item rows can't catch this; the invariant belongs to the order, not to any single row.
- **Lock scope is arbitrary.** If every `LineItem` holds a reference to `Part`, should editing a line item lock the part? If it does, every open order that mentions a popular part blocks every other. If it doesn't, a change in the part's price silently reprices orders that were already approved.
- **Deletion is ambiguous.** When an order is deleted, do its line items go with it? Its parts? The answer lives in someone's head, or in a database cascade rule nobody remembers adding.
- **Any code can reach anything.** A service gets hold of a `LineItem` through some path and changes its quantity directly, skipping the limit check that lives on `PurchaseOrder`.

### Forces

- Invariants that span several objects need a single guard that sees all of them at once.
- Coarse locking makes concurrent users block or overwrite each other; fine-grained locking misses cross-object rules.
- Rich object navigation is convenient to write and expensive to load, lock, and reason about.
- Some objects, such as parts, customers, and locations, are shared by many clusters and change on their own schedule.
- Persistence, caching, and distribution all need a clear "unit" to operate on.

### Solution

An **aggregate** is a cluster of associated objects that is treated as one unit for data changes. Each aggregate has a **root**, a single entity that is the only member outside code may hold a reference to, and a **boundary** that defines what is inside. Evans's rules, paraphrased:

1. The root entity has global identity and is ultimately responsible for checking invariants.
2. Entities inside the boundary have *local* identity, unique only within the aggregate (line item #3 of order 1047).
3. Nothing outside the boundary may hold a lasting reference to anything inside except the root. The root may hand out a transient reference to an internal entity, or a copy of an internal value object, but the caller must not keep it.
4. Only aggregate roots can be obtained directly from a query (that is, from a [repository](06-factories-and-repositories.md#repositories)). Everything else is reached by traversal from the root.
5. Objects inside the aggregate may hold references to other aggregates' roots.
6. A delete removes everything inside the boundary at once.
7. When a change to any object in the boundary is committed, every invariant of the whole aggregate must hold.

Applied to the purchase order, `PurchaseOrder` is the root and `LineItem` is inside. `Part` is shared by many orders and edited independently, so it is the root of its own aggregate. To protect approved orders from price changes, the line item *copies* the part's price at the moment it is added instead of reading it live, which reflects the actual business: the price on an approved order is a commitment, not a pointer.

```text
+----------------- PurchaseOrder aggregate ------------------+       +--- Part aggregate ---+
|  PurchaseOrder (root)                                      |       |  Part (root)         |
|    id: PO-1047                                             |       |    partNumber        |
|    approvedLimit: $1,000                                   |       |    currentPrice      |
|    version: 7                                              |       +----------------------+
|      |                                                     |                ^
|      +-- LineItem #1  qty 3, priceAtOrder $50, partNo -----+-- by identity -+
|      +-- LineItem #2  qty 1, priceAtOrder $400, partNo ----+-- by identity -+
|  invariant: sum(qty * priceAtOrder) <= approvedLimit       |
+------------------------------------------------------------+
```

```java
public class PurchaseOrder {                       // aggregate root
    private final PurchaseOrderId id;
    private final Money approvedLimit;
    private final List<LineItem> lineItems = new ArrayList<>();
    private long version;                          // optimistic concurrency token

    public void addLineItem(PartNumber part, Money unitPrice, int quantity) {
        LineItem candidate = new LineItem(nextLineNumber(), part, unitPrice, quantity);
        Money newTotal = total().plus(candidate.extendedPrice());
        if (newTotal.isGreaterThan(approvedLimit)) {
            throw new ApprovedLimitExceeded(id, approvedLimit, newTotal);
        }
        lineItems.add(candidate);
    }

    public void changeQuantity(int lineNumber, int newQuantity) {
        LineItem line = lineAt(lineNumber);                // local identity
        Money newTotal = total().minus(line.extendedPrice())
                                .plus(line.unitPrice().times(newQuantity));
        if (newTotal.isGreaterThan(approvedLimit)) {
            throw new ApprovedLimitExceeded(id, approvedLimit, newTotal);
        }
        line.changeQuantity(newQuantity);                  // package-private
    }

    public List<LineItemView> lineItems() {                // copies, not live references
        return lineItems.stream().map(LineItem::toView).toList();
    }

    public Money total() {
        return lineItems.stream().map(LineItem::extendedPrice).reduce(Money.ZERO, Money::plus);
    }
}
```

The root is the only door. Because the invariant check and the version number both sit on the root, two users who change the same order collide on one version and the second commit fails, which is exactly what you want.

**Cargo's aggregates.** In Evans's shipping example, `Cargo` is the root of an aggregate that holds the cargo's delivery specification and its itinerary, which in turn holds `Leg`s. (In the DDD Sample app this becomes `Cargo` with `RouteSpecification`, `Itinerary`/`Leg` and a derived `Delivery` status.) `Customer`, `Location` and the voyage (Evans's "Carrier Movement") are each separate aggregates referenced from inside the cargo. The instructive decision is `HandlingEvent`. At first it looked like part of the cargo's history, but handling events are recorded constantly by many port operators, often at the same moment as a cargo is being rerouted. Putting them inside `Cargo` would make every scan contend with every booking change. Evans makes `HandlingEvent` its own aggregate and derives the cargo's delivery history by querying for the events that belong to it. Contention was the deciding factor, not the conceptual "has-a" relationship.

```mermaid
flowchart LR
  subgraph CargoAgg[Cargo aggregate]
    Cargo((Cargo root)) --> RS[RouteSpecification]
    Cargo --> It[Itinerary]
    It --> L1[Leg]
    It --> L2[Leg]
    Cargo --> D[Delivery status]
  end
  subgraph HEAgg[HandlingEvent aggregate]
    HE((HandlingEvent root))
  end
  subgraph VAgg[Voyage aggregate]
    V((Voyage root))
  end
  subgraph LocAgg[Location aggregate]
    Loc((Location root))
  end
  HE -. trackingId .-> Cargo
  HE -. voyageNumber .-> V
  L1 -. voyageNumber, UN/LOCODE .-> V
  RS -. UN/LOCODE .-> Loc
```

**Tell, don't ask, and the Law of Demeter.** The root keeps its boundary only if clients stop reaching through it. Vernon makes this explicit: a client should call `backlogItem.estimateTaskHoursRemaining(taskId, hours)`, not `backlogItem.task(taskId).estimateHoursRemaining(hours)`. The first form keeps the root in control, so it can react when the last task reaches zero hours and the item becomes done. The second hands a mutable internal object to the caller and lets it skip the root's logic. Following the Law of Demeter (talk only to your immediate collaborators) and Tell, Don't Ask (command the object rather than querying its state and deciding for it) is how the boundary rules are actually enforced in code.

### Evans vs. Vernon

Evans defines the pattern: root, boundary, local identity, transient references, deletion semantics, and invariants checked at commit. He also allows objects inside one aggregate to hold direct object references to *other* roots, and talks about locking schemes in general terms. Vernon keeps the definition but changes the emphasis. He treats the aggregate primarily as a *transactional consistency boundary*, prefers identity references over object references between aggregates, insists that one transaction modify one aggregate, and backs this up with concrete guidance on optimistic concurrency, ORM behavior, and size estimates. Modern practice (event sourcing, document stores, microservices) has adopted Vernon's reading almost entirely: the aggregate is the unit you load, version, persist, and publish events from.

### Proper Use Cases

- **Order with line items and a credit or approval limit.** The order root enforces totals, discounts, and limit rules; products and customers are referenced by ID.
- **Bank account or wallet** where "balance never negative" and "daily withdrawal cap" must hold for every debit, so the account root serializes all postings.
- **Insurance policy with coverages and endorsements**, where adding an endorsement must recheck premium, coverage limits, and effective dates against the whole policy.
- **Hotel or flight inventory per date and resource**, such as a `RoomTypeNight` aggregate holding capacity and held reservations, so overbooking rules are checked under one version.
- **Cargo booking and rerouting**: `Cargo` guarantees that a newly assigned itinerary satisfies its route specification, while the flood of handling scans lands on the separate `HandlingEvent` aggregate.
- **Agile backlog item with its tasks**, where an item's status is derived from its tasks' remaining hours (Vernon's ProjectOvation).

### When Not to Use / Pitfalls

- **The aggregate as a mirror of the object graph.** Drawing a boundary around everything that "belongs" together conceptually produces huge aggregates. Boundaries follow invariants and contention, not composition. See [Design Small Aggregates](#design-small-aggregates).
- **Anemic roots.** A root with public setters and the rules living in services is an aggregate in name only, because the boundary has no guard.
- **Leaking internals.** Getters that return the live `List<LineItem>` let callers mutate past the root. Return copies, read-only views, or value objects.
- **Pure CRUD.** Reference data, configuration screens, and admin tables with no cross-field rules don't need roots and boundaries. A table and a form will do.
- **Treating aggregates as the read model.** Aggregates are shaped for enforcing rules, not for screens. Forcing every query through them leads to giant loads; use [CQRS](02-architecture.md#cqrs) or use-case-optimal queries instead.

### Implementation Notes

- **Optimistic concurrency.** Put a version on the root (`@Version` in JPA, a concurrency token in EF Core, `expectedRevision` in EventStoreDB/Kurrent, a conditional write in DynamoDB). Watch out for a classic ORM trap: changing only a child entity's row does *not* bump the root's version in JPA/Hibernate by default, so two users editing different tasks of the same backlog item may both commit. Use `LockModeType.OPTIMISTIC_FORCE_INCREMENT` when loading the root for modification, or touch a root field on every command. Vernon discusses this exact problem.
- **Keep internal entities package-private** (Java), `internal` (Kotlin/C#), or non-exported (TypeScript) so that only the root can mutate them. Records and value types make value parts naturally immutable.
- **Enforce boundaries with tests.** ArchUnit can forbid classes outside an aggregate's package from depending on its internal types; in TypeScript, `eslint-plugin-boundaries` or dependency-cruiser does the same.
- **Test at the root.** Write aggregate tests as given-command-then-assert-state or given-events-when-command-then-events (Axon's `AggregateTestFixture` does the latter). Property-based tests are excellent for invariants: generate random command sequences and assert the invariant after each.
- **Concurrency tests.** Load the same aggregate twice, change both copies, save both, and assert that the second save fails with a version conflict.

### Related Patterns

- [Entities](03-entities-and-value-objects.md#entities): the root is an entity, and internal entities have local identity.
- [Value Objects](03-entities-and-value-objects.md#value-objects): favor them for internal parts; they need no identity and can be copied out safely.
- [Factories](06-factories-and-repositories.md#factories): create whole aggregates with invariants satisfied from the start.
- [Repositories](06-factories-and-repositories.md#repositories): one per aggregate, returning only roots.
- [Domain Events](07-domain-events.md#domain-events): the means by which aggregates tell each other what happened.
- Aggregate (Microservices Patterns) (see the `microservices-patterns` skill): Richardson's service-level treatment.

## Model True Invariants in Consistency Boundaries

> **Intent:** Draw each aggregate boundary around exactly the rules that must be consistent the moment a transaction commits, and nothing else.
> **Sources:** Vernon ch. 10; Evans ch. 6

### Problem

Teams usually draw boundaries by asking "what contains what?" A product *has* backlog items; a forum *has* discussions; a discussion *has* posts. This produces boundaries that reflect a picture of the domain rather than its rules. The symptoms: transactions that load and lock far more than they change, invariants that nobody can name ("why is `Sprint` inside `Product`?"), and a boundary that still fails to protect the rules that actually matter because they were never written down.

### Forces

- Business experts state rules in terms of "always" and "never", but many of those rules tolerate a few seconds' delay in practice.
- A boundary that is too small cannot enforce a real invariant atomically.
- A boundary that is too large serializes unrelated work and is slow to load.
- Composition ("a product has backlog items") feels like a good reason to nest, but says nothing about consistency.

### Solution

Vernon's first rule redefines the question. An **invariant** is a business rule that must always be consistent, and an aggregate is a **transactional consistency boundary**: everything inside is consistent at commit, while everything outside may be inconsistent for a while. So you find the boundary by listing invariants, not by drawing containment.

His abstract illustration: if the rule is `c = a + b`, then whenever `a` or `b` changes, `c` must change in the same transaction, so `a`, `b`, and `c` belong in one aggregate. If no such rule ties two objects together, they don't need to share a boundary, however strongly they seem related.

A properly designed aggregate is one that can be modified in any way the business requires with its invariants fully consistent within a single transaction. A properly designed bounded context modifies **only one aggregate instance per transaction** in every case. The rule is not arbitrary: it follows from the definition. If one transaction must change two aggregates to keep a rule true, the boundary is in the wrong place.

The test, applied to ProjectOvation:

| Candidate rule | Must be true at commit? | Consequence |
|---|---|---|
| A backlog item's status becomes *done* when all its tasks have zero hours remaining | Yes, by product decision (it can also be argued either way) | `Task` lives inside `BacklogItem` |
| A backlog item scheduled for a release is listed in that release | No; a short lag is acceptable | `Release` and `BacklogItem` are separate; synced by event |
| A product's name is unique within the tenant | Yes, but across *all* products | Not an aggregate invariant at all; enforce with a unique index or a reservation aggregate |
| A sprint's committed items match the items that say they're committed to it | No | Separate aggregates, eventual consistency |

The third row deserves attention: set-wide uniqueness can't be an aggregate invariant, because no single aggregate instance sees the whole set. Push it to a database constraint, a dedicated aggregate that owns the namespace (`TenantProductNames`), or a check-and-compensate process.

```java
public class BacklogItem {
    private final BacklogItemId id;
    private BacklogItemStatus status;
    private final Set<Task> tasks = new HashSet<>();

    // True invariant: status is DONE iff every task has 0 hours remaining.
    public void estimateTaskHoursRemaining(TaskId taskId, int hours) {
        Task task = taskOf(taskId);
        task.estimateHoursRemaining(hours);          // internal, package-private
        if (allTasksHaveZeroHoursRemaining()) {
            changeStatusTo(BacklogItemStatus.DONE);
        } else if (status == BacklogItemStatus.DONE) {
            changeStatusTo(BacklogItemStatus.COMMITTED); // reopened by new work
        }
    }
}
```

### Evans vs. Vernon

Evans already says that invariants spanning the aggregate must hold at commit, and he lets rules that span aggregates be resolved later through asynchronous processing. Vernon makes the boundary *derive* from invariants, names the one-aggregate-per-transaction rule, and adds the "whose job is it?" heuristic covered under [Use Eventual Consistency Outside the Boundary](#use-eventual-consistency-outside-the-boundary). Modern event-driven practice treats this as settled.

### Proper Use Cases

- **Ledger accounts**: "debits equal credits within a journal entry" makes the journal entry the aggregate, not the account or the general ledger.
- **Seat maps**: "no seat is sold twice on a flight" is an invariant over one flight's seat map, so the flight's inventory is the aggregate and the customer's booking is separate.
- **Cargo itinerary assignment**: "the assigned itinerary satisfies the route specification" ties both into `Cargo`.
- **Discussion in CollabOvation**: "a post can only be added to a discussion that is open" belongs to the discussion; the forum's post count does not need to be exact at commit.
- **Promotions**: "a coupon is redeemed at most N times" makes the coupon's redemption counter its own small aggregate, separate from orders.

### When Not to Use / Pitfalls

- **Inventing invariants.** Teams turn "it would be nice if these matched" into "must always match" and justify a large aggregate. Ask the domain expert what happens if the two are inconsistent for five seconds; usually nothing.
- **Missing set-based rules.** Uniqueness and cardinality across many instances do not fit inside one aggregate. Don't grow the aggregate to cover the whole set.
- **Composition as a boundary.** "Has-a" relationships are not invariants.

### Implementation Notes

- List invariants explicitly in each aggregate's class doc, or better, as named tests (`backlog_item_is_done_when_all_tasks_have_zero_hours`).
- A useful review question for a pull request is: "does this command load or save more than one aggregate?" A custom ArchUnit rule or a unit-of-work interceptor can count roots saved per transaction and fail in tests if it exceeds one.
- Event Storming sessions surface invariants well: a policy sticky between two aggregates that says "whenever" usually means eventual consistency, while a rule stated next to a command usually belongs inside the aggregate that handles it.

### Related Patterns

- [Aggregates](#aggregates): the boundary this rule defines.
- [Use Eventual Consistency Outside the Boundary](#use-eventual-consistency-outside-the-boundary): what happens to rules that are not true invariants.
- [Specification](08-supple-design.md#specification): expresses rules that need to be checked or selected on, which are often not invariants.
- Write Skew and Phantoms (DDIA) (see the `designing-data-intensive-applications` skill): why set-wide rules across aggregates need special handling.

## Design Small Aggregates

> **Intent:** Keep each aggregate to its root plus the minimum attributes and value parts its invariants need, so it loads fast and rarely collides.
> **Sources:** Vernon ch. 10; Evans ch. 6

### Problem

Vernon tells the cautionary story of ProjectOvation's first design. The team reasoned that backlog items, releases, and sprints all belong to a product, so `Product` became one large aggregate:

```mermaid
classDiagram
  class Product {
    <<root>>
    ProductId productId
    String name
    String description
    Set~BacklogItem~ backlogItems
    Set~Release~ releases
    Set~Sprint~ sprints
    planBacklogItem()
    scheduleRelease()
    scheduleSprint()
  }
  Product *-- BacklogItem
  Product *-- Release
  Product *-- Sprint
  BacklogItem *-- Task
```

It looked right in the class diagram, and it failed in use. Persistence used optimistic concurrency with a version on `Product`. Consider a normal morning: one team member plans a new backlog item while a colleague schedules a release for the same product. Both load `Product` at version 1. The first commits and the version moves to 2. The second commit fails with a concurrency violation, even though the two users touched completely different things. With a whole team planning sprints, estimating tasks, and grooming the backlog at once, failed commits became routine. Neither change broke a rule; the conflict was created entirely by the boundary.

Performance was the second problem. To add one backlog item, the application loaded a product with potentially thousands of backlog items, dozens of releases, and hundreds of sprints. Lazy loading postponed the cost but didn't remove it, and any code that iterated a collection pulled it all into memory.

### Forces

- Large clusters make *every* conceivable rule enforceable atomically, which feels safe.
- Large clusters collide constantly under concurrent use and cost memory and I/O on every load.
- Domain experts describe the world hierarchically, and modelers mirror that.
- Lazy loading hides the cost during development and reveals it in production.

### Solution

**Limit the aggregate to the root entity and a minimal number of attributes and value-typed properties**, keeping only what true invariants require. Vernon's redesign split ProjectOvation into four aggregates, each referencing `Product` by identity:

```mermaid
classDiagram
  class Product {
    <<root>>
    ProductId productId
    TenantId tenantId
    String name
    String description
    planBacklogItem() BacklogItem
    scheduleRelease() Release
    scheduleSprint() Sprint
  }
  class BacklogItem {
    <<root>>
    BacklogItemId id
    ProductId productId
    SprintId sprintId
    ReleaseId releaseId
  }
  class Release {
    <<root>>
    ReleaseId id
    ProductId productId
  }
  class Sprint {
    <<root>>
    SprintId id
    ProductId productId
  }
  BacklogItem *-- Task
  Release *-- ScheduledBacklogItem
  Sprint *-- CommittedBacklogItem
  BacklogItem ..> Product : ProductId
  Release ..> Product : ProductId
  Sprint ..> Product : ProductId
```

`Product`'s methods became [factory methods](06-factories-and-repositories.md#factories): `planBacklogItem(...)` returns a *new* `BacklogItem` aggregate that the application service saves to its own repository, so planning an item no longer touches the product's version. `Release` and `Sprint` keep small value objects (`ScheduledBacklogItem`, `CommittedBacklogItem`) that hold a `BacklogItemId` and ordering, not the backlog items themselves.

```java
public class Product extends ConcurrencySafeEntity {
    public BacklogItem planBacklogItem(BacklogItemId newId, String summary,
                                       String category, BacklogItemType type,
                                       StoryPoints points) {
        BacklogItem item = new BacklogItem(tenantId, productId, newId,
                                           summary, category, type,
                                           BacklogItemStatus.PLANNED, points);
        DomainEventPublisher.instance()
            .publish(new ProductBacklogItemPlanned(tenantId, productId, newId, summary));
        return item;                       // Product itself is not modified
    }
}
```

**Size by usage, not by intuition.** For `BacklogItem` and `Task`, Vernon does what most teams skip: he estimates. A backlog item has a modest number of tasks; each task carries an estimation log that grows by a small entry each time someone re-estimates during the sprint. Multiplying typical tasks per item by estimates per task by sprint length gives a bounded number of objects, small enough to load comfortably. With that evidence, `Task` stays inside `BacklogItem`, the status invariant remains transactional, and the aggregate is still small. The method generalizes:

1. Pick the realistic upper bound for each collection (not the average).
2. Multiply by the size of each element, including nested collections.
3. Check the hottest use cases: how many users modify the same instance concurrently, and how often?
4. If the numbers are unbounded or contention is high, split. If they are bounded and contention is low, keep it.

Vernon also warns not to trust every use case: a use case that says "modify X and Y together" often bundles what are really two steps for two different users. Question it with the domain expert before growing the aggregate to fit it.

### Evans vs. Vernon

Evans offers no explicit size guidance beyond choosing boundaries that minimize contention (the `HandlingEvent` decision is effectively a small-aggregate argument). Vernon makes smallness a rule, with a story, an estimation method, and a default bias: start small and grow only when a true invariant demands it. Event sourcing has strengthened the bias, since large aggregates mean long event streams and expensive rehydration.

### Proper Use Cases

- **SaaS product catalog**: `Product` holds name, description and pricing references; reviews, inventory, and media are separate aggregates.
- **Forum/Discussion/Post** in CollabOvation: posts are separate aggregates referencing their `DiscussionId`, so busy discussions don't serialize every reply.
- **Customer profile**: addresses and preferences inside; orders, tickets, and payments outside.
- **IoT device**: `Device` holds configuration and firmware version; readings are an append-only stream elsewhere, never a child collection.
- **Chat**: `Conversation` holds participants and settings; messages are their own records keyed by conversation ID.

### When Not to Use / Pitfalls

- **Splitting below the invariant.** Moving `Task` out of `BacklogItem` while keeping the "done when all tasks are zero" rule transactional forces two-aggregate transactions. Small means *as small as the invariants allow*, not as small as possible.
- **Unbounded child collections.** Any `List<X>` that grows with time (comments, readings, history, events) is a warning sign.
- **Relying on lazy loading.** It hides size until production. Vernon also notes that lazy loading behind a "disconnected" model creates surprises once the session is closed.
- **Reconstructing the big aggregate in a service.** Splitting the classes and then writing a `ProductService.save(product, items, releases, sprints)` in one transaction undoes the split.

### Implementation Notes

- In JPA, map large-but-necessary relationships with explicit fetch plans (entity graphs) and never rely on `FetchType.EAGER` collections. Better still, don't map them at all, and hold only IDs.
- Log aggregate load size (rows or event count) and version conflict rates per aggregate type in production. Both are early signs of a boundary that is too big.
- For event-sourced aggregates, track stream length; snapshotting is a mitigation, not a design. A stream that needs snapshots after a week usually signals a boundary problem.
- Load tests with concurrent users on the *same* instance expose oversized aggregates that single-user tests never will.

### Related Patterns

- [Reference Other Aggregates by Identity](#reference-other-aggregates-by-identity): how small aggregates stay connected.
- [Factories](06-factories-and-repositories.md#factories): `Product.planBacklogItem` creates a separate aggregate without enlarging `Product`.
- [Event Sourcing](07-domain-events.md#event-sourcing): rewards small aggregates with short streams.
- Aggregate (Microservices Patterns) (see the `microservices-patterns` skill): the same sizing rule at service scale.

## Reference Other Aggregates by Identity

> **Intent:** Hold references to other aggregates as identity values, not object references, so that boundaries stay explicit and aggregates can be stored and scaled independently.
> **Sources:** Vernon ch. 10; Evans ch. 6

### Problem

When `BacklogItem` holds a `Product` object reference, three things go wrong. First, the boundary blurs: any code holding a backlog item can now call `item.product().rename(...)`, modifying two aggregates in one transaction without anyone deciding to. Second, loading gets expensive and unpredictable: the ORM either loads the product eagerly or creates a proxy that fails when the session is closed. Third, distribution becomes impossible: you cannot hold an object reference to something that lives in another database, shard, or service.

### Forces

- Object navigation (`item.product().name()`) is convenient to write.
- Identity references require a lookup to get the other aggregate, which is a little more code and a possible extra query.
- Aggregates may live in different stores, partitions, or services.
- Domain logic sometimes really does need information from another aggregate to make a decision.

### Solution

Reference other aggregates **by their globally unique identity**, typed as a value object:

```java
public class BacklogItem {
    private final TenantId tenantId;
    private final ProductId productId;     // not Product
    private SprintId sprintId;             // nullable: not yet committed
    private ReleaseId releaseId;           // nullable: not yet scheduled
    // ...
}
```

The aggregate is now smaller, needs no proxy, serializes cleanly, and cannot be used as a path to modify another aggregate. Because inferred object references (navigation) are gone, model navigation moves to where it belongs: the [application service](04-services-and-modules.md#application-services) or a [domain service](04-services-and-modules.md#domain-services) looks up whatever the aggregate needs *before* calling it, and passes it in.

```java
@Transactional
public void commitBacklogItemToSprint(String tenantId, String backlogItemId, String sprintId) {
    TenantId tenant = new TenantId(tenantId);
    BacklogItem item = backlogItemRepository.backlogItemOfId(tenant, new BacklogItemId(backlogItemId));
    Sprint sprint = sprintRepository.sprintOfId(tenant, new SprintId(sprintId));

    item.commitTo(sprint);   // reads sprint's identity and state, modifies only item
}
```

`commitTo(Sprint)` is allowed to *read* the sprint (for example, to check that it belongs to the same product), but only `BacklogItem` is modified and saved. The sprint learns about the commitment through a `BacklogItemCommitted` event in a later transaction.

**Avoid dependency injection of repositories into aggregates.** The tempting alternative is to inject `ProductRepository` into `BacklogItem` so it can resolve its own references. Vernon recommends against it, and in practice it causes real trouble:

- Aggregates become hard to construct in tests and hard to reconstitute, since the ORM or deserializer now needs a DI container.
- Hidden I/O inside domain methods makes performance and transactions unpredictable (N+1 loads from inside a loop over aggregates).
- It invites modifying the looked-up aggregate in the same transaction.

Instead, resolve dependencies in the application layer and pass them in, or pass a narrow domain service as a method argument (double dispatch) when the aggregate needs a calculation that requires lookups: `item.estimateEffort(effortCalculator)`.

Identity references also support scale. Vernon points out that aggregates referenced only by ID can be stored in different partitions, nodes, or stores, and that this is how large-scale systems such as Amazon's are structured. Cross-context references work the same way: a `Discussion` in CollabOvation holds an `Author` value whose identity came from a `User` in the Identity and Access context.

### Evans vs. Vernon

This is one of the clearest places where Vernon refines Evans. Evans's rules allow objects inside an aggregate to hold direct object references to other aggregate roots, and his cargo model holds references to `Customer` and `Location` objects. Vernon argues that object references across aggregates are the main reason aggregates grow and transactions spread, and recommends identity references by default. Modern practice, especially with microservices, document stores, and event sourcing, follows Vernon; an object reference across a service boundary is simply impossible.

### Proper Use Cases

- **Order references `CustomerId` and `ProductId`s**, copying the price and name it needs at order time as value data.
- **Cargo legs reference `VoyageNumber` and `UnLocode`**, which lets voyage schedules change and locations be maintained without touching every cargo.
- **CollabOvation `Forum` holds `TenantId` and a `Moderator` value** (with a user identity) rather than a `User` object from Identity and Access.
- **Multi-tenant SaaS**: every aggregate carries `TenantId`, so partitioning and row-level security work on a plain value.
- **Cross-service references**: a `Shipment` in a logistics service holds an `OrderId` from the ordering service.

### When Not to Use / Pitfalls

- **Primitive IDs.** `String productId` gives up type safety; use `ProductId` value types so a `SprintId` can't be passed where a `ReleaseId` is expected.
- **Lookups inside loops.** Resolving an ID per item in a list view causes N+1 queries. That's a query concern: use a read model or a joined query, not the aggregate.
- **Dangling references.** Without foreign keys, a referenced aggregate can disappear. Decide explicitly how to handle it: soft deletion, events that trigger cleanup, or tolerating stale references.
- **Same-store, read-only joins.** If two aggregates share a database and you need them on one screen, a SQL join in a query service is fine. Identity references constrain the *domain model*, not reporting.

### Implementation Notes

- Kotlin `@JvmInline value class ProductId(val value: UUID)`, Java records, C# `readonly record struct`, and TypeScript branded types (`string & { __brand: 'ProductId' }`) make typed IDs cheap.
- In JPA, map IDs with `@Embedded` or `@Convert` as plain columns. Keep the foreign-key constraint in the database if both aggregates share it, but don't map `@ManyToOne` to the other root.
- In EF Core, use strongly-typed ID value converters and avoid navigation properties between aggregates. Owned types are the right tool for parts *inside* an aggregate.
- An ArchUnit rule ("no field in package `..backlogitem..` has a type from `..product..` other than `ProductId`") enforces the rule mechanically.

### Related Patterns

- [Identity Generation](03-entities-and-value-objects.md#identity-generation): the identities being referenced.
- [Application Services](04-services-and-modules.md#application-services): where references are resolved before domain behavior runs.
- [Repositories](06-factories-and-repositories.md#repositories): how an identity becomes an aggregate again.
- Database per Service (see the `microservices-patterns` skill): the deployment situation where object references stop being possible at all.

## Use Eventual Consistency Outside the Boundary

> **Intent:** When a change to one aggregate requires changes to others, make those changes in separate transactions driven by domain events, accepting a short window of inconsistency.
> **Sources:** Vernon ch. 10, ch. 8; Evans ch. 6; DDD Reference

### Problem

Once aggregates are small and referenced by identity, rules that span them remain. When a backlog item is committed to a sprint, the sprint's list of committed items should reflect it. The obvious implementation updates both in one transaction, which collides with every other user changing either aggregate, couples their storage, and breaks as soon as they live in different databases or services. The opposite mistake is to update the second aggregate "eventually" with no mechanism at all, and find months later that the two disagree.

### Forces

- Domain experts often say "immediately" when a delay of seconds is perfectly acceptable.
- Multi-aggregate transactions increase contention, lock duration, and failure surface.
- Eventual consistency needs reliable messaging, retries, idempotency, and monitoring.
- Users sometimes expect to see their own change reflected at once on the next screen.

### Solution

Modify one aggregate per transaction. The aggregate publishes a [domain event](07-domain-events.md#domain-events) describing what happened; a subscriber loads the other aggregate and updates it in its **own** transaction.

```mermaid
sequenceDiagram
  participant UI
  participant App as BacklogItemApplicationService
  participant BI as BacklogItem
  participant Store as Event/Outbox store
  participant H as SprintCommitmentHandler
  participant SP as Sprint
  UI->>App: commitBacklogItemToSprint(itemId, sprintId)
  App->>BI: commitTo(sprint)
  BI-->>App: BacklogItemCommitted
  App->>Store: save item + event (tx 1)
  Store-->>H: deliver BacklogItemCommitted (at least once)
  H->>SP: commit(backlogItemId)
  H->>Store: save sprint (tx 2)
```

```java
public class SprintCommitmentHandler {
    @EventHandler   // or a message listener; delivered at least once
    @Transactional
    public void on(BacklogItemCommitted event) {
        Sprint sprint = sprintRepository.sprintOfId(event.tenantId(), event.committedToSprintId());
        sprint.commit(event.backlogItemId());   // idempotent: no-op if already present
    }
}
```

The mechanism needs three properties: the event is stored atomically with the aggregate change (an event store or transactional outbox (see the `microservices-patterns` skill)), delivery is retried until it succeeds, and the handler is idempotent (see the `microservices-patterns` skill). Within one process, an in-memory publisher plus a retrying background job can be enough; across processes, use a broker.

**Ask whose job it is.** Vernon's heuristic for deciding between transactional and eventual consistency: if the user who executes the use case is responsible for making the data consistent, keep it transactional, inside one aggregate. If it is another user's job, or the system's, use eventual consistency. Committing a backlog item is the product owner's action; updating the sprint's tally is the system's job, so it can lag.

**Reasons to break the rules.** Vernon acknowledges four situations where modifying more than one aggregate per transaction may be justified, and is candid that each is a trade-off rather than a free pass:

1. **User interface convenience.** A screen lets a user create a batch of backlog items at once. Creating several *new* aggregates in one transaction is reasonable when no invariant across them is at stake. It's a convenience, not a consistency requirement, and creating them one transaction each would work as well.
2. **Lack of technical mechanisms.** The project has no messaging, no background workers, no timers, and no way to add them. Then a two-aggregate transaction may be the pragmatic choice. It's better to push for the infrastructure, but sometimes you can't.
3. **Global transactions.** Policy or a legacy platform mandates XA/two-phase commit. You may be forced to commit several aggregates together, but design the aggregates as if you weren't: keep invariants inside one aggregate, so you lose only scalability, not model clarity.
4. **Query performance.** Sometimes holding a direct object reference to another aggregate, or loading several in one query, is needed for acceptable read performance. Weigh this against everything identity references buy you, and prefer a separate read model first.

The common thread: break the rules deliberately, for a reason you can state, and keep the aggregate boundaries designed as if the rules held.

### Evans vs. Vernon

Evans states that rules spanning aggregates are not expected to be up to date at all times, and can be brought into line through event processing, batch processing, or other update mechanisms within a specified time. He did not have domain events as a named pattern in 2003; they arrived later and appear in the *DDD Reference*. Vernon turns the principle into a working design: domain events, a publisher, an event store, at-least-once delivery, idempotent handlers, the "whose job" heuristic, and the four reasons to break the rules. Today the same thing is often implemented with an outbox plus Kafka or a managed queue, or with Axon/Kurrent subscriptions, and spans services as sagas (see the `microservices-patterns` skill) when compensation is needed.

### Proper Use Cases

- **Sprint/backlog item synchronization** in ProjectOvation, as above.
- **Order placed → inventory reserved → payment captured**, each in its own aggregate and transaction, with compensation if a step fails.
- **Cargo handled → cargo delivery status recalculated**: a `HandlingEvent` registration triggers an asynchronous update of the `Cargo`'s derived delivery state, which is how the DDD Sample app works.
- **User renamed in Identity and Access → author names updated in Collaboration**, via a published event and an anticorruption layer.
- **Loyalty points**: a completed order emits an event; the loyalty account credits points later, idempotently by order ID.
- **Search index and read models** updated from events, which is eventual consistency between the model and its projections.

### When Not to Use / Pitfalls

- **Inconsistency the business can't tolerate.** If a delay causes double spending or overselling, the rule is a true invariant; move it inside one aggregate (for example, an inventory-per-SKU aggregate that owns reservations).
- **No delivery guarantee.** Publishing an event after commit with "fire and forget" loses events on crashes. Use an outbox or event store.
- **Non-idempotent handlers.** At-least-once delivery means duplicates; handlers that increment counters without checking will drift.
- **Invisible lag in the UI.** Users who don't see their change on the next screen file bugs. Return the updated aggregate's state from the command, or show "pending" status.
- **Distributed-transaction thinking with extra steps.** Long chains of events with no owner and no timeout are harder to reason about than the transaction you avoided; make the process explicit with a [process manager](02-architecture.md#long-running-processes).

### Implementation Notes

- Spring Modulith's event publication registry, Axon, MassTransit/NServiceBus outboxes, Debezium CDC on an outbox table, and EventStoreDB/Kurrent persistent subscriptions all give reliable at-least-once delivery.
- Make handlers idempotent with a processed-message table keyed by event ID, or by making the operation naturally idempotent (`sprint.commit(itemId)` is a no-op when the item is already present).
- Monitor consumer lag and dead-letter queues as first-class signals; eventual consistency without monitoring becomes permanent inconsistency.
- Test with in-memory publishers that dispatch synchronously in unit tests, and with integration tests that deliver events twice and out of order.

### Related Patterns

- [Domain Event Publishing](07-domain-events.md#domain-event-publishing): the mechanism that carries the change.
- [Long-Running Processes](02-architecture.md#long-running-processes): coordinates multi-aggregate workflows with compensation.
- [Event-Driven Architecture](02-architecture.md#event-driven-architecture): the architectural style that makes this the default.
- Saga (Microservices Patterns) (see the `microservices-patterns` skill): the cross-service form.
- Idempotent Receiver (EIP) (see the `enterprise-integration-patterns` skill): why handlers must tolerate duplicates.

## Aggregate Design Checklist

Use this list when designing a new aggregate or reviewing an existing one.

**Boundary**

- [ ] Can you name the true invariants this aggregate protects, in the ubiquitous language? If not, the boundary is guesswork.
- [ ] Does every object inside the boundary take part in at least one of those invariants? If not, move it out.
- [ ] Are rules that tolerate a delay handled by events rather than by enlarging the boundary?
- [ ] Are set-wide rules (uniqueness, global counts) handled outside the aggregate, by constraints, a dedicated aggregate, or compensation?

**Size and contention**

- [ ] Is every collection bounded, with a realistic maximum you have actually estimated?
- [ ] How many users or processes modify the same instance concurrently at peak? Have you measured or at least estimated conflict rates?
- [ ] Is there a hot path (scans, telemetry, chat messages) that should be its own aggregate, as `HandlingEvent` is for `Cargo`?

**References**

- [ ] Are all references to other aggregates typed identity values, not object references?
- [ ] Are those references resolved in application or domain services, never by repositories injected into the aggregate?
- [ ] Are values copied at the moment they matter (the price at order time) rather than read live from another aggregate?

**Encapsulation**

- [ ] Is the root the only entry point for changes, with internal entities not mutable from outside?
- [ ] Do getters return copies, read-only views, or value objects?
- [ ] Do commands follow Tell, Don't Ask, so that clients never navigate into internals to change them?
- [ ] Are invariants checked in the constructor or factory, so an invalid aggregate can never exist?

**Transactions and concurrency**

- [ ] Does every use case modify exactly one aggregate instance per transaction, or is the exception documented with one of Vernon's four reasons?
- [ ] Is there a version on the root, and does changing an internal entity bump it?
- [ ] Does the aggregate record domain events for every state change that other aggregates or contexts care about?
- [ ] Are event handlers that update other aggregates idempotent and retried?

**Persistence**

- [ ] Does the aggregate map cleanly to one document, one row set, or one event stream?
- [ ] Can it be reconstituted without a DI container, and tested without a database?

## Aggregates and Microservices

Microservices didn't make aggregates necessary, but they did remove every way of avoiding them. Chris Richardson's *Microservices Patterns* makes the aggregate the central building block of a service's business logic, and the reasons follow directly from the four rules above.

**The aggregate is the unit of consistency.** A microservice owns its database, and there are no distributed transactions worth using between services. Therefore the largest thing that can be changed atomically is something inside one service's database, and the one-aggregate-per-transaction rule turns "something" into a precise unit. Every invariant that must hold at commit has to live inside one aggregate, and every rule that spans aggregates, whether in the same service or across services, becomes eventual consistency coordinated by events and sagas (see the `microservices-patterns` skill). A team that has already designed its aggregates by Vernon's rules finds that its cross-service workflows are already shaped as sagas; a team with large aggregates finds that its "service boundaries" cut through transactions.

**The aggregate is the unit of partitioning.** Because an aggregate references others only by identity and is changed alone, it can live anywhere. The aggregate ID becomes the natural partition key: a DynamoDB partition key, a Cosmos DB logical partition, a Kafka message key, a shard key in Vitess or Citus. All commands for one aggregate go to one partition, which gives per-aggregate ordering and lets the system scale horizontally by adding partitions. An aggregate that spans partitions, or a transaction that spans aggregates, defeats this immediately. Decomposition follows the same seams: a service is a set of aggregates from one subdomain (Decompose by Subdomain (see the `microservices-patterns` skill)), and splitting a service never needs to split an aggregate if the aggregates were designed well.

**The aggregate is the unit of event publishing.** Each state change of an aggregate yields domain events, and those events are naturally ordered *per aggregate*: version 7 follows version 6 of `Cargo` ABC123. That ordering is what consumers depend on, and it's cheap to guarantee per aggregate (one stream, one partition key) while being expensive to guarantee globally. With a transactional outbox (see the `microservices-patterns` skill), the aggregate's state change and its events are written in one local transaction. With event sourcing (see the `microservices-patterns` skill), the events *are* the state, and one aggregate equals one stream. Either way, the aggregate boundary sets both the transactional scope of publishing and the ordering guarantee consumers can rely on.

**Consequences for design.**

- Aggregate boundaries are harder to change than service boundaries are, because they define event streams, partition keys, and consumers' ordering assumptions. Invest in them early, through Event Storming and the checklist above.
- Copy data across boundaries deliberately. An `Order` in the ordering service keeps the product name and price it needs as values, because calling the catalog service at read time would couple the two services' availability.
- Queries that span aggregates move to read models built from events (CQRS (see the `microservices-patterns` skill)), since neither a join across services nor a load of many aggregates is acceptable on the command side.
- Optimistic concurrency on the aggregate root replaces locks. Per-aggregate versions also become the deduplication and ordering tokens for consumers (Idempotent Consumer (see the `microservices-patterns` skill)).

The aggregate began in Evans's book as a modeling device for keeping invariants honest. Vernon's rules turned it into a transactional boundary. Distributed systems then made it the unit by which data is stored, partitioned, versioned, and published.

---

[← Back to Overview](00-overview.md)
