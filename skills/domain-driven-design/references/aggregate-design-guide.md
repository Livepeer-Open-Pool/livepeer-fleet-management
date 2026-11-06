# Aggregate Design Guide

Vernon's four aggregate rules turned into a step-by-step procedure, with an aggregate design canvas, concurrency checks and test recipes. Use it in DESIGN mode once a bounded context and its language exist, and in REVIEW or DIAGNOSE mode when you see optimistic-lock failures, huge object graphs, or one use case saving several aggregates.

The four rules (Vernon, *Implementing DDD* ch. 10), each a catalog pattern:

1. [Model True Invariants in Consistency Boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries)
2. [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates)
3. [Reference Other Aggregates by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity)
4. [Use Eventual Consistency Outside the Boundary](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary)

Evans defines the pattern itself ([Aggregates](catalog/05-aggregates.md#aggregates)): root, boundary, local identity inside, only roots retrievable from repositories, invariants hold at commit. Vernon refines it: identity references by default (Evans allowed object references to other roots) and one aggregate modified per transaction.

## Contents

- [Before you start](#before-you-start)
- [Step 1: List and test candidate invariants](#step-1-list-and-test-candidate-invariants)
- [Step 2: Draw the smallest boundary](#step-2-draw-the-smallest-boundary)
- [Step 3: Estimate size and contention](#step-3-estimate-size-and-contention)
- [Step 4: Reference other aggregates by identity](#step-4-reference-other-aggregates-by-identity)
- [Step 5: Move cross-aggregate rules to events](#step-5-move-cross-aggregate-rules-to-events)
- [Step 6: Handle set-wide rules outside the aggregate](#step-6-handle-set-wide-rules-outside-the-aggregate)
- [Step 7: Check concurrency](#step-7-check-concurrency)
- [Step 8: Add factories and repositories](#step-8-add-factories-and-repositories)
- [Step 9: Break the rules only for a stated reason](#step-9-break-the-rules-only-for-a-stated-reason)
- [Aggregate design canvas](#aggregate-design-canvas)
- [Test recipes](#test-recipes)
- [Worked example: warehouse SKU reservation](#worked-example-warehouse-sku-reservation)
- [Recap: the ProjectOvation Product split](#recap-the-projectovation-product-split)

## Before you start

- **Is this CRUD?** If the "aggregate" has no cross-field or cross-object rule, no lifecycle and no behavior, do not design an aggregate. A table and a form, or a thin data-access layer, is honest ([Aggregates pitfalls](catalog/05-aggregates.md#aggregates)).
- **Do you have the language?** Commands and events must be named in the context's ubiquitous language. If the team cannot name the invariants, return to discovery (Event Storming Design Level is a common extension for this).
- **Start from commands, not nouns.** List what users and systems ask the model to do, then the rules each command must respect. Do not start from a class diagram of "what contains what".

## Step 1: List and test candidate invariants

Write every rule the experts state with "always", "never" or "must". Then test each one.

| Question | If yes | If no |
|---|---|---|
| Must this be true at the moment the transaction commits? | Candidate true invariant | Eventual consistency |
| What happens if it is stale for five seconds? (Ask the expert, do not assume) | Real harm (double spend, oversell): true invariant | Usually nothing: eventual |
| Whose job is it? Is the user executing this command responsible for making it consistent? | Transactional, inside one aggregate | Another user's or the system's job: eventual |
| Does it span a whole set of instances (uniqueness, global count)? | Not an aggregate invariant: Step 6 | Continue |
| Is it a "has-a" relationship rather than a rule? | Not an invariant; ignore for boundaries | Continue |

Record the result in a table:

```text
| Rule (in the language)                         | At commit? | Stale-5s harm | Whose job | Verdict          |
|------------------------------------------------|------------|---------------|-----------|------------------|
| <rule>                                         | yes/no     | <harm>        | <role>    | invariant / eventual / set-wide |
```

Pitfall: inventing invariants. "It would be nice if these matched" is not "must always match". Vernon also warns that a use case saying "modify X and Y together" often bundles two steps for two users; question it before growing the boundary.

## Step 2: Draw the smallest boundary

1. For each true invariant, list the objects whose state it reads and writes. If the rule is `c = a + b`, then `a`, `b` and `c` share a boundary.
2. Union the objects for invariants that overlap. That is the minimum boundary.
3. Choose the root: the entity that can check all those invariants and that outsiders refer to.
4. Everything else that "belongs" conceptually but takes part in no invariant goes **outside**, as its own aggregate or as a value copied in.
5. Prefer value objects inside the boundary; internal entities only when a part needs local identity (line 3 of order 1047).
6. Make the root the only door: internal entities not mutable from outside, getters return copies or values, commands follow Tell, Don't Ask (`item.estimateTaskHoursRemaining(taskId, h)`, not `item.task(id).estimate(h)`).
7. Check invariants in the constructor or factory so an invalid aggregate never exists ([Assertions](catalog/08-supple-design.md#assertions)).

Smallness is bounded below by invariants. Splitting below an invariant forces two-aggregate transactions ([Design Small Aggregates pitfalls](catalog/05-aggregates.md#design-small-aggregates)).

## Step 3: Estimate size and contention

Vernon estimates instead of guessing. Do it for every collection inside the boundary.

| Collection | Realistic upper bound (not average) | Element size incl. nested | Total | Grows with time? |
|---|---|---|---|---|
| `<children>` | n | rows/KB | n x size | yes/no |

Then contention:

| Hot command | Concurrent writers to the same instance at peak | Frequency | Expected conflict rate |
|---|---|---|---|
| `<command>` | users/processes | per minute | low/medium/high |

Decision:

| Size | Contention | Action |
|---|---|---|
| Bounded, small | Low | Keep |
| Bounded | High on unrelated parts | Split along the hot path (as Evans did with `HandlingEvent` out of `Cargo`) |
| Unbounded (comments, readings, history, messages) | Any | Move out; reference the parent by ID |
| Small | High on the same invariant | Keep; contention is the invariant doing its job. Consider queueing commands per aggregate |

Signals that the estimate was wrong in production: high version-conflict rate per aggregate type, large load sizes, event streams that need snapshots within a week. Log both.

## Step 4: Reference other aggregates by identity

- Hold typed identity values (`ProductId`, `SprintId`), never object references and never ORM associations (`@ManyToOne`, navigation properties) to another root.
- Primitive IDs (`String productId`) lose type safety; wrap them.
- Resolve other aggregates in the application service (or a domain service) **before** calling the aggregate, and pass them in. The aggregate may read the passed aggregate; it modifies only itself.
- Never inject repositories into aggregates. It hides I/O, breaks reconstitution and invites modifying the looked-up aggregate.
- When an aggregate needs a lookup-based calculation, pass a narrow domain service as a method argument (double dispatch).
- Copy values at the moment they matter (price at order time) instead of reading them live.
- Decide how to handle dangling references: soft delete, cleanup events, or tolerate.
- Read screens that need several aggregates use a read model or a SQL join in a query service, not navigation ([CQRS](catalog/02-architecture.md#cqrs)).

See [Reference Other Aggregates by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity).

## Step 5: Move cross-aggregate rules to events

For every rule marked "eventual" in Step 1:

1. Name the domain event the source aggregate raises, past tense, in the language (`BacklogItemCommitted`), with the IDs and data the subscriber needs ([Domain Events](catalog/07-domain-events.md#domain-events)).
2. Store the event atomically with the aggregate change (event store or transactional outbox). No publish-to-broker inside the transaction, no fire-and-forget after commit ([Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing)).
3. Write a handler that loads the target aggregate and changes it in its **own** transaction.
4. Make the handler idempotent: naturally (`sprint.commit(itemId)` is a no-op if present) or by recording processed event IDs in the same transaction.
5. Handle reordering: compare versions or timestamps to discard stale updates.
6. If the flow has an owner, a deadline, retries or compensation, make it a [Long-Running Process](catalog/02-architecture.md#long-running-processes) with a persistent tracker and timeouts, not a chain of anonymous handlers.
7. Design the UI for the lag: return the new version, show "pending", or poll.
8. Monitor relay and consumer lag, send poison messages to a dead-letter queue or parking lot with an alert and a replay path, and reconcile stranded work; eventual consistency without monitoring becomes permanent inconsistency.

Never let a local subscriber modify a second aggregate inside the publishing transaction. That silently breaks the one-aggregate rule.

## Step 6: Handle set-wide rules outside the aggregate

No single aggregate instance sees the whole set, so uniqueness and cardinality across instances cannot be aggregate invariants.

| Option | Use when | Cost |
|---|---|---|
| Database unique constraint | Same store, simple uniqueness | Rule lives in schema; translate the violation into a domain error |
| Dedicated reservation aggregate owning the namespace (`TenantProductNames`) | Rule must be expressed in the model, or store lacks constraints | That aggregate becomes a contention point; keep it tiny |
| Check, then compensate | Rare collisions are tolerable and correctable | Needs detection and a compensation path |
| Domain service check before create | Low concurrency, plus a constraint as backstop | Race window without the backstop |

For the theory of why cross-object rules race (write skew, phantoms), see the `designing-data-intensive-applications` skill.

## Step 7: Check concurrency

Checklist:

- [ ] A version (optimistic concurrency token) sits on the root: `@Version` (JPA), concurrency token (EF Core), `expectedRevision` (event store), conditional write (DynamoDB, document version field).
- [ ] Changing an internal entity bumps the root's version. In JPA/Hibernate a child-row change does not by default; load the root with `LockModeType.OPTIMISTIC_FORCE_INCREMENT` for commands, or touch a root field on every command.
- [ ] Every command modifies exactly one aggregate instance per transaction, or the exception is documented (Step 9).
- [ ] A unit-of-work interceptor or test asserts at most one root saved per transaction.
- [ ] The conflict response is defined: retry the command (safe only if idempotent), or surface a "changed by someone else" error.
- [ ] For event-sourced aggregates, consider comparing concurrently committed events with the ones you meant to append and appending anyway when they don't conflict (Vernon's appendix technique).
- [ ] A concurrent-save test exists (see recipes).
- [ ] Conflict rate per aggregate type is logged in production.

## Step 8: Add factories and repositories

- **One repository per aggregate type**, returning only roots. No repository for internal entities ([Repositories](catalog/06-factories-and-repositories.md#repositories)).
- Interface in the domain, implementation in infrastructure; intention-revealing finders (`allBacklogItemsCommittedTo`), not a generic `Repository<T, ID>`.
- Pick collection-oriented (ORM, dirty checking) or persistence-oriented (`save` after every change) to match the store; don't fake one on the other.
- `nextIdentity()` on the repository for early, application-generated IDs, so events carry the ID at creation.
- Transactions belong to the application service, never the repository.
- **Factories** when creation needs context or preconditions ([Factories](catalog/06-factories-and-repositories.md#factories)). Prefer factory methods on an existing aggregate (`product.planBacklogItem(...)`) that read the parent without modifying it. Restrict public constructors so callers can't bypass the factory.
- Keep reconstitution (from storage or event replay) separate from creation: no new identity, no creation events, no re-validation of business rules.
- Pick the persistence strategy per [Persistence Strategies for Aggregates](catalog/06-factories-and-repositories.md#persistence-strategies-for-aggregates). Small, identity-referenced aggregates make every strategy workable.

## Step 9: Break the rules only for a stated reason

Vernon lists four situations where modifying more than one aggregate per transaction may be justified. Each is a tradeoff, not a free pass.

| Reason | Acceptable when | Still do |
|---|---|---|
| User interface convenience | Creating a batch of *new* aggregates with no invariant across them | Keep each aggregate valid alone |
| Lack of technical mechanisms | No messaging, workers or timers, and no way to add them | Push for the infrastructure; document the debt |
| Global transactions | Policy or legacy platform mandates XA/2PC | Design boundaries as if the rules held; you lose scalability, not model clarity |
| Query performance | A direct reference or multi-load is required for acceptable reads | Prefer a separate read model first |

Write the reason in the canvas. An undocumented multi-aggregate transaction is a review finding ([review-checklist.md](review-checklist.md)).

## Aggregate design canvas

The canvas format is a community extension (the DDD Crew's Aggregate Design Canvas), adapted here to Vernon's rules. Fill one per aggregate.

```text
AGGREGATE: <Name>                      CONTEXT: <Bounded context>
Description:      <one sentence in the ubiquitous language>
Root:             <entity>   Identity: <TypedId>, generated by <app/db/user/other context>, early|late
Inside boundary:  <value objects>; <internal entities with local identity>

State transitions:
  <State A> --<command>--> <State B>
  ...

Enforced invariants (true at commit):
  I1 <rule>                 test: <test name>
  I2 <rule>                 test: <test name>

Corrective policies (eventual, outside the boundary):
  P1 whenever <event>, then <target aggregate>.<command>   idempotent by <how>; lag tolerated: <duration>

Handled commands:         <command>(<params>) -> events | rejection
Created events:           <EventName>{ids, data subscribers need}
References (by identity): <OtherId> -> <OtherAggregate> (read-only use: yes/no)
Values copied at time of: <value> copied from <aggregate> when <moment>

Size estimate:            <collection> max <n> x <size> = <total>; bounded: yes/no
Throughput / contention:  <hot command> ~<n>/min, <k> concurrent writers per instance
Concurrency:              version on root; child change bumps root: <how>; conflict response: <retry|error>
Set-wide rules handled by: <constraint | reservation aggregate | compensation>
Rule exceptions (Step 9): <none | reason>
Persistence:              <ORM | document | relational+JSON | event-sourced | key-value>
```

## Test recipes

**Given-when-then (state or events).**

```typescript
it("rejects a reservation that exceeds available stock", () => {
  const sku = SkuStock.receive(skuId, warehouseId, qty(10));          // given
  sku.reserve(orderId("o-1"), qty(8));
  expect(() => sku.reserve(orderId("o-2"), qty(3)))                   // when
    .toThrow(InsufficientStock);                                      // then
  expect(sku.pendingEvents()).toContainEqual(
    expect.objectContaining({ type: "StockReserved", orderId: "o-1" }));
});
```

For event-sourced aggregates, phrase it as given(events) / when(command) / then(events or error).

**Concurrent-save test.** Load the same aggregate twice, change both copies, save both, assert the second save fails with a version conflict. Run it once with a change that touches only an internal entity, to catch the ORM child-version trap.

```kotlin
@Test fun `second concurrent save fails on version`() {
    val a = repo.stockOf(skuId); val b = repo.stockOf(skuId)
    a.reserve(OrderId("o-1"), Qty(1)); repo.save(a)
    b.reserve(OrderId("o-2"), Qty(1))
    assertThrows<ConcurrencyConflict> { repo.save(b) }
}
```

**Stateful property test.** Generate random command sequences against the aggregate and assert every invariant after each command (fast-check `fc.commands`, jqwik stateful, Hypothesis `RuleBasedStateMachine`, proptest state machines in Rust). This is the most effective check for invariants.

**Handler idempotency test.** Deliver the same event twice and out of order; assert the target aggregate's state is unchanged by the duplicate.

**One-aggregate-per-transaction test.** Wrap application-service tests in a unit of work that counts saved roots and fails above one.

## Worked example: warehouse SKU reservation

Fictional. An order-fulfillment context. Experts state:

| Rule | At commit? | Stale-5s harm | Whose job | Verdict |
|---|---|---|---|---|
| Reserved quantity never exceeds on-hand quantity for a SKU in a warehouse | Yes | Overselling | The reserving user/process | Invariant |
| An order is "allocated" once all its lines are reserved | No | None; order screen lags | System | Eventual |
| Warehouse dashboard shows total reserved units | No | None | System | Read model |
| A SKU code is unique per catalog | Yes, but across all SKUs | Duplicate listings | Admin | Set-wide: unique constraint |

Boundary: `SkuStock` (root) per SKU per warehouse, holding `onHand: Quantity` and a bounded set of `Reservation` values `{orderId, qty}`. Not `Warehouse` with all SKUs (huge and contended) and not `Order` with stock (wrong invariant owner).

Size: open reservations per SKU per warehouse peak around 500, each tiny; bounded because reservations are released on ship or cancel. Contention: high for best-sellers, but contention here *is* the invariant, so keep it; partition commands by `SkuStock` ID.

References: `Reservation` holds `OrderId`; `Order` holds `SkuId` and copies the unit price at order time.

Events and policies: `StockReserved{skuId, warehouseId, orderId, qty}` -> policy updates `Order` lines in a separate transaction, idempotent by `(orderId, skuId)`. `ReservationFailed` -> order process tries another warehouse or backorders; that multi-step flow with a deadline is a long-running process.

Concurrency: version on `SkuStock`; reservations are values in the root's document or rows that force a root version increment.

## Recap: the ProjectOvation Product split

Vernon's cautionary story ([Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates)):

- **Before:** `Product` contained `BacklogItem`s, `Release`s and `Sprint`s because "they all belong to a product". Two users planning an item and scheduling a release on the same product collided on the product's version, though no rule was broken. Loading a product to add one item loaded thousands of children.
- **Invariant test:** no true invariant tied a product to its items, releases and sprints at commit time.
- **After:** four aggregates, `Product`, `BacklogItem`, `Release`, `Sprint`, each referencing `ProductId`. `Product.planBacklogItem(...)` became a factory method that returns a new `BacklogItem` without modifying the product. `Release` and `Sprint` hold small values (`ScheduledBacklogItem`, `CommittedBacklogItem`) with IDs, not the items.
- **Kept inside:** `Task` stays in `BacklogItem` because "item is done when all tasks have zero hours remaining" is treated as a true invariant, and the estimated size is bounded.
- **Eventual:** `BacklogItemCommitted` updates the sprint in its own transaction.

Related: [Aggregate Design Checklist](catalog/05-aggregates.md#aggregate-design-checklist), [Aggregates and Microservices](catalog/05-aggregates.md#aggregates-and-microservices), [anti-patterns.md](anti-patterns.md), [tradeoffs.md](tradeoffs.md), [strategic-design-guide.md](strategic-design-guide.md). For service-level sagas and outbox detail, see the `microservices-patterns` skill.
