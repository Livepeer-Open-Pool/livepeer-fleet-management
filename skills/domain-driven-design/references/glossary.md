# Glossary

Precise definitions of DDD terms as used in this skill, with the catalog anchor for each pattern term. Source tags: **E** = Evans (2003 book), **ER** = Evans's *DDD Reference* (2015), **V** = Vernon (2013), **X** = later or community extension. Use these meanings consistently; when a user uses a term differently, point out the difference before answering.

Jump to: [Strategic terms](#strategic-terms) · [Architecture terms](#architecture-terms) · [Tactical terms](#tactical-terms) · [Events and integration](#events-and-integration) · [Supple design](#supple-design) · [Commonly confused pairs](#commonly-confused-pairs)

---

## Strategic terms

| Term | Definition | Src | Catalog |
|---|---|---|---|
| Domain | The sphere of knowledge and activity the software addresses: what the organization does. Problem space. | E, V | [catalog/09-bounded-contexts-and-subdomains.md#subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains) |
| Subdomain | A part of the domain, an area of business capability and expertise. Discovered, not designed. Problem space. | V (formalized) | [catalog/09-bounded-contexts-and-subdomains.md#subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains) |
| Core Domain | The subdomain that differentiates the business and justifies the system; gets the best people and deepest modeling. Kept small. | E, V | [catalog/11-distillation.md#core-domain](catalog/11-distillation.md#core-domain) |
| Supporting subdomain | Business-specific and necessary but not differentiating; built simply or outsourced. | V | [catalog/09-bounded-contexts-and-subdomains.md#subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains) |
| Generic Subdomain | Needed by every business (auth, time zones, invoicing); buy, adopt or outsource. | E, V | [catalog/11-distillation.md#generic-subdomains](catalog/11-distillation.md#generic-subdomains) |
| Model | A selective abstraction of the domain used to solve specific problems; deliberately leaves most of reality out. | E | [catalog/01-knowledge-and-language.md#knowledge-crunching](catalog/01-knowledge-and-language.md#knowledge-crunching) |
| Ubiquitous Language | The rigorous shared vocabulary built on the model, used in speech, documents, tests and code, scoped to one bounded context. | E, V | [catalog/01-knowledge-and-language.md#ubiquitous-language](catalog/01-knowledge-and-language.md#ubiquitous-language) |
| Knowledge Crunching | Iterative joint learning between developers and experts that distills knowledge into a model. | E | [catalog/01-knowledge-and-language.md#knowledge-crunching](catalog/01-knowledge-and-language.md#knowledge-crunching) |
| Model-Driven Design | One model for analysis and implementation; the code expresses the model literally. | E | [catalog/01-knowledge-and-language.md#model-driven-design](catalog/01-knowledge-and-language.md#model-driven-design) |
| Hands-On Modelers | Whoever shapes the model also works in the code, and vice versa. | E | [catalog/01-knowledge-and-language.md#hands-on-modelers](catalog/01-knowledge-and-language.md#hands-on-modelers) |
| Bounded Context | Explicit boundary within which one model and its language apply consistently. Solution space. Defined linguistically first, then by team and technical artifacts. | E, V | [catalog/09-bounded-contexts-and-subdomains.md#bounded-context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |
| Continuous Integration (DDD sense) | Keeping one context's model unified by frequent merging, model tests and constant exercise of the language. Not the same as a CI server. | E | [catalog/09-bounded-contexts-and-subdomains.md#continuous-integration](catalog/09-bounded-contexts-and-subdomains.md#continuous-integration) |
| Splintering | A model fragmenting inside one context: duplicate concepts, false cognates. | E | [catalog/09-bounded-contexts-and-subdomains.md#continuous-integration](catalog/09-bounded-contexts-and-subdomains.md#continuous-integration) |
| Context Map | Document of all contexts in play and the relationship, translation and team dynamics on each edge. Maps what is, then what should be. | E, V | [catalog/10-context-mapping.md#context-map](catalog/10-context-mapping.md#context-map) |
| Upstream / Downstream (U/D) | Direction of influence: upstream model decisions affect downstream, not vice versa. Not the direction of data flow. | E, V (notation) | [catalog/10-context-mapping.md#context-map](catalog/10-context-mapping.md#context-map) |
| Partnership | Two teams that succeed or fail together plan and manage integration jointly. Symmetric. | ER, V | [catalog/10-context-mapping.md#partnership](catalog/10-context-mapping.md#partnership) |
| Shared Kernel | Small, explicitly shared subset of model/code/schema changed only by joint agreement, with a joint test suite. Symmetric. | E | [catalog/10-context-mapping.md#shared-kernel](catalog/10-context-mapping.md#shared-kernel) |
| Customer-Supplier Development | Downstream's needs are planned into upstream's backlog, backed by acceptance (contract) tests; needs a shared authority. | E | [catalog/10-context-mapping.md#customer-supplier-development](catalog/10-context-mapping.md#customer-supplier-development) |
| Conformist | Downstream adopts the upstream model wholesale to avoid translation. | E | [catalog/10-context-mapping.md#conformist](catalog/10-context-mapping.md#conformist) |
| Anticorruption Layer (ACL) | Downstream-owned translation layer (Facade, Adapter, Translator) that keeps the downstream model in its own language. | E, V | [catalog/10-context-mapping.md#anticorruption-layer](catalog/10-context-mapping.md#anticorruption-layer) |
| Open Host Service (OHS) | Upstream's documented, versioned protocol open to all consumers, instead of bespoke integrations. | E, V | [catalog/10-context-mapping.md#open-host-service](catalog/10-context-mapping.md#open-host-service) |
| Published Language (PL) | Documented interchange language separate from any internal model (custom schema or industry standard). | E, V | [catalog/10-context-mapping.md#published-language](catalog/10-context-mapping.md#published-language) |
| Separate Ways | Deliberately no integration because cost exceeds benefit. | E | [catalog/10-context-mapping.md#separate-ways](catalog/10-context-mapping.md#separate-ways) |
| Big Ball of Mud | Area with mixed models and no coherent boundaries; bound it, contain it with ACLs, strangle it. Term from Foote and Yoder (1997). | ER, V | [catalog/10-context-mapping.md#big-ball-of-mud](catalog/10-context-mapping.md#big-ball-of-mud) |
| Domain Vision Statement | About one page on the core domain and the value of the model. Not marketing, not requirements. | E | [catalog/11-distillation.md#domain-vision-statement](catalog/11-distillation.md#domain-vision-statement) |
| Highlighted Core | Making the core findable: a short distillation document or flags on core elements. | E | [catalog/11-distillation.md#highlighted-core](catalog/11-distillation.md#highlighted-core) |
| Cohesive Mechanism | A computational framework (graph search, solver) factored out so the core states *what* and the mechanism does *how*. | E | [catalog/11-distillation.md#cohesive-mechanisms](catalog/11-distillation.md#cohesive-mechanisms) |
| Segregated Core | Core concepts refactored into their own module, apart from supporting code. | E | [catalog/11-distillation.md#segregated-core](catalog/11-distillation.md#segregated-core) |
| Abstract Core | The essential abstractions extracted from several specialized modules into their own module. | E | [catalog/11-distillation.md#abstract-core](catalog/11-distillation.md#abstract-core) |
| Evolving Order | Large-scale structure emerges and changes with the system; none is better than the wrong one. | E | [catalog/12-large-scale-structure.md#evolving-order](catalog/12-large-scale-structure.md#evolving-order) |
| System Metaphor | A concrete analogy adopted as structure when it helps; its breakdown points documented. From XP. | E | [catalog/12-large-scale-structure.md#system-metaphor](catalog/12-large-scale-structure.md#system-metaphor) |
| Responsibility Layers | Domain layers by business responsibility (e.g. Potential, Operations, Commitment, Policy, Decision Support), dependencies downward, events upward. Not technical layers. | E | [catalog/12-large-scale-structure.md#responsibility-layers](catalog/12-large-scale-structure.md#responsibility-layers) |
| Knowledge Level | Objects that describe and constrain the operational model so rules change as data. From Fowler's *Analysis Patterns*. | E | [catalog/12-large-scale-structure.md#knowledge-level](catalog/12-large-scale-structure.md#knowledge-level) |
| Pluggable Component Framework | Framework around a mature abstract core where implementations substitute freely; hub and spoke. | E | [catalog/12-large-scale-structure.md#pluggable-component-framework](catalog/12-large-scale-structure.md#pluggable-component-framework) |
| Event Storming, Domain Storytelling, Example Mapping, Bounded Context Canvas | Workshop and documentation formats for discovering and recording the language and boundaries. | X | [catalog/01-knowledge-and-language.md#collaborative-modeling-techniques](catalog/01-knowledge-and-language.md#collaborative-modeling-techniques) |
| Pivotal event | In Event Storming, an event where actors, vocabulary and rules change; a candidate context boundary. | X | [catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries](catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries) |
| Core Domain Chart, Wardley map | Visual tools for classifying contexts by differentiation and complexity, or by evolution. Labels vary by source. | X | [catalog/11-distillation.md#core-domain](catalog/11-distillation.md#core-domain) |

## Architecture terms

| Term | Definition | Src | Catalog |
|---|---|---|---|
| Layered Architecture | UI, Application, Domain, Infrastructure with downward dependencies; Vernon inverts the infrastructure dependency (DIP). | E, V | [catalog/02-architecture.md#layered-architecture](catalog/02-architecture.md#layered-architecture) |
| Smart UI | Logic in screens over a shared database; legitimate for simple apps; mutually exclusive with model-driven design. | E | [catalog/02-architecture.md#smart-ui](catalog/02-architecture.md#smart-ui) |
| Hexagonal Architecture (Ports and Adapters) | Application and domain inside; every external actor through ports (application-defined interfaces) and adapters. Onion and Clean Architecture are the same idea. | V (Cockburn) | [catalog/02-architecture.md#hexagonal-architecture](catalog/02-architecture.md#hexagonal-architecture) |
| Driving / driven adapter | Inbound adapter that calls the application (REST, listener) / outbound adapter the application calls through a port (DB, broker). | V | [catalog/02-architecture.md#hexagonal-architecture](catalog/02-architecture.md#hexagonal-architecture) |
| CQRS | Separate command (write) model from query (read) model; projections update read models from events. | V (Young) | [catalog/02-architecture.md#cqrs](catalog/02-architecture.md#cqrs) |
| Projection | Subscriber that folds events into a query-shaped view; must be idempotent and checkpointed. | V | [catalog/02-architecture.md#cqrs](catalog/02-architecture.md#cqrs) |
| Event-Driven Architecture | Components and contexts integrate by publishing and reacting to events. | V | [catalog/02-architecture.md#event-driven-architecture](catalog/02-architecture.md#event-driven-architecture) |
| Long-Running Process | Multi-step, multi-transaction flow with explicit persistent state, correlation, timeouts and failure outcome; Vernon's executive + tracker. | V | [catalog/02-architecture.md#long-running-processes](catalog/02-architecture.md#long-running-processes) |
| Saga / Process Manager | Saga: sequence of local transactions with compensations (choreographed or orchestrated). Process Manager (EIP): central component deciding next steps from state. Framework "sagas" are usually process managers. | X | [catalog/02-architecture.md#long-running-processes](catalog/02-architecture.md#long-running-processes) |

## Tactical terms

| Term | Definition | Src | Catalog |
|---|---|---|---|
| Entity | Object defined by identity and continuity, not attributes. Equality by identity. | E, V | [catalog/03-entities-and-value-objects.md#entities](catalog/03-entities-and-value-objects.md#entities) |
| Identity Generation | Who creates an identity and when: user, application, persistence, another context; early vs late. | V | [catalog/03-entities-and-value-objects.md#identity-generation](catalog/03-entities-and-value-objects.md#identity-generation) |
| Value Object | Immutable, self-validating, compared by value, side-effect-free, replaceable conceptual whole. The default building block. | E, V | [catalog/03-entities-and-value-objects.md#value-objects](catalog/03-entities-and-value-objects.md#value-objects) |
| Standard Type | Enumerable descriptive type (status, currency) modeled as a value, usually an enum or sealed type with behavior. | V | [catalog/03-entities-and-value-objects.md#standard-types](catalog/03-entities-and-value-objects.md#standard-types) |
| Domain Service | Stateless domain operation that belongs to no single object, expressed in domain types and named in the language. | E, V | [catalog/04-services-and-modules.md#domain-services](catalog/04-services-and-modules.md#domain-services) |
| Application Service | Thin use-case coordinator: load, delegate, save; owns transactions and security; no business rules. | E, V | [catalog/04-services-and-modules.md#application-services](catalog/04-services-and-modules.md#application-services) |
| Module | Package/namespace organizing one model by concept, named in the language. | E, V | [catalog/04-services-and-modules.md#modules](catalog/04-services-and-modules.md#modules) |
| Aggregate | Cluster of entities and values with one root and a boundary; a transactional consistency boundary whose invariants hold at every commit. | E, V | [catalog/05-aggregates.md#aggregates](catalog/05-aggregates.md#aggregates) |
| Aggregate root | The single entity outside code may reference; global identity; guards invariants; carries the version. | E | [catalog/05-aggregates.md#aggregates](catalog/05-aggregates.md#aggregates) |
| Invariant | Business rule that must always be consistent; for aggregate design, one that must hold at commit time. | E, V | [catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries) |
| Vernon's four aggregate rules | Model true invariants in consistency boundaries; design small aggregates; reference other aggregates by identity; use eventual consistency outside the boundary. | V | [catalog/05-aggregates.md#aggregate-design-checklist](catalog/05-aggregates.md#aggregate-design-checklist) |
| Factory | Creates a complex object or aggregate atomically with invariants satisfied, in domain terms. | E, V | [catalog/06-factories-and-repositories.md#factories](catalog/06-factories-and-repositories.md#factories) |
| Reconstitution | Rebuilding a stored object: no new identity, no creation events, different validation. | E | [catalog/06-factories-and-repositories.md#factories](catalog/06-factories-and-repositories.md#factories) |
| Repository | Collection-like access to aggregate roots of one type; interface in the domain, implementation in infrastructure. | E, V | [catalog/06-factories-and-repositories.md#repositories](catalog/06-factories-and-repositories.md#repositories) |
| Collection- vs persistence-oriented repository | `add` with implicit change tracking vs `save` after every change. | V | [catalog/06-factories-and-repositories.md#repositories](catalog/06-factories-and-repositories.md#repositories) |

## Events and integration

| Term | Definition | Src | Catalog |
|---|---|---|---|
| Domain Event | Immutable past-tense record of something that happened that domain experts care about. | ER, V | [catalog/07-domain-events.md#domain-events](catalog/07-domain-events.md#domain-events) |
| Integration event | A domain event deliberately shaped and versioned for other contexts, in a published language. | X | [catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design](catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design) |
| Domain Event Publishing | Getting events to subscribers without loss, invention or double application: store with the change, forward, dedupe. | ER, V | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Transactional Outbox | Modern name for store-and-forward: event rows written in the business transaction, relayed later. | X | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Dual write | Writing the database and the broker in separate steps; loses or invents events on failure. | X | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Idempotent receiver | Handler that tolerates duplicates by natural idempotence or recorded processed IDs in the same transaction. | V, X | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Relay (outbox relay, forwarder) | Process that reads unsent stored events, publishes them and marks them sent after the broker confirms; its lag is the key health metric. | X | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Poison message / dead-letter queue | A message that fails every retry; after bounded retries it is moved to a dead-letter queue or parking lot, alerted on and replayed once fixed. | X | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Notification log | Vernon's pull-based feed of stored events in fixed, cacheable archived pages plus a current page. | V | [catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing) |
| Event Store | Append-only log of events with a monotonically increasing sequence; alongside state for forwarding, feeds, audit. | V | [catalog/07-domain-events.md#event-store](catalog/07-domain-events.md#event-store) |
| Event Sourcing | Persisting an aggregate as its event stream; state rebuilt by replay; append with expected version. | V | [catalog/07-domain-events.md#event-sourcing](catalog/07-domain-events.md#event-sourcing) |
| Upcasting | Transforming old event shapes into the current shape on read. | X | [catalog/07-domain-events.md#event-sourcing](catalog/07-domain-events.md#event-sourcing) |
| Event notification vs event-carried state transfer | Thin event + callback vs rich payload + local replica (Fowler's distinction). | X | [catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design](catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design) |

## Supple design

| Term | Definition | Src | Catalog |
|---|---|---|---|
| Refactoring Toward Deeper Insight | Changing model and code because domain understanding improved; breakthroughs follow (Share Pie). | E | [catalog/08-supple-design.md#refactoring-toward-deeper-insight](catalog/08-supple-design.md#refactoring-toward-deeper-insight) |
| Making Implicit Concepts Explicit | Promoting hidden constraints, processes and policies into named model elements. | E | [catalog/08-supple-design.md#making-implicit-concepts-explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit) |
| Specification | Predicate value object `isSatisfiedBy` used to validate, select, or build to order; composable with and/or/not. | E | [catalog/08-supple-design.md#specification](catalog/08-supple-design.md#specification) |
| Intention-Revealing Interfaces | Names describe effect and purpose in the language, not mechanism. | E | [catalog/08-supple-design.md#intention-revealing-interfaces](catalog/08-supple-design.md#intention-revealing-interfaces) |
| Side-Effect-Free Functions | Complex logic in functions returning results without changing state, usually on values; commands kept simple. | E | [catalog/08-supple-design.md#side-effect-free-functions](catalog/08-supple-design.md#side-effect-free-functions) |
| Assertions | Explicit post-conditions and invariants, in code, tests or types. | E | [catalog/08-supple-design.md#assertions](catalog/08-supple-design.md#assertions) |
| Conceptual Contours | Decomposing along the domain's natural seams so changes localize. | E | [catalog/08-supple-design.md#conceptual-contours](catalog/08-supple-design.md#conceptual-contours) |
| Standalone Classes | Dependencies cut to the essential minimum so a concept is understood alone. | E | [catalog/08-supple-design.md#standalone-classes](catalog/08-supple-design.md#standalone-classes) |
| Closure of Operations | Operations returning the same type as their arguments (T x T -> T); with identity and associativity, a monoid. | E | [catalog/08-supple-design.md#closure-of-operations](catalog/08-supple-design.md#closure-of-operations) |
| Declarative Design | Rules stated as composed supple building blocks, not procedures; skeptical of generic rule engines and code generation. | E | [catalog/08-supple-design.md#declarative-design](catalog/08-supple-design.md#declarative-design) |
| Anemic domain model | Classes with domain names but only data and setters, all behavior in services: a transaction script in DDD clothing. Named by Fowler; attacked by Vernon. | V, X | [catalog/01-knowledge-and-language.md#model-driven-design](catalog/01-knowledge-and-language.md#model-driven-design) |

---

## Commonly confused pairs

| Pair | Distinction |
|---|---|
| Subdomain vs Bounded Context | Subdomain is problem space (discovered); bounded context is solution space (designed). Aim for 1:1 on new work; legacy contexts often span several subdomains. |
| Bounded Context vs Module | Context = language boundary, translation needed across it. Module = organization inside one language. Same word, same meaning → module. |
| Bounded Context vs Microservice | Model boundary vs deployment boundary. A service should not span contexts; a context may be several services. "One service per entity" is an anti-pattern. |
| Domain vs Domain model | The business reality vs a selective abstraction of it for a purpose. |
| Ubiquitous Language vs glossary | The language lives in code, tests and speech within one context; a glossary is a snapshot that mirrors it. |
| Ubiquitous vs enterprise-wide | "Ubiquitous" means pervasive inside one context, never one vocabulary for the whole company. |
| Entity vs JPA/ORM `@Entity` | DDD entity = identity-defined concept; ORM entity = mapped row. Values can be ORM-mapped rows without being DDD entities. |
| Entity vs Value Object | Identity and continuity vs attributes and replaceability. Context decides (an address can be either). |
| Aggregate vs Entity | Aggregate is a consistency cluster with a root; the root is an entity; internal entities have only local identity. |
| Aggregate vs object graph / "everything that belongs together" | Boundaries follow true invariants and contention, not composition ("has-a"). |
| Invariant vs validation rule | Invariant must hold at commit across the aggregate; many "rules" tolerate lag and belong to events or processes. |
| Domain Service vs Application Service | Rules vs orchestration; domain types vs commands/DTOs; never owns transactions vs owns transactions and security. |
| Repository vs DAO | Repository = collection of aggregate roots in domain terms; DAO = table access. |
| Repository vs generic `Repository<T>` | One domain-specific interface per aggregate; a framework base interface may sit behind it, never exposed to the domain. |
| Factory vs constructor | Constructors suffice for simple objects; factories for complex, parent-scoped, polymorphic or cross-context creation. |
| Creation vs reconstitution | New identity and creation events vs rebuild from storage with neither. |
| Domain Event vs integration event | Internal model fact vs curated, versioned published contract. |
| Domain Event vs command | Past-tense fact anyone may react to (`UserAssignedToRole`) vs instruction to one receiver (`SendWelcomeEmail`). |
| Domain Event vs CRUD event | `CargoRerouted` carries meaning; `CargoUpdated` with a diff does not. |
| Event Store vs Event Sourcing | Events stored alongside state vs stream as the system of record. |
| CQRS vs Event Sourcing | Independent; often paired because event-sourced aggregates need projections for queries. |
| Outbox vs event store | Both store events with the change in one local transaction; an outbox is typically a relay table, an event store a durable log for feeds, audit or sourcing. |
| Saga vs Long-Running Process vs Process Manager | Saga emphasizes compensation (choreographed or orchestrated); Vernon's long-running process and EIP's process manager are orchestrated with explicit state. |
| ACL vs Conformist | Translate to protect your model vs adopt the upstream model to save translation. |
| ACL vs Open Host Service | Downstream's protective translation vs upstream's published protocol; they often meet on one edge. |
| Open Host Service vs Published Language | Where and how it is said (protocol) vs what is said (documented language). |
| Published Language vs canonical data model | Per-context or industry interchange language vs one enterprise schema for all; the latter is an anti-pattern. |
| Shared Kernel vs "common" library | Tiny, jointly governed, two close teams vs ungoverned shared entities used by many services. |
| Partnership vs Customer-Supplier | Joint planning, symmetric vs downstream's needs negotiated into upstream backlog. |
| Upstream/downstream vs data flow | Influence direction, not message direction; a downstream can send data upstream. |
| Core Domain vs "important" | Differentiating, not merely necessary; payroll is critical but rarely core. |
| Generic Subdomain vs Cohesive Mechanism | Model of part of the world vs computation with its own formal concepts. |
| Segregated Core vs Abstract Core | Move concrete core away from supporting code vs extract shared abstractions from specialized modules. |
| Responsibility Layers vs technical layers | Business responsibility strata inside the domain layer vs UI/application/domain/infrastructure. |
| Knowledge Level vs rules engine | Typed configuration of known concepts vs arbitrary user-defined behavior. |
| Specification vs repository finder | Domain predicate reusable for validation, selection, building vs storage-specific query method. |
| Hexagonal vs Layered | With dependency inversion they converge; hexagonal drops "top" and "bottom" for many ports. |
| Continuous Integration (DDD) vs CI server | Conceptual and code unification within a context vs green builds; the server is necessary, not sufficient. |
