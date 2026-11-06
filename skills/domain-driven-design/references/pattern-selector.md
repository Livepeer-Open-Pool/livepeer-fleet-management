# Pattern Selector

Map a symptom, problem or goal to the DDD pattern(s) that address it, then open only the catalog sections cited. Every one of the 63 catalog patterns appears here at least once; the [coverage index](#coverage-index-all-63-patterns) at the end lists them all.

How to use this file:

1. Run the [first-cut decision tree](#first-cut-decision-tree) to find the right section.
2. In that section, match the symptom or goal in the left column. Read the cited catalog anchor before recommending the pattern. The anchors are for your reading; in the answer, name the pattern and its book, not the file.
3. Check [Restraint: when not to reach for DDD](#restraint-when-not-to-reach-for-ddd) before recommending anything tactical.
4. State the tradeoff with the recommendation (see [tradeoffs.md](tradeoffs.md)).

Conventions: **Evans** = *Domain-Driven Design* (2003) and the *DDD Reference* (2015). **Vernon** = *Implementing Domain-Driven Design* (2013). "Extension" = community or later practice, not canon.

---

## First-cut decision tree

```
Is the problem about WHERE models stop, WHO owns them, or WHAT to invest in?
├─ Yes → Strategic.
│   ├─ Words mean different things to different groups ........ §1 Language and boundaries
│   ├─ Two contexts must integrate; teams or politics involved .. §2 Context relationships
│   ├─ Unsure which part deserves the best people / build vs buy  §3 Distillation
│   └─ One huge model or family of contexts nobody can grasp ..... §4 Large-scale structure
└─ No → it is inside one bounded context.
    ├─ Where code goes, layers, read/write split, async flows ...... §5 Architecture
    ├─ What kind of object is this (identity? value? enum?) ....... §6 Entities and values
    ├─ Where does this operation or rule live? .................... §7 Services and modules
    ├─ What must change together; concurrency; transactions ....... §8 Aggregates
    ├─ Creating, storing, loading aggregates ...................... §9 Factories and repositories
    ├─ "When X happens, Y must follow"; integration events; history  §10 Domain events
    └─ Code is correct but hard to change, name, test or explain ... §11 Supple design
```

If the domain is simple data entry with no rules that span fields or objects, stop and read [Restraint](#restraint-when-not-to-reach-for-ddd) first.

---

## §1 Language and boundaries

| Symptom or goal | Pattern(s) | Catalog |
|---|---|---|
| Developers and experts talk past each other; code names differ from business terms | Ubiquitous Language | [catalog/01-knowledge-and-language.md#ubiquitous-language](catalog/01-knowledge-and-language.md#ubiquitous-language) |
| Requirements are "gathered" and handed over; rules surface as production bugs | Knowledge Crunching | [catalog/01-knowledge-and-language.md#knowledge-crunching](catalog/01-knowledge-and-language.md#knowledge-crunching) |
| Analysis diagrams and code have drifted apart; rules scattered in controllers and SQL | Model-Driven Design | [catalog/01-knowledge-and-language.md#model-driven-design](catalog/01-knowledge-and-language.md#model-driven-design) |
| Architects model, developers implement, nobody owns the gap | Hands-On Modelers | [catalog/01-knowledge-and-language.md#hands-on-modelers](catalog/01-knowledge-and-language.md#hands-on-modelers) |
| Need a workshop format to discover events, boundaries, rules (extension) | Event Storming, Domain Storytelling, Example Mapping, Bounded Context Canvas | [catalog/01-knowledge-and-language.md#collaborative-modeling-techniques](catalog/01-knowledge-and-language.md#collaborative-modeling-techniques) |
| "Customer" means five things; one giant model satisfies nobody | Bounded Context | [catalog/09-bounded-contexts-and-subdomains.md#bounded-context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |
| Need to know what the business does and which parts matter, before drawing contexts | Subdomains (core / supporting / generic) | [catalog/09-bounded-contexts-and-subdomains.md#subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains) |
| One team, one context, but duplicate concepts and synonyms keep appearing | Continuous Integration (Evans's sense: code and concepts) | [catalog/09-bounded-contexts-and-subdomains.md#continuous-integration](catalog/09-bounded-contexts-and-subdomains.md#continuous-integration) |
| Need heuristics to place a boundary | Finding Boundaries (language, pivotal events, capabilities, team, change rate, consistency) | [catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries](catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries) |

Bounded context or module?

```
Same word, same meaning on both sides? ─ Yes → Module (one model, one language)
                                       └ No  → Bounded Context + translation at the edge
Need two teams to own it? ─ Yes → probably two contexts
Must be transactionally consistent together? ─ Yes → same context (often same aggregate)
```

Catalog: [catalog/04-services-and-modules.md#modules](catalog/04-services-and-modules.md#modules), [catalog/09-bounded-contexts-and-subdomains.md#bounded-context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context).

---

## §2 Context relationships

Name the relationship on every edge. Upstream (U) = influence flows from it; downstream (D) absorbs change. Full procedure: [context-mapping-guide.md](context-mapping-guide.md).

| Situation | Pattern | Side | Catalog |
|---|---|---|---|
| Nobody has written down which contexts exist and how they connect | Context Map | both | [catalog/10-context-mapping.md#context-map](catalog/10-context-mapping.md#context-map) |
| Two teams succeed or fail together; interface still moving | Partnership | symmetric | [catalog/10-context-mapping.md#partnership](catalog/10-context-mapping.md#partnership) |
| Two close teams duplicate a tiny, stable core (IDs, Money, event envelope) | Shared Kernel | symmetric | [catalog/10-context-mapping.md#shared-kernel](catalog/10-context-mapping.md#shared-kernel) |
| Downstream depends on upstream; shared manager can arbitrate priorities | Customer-Supplier Development | U: supplier, D: customer | [catalog/10-context-mapping.md#customer-supplier-development](catalog/10-context-mapping.md#customer-supplier-development) |
| Upstream will not change for you; its model is adequate; your context is not core | Conformist | D | [catalog/10-context-mapping.md#conformist](catalog/10-context-mapping.md#conformist) |
| Upstream model would distort your (core) model; legacy or vendor upstream | Anticorruption Layer | D | [catalog/10-context-mapping.md#anticorruption-layer](catalog/10-context-mapping.md#anticorruption-layer) |
| Upstream has many consumers and keeps writing bespoke integrations | Open Host Service | U | [catalog/10-context-mapping.md#open-host-service](catalog/10-context-mapping.md#open-host-service) |
| Consumers infer semantics from ad hoc JSON; N x M translations between parties | Published Language | U (or industry standard) | [catalog/10-context-mapping.md#published-language](catalog/10-context-mapping.md#published-language) |
| Integration costs more than the duplicated capability | Separate Ways | none | [catalog/10-context-mapping.md#separate-ways](catalog/10-context-mapping.md#separate-ways) |
| Legacy area with no coherent model; new code keeps becoming mud | Big Ball of Mud (boundary + ACL + strangler) | U usually | [catalog/10-context-mapping.md#big-ball-of-mud](catalog/10-context-mapping.md#big-ball-of-mud) |

Quick tree (full version: [catalog/10-context-mapping.md#choosing-a-relationship](catalog/10-context-mapping.md#choosing-a-relationship)):

```
Need much from the other context? ─ Barely → Separate Ways
Coherent model upstream? ─ No → Big Ball of Mud boundary + ACL + strangler
Power shared, goals joint? ─ Yes, interface moving → Partnership
                           └ Yes, tiny stable overlap → Shared Kernel (keep small)
Will upstream plan for us? ─ Yes, few consumers → Customer-Supplier + contract tests
                           └ Serves all the same → consume its OHS/PL, then ask:
Is our context core or easily distorted? ─ Yes → ACL   └ No → Conformist
```

Discovering the as-is map: [catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool](catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool). Events as inter-context glue: [catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design](catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design).

---

## §3 Distillation

Climb this ladder only as far as the system's size and the core's weight justify (cost rises downward).

| Goal | Pattern | Rough cost | Catalog |
|---|---|---|---|
| Decide where the best people and deepest modeling go | Core Domain | decision | [catalog/11-distillation.md#core-domain](catalog/11-distillation.md#core-domain) |
| Stop hand-building auth, time zones, billing, ledgers | Generic Subdomains (buy, published model, outsource, minimal in-house) | decision | [catalog/11-distillation.md#generic-subdomains](catalog/11-distillation.md#generic-subdomains) |
| Teams disagree on what the model is for; scope arguments have no anchor | Domain Vision Statement | an afternoon | [catalog/11-distillation.md#domain-vision-statement](catalog/11-distillation.md#domain-vision-statement) |
| Core known in principle but invisible in a 900-class codebase | Highlighted Core (distillation document or flagged core) | days | [catalog/11-distillation.md#highlighted-core](catalog/11-distillation.md#highlighted-core) |
| Algorithms (graph search, solvers, intervals) bury the domain concepts | Cohesive Mechanisms | sprints | [catalog/11-distillation.md#cohesive-mechanisms](catalog/11-distillation.md#cohesive-mechanisms) |
| Core flagged but structurally tangled with reporting, EDI, notifications | Segregated Core | sustained refactoring | [catalog/11-distillation.md#segregated-core](catalog/11-distillation.md#segregated-core) |
| Same essential concepts duplicated across specialized modules (ocean, rail, road) | Abstract Core | sustained refactoring | [catalog/11-distillation.md#abstract-core](catalog/11-distillation.md#abstract-core) |
| Management decisions: staffing, outsourcing, buy vs build | Distillation as Strategy | decision | [catalog/11-distillation.md#distillation-as-strategy](catalog/11-distillation.md#distillation-as-strategy) |

Generic subdomain vs cohesive mechanism: a generic subdomain is a model of part of the world (accounting); a mechanism is a computation with its own formal concepts (graph traversal).

---

## §4 Large-scale structure

Least-adopted part of DDD. Start with a Context Map and a clear Core Domain; reach here only when one large context or a family of contexts is hard to reason about.

| Symptom or goal | Pattern | Catalog |
|---|---|---|
| Tempted to impose a system-wide framework up front, or a structure has rotted | Evolving Order | [catalog/12-large-scale-structure.md#evolving-order](catalog/12-large-scale-structure.md#evolving-order) |
| A vivid analogy already helps everyone understand the system | System Metaphor | [catalog/12-large-scale-structure.md#system-metaphor](catalog/12-large-scale-structure.md#system-metaphor) |
| Flat web of domain objects; capability, activity and promise mixed in one class | Responsibility Layers | [catalog/12-large-scale-structure.md#responsibility-layers](catalog/12-large-scale-structure.md#responsibility-layers) |
| Users must reconfigure rules/types without releases; type-code conditionals everywhere | Knowledge Level | [catalog/12-large-scale-structure.md#knowledge-level](catalog/12-large-scale-structure.md#knowledge-level) |
| Many interchangeable implementations around a mature shared domain | Pluggable Component Framework | [catalog/12-large-scale-structure.md#pluggable-component-framework](catalog/12-large-scale-structure.md#pluggable-component-framework) |
| Combine maps, distillation and structure; who owns strategy | Bringing the Strategy Together | [catalog/12-large-scale-structure.md#bringing-the-strategy-together](catalog/12-large-scale-structure.md#bringing-the-strategy-together) |
| Modern equivalents (platform teams, product lines, plug-ins) | Large-Scale Structure Today | [catalog/12-large-scale-structure.md#large-scale-structure-today](catalog/12-large-scale-structure.md#large-scale-structure-today) |

---

## §5 Architecture (per bounded context, not per enterprise)

| Situation in the context | Pattern | Catalog |
|---|---|---|
| Simple data entry, short life, no integration, team new to modeling | Smart UI (deliberate, for the whole context) | [catalog/02-architecture.md#smart-ui](catalog/02-architecture.md#smart-ui) |
| Moderate domain, one UI, team new to DDD | Layered Architecture (with dependency inversion) | [catalog/02-architecture.md#layered-architecture](catalog/02-architecture.md#layered-architecture) |
| Rich domain, several channels or integrations; logic duplicated between controller and listener | Hexagonal Architecture | [catalog/02-architecture.md#hexagonal-architecture](catalog/02-architecture.md#hexagonal-architecture) |
| Screens span many aggregates; repositories sprout dozens of finders; reads dominate | CQRS | [catalog/02-architecture.md#cqrs](catalog/02-architecture.md#cqrs) |
| Contexts call each other synchronously; cascading failures; nightly batch copies | Event-Driven Architecture | [catalog/02-architecture.md#event-driven-architecture](catalog/02-architecture.md#event-driven-architecture) |
| Multi-step flow across aggregates or contexts with an owner, deadlines, retries | Long-Running Processes (saga / process manager) | [catalog/02-architecture.md#long-running-processes](catalog/02-architecture.md#long-running-processes) |
| Choosing and combining these | Choosing an Architecture for a Bounded Context | [catalog/02-architecture.md#choosing-an-architecture-for-a-bounded-context](catalog/02-architecture.md#choosing-an-architecture-for-a-bounded-context) |

Smart UI and Model-Driven Design are mutually exclusive inside one context; there is no gradual migration from one to the other.

---

## §6 Entities and values

| Symptom or goal | Pattern | Catalog |
|---|---|---|
| The business tracks *this one* over time; attributes change, identity persists | Entities | [catalog/03-entities-and-value-objects.md#entities](catalog/03-entities-and-value-objects.md#entities) |
| Events carry `id = null`; IDs collide across services; enumerable IDs; v4 UUID index churn | Identity Generation (user, app, persistence, other context; early vs late) | [catalog/03-entities-and-value-objects.md#identity-generation](catalog/03-entities-and-value-objects.md#identity-generation) |
| Primitive obsession; aliasing bugs; money as `double`; validation copied 12 times | Value Objects | [catalog/03-entities-and-value-objects.md#value-objects](catalog/03-entities-and-value-objects.md#value-objects) |
| Magic status strings; lookup tables modeled as entities; repeated switches | Standard Types | [catalog/03-entities-and-value-objects.md#standard-types](catalog/03-entities-and-value-objects.md#standard-types) |
| Arguing entity vs value | Entity or Value? A Decision Guide | [catalog/03-entities-and-value-objects.md#entity-or-value-a-decision-guide](catalog/03-entities-and-value-objects.md#entity-or-value-a-decision-guide) |

```
Business refers to *this one* over time? ─ Yes → Entity
Identical attributes interchangeable? ─ No → Entity
Fixed classification known at build time? ─ Yes → Standard Type (enum / sealed / union)
Otherwise → Value Object (default). Business adds members at runtime → data / Knowledge Level.
```

---

## §7 Services and modules

| Symptom or goal | Pattern | Catalog |
|---|---|---|
| Operation spans objects, belongs to none, is named by experts (transfer, routing, authentication) | Domain Services | [catalog/04-services-and-modules.md#domain-services](catalog/04-services-and-modules.md#domain-services) |
| Same use case logic in REST, consumer and batch job; transactions and security scattered | Application Services | [catalog/04-services-and-modules.md#application-services](catalog/04-services-and-modules.md#application-services) |
| Package-by-layer; `common`/`util` dumping grounds; cycles; stale package names | Modules | [catalog/04-services-and-modules.md#modules](catalog/04-services-and-modules.md#modules) |
| "Where does this logic belong?" in a review | Decision table (entity → value → domain service → application service → factory → specification) | [catalog/04-services-and-modules.md#where-does-this-logic-belong](catalog/04-services-and-modules.md#where-does-this-logic-belong) |

Application service vs domain service: application services own transactions, security, loading and saving, and contain no business rules; domain services contain rules, take domain types and never own transactions.

---

## §8 Aggregates

Full procedure: [aggregate-design-guide.md](aggregate-design-guide.md).

| Symptom or goal | Pattern | Catalog |
|---|---|---|
| Concurrent edits break a rule each edit preserved; any code can reach internals | Aggregates (root, boundary, invariants at commit) | [catalog/05-aggregates.md#aggregates](catalog/05-aggregates.md#aggregates) |
| Boundaries drawn by "has-a"; nobody can name the invariant | Model True Invariants in Consistency Boundaries (rule 1) | [catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries) |
| Constant optimistic-lock failures between unrelated edits; huge loads for small changes | Design Small Aggregates (rule 2) | [catalog/05-aggregates.md#design-small-aggregates](catalog/05-aggregates.md#design-small-aggregates) |
| `item.product().rename()` possible; lazy-load proxies; cannot shard or split services | Reference Other Aggregates by Identity (rule 3) | [catalog/05-aggregates.md#reference-other-aggregates-by-identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity) |
| One use case saves several aggregates in one transaction | Use Eventual Consistency Outside the Boundary (rule 4) | [catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary) |
| Reviewing an aggregate design | Aggregate Design Checklist | [catalog/05-aggregates.md#aggregate-design-checklist](catalog/05-aggregates.md#aggregate-design-checklist) |
| Mapping aggregates to services, partitions, streams | Aggregates and Microservices | [catalog/05-aggregates.md#aggregates-and-microservices](catalog/05-aggregates.md#aggregates-and-microservices) |

Transactional or eventual? Ask: must it hold at commit, or can it be stale for five seconds? Is it the acting user's job to make it consistent (transactional) or someone else's/the system's (eventual)? Set-wide rules such as uniqueness are not aggregate invariants: use a constraint, a dedicated aggregate, or check-and-compensate.

---

## §9 Factories and repositories

| Symptom or goal | Pattern | Catalog |
|---|---|---|
| Half-built objects saved; creation rules duplicated; `new` with a dozen args; creation not in the language | Factories (root factory methods, standalone, cross-context translating) | [catalog/06-factories-and-repositories.md#factories](catalog/06-factories-and-repositories.md#factories) |
| Persistence leaks into domain; internal entities loaded directly; DAO-per-table finders | Repositories (one per aggregate; collection- vs persistence-oriented) | [catalog/06-factories-and-repositories.md#repositories](catalog/06-factories-and-repositories.md#repositories) |
| Choosing ORM vs document vs JSON column vs event store vs key-value | Persistence Strategies for Aggregates | [catalog/06-factories-and-repositories.md#persistence-strategies-for-aggregates](catalog/06-factories-and-repositories.md#persistence-strategies-for-aggregates) |

Creation vs reconstitution: creation assigns identity, applies creation rules and may raise events; reconstitution must do none of those.

---

## §10 Domain events

| Symptom or goal | Pattern | Catalog |
|---|---|---|
| "When X happens, Y must follow" buried in a service; audit by triggers; polling `last_modified` | Domain Events | [catalog/07-domain-events.md#domain-events](catalog/07-domain-events.md#domain-events) |
| Events lost on crash or broker outage; events for rolled-back changes; duplicates applied twice | Domain Event Publishing (store-and-forward / outbox, idempotent receivers) | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Need replay, feeds, onboarding new consumers, security audit | Event Store | [catalog/07-domain-events.md#event-store](catalog/07-domain-events.md#event-store) |
| History, temporal queries and audit are business requirements for this aggregate | Event Sourcing | [catalog/07-domain-events.md#event-sourcing](catalog/07-domain-events.md#event-sourcing) |
| Choosing event notification vs event-carried state transfer between contexts | Events as the Backbone of Strategic Design | [catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design](catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design) |

Event Store vs Event Sourcing: an event store records events *alongside* state (by-product, for forwarding and audit); event sourcing makes the stream the system of record.

---

## §11 Supple design

| Symptom or goal | Pattern | Catalog |
|---|---|---|
| Each new product type adds `if` branches; velocity drops though code is "clean" | Refactoring Toward Deeper Insight | [catalog/08-supple-design.md#refactoring-toward-deeper-insight](catalog/08-supple-design.md#refactoring-toward-deeper-insight) |
| Magic numbers (`* 1.1`), comments explaining *why*, experts' nouns with no class | Making Implicit Concepts Explicit | [catalog/08-supple-design.md#making-implicit-concepts-explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit) |
| Same predicate duplicated in UI, report SQL and validation; need validate/select/build-to-order | Specification | [catalog/08-supple-design.md#specification](catalog/08-supple-design.md#specification) |
| Callers must read implementations; setter sequences; `process()`/`handle()` names | Intention-Revealing Interfaces | [catalog/08-supple-design.md#intention-revealing-interfaces](catalog/08-supple-design.md#intention-revealing-interfaces) |
| Calls cannot be reordered or repeated; getters mutate; hard-to-test calculations | Side-Effect-Free Functions | [catalog/08-supple-design.md#side-effect-free-functions](catalog/08-supple-design.md#side-effect-free-functions) |
| Effects of commands unclear; invariants only in authors' heads | Assertions | [catalog/08-supple-design.md#assertions](catalog/08-supple-design.md#assertions) |
| A typical business change touches six classes in four packages | Conceptual Contours | [catalog/08-supple-design.md#conceptual-contours](catalog/08-supple-design.md#conceptual-contours) |
| Domain class needs five mocks to test | Standalone Classes | [catalog/08-supple-design.md#standalone-classes](catalog/08-supple-design.md#standalone-classes) |
| Zoo of result types; operations do not compose; `Money.add` returns `BigDecimal` | Closure of Operations | [catalog/08-supple-design.md#closure-of-operations](catalog/08-supple-design.md#closure-of-operations) |
| 200-line procedure hides a dozen rules; tempted by a rules engine | Declarative Design | [catalog/08-supple-design.md#declarative-design](catalog/08-supple-design.md#declarative-design) |
| Mapping to modern FP/type-driven practice | Supple Design in Practice Today | [catalog/08-supple-design.md#supple-design-in-practice-today](catalog/08-supple-design.md#supple-design-in-practice-today) |

---

## Symptom index (DIAGNOSE mode)

| Observed symptom | Likely root cause | First pattern(s) to apply |
|---|---|---|
| Optimistic-lock failures between users editing unrelated things | Aggregate boundary drawn by composition | [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates), [Model True Invariants](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries) |
| Two users edit different children; both commits succeed; invariant broken | Child-row change does not bump root version | [Aggregates](catalog/05-aggregates.md#aggregates) (implementation notes: force-increment) |
| Slow loads; N+1; `LazyInitializationException` | Object references across aggregates; aggregates used as read model | [Reference by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity), [CQRS](catalog/02-architecture.md#cqrs) |
| Events lost when broker was down; consumers acted on rolled-back changes | Dual write | [Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing) |
| One bad message blocks a queue or is retried forever; failed messages silently dropped; lost events noticed only by customers days later | No dead-letter handling, relay-lag alerting or reconciliation | [Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing), [Unoperated event pipeline](anti-patterns.md#unoperated-event-pipeline) |
| Points/credits/emails applied twice | Non-idempotent handler under at-least-once delivery | [Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing), [Use Eventual Consistency](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary) |
| Old update overwrites newer state from another context | Out-of-order delivery not handled | [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) (discard stale updates) |
| Upstream release breaks us; we learn in production | Unnamed relationship; no contract | [Context Map](catalog/10-context-mapping.md#context-map), [Customer-Supplier](catalog/10-context-mapping.md#customer-supplier-development), [Published Language](catalog/10-context-mapping.md#published-language) |
| Vendor/legacy terms (`legacyStatus == "07"`) inside core logic | Missing or leaky ACL | [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) |
| Same word, different meaning, bugs where "both sides agreed" | Two models in one boundary | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |
| Every change needs five teams' sign-off; 80-field `Customer` | Enterprise-wide model | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context), [Published Language](catalog/10-context-mapping.md#published-language) (per context, not canonical) |
| Business rules in controllers/services; entities are getters/setters | Anemic domain model | [Model-Driven Design](catalog/01-knowledge-and-language.md#model-driven-design), [Intention-Revealing Interfaces](catalog/08-supple-design.md#intention-revealing-interfaces), [Where Does This Logic Belong?](catalog/04-services-and-modules.md#where-does-this-logic-belong) |
| Two names for one concept (`Itinerary`/`RoutePlan`) inside a team | Splintering | [Continuous Integration](catalog/09-bounded-contexts-and-subdomains.md#continuous-integration) |
| Microservices that must deploy together and call each other per request | Service per entity / boundaries cut through invariants | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context), [Aggregates and Microservices](catalog/05-aggregates.md#aggregates-and-microservices) |
| Best engineers on frameworks; core logic in stored procedures | No Core Domain decision | [Core Domain](catalog/11-distillation.md#core-domain), [Generic Subdomains](catalog/11-distillation.md#generic-subdomains) |
| Products stuck "waiting" forever; nobody knows where a request is | Choreography with an owner but no tracker | [Long-Running Processes](catalog/02-architecture.md#long-running-processes) |
| Event-sourced aggregate needs snapshots after a week | Boundary too large / unbounded stream | [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates), [Event Sourcing](catalog/07-domain-events.md#event-sourcing) |
| Every business rule change needs a deploy; type-code `switch` everywhere | Missing knowledge level or standard type behavior | [Knowledge Level](catalog/12-large-scale-structure.md#knowledge-level), [Standard Types](catalog/03-entities-and-value-objects.md#standard-types) |

More smells with diagnosis steps: [anti-patterns.md](anti-patterns.md).

---

## Restraint: when not to reach for DDD

| Situation | Do instead | Catalog |
|---|---|---|
| Forms over data, no cross-field or cross-object rules | Smart UI, framework scaffold or transaction script; one context; no aggregates, repositories-per-aggregate, events or CQRS | [catalog/02-architecture.md#smart-ui](catalog/02-architecture.md#smart-ui) |
| Generic subdomain (auth, email, billing, time zones) | Buy or adopt; conform or thin ACL; no deep modeling | [catalog/11-distillation.md#generic-subdomains](catalog/11-distillation.md#generic-subdomains) |
| Reference data edited by admins | Table plus form; no identity scheme, no aggregate | [catalog/05-aggregates.md#aggregates](catalog/05-aggregates.md#aggregates) (pitfalls: pure CRUD) |
| Screen shows the aggregate as-is | No CQRS | [catalog/02-architecture.md#cqrs](catalog/02-architecture.md#cqrs) |
| No business need for history or temporal queries | State-based persistence, not event sourcing | [catalog/07-domain-events.md#event-sourcing](catalog/07-domain-events.md#event-sourcing) |
| Small team, one vocabulary | One bounded context; use modules, not more contexts | [catalog/04-services-and-modules.md#modules](catalog/04-services-and-modules.md#modules) |
| System a few people hold in their heads | No large-scale structure | [catalog/12-large-scale-structure.md#evolving-order](catalog/12-large-scale-structure.md#evolving-order) |
| One consumer of your API | Customer-Supplier, not a full Open Host Service | [catalog/10-context-mapping.md#open-host-service](catalog/10-context-mapping.md#open-host-service) |
| One policy implementation forever, experts indifferent | Named private method, not an interface hierarchy | [catalog/08-supple-design.md#making-implicit-concepts-explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit) |

Strategic thinking (language, a boundary, a core-vs-generic call) is cheap and almost always worth a few minutes. Tactical patterns are worth their cost only where rules are rich and change often.

---

## Coverage index (all 63 patterns)

Strategic (29): [Ubiquitous Language](catalog/01-knowledge-and-language.md#ubiquitous-language) · [Knowledge Crunching](catalog/01-knowledge-and-language.md#knowledge-crunching) · [Model-Driven Design](catalog/01-knowledge-and-language.md#model-driven-design) · [Hands-On Modelers](catalog/01-knowledge-and-language.md#hands-on-modelers) · [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) · [Subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains) · [Continuous Integration](catalog/09-bounded-contexts-and-subdomains.md#continuous-integration) · [Context Map](catalog/10-context-mapping.md#context-map) · [Partnership](catalog/10-context-mapping.md#partnership) · [Shared Kernel](catalog/10-context-mapping.md#shared-kernel) · [Customer-Supplier Development](catalog/10-context-mapping.md#customer-supplier-development) · [Conformist](catalog/10-context-mapping.md#conformist) · [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) · [Open Host Service](catalog/10-context-mapping.md#open-host-service) · [Published Language](catalog/10-context-mapping.md#published-language) · [Separate Ways](catalog/10-context-mapping.md#separate-ways) · [Big Ball of Mud](catalog/10-context-mapping.md#big-ball-of-mud) · [Core Domain](catalog/11-distillation.md#core-domain) · [Generic Subdomains](catalog/11-distillation.md#generic-subdomains) · [Domain Vision Statement](catalog/11-distillation.md#domain-vision-statement) · [Highlighted Core](catalog/11-distillation.md#highlighted-core) · [Cohesive Mechanisms](catalog/11-distillation.md#cohesive-mechanisms) · [Segregated Core](catalog/11-distillation.md#segregated-core) · [Abstract Core](catalog/11-distillation.md#abstract-core) · [Evolving Order](catalog/12-large-scale-structure.md#evolving-order) · [System Metaphor](catalog/12-large-scale-structure.md#system-metaphor) · [Responsibility Layers](catalog/12-large-scale-structure.md#responsibility-layers) · [Knowledge Level](catalog/12-large-scale-structure.md#knowledge-level) · [Pluggable Component Framework](catalog/12-large-scale-structure.md#pluggable-component-framework)

Architecture (6): [Layered Architecture](catalog/02-architecture.md#layered-architecture) · [Smart UI](catalog/02-architecture.md#smart-ui) · [Hexagonal Architecture](catalog/02-architecture.md#hexagonal-architecture) · [CQRS](catalog/02-architecture.md#cqrs) · [Event-Driven Architecture](catalog/02-architecture.md#event-driven-architecture) · [Long-Running Processes](catalog/02-architecture.md#long-running-processes)

Tactical (28): [Entities](catalog/03-entities-and-value-objects.md#entities) · [Identity Generation](catalog/03-entities-and-value-objects.md#identity-generation) · [Value Objects](catalog/03-entities-and-value-objects.md#value-objects) · [Standard Types](catalog/03-entities-and-value-objects.md#standard-types) · [Domain Services](catalog/04-services-and-modules.md#domain-services) · [Application Services](catalog/04-services-and-modules.md#application-services) · [Modules](catalog/04-services-and-modules.md#modules) · [Aggregates](catalog/05-aggregates.md#aggregates) · [Model True Invariants in Consistency Boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries) · [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates) · [Reference Other Aggregates by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity) · [Use Eventual Consistency Outside the Boundary](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary) · [Factories](catalog/06-factories-and-repositories.md#factories) · [Repositories](catalog/06-factories-and-repositories.md#repositories) · [Domain Events](catalog/07-domain-events.md#domain-events) · [Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing) · [Event Store](catalog/07-domain-events.md#event-store) · [Event Sourcing](catalog/07-domain-events.md#event-sourcing) · [Refactoring Toward Deeper Insight](catalog/08-supple-design.md#refactoring-toward-deeper-insight) · [Making Implicit Concepts Explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit) · [Specification](catalog/08-supple-design.md#specification) · [Intention-Revealing Interfaces](catalog/08-supple-design.md#intention-revealing-interfaces) · [Side-Effect-Free Functions](catalog/08-supple-design.md#side-effect-free-functions) · [Assertions](catalog/08-supple-design.md#assertions) · [Conceptual Contours](catalog/08-supple-design.md#conceptual-contours) · [Standalone Classes](catalog/08-supple-design.md#standalone-classes) · [Closure of Operations](catalog/08-supple-design.md#closure-of-operations) · [Declarative Design](catalog/08-supple-design.md#declarative-design)

Index of the deep dive: [catalog/00-overview.md](catalog/00-overview.md).
