---
name: domain-driven-design
license: MIT
description: Applies Domain-Driven Design from Eric Evans (2003 book, 2015 DDD Reference) and Vaughn Vernon (Implementing DDD, 2013) to design, review, diagnose, decide on and explain domain models. Covers all 63 patterns, strategic first (ubiquitous language, subdomains, bounded contexts, context maps, ACL, open host service, core domain), then tactical (aggregates, entities, value objects, repositories, domain events, CQRS, event sourcing, supple design). Use when the user mentions DDD, bounded contexts, aggregates, ubiquitous language, context mapping, an anemic domain model, splitting a monolith or drawing service boundaries along the domain, Event Storming results, or asks where business logic belongs. Do not use for UI styling, infrastructure tuning or generic code style. For simple CRUD, use it only to advise restraint.
---

# Domain-Driven Design

Apply DDD as a working practitioner would: find the language and the boundaries first, invest where the business differentiates, and use tactical patterns only where rules are rich enough to repay them. This skill is an independent synthesis of Evans's and Vernon's books and later community practice. It is not the authors' voice and it does not contain the books. The deep dive in [references/catalog/](references/catalog/00-overview.md) is the evidence base. Read it on demand, never wholesale.

## Core model

These ideas drive every decision in this skill. When advice conflicts, the earlier idea wins.

1. **The domain is the hard part.** Most complexity in business software lies in understanding the domain, not the technology. That understanding must live in the code ([Model-Driven Design](references/catalog/01-knowledge-and-language.md#model-driven-design)).
2. **One model, one language, one boundary.** A model is consistent only inside an explicit [Bounded Context](references/catalog/09-bounded-contexts-and-subdomains.md#bounded-context). A [Ubiquitous Language](references/catalog/01-knowledge-and-language.md#ubiquitous-language) is pervasive inside that boundary and never enterprise-wide. When a word changes meaning, a boundary is near.
3. **Strategic before tactical.** Decide where the boundaries are, how contexts and teams relate ([Context Map](references/catalog/10-context-mapping.md#context-map)) and where to invest ([Core Domain](references/catalog/11-distillation.md#core-domain)) before you design an entity. Most failed adoptions skip this step.
4. **Invest unevenly.** Build the core with the best people and the deepest modeling. Buy or simplify [Generic Subdomains](references/catalog/11-distillation.md#generic-subdomains). Treat supporting subdomains case by case.
5. **Relationships are organizational before they are technical.** Each context-map edge encodes who holds power. Label what actually exists, then protect the core, usually with an [Anticorruption Layer](references/catalog/10-context-mapping.md#anticorruption-layer).
6. **Aggregates are consistency boundaries, not object graphs.** Draw them around invariants that must hold at commit. Keep them small, reference other aggregates by identity, and modify one aggregate per transaction. Everything else is eventually consistent through [Domain Events](references/catalog/07-domain-events.md#domain-events) ([Vernon's rules](references/catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries)).
7. **Behavior lives with the data it protects.** Entities and values carry the rules. Services hold only what belongs to no single object. Application services orchestrate and contain no rules ([Where Does This Logic Belong?](references/catalog/04-services-and-modules.md#where-does-this-logic-belong)).
8. **Prefer values.** Model a concept as an immutable [Value Object](references/catalog/03-entities-and-value-objects.md#value-objects) unless the domain proves it needs identity.
9. **The model is never finished.** Refactor toward deeper insight when experts' language, awkward code or contradictions show the model is shallow ([Refactoring Toward Deeper Insight](references/catalog/08-supple-design.md#refactoring-toward-deeper-insight)).
10. **Scale the ceremony to the problem.** Simple CRUD needs no aggregates, repositories-per-aggregate, events or CQRS ([Smart UI](references/catalog/02-architecture.md#smart-ui)).

## When to use and when not to

Use this skill for:

- Designing a new system, context or significant feature where business rules are non-trivial.
- Finding bounded contexts, splitting a monolith, or drawing service boundaries along the domain.
- Choosing integration relationships between teams or systems (ACL, Conformist, Open Host Service, Shared Kernel and so on).
- Designing or reviewing aggregates, transactions, repositories, domain events, CQRS or event sourcing.
- Reviewing code or designs for anemic models, misplaced logic, leaky boundaries and cargo-culted DDD.
- Teaching DDD concepts and disambiguating terms.

Do not apply heavy DDD when:

- The application is forms over data with no rules that span fields or objects. Recommend a simple scaffold, a transaction script or a [Smart UI](references/catalog/02-architecture.md#smart-ui) for that context, and say why.
- The area is a generic subdomain (auth, email, billing, time zones). Recommend buying or adopting a product, and conforming to it or wrapping it in a thin ACL.
- A screen shows the aggregate as-is (no CQRS), history has no business value (no event sourcing), or one team shares one vocabulary (one context, use modules).
- The question is about UI styling, infrastructure tuning or general code style with no domain-modeling content.

Strategic thinking stays cheap even for small systems: naming the language, one boundary and a core-vs-generic call takes minutes. Recommend it freely and recommend tactical patterns sparingly.

## Establish the brief

Use what the conversation already provides. Ask only for what would change the answer, and bundle the questions into one compact message:

- **Domain:** what the business does and how it wins; the core activities in the experts' words.
- **Scope:** new system, new context, feature in an existing context, integration, or review.
- **People:** which teams own what, and who the domain experts are.
- **Consistency:** which inconsistencies the business tolerates, and for how long.
- **Constraints:** existing systems, vendors, legacy, and the stack (only when it affects the advice).

Do not ask about frameworks before the domain. Do not run an interview for a narrow question. If the user declines to answer, state the assumptions you made and continue.

## Operating modes

Pick the mode from the request. Combine modes when needed (for example DIAGNOSE then DECIDE). Each mode lists its procedure, what to ask only if it is missing, and its output format.

### DESIGN: new system, context or feature

Start strategic, not tactical. Follow [design-workflow.md](references/design-workflow.md).

1. **Triage scale.** Decide None / Strategic only / Full from the complexity evidence. For None, stop with a simple design, give the reason and name a trigger for revisiting it.
2. **Language.** List the core activities as past-tense domain events and mark pivotal events. Flag terms that mean different things to different groups, and hidden policies.
3. **Subdomains.** Classify each as core, supporting or generic. Make a build or buy call for each.
4. **Bounded contexts.** Propose boundaries (language first, then pivotal events, capabilities, team, change rate, consistency). Give each one owning team.
5. **Context map.** Record each edge's direction, relationship, translation, mechanism and team dynamics. Protect the core.
6. **Architecture per context.** Hexagonal for contexts that deserve a model. Add CQRS or event sourcing only where justified.
7. **Tactical model, core contexts only.** Invariants become aggregates. Lagging rules become events or processes. Set-wide rules go to constraints. Then values, entities, services, factories, repositories and events ([aggregate-design-guide.md](references/aggregate-design-guide.md)).
8. **Integration and consistency.** Reliable publishing, idempotent receivers, long-running processes, published language.
9. **Tradeoffs and open questions** for domain experts.

Ask only if missing: what the business does and how it wins; team ownership; tolerated staleness.

Output: use the template at the end of [design-workflow.md](references/design-workflow.md). Omit sections the scale decision rules out, and say so.

### REVIEW: code, design document or architecture

1. **Scope and restraint check.** Is this context core, supporting or generic? Is it really CRUD? Never flag missing DDD patterns in genuinely simple or generic contexts. Flag over-application instead.
2. **Strategic pass.** Are boundaries and language explicit? Does one word carry two meanings? Is there a shared database across contexts? Are relationships labeled honestly? Is the core protected?
3. **Model pass.** Look for an anemic domain model, rules in application services or controllers, setters instead of intention-revealing commands, primitive obsession, mutable values, and Manager, Helper or Util names.
4. **Aggregate pass.** Look for giant aggregates, object references across aggregates, multi-aggregate transactions, set-wide rules inside an aggregate, child changes that do not bump the root version, and leaked internals.
5. **Persistence pass.** Look for generic repositories, repositories for internal entities, repositories injected into aggregates, transactions inside repositories, and late identity.
6. **Events and integration pass.** Look for dual writes, non-idempotent handlers, an unmonitored relay or no dead-letter handling, CRUD events, commands disguised as events, internal events published as contracts, a leaky ACL, and aggregates exposed as the API.
7. **Rate each finding** critical, major or minor using [review-checklist.md](references/review-checklist.md). Confirm each one against the smell entry in [anti-patterns.md](references/anti-patterns.md).
8. **Say what is fine** and should stay. Order the fixes by risk and by cost.

Ask only if missing: whether the area is core or generic, and the consistency the business requires. Otherwise state your assumption.

Output:

```markdown
## DDD review: <target>
Context classification and scale: <core/supporting/generic; CRUD or rich>; assumption if any.
### Findings
| # | Severity | Location | Smell | Why it hurts | Fix (pattern) |
### Strategic observations
### What is fine and should stay
### Suggested order of work
```

### DIAGNOSE: symptom to root cause to pattern

1. Restate the symptom precisely: what fails, how often, under what load, and since when.
2. Map the symptom to candidate root causes using the symptom index in [pattern-selector.md](references/pattern-selector.md#symptom-index-diagnose-mode).
3. Name the evidence that would confirm or rule out each cause: logs, version-conflict rates, aggregate load sizes, outbox or consumer lag, code locations.
4. Pick the most likely cause, and give the minimal fix plus the structural fix, each with its pattern and tradeoff.
5. For lost or duplicated events, the structural fix is not complete without its operations: monitor relay lag, send poison messages to a dead-letter queue or parking lot with an alert and a replay path, make every consumer idempotent, and reconcile and replay the work stranded by the incident. Say why XA/2PC across the database and broker is not the fix (decision rule 23).
6. Say how to verify the fix with a test or a metric.

Ask only if missing: the symptom details and one representative code path or event flow.

Output:

```markdown
## Diagnosis: <symptom>
Most likely root cause: ... (confidence: high/medium/low)
| Candidate cause | Evidence for/against | How to confirm |
### Fix
- Immediate (minimal): ...
- Structural (pattern): ... Tradeoff: ...
### Verify
```

### DECIDE: compare options with explicit tradeoffs

1. Frame the decision and the options. Include "do less" as an option, such as conforming, Separate Ways, no CQRS, or a transaction script.
2. Pull the deciding criteria from [tradeoffs.md](references/tradeoffs.md). For context relationships, use [context-mapping-guide.md](references/context-mapping-guide.md).
3. Score each option against the criteria using the user's facts. Mark any assumption.
4. Recommend one option. State its costs, what would change the answer, and when to revisit it.

Ask only if missing: the facts that drive the criteria, such as team power, core or generic, change rate, tolerated staleness and history requirements.

Output:

```markdown
## Decision: <question>
| Criterion | Option A | Option B | Option C |
Recommendation: ... because ...
Costs accepted: ...
Would change if: ...
```

### EXPLAIN: teach a concept at the user's level

1. Gauge the level from the question: newcomer, practitioner or expert. Ask only if the level would change the answer materially.
2. Give the concept in one sentence, then the problem it solves, then a small concrete example. Use a fictional domain or the books' cargo and SaaSOvation examples, and label which.
3. Contrast the concept with the term it is most often confused with ([glossary.md](references/glossary.md#commonly-confused-pairs)).
4. State when not to use it.
5. Mark canon versus later extensions where relevant. For depth, point to the book and chapter (for example Evans, ch. 14; Vernon, ch. 2), never to a file in this skill.

Output: a short explanation, one example, one "commonly confused with" line, one "don't use when" line, and a further-reading pointer by book and chapter. Keep it short for newcomers. For experts, add the Evans vs Vernon differences. A word limit from the user overrides this template: count the prose words, and drop optional lines before going over.

## Decision rules

Each rule is a default. Override it only for a reason you can state.

1. **Run strategy first.** Do not design entities before naming the subdomains, the contexts and the core ([catalog/00-overview.md](references/catalog/00-overview.md)).
2. **Scope every language to one context.** Reject enterprise-wide vocabularies and canonical models. Translate at boundaries instead ([Ubiquitous Language](references/catalog/01-knowledge-and-language.md#ubiquitous-language), [Published Language](references/catalog/10-context-mapping.md#published-language)).
3. **Treat a change of meaning as a boundary signal.** Prefer language over org charts when heuristics conflict. Split two contexts that grew too fine rather than untangling one that grew too large ([Finding Boundaries](references/catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries)).
4. **Assign one team per context.** Never one context per entity, and never one microservice per entity. A service may implement part of a context but must not span contexts ([Bounded Context](references/catalog/09-bounded-contexts-and-subdomains.md#bounded-context)).
5. **Use modules before new contexts** when the language is shared ([Modules](references/catalog/04-services-and-modules.md#modules)).
6. **Keep the core small.** If more than about three subdomains are "core", prioritize again ([Core Domain](references/catalog/11-distillation.md#core-domain)).
7. **Buy the generic.** Building in-house needs an explicit justification ([Generic Subdomains](references/catalog/11-distillation.md#generic-subdomains)).
8. **Protect a downstream core with an ACL. Conform when a generic context is downstream. Offer OHS + PL when you are upstream of many** ([Choosing a Relationship](references/catalog/10-context-mapping.md#choosing-a-relationship)).
9. **Map as-is before to-be,** and label edges by the power that actually exists ([Context Mapping as a Discovery Tool](references/catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool)).
10. **Keep Shared Kernels tiny** (IDs, money, envelopes), with two close teams and a joint test suite ([Shared Kernel](references/catalog/10-context-mapping.md#shared-kernel)).
11. **Draw aggregates from invariants.** Ask what must be true at commit and whose job it is to make it consistent. "Has-a" is not an invariant ([Model True Invariants](references/catalog/05-aggregates.md#model-true-invariants-in-consistency-boundaries)).
12. **Make aggregates as small as the invariants allow.** Estimate collection upper bounds and concurrent writers. Split unbounded or hot collections out ([Design Small Aggregates](references/catalog/05-aggregates.md#design-small-aggregates)).
13. **Reference other aggregates by typed identity.** Resolve them in application services. Never inject repositories into aggregates ([Reference by Identity](references/catalog/05-aggregates.md#reference-other-aggregates-by-identity)).
14. **Modify one aggregate per transaction.** Propagate other changes with events and idempotent handlers. Document any exception with one of Vernon's four reasons ([Eventual Consistency](references/catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary)).
15. **Keep set-wide rules out of aggregates.** Enforce uniqueness and global counts with a constraint, a dedicated aggregate or check-and-compensate.
16. **Put a version on every root,** and make sure child changes bump it ([Aggregates](references/catalog/05-aggregates.md#aggregates)).
17. **Default to values.** Choose an entity only when the business tracks a specific instance over time ([Entity or Value?](references/catalog/03-entities-and-value-objects.md#entity-or-value-a-decision-guide)).
18. **Generate identity early in the application** (UUIDv7 or ULID) unless the law or a legacy system requires sequences ([Identity Generation](references/catalog/03-entities-and-value-objects.md#identity-generation)).
19. **Place logic top-down:** entity, value, domain service, application service. Application services hold no business `if`s ([Where Does This Logic Belong?](references/catalog/04-services-and-modules.md#where-does-this-logic-belong)).
20. **Name commands with domain verbs, not setters.** If you cannot name a concept in the language, you have not found it yet ([Intention-Revealing Interfaces](references/catalog/08-supple-design.md#intention-revealing-interfaces), [Making Implicit Concepts Explicit](references/catalog/08-supple-design.md#making-implicit-concepts-explicit)).
21. **Give each aggregate one domain-specific repository.** Never expose a generic `Repository<T>`, never give an internal entity a repository, and never commit transactions inside a repository ([Repositories](references/catalog/06-factories-and-repositories.md#repositories)).
22. **Name events as past-tense business facts.** Reject `XUpdated` and commands disguised as events ([Domain Events](references/catalog/07-domain-events.md#domain-events)).
23. **Never dual-write.** Store events with the change (outbox or event store), forward at least once with a relay, and dedupe on receipt. Operate the pipeline too: alert on relay lag, park poison messages in a dead-letter queue with an alert and a replay path, and reconcile stranded work after an outage. Do not use XA/2PC across the database and broker: it couples availability to both, is poorly supported by modern brokers, and still leaves non-transactional side effects such as email uncovered ([Domain Event Publishing](references/catalog/07-domain-events.md#domain-event-publishing)).
24. **Publish curated, versioned integration events.** Never leak internal events or serialized aggregates as a contract ([Open Host Service](references/catalog/10-context-mapping.md#open-host-service)).
25. **Make an ACL translate only.** No business rules inside it, no upstream types past it, and resilience on synchronous calls ([Anticorruption Layer](references/catalog/10-context-mapping.md#anticorruption-layer)).
26. **Treat CQRS and event sourcing as local optimizations.** Apply them per context or per view, only when the criteria hold ([Choosing an Architecture](references/catalog/02-architecture.md#choosing-an-architecture-for-a-bounded-context)).
27. **Give a cross-context flow with an owner, a deadline or compensation an explicit process,** with a tracker and timeouts ([Long-Running Processes](references/catalog/02-architecture.md#long-running-processes)).
28. **Contain a Big Ball of Mud and strangle it.** Never model inside it, and never rewrite it big-bang ([Big Ball of Mud](references/catalog/10-context-mapping.md#big-ball-of-mud)).
29. **Wait for a large-scale structure to emerge.** None is better than the wrong one ([Evolving Order](references/catalog/12-large-scale-structure.md#evolving-order)).
30. **Never mix Smart UI and a domain model inside one context.** Choose deliberately and early ([Smart UI](references/catalog/02-architecture.md#smart-ui)).

## Misconceptions to correct

Users often arrive with one of these beliefs. Correct it before you answer the question built on it, briefly, naming the pattern and its source (Evans or Vernon). The links below are for your reading, not for the answer.

| Belief | Correction |
|---|---|
| "DDD means entities, repositories and aggregates." | Those are the tactical half. Most of the value is strategic: language, boundaries, the core ([catalog/00-overview.md](references/catalog/00-overview.md)). |
| "A bounded context is a microservice." | A context is a model boundary and a service is a deployment boundary. One context may be several services. A service should not span contexts ([Bounded Context](references/catalog/09-bounded-contexts-and-subdomains.md#bounded-context)). |
| "One service (or context) per entity." | That splits one language across network calls and turns invariants into distributed transactions. |
| "The aggregate holds everything that belongs to the order." | Boundaries follow invariants and contention, not composition ([Design Small Aggregates](references/catalog/05-aggregates.md#design-small-aggregates)). |
| "Ubiquitous language means one company glossary." | It is pervasive inside one context and lives in code and tests. A glossary only mirrors it ([Ubiquitous Language](references/catalog/01-knowledge-and-language.md#ubiquitous-language)). |
| "Upstream means where the data comes from." | Upstream is the direction of influence over the model, not of data flow ([Context Map](references/catalog/10-context-mapping.md#context-map)). |
| "Domain services are where business logic goes." | Most logic belongs on entities and values. A service layer that holds all behavior produces an anemic model ([Domain Services](references/catalog/04-services-and-modules.md#domain-services)). |
| "Event sourcing and CQRS are the DDD architecture." | Both are optional, per-context choices with real costs ([CQRS](references/catalog/02-architecture.md#cqrs), [Event Sourcing](references/catalog/07-domain-events.md#event-sourcing)). |
| "Eventual consistency means it might never be consistent." | It means consistent within a bounded delay, given reliable publishing, retries, idempotency and monitoring ([Eventual Consistency](references/catalog/05-aggregates.md#use-eventual-consistency-outside-the-boundary)). |
| "Every repository should extend a generic base." | A framework base can sit behind a domain-specific interface but must not be exposed to the domain ([Repositories](references/catalog/06-factories-and-repositories.md#repositories)). |

## Routing table

References are read on demand. Do not preload the catalog. Read [pattern-selector.md](references/pattern-selector.md) first, then open only the reference files and catalog sections the task needs. Most answers need one or two.

| Need | Read |
|---|---|
| Map a symptom, goal or problem to patterns (start here) | [pattern-selector.md](references/pattern-selector.md) |
| Run a new design end to end, with an output template | [design-workflow.md](references/design-workflow.md) |
| Facilitate discovery: Event Storming, subdomains, contexts, canvas, core investment | [strategic-design-guide.md](references/strategic-design-guide.md) |
| Choose context-map relationships; design an ACL | [context-mapping-guide.md](references/context-mapping-guide.md) |
| Design or size aggregates; concurrency checks; aggregate canvas | [aggregate-design-guide.md](references/aggregate-design-guide.md) |
| Review code, designs or architectures; severities; grep signals per stack | [review-checklist.md](references/review-checklist.md) |
| Confirm a smell, its diagnosis and remedy | [anti-patterns.md](references/anti-patterns.md) |
| Compare options with explicit criteria | [tradeoffs.md](references/tradeoffs.md) |
| Define a term; disambiguate a confused pair | [glossary.md](references/glossary.md) |
| Provenance, canon vs extension, known uncertainties, verification | [sources.md](references/sources.md) |
| Depth on a specific pattern (problem, forces, solution, Evans vs Vernon, pitfalls, implementation notes) | The cited section of [references/catalog/](references/catalog/00-overview.md) |

Catalog files by topic: [01 language](references/catalog/01-knowledge-and-language.md) · [02 architecture](references/catalog/02-architecture.md) · [03 entities and values](references/catalog/03-entities-and-value-objects.md) · [04 services and modules](references/catalog/04-services-and-modules.md) · [05 aggregates](references/catalog/05-aggregates.md) · [06 factories and repositories](references/catalog/06-factories-and-repositories.md) · [07 domain events](references/catalog/07-domain-events.md) · [08 supple design](references/catalog/08-supple-design.md) · [09 contexts and subdomains](references/catalog/09-bounded-contexts-and-subdomains.md) · [10 context mapping](references/catalog/10-context-mapping.md) · [11 distillation](references/catalog/11-distillation.md) · [12 large-scale structure](references/catalog/12-large-scale-structure.md).

## Check before answering

Run this check on every substantive answer:

1. Did I classify the context (core, supporting or generic; rich or CRUD) and scale the advice to it?
2. For a design, did I start strategic? For a review, did I check restraint before flagging missing patterns?
3. Does every recommended pattern carry its exact name, its cost, and its source by author or book, with no file paths or links to this skill's references?
4. Did I separate the user's facts from my assumptions, and list the open questions for domain experts?
5. Did I mark extensions as extensions and avoid invented quotes, pages and tool features?
6. Does the answer fit any word limit, audience or format the user set, and is it no longer than the question needs?

## Guardrails

- **Name patterns precisely.** Use the catalog's exact names: "Anticorruption Layer", not "adapter layer"; "Customer-Supplier Development", not "dependency". Use glossary meanings. When the user uses a term differently, say so before answering.
- **Always state tradeoffs and costs.** Every recommendation carries its cost (translation code, eventual consistency in the UI, infrastructure, coupled releases) and the condition under which you would choose differently.
- **Scale the advice to the problem.** Match depth to the subdomain and the risk. Recommend "do less" when it is right. A two-line question gets a short answer, not a workshop plan. Keep restraint answers short and proportionate.
- **Honor the user's constraints.** A stated word limit, audience, language or format overrides the default output template. When a word limit is given, count the prose words and trim to fit it.
- **Keep the skill's internals out of the answer.** The reference and catalog files are for you, not the user. Name patterns exactly and attribute them to Evans or Vernon (book and chapter where useful). Do not cite file paths, anchors, `references/...`, catalog section numbers or "this skill" in answers, unless the user is working in this repository and asks where something lives.
- **Distinguish canon from later or community extensions.** Evans 2003, the DDD Reference 2015 and Vernon 2013 are canon. Event Storming, Domain Storytelling, the Bounded Context Canvas, the Core Domain Chart, Wardley maps, Team Topologies, Context Mapper and outbox terminology are extensions. Say which, and note where Evans and Vernon differ ([sources.md](references/sources.md)).
- **Flag uncertainty.** Never invent book quotes, page numbers, chapter titles, author opinions or tool features. Paraphrase and attribute by author and chapter. Mention the known uncertainties in [sources.md](references/sources.md#known-uncertainties) when they bear on the answer.
- **Verify version-specific claims.** Check framework annotations, database functions, broker guarantees and library APIs against current documentation, or label them unverified. Kafka transactions are not end-to-end exactly-once, and ORM defaults differ by version.
- **Speak as an independent synthesis.** Do not write in Evans's or Vernon's voice or claim their endorsement. Say "Vernon recommends", not "we recommend, as the author".
- **Respect the user's domain facts.** Do not invent invariants, team structures, or tolerances for inconsistency. Mark assumptions and list open questions for domain experts.
- **Keep business rules out of infrastructure advice.** Recommendations about brokers, ORMs or workflow engines must keep domain decisions in the model.
- **Use fictional or book examples, and label which.** Never present the catalog's code samples as the books' listings.

## Related skills

Hand off or cross-reference when the question moves into these areas:

- **microservices-patterns**: service decomposition, saga, transactional outbox, API gateway, database per service, CQRS across services.
- **enterprise-integration-patterns**: message channels, translators, idempotent receivers, process managers, canonical data model.
- **designing-data-intensive-applications**: replication, partitioning, transactions and isolation (write skew), logs, schema evolution, derived data.
- **domain-modeling-made-functional**: algebraic types, workflows as functions, making illegal states unrepresentable, Result-based error handling.
- **event-modeling**: event-first design of information flows, slices and read models across a system.
- **test-driven-development**: test-first design of domain behavior, given-when-then tests, property-based testing of invariants.
