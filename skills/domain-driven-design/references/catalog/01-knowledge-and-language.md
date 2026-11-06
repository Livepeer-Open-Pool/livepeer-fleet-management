# Knowledge Crunching and the Ubiquitous Language

Every DDD pattern rests on one claim: the hardest part of most business software is understanding the domain, not the technology, and that understanding must end up in the code itself. The patterns in this file are about how understanding is gained and kept. [Knowledge Crunching](#knowledge-crunching) is the process by which developers and domain experts distill a messy domain into a useful model. [Ubiquitous Language](#ubiquitous-language) is the shared vocabulary that the model gives rise to, used in speech, documents, tests and code alike. [Model-Driven Design](#model-driven-design) insists that the code and the model are the same thing, so that a change in one is a change in the other. [Hands-On Modelers](#hands-on-modelers) is the organizational consequence: the people who shape the model must also touch the code. Get these four wrong and the tactical patterns that follow (entities, aggregates, repositories) become ceremony around a model nobody believes in.

**Patterns in this file:**

- [Ubiquitous Language](#ubiquitous-language)
- [Knowledge Crunching](#knowledge-crunching)
- [Model-Driven Design](#model-driven-design)
- [Hands-On Modelers](#hands-on-modelers)

The file closes with [Collaborative Modeling Techniques](#collaborative-modeling-techniques), which covers the workshop formats that grew up after Evans (Event Storming, Domain Storytelling, Example Mapping and the Bounded Context Canvas) and shows how each one feeds the language.

---

## Ubiquitous Language

> **Intent:** Build a single, rigorous language around the domain model and use it consistently in every conversation, document, test and line of code within one Bounded Context.
>
> **Sources:** Evans ch. 2; Vernon ch. 1, ch. 2; DDD Reference

### Problem

Domain experts speak in business jargon. Developers speak in classes, tables and design patterns. Between them sits a translation layer, usually one or two people who "get both sides", and every concept loses something as it passes through. You can see the symptoms in any codebase that has drifted:

- The business says "booking" and the code says `Reservation`, `Order` and `CargoRecord`, depending on who wrote the module.
- Requirements documents describe a "route" while the code has `Path`, `Itinerary` and `LegList`, and nobody can say whether they mean the same thing.
- A developer adds a boolean `isSpecial` to `Cargo` because a stakeholder said "special handling". Six months later nobody knows which of the four meanings of "special" it encodes.
- Meetings take a long time because every term has to be re-explained, and bugs show up where two people agreed on words but not on meanings.

Translation is not only slow but lossy. When the language splits, the model splits too, and the code stops being a reliable statement of what the business means.

### Forces

- Domain experts will not learn your class diagrams, and developers will not become shipping clerks. A shared language has to be built, not borrowed from either side.
- Business vocabulary is often ambiguous, and the same word means different things to different departments.
- Precision costs effort: naming something carefully forces a decision that may not have been made yet.
- Languages evolve as understanding deepens, and code that uses an old term becomes a liability.
- Large organizations want one enterprise vocabulary, but a single vocabulary across many teams forces compromises that serve no one.

### Solution

Use the model as the backbone of the language. Commit the team to using that language without exception in conversation, diagrams, writing and code. When the language turns out to be awkward or ambiguous, treat that as a defect in the model and fix both together.

Evans's cargo example shows the difference sharply. A conversation that drifts into implementation terms ("we take the origin and destination, run them through the router table, and write the legs into the cargo_route table") is replaced by one in the model's terms: "When a **Route Specification** changes, we ask the **Routing Service** for an **Itinerary** that satisfies it. The Itinerary is made of **Legs**, each on a **Voyage** between two **Locations**." Every capitalized noun is a class, and every verb is an operation. A domain expert can follow this conversation, and a developer can implement it directly.

**Scope: one Bounded Context.** "Ubiquitous" means pervasive *within a boundary*, not universal across the enterprise. In SaaSOvation, "User" in Identity and Access is an account holder with credentials and roles. In the Collaboration context the same human shows up as an `Author`, `Moderator` or `Participant`, and those roles carry no passwords. Trying to make "User" mean one thing everywhere produces a bloated class that serves no context well. When a term means different things to two groups, that is a strong signal of a context boundary (see [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context)).

**Using it in code.** Names of classes, methods, events, modules and even test names come from the language:

```kotlin
// Language: "A Backlog Item is committed to a Sprint."
class BacklogItem(/* ... */) {
    fun commitTo(sprint: Sprint) {
        require(isScheduledForRelease()) { "Must be scheduled for release before committing to a sprint" }
        if (isCommittedToSprint() && sprint.sprintId() != sprintId) uncommitFromSprint()
        elevateStatusWith(BacklogItemStatus.COMMITTED)
        sprintId = sprint.sprintId()
        registerEvent(BacklogItemCommitted(tenantId, backlogItemId, sprint.sprintId()))
    }
}
```

Compare `item.setSprintId(id); item.setStatus(2)`. The setter version is technically equivalent, but no domain expert would ever say it, and it hides the rule.

**Using it in tests.** Tests are the cheapest place to check the language, because they read like sentences:

```kotlin
@Test
fun `a backlog item cannot be committed to a sprint before it is scheduled for a release`() { /* ... */ }
```

**Detecting drift.** A language decays silently. Watch for these signals:

- **Translation in speech.** Someone says "the booking, which in the code is the CargoRecord". Every translation like that is a defect to fix.
- **Synonyms in code.** `grep` for competing terms (`Route|Path|Itinerary`). More than one name for a concept means the language has split.
- **Expert confusion.** Show a domain expert a test name, an event name or an API resource. If they wince, the model is wrong or the name is.
- **Technical leakage.** Names like `CargoManager`, `RouteHelper` and `ProcessData` are vocabulary nobody in the business uses.
- **Event names that describe CRUD.** `CargoUpdated` says nothing; `CargoRerouted` and `DeliveryDateRevised` say a great deal.

**Glossaries vs. living models.** A glossary is useful, especially for onboarding, but it is a snapshot. The authoritative language is the model as it exists in code and in the team's speech. Evans says plainly that documents should complement code and conversation, not replace them, and that a document which no longer matches the model is worse than none. Keep glossaries short, generate parts of them from code (event catalogs, module names), and treat them as a mirror of the model, not a source of it.

### Evans vs. Vernon

Evans introduces the pattern and its demanding discipline: change the language and you change the code, and vice versa. Talking the model aloud is a modeling technique in its own right, because awkward sentences expose awkward models. Vernon's main refinement is to insist on the scope: a ubiquitous language belongs to *one* Bounded Context, and the attempt to define an enterprise-wide vocabulary is one of the most common failures he sees. In ch. 1 he also walks a sample phrase through several rounds of sharpening (a healthcare example in which vague statements about patients and shots become precise statements about who administers which vaccine) to show that the language is crafted, not collected. Modern practice adds collaborative workshops (see [Collaborative Modeling Techniques](#collaborative-modeling-techniques)) as the main way to discover the language quickly.

### Proper Use Cases

- **A new core-domain context:** for example, pricing in a freight forwarder, where experts use terms like "spot rate", "contract rate" and "accessorial", and the code must reflect their precise distinctions.
- **Rewriting a legacy system** whose tables are named `TBL_CRG_01`: build the language first, then map it to the old schema through an [Anticorruption Layer](10-context-mapping.md#anticorruption-layer).
- **Onboarding**: new engineers learn the domain by reading the code, which only works if the code speaks the domain.
- **Contract and event design between contexts:** event names such as `HandlingEventRegistered` and `CargoMisdirected` become a [Published Language](10-context-mapping.md#published-language) that other teams rely on.
- **Regulated domains** (insurance, clinical trials), where auditors and engineers must agree on what "claim adjudicated" means and acceptance tests are written in the same terms.
- **Splitting a monolith:** listen for words that mean different things to different teams and use them to place context boundaries.

### When Not to Use / Pitfalls

- **Language only in documents.** A beautiful glossary in Confluence while the code says `DataProcessor` is the most common failure. If the language is not in the code, it does not exist.
- **Enterprise-wide language.** A single "Customer" definition for sales, billing, support and shipping yields a lowest-common-denominator model.
- **Developer-invented jargon.** Inventing terms the experts never adopt (`CargoAggregateRoot`) is not a ubiquitous language; it is a private one.
- **Freezing the language.** Refusing to rename because "it's in the API now" lets the model rot. Version public contracts, but keep evolving the internal language.
- **Overkill for CRUD.** A settings screen or reference-data editor does not need a crafted language. "Create, read, update, delete" is the language.

### Implementation Notes

- Use your type system to make the language explicit: Java records, Kotlin value classes and TypeScript branded types for `TrackingId`, `UnLocode` and `VoyageNumber` instead of bare strings.
- Enforce naming with ArchUnit or eslint rules: ban `*Manager`, `*Helper` and `*Util` in domain packages, and require that event classes be past-tense verbs.
- Behavior-driven tests (Cucumber, SpecFlow, Kotest's `BehaviorSpec`) put the language in front of domain experts, but only if the scenarios are written with them, not for them.
- Keep an event catalog (EventCatalog, AsyncAPI) generated from code to give the language a browsable, always-current view.
- Rename aggressively with IDE refactorings, and treat a rename as a model change that deserves a short note in the commit.

### Related Patterns

- [Knowledge Crunching](#knowledge-crunching): the process that produces the language.
- [Model-Driven Design](#model-driven-design): binds the language to the code.
- [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context): the boundary inside which a language is consistent.
- [Intention-Revealing Interfaces](08-supple-design.md#intention-revealing-interfaces): the language applied at the level of method and type names.
- [Published Language](10-context-mapping.md#published-language): the language other contexts depend on.

---

## Knowledge Crunching

> **Intent:** Distill a large, unstructured body of domain knowledge into a focused model through close, iterative collaboration between developers and domain experts.
>
> **Sources:** Evans ch. 1; Vernon ch. 1

### Problem

Teams commonly treat requirements as something to be *gathered*: an analyst interviews stakeholders, writes a specification, and hands it to developers. The result is a list of features with no underlying model. Developers implement each feature as a special case, and the code fills with `if` statements encoding rules nobody can name. When an expert says "that's not how it works", the team discovers the misunderstanding in production. Worse, the experts' own knowledge often contains contradictions and tacit rules that a one-way interview never surfaces.

### Forces

- Domain experts have deep knowledge but little time, and they do not think in abstractions that map onto software.
- Developers want to start coding, and modeling feels like delay.
- Much of the important knowledge is tacit; experts know it but have never had to state it.
- The first model is always wrong, so learning has to continue into implementation.
- A model has to be selective: it must leave out most of what is true about the domain to stay useful.

### Solution

Treat modeling as a joint learning activity. Developers and experts sketch models together, talk through scenarios in the model's terms, build simple prototypes, and throw away what does not work. The model gets richer *and* simpler as the team understands which details matter.

Evans's opening example is a **printed-circuit-board (PCB) design** tool. He knew nothing about electronics; the experts knew nothing about software. They started by sketching the experts' vocabulary (components, pins, nets) and checking each sketch against their descriptions of real tasks. The experts' interest turned out to be in how signals propagate across nets and in rules applied to those nets. Evans built a stripped-down prototype with no UI that simulated signal probing along a net, and output the results as text. The experts could react to the prototype, and their reactions sharpened the model: concepts that seemed central fell away, and new ones (such as grouping nets into buses so rules could be applied at a higher level) appeared. The shape of the process matters more than the details: an iterative loop of sketch, talk, prototype and refine, with the model as the shared focus.

```mermaid
flowchart LR
  A[Experts describe scenarios] --> B[Sketch model in shared terms]
  B --> C[Walk scenarios through the model]
  C --> D[Build thin prototype]
  D --> E[Experts react; gaps surface]
  E --> B
```

Knowledge crunching also uncovers **hidden concepts**. Evans's **overbooking** example from cargo shipping is the classic case. Shipping lines routinely book more cargo than a vessel can carry, on the assumption that some bookings will be cancelled; around 110% of capacity is a typical policy. Implemented naively, the rule disappears into a guard clause:

```java
// Before: the business rule is invisible
public int makeBooking(Cargo cargo, Voyage voyage) {
    double maxBooking = voyage.capacity() * 1.1;
    if (voyage.bookedCargoSize() + cargo.size() > maxBooking) return -1;
    int confirmation = orderConfirmationSequence.next();
    voyage.addCargo(cargo, confirmation);
    return confirmation;
}
```

Talking with experts reveals that overbooking is a named policy that a business role owns and changes. Making it explicit puts it into the model and the language:

```java
public interface OverbookingPolicy {
    boolean isAllowed(Cargo cargo, Voyage voyage);
}

public final class PercentageOverbookingPolicy implements OverbookingPolicy {
    private final double ratio; // e.g. 1.10
    public boolean isAllowed(Cargo cargo, Voyage voyage) {
        return voyage.bookedCargoSize() + cargo.size() <= voyage.capacity() * ratio;
    }
}

public int makeBooking(Cargo cargo, Voyage voyage) {
    if (!overbookingPolicy.isAllowed(cargo, voyage)) return -1;
    // ...
}
```

Now an expert can read the code and agree or disagree with it. Evans also describes a deeper shift in the shipping domain: an early model treated shipping as moving containers between places, while the experts actually thought about the transfer of *responsibility* for cargo between parties, as recorded in documents like bills of lading. A model built on that insight handled cases the first model could not.

### Evans vs. Vernon

Evans frames knowledge crunching as the core activity of DDD and emphasizes continuous learning: the model is never finished, and the best insights come late, often during refactoring. Vernon assumes the process and focuses on making it pay off in practice: involve domain experts without wasting their time, capture scenarios as acceptance tests, and keep sessions short and concrete. Since then, the field has largely moved from ad hoc sketching to structured workshop formats (Event Storming in particular, which Vernon's *Domain-Driven Design Distilled* helped popularize), which make knowledge crunching faster and easier to repeat with large groups.

### Proper Use Cases

- **Starting a new core-domain project** where the team has no domain background, such as a developer team building a claims-adjudication engine for an insurer.
- **Untangling legacy rules:** sit with an expert, read the `if` statements aloud, and ask "what is this rule called?". Each answer is a hidden concept.
- **Before a major redesign,** such as a pricing overhaul, to find out which concepts the business actually reasons with.
- **When bug reports cluster** around one area, which often signals a missing or wrong concept.
- **Prototyping risky logic** (routing, scheduling, allocation) with a throwaway, UI-free model that experts can test against real cases.

### When Not to Use / Pitfalls

- **Requirements gathering in disguise.** If developers only take notes and never propose models back, no crunching is happening.
- **Endless analysis.** Knowledge crunching must feed code quickly; weeks of whiteboarding without a prototype is analysis paralysis.
- **The wrong experts.** Managers who describe the process as it ought to work are not substitutes for the people who do the work.
- **Spending it on generic subdomains.** Deep crunching on authentication or invoicing formats is rarely worth it; buy or reuse instead (see [Generic Subdomains](11-distillation.md#generic-subdomains)).

### Implementation Notes

- Make prototypes executable but disposable: a test suite or a notebook over a plain domain model, with no framework.
- Turn each worked scenario into an automated acceptance test the same day.
- Record insights as model changes, not as meeting minutes. A PR named "Introduce OverbookingPolicy" is better documentation than a page of notes.
- Use Architecture Decision Records sparingly for model-level choices that had real alternatives.

### Related Patterns

- [Ubiquitous Language](#ubiquitous-language): the vocabulary that crunching produces.
- [Making Implicit Concepts Explicit](08-supple-design.md#making-implicit-concepts-explicit): the overbooking example generalized.
- [Refactoring Toward Deeper Insight](08-supple-design.md#refactoring-toward-deeper-insight): crunching continued through the life of the code.
- [Core Domain](11-distillation.md#core-domain): where crunching effort should be concentrated.

---

## Model-Driven Design

> **Intent:** Design a portion of the software system to reflect the domain model so literally that the mapping is obvious, and revise the model when the code cannot express it naturally.
>
> **Sources:** Evans ch. 3; Vernon ch. 1

### Problem

Many teams produce an "analysis model" (a set of diagrams describing the business) and then design the software separately. The analysis model ignores implementation concerns, so developers cannot use it directly. They invent their own structure, and within months the diagrams describe a system that does not exist. Every insight the experts provide must then be translated into a code structure that does not share its shape, so insights get lost. The opposite failure is just as common: code designed purely for technical convenience, with no model at all, where business rules are scattered through controllers and SQL.

### Forces

- A model that ignores implementation will be abandoned when coding starts.
- A design that ignores the model loses the knowledge that experts provided.
- Some programming styles (procedural code, heavy frameworks) make it hard to express a model directly.
- The model must serve two masters: expert understanding and working software.

### Solution

Use **one model** for both analysis and design. Choose a model that can be implemented directly and that domain experts still recognize. When the code cannot express the model cleanly, change the model; when the model gives no guidance for the code, deepen the model. The model and the code move together.

```
   Analysis model         Code design             Model-Driven Design
  +--------------+      +--------------+        +-------------------+
  | Cargo        |  ?   | CargoDAO     |        | Cargo             |
  | Itinerary    | ---> | RouteService |  vs.   |  .assignTo(       |
  | Leg          |      | cargo_tbl    |        |    Itinerary)     |
  +--------------+      +--------------+        | Itinerary         |
   two models, drifting                         |  .legs: List<Leg> |
                                                +-------------------+
                                                 one model, one language
```

This requires a paradigm that can express a model: in practice, object-oriented or functional code with rich types. Evans points out that procedural languages make model-driven design hard, because they offer no way to give a concept identity and behavior together. Logic and rules engines can work for parts of a domain but tend to leak.

Evans also makes a user-facing argument: a model matters to users, not just developers. His example is the browser "Favorites" feature in early Internet Explorer, where users saw a list of named bookmarks, but the implementation stored each bookmark as a file, so a bookmark's name was restricted by file-system rules. The implementation model leaked through the UI and confused people who had a different mental model. When the model the user sees, the model the developer codes and the model the expert discusses are the same, these surprises disappear.

The cargo domain in model-driven form:

```kotlin
class Cargo(val trackingId: TrackingId, private var routeSpecification: RouteSpecification) {
    var itinerary: Itinerary? = null; private set
    var delivery: Delivery = Delivery.derivedFrom(routeSpecification, null, null); private set

    fun specifyNewRoute(spec: RouteSpecification) {
        routeSpecification = spec
        delivery = delivery.updateOnRouting(spec, itinerary)
    }

    fun assignToRoute(itinerary: Itinerary) {
        this.itinerary = itinerary
        delivery = delivery.updateOnRouting(routeSpecification, itinerary)
    }

    fun isMisdirected(): Boolean = delivery.isMisdirected
}
```

An expert reads `cargo.assignToRoute(itinerary)` and `cargo.isMisdirected()` as statements about shipping. A developer reads them as method calls. Both are right.

### Evans vs. Vernon

Evans names the pattern and makes the philosophical case: separating analysis from design is the original sin. Vernon does not treat it as a separate pattern; he takes it as given and puts his effort into how to do it with real frameworks. His sharpest contribution here is the attack on the **anemic domain model**: classes that look like a model (`Customer`, `BacklogItem`) but are only property bags with getters and setters, while all behavior lives in services. Vernon shows how ORMs, JavaBean conventions and tooling push teams into anemia, and he argues for intention-revealing methods (`commitTo(sprint)`) in place of setters. Modern practice adds functional-style models (immutable aggregates, pure decision functions) as another legitimate way to bind model and code.

### Proper Use Cases

- **Core-domain logic with real rules,** such as cargo routing and misdirection detection, insurance underwriting or trade settlement.
- **Domains where experts review behavior,** where the code is readable enough that experts can check it with a developer.
- **Evolving domains** where new insights must be absorbed quickly and a mismatched structure would turn every change into a translation project.
- **Replacing a rules-in-SQL legacy system** with a model the business can reason about.

### When Not to Use / Pitfalls

- **CRUD and reporting.** If the "model" is just tables, a transaction script or a framework scaffold is cheaper and honest.
- **Anemic models.** Getters, setters and a `CargoService` doing everything is not model-driven design, even if the classes have domain names.
- **Framework-shaped models.** Letting JPA annotations, DTO generators or ORM inheritance strategies dictate the model's structure.
- **Diagram-first design.** Big UML models produced up front and "implemented later" recreate the analysis model problem.

### Implementation Notes

- Keep the domain model free of framework types where you can. With JPA, prefer field access and protected no-arg constructors, and map value objects as `@Embeddable`. With EF Core, use owned types and private setters.
- Use Java records, Kotlin data and value classes, and TypeScript readonly types for value objects so the model's immutability is visible.
- Use ArchUnit or dependency-cruiser to forbid domain packages from importing web, persistence or messaging packages.
- Test the model in plain unit tests with no container; if that is hard, the model is too entangled with infrastructure.

### Related Patterns

- [Ubiquitous Language](#ubiquitous-language): the language the model and code share.
- [Hands-On Modelers](#hands-on-modelers): the people who keep model and code bound.
- [Layered Architecture](02-architecture.md#layered-architecture): isolates the model so it can be expressed cleanly.
- [Entities](03-entities-and-value-objects.md#entities) and [Value Objects](03-entities-and-value-objects.md#value-objects): the building blocks of a model expressed in software.
- Domain Model (see the `microservices-patterns` skill): the same idea in the microservices deep dive.

---

## Hands-On Modelers

> **Intent:** Make everyone who contributes to the model also work in the code, and everyone who changes the code responsible for the model.
>
> **Sources:** Evans ch. 3

### Problem

In many organizations, architects or analysts produce models and hand them to developers. The modelers never see how their designs fare in code, so they never learn which abstractions were unworkable. The developers, who never took part in modeling, do not understand the intent behind the design and work around it under deadline pressure. Within a release or two, the model and the code have nothing to do with each other. Ivory-tower architecture also produces models full of elegant abstractions that collapse once they meet real data, performance and frameworks.

### Forces

- Specialization is efficient: not everyone needs to model, and not everyone needs to code.
- Modeling insight comes from implementation feedback; separating the two cuts off that feedback.
- Senior people have limited time and want leverage across many teams.
- Developers who do not understand the model will erode it, often without noticing.

### Solution

Anyone who contributes to the model must spend some time in the code, whatever their main role. Anyone responsible for changing code must learn to express a model in code, and must take part in modeling discussions. Technical and domain-expert roles stay distinct, but the gap between "designer" and "implementer" closes.

This does not mean every architect writes production code full-time. It means that model decisions are made by people who will feel their consequences, and that the people writing code are expected to raise model problems rather than code around them.

### Evans vs. Vernon

Evans states the pattern bluntly and sets it alongside Model-Driven Design: the two depend on each other. Vernon does not name it, but his whole book assumes it. His developers model in conversation with experts and then implement what they modeled, and his SaaSOvation narrative shows the team learning from its own coding mistakes (the oversized `Product` aggregate is the best example). Modern practice has reinforced the pattern through cross-functional teams, "architect as coach" roles, and Team Topologies-style enabling teams that pair with stream-aligned teams instead of issuing designs.

### Proper Use Cases

- **A principal engineer guiding several teams** pairs on the hardest aggregate in each context instead of writing design documents.
- **Domain modeling workshops** include the developers who will implement the results, not just leads.
- **Code review of model changes** by the people who facilitated the modeling sessions, to catch drift early.
- **Rotating modelers** through implementation work on the core domain, while generic subdomains get less attention.

### When Not to Use / Pitfalls

- **Architects as pure reviewers** who approve designs but never debug them.
- **"Hands-on" as micromanagement**: a senior person rewriting team code without explaining the model reasoning.
- **Developers excused from modeling** because "the architect does that".
- **Scaling it badly**: one modeler across ten teams is not hands-on with any of them.

### Implementation Notes

- Make model changes visible in pull requests: label PRs that change domain packages and route them to people who know the model.
- Pair or mob on the core domain, and leave plumbing to individuals.
- Keep architecture fitness functions (ArchUnit, jQAssistant) in the build so boundaries are enforced by code, not by the architect's memory.

### Related Patterns

- [Model-Driven Design](#model-driven-design): impossible to sustain without hands-on modelers.
- [Knowledge Crunching](#knowledge-crunching): the activity hands-on modelers take part in.
- Service per Team (see the `microservices-patterns` skill): the team structure that keeps modelers close to the code.

---

## Collaborative Modeling Techniques

Evans described knowledge crunching as a practice but did not prescribe a workshop format; his examples are whiteboard sketches and conversations. In the decade after the blue book, several structured techniques appeared and are now standard in DDD practice. They differ in scope and in what they produce, but each one is a way to surface and sharpen the [Ubiquitous Language](#ubiquitous-language).

### Event Storming

Alberto Brandolini's Event Storming puts domain experts and developers in front of a long wall of paper and asks them to tell the story of the domain as a timeline of **domain events** (orange sticky notes, past tense: "Cargo Booked", "Cargo Received at Port", "Cargo Misdirected"). Vernon's *Domain-Driven Design Distilled* made it the default discovery tool for many DDD teams. It is run at three levels:

- **Big Picture.** Explores an entire business line. Everyone writes events in parallel ("chaotic exploration"), then the group enforces a timeline, marks **pivotal events** that split the flow into phases, and adds actors, external systems, and pink **hotspots** for conflicts, questions and pain. The output is a shared map of the business and candidate context boundaries, often where vocabulary changes or ownership changes along the timeline.
- **Process Level.** Zooms into one process with a strict color grammar: an **actor** (small yellow) uses a **read model** (green) to issue a **command** (blue), which produces **events**; **policies** (lilac: "whenever X, then Y") react to events by issuing further commands. This reveals business rules hidden in the gaps between steps, the same kind of discovery as the overbooking policy.
- **Design Level.** Software design within one context: commands and events are grouped around **aggregates** (large pale yellow) that enforce the invariants. This leads directly to the tactical patterns ([Aggregates](05-aggregates.md#aggregates), [Domain Events](07-domain-events.md#domain-events)).

**How it feeds the language:** event names are the language in its most precise form. Disagreement about whether "Cargo Rerouted" and "Route Changed" are the same event is a modeling conversation. Hotspots mark ambiguous terms to resolve, and places where the same word means different things mark context boundaries.

### Domain Storytelling

Stefan Hofer and Henning Schwentner's Domain Storytelling has domain experts tell concrete stories ("the booking clerk sends the shipper a booking confirmation") while a facilitator draws them as a pictographic diagram: **actors**, **work objects** and **activities**, connected by numbered sentences. Stories are concrete and scoped to one scenario, which makes the technique gentler than Event Storming for experts who are uncomfortable with abstraction. It works well for understanding the current process ("as-is") and for designing a proposed one ("to-be").

**How it feeds the language:** each work object (Booking Request, Bill of Lading, Itinerary) is a candidate model concept, and each activity verb is a candidate operation. Because the stories are told in the experts' own words, they catch terms developers would otherwise invent.

### Example Mapping

Matt Wynne's Example Mapping is a short, focused session (around 25 minutes per story) for one user story. The story goes on a yellow card; the **rules** it involves go on blue cards; concrete **examples** of each rule go on green cards underneath; open **questions** go on red cards. Many red cards mean the story is not ready.

**How it feeds the language:** rules and examples are written in domain terms and become acceptance tests almost directly ("Given a voyage at 108% of capacity, when a 3% cargo is booked, then the booking is rejected"). It is the finest-grained of these techniques and is where the language reaches executable form.

### Bounded Context Canvas

The Bounded Context Canvas, from Nick Tune and the DDD Crew, is a one-page template for describing a single context: its name and purpose; a strategic classification (core, supporting or generic; its role in the business model; its evolution stage); its domain roles; inbound and outbound communication (commands, queries and events, with the contexts that send or receive them); its **ubiquitous language** of key terms; business decisions; and assumptions and open questions. It is usually filled in after a Big Picture Event Storming has proposed candidate boundaries.

**How it feeds the language:** the canvas makes the team write down the terms that belong to this context and no other, and the communication section shows which terms cross the boundary and therefore need translation or a [Published Language](10-context-mapping.md#published-language).

### Choosing among them

| Technique | Scope | Best for | Output that feeds the language |
|---|---|---|---|
| Event Storming: Big Picture | Whole business line | Finding contexts and hotspots | Event vocabulary, context boundaries |
| Event Storming: Process/Design | One process or context | Policies, aggregates, commands | Commands, events, aggregate names |
| Domain Storytelling | One scenario | Concrete workflows, hesitant experts | Work objects, activity verbs |
| Example Mapping | One user story | Rules and acceptance criteria | Rules and examples as tests |
| Bounded Context Canvas | One context | Documenting a context's design | Curated per-context glossary, contracts |

They combine naturally: Big Picture Event Storming to find contexts, Domain Storytelling or Process Level storming to understand flows, a Bounded Context Canvas to record each context, and Example Mapping to turn stories into tests. None of them replaces putting the language into code; they only make finding it faster.

---

[← Back to Overview](00-overview.md)
