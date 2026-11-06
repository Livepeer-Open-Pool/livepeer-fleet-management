# Anti-Patterns

A catalogue of DDD smells for DIAGNOSE and REVIEW modes. Each entry gives the smell (what you see), why it hurts, how to confirm it, the remedy with its catalog pattern, and when the same shape is *not* a smell. Confirm before you flag: many entries have legitimate exceptions, and simple CRUD contexts are exempt from most tactical advice. Severity guidance is in [review-checklist.md](review-checklist.md). When you report a smell, use its name and the pattern's source (Evans or Vernon); do not cite this file or the catalog paths.

## Index

| Smell | Remedy |
|---|---|
| [Enterprise canonical model](#enterprise-canonical-model) | Bounded Context, Published Language |
| [Microservice per entity](#microservice-per-entity) | Bounded Context, Modules |
| [Shared database across contexts](#shared-database-across-contexts) | Bounded Context, Open Host Service |
| [Everything is core](#everything-is-core) | Core Domain, Subdomains |
| [Conformist core](#conformist-core) | Anticorruption Layer |
| [Aspirational context map](#aspirational-context-map) | Context Map (as-is first) |
| [Common library as shared kernel](#common-library-as-shared-kernel) | Shared Kernel (small), Published Language |
| [Modeling inside the mud](#modeling-inside-the-mud) | Big Ball of Mud, Anticorruption Layer |
| [Anemic domain model](#anemic-domain-model) | Model-Driven Design, Entities, Value Objects |
| [Language only in documents](#language-only-in-documents) | Ubiquitous Language, Continuous Integration |
| [Manager, Helper and Util services](#manager-helper-and-util-services) | Domain Services, Making Implicit Concepts Explicit |
| [Hidden business rules](#hidden-business-rules) | Making Implicit Concepts Explicit, Specification |
| [Primitive obsession](#primitive-obsession) | Value Objects |
| [Mutable value objects](#mutable-value-objects) | Value Objects, Side-Effect-Free Functions |
| [Late identity](#late-identity) | Identity Generation |
| [Giant aggregate](#giant-aggregate) | Design Small Aggregates |
| [Object references across aggregates](#object-references-across-aggregates) | Reference Other Aggregates by Identity |
| [Multi-aggregate transaction](#multi-aggregate-transaction) | Use Eventual Consistency Outside the Boundary |
| [Splitting below the invariant](#splitting-below-the-invariant) | Model True Invariants in Consistency Boundaries |
| [Set-wide rule inside an aggregate](#set-wide-rule-inside-an-aggregate) | Constraint, dedicated aggregate, compensation |
| [Generic repository](#generic-repository) | Repositories |
| [Repository for an internal entity](#repository-for-an-internal-entity) | Aggregates, Repositories |
| [Repository injected into an aggregate](#repository-injected-into-an-aggregate) | Reference Other Aggregates by Identity |
| [Unversioned child change](#unversioned-child-change) | Aggregates (optimistic concurrency) |
| [CRUD events](#crud-events) | Domain Events |
| [Commands disguised as events](#commands-disguised-as-events) | Domain Events |
| [Dual write](#dual-write) | Domain Event Publishing, Event Store |
| [Non-idempotent consumer](#non-idempotent-consumer) | Domain Event Publishing |
| [Unoperated event pipeline](#unoperated-event-pipeline) | Domain Event Publishing (monitoring, dead letters, reconciliation) |
| [Leaky anticorruption layer](#leaky-anticorruption-layer) | Anticorruption Layer |
| [Aggregate as public contract](#aggregate-as-public-contract) | Open Host Service, Published Language |
| [Choreography spaghetti and god orchestrators](#choreography-spaghetti-and-god-orchestrators) | Long-Running Processes |
| [Tactical patterns on CRUD](#tactical-patterns-on-crud) | Smart UI, transaction script |
| [Fat application service](#fat-application-service) | Application Services |
| [Event sourcing or CQRS everywhere](#event-sourcing-or-cqrs-everywhere) | CQRS, Event Sourcing (per context) |
| [Smart UI mixed with a domain model](#smart-ui-mixed-with-a-domain-model) | Smart UI, Layered Architecture |
| [Premature large-scale structure](#premature-large-scale-structure) | Evolving Order |

## Strategic

### Enterprise canonical model
- **Smell:** One `Customer`, `Product` or `Order` class or schema shared by every department and service, with dozens of nullable fields only some teams set.
- **Why it hurts:** Every change needs a multi-team meeting; nobody can say which invariants hold; the model serves no context well.
- **Diagnosis:** Ask three teams to define the term. Count fields each team never reads. Look for flags that mean different things to different teams.
- **Remedy:** One model per [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context), translated at the edges; exchange a per-context [Published Language](catalog/10-context-mapping.md#published-language).
- **Not a smell when:** A genuine industry standard (FHIR, ISO 20022) is the exchange format between contexts, with each context translating to its own internal model.

### Microservice per entity
- **Smell:** `ProductService`, `BacklogItemService`, `SprintService` deployed separately while sharing one language; or a dozen nano-contexts owned by one team.
- **Why it hurts:** One model is split across network calls; invariants become distributed transactions; the language has no home.
- **Diagnosis:** Do the services use the same terms with the same meanings? Does one use case call several of them synchronously to stay consistent?
- **Remedy:** Draw the context by language, then use [Modules](catalog/04-services-and-modules.md#modules) inside it; one context may still deploy as several services. See [Finding Boundaries](catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries).
- **Not a smell when:** One context deploys a command service, a projection worker and a scheduler that share one model and one team.

### Shared database across contexts
- **Smell:** Two contexts read or write the same tables, schema or credentials; integration happens through views or nightly exports nobody owns.
- **Why it hurts:** It silently reintroduces a single model; schema changes break unknown consumers; it is the most invisible kind of [Shared Kernel](catalog/10-context-mapping.md#shared-kernel).
- **Diagnosis:** Compare connection strings and grants across deployments; search for cross-schema SQL.
- **Remedy:** A schema per context; integrate through an [Open Host Service](catalog/10-context-mapping.md#open-host-service) or events; during migration, list shared tables explicitly as a temporary kernel.
- **Not a smell when:** One database server hosts separate schemas per context with no cross-schema access, or a read-only reporting join in a query service over aggregates of the same context.

### Everything is core
- **Smell:** The subdomain list marks most areas as core; the best engineers build identity, notifications or a workflow engine.
- **Why it hurts:** Investment is spread evenly, so the differentiating model stays shallow; generic problems get custom builds.
- **Diagnosis:** Ask "would a competitor pay for this?" for each subdomain. More than about three core subdomains means no prioritization happened.
- **Remedy:** Reclassify with [Subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains) and [Core Domain](catalog/11-distillation.md#core-domain); buy or adopt [Generic Subdomains](catalog/11-distillation.md#generic-subdomains); record a [Domain Vision Statement](catalog/11-distillation.md#domain-vision-statement).
- **Not a smell when:** A small product genuinely has one core and one or two supporting areas. Generic is relative: billing is core for a payments company.

### Conformist core
- **Smell:** The Core Domain uses a vendor's, ERP's or legacy system's types and identifiers directly (`CrmOpportunity` in the sales core).
- **Why it hurts:** You differentiate on someone else's model; upstream change rate dictates yours.
- **Diagnosis:** Grep the core's domain package for upstream DTO and SDK types; check whether the team ever chose to conform.
- **Remedy:** Put an [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) in front of the core; relabel the edge honestly on the [Context Map](catalog/10-context-mapping.md#context-map). See [context-mapping-guide.md](context-mapping-guide.md).
- **Not a smell when:** The downstream context is generic, supporting or short-lived and the upstream model is adequate; then [Conformist](catalog/10-context-mapping.md#conformist) is the right, cheap choice.

### Aspirational context map
- **Smell:** The map shows the target state with clean arrows, while the system still shares a database and exports CSVs nobody drew.
- **Why it hurts:** Plans rest on coupling that does not exist and ignore coupling that does; political realities stay hidden.
- **Diagnosis:** Diff the map against tracing graphs, DB grants and schema-registry consumers; ask teams how long upstream requests wait.
- **Remedy:** Map as-is first, then to-be; the difference is the roadmap. See [Context Mapping as a Discovery Tool](catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool).
- **Not a smell when:** The to-be map is labeled as such and kept beside a dated as-is map.

### Common library as shared kernel
- **Smell:** A `domain-model` or `common` library with `Customer`, `Order` and `Product` entities used by many services.
- **Why it hurts:** A distributed monolith: every release is coupled; behavior changed for one team breaks others; nobody governs it.
- **Diagnosis:** Count dependents; check for behavior-bearing entities; check whether a joint test suite and joint approval exist.
- **Remedy:** Shrink to identity types, money and event envelopes in an explicit [Shared Kernel](catalog/10-context-mapping.md#shared-kernel) between two close teams; for wider sharing, a versioned [Published Language](catalog/10-context-mapping.md#published-language).
- **Not a smell when:** Two sibling teams share a tiny, data-only kernel with CODEOWNERS from both and a shared test suite.

### Modeling inside the mud
- **Smell:** Months spent on an elegant model inside a legacy monolith, or a big-bang rewrite of it; new features keep landing in the mud.
- **Why it hurts:** The surrounding chaos erodes the model; rewrites miss decades of undocumented behavior.
- **Diagnosis:** Can anyone answer "what does this field mean?" Are there characterization tests? Do new clean contexts touch its tables directly?
- **Remedy:** Draw a [Big Ball of Mud](catalog/10-context-mapping.md#big-ball-of-mud) boundary, integrate only through an [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer), and strangle capabilities out incrementally (the Strangler Application pattern in the `microservices-patterns` skill).
- **Not a smell when:** The legacy system has a coherent model; it then deserves a proper relationship (Open Host Service, Customer-Supplier).

## Model and language

### Anemic domain model
- **Smell:** Entities are getters and setters; `OrderService`, `CargoService` hold all the rules; aggregates are mutated with `setStatus(2)` sequences.
- **Why it hurts:** It is a transaction script with extra steps: rules duplicate across services, invariants have no guard, the code stops speaking the domain.
- **Diagnosis:** Pick a business rule and find its home. If it lives in a service that only sets fields on one object, the model is anemic. Check for public setters and Lombok `@Data` in domain packages.
- **Remedy:** Move behavior into [Entities](catalog/03-entities-and-value-objects.md#entities) and [Value Objects](catalog/03-entities-and-value-objects.md#value-objects) using [Intention-Revealing Interfaces](catalog/08-supple-design.md#intention-revealing-interfaces); use [Where Does This Logic Belong?](catalog/04-services-and-modules.md#where-does-this-logic-belong) top-down. Root cause: [Model-Driven Design](catalog/01-knowledge-and-language.md#model-driven-design) was never practiced.
- **Not a smell when:** The context is genuinely CRUD or reporting; data classes plus a thin service is the honest design there. Functional-style models with immutable data plus pure functions in the same module are not anemic.

### Language only in documents
- **Smell:** A polished glossary in a wiki while the code says `DataProcessor`, `CargoRecord` and `isSpecial`; people translate "booking, which in the code is the CargoRecord".
- **Why it hurts:** Translation is lossy; the glossary drifts and becomes worse than none; experts cannot review behavior.
- **Diagnosis:** Grep glossary terms in the code; read test names aloud to an expert; listen for translation in meetings.
- **Remedy:** Put the [Ubiquitous Language](catalog/01-knowledge-and-language.md#ubiquitous-language) in class, method, event and test names; keep it alive with [Continuous Integration](catalog/09-bounded-contexts-and-subdomains.md#continuous-integration); rename aggressively.
- **Not a smell when:** A short glossary mirrors the code (some of it generated) for onboarding.

### Manager, Helper and Util services
- **Smell:** `AccountManager`, `RouteHelper`, `OrderUtils.process()` in the domain; a mini-layer of services wrapping every operation.
- **Why it hurts:** No domain concept was found; behavior leaks out of objects; the names are vocabulary nobody in the business uses.
- **Diagnosis:** Ask an expert what the operation is called. If the method only touches one object, it belongs on that object.
- **Remedy:** Name the concept; move single-object logic onto the object; keep true cross-object operations as stateless [Domain Services](catalog/04-services-and-modules.md#domain-services); see [Making Implicit Concepts Explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit).
- **Not a smell when:** The code is infrastructure, outside the domain package.

### Hidden business rules
- **Smell:** `* 1.1`, `> 30 days`, comments like `// legal requires a 14-day cooling-off`, long `if/else` chains on business types.
- **Why it hurts:** The rule cannot be found, changed or discussed; the next code path forgets it.
- **Diagnosis:** Ask "what is this rule called, and who owns it?" A named answer is a missing concept.
- **Remedy:** Promote it to a named policy, [Specification](catalog/08-supple-design.md#specification) or [Domain Service](catalog/04-services-and-modules.md#domain-services); configure only the parameter. See [Making Implicit Concepts Explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit).
- **Not a smell when:** Experts would shrug at the name; a private named method is enough.

### Primitive obsession
- **Smell:** `BigDecimal amount` and `String currency` as separate fields; `String productId`; money as `double`; email validation copied into twelve places.
- **Why it hurts:** Mixed currencies, swapped IDs, rounding drift and duplicated validation.
- **Diagnosis:** Grep for money and ID fields typed as primitives in the domain.
- **Remedy:** Self-validating, immutable [Value Objects](catalog/03-entities-and-value-objects.md#value-objects) (`Money`, `ProductId`, `EmailAddress`) with closed operations.
- **Not a smell when:** The wrapped string has no invariant or meaning (`Comment(text)` with no rules is noise).

### Mutable value objects
- **Smell:** An `Address` with setters shared by two customers; a value whose parts are edited in place.
- **Why it hurts:** Aliasing bugs: one customer moves and both move; values cannot be cached or shared safely.
- **Diagnosis:** Look for setters or non-frozen dataclasses on value types; check for shared instances.
- **Remedy:** Make values immutable and replaceable; return new instances ([Value Objects](catalog/03-entities-and-value-objects.md#value-objects), [Side-Effect-Free Functions](catalog/08-supple-design.md#side-effect-free-functions)).
- **Not a smell when:** Evans's narrow performance exception applies and the value is never shared; document it.

### Late identity
- **Smell:** Domain identity comes from a database sequence on insert; creation events carry `id = null`; two new entities collide in a set.
- **Why it hurts:** Equality is undefined before save; events and idempotent retries cannot reference the entity.
- **Diagnosis:** Grep for `@GeneratedValue` or auto-increment columns used as the domain ID.
- **Remedy:** Early, application-generated identity (UUIDv7, ULID) via `nextIdentity()` on the repository; keep any surrogate key hidden. See [Identity Generation](catalog/03-entities-and-value-objects.md#identity-generation).
- **Not a smell when:** Legal gapless numbering (invoice numbers) needs a sequence; carry an application-generated internal ID as well.

## Aggregates and transactions

### Giant aggregate
- **Smell:** A root holding every collection that "belongs" to it (`Product` with all backlog items, releases and sprints); routine optimistic-lock failures; huge loads for small changes.
- **Why it hurts:** Unrelated users collide on one version; memory and I/O on every load; lazy loading hides the cost until production.
- **Diagnosis:** List the true invariants; check whether each member takes part in one. Estimate the upper bound of each collection and concurrent writers per instance. Measure version-conflict rates.
- **Remedy:** [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates): root plus values by default; split by invariant and contention; let the old root become a factory (`product.planBacklogItem(...)`). Follow [aggregate-design-guide.md](aggregate-design-guide.md).
- **Not a smell when:** Every member participates in a true invariant and collections are bounded and low-contention (Vernon's `BacklogItem` with its `Task`s).

### Object references across aggregates
- **Smell:** `BacklogItem.product: Product`, `@ManyToOne` from one root to another, `item.product().rename(...)` compiles.
- **Why it hurts:** Boundaries blur; a second aggregate gets modified in the same transaction by accident; proxies and eager loads; distribution becomes impossible.
- **Diagnosis:** Grep domain fields and ORM associations whose type is another aggregate root.
- **Remedy:** [Reference Other Aggregates by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity) with typed IDs; resolve needed aggregates in the application service and pass them in; copy values that must not change (price at order time).
- **Not a smell when:** A read-only SQL join in a query service or read model; or a documented query-performance exception (one of Vernon's four reasons).

### Multi-aggregate transaction
- **Smell:** One use case saves two or more existing aggregates in one transaction (`order.save(); account.save();`), or a local event handler updates a second aggregate inside the publishing transaction.
- **Why it hurts:** Contention, longer locks, coupled storage, and failure the moment the aggregates live in different stores or services. Often it hides an invariant in the wrong place.
- **Diagnosis:** Ask "does this rule have to be true at commit, or can it lag a few seconds?" and "whose job is it to make it consistent?"
- **Remedy:** If it must hold at commit, move the rule inside one aggregate ([Model True Invariants in Consistency Boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries)). Otherwise publish a [Domain Event](catalog/07-domain-events.md#domain-events) and update the other aggregate in its own transaction ([Use Eventual Consistency Outside the Boundary](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary)).
- **Not a smell when:** Creating a batch of new aggregates with no invariant between them, or another of Vernon's four documented reasons (no messaging infrastructure, mandated global transactions, query performance).

### Splitting below the invariant
- **Smell:** Aggregates made tiny by rule, so a real invariant (item is done when all tasks are zero) now needs two aggregates in one transaction.
- **Why it hurts:** It reintroduces the multi-aggregate transaction it was meant to avoid.
- **Diagnosis:** For each split, check whether any rule spans the two pieces and must hold at commit.
- **Remedy:** Small means as small as the invariants allow: [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates).
- **Not a smell when:** The domain expert confirms the rule tolerates delay.

### Set-wide rule inside an aggregate
- **Smell:** A `Tenant` aggregate holding every product name to enforce uniqueness; an aggregate grown to cover a global count.
- **Why it hurts:** No single instance can see a whole set without becoming the whole set; contention explodes.
- **Diagnosis:** Is the rule about one instance or about all instances of a type?
- **Remedy:** A unique constraint, a dedicated reservation aggregate that owns the namespace, or check-and-compensate. See [Model True Invariants in Consistency Boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries) and the write-skew discussion in the `designing-data-intensive-applications` skill.
- **Not a smell when:** The set is naturally scoped and bounded (seats on one flight).

## Persistence and repositories

### Generic repository
- **Smell:** `Repository<T, ID>` with `findAll`, `update`, `findBy(criteria)` exposed to the domain; Spring Data or `DbSet` used directly in domain code.
- **Why it hurts:** Every entity becomes a root; table access replaces aggregate access; rules about what can be loaded and saved disappear.
- **Diagnosis:** Can code load an internal entity or arbitrary query results through it? Does the domain import framework repository types?
- **Remedy:** One domain-specific interface per aggregate with intention-revealing finders ([Repositories](catalog/06-factories-and-repositories.md#repositories)); keep framework repositories as package-private implementation details; move screen queries to [CQRS](catalog/02-architecture.md#cqrs) read models.
- **Not a smell when:** A generic base is used only inside infrastructure behind domain interfaces, or the context is CRUD with no aggregates.

### Repository for an internal entity
- **Smell:** `TaskRepository`, `LineItemRepository` beside `BacklogItem` and `PurchaseOrder`.
- **Why it hurts:** Code modifies internals without the root, bypassing its invariants.
- **Diagnosis:** List repositories and check each type against the aggregate design.
- **Remedy:** Reach internals only through the root ([Aggregates](catalog/05-aggregates.md#aggregates)); if the type needs independent access, it is probably its own aggregate.
- **Not a smell when:** The "internal" type really is a separate aggregate referenced by ID.

### Repository injected into an aggregate
- **Smell:** Entities with `@Autowired`/`@Inject` repositories, service locators or a static registry to resolve their own references.
- **Why it hurts:** Hidden I/O and N+1 loads inside domain methods; hard to construct and reconstitute; invites modifying the looked-up aggregate.
- **Diagnosis:** Grep entity classes for injection annotations and static lookups.
- **Remedy:** Resolve in the application service and pass values or aggregates in; pass a narrow domain service as a method argument when needed ([Reference Other Aggregates by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity)).
- **Not a smell when:** Never in the domain model; acceptable in application services.

### Unversioned child change
- **Smell:** The root has a `@Version`, but editing an internal entity's row does not bump it; two users edit different tasks of one backlog item and both commit. Also: transaction control inside repositories.
- **Why it hurts:** Aggregate invariants break under concurrency with every test green.
- **Diagnosis:** Concurrency test: load the aggregate twice, change different children, save both; the second save must fail.
- **Remedy:** `OPTIMISTIC_FORCE_INCREMENT` or touch a root field on every command; keep transactions in the application layer ([Aggregates](catalog/05-aggregates.md#aggregates), [Repositories](catalog/06-factories-and-repositories.md#repositories)).
- **Not a smell when:** The store writes the aggregate as one document or stream with a single version.

## Events and integration

### CRUD events
- **Smell:** Only `ProductCreated`, `ProductUpdated`, `ProductDeleted` with field diffs.
- **Why it hurts:** Subscribers must reverse-engineer intent; it is database replication, not domain events; usually signals an anemic model.
- **Diagnosis:** Can an expert say what business fact `ProductUpdated` records?
- **Remedy:** Name past-tense business facts (`CargoRerouted`, `BacklogItemCommitted`) per [Domain Events](catalog/07-domain-events.md#domain-events).
- **Not a smell when:** A CRUD or reference-data context publishes change notifications that consumers genuinely use as replication; label it as such.

### Commands disguised as events
- **Smell:** `SendWelcomeEmailEvent`, `CreateModeratorEvent` published for one known consumer.
- **Why it hurts:** The publisher is coupled to the consumer while pretending to be decoupled.
- **Diagnosis:** Is the name imperative? Is there exactly one intended handler?
- **Remedy:** Publish the fact (`UserRegistered`) and let consumers decide, or send an explicit command ([Event-Driven Architecture](catalog/02-architecture.md#event-driven-architecture)).
- **Not a smell when:** It is an explicit command message on a command channel, named as one.

### Dual write
- **Smell:** Save to the database, then send to the broker (or send inside the transaction) with no outbox or event store.
- **Why it hurts:** A crash or broker outage loses events, or consumers act on changes that rolled back; contexts drift silently.
- **Diagnosis:** Find broker sends in transactional methods; kill the process between commit and send in a test.
- **Remedy:** Store events with the change in one local transaction and forward them with a relay that marks rows sent only after the broker confirms ([Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing), [Event Store](catalog/07-domain-events.md#event-store)); the Transactional Outbox in the `microservices-patterns` skill. The relay delivers at least once, so every consumer must be idempotent. Then operate it (see [Unoperated event pipeline](#unoperated-event-pipeline)) and reconcile any work the dual write already stranded. Do not reach for XA/2PC across the database and broker: most modern brokers do not take part in it, it ties the write path's availability to both systems, and it still cannot cover side effects such as email.
- **Not a smell when:** The broker and the model share one datastore and one local transaction.

### Non-idempotent consumer
- **Smell:** Handlers increment counters, charge cards or send emails on every delivery; no processed-ID check.
- **Why it hurts:** At-least-once delivery doubles effects; projections drift.
- **Diagnosis:** Deliver the same event twice and out of order in a test.
- **Remedy:** Naturally idempotent operations, a processed-ID table written in the same transaction, and stale-update checks by occurrence time or version ([Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing)).
- **Not a smell when:** The operation is idempotent by nature ("set status to committed").

### Unoperated event pipeline
- **Smell:** An outbox or event store exists, but nobody watches it. No alert on relay lag; a malformed or unprocessable (poison) message is retried forever and blocks the queue, or is logged and dropped; no dead-letter queue, or one that nobody is alerted about; no way to find or replay work stranded by an outage.
- **Why it hurts:** Eventual consistency without monitoring becomes permanent inconsistency. Losses surface days later through customers, not alerts.
- **Diagnosis:** Ask how long an event can sit unsent before someone is paged, where a message goes after its last retry, and how the team would list orders that never reached the downstream context.
- **Remedy:** Alert on the age of the oldest unsent outbox row and on consumer lag. After bounded retries, move poison messages to a dead-letter queue or parking lot, alert on it, and give operators a replay path once the cause is fixed (replay is safe only because consumers are idempotent). Run a reconciliation check that compares source and downstream state (for example paid orders with no pick list) and republishes what is missing ([Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing)); dead-letter channels and retry policies are covered in depth by the `enterprise-integration-patterns` skill.
- **Not a smell when:** The flow is in-process, inside one transaction, with no broker or relay in between.

### Leaky anticorruption layer
- **Smell:** Translators return upstream DTOs "for now"; domain code catches upstream exceptions or checks `legacyStatus == "07"`; business rules live in the translator; the domain imports generated client types.
- **Why it hurts:** The foreign model corrupts the core anyway, now with an extra layer of cost.
- **Diagnosis:** Grep the domain package for upstream types, status codes and SDK imports; check whether the domain-layer port is expressed purely in local terms.
- **Remedy:** Domain-owned port in its own language, Facade plus Adapter plus Translator in the adapter layer, translation only ([Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer)); generated DTOs confined to the ACL module; add timeouts or local projections for synchronous fragility.
- **Not a smell when:** The context deliberately conforms ([Conformist](catalog/10-context-mapping.md#conformist)) and says so.

### Aggregate as public contract
- **Smell:** JPA entities serialized as REST responses; internal domain or event-sourcing events published unchanged to other teams.
- **Why it hurts:** Every internal refactoring is a breaking change for consumers; the model freezes.
- **Diagnosis:** Compare API schemas and topic schemas with internal class shapes.
- **Remedy:** Dedicated representations and versioned integration events in an [Open Host Service](catalog/10-context-mapping.md#open-host-service) with a [Published Language](catalog/10-context-mapping.md#published-language).
- **Not a smell when:** Within one context, a projection consumes its own internal events.

### Choreography spaghetti and god orchestrators
- **Smell:** Event A triggers B triggers C across contexts and nobody can say whether the flow finished; or the opposite, one orchestrator holding every participant's rules.
- **Why it hurts:** Stuck processes, ad hoc retries, missing compensations; or a central component that knows everyone's model.
- **Diagnosis:** Ask "where is this request now?" and "what happens if step 3 never answers?"
- **Remedy:** An explicit [Long-Running Process](catalog/02-architecture.md#long-running-processes) with tracker state, correlation, timeouts and a failure outcome; keep rules in aggregates and only sequencing in the process.
- **Not a smell when:** Simple fan-out where nobody needs to know completion; choreography is simpler there.

## Architecture and process

### Tactical patterns on CRUD
- **Smell:** Aggregates, factories, domain events, repositories, ports and CQRS around a settings screen or reference-data editor with no rules.
- **Why it hurts:** Ceremony with no invariants to protect; slower delivery; teaches the team that DDD is boilerplate.
- **Diagnosis:** Name one invariant or one language conflict. If you cannot, it is CRUD.
- **Remedy:** [Smart UI](catalog/02-architecture.md#smart-ui), a framework scaffold or a transaction script for that context, chosen deliberately for the whole context; save modeling effort for the [Core Domain](catalog/11-distillation.md#core-domain).
- **Not a smell when:** The context has real rules that are growing, or is core; then the patterns earn their cost.

### Fat application service
- **Smell:** 300-line application service methods with `if` cascades on business state; application services calling other application services.
- **Why it hurts:** It is an anemic model in disguise; rules duplicate across adapters; nested transactions.
- **Diagnosis:** Look for domain decisions (`if (sprint.isClosed())`) in the application layer.
- **Remedy:** Load, delegate, save; push decisions into the model ([Application Services](catalog/04-services-and-modules.md#application-services), [Where Does This Logic Belong?](catalog/04-services-and-modules.md#where-does-this-logic-belong)).
- **Not a smell when:** Authorization, transaction, mapping and orchestration code; that is its job.

### Event sourcing or CQRS everywhere
- **Smell:** Every context, including settings and catalogs, is event-sourced with projections; CQRS adopted as "the DDD architecture".
- **Why it hurts:** Upcasters, projections, snapshots and eventual-consistency UX costs with no business value from history.
- **Diagnosis:** Does the business ask temporal questions or need audit here? Do reads really diverge from writes?
- **Remedy:** Apply [Event Sourcing](catalog/07-domain-events.md#event-sourcing) and [CQRS](catalog/02-architecture.md#cqrs) per context or per view; see [Choosing an Architecture for a Bounded Context](catalog/02-architecture.md#choosing-an-architecture-for-a-bounded-context) and [tradeoffs.md](tradeoffs.md).
- **Not a smell when:** Ledgers, cargo tracking, regulated domains or collaborative contexts where history is the requirement.

### Smart UI mixed with a domain model
- **Smell:** Half the screens of one context use a domain model; the other half embed rules in the UI or SQL.
- **Why it hurts:** The costs of both and the benefits of neither; rules duplicate and diverge.
- **Diagnosis:** Find the same rule in a screen and in an entity.
- **Remedy:** Choose per context: [Smart UI](catalog/02-architecture.md#smart-ui) for the whole context, or a [Layered Architecture](catalog/02-architecture.md#layered-architecture) or hexagonal model for the whole context. Smart UI has no gradual migration path, so rewrite rather than refactor when complexity grows.
- **Not a smell when:** Different contexts use different styles.

### Premature large-scale structure
- **Smell:** A mandated layering, universal framework, plug-in architecture or rules engine designed before the domain is understood; teams routinely work around it.
- **Why it hurts:** It fixes early misunderstandings into structure everyone must follow; the official picture lies about the code.
- **Diagnosis:** How many real implementations existed before the framework? How often is it bypassed?
- **Remedy:** [Evolving Order](catalog/12-large-scale-structure.md#evolving-order): start with a [Context Map](catalog/10-context-mapping.md#context-map) and a Core Domain, extract structure from what already works, and build a [Pluggable Component Framework](catalog/12-large-scale-structure.md#pluggable-component-framework) or [Knowledge Level](catalog/12-large-scale-structure.md#knowledge-level) only after real variation exists.
- **Not a smell when:** The structure was extracted from several successful implementations and is enforced lightly with tests.
