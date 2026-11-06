# Domain-Driven Design: Deep-Dive Reference

This is the master index for a deep dive into Domain-Driven Design (DDD) that combines its two foundational books:

| | **Evans: the "blue book"** | **Vernon: the "red book"** |
|---|---|---|
| Title | *Domain-Driven Design: Tackling Complexity in the Heart of Software* | *Implementing Domain-Driven Design* |
| Year | 2003 (plus the *DDD Reference*, 2015) | 2013 (plus *DDD Distilled*, 2016) |
| Role | Defines the philosophy and the full pattern language | Shows how to build it with modern architecture |
| Running example | Cargo shipping (Cargo, Itinerary, HandlingEvent, Voyage) | SaaSOvation: Identity and Access, CollabOvation, ProjectOvation |
| Strongest on | Ubiquitous Language, supple design, distillation, large-scale structure | Aggregate design rules, Domain Events, hexagonal architecture/CQRS, integrating Bounded Contexts, event sourcing |
| Ordering | Tactical first (Parts II–III), strategic last (Part IV) | Strategic first (ch. 2–4), then tactical |

The deep dive covers **63 patterns** in 12 files in this folder. Each pattern has the same shape:

- **Intent** and **Sources**: the pattern in one sentence, and the chapters in each book that cover it.
- **Problem**: what goes wrong without it.
- **Forces**: the competing concerns.
- **Solution**: the pattern in depth, with diagrams and code.
- **Evans vs. Vernon**: where the books agree, where Vernon refines Evans, and what modern practice has changed.
- **Proper Use Cases**: concrete scenarios where it fits.
- **When Not to Use / Pitfalls**: misuse and failure modes.
- **Implementation Notes**: guidance for today's frameworks and tools.
- **Related Patterns**: cross-links to patterns that work alongside it.

## The Shape of DDD

DDD has two halves. **Strategic design** decides *where* the model boundaries are and *where* to invest. **Tactical design** decides *how* to build a rich model inside one boundary. Most failed DDD adoptions do the tactical work (entities, repositories) and skip the strategic work, which is where most of the value is.

```mermaid
flowchart TB
    subgraph STRATEGIC["Strategic Design — boundaries & investment"]
      UL[Ubiquitous Language] --- BC[Bounded Context]
      BC --- CM[Context Map]
      SD[Subdomains] --- BC
      CD[Core Domain / Distillation] --- SD
      CM --- REL["Partnership · Shared Kernel · Customer-Supplier · Conformist<br/>ACL · Open Host Service · Published Language · Separate Ways · Big Ball of Mud"]
      LSS[Large-Scale Structure] --- CM
    end
    subgraph TACTICAL["Tactical Design — inside one Bounded Context"]
      MDD[Model-Driven Design] --> ARCH[Layered / Hexagonal Architecture]
      ARCH --> ENT[Entities] & VO[Value Objects] & SVC[Domain Services] & MOD[Modules]
      ENT & VO --> AGG[Aggregates]
      AGG --> FAC[Factories] & REPO[Repositories] & DE[Domain Events]
      DE --> ES[Event Sourcing / CQRS]
      SUP[Supple Design: Specification, Side-Effect-Free Functions, ...] -.refines.-> ENT & VO & AGG
    end
    BC ==>|scopes| MDD
    UL ==>|names everything in| TACTICAL
```

---

## Full Pattern Index

### Strategic Design

#### [Knowledge Crunching and the Ubiquitous Language](01-knowledge-and-language.md)

| Pattern | In one line |
|---|---|
| [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language) | One shared, precise vocabulary used in conversation, code and tests, scoped to a single Bounded Context. |
| [Knowledge Crunching](01-knowledge-and-language.md#knowledge-crunching) | Developers and domain experts iterate together, distilling the domain into a model. |
| [Model-Driven Design](01-knowledge-and-language.md#model-driven-design) | The code *is* the model. No separate analysis model that drifts out of date. |
| [Hands-On Modelers](01-knowledge-and-language.md#hands-on-modelers) | The people who shape the model also write the code. |

#### [Bounded Contexts and Subdomains](09-bounded-contexts-and-subdomains.md)

| Pattern | In one line |
|---|---|
| [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context) | An explicit boundary inside which one model and one language apply. |
| [Subdomains](09-bounded-contexts-and-subdomains.md#subdomains) | The problem space divided into core, supporting and generic subdomains (Vernon). |
| [Continuous Integration](09-bounded-contexts-and-subdomains.md#continuous-integration) | Keep a single context's model unified through frequent merging and testing. |

#### [Context Mapping](10-context-mapping.md)

| Pattern | In one line |
|---|---|
| [Context Map](10-context-mapping.md#context-map) | A map of the existing contexts and how they relate, technically and organizationally. |
| [Partnership](10-context-mapping.md#partnership) | Two teams that succeed or fail together and plan changes jointly. |
| [Shared Kernel](10-context-mapping.md#shared-kernel) | A small, explicitly shared subset of the model that both teams change together. |
| [Customer-Supplier Development](10-context-mapping.md#customer-supplier-development) | The upstream team plans for the downstream team's needs. |
| [Conformist](10-context-mapping.md#conformist) | The downstream team adopts the upstream model as-is. |
| [Anticorruption Layer](10-context-mapping.md#anticorruption-layer) | A translation layer that protects your model from a foreign one. |
| [Open Host Service](10-context-mapping.md#open-host-service) | A well-defined protocol or API published for many consumers. |
| [Published Language](10-context-mapping.md#published-language) | A documented shared interchange language (OpenAPI, CloudEvents, FHIR, ISO 20022). |
| [Separate Ways](10-context-mapping.md#separate-ways) | Don't integrate at all when the cost outweighs the benefit. |
| [Big Ball of Mud](10-context-mapping.md#big-ball-of-mud) | Draw a boundary around the mess and don't let it spread. |

#### [Distillation](11-distillation.md)

| Pattern | In one line |
|---|---|
| [Core Domain](11-distillation.md#core-domain) | The part of the domain that differentiates the business. Put your best people there. |
| [Generic Subdomains](11-distillation.md#generic-subdomains) | Necessary but non-differentiating. Buy, outsource or simplify. |
| [Domain Vision Statement](11-distillation.md#domain-vision-statement) | A one-page statement of the Core Domain's value proposition. |
| [Highlighted Core](11-distillation.md#highlighted-core) | Make the core visible: a distillation document, or flagged elements. |
| [Cohesive Mechanisms](11-distillation.md#cohesive-mechanisms) | Extract computational machinery into its own framework. |
| [Segregated Core](11-distillation.md#segregated-core) | Refactor the core away from the supporting code. |
| [Abstract Core](11-distillation.md#abstract-core) | Put the most fundamental concepts in an abstract model of their own. |

#### [Large-Scale Structure](12-large-scale-structure.md)

| Pattern | In one line |
|---|---|
| [Evolving Order](12-large-scale-structure.md#evolving-order) | Let a system-wide structure emerge and change with the system. |
| [System Metaphor](12-large-scale-structure.md#system-metaphor) | A shared metaphor that guides how the system is understood. |
| [Responsibility Layers](12-large-scale-structure.md#responsibility-layers) | Layers defined by domain responsibility (Potential → Operations → Policy), not by technology. |
| [Knowledge Level](12-large-scale-structure.md#knowledge-level) | A meta-model that configures the behavior of the operational model. |
| [Pluggable Component Framework](12-large-scale-structure.md#pluggable-component-framework) | An abstract core with interchangeable plug-in components. |

### Architecture

#### [Architecture for DDD](02-architecture.md)

| Pattern | In one line |
|---|---|
| [Layered Architecture](02-architecture.md#layered-architecture) | UI, Application, Domain and Infrastructure layers, with the domain isolated. |
| [Smart UI](02-architecture.md#smart-ui) | Evans's deliberate anti-pattern: logic in the UI. Sometimes the right call for simple apps. |
| [Hexagonal Architecture](02-architecture.md#hexagonal-architecture) | Ports and adapters: the domain at the center, infrastructure as plug-ins (Vernon's default). |
| [CQRS](02-architecture.md#cqrs) | Separate command and query models, with the query side built from projections. |
| [Event-Driven Architecture](02-architecture.md#event-driven-architecture) | Contexts integrate through published Domain Events. |
| [Long-Running Processes](02-architecture.md#long-running-processes) | Track multi-step, cross-context processes, with timeouts (a saga or process manager). |

### Tactical Design

#### [Entities and Value Objects](03-entities-and-value-objects.md)

| Pattern | In one line |
|---|---|
| [Entities](03-entities-and-value-objects.md#entities) | Objects defined by identity and continuity over time, not by their attributes. |
| [Identity Generation](03-entities-and-value-objects.md#identity-generation) | Generated by the user, the app (UUID/ULID), the database, or another context; early or late. |
| [Value Objects](03-entities-and-value-objects.md#value-objects) | Immutable, compared by value, side-effect-free. Prefer them wherever possible. |
| [Standard Types](03-entities-and-value-objects.md#standard-types) | Descriptive, enum-like types modeled as values. |

#### [Services and Modules](04-services-and-modules.md)

| Pattern | In one line |
|---|---|
| [Domain Services](04-services-and-modules.md#domain-services) | Stateless domain operations that don't naturally belong to any single object. |
| [Application Services](04-services-and-modules.md#application-services) | A thin coordinator for each use case. Owns transactions and security; contains no business rules. |
| [Modules](04-services-and-modules.md#modules) | Packages named in the Ubiquitous Language, with high cohesion and low coupling. |

#### [Aggregates](05-aggregates.md)

| Pattern | In one line |
|---|---|
| [Aggregates](05-aggregates.md#aggregates) | A cluster of objects that forms one consistency boundary, reached only through its root. |
| [Model True Invariants in Consistency Boundaries](05-aggregates.md#model-true-invariants-in-consistency-boundaries) | Vernon's rule 1: the boundary encloses what must be consistent *at commit time*, and nothing more. |
| [Design Small Aggregates](05-aggregates.md#design-small-aggregates) | Vernon's rule 2: a root plus value objects, by default. |
| [Reference Other Aggregates by Identity](05-aggregates.md#reference-other-aggregates-by-identity) | Vernon's rule 3: hold IDs, not object references. |
| [Use Eventual Consistency Outside the Boundary](05-aggregates.md#use-eventual-consistency-outside-the-boundary) | Vernon's rule 4: one transaction changes one aggregate, and other aggregates catch up through events. |

#### [Factories and Repositories](06-factories-and-repositories.md)

| Pattern | In one line |
|---|---|
| [Factories](06-factories-and-repositories.md#factories) | Encapsulate complex creation logic so every aggregate starts out valid. |
| [Repositories](06-factories-and-repositories.md#repositories) | Collection-like access to aggregates, one repository per aggregate. Collection-oriented or persistence-oriented. |

#### [Domain Events](07-domain-events.md)

| Pattern | In one line |
|---|---|
| [Domain Events](07-domain-events.md#domain-events) | A past-tense record of something that happened and matters to domain experts. |
| [Domain Event Publishing](07-domain-events.md#domain-event-publishing) | Publish events locally and to remote contexts reliably: outbox, forwarding, notification logs. |
| [Event Store](07-domain-events.md#event-store) | An append-only store of events, used for forwarding, auditing and notification feeds. |
| [Event Sourcing](07-domain-events.md#event-sourcing) | Persist an aggregate as its stream of events (Vernon's A+ES appendix). |

#### [Refactoring Toward Deeper Insight and Supple Design](08-supple-design.md)

| Pattern | In one line |
|---|---|
| [Refactoring Toward Deeper Insight](08-supple-design.md#refactoring-toward-deeper-insight) | Refactor because the domain understanding changed, not only for code hygiene. Breakthroughs follow. |
| [Making Implicit Concepts Explicit](08-supple-design.md#making-implicit-concepts-explicit) | Turn hidden rules, constraints and processes into named model objects. |
| [Specification](08-supple-design.md#specification) | A predicate object used for validation, selection and building to order. |
| [Intention-Revealing Interfaces](08-supple-design.md#intention-revealing-interfaces) | Names describe effect and purpose, not mechanism. |
| [Side-Effect-Free Functions](08-supple-design.md#side-effect-free-functions) | Put complex logic in pure functions, usually on value objects. |
| [Assertions](08-supple-design.md#assertions) | State post-conditions and invariants explicitly. |
| [Conceptual Contours](08-supple-design.md#conceptual-contours) | Split the design along the domain's natural seams. |
| [Standalone Classes](08-supple-design.md#standalone-classes) | Cut dependencies until a concept can be understood on its own. |
| [Closure of Operations](08-supple-design.md#closure-of-operations) | Operations whose result has the same type as their arguments (T × T → T). |
| [Declarative Design](08-supple-design.md#declarative-design) | Compose rules declaratively, e.g. specifications combined with and/or/not. |

---

## Problem → Pattern Quick-Finder

| If you're seeing… | Reach for |
|---|---|
| Developers and business people talk past each other, and code names don't match the business's | [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language), [Knowledge Crunching](01-knowledge-and-language.md#knowledge-crunching) |
| "Customer" means five different things and one giant model satisfies nobody | [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context) |
| You don't know where to spend your best engineers | [Core Domain](11-distillation.md#core-domain), [Subdomains](09-bounded-contexts-and-subdomains.md#subdomains) |
| A legacy system's model is leaking into your new service | [Anticorruption Layer](10-context-mapping.md#anticorruption-layer) |
| Integration keeps breaking whenever another team ships | [Context Map](10-context-mapping.md#context-map), then a relationship: [Customer-Supplier Development](10-context-mapping.md#customer-supplier-development), [Open Host Service](10-context-mapping.md#open-host-service), [Published Language](10-context-mapping.md#published-language) |
| Business logic is scattered through controllers and services, with entities that are only getters and setters | [Model-Driven Design](01-knowledge-and-language.md#model-driven-design), [Entities](03-entities-and-value-objects.md#entities), [Value Objects](03-entities-and-value-objects.md#value-objects) |
| Constant optimistic-lock failures and huge object graphs loaded for small changes | [Design Small Aggregates](05-aggregates.md#design-small-aggregates), [Reference Other Aggregates by Identity](05-aggregates.md#reference-other-aggregates-by-identity) |
| One use case updates several aggregates in a single transaction | [Use Eventual Consistency Outside the Boundary](05-aggregates.md#use-eventual-consistency-outside-the-boundary), [Domain Events](07-domain-events.md#domain-events) |
| Primitive obsession: strings for emails, decimals for money | [Value Objects](03-entities-and-value-objects.md#value-objects) |
| Business rules are buried in `if` statements and repeated across queries and validation | [Specification](08-supple-design.md#specification), [Making Implicit Concepts Explicit](08-supple-design.md#making-implicit-concepts-explicit) |
| The domain model is coupled to the ORM, the web framework and the message broker | [Hexagonal Architecture](02-architecture.md#hexagonal-architecture) |
| Read screens need data shaped completely differently from the write model | [CQRS](02-architecture.md#cqrs) |
| You need a complete audit history, or need to rebuild state at any point in time | [Event Sourcing](07-domain-events.md#event-sourcing), [Event Store](07-domain-events.md#event-store) |
| A multi-step process spans several contexts and needs timeouts | [Long-Running Processes](02-architecture.md#long-running-processes) |
| A simple CRUD app with no real domain complexity | [Smart UI](02-architecture.md#smart-ui), or plain transaction scripts. DDD's tactical patterns aren't worth it here. |

## Book-to-File Map

| Evans chapter | File | | Vernon chapter | File |
|---|---|---|---|---|
| 1 Crunching Knowledge | [01](01-knowledge-and-language.md) | | 1 Getting Started with DDD | [01](01-knowledge-and-language.md) |
| 2 Communication and the Use of Language | [01](01-knowledge-and-language.md) | | 2 Domains, Subdomains, and Bounded Contexts | [09](09-bounded-contexts-and-subdomains.md) |
| 3 Binding Model and Implementation | [01](01-knowledge-and-language.md) | | 3 Context Maps | [10](10-context-mapping.md) |
| 4 Isolating the Domain | [02](02-architecture.md) | | 4 Architecture | [02](02-architecture.md) |
| 5 A Model Expressed in Software | [03](03-entities-and-value-objects.md), [04](04-services-and-modules.md) | | 5 Entities / 6 Value Objects | [03](03-entities-and-value-objects.md) |
| 6 The Life Cycle of a Domain Object | [05](05-aggregates.md), [06](06-factories-and-repositories.md) | | 7 Services / 9 Modules | [04](04-services-and-modules.md) |
| 8–10, 13 Breakthrough, Implicit Concepts, Supple Design, Deeper Insight | [08](08-supple-design.md) | | 8 Domain Events | [07](07-domain-events.md) |
| 14 Maintaining Model Integrity | [09](09-bounded-contexts-and-subdomains.md), [10](10-context-mapping.md) | | 10 Aggregates | [05](05-aggregates.md) |
| 15 Distillation | [11](11-distillation.md) | | 11 Factories / 12 Repositories | [06](06-factories-and-repositories.md) |
| 16 Large-Scale Structure / 17 Bringing the Strategy Together | [12](12-large-scale-structure.md) | | 13 Integrating Bounded Contexts | [10](10-context-mapping.md), [02](02-architecture.md) |
| *DDD Reference* (2015): Domain Events, Partnership, Big Ball of Mud | [07](07-domain-events.md), [10](10-context-mapping.md) | | 14 Application / Appendix A: A+ES | [04](04-services-and-modules.md), [07](07-domain-events.md) |

Evans ch. 7 (the extended cargo example), ch. 11 (analysis patterns) and ch. 12 (design patterns: Strategy, Composite) are woven into the files where they apply.

## Worked Example: SaaSOvation's ProjectOvation, Strategic to Tactical

```
STRATEGIC
  Subdomains:  Agile Project Management (CORE)   Collaboration (supporting)   Identity & Access (generic)
  Contexts:    [Agile PM Context]  ◀──ACL── [Identity & Access Context: Open Host Service + Published Language]
               [Agile PM Context]  ◀──ACL── [Collaboration Context]  (discussions created for products/backlog items)
  Language:    "Product", "BacklogItem", "Sprint", "commit to sprint" — only these meanings inside Agile PM

TACTICAL (inside Agile PM)
  Hexagonal: REST adapter ─▶ ProductApplicationService ─▶ Product aggregate ─▶ ProductRepository port ─▶ DB adapter
  Aggregates (after Vernon's redesign — small, referenced by identity):
     Product {ProductId, name, description}          BacklogItem {BacklogItemId, ProductId, SprintId?, story, status}
     Release {ReleaseId, ProductId, ...}              Sprint {SprintId, ProductId, goals, ...}
  Factory method:  product.planBacklogItem(...) → new BacklogItem   (Product enforces creation rules)
  Value Objects:   ProductId, BacklogItemId, BusinessPriority, TeamMemberId, StoryPoints
  Command:  backlogItem.commitTo(sprint)  → emits BacklogItemCommitted (Domain Event)
  Eventual consistency:  Sprint's committed-items view updated from BacklogItemCommitted in a separate transaction
  Publishing:  event stored with the aggregate change in one transaction → forwarded to the message bus → Collaboration context
  Query side:  CQRS projection "Sprint board" built from events
```

## Connections to the Other Deep Dives

| DDD | Microservices Patterns (see the `microservices-patterns` skill) | Enterprise Integration Patterns (see the `enterprise-integration-patterns` skill) | Designing Data-Intensive Applications (see the `designing-data-intensive-applications` skill) |
|---|---|---|---|
| Bounded Context / Subdomains | Decompose by Subdomain (see the `microservices-patterns` skill) | — | — |
| Aggregates | Aggregate (see the `microservices-patterns` skill) | — | Write Skew and Phantoms (see the `designing-data-intensive-applications` skill) (invariants spanning objects) |
| Domain Events | Domain Event (see the `microservices-patterns` skill) | Event Message (see the `enterprise-integration-patterns` skill) | — |
| Domain Event Publishing | Transactional Outbox (see the `microservices-patterns` skill) | Idempotent Receiver (see the `enterprise-integration-patterns` skill) | Derived Data Integration (see the `designing-data-intensive-applications` skill) |
| Event Sourcing | Event Sourcing (see the `microservices-patterns` skill) | — | Event Sourcing (see the `designing-data-intensive-applications` skill) |
| CQRS | CQRS (see the `microservices-patterns` skill) | — | — |
| Long-Running Processes | Saga (see the `microservices-patterns` skill) | Process Manager (see the `enterprise-integration-patterns` skill) | — |
| Anticorruption Layer | Anti-Corruption Layer (see the `microservices-patterns` skill) | Message Translator (see the `enterprise-integration-patterns` skill) | — |
| Published Language | — | Canonical Data Model (see the `enterprise-integration-patterns` skill) | Forward and Backward Compatibility (see the `designing-data-intensive-applications` skill) |

## Suggested Reading Paths

- **First DDD project:** [Ubiquitous Language](01-knowledge-and-language.md), then [Bounded Contexts](09-bounded-contexts-and-subdomains.md), [Context Mapping](10-context-mapping.md), [Core Domain](11-distillation.md#core-domain), and only then the tactical files. That is Vernon's order, and it is the one to follow.
- **Fixing an anemic domain model:** [Entities and Value Objects](03-entities-and-value-objects.md), then [Aggregates](05-aggregates.md), then [Supple Design](08-supple-design.md).
- **Designing microservices boundaries:** [Bounded Contexts](09-bounded-contexts-and-subdomains.md), then [Context Mapping](10-context-mapping.md), then [Aggregates and Microservices](05-aggregates.md), then [Domain Events](07-domain-events.md).
- **Event-driven or event-sourced systems:** [Domain Events](07-domain-events.md), then [CQRS](02-architecture.md#cqrs), then [Long-Running Processes](02-architecture.md#long-running-processes).
- **Leading architecture across many teams:** [Distillation](11-distillation.md), then [Large-Scale Structure](12-large-scale-structure.md), then [Context Mapping](10-context-mapping.md).
