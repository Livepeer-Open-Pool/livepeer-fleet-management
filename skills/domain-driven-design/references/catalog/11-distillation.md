# Distillation

A large model treats every part of the domain as equally important, so the part that actually makes the business valuable gets buried under accounting rules, time-zone conversions and permission checks. Evans's Distillation (ch. 15) separates that essence from everything else, the way a chemist distills a mixture to isolate what matters. It starts with naming the Core Domain and pushing Generic Subdomains aside. A Domain Vision Statement and a Highlighted Core then make the core visible, and Cohesive Mechanisms, Segregated Core and Abstract Core restructure the code so the core stands apart. Vernon applies the first two patterns heavily and largely leaves the rest to Evans, while Wardley maps and the Core Domain Chart give the ideas a sharper strategic edge today.

**Patterns in this file:**

- [Core Domain](#core-domain)
- [Generic Subdomains](#generic-subdomains)
- [Domain Vision Statement](#domain-vision-statement)
- [Highlighted Core](#highlighted-core)
- [Cohesive Mechanisms](#cohesive-mechanisms)
- [Segregated Core](#segregated-core)
- [Abstract Core](#abstract-core)
- [Distillation as Strategy](#distillation-as-strategy) (closing)

## Core Domain

> **Intent:** Identify the small part of the model that gives the business its competitive advantage, make it the focus of your best talent and deepest modeling, and keep it small.
> **Sources:** Evans ch. 15; Vernon ch. 2; Vernon, *DDD Distilled*; DDD Reference

### Problem

On most projects, the strongest engineers gravitate toward technically interesting work such as frameworks, infrastructure and clever persistence layers, while the business-critical model is left to whoever is available. The result is a sophisticated plugin architecture wrapped around a naive, anemic model of the thing customers actually pay for. Symptoms: the pricing or routing logic lives in stored procedures and `if` chains nobody dares touch. Domain experts talk to junior developers. Roadmaps are dominated by generic features that competitors already have.

### Forces

- Resources are finite, so not every part of the system can get deep modeling.
- Developers' career incentives favor transferable technical skills over domain knowledge.
- The core is often the hardest part to model and the hardest to staff.
- What counts as differentiating changes with the market.
- Keeping the core small conflicts with the natural tendency for models to accrete.

### Solution

Boil the model down. Find the **Core Domain**, the concepts and behavior that distinguish this business and make the system worth building, and make it small. Put the most skilled people on it, recruit domain expertise for it, and apply the full toolset there: [Knowledge Crunching](01-knowledge-and-language.md#knowledge-crunching), [Intention-Revealing Interfaces](08-supple-design.md#intention-revealing-interfaces) and continual [Refactoring Toward Deeper Insight](08-supple-design.md#refactoring-toward-deeper-insight). Everything else gets "good enough" treatment.

In the cargo system, the core isn't tracking parcels; any carrier can do that. The core is **booking and routing**: matching a `RouteSpecification` against voyage capacity and producing an `Itinerary` that satisfies customer deadlines while maximizing utilization, including policies like overbooking. In SaaSOvation, the core is ProjectOvation's agile project model (`Product`, `BacklogItem`, `Sprint`, `Release`), not forums and not user management.

```java
// Core: rich, intention-revealing, heavily invested in.
public class Cargo {
    private RouteSpecification routeSpecification;
    private Itinerary itinerary;
    private Delivery delivery;

    public void specifyNewRoute(RouteSpecification spec) {
        this.routeSpecification = Objects.requireNonNull(spec);
        this.delivery = delivery.updateOnRouting(spec, itinerary);
    }

    public void assignToRoute(Itinerary itinerary) {
        this.itinerary = Objects.requireNonNull(itinerary);
        this.delivery = delivery.updateOnRouting(routeSpecification, itinerary);
    }

    public boolean isMisrouted() {
        return !routeSpecification.isSatisfiedBy(itinerary);
    }
}

// Core policy made explicit: this is the kind of rule that differentiates a carrier.
public final class OverbookingPolicy {
    private final BigDecimal allowedRatio; // e.g. 1.10

    public boolean isAllowed(Cargo cargo, Voyage voyage) {
        var maxBooking = voyage.capacity().multiply(allowedRatio);
        return voyage.bookedCargoSize().add(cargo.size()).compareTo(maxBooking) <= 0;
    }
}
```

**Build vs. buy.** The classification drives sourcing directly. Core: build it, in-house, with your best people, because buying it means you differentiate on someone else's model. Everything else: prefer buying, open source or outsourcing. A team that builds its own identity server while licensing a generic routing engine for its core has it exactly backwards.

**Modern tools.** Two techniques have become standard for finding and defending the core:

- **Wardley mapping** places components on a value chain (vertical: visible to the user versus underlying) and an evolution axis (genesis → custom-built → product → commodity). Core domains usually sit in genesis or custom-built. Generic subdomains sit in product or commodity. The map makes visible *motion*: today's core is drifting toward commodity, and you need a new source of advantage.
- **The Core Domain Chart** (from the DDD-crew community) plots each bounded context by *business differentiation* (vertical) against *model complexity* (horizontal). High-differentiation, high-complexity contexts are core. Low differentiation with high complexity suggests buying. Low on both is supporting or generic. The chart is most useful when you plot the same contexts at different points in time, because you can see a context's role change, for example a core capability that competitors have caught up with.

```
 Business              ┌───────────────────┬────────────────────┐
 differentiation  high │ (rare: simple but │  CORE              │
                       │  differentiating) │  Booking & Routing │
                       ├───────────────────┼────────────────────┤
                  low  │  SUPPORTING /     │  GENERIC (buy)     │
                       │  GENERIC          │  Identity, Billing │
                       └───────────────────┴────────────────────┘
                              low                  high
                                  Model complexity
```

### Evans vs. Vernon

Evans introduces Core Domain as the first and most important distillation pattern, framed around focus and talent allocation. Vernon makes it the starting point of strategic design. In his account, you identify the core before drawing contexts, and the core domain should map to its own bounded context. That's how SaaSOvation separates Agile PM from Collaboration. Vernon is also more explicit that a business may have more than one core and that the core shifts over time. Modern practice (Khononov, Brandolini, the DDD-crew) contributes the quantitative and visual tools above, but the idea is still Evans's.

### Proper Use Cases

- A logistics startup deciding which of 14 planned services gets the two senior engineers who know freight: the routing and capacity context, not notifications.
- A bank's lending division identifying risk scoring as core, then taking it out of a vendor loan-origination package to build it in-house.
- An e-commerce company realizing that recommendations and dynamic pricing are core, while checkout is generic. It then moves checkout to a hosted platform.
- A SaaS vendor (like SaaSOvation) choosing to invest in the agile planning model and buy identity from an OIDC provider.
- An annual strategy review re-plotting the Core Domain Chart and seeing that a former core feature is now table stakes. That frees people for a new differentiator.

### When Not to Use / Pitfalls

- **"Everything is core."** If it's all core, nothing is, and you've learned nothing.
- **Gold-plating the core into an architecture showcase.** Deep modeling means deep domain insight, not more layers.
- **A core with no domain experts available.** Without access to expertise, you can't distill. Fix that first.
- **Treating core as a team label for prestige.** Supporting-context teams become demoralized, and the classification becomes political.
- **Small CRUD apps.** If the whole system is a thin form over a database, there may be no meaningful core worth this ceremony.

### Implementation Notes

- Give the core context its own repository or module with the strictest quality gates: highest mutation-testing threshold (PIT, Stryker) and mandatory review by a modeler.
- Prefer plain domain code with no framework annotations in the core. JPA mappings live in XML or ORM configuration, or in a separate persistence model.
- Track business metrics tied to the core (routing utilization, deal win rate) in the same dashboards as engineering metrics, so investment can be justified.

### Related Patterns

- [Subdomains](09-bounded-contexts-and-subdomains.md#subdomains): the classification of which the core is the most important case.
- [Generic Subdomains](#generic-subdomains): what gets pushed out of the core.
- [Domain Vision Statement](#domain-vision-statement): the first step in making the core explicit.
- [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context): ideally the core gets its own.
- [Hands-On Modelers](01-knowledge-and-language.md#hands-on-modelers): the people to put on it.

## Generic Subdomains

> **Intent:** Recognize cohesive subdomains that are necessary but not specific to your business, factor them into separate modules or contexts, and give them lower priority than the core, preferably by not building them at all.
> **Sources:** Evans ch. 15; Vernon ch. 2; DDD Reference

### Problem

Generic problems are seductive. Time-zone arithmetic, double-entry accounting, organizational hierarchies, permission systems, currency conversion: they're well-defined, intellectually satisfying and easy to estimate. Teams spend months on them. The domain model then has generic concepts mixed in with core ones, and new team members can't tell whether `Organization` or `Voyage` is the heart of the system. Meanwhile the hand-rolled time-zone handling has DST bugs that a library solved a decade ago.

### Forces

- These subdomains are required; the system fails without them.
- Off-the-shelf solutions exist but bring their own model, licensing and integration costs.
- In-house builds give control but divert talent.
- Generic doesn't mean trivial. Some, like tax calculation, are hard.
- A generic model must still fit your needs well enough not to distort the core.

### Solution

Identify cohesive subdomains that aren't the motivation for the project. Factor them out into their own modules or contexts, free of any core concepts, and give them less priority. Evans lists four implementation options, roughly from least to most effort:

1. **Off-the-shelf solution:** buy or adopt a product or library. Fast and tested, but you take on its model, often warts included. Wrap it behind an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer).
2. **Published design or model:** implement it yourself from a well-documented model, such as an analysis pattern (Fowler's accounting or party patterns), an industry standard, or a reference schema. Evans points to analysis patterns (ch. 11) as a rich source.
3. **Outsourced implementation:** hand a well-specified, cohesive subdomain to another team or vendor, with an integration test suite as the contract.
4. **In-house implementation:** only when nothing else fits. Keep it minimal and avoid making it more general than you need.

In the cargo system, Evans identifies time zones as a clear generic subdomain. Today that means `java.time` and the IANA database, not custom code. In SaaSOvation, Identity and Access is generic. Vernon builds it as a sample context, but in reality it's a prime candidate for Keycloak, Auth0 or Entra ID.

```kotlin
// Core depends on a port named in its own language.
interface CollaboratorDirectory {
    fun moderatorOf(tenant: TenantId, userId: String): Moderator?
}

// Generic subdomain supplied by an off-the-shelf IdP, translated at the edge.
class OidcCollaboratorDirectory(private val idp: KeycloakAdminClient) : CollaboratorDirectory {
    override fun moderatorOf(tenant: TenantId, userId: String): Moderator? {
        val user = idp.realm(tenant.value).users().get(userId).toRepresentation() ?: return null
        val roles = idp.realm(tenant.value).users().get(userId).roles().realmLevel().listEffective()
        return if (roles.any { it.name == "forum-moderator" })
            Moderator(userId, "${user.firstName} ${user.lastName}", user.email)
        else null
    }
}
```

Evans also warns about two things. Generic doesn't mean reusable: build only what this system needs, not a framework for the world. And the generic subdomain is a good place to put less experienced developers *only* if it's genuinely low-risk. A homegrown financial ledger isn't low-risk.

### Evans vs. Vernon

Evans frames generic subdomains as a distillation technique, a way of decluttering the core. Vernon embeds them in the problem-space classification alongside core and supporting subdomains, and he emphasizes integration: generic subdomains usually become separate bounded contexts integrated through [Open Host Service](10-context-mapping.md#open-host-service) or anticorruption layers (Vernon ch. 13). In the decades since, the SaaS and open-source explosion has shifted the default heavily toward option 1. Building a generic subdomain in-house now needs explicit justification.

### Proper Use Cases

- Replacing a hand-built RBAC system with an OIDC provider plus a small authorization context (e.g. OpenFGA or Cedar policies) for domain-specific rules.
- Using Stripe Billing or Chargebee for subscription invoicing in a SaaS product whose core is analytics.
- Implementing a ledger from a published double-entry accounting model rather than inventing one, in a marketplace whose core is matching.
- Outsourcing address validation and geocoding to a vendor API, wrapped behind a `Location` translation in the cargo context.
- Isolating an in-house notification module (email, SMS, push) with no knowledge of cargo or backlogs, so it can later be swapped for a product.

### When Not to Use / Pitfalls

- **Misclassifying the core as generic.** For a payments company, billing is core. Generic is relative to *your* business.
- **Leaking the vendor model.** Using a CRM's `Opportunity` objects directly in your sales core makes the vendor your modeler.
- **Over-generalizing in-house builds.** A "universal workflow engine" built for one approval flow.
- **Ignoring total cost.** Off-the-shelf has licensing, upgrade and lock-in costs. Factor them in, but don't let them justify building generic code by default.

### Implementation Notes

- Always define the port in the consuming context's language; the adapter owns the vendor SDK.
- Contract-test the adapter against a sandbox or a recorded stub (WireMock, Pact) so vendor upgrades are caught.
- Keep generic code in separate modules with no imports from core packages, and enforce that with ArchUnit.

### Related Patterns

- [Core Domain](#core-domain): what generic subdomains are separated from.
- [Cohesive Mechanisms](#cohesive-mechanisms): similar offloading, but of computation rather than domain models.
- [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): protects the core from off-the-shelf models.
- [Subdomains](09-bounded-contexts-and-subdomains.md#subdomains): Vernon's classification that places generic alongside supporting and core.

## Domain Vision Statement

> **Intent:** Write a short description of the core domain and the value it brings, so that everyone shares a direction for the model from the start.
> **Sources:** Evans ch. 15; DDD Reference

### Problem

Early in a project, nobody can point to the core yet. The code doesn't exist, and the models in people's heads differ. Marketing describes the product, but marketing copy names features rather than the domain concepts that make them possible. Without a shared statement of what the model is *for*, every team optimizes locally, and arguments about scope have no anchor.

### Forces

- The core must be understood before it can be distilled in code.
- A long document won't be read. A slogan won't guide decisions.
- The statement must be about the *model's* value, not the product's market positioning.

### Solution

Write about a page describing the core domain and the value it will bring, the "value proposition" of the model. Leave out anything that doesn't distinguish this domain from others. Show how the domain model serves and balances diverse interests. Write it early and revise it as insight deepens. It isn't a requirements document and it doesn't describe implementation. It sets direction.

```
CARGO BOOKING AND ROUTING: Domain Vision Statement (v3)

Our advantage is filling ships profitably while keeping delivery promises.
The model represents a customer's goal as a RouteSpecification (origin,
destination, arrival deadline) independently of any particular route, so
that cargo can be rerouted when voyages change without renegotiating the
booking. Itineraries are derived from voyage schedules and validated
against the specification at every handling event, which lets us detect
misdirected cargo within one port call. Booking decisions incorporate an
explicit overbooking policy tuned per trade lane, which is our key lever
on utilization.

Not in scope of this model: customs documentation, invoicing, user
management, time-zone handling (all generic or supporting).
```

A ProjectOvation equivalent would emphasize how the model lets product owners plan releases from a prioritized backlog of items committed to time-boxed sprints, and *not* mention forums or user accounts.

### Evans vs. Vernon

This pattern is Evans's. Vernon doesn't treat it as a named pattern, though his strategic-design guidance (identifying the core with business stakeholders before modeling) serves the same purpose. Modern equivalents include the "purpose" and "strategic classification" sections of the Bounded Context Canvas, and product-vision boards in agile practice.

### Proper Use Cases

- The first week of a greenfield project, written jointly by the lead modeler and the business sponsor.
- A legacy rewrite, to stop the new system from becoming a feature-for-feature clone of the old one.
- Onboarding: new developers read it before the code.
- Scope disputes: "does this feature serve the vision statement's core?" settles many arguments quickly.

### When Not to Use / Pitfalls

- Writing marketing copy ("best-in-class, AI-powered...") instead of model value.
- Letting it go stale. Revise it whenever a modeling breakthrough changes the core.
- Making it long. If it runs past a page, it has become a distillation document.

### Implementation Notes

- Keep it in the repository root of the core context (`VISION.md`) under version control, so changes are reviewed like code.

### Related Patterns

- [Core Domain](#core-domain): the subject of the statement.
- [Highlighted Core](#highlighted-core): the next, more detailed step.
- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language): the statement should be written in it.

## Highlighted Core

> **Intent:** Make the core domain easy to find within the existing model, either with a short distillation document or by flagging core elements directly in the code.
> **Sources:** Evans ch. 15; DDD Reference

### Problem

A vision statement says what the core is in the abstract, but a developer opening a 900-class codebase still can't tell which classes embody it. Knowing the core is "routing" doesn't tell you whether `LegSequenceNormalizer` is part of it. Without that map, refactoring effort goes to the wrong places and core changes get the same casual review as UI tweaks.

### Forces

- Restructuring the code to separate the core (Segregated Core) is expensive and may not be justified yet.
- Documentation drifts from code.
- Markers in code are always current but give no narrative.

### Solution

Evans offers two complementary techniques, both cheap compared with restructuring:

**Distillation document.** A short document, a few pages at most, describing the core elements and their primary interactions. It's a guide into the model, not a substitute for it. It answers "what are the key concepts and how do they collaborate?" with a few diagrams. Evans adds a process rule: a change that affects the distillation document requires consultation with the team, because it's a change to the core.

**Flagged core.** Mark each element of the core within the primary repository, without trying to explain its role. The developer simply sees that it's core. In Evans's day this meant comments or tool-specific tags. Today it means annotations or metadata that tooling can query.

```java
@Retention(RetentionPolicy.CLASS)
@Target({ElementType.TYPE, ElementType.PACKAGE})
public @interface CoreDomain {
    String concept() default "";
}

@CoreDomain(concept = "Route specification")
public final class RouteSpecification implements Specification<Itinerary> { /* ... */ }

@CoreDomain(concept = "Itinerary")
public final class Itinerary { /* ... */ }
```

```java
// Make the flag operational: core classes must not depend on infrastructure.
@ArchTest
static final ArchRule core_is_pure =
    classes().that().areAnnotatedWith(CoreDomain.class)
        .should().onlyDependOnClassesThat()
        .resideInAnyPackage("java..", "..cargo.domain..");
```

A CODEOWNERS entry that routes changes to `@CoreDomain` files to the senior modelers puts Evans's "consult before changing" rule into practice.

### Evans vs. Vernon

This pattern belongs to Evans. Vernon doesn't cover it explicitly. He separates the core into its own bounded context instead, which highlights it by construction at a coarser granularity. Inside a large context, the finer-grained flagging is still useful.

### Proper Use Cases

- A monolith where the core can't yet be extracted: flag core classes so reviews and test-coverage targets can concentrate there.
- Onboarding: a three-page distillation document with one diagram of `Cargo`/`Itinerary`/`RouteSpecification`/`HandlingEvent` interactions.
- Prioritizing refactoring: a report of flagged classes with the highest churn and complexity is the refactoring backlog.
- Audits or compliance reviews needing to know where the business-critical rules live.

### When Not to Use / Pitfalls

- Flagging so much that the flag means nothing.
- A distillation document that grows into a full design spec.
- Flags with no consequence. Tie them to review rules or architecture tests.

### Implementation Notes

- In TypeScript, use a JSDoc tag (`@core`) plus a lint rule, or keep core files under a `core/` folder recognized by dependency-cruiser. In .NET, use an attribute plus NetArchTest.

### Related Patterns

- [Domain Vision Statement](#domain-vision-statement): the shorter, more abstract precursor.
- [Segregated Core](#segregated-core): the structural step when highlighting isn't enough.
- [Intention-Revealing Interfaces](08-supple-design.md#intention-revealing-interfaces): core elements especially need them.

## Cohesive Mechanisms

> **Intent:** Extract a conceptually cohesive computational mechanism into a separate lightweight framework with an intention-revealing interface, so the core expresses *what* while the mechanism handles *how*.
> **Sources:** Evans ch. 15; DDD Reference

### Problem

Core models often need sophisticated algorithms: graph traversal, constraint solving, interval arithmetic, scheduling. When the algorithm is woven into the domain objects, the model gets lost in loops and data structures. A reader of `OrgChart` sees breadth-first search, visited sets and cycle detection instead of reporting relationships. Domain experts can't recognize their concepts, and the algorithm can't be tested or optimized independently.

### Forces

- The algorithm is necessary, and may be subtle and performance-critical.
- Its concepts (nodes, edges, paths) aren't the domain's concepts.
- Separating it adds an abstraction layer.
- Sometimes the algorithm *is* the competitive advantage.

### Solution

Partition the mechanism into a separate framework, often a module or small library, with an interface that reveals its purpose. The core model then states the problem in domain terms and delegates the computation.

Evans's example is an organization chart. Questions like "who is in this person's chain of command?" or "are these two people in the same reporting line?" are graph-traversal problems. Rather than putting traversal logic in `Employee` and `Department`, extract a small graph framework (nodes, edges, traversal, path queries) and have the org-chart model describe *which* relationships form the graph.

```java
// Mechanism: knows nothing about employees.
public interface DirectedGraph<N> {
    Set<N> successors(N node);
}

public final class GraphTraversal {
    public static <N> List<N> pathToRoot(DirectedGraph<N> g, N start) {
        var path = new ArrayList<N>();
        var seen = new HashSet<N>();
        N current = start;
        while (current != null && seen.add(current)) {
            path.add(current);
            current = g.successors(current).stream().findFirst().orElse(null);
        }
        return List.copyOf(path);
    }

    public static <N> boolean reachable(DirectedGraph<N> g, N from, N to) { /* BFS */ }
}

// Domain: speaks the language, delegates the how.
public class OrgChart {
    private final DirectedGraph<EmployeeId> reportsTo = id -> managerOf(id).stream().collect(toSet());

    public List<EmployeeId> chainOfCommand(EmployeeId employee) {
        return GraphTraversal.pathToRoot(reportsTo, employee);
    }

    public boolean isInReportingLine(EmployeeId subordinate, EmployeeId manager) {
        return GraphTraversal.reachable(reportsTo, subordinate, manager);
    }
}
```

In the cargo domain, the same shape appears when route-finding over the voyage network is extracted into a graph-search mechanism. The `RoutingService` states constraints in domain terms (a `RouteSpecification`) and translates the result into an `Itinerary` of `Leg`s.

**Mechanisms vs. generic subdomains.** Both remove things from the core. A generic subdomain is a *model* of some part of the world (accounting, time zones) that isn't your focus. A cohesive mechanism isn't a model of the domain at all. It's a computational solution with its own formal concepts. Evans also notes the exception: when the mechanism is itself proprietary and differentiating (a unique routing optimization, say), it belongs in the core, though it should still be cleanly separated from the declarative model.

### Evans vs. Vernon

This pattern is Evans's alone. Vernon doesn't discuss it. Its spirit runs through his advice to keep domain services focused and to push technical concerns out of aggregates. Modern practice often realizes mechanisms as off-the-shelf libraries (JGraphT, OR-Tools, Timefold/OptaPlanner, rules engines), which turns many cohesive mechanisms into a buy decision.

### Proper Use Cases

- Org-chart or approval-chain queries backed by a small graph library or JGraphT.
- Vehicle or cargo routing that delegates search to OR-Tools or a custom Dijkstra module, while the domain expresses constraints.
- Employee rostering where the domain defines shifts and rules and a constraint solver (Timefold) does the search.
- Calendar or availability calculations extracted into an interval-arithmetic module.
- Pricing rules expressed as domain specifications and evaluated by a small expression-evaluation mechanism.

### When Not to Use / Pitfalls

- Extracting trivial loops into "frameworks". The mechanism must be conceptually cohesive and non-trivial.
- Letting mechanism vocabulary (nodes, vertices) leak back into the domain API.
- Building a general-purpose framework when a library exists.
- Separating an algorithm that *is* the domain insight so far that domain experts can't reason about it.

### Implementation Notes

- Package mechanisms in their own module with no domain imports, and test them with property-based tests (jqwik, fast-check, Kotest property) because their contracts are mathematical.
- Domain tests then mock or use the real mechanism and assert only domain outcomes.

### Related Patterns

- [Generic Subdomains](#generic-subdomains): the model-level counterpart.
- [Declarative Design](08-supple-design.md#declarative-design): mechanisms are often what make a declarative domain API possible.
- [Domain Services](04-services-and-modules.md#domain-services): the usual bridge between model and mechanism.
- [Segregated Core](#segregated-core): removing mechanisms is often the first step toward it.

## Segregated Core

> **Intent:** Refactor the model so that core concepts live in a separate module, apart from the supporting elements that currently surround them, even at the cost of some coupling elsewhere.
> **Sources:** Evans ch. 15; DDD Reference

### Problem

The core is identified and even flagged, but structurally it's still tangled with supporting code. The `cargo` package contains `Cargo` and `Itinerary` alongside report formatters, EDI parsers and customer-notification templates. Changes to the core require wading through unrelated code. Dependencies run in every direction, so the core can't be reasoned about, tested or evolved on its own.

### Forces

- Separation clarifies the core and enables focused work.
- Relocating code touches many files, and it may *increase* coupling between the core and the moved-out parts, because some previously local calls now cross a module boundary.
- The team needs enough domain insight to know what belongs where.
- Large refactorings compete with feature work.

### Solution

Refactor the model to separate the core concepts from supporting players, including ill-defined ones, and strengthen the core's cohesion while reducing its coupling to other code. Factor generic or supporting elements into other objects and packages, even if that means refactoring tightly coupled code. Evans outlines the steps:

1. Identify a core subdomain (from the distillation document, say).
2. Move related classes into a new module named for the concept.
3. Refactor code to sever data and functionality not directly expressing the concept, moving it to other (possibly new) packages.
4. Refactor the newly segregated core to simplify its relationships and make it more intention-revealing.
5. Repeat for other core subdomains until the segregated core is complete.

```
 Before                               After
 cargo/                               cargo/core/            (Segregated Core)
   Cargo, Itinerary, Leg                Cargo, Itinerary, Leg,
   RouteSpecification                   RouteSpecification, Delivery,
   CargoReportFormatter                 OverbookingPolicy
   EdiCargoParser                     cargo/reporting/       (supporting)
   CustomerNotifier                     CargoReportFormatter
   Delivery, OverbookingPolicy        cargo/edi/             (supporting, ACL)
                                        EdiCargoParser
                                      notification/          (generic)
                                        CustomerNotifier
```

The dependency rule after segregation: supporting modules depend on the core, and the core depends on nothing but its own abstractions and the language runtime.

Evans is candid about the cost. Segregation is a large refactoring, worth it when the system is big and the core is central enough that clarity pays back. Smaller systems may only need a Highlighted Core.

### Evans vs. Vernon

Evans describes segregation *within* a bounded context, at the module level. Vernon's approach typically goes one step further. He'd make the core its own bounded context (as with SaaSOvation's Agile PM context), which gives physical segregation, separate teams and separate deployment. Evans's version is still the right tool when the core can't be pulled out of a monolith yet, and it's the natural precursor to extracting a context later.

### Proper Use Cases

- A modular monolith where the core is mixed into feature folders: segregate it into a `core` Gradle/Maven module that others depend on.
- Preparing for microservice extraction: segregate first inside the monolith, prove the boundary with architecture tests, then extract.
- A rewrite-avoidance strategy for legacy systems: gradually pull the core out of a ball of mud into a clean module behind an ACL.
- A team that wants to apply stricter quality gates (mutation testing, mandatory pairing) to core code only.

### When Not to Use / Pitfalls

- Segregating before the core is understood. You'll move the wrong things.
- Doing it as a big-bang refactoring on a busy codebase. Do it incrementally, one concept at a time.
- Calling a folder rename "segregation" while leaving the dependencies tangled.

### Implementation Notes

- Use build modules (Gradle subprojects, .NET projects, TS workspace packages) so the compiler rejects core-to-supporting imports, and back that with ArchUnit or dependency-cruiser cycle checks.
- Java Platform Module System or Kotlin `internal` visibility can hide supporting details from the core further.

### Related Patterns

- [Highlighted Core](#highlighted-core): the lighter-weight alternative.
- [Abstract Core](#abstract-core): goes further by extracting the core's abstractions.
- [Modules](04-services-and-modules.md#modules): the mechanism of segregation.
- [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context): Vernon's coarser-grained version.

## Abstract Core

> **Intent:** When the core's essential concepts are spread across many specialized subdomain modules, factor the most fundamental abstractions into a separate module of interfaces and abstract classes that captures the whole model's essential interactions.
> **Sources:** Evans ch. 15; DDD Reference

### Problem

In large systems, even a segregated core can be big, because many specialized subdomains each carry their own version of the essential concepts. The cargo company handles ocean, rail and truck transport, and each mode has its own module with its own legs, handling and capacity rules. The fundamental *interaction* (cargo moves along legs, handling events record progress, the route is checked against the specification) is repeated, and inconsistently, in every module. No single place shows the essential model, and modules depend on each other's concrete classes.

### Forces

- Specialized modules are legitimately different in detail.
- The underlying abstract model is shared and is the real insight.
- Extracting abstractions too early yields speculative generality.
- Polymorphism across modules must remain faithful to the domain, not just technically convenient.

### Solution

Identify the most fundamental differentiating concepts in the model and factor them into distinct classes, abstract classes or interfaces. Design this abstract model to express most of the interaction between significant components, and place it in its own module. Detailed, specialized implementation classes stay in their subdomain modules and depend on the abstract core, never the reverse.

```mermaid
flowchart TB
  subgraph AC["transport.core (Abstract Core)"]
    TL[TransportLeg interface]
    HE[HandlingEvent]
    RS[RouteSpecification]
    IT[Itinerary of TransportLeg]
  end
  OCEAN[transport.ocean<br/>VoyageLeg] --> TL
  RAIL[transport.rail<br/>RailLeg] --> TL
  ROAD[transport.road<br/>TruckLeg] --> TL
```

```kotlin
// Abstract core: the essential interactions, mode-independent.
interface TransportLeg {
    val from: UnLocode
    val to: UnLocode
    val departs: Instant
    val arrives: Instant
    fun canAccept(cargo: CargoSize): Boolean
}

class Itinerary(val legs: List<TransportLeg>) {
    fun isExpected(event: HandlingEvent): Boolean = when (event.type) {
        HandlingType.LOAD -> legs.any { it.from == event.location }
        HandlingType.UNLOAD -> legs.any { it.to == event.location }
        else -> true
    }
}

// Specialized module: ocean-specific detail lives here, not in the core.
data class VoyageLeg(
    val voyage: VoyageNumber,
    override val from: UnLocode, override val to: UnLocode,
    override val departs: Instant, override val arrives: Instant,
    private val teuAvailable: Int,
) : TransportLeg {
    override fun canAccept(cargo: CargoSize) = cargo.teu <= teuAvailable
}
```

Evans notes that this pattern demands deep understanding: the abstract core should emerge from [Refactoring Toward Deeper Insight](08-supple-design.md#refactoring-toward-deeper-insight), not from upfront design. When it works, it becomes the most valuable distillation artifact, a concise expression of the model that can be read in an afternoon.

**Segregated Core vs. Abstract Core.** A Segregated Core *moves* concrete core classes away from supporting code. An Abstract Core *extracts* the essential abstractions from across several specialized modules, leaving the concrete detail where it is. Segregation is about separating core from non-core. Abstraction is about separating the essential shape of the core from its specialized variants. A system may need one, both, or neither.

### Evans vs. Vernon

This pattern is Evans's. Vernon doesn't cover it, and his preference for small, separate bounded contexts means the specialized-modules situation often shows up as multiple contexts instead, integrated through a published language rather than shared abstractions. Within one large context, Evans's pattern still applies. It also echoes the dependency inversion principle and hexagonal architecture's emphasis on domain-owned abstractions.

### Proper Use Cases

- Multi-modal logistics, where ocean, rail and road modules share an itinerary and handling abstraction.
- An insurance platform where many product lines (auto, home, life) specialize a shared abstraction of policy, coverage and claim.
- A trading system where many instrument types implement a common position and valuation abstraction.
- A plugin-heavy product where the abstract core module becomes the stable API that plugins implement.

### When Not to Use / Pitfalls

- Inventing abstractions with a single implementation. That's speculative generality.
- Abstracting technical shape (`BaseEntity`, `AbstractService`) instead of domain concepts.
- Letting the abstract core accumulate convenience methods until it's as large as the specialized modules.

### Implementation Notes

- Publish the abstract core as its own module or package, with the strictest compatibility discipline. Breaking it breaks every specialization.
- Contract tests written once against the abstraction and run against every implementation (JUnit abstract test classes, Kotest factories) keep the specializations faithful.

### Related Patterns

- [Segregated Core](#segregated-core): the usual prior step.
- [Conceptual Contours](08-supple-design.md#conceptual-contours): good abstractions follow the domain's natural seams.
- [Pluggable Component Framework](12-large-scale-structure.md#pluggable-component-framework): a large-scale structure that grows from a mature abstract core.
- [Hexagonal Architecture](02-architecture.md#hexagonal-architecture): domain-owned abstractions at a different scale.

## Distillation as Strategy

Distillation reads like a set of code-organization techniques, but its real payoff is in management decisions. Once the core is named and visible, three decisions that are otherwise made by intuition or politics become reasoned:

**Team allocation.** Put the best developers and the most engaged domain experts on the core, and keep them there long enough to build deep knowledge. Evans is blunt that the usual pattern, where top technical talent works on infrastructure and generic frameworks, is backwards. Supporting contexts can be staffed by solid generalists. Generic subdomains need integrators more than modelers. Team Topologies gives modern vocabulary for this: stream-aligned teams own core contexts, while platform teams absorb generic capabilities.

**Outsourcing.** Distillation tells you what can safely leave the building. A cohesive, well-specified generic subdomain or mechanism, with an integration test suite as the contract, can be outsourced with little risk to the business. Outsourcing the core means outsourcing the knowledge that differentiates the business, and that knowledge doesn't come back when the contract ends.

**Buy vs. build.** Build the core. Buy, adopt or outsource the generic. Decide supporting subdomains case by case, leaning toward build when no product fits without distorting your model. Wardley maps add timing to this rule: components evolve toward commodity, so a capability you rightly built five years ago may now be cheaper to buy. That frees your best people for the next core. Re-plotting the Core Domain Chart each planning cycle catches those transitions.

The patterns form a progression of increasing investment: a [Domain Vision Statement](#domain-vision-statement) costs an afternoon, a [Highlighted Core](#highlighted-core) a few days, [Cohesive Mechanisms](#cohesive-mechanisms) and [Generic Subdomains](#generic-subdomains) a few sprints, and a [Segregated Core](#segregated-core) or [Abstract Core](#abstract-core) a sustained refactoring effort. Climb only as far as the system's size and the core's strategic weight justify. At every level the aim is the same: make the part of the software that matters most easy to see, easy to change, and staffed by the people best able to deepen it.

---

[← Back to Overview](00-overview.md)
