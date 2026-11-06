# Sources, Provenance and Verification

## Provenance and scope

This skill is an independent synthesis of two books, plus the practice that grew around them:

- Eric Evans, *Domain-Driven Design: Tackling Complexity in the Heart of Software* (Addison-Wesley, 2003), the "blue book".
- Eric Evans, *Domain-Driven Design Reference: Definitions and Pattern Summaries* (2015), the "DDD Reference".
- Vaughn Vernon, *Implementing Domain-Driven Design* (Addison-Wesley, 2013), the "red book".

It is not an official or endorsed product of Eric Evans, Domain Language, Vaughn Vernon or their publishers. Neither book is included. The deep dive in [catalog/](catalog/00-overview.md) and every reference in this folder are original paraphrase and synthesis. Code samples are new or simplified illustrations in the style of the books' running examples (cargo shipping for Evans; SaaSOvation for Vernon). They are not copied listings. Never present them to a user as quotations.

The skill works without a copy of either book, without network access and without any particular tool.

## Canon vs extensions

Label every recommendation's provenance when it matters. Use this classification.

| Class | Sources | Treat as |
|---|---|---|
| **Canon** | Evans 2003; Evans *DDD Reference* 2015; Vernon 2013 | The pattern language itself. Catalog anchors cite chapters. |
| **Canon-adjacent** | Vernon, *Domain-Driven Design Distilled* (2016); the open-source DDD Sample application (cargo, by Citerus with Evans's involvement); Vernon's IDDD sample code | Same authors' later or companion material; consistent with canon |
| **Upstream ideas DDD builds on** | Cockburn, Hexagonal Architecture (2005); Fowler, *Analysis Patterns* (1997) and *Patterns of Enterprise Application Architecture* (2002); Foote and Yoder, "Big Ball of Mud" (1997); Meyer, Command-Query Separation and Design by Contract; Beck, *Extreme Programming Explained* (System Metaphor) | Background; cite by author |
| **Community extensions** | Event Storming (Brandolini); Domain Storytelling (Hofer, Schwentner); Example Mapping (Wynne); DDD Crew artifacts (Bounded Context Canvas, Core Domain Chart, Aggregate Design Canvas, context-mapping cheat sheet); Context Mapper DSL; Wardley mapping; Team Topologies (Skelton, Pais, 2019); Khononov, *Learning Domain-Driven Design* (2021) | Useful practice, not canon. Say "a later community technique". |
| **Adjacent literatures** | Greg Young (CQRS, event sourcing); Richardson, *Microservices Patterns* (2018); Hohpe and Woolf, *Enterprise Integration Patterns* (2003); Kleppmann, *Designing Data-Intensive Applications* (2017); Wlaschin, *Domain Modeling Made Functional* (2018); Fowler's event-pattern taxonomy | Covered by sibling skills: `microservices-patterns`, `enterprise-integration-patterns`, `designing-data-intensive-applications`, `domain-modeling-made-functional`, `event-modeling`, `test-driven-development` |
| **Tool and vendor claims** | JPA/Hibernate, EF Core, Spring Modulith, ArchUnit, Axon, Marten, KurrentDB/EventStoreDB, Debezium, Pact, OpenAPI/AsyncAPI, CloudEvents, schema registries | Version-specific. Verify before asserting. |

Where Evans and Vernon differ, say so. The main differences, all covered in each catalog entry's "Evans vs. Vernon" section:

| Topic | Evans | Vernon |
|---|---|---|
| Book order | Tactical first, strategic last | Strategic first |
| References between aggregates | Objects inside an aggregate may reference other roots | Reference by identity by default |
| Transactions | Invariants at commit; cross-aggregate rules may lag | One aggregate per transaction as a rule; four named exceptions |
| Subdomains | Core and generic (distillation) | Core, supporting, generic; explicit problem vs solution space |
| Domain Events | Absent in 2003; added in the 2015 Reference | Central; full publishing discipline |
| Architecture | Layered | Hexagonal preferred; CQRS, EDA, event sourcing as options |
| Value immutability | Allows performance exceptions | Immutable, period |
| Large-scale structure, distillation beyond core/generic | Extensive | Largely not covered |
| Partnership, Big Ball of Mud | Added in the 2015 Reference | Included in the 2013 map vocabulary |

## Chapter map

| Evans chapter | Vernon chapter | Catalog file |
|---|---|---|
| 1 Crunching Knowledge; 2 Language; 3 Binding Model and Implementation | 1 Getting Started | [01](catalog/01-knowledge-and-language.md) |
| 4 Isolating the Domain | 4 Architecture | [02](catalog/02-architecture.md) |
| 5 A Model Expressed in Software | 5 Entities; 6 Value Objects | [03](catalog/03-entities-and-value-objects.md) |
| 5 (Services, Modules); 4 (Application layer) | 7 Services; 9 Modules; 14 Application | [04](catalog/04-services-and-modules.md) |
| 6 Life Cycle (Aggregates); 7 extended example | 10 Aggregates | [05](catalog/05-aggregates.md) |
| 6 Life Cycle (Factories, Repositories) | 11 Factories; 12 Repositories | [06](catalog/06-factories-and-repositories.md) |
| DDD Reference (Domain Events) | 8 Domain Events; Appendix A (A+ES) | [07](catalog/07-domain-events.md) |
| 8–10, 13 Breakthrough, Implicit Concepts, Supple Design, Deeper Insight; 11–12 patterns | (light) | [08](catalog/08-supple-design.md) |
| 14 Maintaining Model Integrity | 2 Domains, Subdomains, Bounded Contexts | [09](catalog/09-bounded-contexts-and-subdomains.md) |
| 14 Maintaining Model Integrity | 3 Context Maps; 13 Integrating Bounded Contexts | [10](catalog/10-context-mapping.md) |
| 15 Distillation | 2 (subdomains) | [11](catalog/11-distillation.md) |
| 16 Large-Scale Structure; 17 Bringing the Strategy Together | (not covered) | [12](catalog/12-large-scale-structure.md) |

Chapter numbers are given for orientation. Do not cite page numbers; none are recorded here.

## Pattern provenance

Where each of the 63 catalog patterns comes from. **E** = Evans 2003, **ER** = *DDD Reference* 2015, **V** = Vernon 2013, **X** = extension or outside source. "Named by" is the source that introduced the pattern as a named pattern; "Elaborated by" is where the practical detail comes from.

| Pattern | Named by | Elaborated by | Note |
|---|---|---|---|
| Ubiquitous Language | E ch. 2 | V ch. 1–2 | Vernon stresses one-context scope |
| Knowledge Crunching | E ch. 1 | V ch. 1; X workshops | |
| Model-Driven Design | E ch. 3 | V (anemic-model critique) | |
| Hands-On Modelers | E ch. 3 | — | Vernon assumes it |
| Bounded Context | E ch. 14 | V ch. 2–3, 13 | Vernon makes it central |
| Subdomains | E ch. 15 (core/generic) | V ch. 2 (supporting; problem vs solution space) | Three-way classification is Vernon's formalization |
| Continuous Integration | E ch. 14 | — | DDD sense, not a CI server |
| Context Map | E ch. 14 | V ch. 3 (U/D notation) | |
| Partnership | ER 2015 | V ch. 3 lists it | Not in the 2003 book |
| Shared Kernel | E ch. 14 | V ch. 3 (cautious) | |
| Customer-Supplier Development | E ch. 14 | V ch. 3 | Evans: "Customer/Supplier Development Teams" |
| Conformist | E ch. 14 | V ch. 3 | |
| Anticorruption Layer | E ch. 14 | V ch. 3, 13 | |
| Open Host Service | E ch. 14 | V ch. 3, 13 | |
| Published Language | E ch. 14 | V ch. 3, 13 | |
| Separate Ways | E ch. 14 | V ch. 3 | |
| Big Ball of Mud | ER 2015 (Foote and Yoder 1997) | V ch. 3 lists it | Not a 2003 context-mapping pattern |
| Core Domain | E ch. 15 | V ch. 2; X charts | |
| Generic Subdomains | E ch. 15 | V ch. 2 | |
| Domain Vision Statement | E ch. 15 | — | |
| Highlighted Core | E ch. 15 | — | |
| Cohesive Mechanisms | E ch. 15 | — | |
| Segregated Core | E ch. 15 | — | |
| Abstract Core | E ch. 15 | — | |
| Evolving Order | E ch. 16 | — | |
| System Metaphor | E ch. 16 (from XP) | — | |
| Responsibility Layers | E ch. 16 | — | |
| Knowledge Level | E ch. 16 (from Fowler 1997) | — | |
| Pluggable Component Framework | E ch. 16 | — | |
| Layered Architecture | E ch. 4 | V ch. 4 (DIP) | |
| Smart UI | E ch. 4 | — | Evans's deliberate "anti-pattern" |
| Hexagonal Architecture | X (Cockburn 2005) | V ch. 4 | Vernon's preferred style |
| CQRS | X (Young; Meyer's CQS) | V ch. 4 | |
| Event-Driven Architecture | V ch. 4 | V ch. 8, 13 | |
| Long-Running Processes | V ch. 4 | V ch. 13 | Related to saga, process manager |
| Entities | E ch. 5 | V ch. 5 | |
| Identity Generation | V ch. 5 | — | Evans covers identity conceptually |
| Value Objects | E ch. 5 | V ch. 6 | |
| Standard Types | V ch. 6 | — | |
| Domain Services | E ch. 5 | V ch. 7 | |
| Application Services | E ch. 4 (application layer) | V ch. 14 | |
| Modules | E ch. 5 | V ch. 9 | |
| Aggregates | E ch. 6 | V ch. 10 | |
| Model True Invariants in Consistency Boundaries | V ch. 10 (rule 1) | — | |
| Design Small Aggregates | V ch. 10 (rule 2) | — | |
| Reference Other Aggregates by Identity | V ch. 10 (rule 3) | — | Refines Evans |
| Use Eventual Consistency Outside the Boundary | V ch. 10 (rule 4) | V ch. 8 | Evans allowed lagging cross-aggregate rules |
| Factories | E ch. 6 | V ch. 11 | |
| Repositories | E ch. 6 | V ch. 12 | |
| Domain Events | ER 2015 | V ch. 8 | Prefigured by HandlingEvent (E ch. 7) |
| Domain Event Publishing | ER 2015 (mechanics open) | V ch. 8, 13 | Outbox is the modern name |
| Event Store | V ch. 8 | V ch. 13, App. A | |
| Event Sourcing | V ch. 4, App. A | X (Young and others) | Not in Evans |
| Refactoring Toward Deeper Insight | E ch. 8, 13 | — | |
| Making Implicit Concepts Explicit | E ch. 9 | — | |
| Specification | E ch. 9–10 | V ch. 5 (briefly) | Evans and Fowler's earlier paper |
| Intention-Revealing Interfaces | E ch. 10 | V ch. 5–6 | |
| Side-Effect-Free Functions | E ch. 10 | V ch. 6 | |
| Assertions | E ch. 10 | V ch. 5, 10 | Design by Contract roots |
| Conceptual Contours | E ch. 10 | — | |
| Standalone Classes | E ch. 10 | — | |
| Closure of Operations | E ch. 10 | V ch. 6 | |
| Declarative Design | E ch. 10 | — | |

## Bibliography

Primary:

- Evans, Eric. *Domain-Driven Design: Tackling Complexity in the Heart of Software*. Addison-Wesley, 2003.
- Evans, Eric. *Domain-Driven Design Reference: Definitions and Pattern Summaries*. Dog Ear Publishing / Domain Language, 2015.
- Vernon, Vaughn. *Implementing Domain-Driven Design*. Addison-Wesley, 2013.

Companion and extension material referenced in the catalog:

- Vernon, Vaughn. *Domain-Driven Design Distilled*. Addison-Wesley, 2016.
- Brandolini, Alberto. *Introducing EventStorming* (self-published, ongoing).
- Hofer, Stefan, and Henning Schwentner. *Domain Storytelling*. Addison-Wesley, 2021.
- Khononov, Vlad. *Learning Domain-Driven Design*. O'Reilly, 2021.
- Skelton, Matthew, and Manuel Pais. *Team Topologies*. IT Revolution, 2019.
- Wlaschin, Scott. *Domain Modeling Made Functional*. Pragmatic Bookshelf, 2018.
- Richardson, Chris. *Microservices Patterns*. Manning, 2018.
- Hohpe, Gregor, and Bobby Woolf. *Enterprise Integration Patterns*. Addison-Wesley, 2003.
- Kleppmann, Martin. *Designing Data-Intensive Applications*. O'Reilly, 2017.
- Fowler, Martin. *Analysis Patterns*. Addison-Wesley, 1997; *Patterns of Enterprise Application Architecture*. Addison-Wesley, 2002.
- Foote, Brian, and Joseph Yoder. "Big Ball of Mud." PLoP, 1997.
- Cockburn, Alistair. "Hexagonal Architecture." 2005.

Publisher and edition details are given for identification. Check them before formal citation.

## Known uncertainties

These points in the catalog and references are paraphrased, generalized or reconstructed. Flag them when a user relies on them for exact attribution.

1. **Vernon's ERP example.** The statement that a packaged ERP installation is one bounded context spanning several subdomains (purchasing, inventory, accounting, HR), and the e-commerce illustration with a separate inventory system and an external forecasting service, are reconstructed from memory of Vernon's ch. 2. The point is sound; the exact framing and details are unverified.
2. **SaaSOvation class names in the context-mapping code.** `CollaboratorService`, `UserInRoleAdapter`, `CollaboratorTranslator`, `TranslatingCollaboratorService`, `UserRoleToCollaboratorService`, `HttpCollaboratorService`, `ProductDiscussion`, the discussion-availability states and the `TeamMember` change tracker are close to Vernon's names and shapes but not exact. The sample code is simplified and partly invented.
3. **Some of Evans's large-scale-structure examples are generalized.** The five shipping layers (Potential, Operations, Commitment, Policy, Decision Support) and the order in which they appear, the payroll and pension Knowledge Level example, the semiconductor manufacturing framework for Pluggable Component Framework, and the firewall metaphor discussion are summarized in substance, not in detail. The code around them is invented.
4. **Core Domain Chart labels.** The axis names (business differentiation vs model complexity) and quadrant labels follow one common DDD Crew presentation. Labels and quadrant names vary between versions and presenters. It is a community extension, not canon.
5. **Other paraphrases.** Evans's seven aggregate rules, three domain-service tests, Smart UI advantages and disadvantages, Highlighted Core process rule, Segregated Core steps and the ch. 17 decision-making principles are paraphrased lists, not quotations. Vernon's `DomainEventPublisher`, event-store interface and A+ES code are adapted (the appendix is in C#; the catalog uses Java, Kotlin and TypeScript).
6. **Unsourced attributions.** "Evans has said publicly that the strategic material deserved more prominence" and "Vernon has written approvingly of JSON-column aggregate storage" are reported without a citation. Treat them as hearsay until verified.
7. **Tool and standard versions.** Claims such as UUIDv7 in RFC 9562, PostgreSQL 18 `uuidv7()`, Jakarta Persistence 3.2 records as embeddables, EF Core 8 complex types, EventStoreDB's rename to KurrentDB, OpenAPI 3.1, AsyncAPI 3.0 and Spring Modulith features were accurate to the authors' knowledge in 2026 but change quickly. Verify against current vendor documentation before asserting them.

## How to verify

- **Pattern definitions:** the DDD Reference is the shortest authoritative statement of Evans's patterns. Evans has distributed it freely; check the current terms of [Domain Language's DDD Reference page](https://www.domainlanguage.com/ddd/reference/).
- **Cargo example details:** the [DDD Sample application](https://github.com/citerus/dddsample-core) shows Cargo, RouteSpecification, Itinerary, HandlingEvent, Delivery and the routing ACL in code.
- **SaaSOvation details:** [Vernon's IDDD sample code](https://github.com/VaughnVernon/IDDD_Samples) holds the Identity and Access, Collaboration and Agile PM contexts. Use it to check class names flagged in uncertainty 2.
- **Community artifacts:** the [DDD Crew](https://github.com/ddd-crew) publishes the Bounded Context Canvas, Core Domain Charts, the Aggregate Design Canvas and the context-mapping cheat sheet. [Context Mapper](https://contextmapper.org) documents CML.
- **Background papers:** Cockburn's [Hexagonal Architecture](https://alistair.cockburn.us/hexagonal-architecture/); Foote and Yoder's [Big Ball of Mud](http://www.laputan.org/mud/); Fowler's [Anemic Domain Model](https://martinfowler.com/bliki/AnemicDomainModel.html) and [What do you mean by "Event-Driven"?](https://martinfowler.com/articles/201701-event-driven.html).
- **Tools:** read the current release notes or reference documentation for the exact version the user runs. Do not assert a feature, annotation or default from memory when the answer depends on it.

These links support attribution and further reading. They are not runtime dependencies and were not re-checked live at authoring time.

## Rules for the assistant

- Never invent quotations, page numbers, chapter titles or tool features. Paraphrase and attribute by author and chapter.
- Say "Evans" or "Vernon" only for what the catalog attributes to them; say "community practice" for extensions.
- When a user asks for an exact quote or page, say you do not have the book text to quote from, and point to the chapter.
- Attribute by book and chapter, never by a path in this repository. The user cannot open the catalog or reference files.
- When an uncertainty above affects the answer, mention it in one line.

## Optional private source consultation

If the user supplies a local copy of either book, consult a targeted passage only when a question exceeds these references, when exact attribution matters, or when the user asks for source-grounded explanation. Search by chapter title and pattern name. Do not search unrelated personal folders for a book, and do not copy book text into the repository or into generated outputs beyond short attributed excerpts the user requests.

## Attribution

Original skill materials: MIT license, copyright 2026 Mike Zupper (see the repository `LICENSE`). The license covers this repository's original text and examples, not the source books or third-party works cited. *Domain-Driven Design* and *Implementing Domain-Driven Design* remain the copyright of their authors and publishers.
