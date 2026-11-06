# Context Mapping Guide

How to choose and record the relationship on each edge between bounded contexts, from team power, coupling tolerance and change rate. Use it in DESIGN mode (Step 4 of [strategic-design-guide.md](strategic-design-guide.md)), in DECIDE mode ("should we conform or build an ACL?"), and in REVIEW mode for integration code.

Canon: Context Map, Shared Kernel, Customer-Supplier Development, Conformist, Anticorruption Layer, Open Host Service, Published Language and Separate Ways come from Evans (2003). Partnership and Big Ball of Mud were formalized in the *DDD Reference* (2015) and appear in Vernon's list. Team Topologies, the DDD Crew cheat sheet and Context Mapper are later extensions.

## Contents

- [The three questions](#the-three-questions)
- [Decision table](#decision-table)
- [Decision tree](#decision-tree)
- [Notation and edge records](#notation-and-edge-records)
- [Combining patterns on one edge](#combining-patterns-on-one-edge)
- [Relationship by subdomain class](#relationship-by-subdomain-class)
- [Choosing the integration mechanism](#choosing-the-integration-mechanism)
- [How relationships evolve](#how-relationships-evolve)
- [Team Topologies overlay (extension)](#team-topologies-overlay-extension)
- [Mapping the as-is state](#mapping-the-as-is-state)
- [Verifying the map against evidence](#verifying-the-map-against-evidence)
- [ACL design checklist](#acl-design-checklist)
- [Worked mini-example: freight brokerage](#worked-mini-example-freight-brokerage)

## The three questions

Ask these per edge, per direction of influence ([Choosing a Relationship](catalog/10-context-mapping.md#choosing-a-relationship)):

1. **Team power.** Can the downstream influence the upstream? Is there a shared authority (common manager, product leader, commercial contract) that settles priority disputes?
2. **Coupling tolerance.** How much does it matter if the other side's model leaks in or its outages propagate? High tolerance for generic or short-lived contexts; low for the core domain.
3. **Change rate.** How fast are the two models changing? Is the interface still being discovered?

Relationships are organizational before they are technical ([power table](catalog/10-context-mapping.md#relationships-are-organizational-before-they-are-technical)). Label the relationship that actually exists, not the one on the org chart.

## Decision table

| Team power | Coupling tolerance | Change rate | Choose | Why | Watch out for |
|---|---|---|---|---|---|
| Equal, shared goals, same leadership | Moderate | High, both discovering | [Partnership](catalog/10-context-mapping.md#partnership) | Joint planning keeps a moving interface aligned | Never graduating; more than 2-3 teams |
| Equal, close teams talking daily | High for a tiny shared part | Low for the shared part | [Shared Kernel](catalog/10-context-mapping.md#shared-kernel) | No duplication of IDs, money, event envelopes | Kernel growth; sharing behavior-heavy entities |
| Downstream has a real voice; shared authority | Moderate | Moderate | [Customer-Supplier Development](catalog/10-context-mapping.md#customer-supplier-development) | Downstream needs planned; contract tests protect it | Supplier silently stops listening |
| Upstream serves many consumers | Varies | Upstream evolves steadily | [Open Host Service](catalog/10-context-mapping.md#open-host-service) + [Published Language](catalog/10-context-mapping.md#published-language) on the upstream side | One contract instead of N bespoke ones | Exposing aggregates; no versioning policy |
| Upstream indifferent or external | High (generic or non-core downstream) | Any | [Conformist](catalog/10-context-mapping.md#conformist) | Translation would cost more than it saves | Conformity creeping into the core |
| Upstream indifferent or external | Low (core downstream) | Any; especially high upstream churn | [Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer) | Protects the core's language; absorbs churn in one place | Business logic in the ACL; synchronous fragility |
| Anyone; little needed from upstream | n/a | n/a | [Separate Ways](catalog/10-context-mapping.md#separate-ways) | Integration costs more than it buys | Data that must stay consistent (prices, consents) |
| Upstream has no coherent model | Low | Low upstream change, high risk per change | [Big Ball of Mud](catalog/10-context-mapping.md#big-ball-of-mud) boundary + ACL + strangler | Contain, then extract | Modeling inside the mud; big-bang rewrite |
| Industry partners, regulators | Low | Slow (standards bodies) | Industry Published Language + ACL | Neutral third-party language | Leaking the standard's bloat into the domain |

## Decision tree

```text
Do we need data or behavior from the other context?
  barely -> SEPARATE WAYS (record the cost argument in an ADR)
  yes -> Does the other side have a coherent model?
    no  -> BIG BALL OF MUD boundary; integrate via ACL; plan strangler extraction
    yes -> Is power shared and are goals joint?
      yes, interface still moving      -> PARTNERSHIP (with an exit date)
      yes, tiny stable overlap         -> SHARED KERNEL (kept small, joint tests)
      no  -> Will the upstream plan for our needs?
        yes, few consumers              -> CUSTOMER-SUPPLIER + consumer-driven contracts
        it serves everyone the same way -> consume its OHS/PL, then ask the next question
        no                              -> ask the next question
          Is our context core, or easily distorted by their model?
            yes -> ANTICORRUPTION LAYER
            no  -> CONFORMIST
```

## Notation and edge records

Annotate every edge ([Context Map](catalog/10-context-mapping.md#context-map)):

| Mark | Meaning | Placed on |
|---|---|---|
| U / D | Upstream (influence flows from it) / Downstream (absorbs changes). Not "data flows this way" | Ends of the edge |
| OHS, PL, S (Supplier) | Upstream-side patterns | U end |
| ACL, CF (Conformist), C (Customer) | Downstream-side patterns | D end |
| P, SK | Partnership, Shared Kernel: symmetric, no U/D | Both ends |
| SW | Separate Ways: no edge, or an explicit annotation that absence is a decision | Between the boxes |
| BBM | Big Ball of Mud | On the context box |

Text form: `[Identity] U:OHS,PL --> D:ACL [Collaboration]`. Context Mapper CML (extension) writes the same as `IdentityContext [U,OHS,PL] -> [D,ACL] CollaborationContext`.

Edge record template (keep next to the map in version control):

```text
EDGE: <Upstream> -> <Downstream>        date: <yyyy-mm-dd>   state: as-is | to-be
Direction:        U=<context>  D=<context>   (or symmetric)
Pattern(s):       U: <OHS/PL/Supplier>   D: <ACL/Conformist/Customer>   or P / SK / SW
Translation:      <upstream concept> -> <downstream concept>  (e.g. User in role Moderator -> Moderator)
Mechanism:        RPC | REST | messaging | notification feed | shared DB | file drop
Contract artifact:<OpenAPI / AsyncAPI / schema registry subject / Pact pacts / kernel module>
Team dynamics:    owners, upstream responsiveness, escalation path, shared authority?
Failure behavior: what the downstream does when upstream is down or changes
Review trigger:   <date or event that should prompt re-evaluation>
```

Mechanism is secondary. "Kafka" is not a relationship: two contexts on Kafka may be Conformist, Customer-Supplier or OHS/PL.

## Combining patterns on one edge

- Upstream and downstream patterns combine. The common healthy edge is **U: OHS/PL (often also Supplier) -> D: ACL**, as in SaaSOvation ([the SaaSOvation map](catalog/10-context-mapping.md#the-saasovation-map)).
- Customer-Supplier describes the team relationship; OHS/PL describes the interface. Both can sit on one edge.
- A good OHS/PL keeps the downstream ACL thin. A bad or absent one makes the ACL thick.
- Conforming to a good Published Language (an industry standard) is low-risk; conforming to a vendor's internal model is not.
- One pair of contexts can have different relationships on different flows. Record each flow if they differ.

## Relationship by subdomain class

Let the downstream's classification decide how much protection to buy ([Subdomains](catalog/09-bounded-contexts-and-subdomains.md#subdomains)):

| Downstream context is | Upstream is | Default |
|---|---|---|
| Core | Anything you do not control | ACL. Never Conformist |
| Core | A sibling team that plans for you | Customer-Supplier + ACL (thin) |
| Supporting | Vendor or platform | Conformist, or thin ACL if the model is awkward |
| Generic | Vendor | Conformist |
| Any, upstream of many | (you are upstream) | Invest in OHS/PL |
| Any | Legacy mess | BBM boundary + ACL |

The core domain is usually downstream of everything, so it is the context that most needs ACLs.

## Choosing the integration mechanism

Vernon's comparison ([RPC vs. RESTful resources vs. messaging](catalog/10-context-mapping.md#rpc-vs-restful-resources-vs-messaging)), tied to relationships:

| Mechanism | Coupling | Fits | Avoid when |
|---|---|---|---|
| RPC (gRPC today) | Temporal; tends to expose internal model as methods | Customer-Supplier with a responsive upstream; low latency needs | The downstream must keep working when upstream is down |
| RESTful resources with custom media types | Synchronous, but representations decoupled from the model; cacheable | OHS for queries ("is this user in this role?") | Core use cases on the critical path to an unreliable upstream |
| Messaging (domain events, commands via broker) | Temporal decoupling, highest autonomy; eventual consistency | OHS/PL for many consumers; ACLs that project upstream state locally | The business cannot tolerate the lag |
| Notification feed (pollable, archived, cacheable event log over HTTP) | Messaging-style decoupling over plain HTTP; producer keeps no subscriber state | Slow or external consumers who can't join the broker; catch-up from history | Low-latency reactions are required |
| Shared database | Highest coupling; a hidden Shared Kernel | Rarely; temporary during migration with an explicit table list | Almost always |

Rules: publish facts, not commands; translate on receipt; expect duplicates and reordering; publish from an outbox or event store ([Event-Driven Architecture](catalog/02-architecture.md#event-driven-architecture)). Choose event payload style deliberately: thin notification (runtime coupling, callbacks) vs. event-carried state transfer (schema coupling, autonomy) ([Events as the Backbone of Strategic Design](catalog/07-domain-events.md#events-as-the-backbone-of-strategic-design)). Separate internal domain events from published integration events.

## How relationships evolve

Relationships change; date the map and expect movement.

| From | To | Trigger |
|---|---|---|
| Partnership | Customer-Supplier or OHS/PL | Interface stabilizes; discovery is over |
| Customer-Supplier | OHS/PL | Supplier now has many customers; bespoke negotiation no longer scales |
| Customer-Supplier | Conformist or ACL (honest relabel) | Supplier stops prioritizing your requests |
| Conformist | ACL | Downstream turns out to be core, or upstream churn keeps breaking you |
| Shared Kernel | Published Language | A third or fourth team starts depending on the "kernel" |
| Big Ball of Mud + ACL | Clean contexts | Strangler extraction completes capability by capability |
| Any | Separate Ways | Integration cost exceeds benefit; record the ADR |
| Permanent Partnership | Merge contexts (or teams) | The teams must always co-plan: the boundary is probably wrong |

## Team Topologies overlay (extension)

Team Topologies (Skelton and Pais, 2019) is not DDD canon, but its interaction modes describe the team side of the same edges ([overlay table](catalog/10-context-mapping.md#team-topologies-interaction-modes-vs-context-map-relationships)):

| Context-map relationship | Natural interaction mode |
|---|---|
| Partnership | Collaboration (expected to be temporary) |
| Shared Kernel | Collaboration, sustained and narrow |
| Customer-Supplier | X-as-a-Service with a feedback channel |
| OHS + PL | X-as-a-Service (mature platform end state) |
| Conformist | X-as-a-Service, consumer without influence |
| ACL | X-as-a-Service at the boundary; facilitating while it is built |
| Separate Ways | None |

## Mapping the as-is state

Map what is before what should be ([Context Mapping as a Discovery Tool](catalog/10-context-mapping.md#context-mapping-as-a-discovery-tool)). Walk two or three real flows end to end with the people who build and run the systems. Interview questions per hop:

1. Which system or model handles this step? Who owns it?
2. How does data get here: call, event, file, shared table, a person re-typing?
3. Who translates, and where does the translation live (code, spreadsheet, someone's head)?
4. What happened last time the other side changed? How did you find out?
5. When you need a change from them, how long does it take? Who decides?
6. What happens to this step when the other system is down?
7. What does this field mean? (If nobody can answer, suspect a Big Ball of Mud.)

Discovery signals:

| Signal | Likely relationship |
|---|---|
| "In their system that's called..." | A boundary, possibly an unacknowledged ACL |
| Recurring cross-team syncs | Partnership |
| Requests waiting months | Conformist wearing a Customer-Supplier label |
| Shared database or shared library | Shared Kernel, agreed or not |
| Nobody knows what a field means | Big Ball of Mud |
| Cross-context outages | Synchronous, fragile edges |

## Verifying the map against evidence

A drawn map is a hypothesis. Check it:

- **Runtime:** service-mesh or OpenTelemetry dependency graphs, broker topic consumers, schema-registry subjects and their consumers, database grants.
- **Code:** cross-context imports via ArchUnit (JVM), dependency-cruiser or eslint-plugin-boundaries (TS), NetArchTest (.NET), `cargo` workspace dependency graphs (Rust), Go module imports. Grep for upstream client types inside domain packages.
- **Contracts:** each edge should point to an artifact (OpenAPI, AsyncAPI, Pact, kernel module). An edge without one is unmanaged.

Undrawn edges found in evidence are the most valuable finding: integrations nobody manages.

## ACL design checklist

Structure ([Anticorruption Layer](catalog/10-context-mapping.md#anticorruption-layer); worked code in [Vernon's CollaboratorService](catalog/10-context-mapping.md#vernons-collaboratorservice)):

- [ ] The port is a domain-owned interface in the downstream's language (often a domain service: `CollaboratorService.moderatorFrom(...)`).
- [ ] The implementation lives in the adapter/infrastructure layer, as **Facade** (simplify upstream access), **Adapter** (convert interface/protocol) and **Translator** (convert data and concepts).
- [ ] The translator reads the upstream's Published Language (media type, schema), not the upstream's internal classes.
- [ ] Translation produces downstream concepts, which may not exist upstream ("user in role Moderator" becomes `Moderator`).
- [ ] No business rules in the ACL; translation only.
- [ ] No upstream DTOs, exceptions or status codes leak past the port. Domain code never catches upstream exceptions.
- [ ] Generated upstream client code lives only in the ACL module; an architecture test forbids domain imports of it.
- [ ] Synchronous ACLs: timeouts, circuit breaker, retry with backoff, and a cache or fallback; your availability is otherwise the product of both.
- [ ] Message-based ACLs: idempotent handling (processed-ID table in the same transaction, or naturally idempotent operations), discard stale updates by occurrence time or version, outbox for anything published in turn ([Messaging-based ACLs](catalog/10-context-mapping.md#messaging-based-acls-and-long-running-integration)).
- [ ] Consider projecting upstream state locally (Agile PM's `TeamMember`) so core use cases never call the upstream mid-transaction.
- [ ] Translators tested with recorded upstream payloads (golden files); domain tested against an in-memory fake of the port.
- [ ] Owned by the downstream team. No shared "ACL service" owned by nobody.

## Worked mini-example: freight brokerage

Fictional. A brokerage matches shippers' loads with carriers. Core: Load Matching and pricing. Teams: Matching (core), Carrier Onboarding (supporting), Billing uses a SaaS invoicing product, a 15-year-old TMS (transportation management system) holds shipments, and carriers report via an industry EDI standard.

As-is findings: Matching reads the TMS tables directly; Onboarding's "carrier" and the TMS's "vendor" are the same company with different meanings; Billing requests to the TMS team take a quarter.

```text
 [TMS (BBM)] ----------------shared tables---------------> [Load Matching (core)]       (as-is: hidden SK)
 [Carrier Onboarding] U:Supplier,OHS,PL --> D:Customer,ACL [Load Matching (core)]
 [Invoicing SaaS (generic)] U:OHS --> D:CF [Billing]
 [Carrier EDI (industry PL)] U:PL --> D:ACL [Load Matching (core)]
 [Load Matching] U:OHS,PL (events: LoadTendered, LoadDelivered) --> D:CF [Billing]
 [Marketing site] SW [Carrier Onboarding]    (copy the public carrier count; no integration)
```

To-be changes and reasons:

| Edge | As-is | To-be | Why |
|---|---|---|---|
| TMS -> Load Matching | Shared tables | BBM boundary + ACL via CDC-translated events; strangle shipment tracking out | Core must not inherit the TMS model; shared tables are an unmanaged kernel |
| Onboarding -> Matching | Ad hoc REST | Customer-Supplier with Pact contracts, ACL translating `Carrier` into Matching's `Capacity Provider` | Sibling teams under one VP; core's needs should win |
| Invoicing SaaS -> Billing | Conformist | Keep Conformist | Generic; translation would not pay back |
| Matching -> Billing | Billing reads Matching's DB | OHS/PL events | Matching will soon have three consumers |
| EDI -> Matching | Parsing inside domain classes | ACL; EDI types confined to the adapter | Industry PL is fine on the wire, not in the core |

Related: [strategic-design-guide.md](strategic-design-guide.md), [pattern-selector.md](pattern-selector.md), [tradeoffs.md](tradeoffs.md), [review-checklist.md](review-checklist.md). For service extraction and sagas, see the `microservices-patterns` skill; for message-level translation and idempotent receivers, see the `enterprise-integration-patterns` skill.
