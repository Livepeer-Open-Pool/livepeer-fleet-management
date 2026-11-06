# Bounded Contexts and Subdomains

Every large system eventually holds several models. Trouble starts when a team pretends there is only one. Evans's answer in Part IV (Strategic Design) is to make model boundaries explicit: each model lives inside a Bounded Context, and inside that boundary the model and its language are kept unified through Continuous Integration. Vernon adds a vocabulary for the problem the software solves, the domain and its subdomains, and he insists that bounded contexts in the solution space be aligned with subdomains in the problem space. Read together, these three patterns answer the first strategic question on any DDD effort: where does one model stop and the next one begin?

**Patterns in this file:**

- [Bounded Context](#bounded-context)
- [Subdomains](#subdomains)
- [Continuous Integration](#continuous-integration)
- [Finding Boundaries](#finding-boundaries) (closing heuristics)

## Bounded Context

> **Intent:** Draw an explicit boundary around the part of the system in which one model and its ubiquitous language apply, and keep that model consistent within the boundary rather than across the whole enterprise.
> **Sources:** Evans ch. 14; Vernon ch. 2 and ch. 3; DDD Reference

### Problem

Without explicit boundaries, teams drift toward one of two failures. The first is the enterprise-wide "canonical" model: a single `Customer` class with 80 fields, half of them nullable because only billing, or shipping, or marketing ever sets them. Every change needs a meeting with five teams, and nobody can tell which invariants actually hold. The second is the unacknowledged split: two teams quietly use the same class or table with different meanings. One team treats `Product.status = ACTIVE` as "sellable" and another reads it as "visible in the catalog". The bugs that follow are hard to diagnose, because the code compiles and the tests pass on each side.

The deeper symptom is linguistic. When the same word means two things in the same codebase, conversations go in circles, and the ubiquitous language becomes a source of confusion instead of precision.

### Forces

- A single unified model is attractive, because it promises reuse and one source of truth, but past a certain size it costs too much to keep consistent.
- Different parts of the business really do see the same real-world thing differently. A shipping clerk and an accountant are both right about a "Customer".
- Teams need autonomy to evolve their models, yet the system still has to integrate.
- Each boundary adds translation work and possible data duplication.
- Boundaries drawn too small fragment the language. Boundaries drawn too large recreate the monolithic model.

### Solution

A Bounded Context is the explicit setting in which a particular model is defined and applies. You set its boundaries in terms of team ownership, the part of the application it serves, and its physical manifestation: code base, schema, deployable units. Inside the boundary, the model must be strictly consistent. Outside, you make no promises and translate at the edges.

The defining property is **linguistic**. Within a context every term of the ubiquitous language has exactly one meaning. Across contexts the same word may legitimately mean different things:

- **Customer:** in Sales, a prospect with a pipeline stage and a credit limit. In Shipping, a consignee with delivery addresses and handling preferences. In Support, a ticket-holder with an SLA tier.
- **Product:** in a catalog context, a marketing description with images and SEO metadata. In inventory, a SKU with stock levels per warehouse. In SaaSOvation's Agile PM context, `Product` is something else entirely: the root of a backlog, owning `BacklogItem`s and releases.
- **Account:** Vernon's example contrasts a Banking context, where an account holds transactions and a balance, with a literary context, where an account is a narrative of events. The word is the same, the concepts are unrelated, and nobody would think of unifying them. Vernon's point is that the business cases are equally distinct, only less obviously so.

SaaSOvation's own history shows what happens when you get this wrong. The early CollabOvation team put `User` and `Permission` directly into the Collaboration model, which tangled security concepts into forums and discussions. The refactoring Vernon describes moves identity and authorization into a separate **Identity and Access** context, where `User`, `Role` and `Tenant` are first-class. The Collaboration context then models people by what they *do* in collaboration: `Author`, `Moderator`, `Participant`, `Owner`, `Creator`. These are value objects, translated from Identity and Access at the boundary.

```mermaid
flowchart LR
  subgraph IAM["Identity and Access context"]
    U[User<br/>username, password, enablement]
    R[Role]
    T[Tenant]
  end
  subgraph COLLAB["Collaboration context"]
    F[Forum]
    D[Discussion]
    A[Author / Moderator<br/>value objects]
  end
  IAM -- "Open Host Service<br/>(REST + published representation)" --> ACL[Anticorruption Layer<br/>CollaboratorService]
  ACL --> A
```

```java
// Collaboration context: no User entity here. A collaborator is a value,
// immutable and captured at the moment it mattered.
public final class Author extends Collaborator {
    public Author(String identity, String name, String emailAddress) {
        super(identity, name, emailAddress);
    }
}

// Port defined in the Collaboration domain, in its own language.
public interface CollaboratorService {
    Author authorFrom(Tenant tenant, String identity);
    Moderator moderatorFrom(Tenant tenant, String identity);
}

// Adapter (anticorruption layer) translates IAM's representation.
public class TranslatingCollaboratorService implements CollaboratorService {
    private final UserInRoleAdapter userInRoleAdapter;

    @Override
    public Author authorFrom(Tenant tenant, String identity) {
        return userInRoleAdapter.toCollaborator(tenant, identity, "Author", Author.class);
    }
    // ...
}
```

**Size.** Evans gives no number, and he shouldn't have. A context is as large as one cohesive model and one team's ability to keep it unified. Vernon's guidance is that a context should hold everything the ubiquitous language of that model needs, and nothing it doesn't. Put simply, the context only has to be large enough for the language to be complete. Too small and you get chatty integrations and an anemic language. Too large and two vocabularies start colliding inside it.

**Three kinds of boundary** usually coincide, and when they don't, that's worth noticing:

1. **Linguistic:** where a term changes meaning. This is the primary signal.
2. **Team:** one team per context is the norm. Vernon is emphatic about this. Two teams sharing one context without a [Shared Kernel](10-context-mapping.md#shared-kernel)-level discipline will fork the model by accident.
3. **Technical:** separate source module or repository, separate schema, and separate deployment pipeline where practical.

**Bounded contexts vs. microservices.** A bounded context is a model boundary. A microservice is a deployment boundary. A good default is that a microservice never spans contexts. The reverse doesn't hold: one context can be implemented as several services. The Agile PM context might deploy a command-side service, a projection service and a scheduled-job worker, all sharing one model and one language. The anti-pattern is "one microservice per entity": a `ProductService`, a `BacklogItemService`, a `SprintService`. That splits a single model across network calls, turns invariants into distributed transactions and leaves the language with no home. See Decompose by Subdomain (see the `microservices-patterns` skill).

**A bounded context is not a module.** [Modules](04-services-and-modules.md#modules) organize elements *within* one model. They're a naming and cohesion device. Two modules in the same context share a language. Two contexts don't. If you find yourself writing translation code between two packages, you either have two contexts pretending to be modules, or a module boundary drawn in the wrong place.

### Evans vs. Vernon

Evans introduced the pattern as part of Maintaining Model Integrity, framed around a single concern: preventing model corruption when multiple models coexist. Vernon treats it as the *central* pattern of DDD and pushes it to the front of his book (ch. 2). He ties it explicitly to subdomains and to team organization, and he gives implementation guidance on packaging, deployment and integration (ch. 13). Vernon is also more concrete about the language test: if two people use a term and mean different things, you have found a boundary. Modern practice has added microservice-era heuristics such as team topologies, Event Storming and the Bounded Context Canvas, but the definition hasn't changed.

### Proper Use Cases

- An insurer whose "Policy" means a quoted product in Underwriting, a contract with coverage periods in Policy Administration, and a liability reference in Claims. Give each its own context and translate the policy identifier at the edges.
- Splitting a monolith's 3,000-line `Order` class: carve out `Checkout` (cart, pricing), `Fulfillment` (shipments, picks), and `Billing` (invoices), each with its own `Order` concept and a shared `OrderId`.
- A SaaS product extracting authentication and tenancy (Vernon's Identity and Access) so that product features never hold passwords or role logic directly.
- Integrating a purchased CRM: treat it as its own context, with an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer) that prevents its "Account/Contact/Opportunity" vocabulary from leaking into your sales model.
- A cargo shipper separating Booking (Cargo, RouteSpecification, Itinerary) from Voyage Scheduling (Voyage, CarrierMovement), because the planners' language and rate of change differ from the booking clerks'.
- A team reorganization that splits one group into two: redraw the context map before the codebase drifts.

### When Not to Use / Pitfalls

- **One context per entity or per table.** This produces nano-contexts with no language and endless integration.
- **Contexts drawn by technical layer**, such as a "UI context", "persistence context" or "reporting context". Contexts are model boundaries, not tiers.
- **Shared database across contexts.** This silently reintroduces a single model. Reading another context's tables is integration by coupling.
- **Boundaries without a map.** Contexts that nobody has written down in a [Context Map](10-context-mapping.md#context-map) aren't bounded, just hidden.
- **Over-applying on CRUD apps.** A small internal tool with one team and one vocabulary is one context. Don't invent more.

### Implementation Notes

- **Packaging:** one root package or namespace per context (`com.saasovation.collaboration`, `com.saasovation.identityaccess`). Use separate Gradle/Maven modules, .NET projects or TypeScript workspaces in a monorepo, so the compiler enforces the boundary.
- **Enforcement:** ArchUnit (Java/Kotlin), NetArchTest (.NET) or dependency-cruiser and eslint-plugin-boundaries (TypeScript) rules that forbid imports across contexts except through published API packages.
- **Data:** a schema per context, even inside one database server. Pair this with Database per Service (see the `microservices-patterns` skill) once contexts are deployed separately.
- **Testing:** contract tests (Pact, Spring Cloud Contract) at context edges. Within a context, test in the context's own language and never against another context's classes.

```java
@ArchTest
static final ArchRule collaboration_does_not_touch_iam_internals =
    noClasses().that().resideInAPackage("..collaboration..")
        .should().dependOnClassesThat()
        .resideInAPackage("..identityaccess.domain..");
```

### Related Patterns

- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language): the context is the scope within which the language is unambiguous.
- [Context Map](10-context-mapping.md#context-map): documents how contexts relate and translate.
- [Subdomains](#subdomains): the problem-space partition that contexts should ideally mirror.
- [Continuous Integration](#continuous-integration): keeps the model unified inside one context.
- [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): the default protection at a context boundary.
- [Modules](04-services-and-modules.md#modules): organization *within* a context, not between them.
- Service per Team (see the `microservices-patterns` skill): the organizational counterpart to one team per context.

## Subdomains

> **Intent:** Partition the business problem into subdomains, classify each as core, supporting or generic, and use that classification to shape bounded contexts and investment.
> **Sources:** Evans ch. 15 (Core Domain, Generic Subdomains); Vernon ch. 2; Vernon, *DDD Distilled*

### Problem

Teams often start modeling from the database or from screens, and the result mirrors the organization's legacy software rather than its business. Nobody can answer "what is this system *for*, and which parts matter most?" Effort is spread evenly, so the team writes a custom permissions framework with the same care as the pricing engine that actually wins deals. When boundaries are finally drawn, they follow existing code rather than the business, and every legacy wart is preserved.

### Forces

- The business has a natural decomposition into areas of expertise, but existing software rarely follows it.
- Not all areas deserve the same investment, yet everything has to work.
- Classification is a judgment call, and it changes as the market changes.
- Aligning one subdomain with one context is clean, but legacy and purchased systems span many subdomains.

### Solution

Vernon separates two spaces:

- **Problem space:** the *domain* (what the organization does) broken into **subdomains**, which are areas of business capability and expertise. You discover these. You don't design them.
- **Solution space:** the **bounded contexts**, meaning the software models you build to address those subdomains. You design these.

Each subdomain gets one of three classifications:

| Type | Meaning | Investment | SaaSOvation |
|---|---|---|---|
| **Core** | Why the business wins; differentiating and complex | Best people, deep modeling, built in-house | Agile Project Management (ProjectOvation) |
| **Supporting** | Necessary and business-specific, but not differentiating | Built in-house, lighter modeling, possibly outsourced | Collaboration (CollabOvation) |
| **Generic** | Needed by everyone, not specific to the business | Buy, adopt open source, or outsource | Identity and Access |

Evans names Core Domain and Generic Subdomains as distillation patterns (see [Core Domain](11-distillation.md#core-domain) and [Generic Subdomains](11-distillation.md#generic-subdomains)). The "supporting" category and the explicit problem/solution split are Vernon's formalization, which later practice (Vernon's *Distilled*, Khononov's *Learning DDD*) has adopted almost universally.

**The ideal: one subdomain, one context.** When you are building new software, aim for a one-to-one alignment. The Agile PM subdomain is implemented by the Agile PM context, and Collaboration by the Collaboration context. This keeps the language focused and makes investment decisions legible: you know which code is core.

**The reality: legacy misalignment.** Vernon's e-commerce illustration shows a single legacy e-commerce context that spans several subdomains (product catalog, orders, invoicing, shipping). Next to it sit a separate inventory system and an external forecasting service. He also points at the typical packaged ERP. One ERP installation is *one* bounded context, because it has one model and one vendor-defined language, yet it covers many subdomains: purchasing, inventory, accounting, HR. You don't redraw the ERP's internals. You draw the context around it, recognize that several subdomains live inside, and protect your core from its model with an anticorruption layer.

```
 Problem space (domain: online retail)        Solution space (bounded contexts)
 ┌──────────────┬───────────┬──────────┐      ┌───────────────────────────────┐
 │ Catalog      │ Orders    │ Invoicing│ ───▶ │ Legacy e-Commerce context     │  (one context,
 │ (supporting) │ (core)    │(generic) │      │ (spans 4 subdomains)          │   many subdomains)
 ├──────────────┼───────────┴──────────┤      └───────────────────────────────┘
 │ Shipping     │ Inventory            │ ───▶ [Inventory context]  (aligned 1:1)
 │ (supporting) │ (supporting)         │
 ├──────────────┴──────────────────────┤
 │ Forecasting (core, external)        │ ───▶ [Forecasting service] (third party)
 └─────────────────────────────────────┘
```

The useful move is to draw the subdomain overlay *on top of* the existing context map. Where one context covers a core subdomain alongside generic ones, you have found your first strategic refactoring target: extract the core into a new, focused context, often behind a Strangler Application (see the `microservices-patterns` skill).

### Evans vs. Vernon

Evans's treatment is spread across distillation (ch. 15). He talks about the core domain and generic subdomains but never formally separates the problem space from the solution space, and the word "subdomain" is used loosely. Vernon makes the separation the backbone of strategic design. He insists on assessing subdomains *before* designing contexts, and he introduces the supporting category. Modern practice adds tools for the classification itself: the DDD-crew Core Domain Chart, Wardley maps, and business-capability maps from enterprise architecture.

### Proper Use Cases

- Kicking off a greenfield product: run a subdomain workshop, classify each subdomain, and decide where to buy (payments, auth, email) before writing code.
- Portfolio planning in a legacy enterprise: overlay subdomains on the ERP and CRM landscape to show which core capabilities are trapped inside packaged systems.
- Deciding staffing: putting the strongest modelers on the core subdomain and contract developers on supporting ones, with the classification as the documented rationale.
- An M&A integration where two companies' systems overlap. Comparing subdomain maps shows which overlaps are generic (consolidate) and which are core (keep both until one model wins).
- A shipping company recognizing that routing optimization is core while customs paperwork is supporting and time zones are generic.

### When Not to Use / Pitfalls

- **Treating classification as permanent.** Today's core becomes tomorrow's commodity. Revisit it yearly or after major market shifts.
- **Everything is core.** If the list of core subdomains is longer than three, you haven't prioritized.
- **Confusing subdomains with org-chart departments.** Departments are often a decent first guess but encode historical politics.
- **Forcing 1:1 on legacy.** Rewriting a working ERP to achieve alignment is rarely worth it. Wrap it instead.
- **Subdomain analysis as a document exercise** with no effect on staffing, build/buy or context design.

### Implementation Notes

- Record the classification next to the code: a `CONTEXT.md` or Bounded Context Canvas in each context's repository root naming its subdomain and type.
- Use code annotations or package metadata (e.g. a `@Subdomain(type = CORE)` package-info annotation) so architecture tests and dashboards can report where change and defect effort is going.
- Measure: commit and incident ratios per subdomain type are a cheap sanity check on whether investment matches classification.

### Related Patterns

- [Bounded Context](#bounded-context): the solution-space counterpart of a subdomain.
- [Core Domain](11-distillation.md#core-domain) and [Generic Subdomains](11-distillation.md#generic-subdomains): Evans's distillation patterns behind the classification.
- [Context Map](10-context-mapping.md#context-map): where you overlay subdomains onto existing contexts.
- [Big Ball of Mud](10-context-mapping.md#big-ball-of-mud): what a context spanning many subdomains often looks like inside.
- Decompose by Subdomain (see the `microservices-patterns` skill): the microservices form of this partitioning.

## Continuous Integration

> **Intent:** Keep a single model unified inside one bounded context by merging work frequently, guarding it with automated tests, and constantly exercising the ubiquitous language so that conceptual splinters are found early.
> **Sources:** Evans ch. 14; DDD Reference

### Problem

Even inside one context with one team, models fragment. Two developers each add a concept for "the planned route": one calls it `Itinerary`, another builds a `RoutePlan` with slightly different rules. Someone duplicates `Leg` validation because they didn't know it existed. Each branch is internally sound. Merged a month later, the code contains two partial models of the same idea, and nobody can say which one is authoritative. Evans calls this *splintering*. Its symptoms are duplicate concepts, false cognates (one word, two meanings, even within the team) and tests that pass while the model quietly contradicts itself.

### Forces

- Larger teams are more productive, but each extra developer adds a channel through which the model can diverge.
- Long-lived branches feel safe and productive in isolation.
- Integration has a cost: merge conflicts, broken builds, interruptions.
- Language drift is invisible to tooling. No compiler catches two words for one concept.

### Solution

Evans's Continuous Integration has two sides, and the conceptual side matters more than the mechanical one.

**Integrating the code:**

- A step-by-step, reproducible merge and build technique.
- An automated test suite that exercises the model's rules, run on every merge.
- Rules that put a short upper limit on how long changes stay unintegrated.

**Integrating the concepts:**

- Constant exercise of the ubiquitous language in discussion: whiteboarding, pairing, reviews in which people say the model's terms out loud.
- Noticing and challenging synonyms and overloaded words as soon as they appear.
- Refactoring promptly when two people turn out to have modeled the same concept differently.

Evans scopes this deliberately: Continuous Integration applies *within* a bounded context. Across contexts you don't try to keep models unified. You translate, according to the [Context Map](10-context-mapping.md#context-map). This scoping is what makes it affordable: the team only needs to keep one coherent model in its head.

**Relationship to CI tooling.** Evans's book appeared when "continuous integration" as an XP practice was still spreading. Today the phrase usually means a build server (GitHub Actions, GitLab CI, Jenkins). That tooling is *necessary but not sufficient*. A green pipeline proves the code compiles and the tests pass. It says nothing about whether `RoutePlan` and `Itinerary` are the same idea. The DDD sense is a team discipline that the tooling supports.

**Relationship to trunk-based development.** Trunk-based development, with short-lived branches merged to main at least daily, is the closest modern embodiment of Evans's "limit on unintegrated changes". Long-lived feature branches are a model-splintering machine, because they allow divergent concepts to harden before anyone sees them side by side. Pair trunk-based flow with tests written in the ubiquitous language and you get both halves of the pattern.

```java
// Tests as executable statements of the model, in the language of the domain.
// When someone introduces "RoutePlan", these tests and their names make the
// existing concept visible and the duplication obvious in review.
class CargoRoutingTest {

    @Test
    void cargo_is_misdirected_when_last_handling_event_is_not_on_itinerary() {
        var cargo = aCargo().from(HONG_KONG).to(STOCKHOLM).build();
        cargo.assignToRoute(itinerary(leg(V100, HONG_KONG, NEW_YORK),
                                      leg(V200, NEW_YORK, STOCKHOLM)));

        cargo.deriveDeliveryProgress(handlingHistory(
            unload(V100, TOKYO)));            // not on the itinerary

        assertThat(cargo.delivery().isMisdirected()).isTrue();
    }

    @Test
    void route_specification_is_satisfied_by_itinerary_arriving_before_deadline() {
        var spec = new RouteSpecification(HONG_KONG, STOCKHOLM, deadline("2026-11-01"));
        assertThat(spec.isSatisfiedBy(itineraryArriving("2026-10-28"))).isTrue();
    }
}
```

```mermaid
flowchart LR
  A[Short-lived branch<br/>hours, not weeks] --> B[Merge to trunk]
  B --> C[Automated model tests<br/>in ubiquitous language]
  C --> D[Review: same terms?<br/>duplicate concepts?]
  D --> E[Refactor model<br/>when splinters found]
  E --> A
  F[Daily modeling talk<br/>whiteboard, pairing] -.-> D
```

### Evans vs. Vernon

Evans names it as a distinct pattern in Maintaining Model Integrity. Vernon doesn't elevate it to a pattern. He assumes modern agile practice (automated tests, frequent integration) and instead stresses *one team per bounded context* as the structural precondition that makes integration tractable. The two positions are compatible: Vernon removes the need to integrate across teams, and Evans tells you how to stay unified within one. Modern practice has largely absorbed the mechanical half into DevOps and trunk-based development. The conceptual half, keeping the language alive, is still the part teams neglect.

### Proper Use Cases

- A team of eight on the cargo Booking context agrees on a rule: no branch lives longer than a day. Model tests named in domain language run on every push.
- A weekly 30-minute "model review" where the team scans new classes and methods for synonyms and walks through one scenario aloud using only glossary terms.
- Onboarding a new developer who introduces `Shipment` for what the team calls `Cargo`. A reviewer catches it because the PR template asks "does this introduce new domain terms?"
- A context that has grown to two teams: before splitting it, invest heavily in Continuous Integration. If integration still breaks down, that's evidence the context should become two.
- Event Storming sessions repeated after each major feature, to re-synchronize the team's picture of the model with the code.

### When Not to Use / Pitfalls

- **Equating it with a green build.** Teams with perfect pipelines still splinter their models.
- **Applying it across contexts.** Trying to keep the Sales and Shipping "Customer" unified through shared code and constant integration recreates the enterprise model the boundary was meant to avoid.
- **Glossary-only language.** A wiki glossary nobody reads isn't integration. The language has to be spoken and visible in code and tests.
- **Long-lived feature branches with "integration sprints".** These are the opposite of the pattern.

### Implementation Notes

- Trunk-based development with feature flags instead of feature branches.
- Name tests in the ubiquitous language. Behavior-style tests (JUnit 5 `@DisplayName`, Kotest, Jest `describe`/`it`) make the model readable to domain experts.
- Lightweight linting for language: a `glossary.txt` and a CI check that flags banned synonyms in class names (e.g. `Shipment` in the cargo context) catches the cheap cases.
- Architecture tests (ArchUnit) run in the same pipeline, so structural drift is caught as quickly as behavioral drift.
- Mob or pair programming on core-domain changes spreads model knowledge faster than reviews do.

### Related Patterns

- [Bounded Context](#bounded-context): defines the scope within which integration is required.
- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language): what is actually being integrated, beyond the code.
- [Refactoring Toward Deeper Insight](08-supple-design.md#refactoring-toward-deeper-insight): the response when integration exposes a splinter.
- [Shared Kernel](10-context-mapping.md#shared-kernel): the cross-team case, which needs even stricter integration discipline.
- [Hands-On Modelers](01-knowledge-and-language.md#hands-on-modelers): the people who keep the model and the code from drifting apart.

## Finding Boundaries

Neither book gives an algorithm, and none exists. Here are the heuristics that work in practice, roughly in order of reliability:

1. **Language.** Listen for terms that change meaning, and for experts who say "well, *for us* a customer is...". Each change of meaning is a candidate boundary. So is a cluster of terms that never appear together in the same conversation.
2. **Pivotal events in Event Storming.** In a big-picture Event Storming session, some domain events mark a handoff where the vocabulary, the actors and the rules all change. Examples are `CargoBooked`, `CargoHandedOverToCarrier` and `SprintStarted`. Draw candidate boundaries at these pivotal events. Swimlanes of actors and the places where policies trigger work in another area reinforce the cut.
3. **Business capabilities.** What the organization *does*, expressed as nouns or verbs independent of org structure: "route cargo", "invoice customers", "manage backlogs". Capabilities map well onto subdomains and are stable over time.
4. **Team ownership.** One team per context. If a proposed context needs two teams, it's probably two contexts. If one team owns twelve contexts, the boundaries are probably too fine. Conway's Law will reshape the architecture to match the org chart anyway, so design them together (the inverse Conway maneuver).
5. **Rate of change.** Parts that change together belong together. Parts that change at very different cadences, such as a pricing model updated weekly beside a tax module updated yearly, benefit from separation. Version-control history (change coupling analysis, as in Adam Tornhill's tools) gives real data for existing systems.
6. **Data consistency needs.** If two concepts must be transactionally consistent, they almost certainly belong to the same context, often the same aggregate. If eventual consistency, measured in seconds or hours, is acceptable to the business, a boundary is feasible. Ask domain experts "what happens if this is stale for a minute?" rather than assuming.

Use these heuristics against each other. Where language, events and team ownership agree, draw the boundary with confidence. Where they conflict, prefer language, and treat the first boundaries as hypotheses: it's cheaper to merge two contexts that turned out too fine than to untangle one that grew too large. Record the decisions in a [Context Map](10-context-mapping.md#context-map) and a Bounded Context Canvas per context, and revisit them when the business or the teams change.

---

[← Back to Overview](00-overview.md)
