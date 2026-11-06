# Services and Modules

Entities and values can't hold everything. Some domain operations don't belong to any one object. Some code exists only to run a use case: load this, call that, commit. And once a model grows past a few dozen classes, its organization becomes part of the design. Evans covers Services and Modules in chapter 5 of the blue book, next to Entities and Value Objects, and frames the application layer in chapter 4. Vernon gives Services (ch. 7), Modules (ch. 9) and the Application (ch. 14) chapters of their own, separating *domain* services from *application* services, which teams routinely confuse. Used well, these patterns keep business rules in the model and keep coordination code thin. Used badly, they are the main route to an anemic domain model. The file ends with a decision table for the question that comes up in every code review: where does this logic belong?

**Patterns in this file:**

- [Domain Services](#domain-services)
- [Application Services](#application-services)
- [Modules](#modules)
- [Where Does This Logic Belong?](#where-does-this-logic-belong)

## Domain Services

> **Intent:** Model a significant domain operation that doesn't naturally belong to any entity or value as a stateless service, named in the ubiquitous language and expressed in terms of other domain objects.
>
> **Sources:** Evans ch. 5; Vernon ch. 7; DDD Reference

### Problem

Without a place for "verbs" in the model, teams choose one of two bad options:

- **Forcing the operation onto an object.** `account.transferTo(otherAccount, amount)` makes one account responsible for the other's balance and for the ledger entry. `user.authenticate(password)` puts tenant checks and encryption inside `User`. The objects lose their conceptual clarity.
- **Pushing it outside the model.** The rule ends up in a controller, an application service or a static `Utils` class, where nobody can find it, test it in isolation or name it in conversation.

The opposite failure is just as common. A team discovers "services" and moves *all* behavior into `OrderService`, `CustomerService` and `CargoService`, leaving entities as getters and setters. That is the anemic domain model Fowler warned about, and it is a Transaction Script (see the `microservices-patterns` skill) dressed up in DDD vocabulary.

### Forces

- Some operations span several aggregates or need information that no single object has.
- Objects should keep their conceptual integrity. An `Account` shouldn't know how to authenticate users or route cargo.
- Every behavior moved into a service is behavior taken *out* of entities and values.
- Some domain operations depend on technical capabilities (encryption, an external routing engine), which must stay out of the model.
- Statelessness makes services easy to test and reuse, but it can become a pretext for procedural code.

### Solution

Evans gives three tests for a good domain service:

1. The operation is a **domain concept** that isn't a natural part of an entity or value.
2. Its **interface is defined in terms of other domain elements**: entities, values and other services.
3. It is **stateless**. Any instance gives the same result, although it may change global state such as account balances.

Name a service after an activity or role in the ubiquitous language: `FundsTransferService`, `RoutingService`, `AuthenticationService`. Not `AccountManager`.

Evans's funds transfer example also shows how services split across the layers:

| Layer | Service | Responsibility |
|---|---|---|
| Application | Funds Transfer App Service | Takes the request input, invokes the domain service, listens for confirmation, triggers a notification |
| Domain | Funds Transfer Service | Works with `Account` and `Ledger` objects, debiting one and crediting the other, and enforces the business rules |
| Infrastructure | Notification Service | Sends email or SMS as directed by the application |

```java
public final class FundsTransferService {          // domain service: stateless, pure domain terms
    public TransferReceipt transfer(Account from, Account to, Money amount, TransferPolicy policy) {
        policy.assertPermits(from, to, amount);    // e.g. daily limits, same-currency rules
        from.debit(amount);                        // each account still enforces its own invariants
        to.credit(amount);
        return new TransferReceipt(from.accountId(), to.accountId(), amount);
    }
}
```

Note that `Account` keeps its own rules (no overdraft beyond the limit). The service only coordinates what no single account should own. In Vernon's guidance you would also question whether both debits belong in one transaction at all. If the accounts are separate aggregates, a transfer is usually better modeled as its own aggregate whose two sides settle through eventual consistency (see [Aggregates](05-aggregates.md#aggregates)).

**Vernon's AuthenticationService.** Authenticating a user in Identity and Access requires checking that the tenant exists and is active, finding the user within that tenant, checking that the user is enabled, and comparing an *encrypted* password. None of that belongs on `Tenant` or `User`, and it shouldn't leak into the application layer either. So the model gets a service whose interface speaks only domain language:

```java
// domain.model.identity: the Separated Interface
public interface AuthenticationService {
    UserDescriptor authenticate(TenantId tenantId, String username, String password);
}

// Implementation (domain or infrastructure package, depending on its technical content)
public class DefaultEncryptionAuthenticationService implements AuthenticationService {
    private final TenantRepository tenants;
    private final UserRepository users;
    private final EncryptionService encryption;

    public UserDescriptor authenticate(TenantId tenantId, String username, String password) {
        Tenant tenant = tenants.tenantOfId(tenantId);
        if (tenant == null || !tenant.isActive()) return UserDescriptor.nullDescriptor();
        String encrypted = encryption.encryptedValue(password);
        User user = users.userFromAuthenticCredentials(tenantId, username, encrypted);
        return (user != null && user.isEnabled()) ? user.userDescriptor() : UserDescriptor.nullDescriptor();
    }
}
```

**Separated Interface.** Vernon uses Fowler's Separated Interface here. The interface lives in the domain module that clients depend on, and the implementation can live elsewhere: in the domain if it is pure domain logic, or in infrastructure if it wraps a technology (LDAP, an external routing engine). He notes the naming problem. If you need an `Impl` suffix, you probably have only one implementation and may not need the interface. Name implementations for what makes them distinct (`DefaultEncryption...`, `Ldap...`).

**Kinds of domain service** that show up in Vernon's examples:

- **Process or calculation**, such as a `BusinessPriorityCalculator` that totals ratings across a product's backlog items and returns a `BusinessPriorityTotals` value.
- **Transformation at a context boundary**, such as a `CollaboratorService` in the Collaboration context that turns an IAM user-in-role into an `Author` or `Moderator` value. That is an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer) presented as a domain service.
- **Domain policy over external capability**, such as Evans's cargo `RoutingService`, which takes a `RouteSpecification` and returns candidate `Itinerary` values while hiding a graph-traversal engine behind the interface.

Vernon is explicit that a "mini-layer" of domain services, with every operation wrapped in a service, is a design smell that leads straight to an anemic model.

### Evans vs. Vernon

Evans introduces the three-test definition and the three service layers, and argues that medium-grained, stateless services prevent domain knowledge from leaking into the application layer. Vernon largely agrees. He adds the Separated Interface treatment, explicit categories (calculation and transformation), warnings against overuse, and a strict separation from application services, which he moves to their own chapter. Modern practice expresses domain services as plain functions in TypeScript, Kotlin or F#, and tends to replace cross-aggregate "services that modify two aggregates" with event-driven policies or process managers.

### Proper Use Cases

- **Cargo routing:** `RoutingService.fetchRoutesFor(RouteSpecification)` returns candidate itineraries from an external optimization engine behind a domain interface.
- **Authentication:** Vernon's `AuthenticationService` combines tenant status, user status and password encryption.
- **Business priority totals:** `BusinessPriorityCalculator` computes `BusinessPriorityTotals` across a product's backlog items for each item's `BusinessPriority` to use.
- **Uniqueness across aggregates:** checking that a username is unique within a tenant before creating a `User`. No single `User` can know that.
- **Pricing and tax** that combines a `Cart` value, a customer tier and a jurisdiction's rate table, returning a `Money` breakdown.
- **Currency conversion** using a rate source, returning `Money` in the target currency.
- **Context translation:** producing a `Collaborator` value from the identity context's user and role data.

### When Not to Use / Pitfalls

- **Service-first design.** If `CargoService.reroute(cargo, spec)` only sets fields on `Cargo`, the method belongs on `Cargo`.
- **Manager, Helper or Util names.** These are a sign that no domain concept was found.
- **Stateful services** that cache per-request data in fields.
- **Transactions and security in domain services.** Those belong to the application service.
- **Services injected into entities** through a service locator, which hides dependencies. Pass the service as a method argument (double dispatch) when an entity really needs it.
- **Interfaces with exactly one `Impl`** and no plan for another. That adds indirection with no gain.

### Implementation Notes

- Write domain services as plain classes (or functions) with constructor-injected domain interfaces. `@Service` in Spring is fine if you want it, but don't import framework types into the method signatures.
- Put the interface in the domain package and the adapters (an LDAP or routing-engine client) in infrastructure. Enforce this with ArchUnit, as described under [Modules](#modules).
- In TypeScript, a module exporting pure functions plus a typed port (`type RoutingService = (spec: RouteSpecification) => Promise<Itinerary[]>`) is idiomatic.
- Test with in-memory fakes of repositories and ports. Domain services should never need a database to test.

### Related Patterns

- [Application Services](#application-services): coordinate use cases and call domain services. They are not the same thing.
- [Entities](03-entities-and-value-objects.md#entities) and [Value Objects](03-entities-and-value-objects.md#value-objects): try these first.
- [Anticorruption Layer](10-context-mapping.md#anticorruption-layer): transformation services often implement it.
- [Specification](08-supple-design.md#specification): a policy check may be better as a specification than a service.
- Domain Model (Microservices Patterns) (see the `microservices-patterns` skill): the context in which services stay small.

## Application Services

> **Intent:** Provide a thin layer that receives each use case request, coordinates domain objects to carry it out, and owns cross-cutting concerns such as transactions and security, without holding business rules itself.
>
> **Sources:** Evans ch. 4 (Application Layer) and ch. 5; Vernon ch. 14 (also ch. 4 on Hexagonal Architecture)

### Problem

- Controllers load entities, check rules, update fields and commit transactions, so the same logic is duplicated across the REST API, the message consumer and the batch job.
- Application services grow to 300-line methods with `if` cascades. The domain model is decoration, and the real logic is a transaction script.
- Lazy-loaded entities are handed to the UI, causing `LazyInitializationException` or N+1 queries during JSON rendering.
- One request modifies five aggregates in one transaction, and contention follows.
- Security checks are scattered between the UI and the entities, so some paths skip them.

### Forces

- Every entry point (HTTP, message, CLI, scheduler) needs the same use case behavior.
- Transactions and authorization have to wrap the whole use case, not individual objects.
- The domain model should stay unaware of transport, persistence and UI concerns.
- The UI needs data shaped for screens, which is rarely shaped like aggregates.
- A thin layer is easy to bypass, and a thick one swallows the domain.

### Solution

An application service is a direct client of the domain model. Each public method is one use case or user story. A typical method:

1. Accepts primitive parameters or a **command object** (a simple DTO describing the request).
2. Checks authorization, if this layer owns security.
3. Starts a transaction, usually declaratively.
4. Loads aggregates through repositories.
5. Calls domain behavior: aggregate methods and domain services.
6. Saves, commits, and lets domain events be dispatched after commit (or through an outbox).
7. Returns nothing, an identity, or a DTO or presentation-friendly result.

It contains **no business rules**. If you see a domain decision in it (`if (sprint.isClosed())`), push the decision into the model.

```java
public class BacklogItemApplicationService {
    private final BacklogItemRepository backlogItems;
    private final SprintRepository sprints;

    @Transactional
    @PreAuthorize("hasRole('ScrumMaster') or hasRole('ProductOwner')")
    public void commitBacklogItemToSprint(CommitBacklogItemToSprintCommand cmd) {
        TenantId tenantId = new TenantId(cmd.tenantId());
        BacklogItem backlogItem = backlogItems.backlogItemOfId(tenantId, new BacklogItemId(cmd.backlogItemId()));
        Sprint sprint = sprints.sprintOfId(tenantId, new SprintId(cmd.sprintId()));

        backlogItem.commitTo(sprint);  // all rules live here: status, sprint/product match, events
        // one aggregate modified; Sprint learns via BacklogItemCommitted (eventual consistency)
    }
}

public record CommitBacklogItemToSprintCommand(String tenantId, String backlogItemId, String sprintId) {}
```

**Command objects.** Vernon shows application service methods taking either primitive parameters or a command object. Commands help in several ways: they serialize naturally for queues, can be logged and replayed, carry idempotency keys, and keep method signatures stable as fields are added. They are the bridge to [CQRS](02-architecture.md#cqrs), where each command has a handler.

**Output: DTOs, presentation models and output ports.** Vernon discusses several ways to get results back to the UI:

- **DTOs**, assembled in the application service from one or more aggregates. They're simple, but the assembly code can grow large.
- **Domain Payload Objects**, which carry whole aggregate instances to the presentation layer. They're cheaper to write, but they need care with lazy loading.
- **Presentation Model** (Fowler), an adapter in the UI layer that wraps domain data and exposes view-specific state and behavior ("is the commit button enabled?") without putting UI concerns into entities.
- **Use-case-optimal repository queries**, which read straight into a view-shaped value. This is a step toward CQRS.
- **Decoupled output through ports.** In a [Hexagonal Architecture](02-architecture.md#hexagonal-architecture) the application service can return `void` and push results to an output port that an adapter renders (REST representation, message, template).

```mermaid
flowchart LR
    REST[REST adapter] -->|Command| AS[Application Service]
    MQ[Message consumer] -->|Command| AS
    AS -->|tx + security| R[(Repositories)]
    AS --> AGG[Aggregate behavior]
    AS --> DS[Domain Service]
    AS -->|DTO / output port| PM[Presentation Model / view]
```

**Application vs. domain service:**

| | Application Service | Domain Service |
|---|---|---|
| Purpose | Run a use case | Perform a domain operation |
| Contains business rules | No | Yes |
| Transactions and security | Owns them | Never |
| Parameters | Primitives, commands, DTOs | Entities, values, domain types |
| Layer | Application | Domain |
| Named after | User tasks (`commitBacklogItemToSprint`) | Domain activities (`RoutingService`) |
| Typical callers | Adapters: REST, messaging, UI | Application services, other domain objects |

### Evans vs. Vernon

Evans describes the application layer as thin. It coordinates tasks and delegates work to the domain, holds no business rules and no business state, and he places "application services" alongside domain and infrastructure services. He gives little implementation detail. Vernon's chapter 14 provides it: command objects, transaction and security placement, the DTO versus payload-object versus presentation-model trade-offs, output ports, and composing multiple bounded contexts in one UI. Modern practice keeps the shape under other names: use-case interactors in Clean Architecture, command handlers in CQRS, and handler functions in serverless code. Transactional outboxes now usually replace "publish after commit" in-process.

### Proper Use Cases

- **Commit a backlog item to a sprint:** load two aggregates, call `backlogItem.commitTo(sprint)`, commit, and leave the sprint update to events.
- **Provision a tenant:** in Identity and Access, create the `Tenant`, its administrator `User` and the default roles, coordinated in one application service method, with the domain enforcing the rules.
- **Book a cargo:** take origin, destination and arrival deadline from the booking UI, build a `RouteSpecification`, ask the repository for a `TrackingId`, create the `Cargo` and return the tracking ID.
- **Register a handling event** from a port's scanning system. The same application service is used by a file-upload adapter and a web service adapter.
- **Change a user's password:** authorize that the caller is the user, then delegate to `user.changePassword(...)`.
- **Start a discussion in a forum** in CollabOvation: resolve the `Author` through the anticorruption-layer service, then call `forum.startDiscussion(...)`.

### When Not to Use / Pitfalls

- **Business logic in the application service.** It is the most common failure, and it produces an anemic model.
- **Application services calling other application services.** That nests transactions and blurs the use cases. Extract shared domain logic instead.
- **Modifying multiple aggregates per transaction** without a real invariant requiring it.
- **Generic CRUD services** (`EntityService<T>`). A use case is not a table operation.
- **Exposing entities to remote clients** and serializing aggregates directly into JSON.
- **For simple CRUD apps,** a full application/domain split may be ceremony. A thin controller over a data layer can be the honest design.

### Implementation Notes

- **Spring:** put `@Transactional` and method security (`@PreAuthorize`) on application service methods, not on repositories or entities. Write outbox records in the same transaction (see Transactional Outbox (see the `microservices-patterns` skill)).
- **.NET:** command handlers with EF Core's `DbContext` as the unit of work, and `SaveChangesAsync` once per use case.
- **Axon:** `@CommandHandler` on aggregates replaces much of the application service. Keep a thin gateway for authorization and validation.
- **Idempotency:** accept a command ID and record processed IDs, because retries come from every adapter.
- **Testing:** test application services with in-memory repositories and fake ports, asserting on aggregate state and published events. Keep domain rules tested at the aggregate level, not here.

### Related Patterns

- [Domain Services](#domain-services): application services call them and should never be confused with them.
- [Layered Architecture](02-architecture.md#layered-architecture): the application layer is where these live.
- [Hexagonal Architecture](02-architecture.md#hexagonal-architecture): application services form the inside edge of the ports.
- [CQRS](02-architecture.md#cqrs): splits application services into command and query sides.
- [Repositories](06-factories-and-repositories.md#repositories): the application service's way of getting and saving aggregates.
- Command Message (EIP) (see the `enterprise-integration-patterns` skill): when commands arrive over messaging.

## Modules

> **Intent:** Organize the model into cohesive, loosely coupled modules (packages or namespaces) named in the ubiquitous language, so that the code's structure tells the story of the domain.
>
> **Sources:** Evans ch. 5; Vernon ch. 9; DDD Reference

### Problem

- **Package by technical layer.** The project has `controllers/`, `services/`, `repositories/`, `entities/` and `dto/`, so changing "how a sprint works" touches six folders, and nothing shows which classes belong together.
- **`common`, `util` and `shared` packages** grow into dumping grounds that everything depends on.
- **Cyclic dependencies** between packages make it impossible to extract a service or even to reason about change impact.
- **Package names that no longer match the model.** The team renamed "Project" to "Product" two years ago, but the package is still `project`.
- **Mechanically generated structure** (one package per aggregate, always) with no thought about cohesion.

### Forces

- People can only hold a limited number of concepts at once, so large models need chunking.
- Cohesion: things that change together should live together.
- Coupling: dependencies between modules should be few and flow in one direction.
- Module names are part of the language. Renaming them costs effort, while leaving them stale costs understanding.
- Tooling and frameworks often suggest technical packaging.

### Solution

Evans treats Modules as a first-class model element, not just code organization. Choose modules that tell the story of the system and contain cohesive sets of concepts, aim for low coupling between modules, name them as part of the ubiquitous language, and refactor them as the model deepens instead of letting them freeze. He specifically criticizes packaging driven by infrastructure frameworks that scatters one conceptual object across many packages or tiers. In the cargo example the model splits into modules along domain lines, such as customer, cargo, handling and voyage concerns, rather than along technical ones.

Vernon makes this concrete with rules and a naming convention for the SaaSOvation projects:

```
com.saasovation.<bounded context>.<layer>.<model area>.<concept>

com.saasovation.agilepm.domain.model.product            Product, ProductId, ProductRepository
com.saasovation.agilepm.domain.model.product.backlogitem BacklogItem, Task, BacklogItemStatus
com.saasovation.agilepm.domain.model.product.release     Release, ScheduledBacklogItem
com.saasovation.agilepm.domain.model.product.sprint      Sprint, CommittedBacklogItem
com.saasovation.agilepm.domain.model.team                ProductOwner, TeamMember, Team
com.saasovation.agilepm.domain.model.tenant              TenantId
com.saasovation.agilepm.application.product              ProductApplicationService
com.saasovation.agilepm.resources                        REST resources (adapters)
com.saasovation.identityaccess.domain.model.identity     Tenant, User, Group, AuthenticationService
com.saasovation.collaboration.domain.model.forum         Forum, Discussion, Post
```

Points he makes along the way:

- **Start with the organization's domain name,** then the bounded context. Use the *conceptual* context name (`agilepm`), not a commercial product name (`projectovation`), because brands change and concepts usually don't.
- **Include the layer** (`domain`, `application`, `infrastructure`, `resources`) so that the architecture can be seen and enforced.
- **Model modules follow concepts,** often grouped around one or a few related aggregates. `BacklogItem`, `Release` and `Sprint` nest under `product` because they are all scoped by product.
- **Avoid cycles between peer modules.** Relax this a little between parent and child modules, where some two-way dependency may be acceptable.
- **Don't create modules mechanically,** and don't treat them as fixed. Rename and reshape them when the model changes.
- **Use modules in other layers too:** the application layer can mirror the domain's module names.

**Modules vs. Bounded Contexts.** A module separates concepts *within one model and one language*. A [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context) is a *language boundary*, where terms may mean different things on each side. Vernon's advice is to use modules, not new bounded contexts, to break up a cohesive model whose terms all mean the same thing. Splitting into contexts too early adds integration, translation and deployment cost. Conversely, if two parts of the code use the same word with different meanings, a module boundary is not enough.

```
Bounded Context: Agile PM (one ubiquitous language)
┌───────────────────────────────────────────────────────────────┐
│ module product ──▶ module team            module tenant        │
│    ├─ backlogitem ──┐                         ▲               │
│    ├─ release  ◀────┤ (child modules,         │ (shared ids)  │
│    └─ sprint   ◀────┘  same language)    all modules ─────────┘
└───────────────────────────────────────────────────────────────┘
          ▲ translation (ACL) at the context boundary
Bounded Context: Identity and Access (different meaning of "user", "role")
```

**Modular monoliths.** Modules are the cheapest boundary you can have, and today they are often the *right* boundary. A modular monolith keeps several modules, or several bounded contexts, in one deployable, with strict internal boundaries, published module APIs and event-based communication between modules. This captures most of the benefit of microservices decomposition without the distributed-systems cost, and keeps the option to extract a module later (see Decompose by Subdomain (see the `microservices-patterns` skill)). Boundaries that exist only by convention erode, so enforce them in the build:

```java
// ArchUnit: domain depends on nothing outward; no cycles between model modules
@AnalyzeClasses(packages = "com.saasovation.agilepm")
class ArchitectureTest {
    @ArchTest
    static final ArchRule domainIsIsolated = noClasses()
        .that().resideInAPackage("..domain..")
        .should().dependOnClassesThat().resideInAnyPackage("..application..", "..resources..", "..infrastructure..");

    @ArchTest
    static final ArchRule noModuleCycles = slices()
        .matching("com.saasovation.agilepm.domain.model.(*)..").should().beFreeOfCycles();
}

// Spring Modulith: verifies that top-level packages only use each other's public API
@Test void verifyModules() {
    ApplicationModules.of(AgilePmApplication.class).verify();
}
```

### Evans vs. Vernon

Evans establishes the principles: modules are part of the model, they need high cohesion and low coupling, their names belong to the ubiquitous language, and they should be refactored as the model changes. Vernon adds a concrete naming convention, rules about cycles and parent-child relaxation, guidance on modules in non-domain layers, and the advice to prefer modules over premature bounded contexts. Modern practice has made modules more important. Modular monoliths are a mainstream alternative to microservices, and tools such as ArchUnit, Spring Modulith, JPMS, .NET project references, NetArchTest and TypeScript's dependency-cruiser or Nx module boundaries turn module rules into build failures.

### Proper Use Cases

- **ProjectOvation's product area**, with `backlogitem`, `release` and `sprint` child modules under `product`, mirroring how product owners talk.
- **The cargo model** split into customer, cargo, handling and voyage modules, with handling depending on cargo and voyage but not the reverse.
- **A modular monolith** for an early-stage SaaS product: Identity and Access, Collaboration and Agile PM as top-level modules in one deployable, communicating via events, verified by Spring Modulith.
- **Splitting a growing Collaboration context** into `forum`, `calendar` and `collaborator` modules instead of new services, because the language is shared.
- **Preparing a strangler extraction:** first tighten a module's boundary and make its API explicit inside the monolith, then move it out.
- **Onboarding:** a new engineer reads the package tree and learns the domain's main concepts.

### When Not to Use / Pitfalls

- **Package by layer only** (`controller`, `service`, `repository`). Group by domain concept first, then layer within it if needed.
- **One module per class** or per aggregate by rule rather than by cohesion.
- **`shared` or `common` modules** that become an implicit [Shared Kernel](10-context-mapping.md#shared-kernel) with no governance.
- **Treating module boundaries as context boundaries.** If the language differs, you need a bounded context and a translation layer, not just a package.
- **Frozen module names** after the model changed. Stale names mislead every reader.
- **Unenforced boundaries,** which decay within a few sprints.

### Implementation Notes

- **Java:** packages with ArchUnit tests in CI; Spring Modulith for application-module verification, documentation and event publication registry; JPMS or Gradle/Maven multi-module builds for harder boundaries. Keep each module's internals package-private where possible.
- **.NET:** one project per module with `internal` types, plus NetArchTest or ArchUnitNET for rules.
- **TypeScript:** folder-per-module with an `index.ts` public API; dependency-cruiser, eslint-plugin-boundaries or Nx tags to forbid deep imports and cycles.
- **Kotlin:** Gradle modules with `internal` visibility give boundaries enforced by the compiler.
- **Testing:** architecture tests are cheap and fast, so run them on every build. Spring Modulith's `@ApplicationModuleTest` tests a module in isolation.

### Related Patterns

- [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context): the language boundary that modules live inside.
- [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language): the source of module names.
- [Aggregates](05-aggregates.md#aggregates): often the core of a module.
- [Conceptual Contours](08-supple-design.md#conceptual-contours): the same cohesion thinking at the class level.
- [Cohesive Mechanisms](11-distillation.md#cohesive-mechanisms): technical mechanisms factored into their own modules.
- Decompose by Subdomain (Microservices Patterns) (see the `microservices-patterns` skill): when a module graduates to a service.

## Where Does This Logic Belong?

Use this table when reviewing a pull request. Read down the "Signals" column and stop at the first match.

| Home | Signals | Example | Smell if misplaced |
|---|---|---|---|
| **Entity** (aggregate root or member) | The rule is about one object's own state and lifecycle, and it guards that object's invariants | `backlogItem.commitTo(sprint)` checks status and product match; `cargo.specifyNewRoute(spec)` | Application service sets fields and checks status itself |
| **Value Object** | A calculation, comparison or validation over descriptive data, with no identity and no side effects | `money.plus(other)`, `businessPriority.priority(totals)`, `dateRange.overlaps(other)` | Static `MoneyUtils.add(BigDecimal, String, ...)` |
| **Domain Service** | A domain operation spanning several objects, or needing a domain-facing port, that no single object should own; stateless | `AuthenticationService.authenticate(...)`, `RoutingService.fetchRoutesFor(spec)`, `BusinessPriorityCalculator` | `user.authenticate()` reaching for tenants and encryption, or the logic inlined in a controller |
| **Application Service** | Use case orchestration: load, delegate, save; transactions; authorization; mapping commands and DTOs | `BacklogItemApplicationService.commitBacklogItemToSprint(cmd)` | Domain decisions (`if`s about business state) inside it |
| **Factory** | Creation is complex, needs invariants satisfied at birth, chooses among implementations, or builds from another context's data | `product.planBacklogItem(...)` creating a `BacklogItem`; reconstructing an aggregate from an ACL translation | Telescoping constructors, or application services assembling half-valid objects |
| **Specification** | A business predicate that is reused for validation, selection (queries) or building to order | `RouteSpecification.isSatisfiedBy(itinerary)`, "overdue invoice" | The same boolean expression repeated in services, queries and UI |

Two rules of thumb:

1. **Start at the top of the table and move down reluctantly.** Most logic belongs in entities and values. Services are for what's left over, and application services should feel almost boring.
2. **If you can't name it in the ubiquitous language, you haven't found its home yet.** `OrderHelper.process()` is a sign that a concept is still missing, so go back to [Making Implicit Concepts Explicit](08-supple-design.md#making-implicit-concepts-explicit).

See also [Factories](06-factories-and-repositories.md#factories) and [Specification](08-supple-design.md#specification) for those two homes in depth.

---

[← Back to Overview](00-overview.md)
