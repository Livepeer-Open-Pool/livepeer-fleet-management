# Strategic Design Guide

A facilitated procedure that runs from subdomain discovery through bounded contexts and the context map to core domain investment. Use it in DESIGN mode before any tactical work, and in DECIDE mode when the question is "where do the boundaries go?" or "where do we spend our best people?".

Canon versus extensions: the patterns (Bounded Context, Subdomains, Context Map, Core Domain, Generic Subdomains, Domain Vision Statement, Highlighted Core, Segregated Core, Abstract Core) come from Evans and Vernon. The workshop formats (Event Storming, Domain Storytelling, Example Mapping, Bounded Context Canvas) and the visual tools (Core Domain Chart, Wardley maps, Team Topologies, Context Mapper) are later community extensions. Say so when you recommend them. See [sources.md](sources.md).

## Contents

- [When to run this, and when not to](#when-to-run-this-and-when-not-to)
- [Preconditions and inputs](#preconditions-and-inputs)
- [Step 0: Assess the terrain](#step-0-assess-the-terrain)
- [Step 1: Discover the domain (Big Picture Event Storming)](#step-1-discover-the-domain-big-picture-event-storming)
- [Step 2: Classify subdomains](#step-2-classify-subdomains)
- [Step 3: Draw candidate bounded contexts](#step-3-draw-candidate-bounded-contexts)
- [Step 4: Map the contexts, as-is then to-be](#step-4-map-the-contexts-as-is-then-to-be)
- [Step 5: Decide core domain investment](#step-5-decide-core-domain-investment)
- [Outputs checklist](#outputs-checklist)
- [Failure modes](#failure-modes)
- [Worked mini-example: a veterinary clinic chain](#worked-mini-example-a-veterinary-clinic-chain)

## When to run this, and when not to

| Situation | Run | Scale |
|---|---|---|
| Greenfield product with several business capabilities | Full procedure | 2-5 days of workshops spread over 2-3 weeks |
| Monolith decomposition or microservices planning | Full procedure, with heavy as-is mapping | Same, plus code and runtime evidence |
| New feature inside an existing, well-mapped context | Skip to tactical design; reread the context's canvas | 0 |
| Re-org or team split | Steps 3-4 only | Half a day |
| Annual strategy review | Steps 2 and 5 only (re-classify, re-plot) | Half a day |
| Small internal tool, CRUD admin app, one team, one vocabulary | **Do not run it.** Declare one context; consider [Smart UI](catalog/02-architecture.md#smart-ui) or transaction scripts | 15 minutes to write that decision down |

Restraint rule: a system that one team can hold in its head, with one vocabulary and no differentiating rules, is one bounded context. Inventing more contexts adds translation and integration cost with no benefit ([Bounded Context pitfalls](catalog/09-bounded-contexts-and-subdomains.md#bounded-context)). Strategic design is also wasted if it changes nothing about staffing, build/buy or boundaries ([Subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains)).

## Preconditions and inputs

Do not start without these. Ask the user only for what is genuinely missing.

| Need | Why | If missing |
|---|---|---|
| Domain experts who do the work, not only managers describing the ideal process | Tacit knowledge and real vocabulary ([Knowledge Crunching](catalog/01-knowledge-and-language.md#knowledge-crunching)) | Stop. Flag that output will be a developer guess |
| Developers who will build it ([Hands-On Modelers](catalog/01-knowledge-and-language.md#hands-on-modelers)) | Models made by people who will not implement them drift | Insist on at least one implementer per likely context |
| A business sponsor who can rank differentiation | Core vs. supporting is a business judgment | Classify provisionally and mark it unconfirmed |
| Existing systems inventory (for brownfield) | As-is map needs real edges | Gather from runtime telemetry and code before Step 4 |
| Team structure (current and planned) | Contexts and teams must align (Conway's Law) | Ask; it decides relationship patterns |
| A facilitator who is not the most senior architect | Keeps the room from deferring to one voice | Rotate facilitation |

## Step 0: Assess the terrain

Evans's chapter 17 recommends taking stock before setting strategy ([Bringing the Strategy Together](catalog/12-large-scale-structure.md#bringing-the-strategy-together)). Answer each question in one or two lines.

1. Can you draw a context map today? Is it consistent, or do two people draw different maps?
2. Does a usable ubiquitous language exist, and is it in the code or only in documents?
3. Is the core domain identified? Is there a domain vision statement?
4. Does the technology support model-driven design (can the domain be isolated from frameworks)?
5. Do the developers have the skills, and do they care about the domain?
6. Where are the domain experts, and how much of their time can you get?

Interpretation:

- Answers 1-3 all "no": expect the full procedure.
- Answer 4 "no": fix architecture isolation first, or accept transaction scripts outside the core.
- Answer 5 or 6 "no": scale ambition down. A model nobody can sustain becomes Smart UI code in a sophisticated architecture, which is the worst of both ([Smart UI](catalog/02-architecture.md#smart-ui)).

## Step 1: Discover the domain (Big Picture Event Storming)

Extension, not canon ([Event Storming](catalog/01-knowledge-and-language.md#event-storming)). It is the fastest common way to surface the language and candidate boundaries with a large group.

Room: experts, developers, product, someone from operations or support. 8-15 people. Long wall of paper, orange stickies for events, pink for hotspots, small yellow for actors, large pink or lilac for external systems.

| Phase | Timebox | Facilitator instruction | Output |
|---|---|---|---|
| 1. Chaotic exploration | 30-45 min | "Write things that happen in this business, past tense, one per sticky. Everyone at once. No discussion yet." | 100-300 events |
| 2. Enforce the timeline | 45-60 min | "Order them left to right. Remove duplicates by agreeing a single name." Every naming argument is language work; capture it | Linear(ish) narrative |
| 3. Pivotal events | 20 min | "Which events change the phase of the story: after this, different people, rules or words apply?" Mark with a vertical line | Phases, first boundary candidates |
| 4. Hotspots | Continuous, review 20 min | "Put pink stickies on conflicts, questions, pain, things nobody owns." Do not resolve them now | Risk and ambiguity list |
| 5. Actors and external systems | 30 min | "Who or what causes each event? Which systems are involved?" | Ownership and integration points |
| 6. Candidate boundaries | 30-45 min | "Where does the vocabulary change? Where does ownership change?" Draw loose outlines | 3-8 candidate contexts |
| 7. Debrief | 15 min | "What surprised you? Which hotspot scares you most?" | Prioritized open questions |

Facilitation rules:

- Use the experts' words on the stickies. Developers' terms (`CustomerRecord`, `ProcessData`) are a smell.
- When two names compete ("Appointment Booked" vs. "Visit Scheduled"), ask whether they are one event. Two legitimate meanings often mark a boundary.
- Do not draw aggregates or tables in the Big Picture session. That is Design Level work.
- Photograph the wall; transcribe events into a text list the same day.

Alternatives and follow-ups:

| Technique (all extensions) | Use when | Output |
|---|---|---|
| [Domain Storytelling](catalog/01-knowledge-and-language.md#domain-storytelling) | Experts are uncomfortable with abstraction; one concrete scenario matters; as-is vs. to-be comparison | Work objects (concept candidates), activity verbs (operation candidates) |
| Event Storming, Process Level | One process needs its policies and commands made explicit | Commands, policies ("whenever X, then Y"), read models |
| [Example Mapping](catalog/01-knowledge-and-language.md#example-mapping) | One user story needs rules and acceptance tests | Rules, examples, open questions |
| [Bounded Context Canvas](catalog/01-knowledge-and-language.md#bounded-context-canvas) | Recording each candidate context after the Big Picture | One page per context |

Domain Storytelling procedure for a hesitant expert: pick one concrete case ("last Tuesday's emergency visit"), have the expert narrate it sentence by sentence, draw actor -> activity -> work object with numbered steps, then replay it aloud and ask "what would be different if...?". Each work object is a candidate concept; each verb is a candidate operation.

See [Choosing among them](catalog/01-knowledge-and-language.md#choosing-among-them).

## Step 2: Classify subdomains

Subdomains live in the problem space and are discovered; bounded contexts live in the solution space and are designed ([Subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains)). Classify before drawing contexts.

| Type | Test | Investment | Sourcing | Typical architecture |
|---|---|---|---|---|
| **Core** | Why the business wins; competitors cannot buy it; complex rules experts argue about | Best people, deepest modeling, continual [Refactoring Toward Deeper Insight](catalog/08-supple-design.md#refactoring-toward-deeper-insight) | Build in-house. Never outsource | Hexagonal; CQRS/events where needed |
| **Supporting** | Business-specific and necessary, but not differentiating | Solid generalists, lighter modeling | Build, or outsource with contract tests | Layered or simple hexagonal |
| **Generic** | Every business needs it; well-solved elsewhere | Integrators, not modelers | Buy, adopt open source, or use a published model ([Generic Subdomains](catalog/11-distillation.md#generic-subdomains)) | Off-the-shelf behind an ACL, or Smart UI |

Classification checks:

- More than three core subdomains means you have not prioritized ([Core Domain](catalog/11-distillation.md#core-domain)).
- "Generic" is relative to this business: billing is core for a payments company.
- A generic subdomain with high model complexity is a strong buy signal.
- Record a review date. Classifications drift toward commodity over time.

Optional visual tools (extensions): the Core Domain Chart (business differentiation vs. model complexity) and Wardley maps (evolution axis). Core Domain Chart labels vary by source; use the axes, not a memorized quadrant vocabulary.

## Step 3: Draw candidate bounded contexts

Apply the heuristics from [Finding Boundaries](catalog/09-bounded-contexts-and-subdomains.md#finding-boundaries) in priority order. Where they agree, draw the line with confidence. Where they conflict, prefer language.

| Priority | Heuristic | Question to ask | Evidence |
|---|---|---|---|
| 1 | **Language** | Does a term change meaning here? ("For us, a client is...") | Competing names on stickies; experts correcting each other |
| 2 | **Pivotal events** | After this event, do actors, rules and vocabulary change? | Vertical lines from Step 1 |
| 3 | **Business capabilities** | What does the organization do here, independent of org chart? | Capability list (verb-noun) |
| 4 | **Team ownership** | Can one team own this? Does it need two? | Current and planned teams |
| 5 | **Rate of change** | Does this part change weekly while that part changes yearly? | Version-control change coupling for brownfield |
| 6 | **Consistency needs** | Must these be transactionally consistent? What if stale for a minute? | Expert answers, not assumptions |

Sizing rules:

- A context holds everything its ubiquitous language needs and nothing it doesn't ([Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context)).
- Aim for one subdomain per context in new work. Accept that a packaged ERP or legacy system is one context spanning many subdomains.
- Never one context per entity or table, and never a context per technical tier.
- If two parts share one language, use [Modules](catalog/04-services-and-modules.md#modules) instead of a new context.
- Treat first boundaries as hypotheses. Merging two contexts that turned out too fine is cheaper than untangling one that grew too large, so split wherever language collides. Where terms mean the same thing on both sides, prefer modules to a new context.
- A context is a model boundary, not a deployment unit. One context may deploy as several services; a service should not span contexts.

Bounded Context Canvas (extension; fields per the DDD Crew format as summarized in the catalog). Fill one per candidate:

```text
BOUNDED CONTEXT CANVAS: <Context name>

Purpose:                <one or two sentences, in business terms>
Strategic classification:
  Domain:               core | supporting | generic
  Business model role:  revenue | engagement | compliance | cost reduction | ...
  Evolution:            genesis | custom-built | product | commodity
Domain roles:           <e.g. specification, execution, analysis, gateway>
Inbound communication:  <commands / queries / events> from <context or actor>
Outbound communication: <commands / queries / events> to <context>
Ubiquitous language:    <term>: <meaning in THIS context only>
                        <term>: ...
Business decisions:     <key rules and policies this context owns>
Assumptions:            <what we believe but have not verified>
Open questions:         <hotspots carried forward>
Owner team:             <team>   Review date: <date>
```

## Step 4: Map the contexts, as-is then to-be

Map what is, before what should be ([Context Mapping as a Discovery Tool](catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool)). Relationship selection is detailed in [context-mapping-guide.md](context-mapping-guide.md).

1. **As-is.** Walk two or three real business flows end to end with the people who run the systems. For each hop, record which model handles it, who owns it, how data crosses, who translates, and what happens when the other side changes.
2. **Label every edge** with U/D direction and a relationship pattern. Label the relationship that actually exists: a supplier that ignores you makes the edge Conformist or ACL.
3. **Overlay subdomain classification** on the as-is map. A context that holds a core subdomain next to generic ones is the first strategic refactoring target.
4. **Mark any Big Ball of Mud** honestly and plan containment ([Big Ball of Mud](catalog/10-context-mapping.md#big-ball-of-mud)).
5. **To-be.** Change only the edges that matter: ACL in front of the core, OHS/PL where one upstream serves many, Separate Ways where integration costs more than it buys.
6. **The diff is the roadmap.** Each changed edge implies a code change and usually a team change. Date both maps and revisit quarterly.

## Step 5: Decide core domain investment

Distillation is a progression of increasing cost ([Distillation as Strategy](catalog/11-distillation.md#distillation-as-strategy)). Climb only as far as size and strategic weight justify.

| Step | Cost | Do it when | Pattern |
|---|---|---|---|
| Domain Vision Statement | An afternoon | Always, for any context classified core | [Domain Vision Statement](catalog/11-distillation.md#domain-vision-statement) |
| Highlighted Core | A few days | Core lives inside a larger codebase; reviewers can't tell core from plumbing | [Highlighted Core](catalog/11-distillation.md#highlighted-core) |
| Generic Subdomains out, Cohesive Mechanisms out | A few sprints | Generic models or algorithms clutter the core | [Generic Subdomains](catalog/11-distillation.md#generic-subdomains), [Cohesive Mechanisms](catalog/11-distillation.md#cohesive-mechanisms) |
| Segregated Core | Sustained refactoring | Big system, core tangled with supporting code, can't extract a context yet | [Segregated Core](catalog/11-distillation.md#segregated-core) |
| Abstract Core | Sustained, needs deep insight | Several specialized modules repeat the same essential interactions | [Abstract Core](catalog/11-distillation.md#abstract-core) |
| Own bounded context (Vernon's route) | Varies | Core can be separated; team can own it | [Bounded Context](catalog/09-bounded-contexts-and-subdomains.md#bounded-context) |

Domain Vision Statement template (about one page; model value, not marketing):

```text
<CONTEXT>: Domain Vision Statement (v<n>, <date>)

Our advantage is <the business outcome the model makes possible>.
The model represents <key concept> as <how>, so that <capability competitors lack>.
<Second key concept and the rule or policy that is our lever>.
<How the model balances competing interests, if relevant>.

Not in scope of this model: <generic and supporting concerns, named>.
```

Investment decisions to record:

- **Staffing:** strongest modelers and the most engaged experts on the core, kept there long enough to learn.
- **Build vs. buy:** build the core; buy or adopt generic; decide supporting case by case.
- **Outsourcing:** only cohesive, well-specified generic or supporting pieces, with an integration test suite as the contract. Never the core.
- **Quality gates:** strictest gates (mutation testing thresholds, modeler review) on the core only.

## Outputs checklist

- [ ] Step 0 assessment answers, with risks flagged
- [ ] Event list (text) and hotspot list from discovery
- [ ] Subdomain list with classification, rationale and review date
- [ ] One Bounded Context Canvas per context, with owner team
- [ ] As-is context map with U/D and patterns on every edge, dated
- [ ] To-be context map and the edge-by-edge diff
- [ ] Domain Vision Statement for each core context
- [ ] Build/buy/outsource decision per subdomain
- [ ] Decision records (ADRs) for boundaries that were contested
- [ ] Next step for tactical work: which core aggregates to design first ([aggregate-design-guide.md](aggregate-design-guide.md))

## Failure modes

| Failure | Signal | Correction |
|---|---|---|
| Tactical first | Team is designing entities and repositories before anyone can name the core | Stop; run Steps 2 and 5 |
| Everything core | Five or more "core" subdomains | Force a ranking with the sponsor |
| Enterprise-wide language | One `Customer` definition negotiated across departments | Scope language per context ([Ubiquitous Language](catalog/01-knowledge-and-language.md#ubiquitous-language)) |
| Nano-contexts | One context per entity; chatty integration | Merge; use modules |
| Aspirational map | Map shows clean OHS arrows; reality is a shared database | Redo as-is from runtime and code evidence |
| Workshop theater | Beautiful wall, nothing changes in code or staffing | Tie each output to a decision with an owner |
| Developer-only modeling | No experts in the room | Mark outputs as hypotheses; schedule expert review |
| Premature large-scale structure | Responsibility Layers or a pluggable framework proposed on day one | Defer per [Evolving Order](catalog/12-large-scale-structure.md#evolving-order) |
| Classification as prestige | "Core" used as a team status label | Tie classification to investment, not rank |

## Worked mini-example: a veterinary clinic chain

Fictional. A chain of 40 clinics wants a new platform. Its pitch to investors: same-day care that never loses track of a pet's treatment plan across clinics.

**Step 0.** No context map, a legacy practice-management package per clinic, no vision statement. Experts available: two head vets, a clinic manager, a pharmacist.

**Step 1 highlights.** Pivotal events: `Appointment Booked`, `Patient Checked In`, `Treatment Plan Agreed`, `Medication Dispensed`, `Invoice Settled`. Language collision: "visit" means a calendar slot to reception and a clinical encounter to vets. Hotspot: "who owns the treatment plan when a pet moves clinics?"

**Step 2.**

| Subdomain | Class | Decision |
|---|---|---|
| Continuity of care (treatment plans across clinics) | Core | Build, best team |
| Scheduling and capacity | Supporting | Build, simpler model |
| Pharmacy and controlled-drug log | Supporting (regulated) | Build thin; published regulatory format |
| Billing and payments | Generic | Buy (payment provider, invoicing product) |
| Staff identity and access | Generic | Buy (OIDC provider) |

**Step 3.** Contexts: Clinical Care (owns "encounter", "treatment plan"), Scheduling (owns "visit" as a slot), Pharmacy, Billing (vendor), Identity (vendor). "Visit" means different things in Scheduling and Clinical Care, so they are separate contexts that share only a `VisitId`.

**Step 4.**

```text
 [Identity (generic, vendor)] U:OHS/PL --> D:CF [Scheduling]
 [Identity (generic, vendor)] U:OHS/PL --> D:ACL [Clinical Care (core)]
 [Scheduling] U:OHS/PL (events: VisitCheckedIn) --> D:ACL [Clinical Care]
 [Clinical Care] U:Customer-Supplier, PL (events: MedicationPrescribed) --> D [Pharmacy]
 [Billing (vendor)] U --> D:ACL [Clinical Care]   (charges posted through a translator)
 [Legacy practice packages] Big Ball of Mud --> ACL + strangler, per clinic
```

Scheduling conforms to the identity vendor (generic, low stakes). Clinical Care, the core, sits downstream of everything and protects itself with ACLs.

**Step 5.** Write the Clinical Care vision statement ("our advantage is a treatment plan that follows the pet..."; not in scope: billing, rota, identity). Put the two strongest developers and one head vet on Clinical Care. Defer Segregated Core: the new context is small and already separate. Next: design the `TreatmentPlan` aggregate with [aggregate-design-guide.md](aggregate-design-guide.md).

Related references: [design-workflow.md](design-workflow.md), [pattern-selector.md](pattern-selector.md), [tradeoffs.md](tradeoffs.md), [glossary.md](glossary.md).
