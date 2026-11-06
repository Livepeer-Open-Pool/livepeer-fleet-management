# Design Workflow

A step-by-step procedure for applying DDD to a new system or a significant new feature. It runs **strategic first, tactical last**, which is Vernon's ordering and the one the catalog recommends ([catalog/00-overview.md](catalog/00-overview.md)). Most failed DDD adoptions do the tactical work and skip the strategic work.

Scale every phase to the problem. A two-week feature inside an existing, well-mapped context starts at Phase 5. A CRUD admin tool stops at Phase 0.

| Phase | Question | Output | Typical effort |
|---|---|---|---|
| 0 Triage | Is DDD warranted here, and how much? | Scale decision | Minutes |
| 1 Language | What does the business actually do and say? | Event timeline, glossary seeds, hotspots | Hours to days |
| 2 Subdomains | Which parts matter most? | Core / supporting / generic table, build-buy | Hours |
| 3 Contexts | Where does one model stop? | Bounded contexts with owners | Hours to days |
| 4 Context map | How do contexts and teams relate? | As-is and to-be map with edge records | Hours |
| 5 Architecture | What does each context need? | Per-context architecture choice | Minutes per context |
| 6 Tactical model | What are the invariants and the units of consistency? | Aggregates, values, services, events | Days per core context |
| 7 Integration | How do changes propagate reliably? | Events, publishing, processes, contracts | Days |
| 8 Validate | Does the model survive real scenarios? | Scenario walkthroughs, tests, fitness functions | Continuous |
| 9 Evolve | What did we learn? | Refactorings toward deeper insight | Continuous |

---

## Phase 0: Triage and scale

1. Classify the work: new system, new context, feature inside an existing context, or integration.
2. Ask the complexity questions. Any "yes" justifies some DDD; mostly "no" means stop at a simple design.
   - Do rules span several fields or objects ("total may not exceed the approved limit")?
   - Do domain experts use vocabulary developers do not understand, or words that mean different things to different groups?
   - Do several teams or external systems touch this area?
   - Is this where the business competes?
   - Will the rules change often or be tuned by the business?
3. Decide the scale:
   - **None:** CRUD or reporting with no real rules. Use [Smart UI](catalog/02-architecture.md#smart-ui) or a transaction script; one context; no aggregates, events or CQRS. Record the decision and a complexity trigger for revisiting it.
   - **Strategic only:** generic or supporting area. Name the context, its language and its relationships; buy or keep the implementation simple.
   - **Full:** core domain with rich rules. Run every phase.
4. Ask the user only for what is truly missing: the domain's core activities, who the experts are, team ownership, and which inconsistencies the business tolerates. Do not ask about technology first.

## Phase 1: Discover the language (Knowledge Crunching)

1. Collect concrete scenarios from domain experts, not managers describing the ideal process ([catalog/01-knowledge-and-language.md#knowledge-crunching](catalog/01-knowledge-and-language.md#knowledge-crunching)).
2. Build a timeline of past-tense domain events (Big Picture Event Storming is the default format; Domain Storytelling suits hesitant experts or one scenario). These formats are later community extensions, not canon ([catalog/01-knowledge-and-language.md#collaborative-modeling-techniques](catalog/01-knowledge-and-language.md#collaborative-modeling-techniques)).
3. Mark **pivotal events** (where actors, vocabulary and rules change) and **hotspots** (conflicts, questions, pain).
4. Write down every term whose meaning differs between groups. Each one is a candidate boundary ([catalog/01-knowledge-and-language.md#ubiquitous-language](catalog/01-knowledge-and-language.md#ubiquitous-language)).
5. Name hidden policies: magic numbers, "whenever X then Y", comments that explain why ([catalog/08-supple-design.md#making-implicit-concepts-explicit](catalog/08-supple-design.md#making-implicit-concepts-explicit)).
6. Draft a one-page [Domain Vision Statement](catalog/11-distillation.md#domain-vision-statement) once the core is plausible. Revise it as insight changes.

Facilitation detail: [strategic-design-guide.md](strategic-design-guide.md).

## Phase 2: Subdomains and investment

1. List business capabilities as subdomains in the problem space ([catalog/09-bounded-contexts-and-subdomains.md#subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains)).
2. Classify each one:

| Type | Test | Investment |
|---|---|---|
| Core | Why customers choose us; competitors cannot buy it | Best people, deep modeling, build in-house |
| Supporting | Business-specific, necessary, not differentiating | Build simply or outsource |
| Generic | Every business needs it | Buy, adopt open source, outsource ([catalog/11-distillation.md#generic-subdomains](catalog/11-distillation.md#generic-subdomains)) |

3. If more than about three subdomains are "core", prioritize again ([catalog/11-distillation.md#core-domain](catalog/11-distillation.md#core-domain)).
4. Record build/buy for each generic subdomain before anyone writes code for it.

## Phase 3: Bounded contexts

1. Propose boundaries using the heuristics in priority order: language change, pivotal events, business capabilities, team ownership, rate of change, consistency needs ([catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries](catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries)).
2. Aim for one subdomain per context on new work. Around legacy and packaged systems, draw the context around what exists (one ERP is one context covering many subdomains).
3. Assign exactly one owning team per context. A context that needs two teams is probably two contexts.
4. Test each boundary: inside it, does every term have one meaning? Can it be stale relative to its neighbors for seconds or minutes without harm?
5. Do not split below a cohesive language. Use [Modules](catalog/04-services-and-modules.md#modules) inside a context; a context per entity is an anti-pattern ([anti-patterns.md](anti-patterns.md)).
6. Fill a Bounded Context Canvas per context (extension; template in [strategic-design-guide.md](strategic-design-guide.md)).

## Phase 4: Context map

1. Map the **as-is** terrain first, including undocumented integrations, shared databases and people who translate in spreadsheets ([catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool](catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool)).
2. For each edge record direction (U/D), relationship pattern, translation, mechanism, and team dynamics ([catalog/10-context-mapping.md#context-map](catalog/10-context-mapping.md#context-map)).
3. Choose relationships from team power, coupling tolerance and change rate ([context-mapping-guide.md](context-mapping-guide.md)). Default protections: ACL where the core is downstream; Conformist where a generic context is downstream; OHS + Published Language where your context is upstream of many.
4. Draw the **to-be** map. The difference between the two maps is the strategic roadmap.
5. Label honestly. A supplier that ignores your requests makes the edge Conformist or ACL, whatever the org chart says.

## Phase 5: Architecture per context

Choose per context, not per enterprise ([catalog/02-architecture.md#choosing-an-architecture-for-a-bounded-context](catalog/02-architecture.md#choosing-an-architecture-for-a-bounded-context)):

| Context profile | Start with | Add only when needed |
|---|---|---|
| Simple, short-lived, no integration | Smart UI / scaffold | Rewrite if complexity grows |
| Moderate domain, team new to DDD | Layered with dependency inversion | Hexagonal as channels multiply |
| Core domain, several channels | Hexagonal | CQRS for divergent reads; events for integration |
| History is a business requirement | Hexagonal + CQRS + Event Sourcing | Snapshots only after measuring |
| Multi-step cross-context flows | Long-Running Processes | Workflow engine for many or long processes |

## Phase 6: Tactical model (core and rich supporting contexts only)

Work from invariants outward. Full procedure: [aggregate-design-guide.md](aggregate-design-guide.md).

1. **List invariants** in the ubiquitous language. For each ask: must it be true at commit, or can it lag? Whose job is it to make it consistent ([catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries](catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries))?
2. **Draw aggregates** around true invariants only. Default to root plus value objects ([catalog/05-aggregates.md#design-small-aggregates](catalog/05-aggregates.md#design-small-aggregates)). Estimate collection upper bounds and concurrent writers.
3. **Reference other aggregates by typed identity** ([catalog/05-aggregates.md#reference-other-aggregates-by-identity](catalog/05-aggregates.md#reference-other-aggregates-by-identity)).
4. **Push set-wide rules** (uniqueness, global counts) to constraints, a dedicated aggregate, or check-and-compensate.
5. **Classify the remaining concepts**: entity, value (default), or standard type ([catalog/03-entities-and-value-objects.md#entity-or-value-a-decision-guide](catalog/03-entities-and-value-objects.md#entity-or-value-a-decision-guide)). Choose identity generation (early, application-generated by default) ([catalog/03-entities-and-value-objects.md#identity-generation](catalog/03-entities-and-value-objects.md#identity-generation)).
6. **Place behavior** top-down: entity, value, domain service, application service, factory, specification ([catalog/04-services-and-modules.md#where-does-this-logic-belong](catalog/04-services-and-modules.md#where-does-this-logic-belong)). Name commands with domain verbs, not setters.
7. **Name domain events** in the past tense for every state change other aggregates or contexts care about ([catalog/07-domain-events.md#domain-events](catalog/07-domain-events.md#domain-events)).
8. **Define factories** for complex or parent-scoped creation, and **one repository per aggregate** with intention-revealing finders ([catalog/06-factories-and-repositories.md#factories](catalog/06-factories-and-repositories.md#factories), [catalog/06-factories-and-repositories.md#repositories](catalog/06-factories-and-repositories.md#repositories)).
9. **Define application services** per use case: load, call domain behavior, save one aggregate, own transaction and authorization ([catalog/04-services-and-modules.md#application-services](catalog/04-services-and-modules.md#application-services)).
10. **Organize modules** by domain concept, named in the language ([catalog/04-services-and-modules.md#modules](catalog/04-services-and-modules.md#modules)).

## Phase 7: Integration and consistency

1. For each cross-aggregate rule, choose: domain event + idempotent handler, or a [Long-Running Process](catalog/02-architecture.md#long-running-processes) when the flow has an owner, deadlines or compensation.
2. Publish reliably: store events atomically with the aggregate change (outbox or event store), forward out of band, at-least-once ([catalog/07-domain-events.md#domain-event-publishing](catalog/07-domain-events.md#domain-event-publishing)).
3. Make every receiver idempotent; discard stale updates by occurrence time or version.
4. Operate the pipeline: alert on relay and consumer lag, move poison messages to a dead-letter queue or parking lot with an alert and a replay path, and keep a reconciliation check for stranded work. Do not use XA/2PC across the database and broker instead of an outbox.
5. Separate internal domain events from published integration events; publish a versioned [Published Language](catalog/10-context-mapping.md#published-language).
6. Choose notification vs event-carried state transfer per edge ([catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design](catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design)).
6. Design the UI for eventual consistency: return the new version, show pending state, or wait on the projection.

## Phase 8: Validate

1. Walk two or three real scenarios end to end through the model, aloud, in the ubiquitous language. Awkward sentences reveal awkward models.
2. Turn each scenario into a test named in the language (given-when-then).
3. Add concurrency tests: load the same aggregate twice, save both, expect a version conflict.
4. Add architecture tests: domain imports no infrastructure; no cross-context imports except published contracts; no repository for non-root types.
5. Run the [review-checklist.md](review-checklist.md) against the design.

## Phase 9: Evolve

Treat awkward code, new expert vocabulary, contradictions and clustered bugs as signals for [Refactoring Toward Deeper Insight](catalog/08-supple-design.md#refactoring-toward-deeper-insight). Revisit subdomain classification and the context map at least yearly or after reorganizations. Adopt large-scale structure only when it emerges ([catalog/12-large-scale-structure.md#evolving-order](catalog/12-large-scale-structure.md#evolving-order)).

---

## Worked mini-example: construction equipment rental (fictional)

**Brief.** A regional company rents excavators, lifts and generators to contractors. It wins on availability: it promises a machine at a site on a date and keeps that promise more often than competitors, using utilization-based pricing. Four teams.

**Phase 0.** Rules span objects (a unit cannot be double-booked; maintenance blocks availability), vocabulary differs across groups, several teams. Full DDD for the core; strategic only elsewhere.

**Phase 1.** Pivotal events: `QuoteAccepted`, `ReservationConfirmed`, `UnitDispatched`, `UnitReturned`, `InspectionFailed`. Language clash: "unit" means a serial-numbered machine to the yard and a billable rental line to finance; "reservation" means a promise of a *class* of machine (sales) versus a specific machine (dispatch).

**Phase 2.**

| Subdomain | Type | Decision |
|---|---|---|
| Availability and reservations | Core | Build, best people |
| Pricing (utilization-based rates) | Core | Build |
| Fleet maintenance | Supporting | Build simply |
| Invoicing and payments | Generic | Buy (billing SaaS) |
| Identity and access | Generic | Buy (OIDC provider) |

**Phase 3.** Contexts: Reservations (class-level promises and specific-unit assignment), Pricing, Fleet (units, maintenance, inspections), Billing (vendor), Identity (vendor). "Unit" in Fleet is an entity with a serial number; in Billing it is a line item value.

**Phase 4.**

```
Identity (vendor) [U: OHS] ──▶ [D: Conformist] Fleet, Pricing ; [D: ACL] Reservations
Fleet [U: OHS/PL events]   ──▶ [D: ACL] Reservations      (UnitOutOfService, UnitReturned)
Pricing ◀── Partnership ──▶ Reservations                  (rates still being discovered)
Reservations [U: PL events] ──▶ [D: ACL] Billing adapter  (RentalStarted, RentalEnded)
```

**Phase 5.** Reservations: hexagonal + CQRS (availability calendar read model). Pricing: hexagonal. Fleet: layered. Billing: vendor behind an adapter.

**Phase 6 (Reservations).**

| Candidate rule | True invariant at commit? | Consequence |
|---|---|---|
| A unit is never assigned to overlapping rentals | Yes | `UnitSchedule` aggregate per unit owns its assignments |
| Reservations for a class never exceed the class's available count per day (with an overbooking policy) | Yes, per class and day | `ClassDayAvailability` aggregate holds capacity and holds |
| Out-of-service units are removed from availability | No, minutes of lag tolerated | Fleet event `UnitOutOfService` → handler updates availability |
| Customer's credit limit covers the reservation | Billing's job, not ours | Checked by a process before confirmation |

Aggregates: `Reservation` (root; `ReservationId`, `CustomerId`, `EquipmentClass`, `RentalPeriod` value, status), `ClassDayAvailability`, `UnitSchedule`. Values: `RentalPeriod`, `SiteAddress`, `Money`. Standard type: `ReservationStatus`. Policy made explicit: `OverbookingPolicy`. Events: `ReservationRequested`, `ReservationConfirmed`, `UnitAssigned`.

**Phase 7.** `ConfirmReservation` is a long-running process: hold capacity on `ClassDayAvailability`, request a credit check from Billing, confirm or release on timeout. Events leave through an outbox; handlers are idempotent by event ID.

---

## Output template

Use this structure for a DESIGN answer. Omit sections the scale decision rules out, and say so.

```markdown
## Scale decision
<None | Strategic only | Full> because <complexity evidence>. Revisit when <trigger>.

## Domain and language
- Core activities / pivotal events: ...
- Terms with conflicting meanings (candidate boundaries): ...
- Hidden policies made explicit: ...
- Domain vision (2-4 sentences): ...

## Subdomains
| Subdomain | Core/Supporting/Generic | Build/Buy | Rationale |

## Bounded contexts
| Context | Subdomain(s) | Owning team | Key terms (meaning here) |

## Context map
| Upstream | Downstream | Relationship (U side / D side) | Translation | Mechanism | Team dynamics |
As-is vs to-be differences: ...

## Architecture per context
| Context | Style | Why | Add later if |

## Core model (per core context)
- Invariants (true at commit) -> aggregate: ...
- Rules allowed to lag -> event / process: ...
- Set-wide rules -> constraint / dedicated aggregate: ...
- Aggregates (root, contents, references by ID, size estimate): ...
- Values / standard types / identity strategy: ...
- Domain services, factories, repositories (one per aggregate): ...
- Domain events (past tense): ...

## Integration and consistency
- Publishing (outbox/event store), idempotency, ordering, versioning: ...
- Operations (relay-lag alerts, dead letters and replay, reconciliation): ...
- Long-running processes (states, timeouts, compensation): ...

## Tradeoffs and risks
| Decision | Benefit | Cost | Revisit when |

## Open questions for domain experts
...
```
