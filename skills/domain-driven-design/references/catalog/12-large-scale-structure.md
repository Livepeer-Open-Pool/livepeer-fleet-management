# Large-Scale Structure

Bounded contexts and distillation tell you how to carve a system into parts and which parts matter most. They say little about how a single large model, or a family of contexts, hangs together conceptually, so that a developer working in one corner can guess the role of an element in a corner they have never seen. Evans's answer in chapter 16 is the *large-scale structure*: a system-wide set of rules, roles or concepts that gives every element a place in a shared overall pattern. Evolving Order is the governing principle (structure must emerge and keep changing); System Metaphor, Responsibility Layers, Knowledge Level and Pluggable Component Framework are four concrete structures you might grow into. Chapter 17 then ties large-scale structure together with context mapping and distillation into a single approach to strategic design, and asks who should own it.

**Patterns in this file:**

- [Evolving Order](#evolving-order)
- [System Metaphor](#system-metaphor)
- [Responsibility Layers](#responsibility-layers)
- [Knowledge Level](#knowledge-level)
- [Pluggable Component Framework](#pluggable-component-framework)

Closing sections: [Bringing the Strategy Together](#bringing-the-strategy-together) and [Large-Scale Structure Today](#large-scale-structure-today).

---

## Evolving Order

> **Intent:** Let the system's conceptual large-scale structure emerge from and change with the application, instead of fixing it up front or doing without one.
> **Sources:** Evans ch. 16, ch. 17; DDD Reference

### Problem

Large systems without any overall conceptual organization become collections of locally sensible parts that nobody can reason about as a whole. Every developer must understand every piece in detail before touching it, because nothing tells them what *kind* of thing a class or module is. New features land wherever the current author happens to be looking. Code reviews argue about placement without a shared vocabulary to settle the argument.

The opposite failure is just as common and more expensive. An architecture group defines a grand structure before anyone understands the domain: a mandated layering, a metadata-driven "universal" framework, a fixed package hierarchy. The structure fits the first few use cases and fights every one after. Developers then work *around* it, which is worse than having nothing, because the official picture now lies about the code. Typical symptoms include:

- Packages named for the architecture diagram, holding classes that plainly belong elsewhere.
- Wrapper objects whose only job is to satisfy a framework contract.
- Business rules duplicated because the "correct" layer could not reach the data it needed.
- A design document everyone cites and nobody believes.

### Forces

- People need an overall picture of a big system to work in it without reading all of it.
- Early in a project, nobody knows enough about the domain to choose that picture well.
- A structure that is too strict blocks the very modelling breakthroughs DDD exists to enable.
- A structure that is too loose provides no guidance and decays into decoration.
- Changing a system-wide structure is costly, and the cost grows with the size of the system.
- Consistency is valuable only if the whole team understands and accepts the rule being applied.

### Solution

Treat large-scale structure as something you *discover and refine*, on the same footing as the domain model. Evans's position is that a structure should be adopted when it clarifies the system and makes development easier, should be held loosely, and should be replaced when understanding outgrows it. Do not over-constrain detailed design and modelling decisions; a large-scale structure governs the broad roles of elements, not their internals.

Several working principles follow from Evans's discussion:

1. **Minimalism.** Prefer the loosest structure that solves the communication problem you actually have. A one-sentence metaphor or three coarse layers often beats an elaborate scheme.
2. **Hold off.** A system with no structure is better than one with the wrong structure. Leave the structure out until a clear candidate appears, typically after several features have been built and a pattern is visible in them.
3. **Refactor toward it.** When a better structure appears, migrate. Large-scale refactoring is expensive, but leaving a misfit structure in place taxes every future change.
4. **Communication and self-discipline.** The structure exists in the team's heads and in the [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language), not just in a document. Every developer has to apply it consistently, which means every developer has to understand it.
5. **Restructuring produces supple design.** Each pass of restructuring tends to simplify the model, because elements that do not fit expose concepts that were muddled.
6. **Distillation lightens the load.** Structure matters most where the model is most complex. A good [Core Domain](11-distillation.md#core-domain) and well-separated [Generic Subdomains](11-distillation.md#generic-subdomains) shrink the territory the structure has to cover.

```mermaid
flowchart LR
    A[No structure:<br/>build features] --> B[Pattern noticed<br/>across features]
    B --> C[Adopt loose structure<br/>name it in the language]
    C --> D[Structure guides<br/>new work]
    D --> E{Fits new<br/>insight?}
    E -- yes --> D
    E -- no --> F[Refactor to a<br/>better structure]
    F --> D
```

Evolving Order is less a structure than a stance toward structure. The other four patterns in this chapter are candidate structures; Evolving Order says to adopt any of them only when the system has earned it.

### Evans vs. Vernon

Evans introduces it and uses it to frame the whole chapter. Vernon's *IDDD* does not cover large-scale structure in any real depth; his strategic material concentrates on subdomains, bounded contexts and context maps. That omission tells you something. In 2003 a single large model inside one system was the normal case, and these patterns tried to make that model tractable. By the time Vernon wrote, the usual answer to "this model is too big" had become "split it into more bounded contexts", which is why so much large-scale-structure thinking moved into context mapping. Evolving Order remains broadly accepted as a principle; it matches what the evolutionary-architecture community later formalised with fitness functions and incremental change.

### Proper Use Cases

- A five-year-old monolith with several hundred domain classes where onboarding takes months; the team names a rough layering that already exists informally and starts enforcing it on new code only.
- A greenfield product in its first quarter: the team deliberately records "no large-scale structure yet" and revisits the question at a set milestone.
- A platform team tempted to publish a mandatory module template for all services; Evolving Order argues for extracting the template from the three most successful services instead of designing it in advance.
- A system whose original layering has rotted because the business moved from selling products to selling subscriptions; the team plans a staged migration to a structure based on the new commercial model.
- Architecture review of an internal framework that every team bypasses; treating the bypasses as evidence that the structure should change, not as discipline problems.

### When Not to Use / Pitfalls

- **Using "evolving" as an excuse for "never".** Some teams cite emergence to avoid making any structural decision. Emergence needs someone to notice patterns and name them.
- **Big-bang restructuring.** Evolving does not mean rewriting. Migrate incrementally, with old and new structures coexisting for a period.
- **A structure that exists only in a wiki.** If the code cannot be read in terms of the structure, there is no structure.
- **Applying system-wide structure to a small or CRUD-heavy system.** A system that a few people can hold in their heads does not need one.

### Implementation Notes

- Encode structure as executable rules once it stabilises: ArchUnit (Java/Kotlin), NetArchTest (.NET), dependency-cruiser or eslint-plugin-boundaries (TypeScript), Konsist (Kotlin). Start them in "report only" mode and tighten later.
- Keep an architecture decision record per structural change. ADRs give the "why" that makes a structure teachable.
- Use frozen-baseline features in tools like ArchUnit's `FreezingArchRule` to enforce a new structure on new code while tolerating known existing violations during migration.

### Related Patterns

- [Refactoring Toward Deeper Insight](08-supple-design.md#refactoring-toward-deeper-insight): the same discovery loop applied at system scale.
- [Context Map](10-context-mapping.md#context-map): often the first large-scale picture a team needs, and frequently enough on its own.
- [Domain Vision Statement](11-distillation.md#domain-vision-statement): a lightweight statement of direction that can precede any formal structure.
- [Hands-On Modelers](01-knowledge-and-language.md#hands-on-modelers): structure must come from people who build the system.

---

## System Metaphor

> **Intent:** Adopt a concrete analogy that captures how the system as a whole works, when one presents itself, and use it to organise development and communication.
> **Sources:** Evans ch. 16; Kent Beck, *Extreme Programming Explained*; DDD Reference

### Problem

Software is abstract, and large designs are hard to convey. New team members, managers and users struggle to form any mental picture of how the pieces relate. Without a shared image, each person invents a private one, and the private images disagree in ways that only show up as design conflicts.

### Forces

- People reason well by analogy, especially about unfamiliar abstractions.
- Every metaphor is inexact, and its inexact parts can mislead.
- A metaphor that the team adopts deeply shapes naming and design for years.
- A metaphor that is weak or forced adds a vocabulary to learn without adding understanding.

### Solution

The idea comes from Extreme Programming, where Beck proposed that each project should have a guiding metaphor shared by customers and programmers. Evans keeps the idea but narrows it. When a concrete analogy to the system emerges that captures the imagination of the team and seems to point thinking in a useful direction, adopt it as a large-scale structure: organise the design around it and absorb it into the [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language). Keep watching for the places where it breaks down, and be ready to drop it.

Evans's example is the **firewall**. The term was borrowed from building construction, where a firewall is a wall that stops fire spreading from one part of a building to another. Applied to networking, the metaphor told non-specialists something useful very quickly: there is a barrier between your network and the dangerous outside world. It shaped how products were designed and sold. It is also misleading. A building's firewall blocks everything, while a network firewall is a selective filter that must let legitimate traffic through. Thinking only in terms of the metaphor hides that a firewall's real job is policy-based filtering and that a wall with gaps is inherent in the design rather than a defect. Evans uses the example to make both points: a good metaphor spreads understanding widely, and its mismatches must be recognised so they do not distort the model.

```
  Metaphor (firewall)          Model it suggests          Where it misleads
  -------------------          -----------------          -----------------
  wall between rooms     -->   boundary between     -->   real boundary is
                               zones                      a selective filter
  blocks fire            -->   blocks threats       -->   must also pass
                                                          legitimate traffic
  building code          -->   security policy      -->   policy is the core,
                                                          not the wall
```

Evans is also sceptical about XP's fallback, the "naive metaphor": when no evocative analogy exists, XP suggested describing the system in its own domain terms. Evans's view is that the domain model itself already does this job better, so a naive metaphor adds nothing. A metaphor is worth adopting only when it brings understanding the model does not already supply.

When you do adopt one, let it shape names, as in this sketch for a network security product:

```kotlin
// The metaphor supplies Zone and Boundary; the model corrects the metaphor
// by making the selective, policy-driven nature of the boundary explicit.
data class Zone(val name: String, val trustLevel: TrustLevel)

class Boundary(val inside: Zone, val outside: Zone, private val policy: FilterPolicy) {
    fun admit(packet: Packet): Verdict = policy.evaluate(packet, from = outside, to = inside)
}
```

### Evans vs. Vernon

Evans treats System Metaphor as one possible structure and is cautious about it. Vernon does not discuss it. Modern practice rarely uses the term, but the idea survives in product thinking: names like "pipeline", "inbox", "ledger", "workspace" or "feed" act as system metaphors that shape both user experience and internal architecture. The Unix "everything is a file" idea and Git's model of snapshots and branches are system metaphors that worked. Many of the "factory" or "assembly line" metaphors applied to software organisations show how a metaphor can mislead when its gaps are ignored.

### Proper Use Cases

- A message-routing product described as a **post office**: sorting, addresses, dead-letter handling and return-to-sender map well and give non-technical stakeholders a working picture.
- A double-entry **ledger** metaphor for a wallet or credits system: every change is an entry, balances are derived, nothing is edited in place.
- A CI/CD platform built around **pipelines** with stages and gates, where the metaphor tells teams where to add a new kind of check.
- A collaboration product such as CollabOvation framed as a **town square** with forums and discussions, used carefully, because moderation and tenancy break the analogy.
- Onboarding material for a complex trading or logistics system, where a metaphor gives newcomers a first picture before they learn the real model.

### When Not to Use / Pitfalls

- **Forcing a metaphor.** If you have to explain the metaphor, it is not helping.
- **Letting the metaphor overrule the model.** When the domain experts' language and the metaphor disagree, the domain wins.
- **Naive metaphors.** Restating the domain as a "metaphor" is just the model with extra steps.
- **Mixed metaphors.** Two competing analogies in one system produce two vocabularies for the same thing.
- **Ignoring the breakdown points.** Document where the metaphor fails, as with the firewall's selective filtering.

### Implementation Notes

- Record the metaphor and its known mismatches in the glossary next to the ubiquitous language.
- Use the metaphor in module names only if it truly organises them; otherwise keep it in documentation and conversation.
- Review naming in code review against both the metaphor and the domain language. When they conflict, prefer the domain term.

### Related Patterns

- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language): a metaphor must be absorbed into the language to have any effect.
- [Evolving Order](#evolving-order): metaphors should be adopted when they emerge and abandoned when they mislead.
- [Domain Vision Statement](11-distillation.md#domain-vision-statement): a metaphor often appears first in the vision statement.

---

## Responsibility Layers

> **Intent:** Organise the domain model into a small number of conceptual layers, each with a distinct broad responsibility, so that dependencies flow in one direction and every object has an obvious home.
> **Sources:** Evans ch. 16; DDD Reference

### Problem

Within the domain layer of a [Layered Architecture](02-architecture.md#layered-architecture), a big model is a flat web of objects. Everything can reference everything. Cargo knows about voyages, voyages know about bookings, routing knows about pricing rules, and a change anywhere ripples everywhere. Developers cannot tell whether an object describes what the company *can* do, what it *is* doing, or what it has *promised* to do, so they mix those concerns in one class. Cyclic dependencies between modules make it impossible to understand or test any part alone.

### Forces

- A large domain needs some partitioning beyond [Modules](04-services-and-modules.md#modules), which are too fine-grained to give a system-wide picture.
- Unidirectional dependencies make a model easier to understand and change.
- Technical layers (UI, application, domain, infrastructure) say nothing about the domain itself.
- Layers that are invented rather than found produce arbitrary placement decisions.
- Lower layers sometimes need to inform upper ones without depending on them.

### Solution

Look at the conceptual dependencies in the model and at the different rates and sources of change of its parts. Where you find natural strata, factor the model into layers, each with a clearly stated broad responsibility. Every element belongs in exactly one layer. Lower layers do not depend on higher ones; when a lower layer must communicate upward, it publishes events or uses a callback mechanism such as an observer.

These are **domain** layers, layered by *business responsibility*, not technical layers. They all live inside the domain layer of the technical architecture.

Evans develops the idea with the cargo-shipping system, adding layers one at a time as the model demands. The resulting stack, bottom to top:

| Layer | Responsibility | Cargo-shipping elements |
|---|---|---|
| **Potential** | What the organisation *can* do: resources and capabilities, regardless of current use | Voyage schedules, carrier movements, vessel capacity, Locations, transport network |
| **Operations** | What *is being* done: current activity and its state | Cargo in transit, HandlingEvents, actual Itineraries, Legs being executed |
| **Commitment** | What has been *promised*: goals and obligations to customers and partners | Customer agreements, bookings, the delivery promises captured in RouteSpecification |
| **Policy** | The *rules and goals* constraining the layers below | Routing policy (preferred carriers, prohibited transshipment points), overbooking policy |
| **Decision Support** | *Analysis and planning* that sets direction | Fleet repositioning, capacity planning, network optimisation, profitability analysis |

```mermaid
flowchart TB
    DS[Decision Support<br/>planning, analysis] --> P[Policy<br/>rules, goals]
    P --> C[Commitment<br/>bookings, agreements]
    C --> O[Operations<br/>cargo, handling events]
    O --> PT[Potential<br/>voyages, capacity, network]
    O -. events .-> C
    PT -. events .-> O
```

Two points from the example deserve emphasis. First, the layers were not chosen in advance. Operations and Potential appeared first, when it became clear that a voyage schedule and a cargo in transit change for different reasons and at different rates. Commitment appeared when bookings and customer agreements turned out to be neither capability nor activity. Policy and Decision Support came later as the business asked new questions. Second, placing objects forced modelling decisions. The original Cargo mixed the customer's promise (destination, deadline) with operational tracking. Layering pushed the promise into Commitment and left Cargo's movement in Operations, which clarified both.

Evans offers heuristics for choosing layers: they should tell a story about the domain, reflect real conceptual dependencies, and accommodate the core domain without splitting it into incoherent fragments. Not every domain uses these five. A factory automation system might reasonably have different strata, and a small system might need only two or three. The shipping set is an illustration, not a template.

Enforcing direction in code:

```java
// Package names carry the layer; ArchUnit makes the direction executable.
@AnalyzeClasses(packages = "com.example.shipping.domain")
class ResponsibilityLayerTest {
    @ArchTest
    static final ArchRule layers = layeredArchitecture().consideringOnlyDependenciesInLayers()
        .layer("DecisionSupport").definedBy("..domain.decision..")
        .layer("Policy").definedBy("..domain.policy..")
        .layer("Commitment").definedBy("..domain.commitment..")
        .layer("Operations").definedBy("..domain.operations..")
        .layer("Potential").definedBy("..domain.potential..")
        .whereLayer("DecisionSupport").mayNotBeAccessedByAnyLayer()
        .whereLayer("Policy").mayOnlyBeAccessedByLayers("DecisionSupport")
        .whereLayer("Commitment").mayOnlyBeAccessedByLayers("Policy", "DecisionSupport")
        .whereLayer("Operations").mayOnlyBeAccessedByLayers("Commitment", "Policy", "DecisionSupport")
        .whereLayer("Potential").mayOnlyBeAccessedByLayers("Operations", "Commitment", "Policy", "DecisionSupport");
}
```

Upward communication goes through events, so Operations never imports Commitment:

```java
// Operations layer: records what happened; knows nothing about bookings.
public record CargoMisdirected(TrackingId trackingId, UnLocode lastKnownLocation, Instant at)
        implements DomainEvent {}

// Commitment layer: reacts to operational facts against its promises.
public class DeliveryPromiseMonitor {
    @EventListener
    void on(CargoMisdirected event) {
        bookings.byTrackingId(event.trackingId())
                .ifPresent(b -> b.flagPromiseAtRisk(event.at()));
    }
}
```

### Evans vs. Vernon

This is Evans's material. Vernon does not develop responsibility layers. Instead, his tools for the same problem are smaller aggregates, bounded contexts and [Domain Events](07-domain-events.md#domain-events) between them. In practice that is where the pattern went: in many modern systems, what Evans would have drawn as Potential, Operations and Commitment layers inside one model is now split into separate contexts (network planning, operations tracking, booking), with event flow running in the same direction as the layer dependencies. The event-driven upward notification Evans recommends anticipates Vernon's emphasis on events. The layering idea is still useful inside a single, large bounded context, and the potential/operations/commitment/policy distinction is a good analytical lens even when the layers become contexts.

### Proper Use Cases

- A large logistics or transport monolith where carrier schedules, shipment execution and customer contracts are entangled; layering separates capability from activity from promise.
- Manufacturing execution: plant equipment and routings (potential), work orders in progress (operations), customer orders and due dates (commitment), scheduling rules (policy), capacity planning (decision support).
- An agile project tool like ProjectOvation where team capacity and sprint length (potential), in-progress tasks (operations), committed sprint scope and releases (commitment) and team working agreements (policy) change on different cycles.
- Healthcare scheduling: practitioners and rooms (potential), appointments in progress (operations), booked appointments and referrals (commitment), clinical and staffing rules (policy).
- Using the layer vocabulary as an analysis tool to decide how to split a monolith into bounded contexts, even if the layers never appear as packages.

### When Not to Use / Pitfalls

- **Confusing them with technical layers.** "Controller, service, repository" is not a responsibility layering of the domain.
- **Copying the shipping layers into an unrelated domain.** Layers must come from the domain's own conceptual dependencies.
- **Too many layers.** More than four or five usually means the distinctions are artificial.
- **Splitting an aggregate across layers.** If an aggregate's invariants span two layers, the layering or the aggregate is wrong.
- **Upward calls through the back door.** Static lookups or service locators that let Operations call Commitment defeat the structure.
- **Layering a small or CRUD system.** It adds ceremony without clarity.

### Implementation Notes

- Represent layers as top-level packages (Java/Kotlin), namespaces (.NET) or folders with path aliases (TypeScript), and enforce direction with ArchUnit, NetArchTest or dependency-cruiser.
- Use in-process domain events for upward communication within a context; use the Transactional Outbox (see the `microservices-patterns` skill) when the layers have become separate services.
- In Java, the module system (JPMS) or Gradle subprojects can turn the layering into compile-time dependencies, which is stricter than test-time rules.
- Test each layer in isolation; lower layers should have test suites that need nothing above them.

### Related Patterns

- [Layered Architecture](02-architecture.md#layered-architecture): the technical layering inside whose domain layer responsibility layers live.
- [Domain Events](07-domain-events.md#domain-events): the mechanism for upward communication.
- [Knowledge Level](#knowledge-level): the Policy layer often takes the form of a knowledge level.
- [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context): many modern teams express the same strata as separate contexts.
- [Modules](04-services-and-modules.md#modules): layers are coarse groupings of modules.

---

## Knowledge Level

> **Intent:** Separate a group of objects that describe and constrain the structure and behaviour of the basic model, so that the rules can be changed as data without changing the operational code.
> **Sources:** Evans ch. 16; Martin Fowler, *Analysis Patterns* (1997); DDD Reference

### Problem

Some domains need users to configure behaviour: which retirement plan applies to which kind of employee, which routing rules apply to which kind of cargo, which fields a product type carries. If those rules are hardcoded in the operational classes, every business change becomes a code change, and the code fills with conditionals on type codes. If instead you make everything configurable in an unstructured way, you get a generic, metadata-everywhere design in which nobody can see the actual rules.

Evans's motivating example is a payroll and pension system. Employees were classified (salaried, hourly and so on), and the classification implicitly determined the retirement plan. The rules were tangled into the employee objects. When a case arose that the hardcoded classification could not express, such as a particular group of employees needing a different plan, the design could not accommodate it without special-case code, and some employees ended up with the wrong pension treatment. The model had hidden the real concept: a *type* of employee that carries the rules, separate from the employee.

### Forces

- Users want to change certain rules without a release.
- Hardcoded rules are easy to read but slow to change.
- Fully data-driven rules are flexible but opaque, hard to test and easy to misconfigure.
- The operational model must stay simple enough that the core logic remains understandable.
- Changes to the knowledge level affect every operational object that refers to it, so they are high-leverage and high-risk.

### Solution

Create a distinct set of objects, the **knowledge level**, that describes and constrains the **operational level**. Operational objects refer to knowledge-level objects for their rules and type information; knowledge-level objects never depend on operational instances. The knowledge level is usually much smaller and changes less often, and it is often edited by privileged users or administrators rather than by the system's everyday operations.

The pattern comes from Fowler's *Analysis Patterns*, where it appears in the accountability and observation models, and it is a domain-focused relative of the *Reflection* architectural pattern (base level and meta level) from the POSA literature. Evans's distinction from Reflection is that the knowledge level is part of the domain model and speaks the ubiquitous language, rather than being a technical metaprogramming facility.

For the payroll example, the refactoring introduces an `EmployeeType` at the knowledge level that owns the association with a `RetirementPlan` and payroll rules. An `Employee` refers to its type. A new arrangement is a new type configured as data, not a new subclass.

```kotlin
// Knowledge level: describes what kinds of employees exist and their rules.
data class RetirementPlan(val id: PlanId, val name: String, val contributionRate: Percentage)

class EmployeeType(
    val id: EmployeeTypeId,
    val name: String,                     // "Salaried", "Hourly", "Executive"...
    val retirementPlan: RetirementPlan,
    val payCalculation: PayCalculation,   // strategy, chosen from a fixed, coded set
)

// Operational level: individual employees, referring to the knowledge level.
class Employee(val id: EmployeeId, val name: String, var type: EmployeeType) {
    fun retirementContribution(gross: Money): Money =
        type.retirementPlan.contributionRate.of(gross)
}
```

The same split applies to cargo routing. Suppose shippers need policies that vary by kind of cargo: hazardous goods must avoid certain ports, refrigerated cargo needs reefer-capable voyages, high-value cargo is limited in the number of transshipments. Hardcoding those rules into `RoutingService` means a release for every new regulation. A knowledge level makes them data that composes with the operational model:

```kotlin
// Knowledge level: categories of cargo and the routing policy for each.
class CargoCategory(val code: String, val routingPolicy: RoutingPolicy)

class RoutingPolicy(
    val prohibitedTransshipmentPoints: Set<UnLocode>,
    val maxTransshipments: Int,
    val requiredVoyageCapability: VoyageCapability?,
) {
    fun permits(itinerary: Itinerary): Boolean =
        itinerary.legs.size - 1 <= maxTransshipments &&
        itinerary.transshipmentPoints().none { it in prohibitedTransshipmentPoints } &&
        (requiredVoyageCapability == null ||
            itinerary.legs.all { it.voyage.has(requiredVoyageCapability) })
}

// Operational level: the routing service consults the knowledge level.
class RoutingService(private val graph: TransportGraph) {
    fun candidates(cargo: Cargo): List<Itinerary> =
        graph.routesSatisfying(cargo.routeSpecification)
            .filter { cargo.category.routingPolicy.permits(it) }
}
```

```
      KNOWLEDGE LEVEL                         OPERATIONAL LEVEL
  +--------------------+                  +--------------------+
  | EmployeeType       |<-----------------| Employee           |
  |  -> RetirementPlan |    "is of type"  |                    |
  +--------------------+                  +--------------------+
  | CargoCategory      |<-----------------| Cargo              |
  |  -> RoutingPolicy  |   "governed by"  |  -> Itinerary      |
  +--------------------+                  +--------------------+
     changes rarely,                         changes constantly,
     edited by admins                        driven by operations
```

Notice what stays in code: `PayCalculation` and the shape of `RoutingPolicy` are coded concepts. The knowledge level configures *parameters and associations* among concepts the model already understands. It does not try to let users invent arbitrary new behaviour. That restraint is what keeps a knowledge level from turning into a general-purpose rules engine.

Evans also points out a subtle issue: knowledge-level objects referenced by operational objects need careful change management. Changing a `RetirementPlan` affects every employee of that type, possibly retroactively. Versioning knowledge-level objects, or giving them effective dates, is common.

### Evans vs. Vernon

Evans and Fowler supply the pattern; Vernon does not treat it. Modern practice has kept the idea under other names. Configurable product catalogues (product types with attribute schemas), insurance and banking product configurators, feature-flag and entitlement systems, pricing rule tables, and multi-tenant SaaS settings are knowledge levels. In SaaSOvation, a Tenant's subscription tier determining which features and limits apply is a small knowledge level in the Identity and Access context. The main modern lesson is a caution: many organisations went from a disciplined knowledge level to a full rules engine (Drools, BRMS platforms, low-code decision tables) and discovered that rules nobody can test or version are worse than rules in code. The knowledge level works best when its vocabulary is small, typed and part of the domain model.

### Proper Use Cases

- Insurance product configuration: product types define coverage options, rating factors and eligibility; policies are operational instances.
- Payroll and benefits: employee categories carry pay rules, plans and accrual policies, as in Evans's example.
- Cargo or freight routing where commodity categories carry regulatory routing constraints that compliance staff update.
- E-commerce catalogues: product types define attribute schemas and validation; products are instances.
- SaaS entitlements: plans define features, quotas and limits; tenants reference a plan.
- Telecom tariffs and rating: tariff plans as knowledge level, call records and bills as operations.

### When Not to Use / Pitfalls

- **Inner-platform effect.** Making the knowledge level so general that it becomes a programming language, badly reimplemented.
- **Rules engine by default.** Reaching for a BRMS when a dozen typed policy objects would do.
- **Untested configuration.** Knowledge-level changes are effectively code changes; they need validation, review and tests.
- **Retroactive surprises.** Editing a shared knowledge object silently changes historical calculations; use versioning or effective dating.
- **Stable rules.** If the rules change once every few years, hardcode them. Flexibility you never use is pure cost.
- **Mixing levels.** Operational state leaking into knowledge objects (or vice versa) defeats the separation.

### Implementation Notes

- Store knowledge-level objects as reference data with explicit versions or effective-date ranges; operational records should reference the version they were evaluated under.
- In JPA or EF Core, model knowledge-level objects as their own aggregates referenced by identity, and cache them aggressively; they are read-heavy.
- Express policies as [Specification](08-supple-design.md#specification) objects or small strategy hierarchies so they are composable and unit-testable.
- Validate configuration on write. A JSON Schema or a typed parser at the admin boundary prevents invalid knowledge from ever being stored.
- Test with property-based tests: for any valid policy and itinerary, `permits` must agree with an independently written oracle.
- If you do adopt a rules engine or decision tables (DMN), keep the engine behind a domain interface so that the model, not the engine, owns the vocabulary.

### Related Patterns

- [Responsibility Layers](#responsibility-layers): the knowledge level often occupies the Policy layer.
- [Specification](08-supple-design.md#specification): a natural shape for knowledge-level rules.
- [Declarative Design](08-supple-design.md#declarative-design): the knowledge level is declarative configuration of the model.
- [Making Implicit Concepts Explicit](08-supple-design.md#making-implicit-concepts-explicit): EmployeeType and CargoCategory are implicit concepts made explicit.
- [Value Objects](03-entities-and-value-objects.md#value-objects): many knowledge-level parameters are values.

---

## Pluggable Component Framework

> **Intent:** Once a domain is deeply understood, distill an abstract core of interfaces and interactions and build a framework in which diverse implementations can be substituted freely.
> **Sources:** Evans ch. 16; DDD Reference

### Problem

Several applications or teams must interoperate around a shared domain, yet each is built on its own model. Every pair of components needs custom translation, which grows quadratically with the number of components. Alternatively, everyone shares one big model, which forces all teams to coordinate on every change and prevents any one team from innovating.

### Forces

- Components should be interchangeable so organisations can mix vendors or implementations.
- A shared interface must be stable, which requires a mature understanding of the domain.
- A framework constrains implementers; that constraint helps interoperability but limits modelling freedom.
- Building a good framework is expensive, and building a bad one is worse than having none.

### Solution

Distill an [Abstract Core](11-distillation.md#abstract-core) of interfaces and interactions, and create a framework that allows diverse implementations of those interfaces to be freely substituted. Any application may use the components as long as it operates strictly through the interfaces of the abstract core. The framework's interfaces form a [Shared Kernel](10-context-mapping.md#shared-kernel) among component teams, and often a [Published Language](10-context-mapping.md#published-language) for outsiders.

Evans illustrates the pattern with an industry-wide framework for semiconductor manufacturing execution, in which vendors could supply interchangeable components for factory functions such as equipment and material tracking. The essential point is the hub-and-spoke shape: components plug into a central framework, not into each other.

```mermaid
flowchart TB
    subgraph Core[Abstract core: interfaces + interaction protocol]
        I1[RouteFinder]
        I2[CarrierBooking]
        I3[HandlingEventSource]
    end
    A[Graph-based<br/>route finder] --> I1
    B[External optimisation<br/>service adapter] --> I1
    C[Ocean carrier<br/>EDI adapter] --> I2
    D[Rail carrier<br/>API adapter] --> I2
    E[Port terminal<br/>feed] --> I3
    F[Mobile scanner<br/>app] --> I3
```

A cargo-shipping framework might define the core like this:

```typescript
// Abstract core: the only contract components and the host share.
export interface RouteFinder {
  readonly id: string;
  findRoutes(spec: RouteSpecification): Promise<ReadonlyArray<Itinerary>>;
}

export interface CarrierBooking {
  readonly carrierCode: string;
  supports(leg: Leg): boolean;
  reserve(leg: Leg, cargo: CargoSnapshot): Promise<Result<Reservation, BookingRejected>>;
}

export interface HandlingEventSource {
  subscribe(handler: (e: HandlingEvent) => Promise<void>): Unsubscribe;
}

// Host: depends only on the core, never on any plug-in implementation.
export class BookingOrchestrator {
  constructor(
    private readonly finders: ReadonlyArray<RouteFinder>,
    private readonly carriers: ReadonlyArray<CarrierBooking>,
  ) {}

  async book(cargo: Cargo): Promise<Result<Itinerary, NoBookableRoute>> {
    const routes = (await Promise.all(this.finders.map(f => f.findRoutes(cargo.routeSpecification)))).flat();
    for (const itinerary of routes) {
      const carriersPerLeg = itinerary.legs.map(leg => this.carriers.find(c => c.supports(leg)));
      if (carriersPerLeg.every(Boolean)) return ok(itinerary);
    }
    return err(new NoBookableRoute(cargo.trackingId));
  }
}
```

Evans is explicit about the costs. The pattern is hard to apply because it needs a precise understanding of the domain to design the interfaces; it is one of the most demanding of all the patterns. It also restricts the components: each must conform to the abstract core's model, so a component that needs a radically different model cannot use the framework without its own translation. In Evans's ordering, a pluggable component framework should come only after several applications have been built in the domain and the abstract core has been tested against real variation. Built prematurely, it fixes the team's early misunderstandings into an interface that everyone must implement.

### Evans vs. Vernon

Evans names and cautions about the pattern. Vernon does not treat it as a strategic pattern, though his [Open Host Service](10-context-mapping.md#open-host-service) and [Published Language](10-context-mapping.md#published-language) discussion and his port-and-adapter architecture cover adjacent ground. Modern practice has embraced plug-in frameworks widely, but mostly for *technical* or *integration* concerns (IDE extensions, Kubernetes operators and CRDs, payment-provider adapters, Backstage plug-ins) rather than for a rich domain model. Where domain-level plug-in frameworks exist (industry standards in manufacturing, healthcare interoperability, open banking APIs), they typically came from consortia after years of real-world experience, which supports Evans's advice about timing.

### Proper Use Cases

- A logistics platform that must integrate dozens of carriers, each behind the same booking and tracking interfaces.
- Manufacturing execution systems where equipment vendors supply interchangeable station controllers through an industry-standard interface.
- A payments core with pluggable payment-method providers (cards, bank transfers, wallets) behind one authorisation and capture contract.
- A product line of similar applications (several regional booking systems, white-label variants) sharing a core and differing by plug-ins.
- A pricing or routing engine where the optimisation algorithm is swappable, so data science teams can ship new solvers without touching the booking flow.

### When Not to Use / Pitfalls

- **Premature frameworks.** Building the framework before the second or third real implementation exists. Extract it; do not design it in advance.
- **Lowest-common-denominator interfaces.** A core so general that every plug-in must smuggle its real data through untyped maps.
- **Framework for dummies.** Evans warns against frameworks designed on the assumption that application developers cannot handle the domain; they produce rigid, hollow designs.
- **Hidden coupling.** Plug-ins that depend on each other, or on host internals, turn hub-and-spoke back into a web.
- **A single implementation.** If only one implementation will ever exist, the abstraction is overhead.

### Implementation Notes

- Version the core contract explicitly and follow compatibility rules such as those in Forward and Backward Compatibility (see the `designing-data-intensive-applications` skill).
- Use contract tests: one shared test suite every plug-in must pass (a TCK, in Java terms). This is the most effective tool for keeping plug-ins substitutable.
- Discovery mechanisms: Java `ServiceLoader`, Spring auto-configuration, .NET `IServiceCollection` registration, OSGi for strong isolation, or dynamic `import()` with a registry in TypeScript.
- For out-of-process plug-ins, define the core as a published schema (OpenAPI, gRPC, AsyncAPI) and treat it as a [Published Language](10-context-mapping.md#published-language).
- Keep translation inside each plug-in, in the style of an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer), so the core never learns any vendor's model.

### Related Patterns

- [Abstract Core](11-distillation.md#abstract-core): the framework is an abstract core made operational.
- [Shared Kernel](10-context-mapping.md#shared-kernel): the framework's interfaces are shared and jointly owned.
- [Published Language](10-context-mapping.md#published-language): the protocol plug-ins speak.
- [Hexagonal Architecture](02-architecture.md#hexagonal-architecture): ports and adapters are pluggable components at application scale.
- Canonical Data Model (see the `enterprise-integration-patterns` skill): the messaging analogue of a shared core model.

---

## Bringing the Strategy Together

Evans's chapter 17 argues that the three strategic tools, context mapping (chapter 14), distillation (chapter 15) and large-scale structure (chapter 16), are not alternatives. They answer different questions and work best together.

**Combining large-scale structure with bounded contexts.** A large-scale structure can operate at different scopes. It can organise the model *inside* one bounded context, as responsibility layers inside a big shipping model do. It can also organise the relationships *among* contexts: each context can be assigned to a layer, so that the context map itself has a direction. Contexts at the Potential level supply those at the Operations level, and so on. A structure can also explain contexts that do not fit the model at all, for instance a legacy system that sits outside the structure but is mapped in through an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer).

**Combining large-scale structure with distillation.** The structure and the [Core Domain](11-distillation.md#core-domain) inform each other. The structure tells you where the core sits relative to everything else; in the shipping example the core might be the Commitment and Operations work around routing and booking. Distillation, in turn, reduces what the structure must organise: once [Generic Subdomains](11-distillation.md#generic-subdomains) and [Cohesive Mechanisms](11-distillation.md#cohesive-mechanisms) are factored out, the structure only has to make sense of what remains.

**Assessment first.** Before setting strategy, Evans suggests taking stock: draw a context map and check whether it is consistent; check whether a usable ubiquitous language exists; identify the core domain and whether a vision statement exists; assess whether the technology supports model-driven design; and ask whether the developers have the necessary skills and whether they care about the domain.

**Who sets the strategy.** Evans contrasts two routes and is wary of the traditional one. Strategy can **emerge from application development**: a team self-organises, notices structure, and the decision propagates because the developers made it. On a large project with many teams, a **customer-focused architecture team** can help, provided it works as a peer to the application teams: collecting patterns from them, building consensus, and feeding back what it learns. What fails is an ivory-tower group handing down designs.

**Essentials of strategic design decision making.** Evans lists principles that keep strategy from detaching from reality. Paraphrased:

1. **Decisions must reach the entire team.** A strategy nobody follows is fiction. The structure has to be known, understood and accepted by the developers applying it, which usually means they had a hand in it.
2. **The decision process must absorb feedback.** Strategy should be informed by what the application teams learn as they build. Large structures and frameworks that cannot be adjusted in response to real use are a liability.
3. **The plan must allow for evolution.** Evolving Order applies to the strategy itself. Teams should expect to revise the structure, and the plan should not depend on it being right the first time.
4. **Architecture teams must not take all the best people.** Strategic design needs strong developers, but stripping the application teams of talent leaves the code to people with less experience, and the strategy will not survive contact with it.
5. **Strategic design requires minimalism and humility.** Prefer the smallest structure that helps; keep in mind that the people choosing it can be wrong.
6. **Objects are specialists; developers are generalists.** Good design gives objects narrow, crisp responsibilities, but people should not be confined to narrow roles; separating "modellers" from "coders" damages both.

Two further warnings close the argument. The same principles apply to **technical frameworks**: do not build frameworks for developers you assume are not capable, and do not let a framework dictate the domain model. And **beware the master plan**: Evans draws on Christopher Alexander's critique of master planning in architecture and urban design, where comprehensive up-front plans were found to produce worse communities than incremental growth guided by shared principles. The same holds for software. In the spirit of [Hands-On Modelers](01-knowledge-and-language.md#hands-on-modelers), the people setting strategy must stay close enough to the code, ideally writing some of it, to feel the consequences of their own decisions.

---

## Large-Scale Structure Today

The ideas in chapter 16 are alive, but rarely under Evans's names.

**Platform engineering** is the closest modern descendant of the customer-focused architecture team. Good platform teams treat internal developers as customers, extract "golden paths" from practices already proven in several teams, and accept feedback through adoption metrics. That is Evolving Order applied to infrastructure. Bad platform teams repeat the master-plan mistake: mandatory templates designed in advance, abstractions that fight the domain, and adoption by decree.

**Plug-in architectures** are everywhere: Kubernetes controllers and CRDs, IDE and browser extension models, Backstage plug-ins, payment-provider and carrier adapters, and model-provider abstractions in AI toolkits. Most of them are pluggable component frameworks for *technical* or *integration* concerns. Evans's caution transfers directly: the successful ones were extracted after many implementations existed, and they rely on contract tests and versioned interfaces.

**Product-line engineering** (software product lines, variability management, white-label platforms) is where Knowledge Level and Pluggable Component Framework meet. A product line typically has a stable core, a configuration model describing variants (a knowledge level), and extension points for behaviour that configuration cannot express (plug-ins). Configurable product systems in insurance, telecom and banking, and multi-tenant SaaS with plan-based entitlements, are knowledge levels in everything but name.

**Responsibility layers turned into contexts.** In service-based systems, the potential/operations/commitment/policy distinction often reappears as the decomposition of contexts and services, with events flowing from lower to higher layers. Teams that Decompose by Subdomain (see the `microservices-patterns` skill) frequently arrive at this layering without naming it, and naming it helps keep dependencies acyclic.

**Why these are the least-adopted DDD patterns.** Several reasons reinforce each other:

- **They solve a problem that bounded contexts mostly absorbed.** Chapter 16 was written for a world of single, large models. Once splitting into contexts and services became cheap and normal, "make one giant model comprehensible" stopped being the default problem.
- **They pay off only at scale.** A structure is useful when a system is too large for anyone to hold in their head. Most teams adopting DDD work on a few contexts of modest size.
- **They are hard to get right and costly to get wrong.** Evans himself says to wait for the structure to emerge, and many projects never reach that point.
- **The books moved on.** Vernon's *IDDD* and the practitioner literature since have focused on aggregates, events and context mapping. Evans has also said publicly that, in hindsight, the strategic material, particularly bounded contexts, deserved more prominence than its placement late in the book suggested, and large-scale structure was the part that got the least attention in practice.
- **Their vocabulary is unfamiliar.** "Knowledge level" and "responsibility layers" sound academic, while "configuration model", "plug-in" and "platform" are what teams already say.

The practical takeaway: do not start with these patterns. Start with a [Context Map](10-context-mapping.md#context-map) and a clear [Core Domain](11-distillation.md#core-domain). When a large context or a family of contexts becomes hard to reason about, look for a structure that is already half-present in the code, name it in the ubiquitous language, enforce it lightly with tests, and expect to change it.

---

[← Back to Overview](00-overview.md)
