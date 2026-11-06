# Refactoring Toward Deeper Insight and Supple Design

A domain model is never right the first time. The first version of any model captures what the team understood in the first few weeks, and every later feature exposes some place where that understanding was shallow. Evans's Part III (chapters 8–13) covers how a model gets better: how teams notice that a concept is missing, how they promote it into the code, and how they shape the result so that the next change is cheap instead of frightening. The patterns fall into two groups. **Refactoring Toward Deeper Insight**, **Making Implicit Concepts Explicit** and **Specification** are about *discovering* better models. The supple design patterns (**Intention-Revealing Interfaces** through **Declarative Design**) are about *shaping* code so that discovery can keep happening. Vernon's *Implementing Domain-Driven Design* covers this ground only lightly, so this file leans on Evans and on the modern practice that has largely absorbed his ideas: functional domain modeling, immutable value types, type-driven design and property-based testing.

**Patterns in this file:**

- [Refactoring Toward Deeper Insight](#refactoring-toward-deeper-insight)
- [Making Implicit Concepts Explicit](#making-implicit-concepts-explicit)
- [Specification](#specification)
- [Intention-Revealing Interfaces](#intention-revealing-interfaces)
- [Side-Effect-Free Functions](#side-effect-free-functions)
- [Assertions](#assertions)
- [Conceptual Contours](#conceptual-contours)
- [Standalone Classes](#standalone-classes)
- [Closure of Operations](#closure-of-operations)
- [Declarative Design](#declarative-design)
- [Supple Design in Practice Today](#supple-design-in-practice-today)

---

## Refactoring Toward Deeper Insight

> **Intent:** Restructure the model and the code together whenever the team learns something new about the domain, so the software keeps expressing what the business actually means rather than what the team first guessed.
> **Sources:** Evans ch. 8 (Breakthrough) and ch. 13 (Refactoring Toward Deeper Insight), with ch. 11–12 on analysis and design patterns as inputs; Vernon touches it indirectly in ch. 1 and in the ch. 10 aggregate redesign story.

### Problem

Most refactoring in real codebases is technical: extract method, remove duplication, split a god class. That keeps code tidy but leaves the model just as shallow. The symptoms show up in the domain layer:

- Special-case flags accumulate: `if (lender.optedOutOfDrawdown && !fee.isUpfront) ...`. Each new business rule becomes another conditional bolted onto the old model.
- The same calculation is reimplemented in three places, each with slightly different rounding, because no object owns the concept.
- Domain experts use words that appear nowhere in the code, and developers translate in their heads.
- Velocity drops even though the code is "clean" by linter standards. Every feature fights the model.

The team has a model, but it is the model they understood in month one.

### Forces

- Deeper models usually arrive suddenly, as a breakthrough, after a run of small improvements. You cannot schedule them.
- A breakthrough often implies a substantial restructuring, and the moment it appears is rarely convenient. Deadlines are near and the old model "works".
- Refactoring the domain model touches persistence schemas, APIs and integration contracts, not just classes.
- Technical refactoring has tool support and clear smells. Domain refactoring depends on judgment and on access to experts.
- Teams that never refactor toward insight accumulate a model debt that makes every later feature more expensive.

### Solution

Evans distinguishes three levels of refactoring. **Micro-refactorings** (Fowler's catalogue) improve code mechanically. **Design-pattern refactorings** introduce structures such as Strategy or Composite. **Refactoring toward deeper insight** changes the *model*, and it is driven by what the team learns about the domain rather than by code smells. The first two levels support the third. They keep the code malleable enough that a model change is possible when insight arrives.

**The Share Pie breakthrough.** Evans's central story comes from a syndicated-lending system. A **Facility** is a commitment by a group of lenders (a syndicate) to make credit available to a borrower up to a limit. Each lender holds a share of the facility. A **Loan** is money actually drawn down against that facility. The team's early model assumed that each lender's share of a loan simply mirrored its share of the facility, so loan investments were derived from facility shares.

That assumption kept breaking. Lenders could decline to participate in a particular drawdown. Shares of a loan could be traded independently of the facility commitment. Fees and principal repayments were sometimes distributed in proportions that matched neither the facility nor the loan. Each case was handled with a patch, and the patches interacted badly.

After much discussion with the lending experts, the team realized that **shares of the facility and shares of a loan are independent concepts that happen to share a shape**. Both are a distribution of some amount across a set of owners. The team named that shape the **Share Pie**, a value with its own arithmetic: prorate an amount across it, add two pies, subtract one from another, and scale. A payment is distributed by applying a pie, and the pie used for fees can differ from the pie used for principal. Once the Share Pie existed, most of the special cases disappeared, because they had only been ways of expressing "a different distribution" with the wrong vocabulary.

```mermaid
classDiagram
    direction LR
    class Facility_Before {
        limit
        shares: Map~Lender, Percent~
    }
    class Loan_Before {
        amount
        investmentFor(lender) // derived from Facility shares + patches
    }
    Facility_Before <-- Loan_Before

    class Facility { limit; sharePie: SharePie }
    class Loan { sharePie: SharePie; principal }
    class SharePie {
        prorate(amount) Map~Owner, Money~
        plus(SharePie) SharePie
        minus(SharePie) SharePie
    }
    Facility --> SharePie
    Loan --> SharePie
```

```kotlin
@JvmInline value class LenderId(val value: String)

/** A distribution of ownership; a closed algebra over shares. */
data class SharePie(private val shares: Map<LenderId, BigDecimal>) {
    init { require(shares.values.all { it >= BigDecimal.ZERO }) { "negative share" } }

    val total: BigDecimal get() = shares.values.fold(BigDecimal.ZERO, BigDecimal::add)

    fun plus(other: SharePie) = SharePie(
        (shares.keys + other.shares.keys).associateWith {
            (shares[it] ?: BigDecimal.ZERO) + (other.shares[it] ?: BigDecimal.ZERO)
        })

    fun minus(other: SharePie) = SharePie(
        shares.mapValues { (k, v) -> v - (other.shares[k] ?: BigDecimal.ZERO) })

    /** Split an amount in proportion to the shares (rounding handled by a policy in real code). */
    fun prorate(amount: Money): Map<LenderId, Money> =
        shares.mapValues { (_, s) -> amount.times(s.divide(total, MathContext.DECIMAL64)) }
}

// Distributing a payment no longer needs special cases:
val principalSplit = loan.sharePie.prorate(payment.principal)
val feeSplit       = facility.sharePie.prorate(payment.fee)
```

The model became simpler *and* more powerful at once. Evans treats that combination as the signature of a breakthrough. The team still had to decide whether to take on the restructuring under deadline pressure. They took the risk, and the payoff was a design that absorbed later requirements with little resistance.

**Process guidance from ch. 13.** Evans offers practical advice for doing this deliberately:

- **Initiation.** A refactoring toward insight starts when something feels wrong: awkward code, a concept experts mention that the code lacks, a contradiction. Treat these signals as work items, not irritations.
- **Exploration teams.** Get a few developers and one or two experts together for short, focused sessions. Several brief sessions beat one long workshop.
- **Prior art.** Analysis patterns (Fowler's accounting, inventory and quantity patterns, for example) and established formalisms often supply the concept you are groping for. Ch. 11 and ch. 12 show analysis patterns and design patterns such as Strategy (as Policy) and Composite feeding the model.
- **Design for developers.** The refactored model must be easy for the *next* developer to use. Supple design (the rest of this file) is the target shape.
- **Timing.** Do not wait for a perfect justification. If the change makes the model clearly closer to the domain and the code clearer, do it continuously.
- **Crisis as opportunity.** A period of turmoil, where the old model visibly fails, is often the moment just before a breakthrough.

### Evans vs. Vernon

Evans treats this as the engine of DDD. Part III is the bridge between tactical building blocks and strategic design. Vernon assumes it rather than teaching it: *Implementing DDD* is about getting the building blocks right in code. His closest equivalent is the ProjectOvation story in ch. 10, where the team redesigns the large Product aggregate into smaller aggregates (Product, BacklogItem, Release, Sprint) and references them by identity. That redesign was driven by concurrency failures and performance, not by a domain breakthrough. It is a reminder that technical forces can legitimately reshape a model, as long as the new shape still reflects true business invariants. Modern practice adds collaborative discovery formats (Event Storming, Domain Storytelling, Example Mapping) that make breakthroughs more likely and cheaper to reach. Strong test suites and continuous delivery have also made large model changes far less risky than they were in 2003.

### Proper Use Cases

- A lending or billing system where each new product type adds `if` branches to a central calculation. Look for the missing abstraction (a distribution, a schedule, a rate table) that makes the branches into data.
- A shipping system where "rerouting" has been implemented by deleting and recreating cargo records. The team discovers that a route specification and an itinerary are separate concepts and that rerouting means changing only the specification.
- An insurance platform where underwriting rules live in UI validators. Moving them into a model of "coverage" and "exposure" lets the same rules drive quoting, renewal and audit.
- A subscription service whose proration logic differs between upgrades, downgrades and cancellations. Recognizing a single "billing period segment" value usually collapses all three.
- After an Event Storming workshop surfaces hot spots, such as places where experts argued or the sticky notes didn't fit. Those are candidates for exploration sessions.
- During a strangler migration, where the new service gets the deeper model and an anticorruption layer translates to the old one.

### When Not to Use / Pitfalls

- **Refactoring for elegance.** If experts don't recognize the new concept, you have built an abstraction, not insight. The Share Pie worked because lenders already thought in terms of shares.
- **Big-bang rewrites.** Insight should be applied incrementally where possible. Evans's team made a large change, but with the old model still working and with a clear concept in hand.
- **Ignoring data and contracts.** A model change that silently breaks stored events, database rows or published APIs replaces model debt with an outage.
- **Generic or CRUD subdomains.** Don't run exploration sessions on the user-preferences screen. Save the effort for the [Core Domain](11-distillation.md#core-domain).
- **Developer-only "breakthroughs".** Without experts present, a team can talk itself into a model that is internally neat and externally wrong.

### Implementation Notes

- Build a safety net first: characterization or approval tests around the old behavior, then property-based tests on the new value objects (`plus` is associative and commutative, `prorate` conserves the total within rounding).
- Run old and new calculations in parallel (shadow mode) and diff the results before cutting over. This works especially well for financial logic.
- Plan schema migrations with Flyway, Liquibase or EF Core migrations. For event-sourced systems, use upcasters (Axon, Marten and EventStoreDB/Kurrent client patterns) so old events can be read through the new model.
- Use feature flags or branch-by-abstraction so the new model can ship dark.
- Keep the glossary in code: when a concept is renamed, rename it everywhere, including tests, logs and metrics.

### Related Patterns

- [Making Implicit Concepts Explicit](#making-implicit-concepts-explicit) — the technique that produces most of the insight.
- [Knowledge Crunching](01-knowledge-and-language.md#knowledge-crunching) — the ongoing collaboration that feeds breakthroughs.
- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language) — language drift is the leading indicator that a refactoring is due.
- [Value Objects](03-entities-and-value-objects.md#value-objects) — the Share Pie is a value object, and most breakthroughs produce one.
- [Evolving Order](12-large-scale-structure.md#evolving-order) — the same continuous-improvement attitude applied at system scale.
- Strangler Application (see the `microservices-patterns` skill) — how to land a deep model change in a live system.

---

## Making Implicit Concepts Explicit

> **Intent:** Find the domain concepts that are hiding in conditionals, comments, procedures and expert conversations, and give each one a named object, method or policy in the model.
> **Sources:** Evans ch. 9 (the overbooking example appears in ch. 1); Vernon ch. 1 and ch. 8 (domain events as explicit concepts).

### Problem

Implicit concepts are the main reason domain code is hard to read. The rule is in there, but it has no name:

```java
// Somewhere in BookingService
if (voyage.bookedCargoSize() + cargo.size() > voyage.capacity() * 1.1) {
    throw new IllegalStateException("too much");
}
```

That `1.1` is a business policy: the line deliberately overbooks by 10% because some bookings are always cancelled. Nobody reading the code learns that, nobody can find it when sales asks to change it to 15%, and the next developer who adds a booking path will not know to apply it. Multiply this across a codebase and you get a model that technically works but explains nothing.

### Forces

- Experts know many concepts tacitly and rarely volunteer them unprompted.
- Every new class costs something. Promoting every expression into an object yields a cluttered model.
- Constraints and rules are often discovered in code reviews or bug reports, long after the code was written.
- Processes (routing, allocation, pricing) feel like "just algorithms", so developers bury them in services.
- Explicit concepts are easier to test, change and discuss, but only if they match how experts think.

### Solution

Evans lists several ways to dig implicit concepts out.

**Listen to language.** When experts use a word repeatedly that has no counterpart in the code, that is a missing concept. In Evans's shipping example, users kept talking about the cargo's *itinerary*, while the code only had a routing service that wrote rows of legs into a table. Introducing an `Itinerary` object (a value made of `Leg`s) gave the team a place for behavior such as "is this itinerary expected to arrive in time?", and made conversations with users line up with the code.

**Scrutinize awkwardness.** The hardest-to-explain part of the code is usually where the model is weakest. Evans tells of a team whose interest calculation had become a tangle. Only after asking an expert, and then reading up on the accounting, did they find the concept of an accrual schedule, which reorganized the code around how accountants actually think about interest and fees.

**Contemplate contradictions.** Two experts who disagree are often describing two legitimate perspectives on the same thing. Resolving the contradiction can reveal a concept (or a [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context) boundary) that neither stated.

**Read the book.** Many domains have textbooks, standards and regulations. Accounting, logistics, insurance and telecom all have established concepts that a team can borrow rather than reinvent.

**Try, try again.** Expect several attempts. The first explicit model of a concept is often wrong in useful ways.

Evans then names three kinds of concept that are especially easy to leave implicit:

**Explicit constraints.** A constraint buried in a method body should be pulled out into its own named method, or its own object when it grows. His small example is a bucket with a capacity: rather than inlining the check in `pourIn`, the code calls a named `capacityExceeded`-style predicate. When the constraint has its own rules, data or collaborators, it deserves its own object.

**Processes as domain objects.** If experts talk about a process (routing, allocation, settlement), the process can be an explicit object, often a [Domain Service](04-services-and-modules.md#domain-services) or a Strategy. The test is whether the experts care about the choice of process. If they talk about "fastest route" versus "cheapest route", the routing policy belongs in the model.

**Specification.** A predicate that answers "does this object meet the criteria?" can become an explicit object. It has its own [section below](#specification).

**The overbooking policy.** Applying this to the voyage example:

```java
public interface OverbookingPolicy {
    boolean isAllowed(Cargo cargo, Voyage voyage);
}

/** Sales routinely overbooks by a configurable margin because of no-shows. */
public final class PercentageOverbookingPolicy implements OverbookingPolicy {
    private final BigDecimal allowedRatio;          // e.g. 1.10

    public PercentageOverbookingPolicy(BigDecimal allowedRatio) {
        if (allowedRatio.compareTo(BigDecimal.ONE) < 0)
            throw new IllegalArgumentException("ratio must be >= 1");
        this.allowedRatio = allowedRatio;
    }

    @Override public boolean isAllowed(Cargo cargo, Voyage voyage) {
        var maxBooking = voyage.capacity().multiply(allowedRatio);
        return voyage.bookedCargoSize().add(cargo.size()).compareTo(maxBooking) <= 0;
    }
}

public final class Voyage {
    public Booking book(Cargo cargo, OverbookingPolicy policy) {
        if (!policy.isAllowed(cargo, this)) throw new VoyageFullException(id, cargo.trackingId());
        // ...
    }
}
```

The behavior is unchanged, but now the rule has a name experts recognize, a single home, a test of its own, and a natural place for variants (per-trade-lane margins, no overbooking for refrigerated containers). Evans uses this as an example of making a business rule a first-class part of the model and thus of the Ubiquitous Language.

### Evans vs. Vernon

Evans treats this as a core discovery skill. Vernon doesn't have a chapter on it, but his treatment of [Domain Events](07-domain-events.md#domain-events) is the same idea applied to time. When experts say "when a backlog item is committed to a sprint...", that is an implicit event, and Vernon makes `BacklogItemCommitted` explicit. Modern Event Storming makes this systematic. Its *policy* sticky ("whenever X happens, then do Y") is exactly Evans's explicit policy object. Its *hot spot* sticky marks the awkwardness and contradictions Evans tells you to scrutinize.

### Proper Use Cases

- Magic numbers or thresholds in business code (`* 1.1`, `> 30 days`, `>= 3 attempts`). Each is almost always a named policy.
- Long `if/else` chains choosing between business behaviors (pricing tiers, shipping methods). Make the choice an explicit Strategy/Policy that experts can name.
- Comments that explain *why* code does something ("// legal requires a 14-day cooling-off"). The comment is the concept trying to get out.
- Domain experts consistently using a noun that has no class: "itinerary", "accrual schedule", "exposure", "allotment".
- Bug reports that say "the system should have known that..." usually point to a constraint nobody modeled.
- Processes that experts compare or tune ("the allocation algorithm", "the dunning sequence") deserve explicit objects so alternatives can coexist.

### When Not to Use / Pitfalls

- **Concept explosion.** Not every boolean expression is a domain concept. If experts would shrug at the name, inline it.
- **Policies with no variation and no expert interest.** An interface with one implementation forever is ceremony. A named private method may be enough.
- **Implicit concepts made explicit only in documents.** A wiki glossary that the code ignores is a Ubiquitous Language that exists only on paper.
- **Pulling infrastructure into the model.** "Retry policy" for HTTP calls is not a domain policy unless the business genuinely defines it.
- **Hiding the policy behind configuration.** Moving `1.1` into a YAML file doesn't make it explicit. It moves it somewhere even harder to find. Name the concept in code and configure only its parameter.

### Implementation Notes

- In Java/Kotlin, policies are interfaces or sealed hierarchies. In TypeScript, a function type or discriminated union of policy kinds works well. Inject policies through constructors or pass them as method arguments (double dispatch), not via service locators.
- Parameterized policies (ratios, durations) should take value objects (`Percentage`, `Duration`), not raw primitives.
- Test each policy directly with table-driven tests. They are usually pure, so tests are fast and need no mocks.
- When a policy changes over time (rates, thresholds), consider a [Knowledge Level](12-large-scale-structure.md#knowledge-level) arrangement where policy instances are data with effective dates.

### Related Patterns

- [Specification](#specification) — the most common shape for an explicit constraint.
- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language) — listening to it is the primary discovery technique.
- [Domain Services](04-services-and-modules.md#domain-services) — where explicit processes often land.
- [Domain Events](07-domain-events.md#domain-events) — making implicit "when this happens" concepts explicit.
- [Refactoring Toward Deeper Insight](#refactoring-toward-deeper-insight) — explicit concepts accumulate into breakthroughs.

---

## Specification

> **Intent:** Represent a business predicate as an explicit value object that can say whether a candidate satisfies it, so the same rule can drive validation, selection from a collection or database, and building new objects to order.
> **Sources:** Evans ch. 9 and ch. 10 (with Fowler and Evans's earlier specification paper); Vernon ch. 5 (validation discussion); DDD Reference.

### Problem

Business rules about *which* objects qualify are scattered everywhere. The rule "cargo is misrouted if its itinerary doesn't get it from the specified origin to the specified destination before the deadline" appears in the tracking UI, in a nightly report query, in the rerouting screen and in the routing algorithm's input. Each copy drifts. The SQL version forgets the deadline. The UI version handles time zones differently. Nobody can say which one is authoritative, and the rule is invisible in the domain model even though experts talk about it constantly.

### Forces

- Rules need to run in memory (validating one object) and in the database (selecting thousands).
- Rules combine: "hazardous *and* bound for a port that restricts hazardous goods *but not* already cleared".
- Putting predicates on the entity (`cargo.isMisrouted()`) couples the entity to rules that belong to other use cases.
- Putting predicates in repositories (`findMisroutedCargo()`) hides business rules in infrastructure.
- Generality costs: a full specification framework with SQL translation is a lot of machinery.

### Solution

A **Specification** is a value object with one central operation, `isSatisfiedBy(candidate): Boolean`. It states a constraint about another object without that object needing to know about it. Evans identifies three uses.

**1. Validation.** Does this object meet the criteria? In the cargo system, a `RouteSpecification` (origin, destination, arrival deadline) checks whether an `Itinerary` satisfies it. A cargo is misrouted exactly when its itinerary does not satisfy its route specification.

```kotlin
data class RouteSpecification(
    val origin: UnLocode,
    val destination: UnLocode,
    val arrivalDeadline: Instant,
) : Specification<Itinerary> {
    init { require(origin != destination) { "origin and destination must differ" } }

    override fun isSatisfiedBy(candidate: Itinerary): Boolean =
        candidate.initialDepartureLocation == origin &&
        candidate.finalArrivalLocation == destination &&
        candidate.finalArrivalDate <= arrivalDeadline
}

class Cargo(val trackingId: TrackingId, routeSpec: RouteSpecification) {
    var routeSpecification = routeSpec; private set
    var itinerary: Itinerary? = null; private set

    fun isMisrouted(): Boolean = itinerary?.let { !routeSpecification.isSatisfiedBy(it) } ?: false
    fun specifyNewRoute(spec: RouteSpecification) { routeSpecification = spec }
    fun assignToRoute(it: Itinerary) { itinerary = it }
}
```

Rerouting is now simple to express: the customer changes the *specification*, the existing itinerary stops satisfying it, and the cargo becomes misrouted until a new itinerary is assigned. This is how the open-source DDD Sample models it.

**2. Selection (querying).** Which objects in a collection meet the criteria? A repository can accept a specification and return matching objects. In memory this is just a filter. At scale it must become a query.

**3. Building to order.** Create or configure something that will satisfy the criteria. The `RoutingService` takes a `RouteSpecification` and returns candidate itineraries that satisfy it. The specification is the *request*, and the generator is free to use any algorithm, so long as its output passes `isSatisfiedBy`. That gives a clean contract between the domain and a complex (often external) optimizer, and a built-in test oracle.

```kotlin
interface RoutingService {
    /** Every returned itinerary must satisfy the given specification. */
    fun fetchRoutesForSpecification(spec: RouteSpecification): List<Itinerary>
}
```

**Container packing.** Evans's richer building-to-order example concerns packing chemicals into containers. Some chemicals need a container with particular features (armored for explosives, ventilated for certain volatiles), and some cannot share a container with others. Each chemical carries a container specification. A packer *builds* an assignment of chemicals to containers, and each container's contents can be *validated* against those specifications. The same specification objects serve both roles. Evans's practical point is that the team can ship a simple, brute-force packer first, because correctness is defined by the specifications rather than by the algorithm. A smarter optimizer can replace it later without touching the rules. In the cargo setting, the same idea appears when hazardous cargo carries a `ContainerSpecification` and the stowage planner must produce a container plan that satisfies all of them.

**Composite specifications.** Specifications combine with `and`, `or` and `not`, which return specifications. This is an instance of [Closure of Operations](#closure-of-operations).

```typescript
export interface Specification<T> {
  isSatisfiedBy(candidate: T): boolean;
  and(other: Specification<T>): Specification<T>;
  or(other: Specification<T>): Specification<T>;
  not(): Specification<T>;
}

export abstract class CompositeSpecification<T> implements Specification<T> {
  abstract isSatisfiedBy(candidate: T): boolean;
  and(o: Specification<T>): Specification<T> { return new AndSpec(this, o); }
  or(o: Specification<T>): Specification<T>  { return new OrSpec(this, o); }
  not(): Specification<T>                    { return new NotSpec(this); }
}

class AndSpec<T> extends CompositeSpecification<T> {
  constructor(private a: Specification<T>, private b: Specification<T>) { super(); }
  isSatisfiedBy(c: T) { return this.a.isSatisfiedBy(c) && this.b.isSatisfiedBy(c); }
}
// OrSpec and NotSpec are analogous.

const needsCustomsHold =
  new IsHazardous()
    .and(new DestinationRestrictsHazmat(portRules))
    .and(new HasCustomsClearance().not());
```

Evans also discusses **subsumption**: whether one specification is strictly more demanding than another (a deadline of 1 March subsumes one of 15 March). It is useful when deciding whether a change to requirements invalidates existing work, but it is hard to implement in general, so most teams implement it only for specific specification types.

**Translating to SQL or ORM queries.** In-memory filtering doesn't scale to millions of rows. There are three common approaches:

1. **Double dispatch to the repository.** The specification calls a repository method that knows the SQL: `spec.satisfyingElementsFrom(repo)`. The rule's *meaning* stays in the domain, while the query detail stays in infrastructure. This is the approach Evans sketches.
2. **Specification as an expression tree.** The specification exposes a structure (an AST or LINQ `Expression<Func<T,bool>>`) that the ORM translates. Ardalis.Specification for EF Core and Spring Data JPA's `Specification<T>` work this way.
3. **Separate read-side queries.** In a [CQRS](02-architecture.md#cqrs) design, selection often moves to a read model, and the domain specification is used only for validation and building to order.

```java
// Spring Data JPA: the domain names the rule; the criteria API renders it.
public final class CargoSpecs {
    public static Specification<CargoEntity> misroutedAsOf(Instant now) {
        return (root, query, cb) -> cb.or(
            cb.notEqual(root.get("itinerary").get("finalArrival"), root.get("routeSpec").get("destination")),
            cb.greaterThan(root.get("itinerary").get("finalArrivalDate"), root.get("routeSpec").get("arrivalDeadline")));
    }
}
List<CargoEntity> misrouted = cargoJpaRepository.findAll(CargoSpecs.misroutedAsOf(clock.instant()));
```

The catch is that the in-memory rule and the SQL rule are now two implementations. Keep them side by side and test them against each other with the same fixtures.

### Evans vs. Vernon

Evans introduced Specification to most of the industry and gives it extended treatment, including the three uses and the packing example. Vernon mentions it more briefly, mainly as one option for validating whole objects or object compositions (alongside separate validator classes) in his discussion of entity validation. He does not build an extended example. Modern practice has split the pattern. In functional languages a specification is just a predicate `(T) => boolean`, and `and/or/not` are higher-order functions. That is concise, but it is opaque, so it can't be translated to SQL. When translation matters, teams use *specifications as data* (an AST or expression tree), which is what the ORM libraries provide. Many teams have also moved bulk selection to CQRS read models and kept specifications for validation and generation.

### Proper Use Cases

- **Cargo routing:** `RouteSpecification` validates the current itinerary, drives the misrouted-cargo report, and is the input to the routing engine.
- **Eligibility rules** in lending or insurance ("applicant qualifies for product X"), where the same rule must run on a single application and in a marketing selection query.
- **Hazardous-goods stowage:** container and compatibility specifications validate a packing plan and constrain a packer that generates one.
- **Search and filtering UIs** where users compose criteria. Composite specifications map naturally onto filter builders and translate to ORM queries.
- **SaaSOvation ProjectOvation:** "backlog items that are committed to a sprint but not yet scheduled for a release", used both in a planning-board query and to validate a release-scheduling command.
- **Acceptance contracts for external engines:** a pricing or scheduling optimizer you don't own returns results that you validate against the specification that requested them.

### When Not to Use / Pitfalls

- **Specification frameworks for one-off rules.** A single private predicate doesn't need a class hierarchy.
- **Leaking persistence into the domain.** A specification that takes a `CriteriaBuilder` is an infrastructure object with a domain name. Keep the translation outside the domain package.
- **Divergent twins.** In-memory and SQL versions that drift apart are worse than one version. Test both with shared fixtures.
- **Generic repositories that accept any specification.** `findAll(Specification<T>)` everywhere turns the repository into a query language and undermines aggregate-focused [Repositories](06-factories-and-repositories.md#repositories). Expose named finders that take specific specifications.
- **Unbounded composition.** Deep `and/or` trees built at runtime by users can produce queries the database can't optimize. Constrain what's composable.

### Implementation Notes

- **Java/Spring:** `JpaSpecificationExecutor` plus static factory methods per rule. Keep domain specifications (pure `isSatisfiedBy`) separate from JPA specifications, or generate the JPA version from a small AST.
- **.NET:** Ardalis.Specification or LINQ expression trees. `Expression<Func<T,bool>>` can be compiled for in-memory use and translated by EF Core, giving one source for both.
- **TypeScript:** predicates as functions for in-memory use. For queries, a discriminated-union AST rendered to Prisma `where` objects, Drizzle conditions or Kysely expressions.
- **Kotlin:** `infix fun and(...)` and `operator fun not()` make composite specifications read naturally.
- **Testing:** property-based tests are ideal. Generate itineraries and route specifications and assert that everything `RoutingService` returns satisfies its input, and that `a.and(b)` holds exactly when both do.

### Related Patterns

- [Making Implicit Concepts Explicit](#making-implicit-concepts-explicit) — specification is the canonical explicit constraint.
- [Closure of Operations](#closure-of-operations) — `and/or/not` return specifications.
- [Declarative Design](#declarative-design) — composite specifications are Evans's main example of a declarative style.
- [Repositories](06-factories-and-repositories.md#repositories) — the place selection specifications are evaluated.
- [Value Objects](03-entities-and-value-objects.md#value-objects) — specifications are immutable values.
- [CQRS](02-architecture.md#cqrs) — the alternative home for complex selection.

---

## Intention-Revealing Interfaces

> **Intent:** Name classes and operations for their effect and purpose in domain terms, so a client can use them without reading the implementation.
> **Sources:** Evans ch. 10; Vernon ch. 5 and ch. 6 (behavior-rich entities and values instead of setters).

### Problem

If a developer has to read an implementation to use a component, encapsulation has failed. They end up depending on details. When the name of a method describes *how* it works (`recalcFlagsAndPersist`) or nothing at all (`process`, `handle`, `update`), every caller has to open it. When behavior is exposed only as setters (`setStatus`, `setSprintId`), every caller has to know the correct sequence of mutations, and the domain's verbs vanish. New team members misuse the API, and the combined effect of many small misunderstandings is a model that nobody trusts.

### Forces

- Good names require understanding the domain. Bad names are often a sign the concept isn't clear yet.
- Frameworks (JPA, serializers, form binders) push toward getters/setters and no-arg constructors.
- Names that are too abstract (`execute`) hide intent. Names that are too concrete expose implementation.
- Interfaces are read far more often than they are written.

### Solution

Evans's rule: name classes and operations to describe their **effect and purpose**, without reference to the means by which they do it. Use the Ubiquitous Language. Write a test for the behavior *before* implementing it, which forces you to design the interface from the client's point of view.

His example is a paint-store application. An early `Paint` class had a method named `paint(Paint)` and fields for volume and pigment components. Reading the code, you could not tell whether `paint(p)` painted something, returned a mix, or changed the receiver. Talking with the domain expert revealed that the operation was *mixing in* another paint. Renaming it to `mixIn(Paint)` made the effect obvious, and the conversation also surfaced the expert's mental model, which later drove deeper refactorings (see [Side-Effect-Free Functions](#side-effect-free-functions) and [Assertions](#assertions)).

In the cargo model, compare:

```kotlin
// Implementation-revealing
cargo.setDestination(newDest)
cargo.setArrivalDeadline(newDeadline)
cargo.setItinerary(null)
cargo.setRoutingStatus(RoutingStatus.MISROUTED)

// Intention-revealing
cargo.specifyNewRoute(RouteSpecification(cargo.origin, newDest, newDeadline))
```

`specifyNewRoute` tells the reader what happened in business terms, and it lets the aggregate derive routing status itself, so callers can't set it inconsistently.

Vernon pushes the same idea hard in SaaSOvation. A `BacklogItem` does not expose `setSprintId` and `setStatus`. It exposes `commitTo(sprint)`, which checks that the item is scheduled for a release, uncommits it from any previous sprint, records the new sprint, and emits a `BacklogItemCommitted` event. A `Tenant` offers `activate()`, `deactivate()` and `registerUser(...)` rather than a mutable flag. A `User` changes its password through `changePassword(current, new)`, which encodes the rule that you must know the current one.

```java
public class BacklogItem {
    public void commitTo(Sprint sprint) {
        assertArgumentNotNull(sprint, "Sprint must not be null.");
        assertArgumentEquals(sprint.tenantId(), tenantId(), "Sprint must be of same tenant.");
        assertArgumentEquals(sprint.productId(), productId(), "Sprint must be of same product.");
        if (!isScheduledForRelease()) throw new IllegalStateException("Must be scheduled for release to commit to sprint.");
        if (isCommittedToSprint() && !sprint.sprintId().equals(sprintId())) uncommitFromSprint();
        elevateStatusWith(BacklogItemStatus.COMMITTED);
        this.sprintId = sprint.sprintId();
        DomainEventPublisher.instance().publish(new BacklogItemCommitted(tenantId(), backlogItemId(), sprintId()));
    }
}
```

Intention-revealing names apply to types as well as methods. `RouteSpecification`, `Itinerary` and `HandlingEvent` tell you what they are. `CargoData`, `RouteHelper` and `ShipmentManager` do not.

### Evans vs. Vernon

They agree completely. Evans frames it as a supple design principle. Vernon makes it concrete as "no anemic setters": entities expose commands named after domain operations, with self-encapsulated, guarded state. Modern practice extends the principle across the stack. CQRS commands (`AssignCargoToRoute`), event names in the past tense (`CargoMisrouted`), and HTTP APIs designed around tasks rather than resources-with-PATCH all apply the same rule outside the domain layer.

### Proper Use Cases

- Replacing setter sequences in aggregates with domain commands (`commitTo`, `specifyNewRoute`, `scheduleFor(release)`).
- Naming value-object operations after domain verbs (`mixIn`, `prorate`, `extendDeadlineBy`) rather than generic ones (`apply`, `update`).
- Designing an application-service API from user tasks ("reschedule delivery") instead of mirroring tables.
- Writing a test first for a new behavior and using the test's readability to settle the name.
- Renaming legacy methods such as `process()` when you finally understand what they do. This is a cheap and very effective refactoring toward insight.

### When Not to Use / Pitfalls

- **Ceremonial verbs on CRUD data.** A user's preferred display name really is just set. Inventing `rebrandDisplayIdentity()` is noise.
- **Names that lie.** A method called `calculateTotal` that also saves to the database is worse than a vague name. Combine this pattern with [Side-Effect-Free Functions](#side-effect-free-functions).
- **Names in a language experts don't use.** Developers' jargon is not intention-revealing to the business.
- **Keeping setters "for the ORM" as public methods.** Use field access or protected/package-private setters so the public interface stays clean.

### Implementation Notes

- **JPA/Hibernate:** use field access (`@Access(AccessType.FIELD)`) and a protected no-arg constructor, so public setters are unnecessary. **EF Core:** map private fields or private setters, and use owned types for values.
- **Kotlin:** `var x: T; private set` exposes reads without writes. **TypeScript:** `private`/`#private` fields with `readonly` getters.
- Enforce the convention with ArchUnit or Konsist rules (for example, no public setters in the `domain` package).
- Read your tests aloud. If a test reads like a business scenario, the interface reveals intent.

### Related Patterns

- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language) — the source of the names.
- [Side-Effect-Free Functions](#side-effect-free-functions) — names can only be trusted if hidden effects are absent.
- [Assertions](#assertions) — make the remaining effects explicit.
- [Entities](03-entities-and-value-objects.md#entities) — where command-style methods replace setters.
- [Application Services](04-services-and-modules.md#application-services) — the outermost intention-revealing API.

---

## Side-Effect-Free Functions

> **Intent:** Put as much domain logic as possible into operations that return results without changing observable state, and keep the few state-changing commands simple and separate.
> **Sources:** Evans ch. 10; Vernon ch. 6 (side-effect-free behavior on value objects).

### Problem

When an operation both computes something and changes state, every caller has to reason about what it does to the world. Calls can't be safely reordered, repeated or combined. Developers stop trusting any method whose body they haven't read, so they read everything, and the cognitive load grows with the codebase. Testing needs elaborate setup and then inspection of state after the fact. Concurrency bugs appear because a "getter" mutated a cache.

### Forces

- Domains genuinely involve change. Cargo gets handled, money moves.
- Objects that mutate in place are familiar and can be cheaper in memory.
- Pure functions are easy to test, compose and reason about, but they need somewhere to put their results.
- Complex calculations are where bugs hide, and they are also usually the logic that has no inherent need to mutate anything.

### Solution

Evans separates operations into **commands** (modify state) and **queries/functions** (return values, change nothing), following Bertrand Meyer's command-query separation. Then he goes further:

1. Segregate complex logic into functions.
2. Keep commands very simple, so they don't return domain information and their effect is easy to describe.
3. Move complex logic into [Value Objects](03-entities-and-value-objects.md#value-objects) where possible, because immutable values can only have side-effect-free operations.

**The paint-mixing example.** Continuing the paint store: `Paint.mixIn(Paint other)` changed the receiver's volume and its pigment components, applying a color-mixing calculation inline. Evans observes that the color calculation is the complex part and does not need to mutate anything. He extracts a value object, `PigmentColor`, with a function that returns a *new* color given another color and a ratio. `Paint` keeps the simple command (adding volume) and delegates the hard part to the value:

```kotlin
/** Immutable; standalone; all operations are side-effect-free. */
data class PigmentColor(val red: Int, val yellow: Int, val blue: Int) {
    init { require(listOf(red, yellow, blue).all { it in 0..255 }) }

    fun mixedWith(other: PigmentColor, ratio: Double): PigmentColor {
        require(ratio in 0.0..1.0)
        fun blend(a: Int, b: Int) = (a * (1 - ratio) + b * ratio).roundToInt()
        return PigmentColor(blend(red, other.red), blend(yellow, other.yellow), blend(blue, other.blue))
    }
}

class Paint(volume: Double, color: PigmentColor) {
    var volume = volume; private set
    var color = color; private set

    /** Command: simple effect, no return value. */
    fun mixIn(other: Paint) {
        val ratio = other.volume / (volume + other.volume)
        color = color.mixedWith(other.color, ratio)   // the complex logic is a pure function
        volume += other.volume
    }
}
```

The color rules can now be tested exhaustively without constructing paint cans, and the command is short enough to read at a glance.

**In the cargo model.** The DDD Sample shows this clearly. Rather than having the `Cargo` mutate a dozen status fields as each `HandlingEvent` arrives, it derives a `Delivery` value from three inputs:

```kotlin
data class Delivery(
    val transportStatus: TransportStatus,
    val lastKnownLocation: Location?,
    val isMisdirected: Boolean,
    val eta: Instant?,
    val nextExpectedActivity: HandlingActivity?,
) {
    companion object {
        /** Pure: the same inputs always give the same delivery snapshot. */
        fun derivedFrom(spec: RouteSpecification, itinerary: Itinerary?, history: HandlingHistory): Delivery { /* ... */ }
    }
}

class Cargo /* ... */ {
    fun deriveDeliveryProgress(history: HandlingHistory) {
        delivery = Delivery.derivedFrom(routeSpecification, itinerary, history)  // the only mutation
    }
}
```

All the interesting rules (misdirection, ETA, the next expected activity) live in a pure function that can be tested with plain values.

### Evans vs. Vernon

Evans introduced the idea to the DDD vocabulary. Vernon applies it chiefly to value objects, which in his treatment should be immutable, with operations returning new instances. He also discusses the practical tension with ORMs (embedded values, and the occasional need to persist values as their own rows). Modern practice has taken this furthest. In Wlaschin's *Domain Modeling Made Functional*, almost the whole domain is pure functions over immutable types, and side effects are pushed to the edges of a workflow. Gary Bernhardt's "functional core, imperative shell" names the architecture that results. Even mainstream OO stacks now default to immutable records.

### Proper Use Cases

- Pricing, tax, interest and fee calculations: pure functions over money and rate values.
- Deriving status or projections (delivery progress, account standing) from a history, rather than mutating flags incrementally.
- Rule evaluation (specifications, policies) that must be callable repeatedly from UI previews and from commands.
- "What-if" features, such as quote previews and route simulations, which become trivial when the calculation doesn't mutate the aggregate.
- Event-sourced aggregates, where `apply(state, event) -> state` is a pure function by design.

### When Not to Use / Pitfalls

- **Large mutable collections copied on every change.** Naive immutability over a 100k-element list is slow. Use persistent data structures or confine mutation inside an aggregate.
- **Pure in name only.** A "function" that reads the clock or a random generator isn't pure. Pass `Clock`/time values in.
- **Commands that return computed domain data.** These blur the separation. Return identifiers or nothing, and query separately (allowing pragmatic exceptions such as returning a created ID).
- **Forcing everything into values.** Entities with identity and lifecycle still exist. The goal is to move *logic* into functions, not to abolish state.

### Implementation Notes

- Java records, Kotlin `data class` and `@JvmInline value class`, C# `record`/`record struct`, and TypeScript `readonly` types with `as const` all make values the default.
- Inject `java.time.Clock`/`TimeProvider` (.NET 8+) instead of calling `now()` inside domain logic.
- Pure functions are where property-based testing shines (jqwik, Kotest property, FsCheck, fast-check, Hypothesis): mixing a color with itself at any ratio returns the same color; a ratio of 0 returns the original.
- For EF Core, use owned types or complex types (EF Core 8+) for values. In JPA, use `@Embeddable` (records are supported as embeddables in recent Hibernate versions).

### Related Patterns

- [Value Objects](03-entities-and-value-objects.md#value-objects) — the natural home for side-effect-free logic.
- [Intention-Revealing Interfaces](#intention-revealing-interfaces) — names can be trusted when there are no hidden effects.
- [Assertions](#assertions) — describe the effects of the commands that remain.
- [Standalone Classes](#standalone-classes) — pure values with no dependencies are the simplest units to understand.
- [Event Sourcing](07-domain-events.md#event-sourcing) — state as a pure fold over events.

---

## Assertions

> **Intent:** State the post-conditions of operations and the invariants of classes and aggregates explicitly, in code or in tests, so developers know what an operation guarantees without tracing its implementation.
> **Sources:** Evans ch. 10; Vernon ch. 5 and ch. 10 (guard methods and aggregate invariants); builds on Meyer's Design by Contract.

### Problem

Side-effect-free functions cover the calculations, but commands still change state, and a command's effects can be subtle. After `paint.mixIn(other)`, what happened to `other`? Is it emptied? Unchanged? Partly consumed? If the answer isn't stated, developers guess, and different developers guess differently. Invariants such as "a backlog item committed to a sprint is always scheduled for a release" exist only in the heads of the original authors, so later code violates them without anyone noticing until production data is corrupt.

### Forces

- Most mainstream languages have weak or no built-in contract support.
- Runtime checks cost something, and checks disabled in production (Java `assert`) give false confidence.
- Tests can express assertions but sit away from the code they describe.
- Over-asserting clutters code and duplicates the type system's job.

### Solution

Evans asks you to state:

- **Post-conditions:** what is guaranteed to be true after an operation.
- **Invariants:** what is always true of an object or aggregate between operations.

He draws on **Design by Contract** (Bertrand Meyer and Eiffel), where pre-conditions, post-conditions and invariants are part of an operation's declared interface. Since most languages lack that, Evans recommends writing them as automated unit tests and in documentation, and above all choosing models whose concepts make the assertions easy to understand.

The paint example shows that last point. Stating the post-condition of `mixIn` exposed a problem. After mixing, the receiver's volume increased by the other paint's volume, but the other paint was left untouched, so total paint in the system had doubled. That violates the obvious physical invariant. Rather than patching it, the team went back to the expert and found a better model. **Stock paints** are the base colors that are poured. A **mixed paint** is a recipe of stock paints in given volumes, whose color is computed from its constituents. Mixing adds a constituent to the mixed paint and doesn't touch the stock paint's own state. Assertions about volume and color then became simple and true. The assertion exposed a modeling flaw, and fixing the model made the assertions natural.

**Making assertions executable.** In code, the practical toolkit is:

```kotlin
class Itinerary(legs: List<Leg>) {
    val legs: List<Leg> = legs.toList()

    init {
        // Invariants: non-empty and continuous
        require(legs.isNotEmpty()) { "itinerary must have at least one leg" }
        require(legs.zipWithNext().all { (a, b) -> a.unloadLocation == b.loadLocation }) {
            "legs must connect: each leg starts where the previous one ends"
        }
    }
}

class Cargo /* ... */ {
    fun assignToRoute(itinerary: Itinerary) {
        this.itinerary = itinerary
        deriveDeliveryProgress(history)
        // Post-condition: routing status agrees with the route specification
        val expected = if (routeSpecification.isSatisfiedBy(itinerary)) ROUTED else MISROUTED
        check(delivery.routingStatus == expected) { "routing status out of sync with route specification" }
    }
}
```

Use constructor checks for invariants on values (`require`, Java record compact constructors, C# `init` guards). Use guard checks at the start of commands for pre-conditions. Use unit and property tests for post-conditions too expensive to check at runtime. Vernon's sample code collects common guards into a base class (an `AssertionConcern` with methods such as `assertArgumentNotNull`, `assertArgumentLength`, `assertStateTrue`), which entities and values use in their self-encapsulating setters.

Aggregate invariants deserve special attention. The [consistency boundary](05-aggregates.md#model-true-invariants-in-consistency-boundaries) exists precisely to make certain invariants true at the end of every transaction. Those invariants should be named and tested, not implied.

### Evans vs. Vernon

Evans treats assertions conceptually and stresses that a good model makes them easy to state. Vernon makes them mechanical: guard methods in every setter, self-validating value constructors, and aggregates designed around their true invariants. Modern practice has largely moved assertions *into types*. "Making illegal states unrepresentable" (Yaron Minsky's phrase, popularized in DDD by Wlaschin) replaces a runtime check such as "legs must be non-empty" with a `NonEmptyList<Leg>` type. "Parse, don't validate" (Alexis King) replaces repeated checks with one constructor that produces a type which *carries* the guarantee. Post-conditions that types can't express are increasingly stated as property-based tests, which are executable specifications in all but name.

### Proper Use Cases

- Value objects with structural invariants: an `Itinerary` whose legs connect, a `DateRange` whose start precedes its end, a `SharePie` whose shares are non-negative.
- Aggregate invariants: a `Sprint`'s committed items all belong to its product, and a `Voyage`'s bookings never exceed capacity under the overbooking policy.
- Commands whose effects on arguments are non-obvious, such as `mixIn`, transfers between accounts, or merging duplicate customers. State what happens to each participant.
- Conservation properties in financial code: a prorated total equals the original amount within a defined rounding rule.
- Contracts with external engines: every itinerary returned by routing satisfies the requesting specification.

### When Not to Use / Pitfalls

- **Assertions disabled in production.** Java's `assert` is off by default. Domain invariants should use always-on checks or types.
- **Validation sprinkled everywhere.** Checking the same invariant in the controller, service and entity means none of them owns it. Check once at construction, then trust the type.
- **Assertions that restate the implementation.** A post-condition that recomputes the same formula proves nothing. Assert properties (conservation, ordering, idempotence).
- **Exceptions for expected business outcomes.** "Voyage is full" is a domain result, not a broken invariant. Consider a `Result` type for expected failures and reserve exceptions for genuine contract violations.

### Implementation Notes

- **Kotlin:** `require` for arguments, `check` for state, `error()` for impossible branches, and contracts (`kotlin.contracts`) for smart-cast hints.
- **Java:** records with compact constructors, `Objects.requireNonNull`, Guava `Preconditions`, and sealed interfaces so that `switch` exhaustiveness acts as an assertion.
- **C#:** `ArgumentException.ThrowIfNullOrEmpty` and similar helpers, `required` members, nullable reference types.
- **TypeScript:** branded types with smart constructors (`Itinerary.create(legs): Result<Itinerary, Error>`), plus Zod or Valibot at boundaries.
- **Testing:** jqwik, Kotest, FsCheck, fast-check and Hypothesis for invariants. Generate random sequences of commands against an aggregate and assert that invariants hold after each (stateful property testing).

### Related Patterns

- [Side-Effect-Free Functions](#side-effect-free-functions) — assertions cover what pure functions can't.
- [Model True Invariants in Consistency Boundaries](05-aggregates.md#model-true-invariants-in-consistency-boundaries) — the aggregate-level home of invariants.
- [Value Objects](03-entities-and-value-objects.md#value-objects) — self-validating construction.
- [Specification](#specification) — a specification's `isSatisfiedBy` is a reusable, named assertion.
- [Refactoring Toward Deeper Insight](#refactoring-toward-deeper-insight) — an awkward assertion is a signal the model is wrong.

---

## Conceptual Contours

> **Intent:** Decompose classes, operations and modules along the natural divisions of the domain, so that the parts that change together stay together and the design bends easily at the joints where requirements actually change.
> **Sources:** Evans ch. 10.

### Problem

Granularity is usually decided by accident. Some codebases have giant "manager" classes that do everything related to a noun. Others shred logic into dozens of tiny classes that each make sense only in combination. Either way, a typical business change cuts *across* the design: changing how fees accrue requires editing six classes in four packages, while two unrelated features fight over one huge method. The design has seams, but they are in the wrong places.

### Forces

- Large units hide structure and resist reuse. Small units multiply dependencies and force clients to assemble them.
- The domain has natural divisions, but they become visible only through iteration.
- Technical decomposition (by layer, by framework concern) is easy to see and often wrong for the domain.
- Some coherence is accidental. Two concepts that change together today may diverge tomorrow.

### Solution

Evans's guidance is to look for the **conceptual contours** of the domain, the lines along which it naturally divides, and to align design elements with them. Each successive refactoring toward deeper insight should leave elements that are more cohesive internally and more clearly separated from one another. The test is practical: over time, changes should become *localized*. If a new requirement repeatedly touches the same set of classes together, they may be one concept. If one class changes for two unrelated reasons, it may be two.

Evans illustrates this with an accrual example from lending. Interest and fee calculations had been organized around implementation convenience, and new kinds of fees kept forcing edits throughout. Reshaping the design around domain concepts, with accrual schedules that compute what is owed per period and separate handling of how payments are applied, meant that each new fee type plugged into one place. The reshaped design followed the contours accountants already used.

The cargo model shows contours well. Four concepts with different reasons to change are kept separate:

```
 Cargo (entity, aggregate root)
   ├── RouteSpecification  -- changes when the CUSTOMER changes requirements
   ├── Itinerary           -- changes when OPERATIONS reroutes
   └── Delivery            -- changes when HANDLING EVENTS arrive (derived, never set)

 HandlingEvent (separate aggregate) -- recorded by port staff; immutable
```

A customer changing the destination touches only `RouteSpecification`. Rerouting touches only `Itinerary`. A new handling-event type touches `HandlingEvent` and `Delivery`'s derivation. Each change lands in one contour. Compare a design with a single `CargoStatus` table holding destination, legs, last location and flags, where every change touches everything.

Contours apply at every scale: method (one operation per domain action), class (one concept), [Module](04-services-and-modules.md#modules) (one cohesive area of the language), [Aggregate](05-aggregates.md#aggregates) (one consistency boundary), and [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context) (one model).

### Evans vs. Vernon

Evans describes the principle in the abstract. Vernon doesn't name it, but his aggregate rules are conceptual contours applied to transactions. The ProjectOvation redesign in ch. 10, which splits Product, BacklogItem, Release and Sprint into separate aggregates, follows exactly this test: these concepts change for different reasons and at different times, and forcing them into one boundary caused concurrent-update failures. Modern practice uses the same idea under other names: Parnas's information hiding, the single-responsibility principle as "one reason to change", and temporal coupling analysis on version control history (tools like CodeScene) to find where the real contours lie.

### Proper Use Cases

- Splitting an `Order` god class into `Order` (commitments), `Fulfillment` (shipping progress) and `Invoice` (billing), once you see each changing on its own cadence.
- Separating a customer's *requirement* (route specification, coverage request) from the system's *plan* (itinerary, policy) and the *observed state* (delivery, claims history).
- Reorganizing a fee engine around accrual schedules or charge types after noticing that every new fee touched every class.
- Using change history: files that always change together in commits are candidates to merge or co-locate, and files that never do but share a class are candidates to split.
- Drawing module boundaries in a modular monolith before any service extraction.

### When Not to Use / Pitfalls

- **Decomposing too early.** Contours emerge through use. Splitting a concept on day one, before you know how it varies, often cuts in the wrong place.
- **Layer-first packaging.** `controllers/`, `services/`, `repositories/` is a technical contour, not a domain one.
- **Over-fragmentation.** Ten classes for one concept, each trivial, force every client to assemble them. Cohesion matters as much as separation.
- **Aggregates that are too large** because "they're all about the product". Conceptual relatedness is not a consistency requirement.

### Implementation Notes

- Package by domain concept (`cargo`, `handling`, `voyage`, `location`) and enforce dependencies with ArchUnit, Konsist, NetArchTest, or dependency-cruiser for TypeScript.
- Use Spring Modulith or similar modular-monolith tooling to verify module boundaries and document them.
- Mine git history for change coupling before restructuring.
- Expect to repeat this: each insight may move a contour.

### Related Patterns

- [Refactoring Toward Deeper Insight](#refactoring-toward-deeper-insight) — contours become clear through successive refactorings.
- [Modules](04-services-and-modules.md#modules) — contours at package level.
- [Design Small Aggregates](05-aggregates.md#design-small-aggregates) — contours applied to consistency boundaries.
- [Standalone Classes](#standalone-classes) — a well-cut contour often yields a class with few dependencies.
- Decompose by Subdomain (see the `microservices-patterns` skill) — contours at service scale.

---

## Standalone Classes

> **Intent:** Reduce a class's dependencies to the essential minimum, ideally to only primitives and basic library types, so it can be understood, tested and reused on its own.
> **Sources:** Evans ch. 10.

### Problem

Every dependency is something a reader must understand before they understand the class. A `PricingCalculator` that depends on a customer repository, a currency service, a discount policy, a feature-flag client and a clock can't be read in isolation. It can only be tested with five mocks, and changes ripple in from all five. Mental load grows with each link, and the domain's hardest logic tends to accumulate the most links.

### Forces

- Domain objects really do relate. Cargo needs Locations, and Itineraries need Voyages.
- Some dependencies are essential to a concept, and removing them would distort the model.
- Low coupling is a well-known goal, but decoupling via interfaces still leaves a conceptual dependency.
- Highly connected models feel "rich" but become impossible to reason about piecewise.

### Solution

Evans argues that low coupling is fundamental to supple design and that **each additional dependency should earn its place**. Eliminate the nonessential ones. Within a [Module](04-services-and-modules.md#modules), dependencies are tolerable. Across modules they should be few and deliberate. The extreme, worth aiming for wherever possible, is a **standalone class** that can be studied and tested entirely by itself.

The paint example produced one. `PigmentColor` depends on nothing but integers. It holds the complex color-mixing rules, and anyone can understand it completely without knowing about paint cans, stock or volumes. `Paint` depends on `PigmentColor`, but not the other way around. Evans's point is that the most intricate logic is the most valuable thing to factor out into standalone classes, because that is where readers need the least distraction.

In the cargo model:

- `UnLocode`, `TrackingId`, `Money` and `Percentage` are standalone value types.
- `RouteSpecification` depends only on location codes, an instant and `Itinerary`.
- `Delivery.derivedFrom(...)` takes all its inputs as arguments rather than reaching into repositories, so it depends on *values*, not on infrastructure.
- `Cargo` itself is not standalone, and needn't be. It coordinates the others.

```kotlin
// Not standalone: reaches out for what it needs
class EtaCalculator(private val voyages: VoyageRepository, private val clock: Clock) {
    fun eta(cargoId: TrackingId): Instant { /* loads cargo, voyages, ... */ }
}

// Standalone: everything it needs is passed in as values
object Eta {
    fun of(itinerary: Itinerary, schedules: Map<VoyageNumber, Schedule>): Instant =
        itinerary.legs.last().let { schedules.getValue(it.voyage).arrivalAt(it.unloadLocation) }
}
```

The second form is testable with literals and reusable from a batch job, a UI preview and an event handler alike.

### Evans vs. Vernon

Evans names the pattern. Vernon doesn't, but his rules point the same way: aggregates reference each other by identity rather than by object reference, domain objects don't call repositories, and value objects are self-contained. All of these cut dependencies. Modern practice reaches this through *functional core, imperative shell*: the core is a set of standalone pure functions over values, and the shell does the I/O. Hexagonal architecture applies the same idea at the boundary of the domain as a whole.

### Proper Use Cases

- Money, quantities, units and dates: classic standalone values that every subdomain uses.
- Complex calculations (interest accrual, ETA, tax, color mixing) extracted from entities into standalone value types or pure functions.
- Rules engines' building blocks, where each rule is testable alone.
- Code shared across bounded contexts. Only standalone classes should be considered for a shared kernel, because their dependencies won't drag a whole model along.
- Domain logic used in both backend and frontend, such as TypeScript validation shared between server and browser. It only works if the logic doesn't depend on server infrastructure.

### When Not to Use / Pitfalls

- **Primitive obsession in the name of independence.** Replacing `Money` with `BigDecimal` reduces dependencies but loses meaning. Depending on a good value type is fine.
- **Severing essential relationships.** An `Itinerary` without `Leg` is not simpler, it is wrong.
- **Hiding dependencies in globals.** A class that calls a static `DomainRegistry` or service locator looks standalone but isn't.
- **Mock-heavy tests as the norm.** If testing a domain class needs five mocks, it is not standalone, whatever its constructor looks like.

### Implementation Notes

- Enforce that the domain package doesn't import infrastructure (ArchUnit: `noClasses().that().resideInAPackage("..domain..").should().dependOnClassesThat().resideInAPackage("..infrastructure..")`).
- Prefer passing values into functions over injecting repositories into domain objects.
- Track fan-out (efferent coupling) per class in static analysis. High fan-out in domain classes is a smell.
- Standalone classes rarely need mocks. If your test suite for them uses Mockito, re-examine the design.

### Related Patterns

- [Side-Effect-Free Functions](#side-effect-free-functions) — standalone pure functions are the ideal unit.
- [Value Objects](03-entities-and-value-objects.md#value-objects) and [Standard Types](03-entities-and-value-objects.md#standard-types) — common standalone classes.
- [Reference Other Aggregates by Identity](05-aggregates.md#reference-other-aggregates-by-identity) — cuts dependencies between aggregates.
- [Closure of Operations](#closure-of-operations) — closed operations add no new types to a class's dependencies.
- [Hexagonal Architecture](02-architecture.md#hexagonal-architecture) — keeps the whole domain standalone from infrastructure.

---

## Closure of Operations

> **Intent:** Where it fits the domain, define operations whose return type is the same as the type of their arguments and receiver, so they compose freely without introducing new concepts.
> **Sources:** Evans ch. 10; Vernon ch. 6 (value object operations).

### Problem

When every operation returns a different type, combining operations requires knowing all those types. To add two prices you get a `PriceSum`. To apply a discount you get a `DiscountedPriceResult`. To combine two filters you get a `FilterGroup`. Clients must learn a growing zoo of types and the conversions between them, and simple compositions ("total these, then discount, then split") turn into adapter code.

### Forces

- Closed operations compose cleanly but don't fit every domain operation.
- Mathematical structure (sets, arithmetic) is powerful and familiar, but forcing it onto domain concepts can feel artificial.
- Developers sometimes return primitives (`BigDecimal`) to avoid creating types, which breaks closure and loses meaning.

### Solution

Evans borrows from mathematics: the real numbers are *closed* under addition, because adding two reals gives a real. Where an operation's return type matches its argument types, the operation is closed, and **closed operations provide a high-level interface without introducing any dependency on other concepts**. They are especially natural on [Value Objects](03-entities-and-value-objects.md#value-objects). Entities rarely have closed operations, because an operation that returns an entity of the same kind is unusual.

Examples throughout this file:

- `PigmentColor.mixedWith(PigmentColor, ratio): PigmentColor`
- `SharePie.plus(SharePie): SharePie` and `minus`. Much of the Share Pie's power came from being a closed arithmetic.
- `Specification.and(Specification): Specification`, along with `or` and `not`.
- `Money.plus(Money): Money` and `Money.times(ratio): Money`

Evans also notes **partial closure**: an operation with an extra argument of a different type (the `ratio` in `mixedWith`), or one that returns a collection of the same kind, still gives much of the benefit, because the extra type is simple and usually a primitive.

```kotlin
@JvmInline value class Cents(val value: Long)

data class Money(val amount: Cents, val currency: Currency) {
    operator fun plus(other: Money): Money {
        require(currency == other.currency) { "currency mismatch" }
        return Money(Cents(amount.value + other.amount.value), currency)
    }
    operator fun times(factor: Int) = Money(Cents(amount.value * factor), currency)

    companion object { fun zero(c: Currency) = Money(Cents(0), c) }
}

// Closure makes folding natural:
val freightTotal: Money = legs.map { it.freightCharge }.fold(Money.zero(USD), Money::plus)
```

Once you have a closed operation, an identity element (`Money.zero`, an empty `SharePie`, an always-true specification) and associativity, you have what functional programmers call a **monoid**. That is precisely what makes `fold`, parallel aggregation and incremental computation safe.

### Evans vs. Vernon

Evans presents it as a supple-design principle drawn from mathematics. Vernon covers the practical side for value objects: operations return new immutable instances, which is the precondition for closure. Modern functional practice formalizes it with algebraic structures (semigroups, monoids, and the laws they obey) and checks those laws with property-based tests. Libraries such as Arrow (Kotlin), cats (Scala) and Effect (TypeScript) provide them as abstractions.

### Proper Use Cases

- Money, quantities with units, durations and percentages: closed arithmetic is the whole point of these types.
- Distribution values like the Share Pie, where combining and splitting allocations must yield allocations.
- Composite specifications and policies: combining rules yields a rule.
- Date ranges or time windows with `intersect`/`union` returning ranges (or a set of ranges, which is partial closure).
- Aggregating metrics or statistics (counts, sums, min/max, histograms) across partitions, where monoidal merge is what makes distributed or incremental aggregation correct.

### When Not to Use / Pitfalls

- **Forcing closure where the domain has none.** `Cargo.merge(Cargo): Cargo` is not a business operation. Don't invent one for elegance.
- **Silent unit or currency mixing.** A closed `plus` must still enforce invariants (same currency). Closure is about types, not about skipping checks.
- **Escaping to primitives.** `Money.add(...)` returning `BigDecimal` breaks closure and leaks representation.
- **Ignoring rounding.** Prorating money breaks naive algebraic laws. State the rounding policy explicitly and test conservation of totals.

### Implementation Notes

- Kotlin operator overloading (`plus`, `times`, `not`) and C# operator overloads make closed operations read like arithmetic. Java needs named methods. TypeScript has no operator overloading, so use fluent methods.
- Provide identity elements as named constants (`Money.zero`, `Specification.all()`).
- Test algebraic laws with properties: associativity, identity, commutativity where it applies, and `a.minus(b).plus(b) == a`.
- JSR 354 (JavaMoney/Moneta), NodaMoney and Dinero.js provide closed money types, but check their rounding and allocation behavior against your domain's rules.

### Related Patterns

- [Value Objects](03-entities-and-value-objects.md#value-objects) — where closed operations live.
- [Specification](#specification) — `and/or/not` are the textbook closed operations.
- [Standalone Classes](#standalone-classes) — closure adds no new dependencies.
- [Declarative Design](#declarative-design) — closed operations are the combinators of a declarative style.
- [Refactoring Toward Deeper Insight](#refactoring-toward-deeper-insight) — the Share Pie breakthrough was largely the discovery of a closed algebra.

---

## Declarative Design

> **Intent:** Let the model be expressed as statements of *what* holds or is wanted, composed from supple building blocks, rather than step-by-step procedures, while staying wary of tools that promise to generate the whole program from declarations.
> **Sources:** Evans ch. 10 (including the closing discussion of declarative style and the "angles of attack").

### Problem

Business rules written as procedures obscure themselves. A 200-line method that loops, branches and accumulates to decide whether a shipment can be stowed contains a dozen rules, but nobody can list them. Changing one risks the others, and experts can't review the logic because it reads like an algorithm. Teams then reach for rule engines, code generators or model-driven tools to "make it declarative", and often end up with a second programming language that is harder to debug than the first.

### Forces

- Declarative descriptions are readable and checkable by experts, which is close to an executable specification.
- Generic declarative frameworks (rule engines, model-driven code generation) often impose their own model and fight the domain.
- Mixing declarative rules with procedural code at the seams is where bugs collect.
- Building a domain-specific declarative layer takes skill, and it pays off only in a stable, rule-heavy area.

### Solution

Evans is openly skeptical of the classic routes to declarative design. Generating programs from models or specifications, and rules-based systems layered over objects, have tended in his experience to produce rigid systems, or to break down at the boundary between the declarative part and everything else. What he recommends instead is a **declarative style** that emerges *from* supple design. Once you have intention-revealing, side-effect-free, closed, standalone building blocks, you can combine them into statements that read like the rule itself.

His main example is [Specification](#specification). Composite specifications built with `and/or/not` *declare* a criterion. The evaluation strategy (in memory, SQL, or a generator that builds to order) is separate. Domain-specific languages embedded in the host language are the same idea at larger scale.

```kotlin
// Declarative: a stowage rule set reads like the regulation it implements
val stowageRules: Specification<ContainerPlan> =
    allCargo(isCompatibleWithContainer) and
    noTwoCargo(areIncompatibleHazardClasses) and
    total(weight) atMost maxPayload and
    (not(anyCargo(isReefer)) or containerIs(ContainerType.REEFER))

// The procedural machinery (a packer that builds to order) is separate,
// and its output is checked against the declaration:
val plan = packer.pack(cargo, containers)
check(stowageRules.isSatisfiedBy(plan))
```

**Angles of attack.** Evans closes the supple-design chapter with two strategies for getting to this kind of design:

- **Carve off subdomains.** You can't make an entire system supple at once. Pick an area, often a self-contained calculation or rule set, and make it supple first. Accrual schedules, share pies and stowage rules are good candidates. These sometimes become [Cohesive Mechanisms](11-distillation.md#cohesive-mechanisms).
- **Draw on established formalisms.** Arithmetic, set theory, predicate logic, units of measure and accounting's double entry are proven conceptual frameworks. If a domain area fits one, adopt it. The Share Pie is arithmetic on proportions, and Specification is predicate logic.

Evans also discusses analysis and design patterns in this context (ch. 11–12). Strategy becomes a domain *policy*, Composite underlies composite specifications and nested structures, and Fowler's analysis patterns supply ready-made formalisms for domains such as accounting and inventory.

### Evans vs. Vernon

Vernon doesn't address declarative design as such. Modern practice has gone in two directions. The first is embedded DSLs, which are much more practical than they were in 2003: Kotlin's type-safe builders, F# computation expressions, Scala and TypeScript combinator libraries, and fluent query builders. The second is mature external declarative tools for specific jobs: DMN decision tables, Drools, Open Policy Agent/Rego for authorization, and Cedar for permissions. Evans's warning still applies. Use those tools at the edges, with their outputs checked against the domain model, rather than letting them define the model. Wlaschin's functional approach is declarative in Evans's sense: workflows are type signatures plus function composition, and the types state what each step guarantees.

### Proper Use Cases

- Eligibility, compliance and stowage rules written as composed specifications that experts can read in review.
- Pricing rules written as a small DSL of conditions and adjustments, with closed `Money` operations underneath.
- Authorization in SaaSOvation-style multi-tenant systems, expressed as policies (OPA/Rego or Cedar) at the application boundary, while domain invariants stay in aggregates.
- Validation pipelines built as declarative combinators (Zod/Valibot schemas, Arrow's validated types) at the anticorruption layer.
- Workflow definitions in which steps and compensations are declared and the engine handles execution. Keep the domain decisions inside the steps.

### When Not to Use / Pitfalls

- **Generic rule engines as the domain model.** Business logic spread across hundreds of opaque rules with implicit firing order is less maintainable than plain code.
- **Model-driven code generation.** Round-tripping between diagrams and code has historically produced rigid, unrefactorable systems, which is exactly what Evans warns about.
- **DSLs nobody can debug.** An embedded DSL needs good error messages and a way to explain why a rule failed (which sub-specification was unsatisfied).
- **Declarative veneer over procedural core.** If the "declarative" layer just names procedures, you have added indirection without clarity.
- **Premature DSLs.** Build the DSL after the supple pieces exist and the rules have stabilized, not before.

### Implementation Notes

- Make specifications explainable: return a structured result (which clauses failed) alongside the boolean. It turns declarative rules into user-facing messages and audit trails.
- Kotlin `infix` functions and builders, C# expression trees, and TypeScript tagged unions plus interpreters are the most practical tools for embedded DSLs.
- Golden-file or approval tests work well for declarative rule sets. Snapshot the decisions for a broad corpus of cases and review diffs when rules change.
- For external decision tables (DMN), version them with the code and test them in CI like code.

### Related Patterns

- [Specification](#specification) — Evans's prime example of a declarative style.
- [Closure of Operations](#closure-of-operations) — supplies the combinators.
- [Cohesive Mechanisms](11-distillation.md#cohesive-mechanisms) — where carved-off declarative frameworks often end up.
- [Knowledge Level](12-large-scale-structure.md#knowledge-level) — declares configurable rules as data.
- [Making Implicit Concepts Explicit](#making-implicit-concepts-explicit) — rules must be explicit before they can be declarative.

---

## Supple Design in Practice Today

Evans wrote Part III for Java and Smalltalk developers in a mutable, object-oriented world, and many of his recommendations ran against the grain of the tools of 2003. Two decades later, mainstream languages have moved toward him. Records, data classes, sealed types, pattern matching and immutable collections are now defaults, and a functional school of DDD has formalized much of what he described informally. This table maps each pattern onto its modern equivalent:

| Evans pattern | Modern equivalent | Typical tools |
|---|---|---|
| Intention-Revealing Interfaces | Types and function signatures as documentation, task-based commands | Kotlin/Java/C# naming conventions, CQRS command names |
| Side-Effect-Free Functions | Pure functions, functional core / imperative shell | Records, `data class`, `readonly`, Effect, Arrow |
| Assertions | Illegal states unrepresentable, parse-don't-validate, property tests | Sealed types, refined/branded types, jqwik, fast-check, Hypothesis |
| Conceptual Contours | Modular monoliths, change-coupling analysis | Spring Modulith, ArchUnit, CodeScene |
| Standalone Classes | Pure modules with no infrastructure imports | ArchUnit, dependency-cruiser, ports and adapters |
| Closure of Operations | Algebraic structures (semigroup, monoid) | Kotlin operators, Arrow, cats, Effect |
| Declarative Design | Embedded DSLs, combinators, policy-as-code at edges | Kotlin builders, LINQ, OPA/Cedar, DMN |
| Specification | Predicates and predicate ASTs | Spring Data Specifications, Ardalis.Specification |

**Functional domain modeling.** Scott Wlaschin's *Domain Modeling Made Functional* (2018) is the most influential restatement of these ideas. Domain concepts become algebraic data types: records for "and", discriminated unions for "or". Workflows become functions with explicit inputs and outputs (`ValidateOrder: UnvalidatedOrder -> Result<ValidatedOrder, ValidationError>`), and side effects are pushed to the edges. In Evans's terms, nearly everything is a side-effect-free function on a standalone value, commands shrink to "persist the result", and intention is revealed by type signatures that domain experts can be walked through.

**Making illegal states unrepresentable.** Evans's assertions become types. Instead of a `Cargo` with a nullable `itinerary` and a `routingStatus` that must agree with it, model the states directly:

```kotlin
sealed interface RoutingState {
    data object NotRouted : RoutingState
    data class Routed(val itinerary: Itinerary) : RoutingState     // satisfies spec
    data class Misrouted(val itinerary: Itinerary) : RoutingState  // does not
}
```

The compiler now enforces what `check(...)` used to, and exhaustive `when`/`switch` tells you every place that must handle a new state. Smart constructors (`Itinerary.of(legs): Result<Itinerary, ...>`) carry "parse, don't validate" into value objects, so a value that exists is valid.

**Immutability and value types.** Java records (and Project Valhalla's value classes as they mature), Kotlin `data class` and `@JvmInline value class`, C# `record struct`, and TypeScript `readonly` with branded primitives make Evans's value objects nearly free. ORMs have caught up partially: Hibernate supports records as embeddables, and EF Core has owned and complex types. Where they haven't, a thin persistence model mapped to a pure domain model is a reasonable cost.

**Type-driven design.** Beyond sealed hierarchies, teams use newtypes (`TrackingId`, `UnLocode`) to prevent mix-ups, units-of-measure types to prevent dimension errors, and phantom or branded types to encode lifecycle (`Cargo<Booked>` versus `Cargo<Routed>`). Evans's advice to draw on established formalisms is easier to follow when the type system can express them.

**Test-driven and property-based development.** Evans recommended writing a test before an interface to discover intention-revealing names, and writing assertions as unit tests. Both remain standard practice. Property-based testing is the larger change. It turns post-conditions and invariants into executable laws (`prorate` conserves the total, `and` is associative, every routed itinerary satisfies its specification) and searches automatically for counterexamples. Stateful property tests that fire random command sequences at an aggregate are the most effective way to verify aggregate invariants. Mutation testing (PIT, Stryker) then checks that those tests actually pin the behavior.

**What hasn't changed.** None of these tools discovers the Share Pie for you. Types, immutability and property tests make a model *safe to change*, which is the half of Part III about supple design. The other half, refactoring toward deeper insight, still depends on developers sitting with domain experts, noticing awkwardness, and taking the occasional risk of restructuring when a better model appears. Supple design is what makes taking that risk affordable.

---

[← Back to Overview](00-overview.md)
