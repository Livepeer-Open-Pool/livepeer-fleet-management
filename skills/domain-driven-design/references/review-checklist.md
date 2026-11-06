# Review Checklist

Use this file in REVIEW mode to audit code, a design document or model, or an architecture and its context map. Work top to bottom: scope first, then the checklist that matches the artifact, then the detection signals for the stack, then report with the template at the end. Each finding maps to a smell in [anti-patterns.md](anti-patterns.md) and to the catalog pattern that justifies the fix. Those links are for you: in the report, name the smell and the pattern with its source (Evans or Vernon), not the file.

## Severity levels

| Severity | Meaning | Typical examples |
|---|---|---|
| **critical** | An invariant or data-integrity risk, or a Core Domain shaped by a foreign model. Fix before shipping or before the next design step. | Two aggregates in one transaction to keep a true invariant; dual write that loses events; non-idempotent handler on at-least-once delivery; core context conforming to a vendor schema; child change that does not bump the root version |
| **major** | Coupling or cost that will compound with every feature. Plan the fix. | Anemic model in the core; giant aggregate; object references across aggregates; generic repository; leaky ACL; shared database across contexts |
| **minor** | Clarity, naming or local hygiene. Fix opportunistically. | `*Manager` names; CRUD-style event names in an internal context; stale module names; missing typed IDs in a supporting context |

Severity depends on where the code sits. An anemic model in the [Core Domain](catalog/11-distillation.md#core-domain) is major; the same shape in a reference-data screen is not a finding at all. Always state the subdomain classification next to the severity.

## Step 0: scope and restraint check

Do this before listing any finding.

- [ ] Identify the bounded context under review and its subdomain type (core, supporting, generic). If unknown, ask once; otherwise state your assumption. See [Subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains).
- [ ] Ask: are there real invariants, rules or lifecycle behavior here, or is it forms over data? If it is genuinely CRUD, the right design is [Smart UI](catalog/02-architecture.md#smart-ui), a transaction script or a framework scaffold. Do **not** flag missing aggregates, value objects, repositories, events or hexagonal ports.
- [ ] Flag the reverse instead: tactical ceremony on CRUD (see [Tactical patterns on CRUD](anti-patterns.md#tactical-patterns-on-crud)), severity minor to major depending on maintenance cost.
- [ ] Note which concerns are out of scope (generic subdomains bought from vendors, legacy mud) so findings concentrate where investment matters.

**Restraint rule:** never flag the absence of a DDD pattern in a genuinely simple CRUD context or a generic subdomain that is bought, wrapped or conformed to. Recommend a pattern only when you can name the invariant, the language conflict or the integration risk it addresses.

## 1. Code review checklist

### 1.1 Model and language

| ID | Check | Severity | Pattern |
|---|---|---|---|
| C1 | Domain classes expose intention-revealing commands (`commitTo(sprint)`), not public setters; rules live in entities and values, not in services | major (core) | [Model-Driven Design](catalog/01-knowledge-and-language.md#model-driven-design), [Intention-Revealing Interfaces](catalog/08-supple-design.md#intention-revealing-interfaces) |
| C2 | Class, method, event, module and test names match the terms domain experts use; one term per concept (no `Route`/`Path`/`Itinerary` synonyms) | major | [Ubiquitous Language](catalog/01-knowledge-and-language.md#ubiquitous-language) |
| C3 | No `*Manager`, `*Helper`, `*Util`, `*Processor` classes in the domain package | minor | [Domain Services](catalog/04-services-and-modules.md#domain-services) |
| C4 | Magic numbers, thresholds and long `if` chains on business state are named policies or specifications | major | [Making Implicit Concepts Explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit), [Specification](catalog/08-supple-design.md#specification) |
| C5 | A glossary or wiki is not the only place the language lives; tests read as domain sentences | major | [Ubiquitous Language](catalog/01-knowledge-and-language.md#ubiquitous-language) |
| C6 | Modules are named for domain concepts, not technical layers only; names are current | minor | [Modules](catalog/04-services-and-modules.md#modules) |
| C7 | Same word with two meanings inside one codebase is split into contexts, not patched with flags | major | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |

### 1.2 Entities, values and identity

| ID | Check | Severity | Pattern |
|---|---|---|---|
| C8 | Entity equality uses identity only; no structural equality (`data class`, `record`, `#[derive(PartialEq)]`) on entities | major | [Entities](catalog/03-entities-and-value-objects.md#entities) |
| C9 | Identity exists before persistence when events or collections need it (no `@GeneratedValue` domain IDs, no `id: null` in creation events) | major | [Identity Generation](catalog/03-entities-and-value-objects.md#identity-generation) |
| C10 | IDs are typed values (`ProductId`), not bare `String`/`Long`/`Uuid` | minor (major in core) | [Value Objects](catalog/03-entities-and-value-objects.md#value-objects) |
| C11 | Value objects are immutable, self-validating, compared by value; no setters, no shared mutable instances | major | [Value Objects](catalog/03-entities-and-value-objects.md#value-objects) |
| C12 | Money is not `double`/`float`; amount and currency travel together | critical (financial) | [Value Objects](catalog/03-entities-and-value-objects.md#value-objects) |
| C13 | Value objects do not hold references to entities; value methods take values, not entities | minor | [Value Objects](catalog/03-entities-and-value-objects.md#value-objects) |
| C14 | Enumerated statuses are enums or sealed types with behavior; persisted by name, never ordinal; business-maintained lists are data | major (ordinal) | [Standard Types](catalog/03-entities-and-value-objects.md#standard-types) |

### 1.3 Aggregates and transactions

| ID | Check | Severity | Pattern |
|---|---|---|---|
| C15 | Each aggregate names its true invariants; every member takes part in one | major | [Model True Invariants in Consistency Boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries) |
| C16 | No unbounded child collections (comments, readings, history, posts) inside an aggregate | major | [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates) |
| C17 | References to other aggregates are typed IDs, not object references or ORM associations | major | [Reference Other Aggregates by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity) |
| C18 | One use case modifies one aggregate instance per transaction, or the exception cites one of Vernon's four reasons | critical if hiding a missed invariant, else major | [Use Eventual Consistency Outside the Boundary](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary) |
| C19 | Root has a version; changing an internal entity bumps it (JPA `OPTIMISTIC_FORCE_INCREMENT` or touch a root field) | critical | [Aggregates](catalog/05-aggregates.md#aggregates) |
| C20 | Getters return copies, read-only views or values; clients cannot mutate internals past the root | major | [Aggregates](catalog/05-aggregates.md#aggregates) |
| C21 | Set-wide rules (uniqueness, global counts) are enforced by a constraint, a dedicated aggregate or compensation, not by growing an aggregate | major | [Model True Invariants in Consistency Boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries) |
| C22 | Aggregates are not split below a true invariant (a "small" aggregate that forces two-aggregate transactions) | major | [Design Small Aggregates](catalog/05-aggregates.md#design-small-aggregates) |
| C23 | Factories produce valid aggregates atomically; public all-args constructors do not bypass them; factory methods do not modify the parent | major | [Factories](catalog/06-factories-and-repositories.md#factories) |
| C24 | Reconstitution does not run creation rules or republish creation events | major | [Factories](catalog/06-factories-and-repositories.md#factories) |

### 1.4 Services and layers

| ID | Check | Severity | Pattern |
|---|---|---|---|
| C25 | Application services only load, delegate, save, and own transactions and security; no business `if`s | major | [Application Services](catalog/04-services-and-modules.md#application-services) |
| C26 | Application services do not call other application services | minor | [Application Services](catalog/04-services-and-modules.md#application-services) |
| C27 | Domain services are stateless, named in the language, typed in domain terms, and do not own transactions | minor | [Domain Services](catalog/04-services-and-modules.md#domain-services) |
| C28 | Domain package imports no ORM, web, broker or HTTP-client types | major | [Hexagonal Architecture](catalog/02-architecture.md#hexagonal-architecture) |
| C29 | Controllers and listeners contain no business rules; REST and message adapters drive the same application service | major | [Hexagonal Architecture](catalog/02-architecture.md#hexagonal-architecture) |
| C30 | Aggregates or ORM entities are not serialized directly as API responses | major | [Open Host Service](catalog/10-context-mapping.md#open-host-service) |
| C31 | Ports exist where there is variation or a boundary, not one interface per method with a single `Impl` forever | minor | [Hexagonal Architecture](catalog/02-architecture.md#hexagonal-architecture) |

### 1.5 Repositories and persistence

| ID | Check | Severity | Pattern |
|---|---|---|---|
| C32 | One repository per aggregate root, with a domain-specific interface; no `Repository<T, ID>` or `CrudRepository` exposed to the domain | major | [Repositories](catalog/06-factories-and-repositories.md#repositories) |
| C33 | No repository for internal entities (`TaskRepository` beside `BacklogItem`) | critical | [Repositories](catalog/06-factories-and-repositories.md#repositories) |
| C34 | Repositories never begin or commit transactions | major | [Repositories](catalog/06-factories-and-repositories.md#repositories) |
| C35 | Repositories are not injected into aggregates or entities (no service locator either) | major | [Reference Other Aggregates by Identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity) |
| C36 | Repository style matches the store (collection-oriented on ORM, persistence-oriented with explicit `save` on document or key-value stores); no missing `save` | critical (lost writes) | [Repositories](catalog/06-factories-and-repositories.md#repositories) |
| C37 | Dozens of screen-specific finders signal a missing read model | minor | [CQRS](catalog/02-architecture.md#cqrs) |

### 1.6 Events and integration

| ID | Check | Severity | Pattern |
|---|---|---|---|
| C38 | Events are past-tense business facts (`BacklogItemCommitted`), not `*Updated`/`*Created`/`*Deleted` row diffs | minor (internal), major (published) | [Domain Events](catalog/07-domain-events.md#domain-events) |
| C39 | No commands disguised as events (`SendWelcomeEmailEvent`) | minor | [Domain Events](catalog/07-domain-events.md#domain-events) |
| C40 | Events are stored atomically with the state change (outbox or event store) and forwarded by a relay; no broker send inside or after the DB transaction without one, and no XA/2PC across database and broker as the substitute | critical | [Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing) |
| C41 | Every consumer is idempotent (natural idempotence or processed-ID table in the same transaction) and tolerates reordering | critical | [Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing) |
| C42 | Local subscribers do not modify a second aggregate inside the publishing transaction | critical | [Domain Events](catalog/07-domain-events.md#domain-events) |
| C43 | Internal events are not the public contract; published events are versioned and curated | major | [Published Language](catalog/10-context-mapping.md#published-language) |
| C44 | ACL returns domain types only: no upstream DTOs, exceptions or status codes in the domain; no business rules in translators | major (critical in core) | [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) |
| C45 | Synchronous ACL calls have timeout, fallback or cache; message-based ACLs de-duplicate and discard stale updates | major | [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) |
| C46 | Event-sourced `when`/apply handlers are pure and total; no validation or side effects on replay | critical | [Event Sourcing](catalog/07-domain-events.md#event-sourcing) |
| C47 | Projections are idempotent and checkpoint in the same transaction as the view update; no business decisions in projections | major | [CQRS](catalog/02-architecture.md#cqrs) |
| C48 | Multi-step flows with an owner have explicit state, correlation, timeouts and a failure outcome | major | [Long-Running Processes](catalog/02-architecture.md#long-running-processes) |
| C49 | The event pipeline is operated: relay lag (age of the oldest unsent outbox row) and consumer lag are alerted; poison messages go to a dead-letter queue or parking lot after bounded retries, with an alert and a replay path; a reconciliation check finds stranded work (for example a paid order with no pick list) | major (critical when lost or stuck events cost money) | [Domain Event Publishing](catalog/07-domain-events.md#domain-event-publishing), [Unoperated event pipeline](anti-patterns.md#unoperated-event-pipeline) |

## 2. Design document and model review

| ID | Check | Severity | Pattern |
|---|---|---|---|
| D1 | The design starts strategic: subdomains classified, contexts named, map drawn, before entities and tables | major | [Subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains), [strategic-design-guide.md](strategic-design-guide.md) |
| D2 | Core Domain is named and small (one to three subdomains); not "everything is core" | major | [Core Domain](catalog/11-distillation.md#core-domain) |
| D3 | A Domain Vision Statement or Bounded Context Canvas exists for the core and states what is out of scope | minor | [Domain Vision Statement](catalog/11-distillation.md#domain-vision-statement) |
| D4 | Terms are defined per context; no enterprise-wide definitions of `Customer`, `Product`, `Order` | major | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |
| D5 | Each aggregate lists invariants, estimated collection sizes and concurrent writers; boundaries justified by invariants, not containment | major | [Aggregate Design Checklist](catalog/05-aggregates.md#aggregate-design-checklist), [aggregate-design-guide.md](aggregate-design-guide.md) |
| D6 | Rules tolerating delay are marked eventual, with the event, the handler and "whose job is it?" stated | major | [Use Eventual Consistency Outside the Boundary](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary) |
| D7 | UX states how eventual consistency appears to users (pending state, returned version) | minor | [CQRS](catalog/02-architecture.md#cqrs) |
| D8 | Build/buy decision recorded per subdomain; generic subdomains bought or adopted unless justified | major | [Generic Subdomains](catalog/11-distillation.md#generic-subdomains) |
| D9 | Architecture chosen per context and matched to the subdomain; CQRS and Event Sourcing justified per context or view | major | [Choosing an Architecture for a Bounded Context](catalog/02-architecture.md#choosing-an-architecture-for-a-bounded-context) |
| D10 | Domain experts took part (Event Storming, Domain Storytelling, Example Mapping); the model was not produced by developers alone | major | [Knowledge Crunching](catalog/01-knowledge-and-language.md#knowledge-crunching) |
| D11 | No up-front large-scale structure, framework or plug-in architecture before several real implementations exist | major | [Evolving Order](catalog/12-large-scale-structure.md#evolving-order) |
| D12 | Canon versus later practice is clear in the doc (e.g. Bounded Context Canvas, Event Storming, Core Domain Chart are community extensions) | minor | [sources.md](sources.md) |

## 3. Architecture and context map review

| ID | Check | Severity | Pattern |
|---|---|---|---|
| A1 | A context map exists, is dated, and shows the as-is state, not only the target | major | [Context Map](catalog/10-context-mapping.md#context-map), [Context Mapping as a Discovery Tool](catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool) |
| A2 | Every edge has U/D direction, a relationship pattern on each end, the translation and the owning teams | major | [Context Map](catalog/10-context-mapping.md#context-map) |
| A3 | Labels match reality: a "supplier" that ignores requests is relabeled Conformist or ACL | major | [Customer-Supplier Development](catalog/10-context-mapping.md#customer-supplier-development) |
| A4 | Core Domain is never Conformist to a vendor, ERP or legacy model; it sits behind an ACL | critical | [Conformist](catalog/10-context-mapping.md#conformist), [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) |
| A5 | No database schema or tables shared across contexts, and no service reading another's tables | major (critical if writes) | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |
| A6 | No "common domain model" library used by many services; any Shared Kernel is small, data-only, jointly owned and jointly tested | major | [Shared Kernel](catalog/10-context-mapping.md#shared-kernel) |
| A7 | Services do not split one model per entity (`ProductService`, `SprintService` for one language) | major | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |
| A8 | Upstreams with many consumers offer an Open Host Service with a versioned Published Language and a deprecation policy | major | [Open Host Service](catalog/10-context-mapping.md#open-host-service), [Published Language](catalog/10-context-mapping.md#published-language) |
| A9 | No enterprise-wide canonical schema forced on every context | major | [Published Language](catalog/10-context-mapping.md#published-language) |
| A10 | Legacy mud is bounded, integrated only through ACLs, and strangled incrementally; no new clean features built inside it | major | [Big Ball of Mud](catalog/10-context-mapping.md#big-ball-of-mud) |
| A11 | Partnerships have an exit date; permanent Partnership is reviewed as a possible single context | minor | [Partnership](catalog/10-context-mapping.md#partnership) |
| A12 | Separate Ways is not used for data that must be consistent (prices, consents, credit limits) | critical | [Separate Ways](catalog/10-context-mapping.md#separate-ways) |
| A13 | Boundaries are enforced in the build (ArchUnit, dependency-cruiser, import-linter, workspace crates), not by convention | major | [Modules](catalog/04-services-and-modules.md#modules) |
| A14 | Drawn edges are checked against runtime evidence (tracing graphs, DB grants, schema-registry consumers) | minor | [Context Mapping as a Discovery Tool](catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool) |
| A15 | Team ownership matches contexts: one team per context; no context needing two teams; no team owning a dozen nano-contexts | major | [Finding Boundaries](catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries) |

## 4. Detection signals

Run these from the repository root with ripgrep (`rg`). Use `-U` for multiline and `--pcre2` for lookarounds. Every hit is a lead, not a verdict: open the file and confirm against the checklist. Replace `domain` with the project's domain path.

### Any stack

| Signal | Command | Points to |
|---|---|---|
| Technical-jargon classes | `rg -n '\b(class\|struct\|type\|interface)\s+\w+(Manager\|Helper\|Utils?\|Processor\|Handler)\b' domain/` | C3 |
| CRUD event names | `rg -n '\b\w+(Updated\|Changed\|Modified\|Created\|Deleted\|Saved)(Event)?\b' --glob '**/*event*'` | C38 |
| Commands as events | `rg -n '\b(Send\|Create\|Update\|Process\|Notify\|Do)[A-Z]\w*Event\b'` | C39 |
| Synonym drift | `rg -n -i -c '\b(route\|path\|itinerary)\b' src/` (repeat per contested concept) | C2 |
| Language in docs only | glossary terms (`rg -o '^\*\*\w+\*\*' docs/glossary.md`) that return zero hits in `src/` | C5 |
| Unnamed policy | `rg -n '[*/]\s*1\.[0-9]+\b\|>\s*(30\|60\|90)\s*(days)?' domain/` | C4 |

### TypeScript and JavaScript

| Signal | Command | Points to |
|---|---|---|
| Setters on domain classes | `rg -n '^\s*(public\s+)?set\s*[A-Za-z]\w*\s*\(' src/domain` | C1 |
| Mutable public fields | `rg --pcre2 -n '^\s+(public\s+)?(?!readonly\|private\|#)[a-z]\w*\??\s*:' src/domain` | C1, C11 |
| Infrastructure in domain | `rg -n "from '(typeorm\|@prisma/client\|mongoose\|express\|@nestjs/[a-z]+\|kafkajs\|amqplib\|axios)'" src/domain` | C28 |
| Generic repository | `rg -n '(interface\|class)\s+\w*Repository<\w+' ; rg -n 'extends Repository<' src` | C32 |
| Money as number | `rg -n '(amount\|price\|total\|balance\|fee)\s*\??:\s*number' src/domain` | C12 |
| Bare string IDs | `rg -n '\b\w+Id\s*\??:\s*string' src/domain` | C10 |
| Dual write | `rg -U -n '\$transaction[\s\S]{0,600}?\.(send\|publish\|produce)\(' src` | C40 |
| Root-to-root object reference | `rg -n ':\s*(Product\|Order\|Customer\|Sprint)\b' src/domain/<other-aggregate>` (substitute root names) | C17 |
| Aggregate returned by controller | `rg -n 'return\s+(await\s+)?this\.\w+Repository\.\w+\(' src/**/controllers` | C30 |
| Boundary tooling absent | `ls .dependency-cruiser.* 2>/dev/null; rg -n 'eslint-plugin-boundaries\|nx-enforce-module-boundaries' package.json .eslintrc*` | A13 |

### Rust

| Signal | Command | Points to |
|---|---|---|
| Public fields on domain structs | `rg -U -n 'pub struct \w+\s*\{[^}]*\bpub \w+\s*:' src/domain` | C1, C20 |
| Setters | `rg -n 'pub fn set_\w+\(&mut self' src/domain` | C1 |
| Structural equality on entities | `rg -U -n '#\[derive\([^)]*PartialEq[^)]*\)\]\s*pub struct (Order\|Cargo\|Product)\b'` (entity names) | C8 |
| Shared ownership across aggregates | `rg -n '(Rc\|Arc)<(RefCell\|Mutex\|RwLock)<[A-Z]\w*>>' src/domain` | C17 |
| Infrastructure in domain | `rg -n '^use (sqlx\|diesel\|sea_orm\|rdkafka\|lapin\|reqwest\|axum\|actix_web)' src/domain` | C28 |
| Generic repository trait | `rg -n 'trait \w*Repository<\|trait Repository\b' src` | C32 |
| Float money | `rg -n '(amount\|price\|total\|balance)\s*:\s*f(32\|64)' src` | C12 |
| Two writes in one transaction | `rg -U -n 'begin\(\)[\s\S]{0,800}?(save\|insert\|update)\w*\([\s\S]{0,400}?(save\|insert\|update)\w*\(' src` | C18 |
| Broker send inside transaction | `rg -U -n 'begin\(\)[\s\S]{0,800}?\.(send\|publish\|basic_publish)\(' src` | C40 |

### Java and Kotlin

| Signal | Command | Points to |
|---|---|---|
| Public setters and Lombok | `rg -n 'public void set[A-Z]\w*\(' --glob '**/domain/**'; rg -n '@(Data\|Setter)\b' --glob '**/domain/**'` | C1 |
| ORM associations between roots | `rg -n '@(ManyToOne\|OneToMany\|ManyToMany\|OneToOne)' --glob '**/domain/**'` then check the target is another root | C17 |
| Cascade into another root | `rg -n 'cascade\s*=\s*CascadeType\.ALL' --glob '**/domain/**'` | C17, C18 |
| Framework repository in domain | `rg -n 'extends (JpaRepository\|CrudRepository\|MongoRepository)<' --glob '**/domain/**'` | C32 |
| Generic repository | `rg -n 'interface \w*Repository<T\b\|class \w*Repository<T\b'` | C32 |
| Multiple saves per transaction | `rg -U -n '@Transactional[\s\S]{0,1200}?\.save\([\s\S]{0,600}?\.save\(' src/main` | C18 |
| Dual write | `rg -U -n '@Transactional[\s\S]{0,1500}?(kafkaTemplate\|rabbitTemplate\|streamBridge\|jmsTemplate)\.' src/main` | C40 |
| Transactions in repositories | `rg -n '@Transactional' --glob '**/*Repository*.{java,kt}'` | C34 |
| Injection into entities | `rg -l '@Entity' src \| xargs rg -n '@(Autowired\|Inject)\b'` | C35 |
| Root without version | `rg -l '@Entity' src \| xargs rg --files-without-match '@Version'` | C19 |
| Late identity | `rg -n '@GeneratedValue' --glob '**/domain/**'` | C9 |
| Entity as data class | `rg -n 'data class \w+\(\s*(val\|var) id\b' --glob '**/domain/**'` | C8 |
| Ordinal enums | `rg -n '@Enumerated(\(EnumType\.ORDINAL\))?\s*$'` | C14 |
| Float money | `rg -n '\b(double\|Double\|float\|Float)\s+(amount\|price\|total\|balance)'` | C12 |
| ArchUnit absent | `rg -l 'com.tngtech.archunit\|spring-modulith' build.gradle* pom.xml` returns nothing | A13 |

### Python

| Signal | Command | Points to |
|---|---|---|
| Mutable value objects | `rg -n '^@dataclass(\(\))?\s*$' domain/` (no `frozen=True`) | C11 |
| Behaviorless domain classes | `rg -U -n 'class \w+:\n(\s+\w+:\s*\w+.*\n)+\n' domain/` then check for methods | C1 |
| ORM models as the domain | `rg -n 'class \w+\((models\.Model\|Base\|DeclarativeBase)\)' domain/` | C28 |
| Relationships between roots | `rg -n 'relationship\(\|ForeignKey\(' domain/` | C17 |
| Commit inside repositories | `rg -n 'session\.commit\(\)\|\.commit\(\)' --glob '*repositor*'` | C34 |
| Generic repository | `rg -n 'class \w*Repository\(.*Generic\[' ` | C32 |
| Float money | `rg -n '(amount\|price\|total\|balance)\s*:\s*float'` | C12 |
| Dual write | `rg -U -n 'commit\(\)[\s\S]{0,300}?\.(send\|publish\|produce)\(' ` | C40 |
| Boundary tooling absent | `rg -n 'importlinter\|import-linter' pyproject.toml setup.cfg .importlinter` returns nothing | A13 |

### Go

| Signal | Command | Points to |
|---|---|---|
| Setters | `rg -n 'func \(\w+ \*\w+\) Set[A-Z]\w*\(' internal/domain` | C1 |
| Exported mutable fields | `rg -U -n 'type \w+ struct \{\n(\s+[A-Z]\w*\s+\S+.*\n)+' internal/domain` | C1, C20 |
| Pointer to another root | `rg -n '^\s+\w+\s+\*(Order\|Product\|Customer\|Sprint)\b' internal/domain` | C17 |
| Generic repository | `rg -n 'type \w*Repository\[T any\]\|type Repository\[' ` | C32 |
| Infrastructure in domain | `rg -n '"(database/sql\|gorm\.io/\w+\|github\.com/jackc/pgx\S*\|github\.com/segmentio/kafka-go\|net/http)"' internal/domain` | C28 |
| Float money | `rg -n '(Amount\|Price\|Total\|Balance)\s+float(32\|64)'` | C12 |
| Dual write | `rg -U -n 'tx\.Commit\(\)[\s\S]{0,400}?\.(WriteMessages\|Produce\|Publish)\(' ` | C40 |
| GORM associations across roots | `rg -n 'gorm:"[^"]*foreignKey' internal/domain` | C17 |

### Config, schemas and deployment

| Signal | Where and what | Points to |
|---|---|---|
| Shared database | `rg -n 'DATABASE_URL\|SPRING_DATASOURCE_URL\|DB_HOST\|DB_NAME' docker-compose*.y*ml k8s/ helm/`; two contexts with the same host and database name or the same credentials | A5 |
| Cross-context grants | migrations or SQL with `GRANT SELECT ON <other_schema>` | A5 |
| Entities as API | OpenAPI schema names identical to ORM entity names, or containing `version`, `passwordHash`, internal IDs; `rg -n 'operationId:\s*(update\|patch\|put)\w+' openapi*.y*ml` dominating the surface | C30, A8 |
| Unversioned published events | AsyncAPI or topic names without a version (`rg -n '\.v[0-9]+' asyncapi*.y*ml` returns nothing); event type names equal internal class names | C43 |
| No compatibility discipline | schema registry `compatibility: NONE` (`rg -n -i 'compatibility.*NONE'`) | C43, A8 |
| No outbox | no `outbox` table in migrations (`rg -n -i 'create table\s+\w*outbox' db/`), no Debezium `transforms.outbox`, yet code publishes to a broker | C40 |
| At-most-once consumers | `enable.auto.commit=true` with side effects in the handler | C41 |
| No dead-letter handling | consumer or queue config with no `x-dead-letter-exchange`, `deadLetterTargetArn`/`maxReceiveCount`, Kafka DLT or error topic, or Service Bus dead-letter settings; handlers that retry forever or log and drop | C49 |
| No relay-lag alert | an outbox table or relay exists but no metric or alert on unsent row age or count | C49 |
| Distributed transaction as the fix | `rg -n -i 'XAResource\|JtaTransactionManager\|atomikos\|narayana\|bitronix'` | C40 |
| Common model library | `rg -n 'common-domain\|shared-model\|domain-model\|core-entities' --glob '**/{build.gradle*,pom.xml,package.json,Cargo.toml,go.mod,pyproject.toml}'` across services | A6 |
| Missing boundary rules | no ArchUnit, dependency-cruiser, eslint-plugin-boundaries, import-linter, go-arch-lint or crate-level separation | A13 |
| Event store everywhere | event-sourcing framework wired into reference-data or settings contexts | D9 |

## 5. Review output template

```markdown
## DDD review: <system / PR / document>

**Scope:** <contexts reviewed> | **Subdomain type:** core / supporting / generic (stated or assumed)
**Restraint check:** <CRUD areas deliberately not flagged, and why>

### Findings

| # | Severity | Location | Smell | Why it hurts | Fix | Pattern |
|---|---|---|---|---|---|---|
| 1 | critical | `billing/InvoiceService.kt:42` | Multi-aggregate transaction | Two roots locked together; contention and a hidden invariant | Move the rule into one aggregate or publish `InvoiceIssued` and update `Account` in its own transaction | Use Eventual Consistency Outside the Boundary (Vernon, ch. 10) |
| 2 | major | ... | ... | ... | ... | ... |

### Strategic observations
- <context map, core domain, team ownership issues; or "none in scope">

### What is fine and should stay
- <deliberate choices that look like smells but are justified, e.g. Conformist reporting context>

### Suggested order of work
1. Critical findings (integrity first).
2. Major findings in the core domain.
3. Everything else, opportunistically.
```

Rules for the report:

- Order findings by severity, then by subdomain importance.
- Give each finding a concrete location and a concrete fix; name the smell from [anti-patterns.md](anti-patterns.md) when one exists.
- Name each pattern exactly and attribute it to its book. Do not put file paths, anchors or links to these references in the report; the user cannot open them.
- State the cost of each fix, not only the benefit. Use [tradeoffs.md](tradeoffs.md) when the fix is a judgment call.
- Do not invent rules the code does not show. If an invariant is unclear, ask the question instead of asserting a violation.
- Respect the restraint rule: a missing DDD pattern in genuinely simple CRUD or a bought generic subdomain is not a finding.
