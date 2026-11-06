# Architecture for DDD

A domain model can only stay expressive if something protects it from UI code, persistence plumbing and messaging frameworks. Architecture is that protection. Evans's contribution was narrow and decisive: isolate the domain in its own layer, and recognize that the alternative, the [Smart UI](#smart-ui), is a legitimate but separate path. Vernon's ch. 4 takes a much wider tour, showing that DDD does not require any one architecture and fits [Layered Architecture](#layered-architecture), [Hexagonal Architecture](#hexagonal-architecture), SOA, REST, [CQRS](#cqrs), [Event-Driven Architecture](#event-driven-architecture) with [Long-Running Processes](#long-running-processes), event sourcing, and data-fabric (grid) designs. These styles are not mutually exclusive. A typical modern Bounded Context is hexagonal at its core, applies CQRS where reads and writes diverge, and talks to other contexts through events. The architecture is chosen per Bounded Context, not per enterprise.

**Patterns in this file:**

- [Layered Architecture](#layered-architecture)
- [Smart UI](#smart-ui)
- [Hexagonal Architecture](#hexagonal-architecture)
- [CQRS](#cqrs)
- [Event-Driven Architecture](#event-driven-architecture)
- [Long-Running Processes](#long-running-processes)

The file closes with [Choosing an Architecture for a Bounded Context](#choosing-an-architecture-for-a-bounded-context), which has a decision table and shows how the styles combine.

---

## Layered Architecture

> **Intent:** Partition a program into layers with downward-only dependencies, and concentrate all domain logic in one layer isolated from UI, application and infrastructure concerns.
>
> **Sources:** Evans ch. 4; Vernon ch. 4; DDD Reference

### Problem

In a system without deliberate structure, domain logic spreads everywhere. A booking rule lives partly in a form validator, partly in a stored procedure and partly in a REST controller. Symptoms:

- The same rule is implemented three times, slightly differently.
- You cannot unit-test business behavior without starting a web server or a database.
- Changing the UI framework or the ORM means rewriting business logic.
- No class reads like the domain, because every class is half plumbing.

Evans's diagnosis is that domain code mixed with other concerns becomes too hard to see and reason about, so model-driven design becomes impossible.

### Forces

- The domain model must be expressive and testable in isolation.
- Real applications still need UI, persistence, messaging and security, and those concerns are large.
- Layering adds indirection and some boilerplate.
- Lower layers sometimes need to notify upper layers (for example, a domain change must refresh a screen).

### Solution

Evans proposes four layers:

| Layer | Responsibility |
|---|---|
| **User Interface (Presentation)** | Show information to the user and interpret their commands. The "user" may be another system. |
| **Application** | Define the jobs the software does and coordinate domain objects to do them. Thin, with no business rules. It may track the progress of a task but holds no business state. |
| **Domain (Model)** | Represent business concepts, state and rules. The heart of the software. |
| **Infrastructure** | Provide technical capabilities: persistence, messaging, rendering widgets, sending email. |

Each layer depends only on layers below it. When a lower layer needs to talk upward, it uses callbacks, observers or events rather than direct references. Evans allows a *relaxed* form, where a layer may skip layers below it, as well as a strict form.

Vernon keeps the layers but applies the **Dependency Inversion Principle**: high-level modules should not depend on low-level ones; both should depend on abstractions. The domain (or application) layer defines interfaces such as `ProductRepository`, and infrastructure implements them. Infrastructure therefore depends on the domain, not the other way round, and in Vernon's diagrams it moves conceptually to the *top*, alongside the UI:

```mermaid
flowchart TB
  UI[User Interface] --> App[Application Layer]
  Infra[Infrastructure] --> App
  App --> Domain[Domain Layer]
  Infra -. implements .-> Domain
```

```kotlin
// domain layer: owns the abstraction
interface ProductRepository {
    fun productOfId(tenantId: TenantId, productId: ProductId): Product?
    fun save(product: Product)
}

// application layer: coordinates, no business rules
class ProductApplicationService(
    private val products: ProductRepository,
    private val releases: ReleaseRepository,
) {
    @Transactional
    fun planProductRelease(cmd: PlanReleaseCommand) {
        val product = products.productOfId(TenantId(cmd.tenantId), ProductId(cmd.productId))
            ?: throw IllegalArgumentException("Unknown product")
        val release = product.scheduleRelease(cmd.name, cmd.description, cmd.begins, cmd.ends)
        releases.save(release)
    }
}

// infrastructure layer: depends inward
class JpaProductRepository(private val em: EntityManager) : ProductRepository { /* ... */ }
```

Once you have done this, the layers are close to a hexagon. Vernon says as much, and moves on to [Hexagonal Architecture](#hexagonal-architecture) as his preference.

### Evans vs. Vernon

Evans presents Layered Architecture as *the* way to isolate the domain, with the classic top-to-bottom dependency direction, and treats infrastructure as the bottom layer. Vernon accepts the layers but considers the traditional dependency direction a problem: a domain that depends on infrastructure is not isolated. DIP fixes that, and Vernon treats the result as a stepping stone to hexagonal. Modern practice mostly agrees with Vernon: "layered" today usually means layers with inverted infrastructure dependencies, and pure top-down layering survives mainly in older enterprise stacks.

### Proper Use Cases

- **A typical server-rendered or REST business application** with one UI, one database and a moderate domain, where four layers are easy for any team to understand.
- **Teams new to DDD** who need a familiar structure to put the domain model somewhere clean.
- **Modernizing a legacy monolith** one module at a time: pull business rules out of controllers into a domain layer first.
- **Regulated systems** where auditors want a clear statement of where business rules live.

### When Not to Use / Pitfalls

- **Anemic domain layer.** The application layer accumulates all the logic and the domain layer holds data classes. That is a transaction script with extra steps.
- **Fat application services.** If application services contain `if` statements about business conditions, the rules belong in the domain.
- **Layer bypassing.** The UI calling repositories directly "just for this screen" erodes the boundary quickly.
- **Layers as packages only.** Package names do not enforce anything; without checks, dependencies leak in both directions.
- **CRUD apps.** For forms over data, four layers is overhead.

### Implementation Notes

- Enforce dependencies with ArchUnit's `layeredArchitecture()` (Java/Kotlin), NetArchTest (.NET) or dependency-cruiser (TypeScript), or physically with separate Gradle/Maven modules or .NET projects.
- Put transaction boundaries in the application layer (`@Transactional` on application service methods), never in the domain.
- Keep JPA or EF Core mappings in infrastructure where you can (XML or fluent mappings), or accept annotations on domain classes as a deliberate trade-off.
- Test the domain layer with plain unit tests and the application layer with in-memory repository fakes.

### Related Patterns

- [Hexagonal Architecture](#hexagonal-architecture): what layered becomes once dependencies are inverted.
- [Smart UI](#smart-ui): the explicit alternative Evans contrasts with layering.
- [Application Services](04-services-and-modules.md#application-services): the occupants of the application layer.
- [Repositories](06-factories-and-repositories.md#repositories): the canonical example of a domain-defined interface implemented in infrastructure.
- [Model-Driven Design](01-knowledge-and-language.md#model-driven-design): the reason the domain must be isolated.

---

## Smart UI

> **Intent:** Put business logic directly in the user interface, splitting the application into small functions each with its own screen and shared database, when the domain is simple and speed matters more than a model.
>
> **Sources:** Evans ch. 4

### Problem

Evans calls this an "anti-pattern" in quotation marks, because in the wrong place it is destructive and in the right place it is the sensible choice. The problem it solves is real: many applications are simple, the team is small or inexperienced in modeling, and the business needs something working quickly. Forcing a layered domain model onto a data-entry app wastes effort. The problem it *creates* is equally real: once logic lives in screens, there is no model to grow, and the application cannot become sophisticated without being rewritten.

### Forces

- Simple applications should be cheap and fast to build.
- Rapid UI tools and frameworks make screen-centric development very productive.
- Not every team has the skills to sustain model-driven design.
- Business logic in the UI cannot be reused, abstracted or integrated except through the database.
- Requirements that start simple often become complex.

### Solution

Evans describes Smart UI as: put all business logic in the UI; split the application into small functions, each a separate screen with its logic embedded; use a relational database as the shared store; and use the most automated UI-building tools available.

Its advantages, as Evans lists them in substance: productivity is high and immediate for simple applications; less experienced developers can be effective; poor requirements analysis can be compensated by prototyping and quick changes; screens are decoupled, so small changes are cheap; relational databases and 4GL-style tools fit well.

Its disadvantages: integration is hard except through the database; there is no reuse and no abstraction, so rules are duplicated; the approach quickly hits a ceiling on complexity; and there is **no graceful migration path** to a model-driven design except by replacing the application.

The key point is that Smart UI and Model-Driven Design are **mutually exclusive**. You cannot start with Smart UI and gradually introduce a domain model screen by screen; the structure is wrong. So the choice should be made deliberately and early, with the team's skill level and the expected complexity in mind. Evans also warns against the half-way house: a team that cannot sustain a model should not adopt a "sophisticated" architecture it will then fill with Smart UI code anyway.

```
  Smart UI                               Model-Driven
  +-----------+ +-----------+            +-------------------+
  | Book      | | Track     |            | UI  (thin)        |
  | Cargo     | | Cargo     |            +-------------------+
  | screen +  | | screen +  |            | Application       |
  | rules     | | rules     |            +-------------------+
  +-----+-----+ +-----+-----+            | Domain model      |
        |             |                  +-------------------+
        +------+------+                  | Infrastructure    |
               v                         +-------------------+
        [ shared database ]
```

### Evans vs. Vernon

Evans defines it and defends it as a legitimate choice for the right project. Vernon does not treat Smart UI as a named pattern. His equivalent guidance comes in ch. 1, where a "DDD scorecard" helps a team decide whether the domain is complex enough to justify DDD at all; a low score points to simpler approaches. Modern practice has many Smart UI descendants: low-code and internal-tool builders (Retool, Appsmith, Power Apps), Airtable-style databases with forms, Rails and Django admin scaffolds, and server components that query the database straight from the view. Evans's warning about the missing migration path applies to all of them.

### Proper Use Cases

- **Internal admin tools** for maintaining reference data (port codes, currency tables, voyage schedules entered by hand).
- **Short-lived applications:** a campaign microsite, a one-season registration form, a migration-tracking dashboard.
- **Prototypes** used to learn requirements and then thrown away, with the explicit decision recorded.
- **Generic or supporting subdomains** with trivial rules, such as a document upload portal next to a rich core domain.
- **Teams without modeling experience** delivering simple, stable functionality where a botched domain model would be worse than none.

### When Not to Use / Pitfalls

- **Core domains.** Never put competitive-advantage logic (cargo routing, pricing, risk) in screens.
- **"Temporary" Smart UIs** that become permanent; set an explicit lifetime or a complexity trigger for a rewrite.
- **Integration needs.** If other systems need the logic, Smart UI forces them into the database, leading to a shared-database tangle.
- **Mixing styles inside one context.** Half the screens with a domain model and half with embedded logic gives the costs of both and the benefits of neither.

### Implementation Notes

- If you choose it, choose it for a whole Bounded Context, and use a [Separate Ways](10-context-mapping.md#separate-ways) or database-level integration with other contexts.
- Keep the database schema clean and documented, since it is the only shared contract.
- Use end-to-end UI tests (Playwright, Cypress) as the main safety net; there is no domain layer to unit-test.
- For the server-side equivalent, see Transaction Script (see the `microservices-patterns` skill).

### Related Patterns

- [Layered Architecture](#layered-architecture): the model-driven alternative.
- [Generic Subdomains](11-distillation.md#generic-subdomains): where Smart UI is often acceptable.
- [Model-Driven Design](01-knowledge-and-language.md#model-driven-design): the approach Smart UI excludes.
- Transaction Script (see the `microservices-patterns` skill): Smart UI's server-side cousin.

---

## Hexagonal Architecture

> **Intent:** Put the application and domain model at the center, and connect every external actor (UIs, tests, databases, message brokers, other systems) through ports defined by the application and adapters that implement them.
>
> **Sources:** Vernon ch. 4; Alistair Cockburn, "Hexagonal Architecture" (2005)

### Problem

Even with layers, many systems treat the UI as "the top" and the database as "the bottom", as if those were special. In reality a modern context has many clients (web UI, mobile API, message consumers, batch jobs, tests) and many outputs (databases, brokers, external APIs). Symptoms of not acknowledging this:

- Business logic duplicated between the REST controller and the message listener.
- Integration tests are the only way to test a use case, because use cases can only be triggered over HTTP.
- Swapping a database or a broker means touching domain code.

### Forces

- The domain and its use cases should not know how they are invoked or where data is stored.
- Every new channel (gRPC, GraphQL, Kafka, CLI) should be an addition, not a modification.
- Tests should drive use cases directly.
- Each port adds an interface and mapping code.

### Solution

Cockburn's idea: the application has an inside and an outside. The inside contains the application services and the domain model. The outside contains everything else. Interaction happens through **ports**, interfaces defined from the application's point of view, and **adapters**, which translate between a specific technology and a port.

- **Driving (primary, inbound) side:** REST resources, message listeners, GraphQL resolvers and test harnesses call the application's input ports, usually application services.
- **Driven (secondary, outbound) side:** the application calls output ports (repositories, event publishers, gateways to other contexts), and adapters implement them with JPA, Kafka, HTTP clients and so on.

The hexagon shape just signals that there are many sides, with no top or bottom.

```mermaid
flowchart LR
  subgraph driving [Driving adapters]
    REST[REST resource]
    MQ[Message listener]
    T[Test]
  end
  subgraph hex [Hexagon]
    AS[Application services]
    DM[Domain model]
    AS --> DM
  end
  subgraph driven [Driven adapters]
    DB[(JPA / Postgres)]
    PUB[Event publisher -> Kafka]
    ACL[Identity & Access client]
  end
  REST --> AS
  MQ --> AS
  T --> AS
  AS -->|ProductRepository port| DB
  AS -->|EventPublisher port| PUB
  AS -->|CollaboratorService port| ACL
```

A SaaSOvation example in TypeScript: the Collaboration context needs to know whether a user may moderate a forum, and that information belongs to Identity and Access.

```typescript
// Output port, defined inside the hexagon in Collaboration's own language
export interface CollaboratorService {
  moderatorFrom(tenantId: TenantId, identity: string): Promise<Moderator>;
}

// Driven adapter: calls Identity & Access over REST and translates
export class HttpCollaboratorService implements CollaboratorService {
  constructor(private readonly http: HttpClient) {}
  async moderatorFrom(tenantId: TenantId, identity: string): Promise<Moderator> {
    const rep = await this.http.get(`/tenants/${tenantId.id}/users/${identity}/inRole/Moderator`);
    if (rep.status === 204) throw new NotAModerator(identity);
    const user = await rep.json();
    return new Moderator(identity, `${user.firstName} ${user.lastName}`, user.emailAddress);
  }
}

// Driving adapter: thin, no business rules
router.post('/tenants/:t/forums/:f/moderator', async (req, res) => {
  await forumApplicationService.assignModeratorToForum(req.params.t, req.params.f, req.body.moderatorId);
  res.sendStatus(204);
});
```

The adapter to Identity and Access is also an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): it turns "a User in the role Moderator" into Collaboration's own `Moderator` value.

**SOA and REST in the hexagon.** Vernon places both styles at the edge. A service in the SOA sense is a hexagon's inbound ports exposed over the network, and the set of services a Bounded Context offers forms an [Open Host Service](10-context-mapping.md#open-host-service). REST resources are driving adapters. Vernon's advice is not to expose aggregates directly as resources: design resources for clients, often via a separate representation or a [Published Language](10-context-mapping.md#published-language) media type, so the domain model can change without breaking clients. **Data fabrics and grids** (GemFire, Coherence and similar) also fit as driven adapters: the grid becomes the repository implementation, and some grids add continuous queries that can drive event notifications.

**Relatives.** Jeffrey Palermo's **Onion Architecture** (2008) and Robert C. Martin's **Clean Architecture** (2012) are the same idea drawn as concentric rings: domain at the center, use cases around it, adapters and frameworks outside, dependencies pointing inward. The differences are mostly in naming and in how many rings they draw. If your team says "clean architecture", it is doing hexagonal.

### Evans vs. Vernon

Evans predates the popularity of hexagonal architecture and does not discuss it; his isolation mechanism is layering. Vernon explicitly calls Hexagonal his preferred architecture and argues that it is the natural foundation for the other styles in his chapter (SOA, REST, CQRS, event-driven). Since then, ports and adapters has become the default reference structure for DDD services, and microservice templates in most ecosystems follow it.

### Proper Use Cases

- **A context with multiple channels:** a cargo-booking service exposed through a customer portal, an EDI gateway and a Kafka consumer, all driving the same `BookingApplicationService`.
- **Contexts that integrate with other contexts:** each foreign context gets an output port in your language and an adapter that acts as an anticorruption layer.
- **Testing use cases without infrastructure:** drive application services directly with in-memory adapters.
- **Technology migration:** replacing a relational database with EventStoreDB, or REST with gRPC, by writing new adapters.
- **Long-lived core domains** that will outlive several generations of frameworks.

### When Not to Use / Pitfalls

- **Port explosion.** An interface per query and per method, all with a single implementation forever, is ceremony. Use ports where there is real variation or a real boundary.
- **Leaky adapters.** JPA entities or HTTP DTOs passing into the domain defeat the purpose.
- **Domain in adapters.** Validation and business decisions in controllers or listeners.
- **Mistaking it for a domain model.** Hexagonal protects a model; it does not create one. An anemic core wrapped in perfect ports is still anemic.

### Implementation Notes

- Module layout: `domain`, `application`, `adapters/in/web`, `adapters/in/messaging`, `adapters/out/persistence`. Enforce it with ArchUnit's `onionArchitecture()` rule or separate build modules.
- Spring, Quarkus, Micronaut, NestJS and ASP.NET Core all support constructor injection of ports; keep framework annotations in adapters and configuration.
- Test the hexagon with in-memory adapters; test each adapter separately with Testcontainers; and add a small number of end-to-end tests.
- Map at the edges: request DTO to command, aggregate to response representation. MapStruct or hand-written mappers are both fine.

### Related Patterns

- [Layered Architecture](#layered-architecture): the ancestor; with DIP, the two converge.
- [Application Services](04-services-and-modules.md#application-services): the inbound ports.
- [Repositories](06-factories-and-repositories.md#repositories): the most common outbound port.
- [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): what an outbound adapter to another context usually is.
- [Open Host Service](10-context-mapping.md#open-host-service): what the inbound side offers other contexts.

---

## CQRS

> **Intent:** Separate the model that changes state (commands) from the model that answers questions (queries), so each can be designed, stored and scaled for its own job.
>
> **Sources:** Vernon ch. 4; Greg Young; Bertrand Meyer's Command-Query Separation

### Problem

Aggregates are designed to protect invariants, so they are shaped around consistency, not around screens. When the same model must also serve every query, things go wrong:

- Repositories grow dozens of finder methods (`findBacklogItemsByProductAndStatusAndSprint...`) that have nothing to do with invariants.
- Screens need data from several aggregates, so queries load whole object graphs and stitch them together in memory.
- Teams add bidirectional associations "for the UI", which breaks aggregate boundaries.
- Read and write workloads differ by orders of magnitude, but share one schema and one scaling strategy.

### Forces

- Aggregates should be small and reference each other by identity, which makes cross-aggregate reads awkward.
- Users need rich, denormalized views quickly.
- A separate read model adds infrastructure and introduces eventual consistency between write and read.
- Some queries truly need the latest committed state.

### Solution

CQRS applies Meyer's Command-Query Separation at the architectural level. The **command model** (write model) is your aggregates and their repositories, reachable only through command handlers or application services. It answers no queries beyond what is needed to execute commands. The **query model** (read model) is a set of denormalized views designed per screen or per use case. **Projections** (query model updaters) subscribe to the domain events the command side publishes and update the views.

```mermaid
flowchart LR
  UI -->|command| CH[Command handler / app service]
  CH --> AGG[BacklogItem aggregate]
  AGG -->|BacklogItemCommitted| BUS[(Event stream)]
  BUS --> P[Projection: SprintBoardView]
  P --> RS[(Read store)]
  UI -->|query| QS[Query service] --> RS
```

A ProjectOvation projection:

```kotlin
@Component
class SprintBoardProjection(private val jdbc: JdbcTemplate) {

    @EventHandler
    fun on(e: BacklogItemCommitted) = jdbc.update(
        """insert into sprint_board(tenant_id, sprint_id, backlog_item_id, summary, status)
           select ?, ?, ?, summary, 'COMMITTED' from backlog_item_summary where backlog_item_id = ?
           on conflict (backlog_item_id) do update set sprint_id = excluded.sprint_id, status = 'COMMITTED'""",
        e.tenantId, e.sprintId, e.backlogItemId, e.backlogItemId)

    @EventHandler
    fun on(e: TaskHoursRemainingEstimated) = jdbc.update(
        "update sprint_board set hours_remaining = hours_remaining + ? where backlog_item_id = ?",
        e.delta, e.backlogItemId)
}
```

Key design decisions:

- **Same store or separate store.** The query model can be views or tables in the same database (updated in the same transaction, so no lag) or a separate store (Elasticsearch, a document database, a cache), updated asynchronously.
- **Eventual consistency in the UI.** With asynchronous projections, the screen may not reflect a command immediately. Vernon discusses options: return enough data from the command to update the UI optimistically, have the client poll or subscribe for the projection's version, or show "pending" state. Choose deliberately; do not hide the lag.
- **Rebuilding.** If projections are fed by a durable event stream, you can drop and rebuild a view, which makes adding a new screen cheap.
- **Commands return little.** Usually nothing, or an identity and a version.

CQRS pairs naturally with [Event Sourcing](07-domain-events.md#event-sourcing), because an event-sourced aggregate cannot be queried efficiently, but each works without the other.

### Evans vs. Vernon

Evans's book predates CQRS; the closest ideas are Side-Effect-Free Functions and the general advice to keep query concerns out of aggregates. Vernon presents CQRS in ch. 4 as one architectural option among several, explains command processors, query processors and projections, and is frank about the cost of eventual consistency in the UI. Since then, CQRS has become mainstream in event-sourced systems (Axon, Marten, EventStoreDB/Kurrent projections) and in microservices, where it is also the standard answer to cross-service queries. The community has also learned to apply it *selectively*: a context or even a single view, not a whole system.

### Proper Use Cases

- **Dashboards over many aggregates:** a sprint board showing backlog items, tasks and remaining hours from several aggregates.
- **Cargo tracking pages** that combine `Cargo`, `HandlingEvent` history and `Voyage` schedules for public, high-volume lookups.
- **Search:** full-text or faceted search over Collaboration discussions and posts in Elasticsearch or OpenSearch, fed by events.
- **Event-sourced aggregates,** which need projections for any non-trivial query.
- **Read-heavy contexts** where reads must scale independently of writes.
- **Cross-context views** built from events published by several contexts (see CQRS (see the `microservices-patterns` skill) in the microservices deep dive).

### When Not to Use / Pitfalls

- **Simple CRUD.** If the screen shows the aggregate as-is, a separate read model is pure overhead.
- **CQRS everywhere.** Applying it to every context because it is "the DDD architecture".
- **Ignoring lag.** Users who save a change and do not see it lose trust quickly. Design the UX for eventual consistency.
- **Projections with business logic.** Projections should shape data, not make decisions; rules belong in the command model.
- **Non-idempotent projections.** Event redelivery will double-count `hours_remaining` unless you track positions or make updates idempotent.

### Implementation Notes

- Axon Framework (Java/Kotlin) and Marten (.NET) provide projection infrastructure and replay. EventStoreDB/Kurrent offers subscriptions that projections can read from.
- Without an event store, publish events via a Transactional Outbox (see the `microservices-patterns` skill) and consume them with an Idempotent Consumer (see the `microservices-patterns` skill).
- Store each projection's checkpoint (last processed position) in the same transaction as the view update.
- Test projections by feeding event sequences and asserting the view; test the command side with given-events/when-command/then-events tests.

### Related Patterns

- [Domain Events](07-domain-events.md#domain-events): the feed for projections.
- [Event Sourcing](07-domain-events.md#event-sourcing): a frequent but optional partner.
- [Design Small Aggregates](05-aggregates.md#design-small-aggregates): small aggregates make CQRS more attractive.
- [Side-Effect-Free Functions](08-supple-design.md#side-effect-free-functions): the same separation at the method level.
- Derived Data Integration (see the `designing-data-intensive-applications` skill): the general theory of read models as derived data.

---

## Event-Driven Architecture

> **Intent:** Let components and Bounded Contexts communicate by publishing and reacting to events, so they stay decoupled in time, availability and knowledge of each other.
>
> **Sources:** Vernon ch. 4, ch. 8, ch. 13; DDD Reference (Domain Events)

### Problem

Contexts that integrate by synchronous calls form a chain of dependencies. When Identity and Access is down, Collaboration cannot assign moderators; when ProjectOvation must notify three other contexts on every product change, its code knows about all three. Symptoms:

- Cascading failures and timeouts across services.
- Upstream code full of calls to downstream systems that it should not care about.
- Distributed transactions, or worse, no consistency strategy at all.
- Batch jobs copying data between databases overnight.

### Forces

- Contexts must stay autonomous and deployable independently.
- Business processes really do span contexts.
- Asynchrony means eventual consistency, duplicate messages and out-of-order delivery.
- Event flows are harder to trace and debug than call stacks.

### Solution

Vernon's ch. 4 builds up to event-driven architecture through **Pipes and Filters**. He starts from a Unix pipeline (reading a file of phone numbers, filtering for an area code, counting matches) and rebuilds it as message-driven components: each filter receives a message, does one job, and publishes a new message to the next filter. Filters do not know each other, only the message types. The point is that a complex flow can be composed of simple, independent steps connected by messages, which is the basis of event-driven systems.

In DDD terms, the messages that matter are **domain events**: facts about the domain that a context publishes after its aggregates change. Other contexts subscribe and react in their own language.

```mermaid
sequenceDiagram
  participant IAM as Identity & Access
  participant Bus as Message broker
  participant Collab as Collaboration
  IAM->>IAM: role.assignUser(user)
  IAM->>Bus: UserAssignedToRole{tenantId, username, role="Moderator"}
  Bus->>Collab: UserAssignedToRole
  Collab->>Collab: translate to Moderator; update forum moderator
```

**Event-driven integration between contexts** follows a few rules:

- **Publish facts, not commands.** `UserAssignedToRole` lets subscribers decide what to do; `CreateModerator` couples the publisher to one consumer.
- **Translate on receipt.** The consumer maps the foreign event into its own model, often in an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer).
- **Carry enough data, but not too much.** Vernon discusses lean notifications (identities, with the consumer calling back for details) versus richer events that avoid callbacks. Richer events reduce coupling at run time but increase contract surface.
- **Expect duplicates and reordering.** Make consumers idempotent, and use event timestamps or versions to discard stale updates.
- **Publish reliably.** Store events in the same transaction as the aggregate change (an event store or outbox table), then forward them. Vernon's own implementation stores events in the context's database and forwards them through a notification log that consumers can read over REST, or through a broker.

```java
// Collaboration: consumer translating a foreign event
@KafkaListener(topics = "iam.events")
public void handle(UserAssignedToRole e) {
    if (!"Moderator".equals(e.roleName()) || processed.alreadySeen(e.eventId())) return;
    forumApplicationService.assignModeratorToForums(e.tenantId(), e.username());
    processed.mark(e.eventId());
}
```

Vernon also mentions that **data fabrics/grids** can support event-driven designs: continuous queries on the grid notify listeners when entries change, which can act as an event source inside a context.

### Evans vs. Vernon

Evans's 2003 book has no events in its pattern language; integration between contexts is covered through the context-mapping patterns. His 2015 *DDD Reference* added Domain Events as a pattern, acknowledging what practice had already adopted. Vernon makes events central: ch. 8 on domain events, ch. 4 on event-driven architecture, and ch. 13 on integrating contexts with REST notification feeds and messaging. Modern practice is heavily event-driven (Kafka, cloud event buses), with added emphasis on schema evolution, event catalogs and the distinction between internal domain events and published integration events.

### Proper Use Cases

- **Role changes propagated from Identity and Access** to Collaboration and ProjectOvation without either upstream knowing the consumers.
- **Cargo handling:** `HandlingEventRegistered` triggers recalculation of a cargo's delivery status and misdirection detection, decoupled from the registration UI.
- **Fan-out notifications:** one `ReleaseScheduled` event updates reporting, sends emails and refreshes a public roadmap.
- **Feeding read models** across contexts (see [CQRS](#cqrs)).
- **Integrating a legacy system** by tailing its database changes and republishing them as clean domain events.

### When Not to Use / Pitfalls

- **Event-driven CRUD.** Publishing `ProductUpdated` with the full row on every change is database replication, not domain events.
- **Hidden commands.** Events named as instructions for one specific consumer recreate coupling.
- **Choreography spaghetti.** Many contexts reacting to each other's events without anyone owning the overall flow; introduce a [Long-Running Process](#long-running-processes) when a flow has an owner.
- **Dual writes.** Saving the aggregate and then publishing to a broker in separate steps loses events on failure.
- **Synchronous expectations.** Using events and then blocking the user until all consumers finish.

### Implementation Notes

- Use the Transactional Outbox (see the `microservices-patterns` skill) or an event store for reliable publication; Debezium works well for log tailing.
- Version event schemas (Avro, Protobuf, JSON Schema with a registry) and follow forward and backward compatibility (see the `designing-data-intensive-applications` skill) rules.
- Separate internal domain events from published integration events so you can refactor the model without breaking consumers.
- Propagate correlation and causation IDs and trace with OpenTelemetry.
- Test consumers with recorded events and contract tests (Pact supports message contracts).

### Related Patterns

- [Domain Events](07-domain-events.md#domain-events): the content of the architecture.
- [Domain Event Publishing](07-domain-events.md#domain-event-publishing): how events leave a context reliably.
- [Use Eventual Consistency Outside the Boundary](05-aggregates.md#use-eventual-consistency-outside-the-boundary): events are how aggregates stay consistent with each other.
- [Published Language](10-context-mapping.md#published-language): the schema of integration events.
- Event Message (see the `enterprise-integration-patterns` skill) and Idempotent Receiver (see the `enterprise-integration-patterns` skill): the messaging-level building blocks.

---

## Long-Running Processes

> **Intent:** Coordinate a business process that spans several aggregates or Bounded Contexts and lasts longer than one transaction, by tracking its state explicitly and reacting to events, timeouts and failures.
>
> **Sources:** Vernon ch. 4, ch. 13

### Problem

Once contexts integrate through events, some flows have an owner and a goal: "when a product is created with discussions enabled, a discussion must end up existing in Collaboration and linked to the product". With pure choreography, nobody knows whether the process finished. Symptoms:

- Products stuck "waiting for discussion" forever because one event was lost.
- No place to answer "where is this request now?".
- Retries implemented ad hoc in several consumers.
- Compensations (undoing earlier steps) missing or duplicated.

### Forces

- Each step commits locally; there is no global transaction.
- Remote contexts may be slow, unavailable or fail.
- The process needs timeouts and retries, but must not create duplicates.
- Centralizing the flow helps visibility but adds a coordinating component.

### Solution

Vernon describes long-running processes (he notes that many call them sagas) with two roles:

- An **executive** (coordinator) receives events, decides the next step and dispatches commands. It holds no state of its own between messages.
- A **tracker** is a persistent object (it can be an aggregate) that records the process's progress: which steps are done, when it started, how long it may run, how many retries remain.

The executive consults and updates the tracker on each event. A separate timer checks trackers for **timeouts** and either retries the step or declares the process failed, triggering compensation. Vernon's ch. 4 shows this with a parallel pipes-and-filters process whose tracker records which filters have completed. His ch. 13 shows a concrete case: when ProjectOvation creates a `Product` with discussion enabled, it requests a discussion from Collaboration, marks the product's discussion as *requested*, and starts a **time-constrained tracker**. If Collaboration replies (a discussion-started event), the product's discussion becomes *ready* and the tracker completes. If the tracker times out, the request is retried; after the retry limit, the process is marked failed.

```mermaid
stateDiagram-v2
  [*] --> Requested: ProductCreated (discussion enabled)
  Requested --> Ready: DiscussionStarted received
  Requested --> Requested: timeout -> retry request
  Requested --> Failed: retries exhausted
  Ready --> [*]
  Failed --> [*]
```

```java
public class ProductDiscussionRequestTracker {   // persisted, keyed by productId
    private final ProductId productId;
    private int retryCount;
    private final int maxRetries;
    private final Duration timeout;
    private Instant timeoutAt;
    private boolean completed;

    public boolean hasTimedOut(Instant now) { return !completed && now.isAfter(timeoutAt); }

    public RetryDecision onTimeout(Instant now) {
        if (retryCount >= maxRetries) return RetryDecision.GIVE_UP;
        retryCount++;
        timeoutAt = now.plus(timeout);
        return RetryDecision.RETRY;
    }

    public void completed() { this.completed = true; }
}
```

The relationship to neighboring terms:

- **Saga** (Garcia-Molina and Salem, 1987) originally meant a long transaction broken into steps, each with a compensating action. In microservices, Saga (see the `microservices-patterns` skill) means a sequence of local transactions coordinated by choreography or orchestration, with compensations. Vernon's long-running process is the orchestrated form.
- **Process Manager** (EIP (see the `enterprise-integration-patterns` skill)) is a central component that maintains process state and decides the next step based on intermediate results, which is effectively Vernon's executive plus tracker.
- "Saga" in frameworks (Axon, NServiceBus, MassTransit) usually means a process manager.

Whichever name you use, the essential parts are the same: explicit, persistent state; correlation of incoming messages to the right instance; idempotent handling; timeouts; and a defined outcome for failure.

### Evans vs. Vernon

Evans does not cover this; in 2003, cross-context consistency was mostly a matter of context-map relationships and batch synchronization. Vernon introduces the topic in ch. 4, implements it in ch. 13 for SaaSOvation, and emphasizes timeouts and retries as first-class concerns. Since then, durable workflow engines (Temporal, Camunda, AWS Step Functions, Azure Durable Functions) have made the executive/tracker split something you can buy, and the microservices literature has standardized on the saga vocabulary with explicit compensation design.

### Proper Use Cases

- **Product and discussion creation** across ProjectOvation and Collaboration, as above.
- **Tenant provisioning:** create a `Tenant` in Identity and Access, set up default roles, provision a Collaboration forum, send a welcome email, and time out if any step stalls.
- **Cargo booking with external confirmation:** book cargo, request space from a partner carrier, and cancel or reroute if no confirmation arrives within a deadline.
- **Order fulfillment** with payment authorization, inventory reservation and shipment, each with a compensation.
- **Human-in-the-loop approvals** where a step waits days for a decision and escalates on timeout.

### When Not to Use / Pitfalls

- **Inside one aggregate.** If the invariant can be enforced in a single transaction, do that; a process manager is not a substitute for a correct aggregate boundary.
- **God orchestrators.** A coordinator that contains the business rules of every participant; keep rules in the aggregates and let the process decide only sequencing.
- **No timeouts.** A process that can wait forever eventually will.
- **Non-idempotent steps.** Retries will double-book unless each command is idempotent or deduplicated.
- **Over-orchestrating simple fan-out.** If nobody needs to know when the flow completes, choreography is simpler.

### Implementation Notes

- Persist the tracker with the same care as an aggregate: optimistic concurrency, correlation by process ID, and stored in the same transaction as the commands it sends (outbox).
- Use a scheduler (Quartz, a database-polling timer, or the broker's delayed delivery) for timeouts; Axon deadlines and NServiceBus timeouts provide this out of the box.
- Durable workflow engines (Temporal, Camunda 8) are a good fit when processes are long, numerous or complex; keep domain decisions out of workflow code.
- Test processes as state machines: given a sequence of events and clock advances, assert the commands sent and the final state.

### Related Patterns

- [Event-Driven Architecture](#event-driven-architecture): the substrate processes run on.
- [Use Eventual Consistency Outside the Boundary](05-aggregates.md#use-eventual-consistency-outside-the-boundary): long-running processes are how multi-aggregate consistency is reached.
- [Domain Events](07-domain-events.md#domain-events): what advances the process.
- Saga (see the `microservices-patterns` skill): the microservices formulation, with compensations.
- Process Manager (see the `enterprise-integration-patterns` skill): the messaging-pattern formulation.

---

## Choosing an Architecture for a Bounded Context

Architecture is a per-context decision. The question is not "what is our architecture?" but "what does *this* context need?". Start from the domain's complexity and integration needs, not from the technology.

| Situation in the context | Recommended starting point | Add when needed |
|---|---|---|
| Simple data entry, short life, no integration | [Smart UI](#smart-ui) or framework scaffold | Rewrite (not refactor) if complexity grows |
| Moderate domain, one UI, team new to DDD | [Layered Architecture](#layered-architecture) with DIP | Move to hexagonal as channels multiply |
| Rich core domain, several channels or integrations | [Hexagonal Architecture](#hexagonal-architecture) | CQRS for divergent reads, events for integration |
| Read views span many aggregates, or reads dominate | Hexagonal + [CQRS](#cqrs) | Separate read store, projections rebuilt from events |
| Full audit history or temporal queries are business requirements | Hexagonal + CQRS + [Event Sourcing](07-domain-events.md#event-sourcing) | Event store with projections |
| Context must react to or inform other contexts | [Event-Driven Architecture](#event-driven-architecture) | Outbox, schema registry, idempotent consumers |
| Multi-step flows across contexts with deadlines | [Long-Running Processes](#long-running-processes) | Workflow engine for many or long processes |

A few rules of thumb:

- **Hexagonal is the default for anything that deserves a domain model.** It costs little more than layering with DIP and leaves every other option open.
- **CQRS and event sourcing are local optimizations,** not house styles. Apply them to the contexts (or even the views) that need them.
- **Integration style follows the context map.** A [Customer-Supplier Development](10-context-mapping.md#customer-supplier-development) relationship with a responsive upstream can use synchronous calls behind an anticorruption layer; independent teams with different release cycles are better served by events and a [Published Language](10-context-mapping.md#published-language).
- **SOA and REST are delivery styles,** not domain architectures. Put them at the hexagon's edge and keep resources separate from aggregates.
- **Match ambition to the subdomain.** Core domains justify hexagonal, CQRS and careful event design. Supporting domains usually need layered or simple hexagonal. Generic subdomains are often bought, or built as Smart UI.

How the styles typically compose in one SaaSOvation context:

```
             +-------------------------------------------------+
  REST  ---> | adapters/in    ProductApplicationService        |
  Kafka ---> |                    |                            |
             |                    v                            |
             |        Product, BacklogItem, Sprint (domain)    |
             |                    | events                     |
             |                    v                            |
             | adapters/out  Repositories  Outbox  CollabClient|
             +---------|-----------|----------|----------------+
                       v           v          v
                  (Postgres)   (Kafka) --> Projections --> read store
                                   |
                                   +--> Discussion request tracker (long-running process)
```

---

[← Back to Overview](00-overview.md)
