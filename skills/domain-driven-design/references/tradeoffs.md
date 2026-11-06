# Tradeoffs

The recurring "it depends" decisions in DDD, resolved into explicit criteria. For each decision: the options, what each costs, and the deciding questions. Read the catalog anchor before you present a recommendation. In the answer, name the pattern and its source (Evans or Vernon), not the file, and always state the cost of the option you recommend.

Read the relevant section only. For the relationship choice in depth, see [context-mapping-guide.md](context-mapping-guide.md); for aggregate sizing, [aggregate-design-guide.md](aggregate-design-guide.md).

---

## 1. How much DDD? (Smart UI vs layered vs full model)

| Criterion | Smart UI / transaction script | Layered / simple hexagonal with a modest model | Full model-driven design |
|---|---|---|---|
| Rules spanning fields or objects | None or trivial | Some | Many, changing often |
| Subdomain class | Generic, short-lived supporting | Supporting | Core |
| Team modeling skill | Low is fine | Moderate | Needs Hands-On Modelers and access to experts |
| Integration with other contexts | Database or none | A few | Many, event-driven |
| Cost | Lowest now; no migration path later | Moderate | Highest; pays back over years |
| Main risk | Hits a complexity ceiling; must be rewritten, not refactored | Fat application services drift into anemia | Ceremony where rules are thin |

Decide: if a complexity trigger is foreseeable (rules will grow, other teams will integrate), avoid Smart UI because there is no gradual path from it ([catalog/02-architecture.md#smart-ui](catalog/02-architecture.md#smart-ui)). Never mix styles inside one context.

## 2. Transactional vs eventual consistency

| Ask | Points to transactional (same aggregate) | Points to eventual (separate aggregates + events) |
|---|---|---|
| What happens if the two disagree for five seconds? | Money lost, double booking, legal breach | Nothing visible, or a brief stale count |
| Whose job is it to make them consistent? | The user performing this action | Another user, or the system |
| How many writers touch each side concurrently? | Few | Many, on different schedules |
| Can both sides live in one store and partition? | Yes | Possibly not (different services or shards) |
| Is it a set-wide rule (uniqueness across all instances)? | Neither: use a constraint, a dedicated aggregate or check-and-compensate | |

Costs: transactional enlarges the aggregate and raises contention. Eventual needs reliable publishing, idempotent handlers, monitoring of lag and UI design for staleness ([catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary](catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary)).

Vernon's four accepted reasons to modify more than one aggregate per transaction: UI convenience creating several *new* aggregates with no shared invariant; no messaging or background mechanism available; mandated global transactions; query performance. Each is a tradeoff to document, not a free pass.

## 3. Aggregate size

| Factor | Keep inside | Split out |
|---|---|---|
| A true invariant ties it to the root | Yes | |
| Collection upper bound | Small, bounded, estimated | Unbounded or grows with time (comments, readings, history) |
| Concurrent writers on the same instance | Low | High (scans, telemetry, chat) |
| Load cost per command | Small | Loads thousands of children to change one |
| Changes for the same reason and at the same time | Yes | Different cadences or actors |

Rule: as small as the invariants allow, not as small as possible. Splitting below an invariant forces multi-aggregate transactions ([catalog/05-aggregates.md#design-small-aggregates](catalog/05-aggregates.md#design-small-aggregates)).

## 4. Entity vs value vs standard type

| Signal | Entity | Value Object | Standard Type |
|---|---|---|---|
| Business tracks this specific one over time | Yes | No | No |
| Identical attributes are interchangeable | No | Yes | Yes |
| Lifecycle (created, changed, archived) | Yes | Replaced wholesale | Fixed set |
| Safe to share and cache | Rarely | Always | Always |
| Members added at runtime by users | | | No (then data or Knowledge Level) |
| Cost | Identity scheme, repository, concurrency | Allocation, mapping effort | Deployment for every new member |

Default to a value; promote to an entity when the domain proves identity matters. The same concept can be an entity in one context and a value in another ([catalog/03-entities-and-value-objects.md#entity-or-value-a-decision-guide](catalog/03-entities-and-value-objects.md#entity-or-value-a-decision-guide)).

## 5. Identity generation

| Strategy | Choose when | Cost |
|---|---|---|
| Application-generated (UUIDv7, ULID) | Default; events need the ID before save; distributed or offline creation; event sourcing; idempotent commands | Larger keys; prefer time-ordered over v4 for index locality |
| Persistence-generated (sequence) | Gapless numbering required by law; short human numbers; legacy schema | Late availability (unless pre-fetched); round trip; coupling to one store |
| User-supplied | Human-chosen codes (usernames, SKUs) | Typos, renames: keep a separate immutable internal ID |
| From another context | The other context is the system of record (`Collaborator` from IAM `User`) | Synchronization by events; dependency |

Source: [catalog/03-entities-and-value-objects.md#identity-generation](catalog/03-entities-and-value-objects.md#identity-generation).

## 6. Object reference vs identity reference between aggregates

| | Object reference | Identity reference (default) |
|---|---|---|
| Convenience | Navigate `a.b().c()` | Look up in application/domain service |
| Boundary safety | Invites modifying two aggregates | Cannot modify through the reference |
| Loading | Eager loads or lazy proxies | Predictable |
| Distribution | Impossible across stores or services | Works anywhere |
| Read performance | Joins in the model | Use a read model or a query join instead |

Evans allowed references to other roots; Vernon recommends identity by default. Modern distributed practice follows Vernon ([catalog/05-aggregates.md#reference-other-aggregates-by-identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity)).

## 7. Domain service vs method on an entity or value

| Ask | Method on the object | Domain service |
|---|---|---|
| Is the rule about one object's own state? | Yes | |
| Does it need several aggregates or a domain-facing port? | | Yes |
| Would putting it on one object make it responsible for another's state? | | Yes (`FundsTransferService`) |
| Do experts name it as an activity? | | Yes (`RoutingService`) |
| Risk | God entity | Anemic model if every operation moves into services |

Start at the entity and move down reluctantly ([catalog/04-services-and-modules.md#where-does-this-logic-belong](catalog/04-services-and-modules.md#where-does-this-logic-belong)).

## 8. Repository style

| | Collection-oriented | Persistence-oriented | Event-sourced |
|---|---|---|---|
| Interface | `add`, `remove`, `xOfId` | `save`, `remove`, `xOfId` | load stream, append with expected version |
| Change tracking | Implicit (unit of work, dirty checking) | Explicit `save` after every change | Appended events |
| Natural stores | JPA/Hibernate, EF Core | Document, key-value, grids, JSON column | Event store |
| Risk | Hidden lazy loading; tracked changes surprise | Forgetting `save` | Schema evolution, projections required |

Match the store's natural semantics; do not fake one style on the other ([catalog/06-factories-and-repositories.md#repositories](catalog/06-factories-and-repositories.md#repositories)).

## 9. Persistence strategy for aggregates

| Concern | ORM | Document | Relational + JSON | Event sourcing | Key-value |
|---|---|---|---|---|---|
| Matches boundary | Partly | Yes | Yes | Yes | Yes |
| Ad hoc queries | Strong | Moderate | Moderate | Projections only | Weak |
| Outbox in same transaction | Yes | With transactions | Yes | Events are the outbox | Varies |
| Best for | SQL-heavy teams, reporting | Nested values, access by ID | Document semantics on Postgres/SQL Server | History-critical core | Small hot aggregates |

Source: [catalog/06-factories-and-repositories.md#persistence-strategies-for-aggregates](catalog/06-factories-and-repositories.md#persistence-strategies-for-aggregates).

## 10. CQRS: yes or no

| Use CQRS when | Skip it when |
|---|---|
| Screens combine several aggregates | The screen shows the aggregate as-is |
| Repositories accumulate screen-specific finders | A few finders suffice |
| Reads and writes scale very differently | Load is modest |
| Aggregates are event-sourced | State-based storage serves reads fine |

Costs: extra infrastructure, eventual consistency in the UI (design for it explicitly), idempotent projections with checkpoints. Middle ground: use-case-optimal queries in a repository, or a same-database view with no lag ([catalog/02-architecture.md#cqrs](catalog/02-architecture.md#cqrs)). Apply per context or per view, never as a house style.

## 11. Event sourcing: yes or no

| Choose event sourcing when | Choose state storage (optionally plus an event store/outbox) when |
|---|---|
| History, audit or temporal questions are business requirements | History is nice-to-have; audit via stored events suffices |
| Frequent concurrent edits benefit from semantic conflict checks | Conflicts are rare |
| Team commits to CQRS projections and event versioning | Team is new to both |
| Aggregate streams stay short (small aggregates, periodic close-the-books) | Long-lived, high-churn aggregates with unbounded streams |

Costs: upcasting and versioning forever, projections for every query, PII handling (crypto-shredding), learning curve. A per-aggregate or per-context choice, not system architecture ([catalog/07-domain-events.md#event-sourcing](catalog/07-domain-events.md#event-sourcing)).

## 12. Event payload: notification vs event-carried state transfer

| | Thin notification | Event-carried state transfer |
|---|---|---|
| Consumer | Calls back for details | Keeps a local replica |
| Coupling | Runtime (producer must be up) | Schema (payload shape) |
| Freshness | Current on callback | May be stale but available offline |
| Fit | Many diverse consumers, volatile producer model | Autonomy and availability matter; stable data |

Keep internal domain events as rich as the model needs; publish integration events deliberately shaped, versioned and only as rich as the relationship justifies ([catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design](catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design)).

## 13. Choreography vs orchestration (Long-Running Process)

| Prefer choreography (events, no coordinator) | Prefer a process manager / saga with a tracker |
|---|---|
| Simple fan-out; nobody needs to know when it completes | The flow has an owner and a goal |
| Few steps, no deadlines | Timeouts, retries, compensation required |
| Each reaction independent | "Where is this request now?" must be answerable |

Costs of orchestration: a coordinating component, risk of a god orchestrator holding participants' rules. Costs of choreography: untraceable chains ([catalog/02-architecture.md#long-running-processes](catalog/02-architecture.md#long-running-processes)).

## 14. Context relationship: Conformist vs ACL vs Separate Ways vs Customer-Supplier

| Deciding question | Answer leads to |
|---|---|
| Do we need much from the other context? | Barely → Separate Ways |
| Does upstream have a coherent model? | No → Big Ball of Mud boundary + ACL |
| Is there shared authority that will prioritize our needs? | Yes → Customer-Supplier + contract tests |
| Is our context core, or would the upstream model distort it? | Yes → ACL; No → Conformist |
| Is upstream churn high? | Yes → ACL absorbs churn in one place |
| Is upstream an adequate industry standard? | Conforming to a good Published Language is low-risk |

Costs: ACL = translation code, latency, a module to maintain; Conformist = your model limited to theirs and your change rate equals theirs; Separate Ways = duplicated capability and divergence risk; Customer-Supplier = negotiation overhead and dependence on management. Source: [catalog/10-context-mapping.md#choosing-a-relationship](catalog/10-context-mapping.md#choosing-a-relationship).

## 15. Shared Kernel vs Published Language vs duplication

| | Shared Kernel | Published Language | Duplicate (Separate Ways) |
|---|---|---|---|
| Teams | Two, close, talk daily | Many, any distance | Any |
| Content | Tiny: IDs, money, envelopes | Exchanged information, versioned schema | Small, stable, cheap to copy |
| Cost | Coupled releases, joint veto, growth pressure | Governance, compatibility discipline | Divergence |
| Failure mode | "Common" library used by twelve services | Enterprise canonical model | Divergent data that should be consistent |

Sources: [catalog/10-context-mapping.md#shared-kernel](catalog/10-context-mapping.md#shared-kernel), [catalog/10-context-mapping.md#published-language](catalog/10-context-mapping.md#published-language).

## 16. Bounded context vs module vs microservice

| | Module | Bounded context | Microservice |
|---|---|---|---|
| Boundary type | Organization within one model | Language and model boundary | Deployment boundary |
| Same term, same meaning across it? | Yes | No guarantee; translate | Should not span contexts |
| Cost to create | Lowest | Translation, integration | Network, ops, distributed consistency |
| Rule | Prefer modules to break up a cohesive model | One team per context | A service never spans contexts; a context may be several services |

A modular monolith with enforced module boundaries captures most of the benefit at a fraction of the cost and keeps extraction possible ([catalog/04-services-and-modules.md#modules](catalog/04-services-and-modules.md#modules), [catalog/09-bounded-contexts-and-subdomains.md#bounded-context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context)).

## 17. Build vs buy (distillation)

| Subdomain | Default | Exception |
|---|---|---|
| Core | Build in-house with the best people | Never outsource the knowledge that differentiates |
| Supporting | Build simply, or outsource with a test-suite contract | Buy if a product fits without distorting your model |
| Generic | Buy, adopt open source, published model, outsource | Build only minimal, never more general than needed |

Re-plot periodically: capabilities drift toward commodity (Wardley mapping, an extension). Source: [catalog/11-distillation.md#distillation-as-strategy](catalog/11-distillation.md#distillation-as-strategy).

## 18. Specification: object, predicate function, or read model

| | Specification object (Evans) | Plain predicate function | Read-model query (CQRS) |
|---|---|---|---|
| Validation | Yes | Yes | No |
| Selection at scale | Via double dispatch or expression tree | No SQL translation | Yes |
| Build to order (contract for generators) | Yes | Yes | No |
| Cost | Class hierarchy, twin in-memory/SQL versions to keep in sync | Minimal | Separate infrastructure |

Source: [catalog/08-supple-design.md#specification](catalog/08-supple-design.md#specification).

## 19. Knowledge Level vs hardcoded rules vs rules engine

| | Hardcoded | Knowledge Level | Rules engine |
|---|---|---|---|
| Change without release | No | Parameters and associations | Arbitrary rules |
| Testability | High | High if typed and validated on write | Low unless disciplined |
| Fits | Rules change every few years | Business reconfigures known concepts | Rarely the right default |

Source: [catalog/12-large-scale-structure.md#knowledge-level](catalog/12-large-scale-structure.md#knowledge-level).
