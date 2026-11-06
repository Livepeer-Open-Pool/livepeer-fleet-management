# Context Mapping

A [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context) keeps a model coherent inside its boundary, but no context lives alone. Each one exchanges data, events and commands with others, and every exchange is an agreement between two models and, more importantly, between two teams. Context mapping makes those agreements explicit. It names the relationship on each integration edge, says which side is upstream (its changes flow down) and which is downstream (it absorbs those changes), and records the translation that happens at the seam. The patterns below come as a vocabulary: Partnership, Shared Kernel and Customer-Supplier describe how teams cooperate; Conformist, Anticorruption Layer and Separate Ways describe how a downstream team protects itself (or decides not to); Open Host Service and Published Language describe how an upstream team serves many consumers at once; and Big Ball of Mud names the territory where no model holds. Read them as a set. The value lies in choosing among them on purpose rather than drifting into one by accident.

**Patterns in this file:**

- [Context Map](#context-map)
- [Partnership](#partnership)
- [Shared Kernel](#shared-kernel)
- [Customer-Supplier Development](#customer-supplier-development)
- [Conformist](#conformist)
- [Anticorruption Layer](#anticorruption-layer)
- [Open Host Service](#open-host-service)
- [Published Language](#published-language)
- [Separate Ways](#separate-ways)
- [Big Ball of Mud](#big-ball-of-mud)
- Closing sections: [Choosing a Relationship](#choosing-a-relationship) and [Context Mapping as a Discovery Tool](#context-mapping-as-a-discovery-tool)

---

## Context Map

> **Intent:** Document every bounded context in play and the relationship between each pair that interacts, with the translation and team dynamics on each edge, so that integration decisions are made deliberately.
> **Sources:** Evans ch. 14; Vernon ch. 3; DDD Reference

### Problem

Teams draw boxes around "services" and assume the boundaries are self-explanatory. Then the symptoms appear. A field called `status` means one thing in billing and another in fulfilment, and nobody knows which meaning a report is using. A downstream team learns of an upstream change from a production incident. Two teams each believe the other owns the customer record. An architect's "target state" diagram shows clean arrows, while the real system shares a database through a nightly CSV export that nobody documented. Without a map, every integration is negotiated afresh, the same translation bugs recur, and the political realities (who can say no to whom) stay invisible until a deadline exposes them.

### Forces

- Each team wants autonomy inside its own context, yet the business process crosses contexts.
- Models diverge naturally, so translation is unavoidable. The question is where it lives and who pays for it.
- Organizational power is uneven. Some upstreams will not change for you, whatever the architecture diagram says.
- An honest map can be politically uncomfortable, because it shows dependencies people would rather not admit to.
- A map that tries to be complete becomes enterprise-architecture shelfware; a map that is too thin hides the risky edges.

### Solution

Identify each model in play and draw its boundary. Name each context, and make its name part of the [Ubiquitous Language](01-knowledge-and-language.md#ubiquitous-language). For every point of contact, record:

1. **Direction.** Mark the upstream side **U** and the downstream side **D**. Upstream does not mean "data flows this way". It means *influence* flows this way: the upstream's model decisions affect the downstream, but not the other way round.
2. **Relationship pattern.** Which pattern from this file governs the edge: Partnership, Shared Kernel, Customer-Supplier, Conformist, ACL, OHS, PL, Separate Ways or Big Ball of Mud. Upstream-side patterns (OHS, PL, Supplier) go on the U end; downstream-side patterns (ACL, Conformist, Customer) go on the D end. Symmetric patterns (Partnership, Shared Kernel) have no U/D.
3. **Translation.** What concept becomes what at the boundary (for example, an Identity and Access `User` playing a `Role` becomes a Collaboration `Moderator`).
4. **Mechanism.** RPC, REST, messaging, shared database or file drop. This is secondary to the relationship, but it matters operationally.
5. **Team dynamics.** Who owns each side, how responsive the upstream is, and where the escalation path goes.

#### The SaaSOvation map

Vernon's SaaSOvation runs three contexts. Identity and Access (IdOvation) is a generic subdomain extracted after the CollabOvation team made the mistake of tangling users and permissions into their collaboration model. Collaboration (CollabOvation) is a supporting subdomain. Agile Project Management (ProjectOvation) is the [Core Domain](11-distillation.md#core-domain).

```
                 +----------------------------------------------+
                 |  Identity and Access Context  (IdOvation)    |
                 |  Generic subdomain                           |
                 |  Tenant, User, Group, Role                   |
                 +----------------------------------------------+
                    U | OHS / PL                  U | OHS / PL
                      | REST resources,             | domain-event notifications
                      | custom media types          | (notification log + messaging)
                      |                             |
                    D | ACL                         |
 +--------------------v--------------------+        |
 |  Collaboration Context  (CollabOvation) |        |
 |  Supporting subdomain                   |        |
 |  Forum, Discussion, Post, Calendar;     |        |
 |  Collaborator: Author, Moderator,       |        |
 |  Participant, Owner, Creator            |        |
 +-----------------------------------------+        |
                    U | OHS / PL                    |
                      | command + event messages    |
                      | (long-running process)      |
                      |                             |
                    D | ACL                       D | ACL
 +--------------------v-----------------------------v-----------+
 |  Agile Project Management Context  (ProjectOvation)          |
 |  Core Domain                                                 |
 |  Product, BacklogItem, Release, Sprint, Task;                |
 |  TeamMember, ProductOwner (local projections of IdOvation)  |
 +--------------------------------------------------------------+

 Team dynamics on each edge:
  IdOvation -> CollabOvation : platform-like upstream serving many tenants and apps;
                               CollabOvation has little leverage, so it protects itself with an ACL.
  IdOvation -> ProjectOvation: same upstream; the core team cannot wait on IdOvation releases,
                               so it consumes events asynchronously and keeps local TeamMember state.
  CollabOvation -> ProjectOvation: sibling teams under one product org; effectively Customer-Supplier,
                               with ProjectOvation as the customer whose needs shape CollabOvation's backlog.
```

The same map as Mermaid, for renderers that support it:

```mermaid
flowchart TB
    IAM["Identity and Access<br/>(generic)"]
    COL["Collaboration<br/>(supporting)"]
    APM["Agile PM<br/>(core)"]
    IAM -- "U: OHS/PL (REST) → D: ACL" --> COL
    IAM -- "U: OHS/PL (events) → D: ACL" --> APM
    COL -- "U: OHS/PL (messages) → D: ACL" --> APM
```

Notice what the map tells a newcomer immediately. The Core Domain is downstream of everything, so it must defend itself with ACLs, which is why ProjectOvation never imports an IdOvation class. The generic subdomain sits furthest upstream and serves everyone through a single Open Host Service rather than bespoke integrations.

#### Relationships are organizational before they are technical

Each pattern encodes a power arrangement:

| Relationship | Who holds power | Social contract |
|---|---|---|
| Partnership | Shared | "We succeed or fail together; we plan together." |
| Shared Kernel | Shared, with a veto each | "Neither of us changes this without the other." |
| Customer-Supplier | Downstream has a voice | "Your needs go on our backlog, negotiated like any customer's." |
| Conformist | Upstream, absolutely | "We take what we get." |
| Anticorruption Layer | Upstream, but downstream refuses to be shaped by it | "We take what we get, then translate it into our own terms." |
| Open Host Service / Published Language | Upstream, by design | "We serve everyone the same contract; we version it responsibly." |
| Separate Ways | Nobody | "Integration isn't worth the cost." |
| Big Ball of Mud | Nobody, effectively | "Nobody can change this safely." |

Mapping the relationship that *actually* exists, not the one in the org chart, is the point. If your "supplier" has ignored your last four requests, the honest label on that edge is Conformist or ACL, and your plans should reflect that.

#### Team Topologies: interaction modes vs. context-map relationships

Skelton and Pais's *Team Topologies* (2019) defines three team interaction modes: **collaboration** (two teams work closely together for a bounded period), **X-as-a-Service** (one team consumes what another provides, with minimal coordination) and **facilitating** (one team helps another learn or adopt something). The two vocabularies describe the same phenomena from different angles: context maps describe the *model* relationship, and interaction modes describe the *team* relationship. Aligning them is a direct application of Conway's Law.

| Context-map relationship | Natural interaction mode | Notes |
|---|---|---|
| Partnership | Collaboration | Team Topologies treats collaboration as *temporary*: high bandwidth, high cost. A permanent Partnership is a smell that the boundary is wrong. |
| Shared Kernel | Collaboration (sustained, narrow) | Works only while the kernel is small; otherwise it becomes a cognitive-load problem for both teams. |
| Customer-Supplier | X-as-a-Service, with a feedback channel | The supplier is often a platform team; customers are stream-aligned teams. |
| Open Host Service + Published Language | X-as-a-Service | The mature end state for a platform team: a self-service, documented contract. |
| Conformist | X-as-a-Service (consumer with no influence) | Typical when consuming a SaaS vendor or a large internal platform. |
| Anticorruption Layer | X-as-a-Service on the boundary; facilitating while it is being built | An enabling team often helps a stream-aligned team design the ACL in front of a legacy system. |
| Separate Ways | None | Deliberately no interaction. |
| Big Ball of Mud | Usually no healthy mode | Often owned by a "complicated subsystem" or legacy team in all but name. |

The practical lesson is that interaction modes should *change over time*. Two teams in Partnership while discovering a new capability should graduate to Customer-Supplier or OHS once the contract stabilizes. A context map dated last quarter that still shows Partnership everywhere tells you the teams never moved on.

### Evans vs. Vernon

Evans introduces the Context Map in ch. 14 as a document of the *existing* terrain, with emphasis on the translation between models. He also discusses "transformations" between relationships (for example, merging two contexts or phasing out a legacy system), and stresses that the map must reflect reality, not aspiration. Vernon's ch. 3 makes the map concrete and lightweight: draw it on a whiteboard, put it on the wall, and annotate the U/D direction and the pattern at each end. His book popularized the U/D notation that most teams now use. He also insists that the map should show organizational and political relationships, not only technical ones, and he uses SaaSOvation's own history (the extraction of Identity and Access) to show how a map reveals design mistakes. Modern practice adds tooling (Context Mapper DSL), the DDD Crew's context-mapping cheat sheet, and the explicit Team Topologies overlay.

### Proper Use Cases

- **Onboarding an architect to a 40-service estate:** an annotated map tells them in an hour which edges are fragile (Conformist to a vendor) and which are robust (OHS with versioned schemas).
- **Before a microservices decomposition:** mapping the monolith's implicit contexts reveals which "services" would share a kernel and which would need an ACL, before any code moves.
- **Planning a re-org:** overlaying team ownership on the map shows where a proposed team split would cut through a single model, creating a Shared Kernel nobody wants.
- **Vendor selection:** adding a candidate SaaS product as a box shows immediately whether you would be Conformist to it and what translation the core domain would need.
- **Incident retrospectives:** when an upstream schema change broke three consumers, the map shows which edges lacked a Published Language or contract tests.
- **Explaining delivery risk to leadership:** "Our Core Domain is Conformist to the ERP team, who release twice a year" is a sentence executives understand.

### When Not to Use / Pitfalls

- **Aspirational maps.** Drawing the to-be state and calling it the map hides the actual coupling. Map as-is first (see [Context Mapping as a Discovery Tool](#context-mapping-as-a-discovery-tool)).
- **Mapping technology instead of models.** "Kafka" is not a relationship. Two contexts connected through Kafka might be Conformist, Customer-Supplier or OHS/PL.
- **One relationship per pair, forever.** A pair of contexts can have different relationships on different flows, and relationships change. Date the map.
- **Shelfware.** A 60-box Visio diagram maintained by an architecture team nobody talks to. Keep it small, visible and owned by the teams.
- **Ignoring politics.** If the map says Customer-Supplier but the supplier never prioritizes your requests, the map is lying.

### Implementation Notes

- Keep the canonical map as text in version control (Context Mapper CML, Structurizr DSL, or Mermaid in the repo's `docs/`), so it is reviewed like code.
- Enforce the map in code. ArchUnit (JVM), dependency-cruiser (TypeScript) or NetArchTest (.NET) rules can forbid imports from another context's packages except through its published contract module.
- Generate parts of the map from reality: service-mesh telemetry, schema-registry subject ownership and OpenTelemetry service graphs show actual edges, which you can diff against the drawn map.
- Record each edge's contract artifact (OpenAPI file, AsyncAPI file, Pact broker entry) next to the map.

### Related Patterns

- [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context): the nodes of the map.
- [Subdomains](09-bounded-contexts-and-subdomains.md#subdomains): classifying nodes as core, supporting or generic drives which relationships you can tolerate.
- [Core Domain](11-distillation.md#core-domain): the context that most deserves ACL protection.
- Service per Team (see the `microservices-patterns` skill): the team-ownership overlay on the map.
- Decompose by Subdomain (see the `microservices-patterns` skill): uses the map to draw service boundaries.

---

## Partnership

> **Intent:** When two contexts' teams will succeed or fail together, establish a relationship of coordinated planning and jointly managed integration, with neither side dominant.
> **Sources:** Vernon ch. 3; DDD Reference (formally added in the 2015 edition)

### Problem

Two teams build features that only deliver value together, such as a new checkout flow and the payment orchestration behind it. If they treat each other as distant upstream and downstream, one waits on the other's release train, interface changes arrive late, and each blames the other when the joint feature slips. Formal Customer-Supplier negotiation is too slow for the pace of change, and a Shared Kernel would over-couple models that really are different.

### Forces

- Both teams' goals depend on the joint outcome, so the incentives are already aligned.
- The interface between them is still changing quickly, because both sides are discovering the domain.
- Coordination is expensive: shared planning, synchronized releases, joint testing.
- The relationship must be voluntary and reciprocal. You cannot impose a partnership on an unwilling upstream.

### Solution

Declare a Partnership. The teams plan together: their iteration or quarterly planning includes a joint session, and features that span both contexts are scheduled as one unit. They manage the integration jointly: the interface is co-owned, integration tests run in both pipelines, and breaking changes are agreed before they are made. Neither team's model is subordinate. Each keeps its own Ubiquitous Language and translates at the boundary, but the translation is designed together.

On a map, a Partnership is drawn as a symmetric edge with no U/D labels, often written `[P]<->[P]`.

**Team dynamics.** Partnership is the most trust-intensive relationship. It typically appears between two teams in the same department under one product leader, or between teams formed together for a strategic initiative. It breaks down when one team's priorities shift (a re-org, a new mandate) and the other is left with commitments it cannot enforce. Make the exit plan explicit: when the interface stabilizes, the relationship should usually become Customer-Supplier or OHS.

In SaaSOvation terms, if CollabOvation and ProjectOvation had launched "discussions on backlog items" as a single joint feature, with both teams still learning what a product discussion was, Partnership would have fit better than the more formal Customer-Supplier arrangement shown on the map.

### Evans vs. Vernon

The 2003 book did not name Partnership. Vernon's 2013 list of Context Map relationships already includes it, reflecting Evans's evolving thinking at the time, and the 2015 *DDD Reference* formalized it. The *Reference* frames it around teams that succeed or fail together and calls for coordinated planning and joint integration management. Modern practice links it to Team Topologies' "collaboration" mode, with the important caveat that collaboration is expected to be temporary.

### Proper Use Cases

- **Launching a new capability spanning two contexts**, for example "buy now, pay later" touching both Checkout and Credit Decisioning.
- **Two teams created together for a strategic bet**, such as a new marketplace's Listing and Search contexts in the first six months.
- **A core domain and its immediate supporting context during discovery**, such as Agile PM and Collaboration when designing product discussions.
- **Regulatory deadlines** where two contexts must change in lockstep, for example ISO 20022 migration in Payments and Reconciliation.
- **Splitting a context** into two: for a period after the split, the halves remain partners while their models drift apart.

### When Not to Use / Pitfalls

- **Partnership as a euphemism.** Calling a lopsided relationship a "partnership" hides the fact that one team is really Conformist.
- **Permanent Partnership.** If two teams must always co-plan, consider whether they are really one context, or one team.
- **Scaling beyond two or three teams.** A web of partnerships becomes a coordination tax. Use OHS instead.
- **Partnership across company boundaries without contracts.** Business incentives diverge; put an explicit Customer-Supplier or OHS arrangement in place.

### Implementation Notes

- Co-own the integration contract in one repository, with both teams listed in CODEOWNERS for the contract files.
- Run each other's contract tests in both CI pipelines, and require a green cross-build before release.
- Use feature flags so that joint features can be merged continuously and released together.
- Put a review date on the partnership (for example, "re-evaluate at the end of Q2") so it doesn't drift into permanence.

### Related Patterns

- [Shared Kernel](#shared-kernel): even tighter coupling, with shared model code.
- [Customer-Supplier Development](#customer-supplier-development): the usual destination when a partnership stabilizes.
- [Continuous Integration](09-bounded-contexts-and-subdomains.md#continuous-integration): the internal discipline partners extend across teams.

---

## Shared Kernel

> **Intent:** Have two teams share an explicitly bounded, small subset of the model (and its code or schema) that neither changes without consulting the other.
> **Sources:** Evans ch. 14; Vernon ch. 3; DDD Reference

### Problem

Two contexts duplicate the same concepts, for example a `Money` type, a `TenantId`, or a core set of event definitions, and the copies drift. One team adds a currency-rounding rule that the other never gets; reconciliation reports disagree by fractions of a cent. Full integration into a single context is too much, because the teams work on genuinely different problems. Yet the duplication of a tightly related core is causing defects.

### Forces

- Sharing removes duplication and translation for the shared concepts.
- Sharing couples release cycles. A change to the kernel requires both teams to test and agree.
- The kernel tends to grow, because "just add it to the shared library" is always the easy path.
- Teams need a high level of trust and communication to keep a joint asset healthy.

### Solution

Designate a small, explicit kernel: the model elements, code, and possibly database schema both teams will share. Keep it as small as you can. Changes require agreement from both teams, and the kernel has its own test suite that both teams run in their CI builds. Evans emphasizes that the kernel needs frequent integration between the teams (more often than their normal internal CI rhythm), so that a divergence is caught within days, not at release time.

```
 +-------------------+          +-------------------+
 |  Context A        |          |  Context B        |
 |        +----------+----------+----------+        |
 |        |      Shared Kernel             |        |
 |        |  TenantId, Money, Currency,    |        |
 |        |  event envelope types          |        |
 |        +----------+----------+----------+        |
 +-------------------+          +-------------------+
          no U/D: symmetric, [SK]<->[SK]
```

A good kernel in practice contains [Standard Types](03-entities-and-value-objects.md#standard-types) and identity [Value Objects](03-entities-and-value-objects.md#value-objects), not behaviour-heavy entities:

```kotlin
// saasovation-kernel: versioned, jointly owned by Collaboration and Agile PM teams
package com.saasovation.kernel

@JvmInline value class TenantId(val id: String) {
    init { require(id.isNotBlank()) { "TenantId must not be blank" } }
}

data class FullName(val first: String, val last: String) {
    fun asFormattedName() = "$first $last"
}

data class EmailAddress(val address: String) {
    init { require(EMAIL.matches(address)) { "Invalid email: $address" } }
    companion object { private val EMAIL = Regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$") }
}
```

**Team dynamics.** A Shared Kernel is a joint asset with joint veto power. It works between teams that sit close together and talk daily. Between distant teams it becomes a hostage situation: one team cannot ship because the other has not reviewed a kernel change. Watch for the kernel becoming a "common" library that a third, fourth and fifth team start depending on. At that point it is no longer a kernel between two partners but an unmanaged Published Language.

### Evans vs. Vernon

Evans presents Shared Kernel as a middle ground between full Continuous Integration in one context and Separate Ways, and stresses the need for joint testing and frequent integration. Vernon covers it briefly in ch. 3 and is noticeably cautious; SaaSOvation does not use one, preferring ACLs and published contracts. Modern practice has largely followed Vernon. Teams treat shared model libraries with suspicion in microservices, keeping kernels to identity types and envelopes, and they use monorepos with code-owner rules when they do share.

### Proper Use Cases

- **Identity and money types** shared by two teams in the same product, such as `TenantId` and `Money` across Collaboration and Agile PM.
- **A domain event envelope and its metadata** (event ID, occurredOn, tenant, causation ID) shared by sibling contexts, while the event payloads stay context-owned.
- **Two contexts carved from one monolith** that still share a few tables during migration, with an explicit list of shared tables and joint ownership.
- **A scientific or engineering calculation library** (for example, a pricing curve) used identically by Trading and Risk, maintained jointly.
- **The cargo-shipping `Location` and `UnLocode` value types** shared between Booking and Handling contexts that are owned by sibling teams.

### When Not to Use / Pitfalls

- **The "common" library.** A shared `domain-model.jar` with `Customer`, `Order` and `Product` entities used by twelve services is a distributed monolith, not a kernel.
- **Sharing entities with behaviour.** Behaviour changes for one team's reasons break the other.
- **Sharing across organizational distance.** Different departments, time zones or companies: use OHS/PL instead.
- **No joint test suite.** Without one, the "shared" kernel silently forks.
- **Shared database tables as a default.** Shared schemas are kernels too, and the most dangerous kind, because nobody sees the coupling in code review.

### Implementation Notes

- Package the kernel as its own module with semantic versioning, or as a directory in a monorepo with CODEOWNERS requiring both teams' approval.
- Use language features that keep it data-only: Kotlin value classes, Java records, TypeScript branded types, C# `readonly record struct`.
- Run ArchUnit or dependency-cruiser rules that forbid the kernel from depending on either context.
- Add a "kernel size" check to architecture review; growth needs a reason.

### Related Patterns

- [Partnership](#partnership): a Shared Kernel usually lives inside a partnership-level relationship.
- [Published Language](#published-language): what a kernel should become if more teams need it.
- [Standard Types](03-entities-and-value-objects.md#standard-types): the safest content for a kernel.
- [Continuous Integration](09-bounded-contexts-and-subdomains.md#continuous-integration): the discipline the kernel requires across teams.

---

## Customer-Supplier Development

> **Intent:** When one team's context depends on another's, make the downstream team a real customer whose needs are negotiated into the upstream team's planning and backed by automated acceptance tests.
> **Sources:** Evans ch. 14 (as "Customer/Supplier Development Teams"); Vernon ch. 3; DDD Reference

### Problem

A downstream team depends on an upstream service, but the upstream team has no obligation to it. Downstream requests sit in a backlog nobody reads. The upstream ships changes that break the downstream, which finds out in staging (or production). The downstream team responds by building workarounds, scraping data, or duplicating upstream logic, and both models degrade. Or the opposite happens: the upstream team is so afraid of breaking consumers that it freezes its model.

### Forces

- The upstream team has its own goals and its own stakeholders.
- The downstream team cannot succeed without upstream changes.
- Both teams usually report to the same management chain, so arbitration is possible.
- Upstream changes need to be safe for downstreams without paralysing upstream evolution.

### Solution

Establish a clear customer relationship. Downstream requirements are represented in the upstream team's planning, with real priority negotiated against the upstream's other work, the way any customer's requests are. Evans adds the critical mechanism: jointly developed **automated acceptance tests**, written with the customer's expectations and run in the supplier's build. The supplier can then change anything it likes as long as those tests stay green, and the customer gets early warning of anything that would break.

```
   [ Supplier: Collaboration ]  U  ---------------->  D  [ Customer: Agile PM ]
        backlog includes Agile PM requests
        CI runs Agile PM's contract tests
        breaking changes negotiated and versioned
```

In modern terms, the acceptance tests are **consumer-driven contracts**. The customer publishes its expectations; the supplier verifies them on every build.

```typescript
// Agile PM (customer) contract for Collaboration's CreateExclusiveDiscussion handling
// Verified in Collaboration's CI via the Pact broker.
const messagePact = new MessageConsumerPact({
  consumer: "agile-pm",
  provider: "collaboration",
});

it("receives DiscussionStarted with exclusive discussion details", () =>
  messagePact
    .expectsToReceive("a DiscussionStarted event for an exclusive product discussion")
    .withContent({
      tenantId: like("T-123"),
      discussionId: like("D-789"),
      exclusiveOwner: like("P-456"),   // ProductId, opaque to Collaboration
      subject: like("Backlog discussion"),
    })
    .verify(synchronousBodyHandler(body => DiscussionStartedTranslator.toDescriptor(body))));
```

**Team dynamics.** Customer-Supplier works only when there is a shared authority that can resolve priority conflicts, typically a common manager or product leader. Evans notes that it suits teams under the same management; across company lines, the "customer" has leverage only if there is a commercial contract. The relationship has to be honest about power. If the supplier is a platform team serving 30 customers, no single customer gets bespoke attention, and the relationship should evolve toward OHS. If the customer is the Core Domain, its needs should win most priority calls. That is part of what designating a core domain means.

### Evans vs. Vernon

Evans names it "Customer/Supplier Development Teams" and emphasizes the shared acceptance tests and the managerial preconditions. The *DDD Reference* shortens the name to "Customer/Supplier Development". Vernon keeps the pattern essentially as Evans describes it and shows it inside SaaSOvation's map, where the supplier also offers an OHS. In practice the two patterns commonly sit on the same edge: Customer-Supplier describes the team relationship, and OHS/PL describes the interface. Modern practice replaced hand-rolled acceptance suites with consumer-driven contract tooling (Pact, Spring Cloud Contract) and schema-registry compatibility checks.

### Proper Use Cases

- **Agile PM (customer) and Collaboration (supplier)** in SaaSOvation: product discussions require Collaboration features that Agile PM needs on its schedule.
- **A checkout team depending on the pricing team** in the same e-commerce organization, with a shared VP who arbitrates priorities.
- **A mobile app team as customer of a backend-for-frontend team**, with contract tests run in the BFF's CI.
- **Cargo booking as customer of the routing team**: Booking needs new route constraints (hazardous-material restrictions) expressed in the RouteSpecification it sends.
- **An internal data-platform team supplying curated datasets** to analytics consumers, with data contracts verified in the producer's pipeline.

### When Not to Use / Pitfalls

- **No shared authority.** Without someone who can say "this request matters more", the customer is a petitioner. Model it honestly as Conformist or ACL.
- **Too many customers.** Bespoke negotiation with each one does not scale. Move to OHS/PL.
- **Contract tests that test the provider's internals** rather than the customer's actual needs, which makes them brittle and resented.
- **Customer as dictator.** A customer that designs the supplier's model leaks its language upstream.

### Implementation Notes

- Pact (HTTP and message pacts), Spring Cloud Contract or Specmatic for executable contracts, with a broker gating supplier deployments (`can-i-deploy`).
- For event streams, schema-registry compatibility modes (BACKWARD, FULL) act as an automated contract on payload shape; contract tests cover semantics.
- Put a standing "customer requests" lane on the supplier's board with an agreed service-level expectation for triage.

### Related Patterns

- [Open Host Service](#open-host-service): where Customer-Supplier goes when the customer count grows.
- [Conformist](#conformist): what Customer-Supplier collapses into when the supplier stops listening.
- [Core Domain](11-distillation.md#core-domain): decides whose needs win priority disputes.
- Forward and Backward Compatibility (see the `designing-data-intensive-applications` skill): the technical basis for non-breaking supplier changes.

---

## Conformist

> **Intent:** When the upstream team has no motivation to accommodate you and translation is not worth its cost, adopt the upstream model wholesale in your context.
> **Sources:** Evans ch. 14; Vernon ch. 3; DDD Reference

### Problem

The downstream team needs data from an upstream that will not change for it: a large vendor package, a government interface, or an internal platform with dozens of consumers. The team designs an elegant model of its own and spends months translating to and from the upstream's model, constantly chasing upstream changes. Or, worse, it half-translates: some code uses its own terms and some uses the upstream's, and the context ends up with no coherent language at all.

### Forces

- The upstream will not change for you, so Customer-Supplier is not available.
- Translation is expensive to build and maintain, especially against a large, evolving model.
- Conformity simplifies integration enormously: no mapping, no impedance mismatch.
- Conformity limits your model to the upstream's concepts and couples you to its changes.
- The upstream's model may be good (an industry standard) or bad (a legacy accident).

### Solution

Eliminate translation by adopting the upstream's model as your own in the relevant area. Use its terms, its structure and its identifiers. Your context's Ubiquitous Language borrows the upstream's language for these concepts. This is a deliberate decision, not a failure, and Evans is explicit that conforming can be the right choice, especially when the upstream model is a mature one.

```java
// Reporting context conforms to the upstream CRM's model for accounts.
// No translation: CRM DTOs are the model here.
public final class PipelineReport {
    public BigDecimal weightedPipeline(List<CrmOpportunity> opportunities) {
        return opportunities.stream()
            .filter(o -> !o.getStageName().equals("Closed Lost"))
            .map(o -> o.getAmount().multiply(o.getProbability().movePointLeft(2)))
            .reduce(BigDecimal.ZERO, BigDecimal::add);
    }
}
```

The decision rule: conform when the upstream model is adequate for your needs and your context is not where your competitive advantage lies. Translate (ACL) when your context *is* core and the upstream model would distort it. Leave (Separate Ways) when you need very little from the upstream.

**Team dynamics.** Conformist is the honest label for "we have no leverage". It is common when integrating with SaaS vendors, other business units, or a powerful central team. The political risk is denial. A team that believes it is in a Customer-Supplier relationship, while the upstream ignores it, will plan features that depend on upstream changes that never arrive. Labelling the edge Conformist on the map resets expectations, and it often becomes the evidence needed to fund an ACL for a core context.

### Evans vs. Vernon

Evans presents Conformist as one of three downstream responses to an indifferent upstream (conform, translate, or go Separate Ways) and notes that conforming to a good model can even improve the downstream design. Vernon treats it briefly and does not use it in SaaSOvation, where each downstream protects itself with an ACL. That choice reflects his emphasis on protecting the core domain. Modern practice sees Conformist everywhere in SaaS integration: most teams consuming Stripe, Salesforce or a cloud provider's API are conformist, whether they say so or not.

### Proper Use Cases

- **Reporting or BI contexts** that consume an ERP's or CRM's data model as-is.
- **Generic subdomains built on a vendor**, such as an internal HR portal that adopts Workday's worker model.
- **Integrations with industry standards** that are better models than you would build, for example adopting FHIR resources wholesale in a small clinical-scheduling context.
- **Consuming Identity and Access in a small internal admin tool**, where `User` and `Role` are exactly the concepts needed and translation would be pure overhead.
- **Short-lived contexts** (a migration tool, a one-year regulatory report) where translation cost will never pay back.

### When Not to Use / Pitfalls

- **Conforming in the Core Domain.** Your differentiating model becomes whatever the vendor's schema happens to be.
- **Accidental conformity.** Upstream DTOs creep into the domain layer through convenience, without anyone deciding.
- **Conforming to a Big Ball of Mud.** You import its incoherence.
- **Half-conformity.** Translating some concepts and conforming to others produces a split language. Choose per concept cluster and document it.

### Implementation Notes

- Generate client types from the upstream's OpenAPI, Protobuf or Avro definitions and use them directly; conformity should be cheap.
- Isolate the conformist area in a module even without translation, so that you could add an ACL later.
- Pin upstream API versions and subscribe to their deprecation notices; your change rate now equals theirs.

### Related Patterns

- [Anticorruption Layer](#anticorruption-layer): the alternative when your model matters.
- [Separate Ways](#separate-ways): the alternative when you need little from upstream.
- [Generic Subdomains](11-distillation.md#generic-subdomains): where conformity is most acceptable.
- [Published Language](#published-language): conforming to a good published language is low-risk.

---

## Anticorruption Layer

> **Intent:** Build an isolating layer that translates between the upstream model and your own, so that your domain is expressed purely in its own language.
> **Sources:** Evans ch. 14; Vernon ch. 3, 13; DDD Reference

### Problem

A domain model that integrates directly with another context gradually absorbs that context's concepts. In SaaSOvation's early history, CollabOvation's Forum and Discussion code checked `User` and `Permission` objects directly, and security concerns tangled with collaboration concepts. In a cargo system, routing code that consumes an external graph-traversal service's `TransitEdge` objects starts reasoning in "edges" and "vertices" instead of Legs and Voyages. Symptoms include upstream type names in domain classes, `if (legacyStatus == "07")` conditionals in business logic, and domain tests that need upstream fixtures.

### Forces

- The downstream model (often the core domain) must stay clean and expressive.
- Upstream models are frequently awkward, legacy, or simply different.
- Translation costs effort and adds latency and moving parts.
- The upstream may communicate synchronously or asynchronously, and the downstream must handle both failure modes.
- The upstream's change rate should not dictate the downstream's.

### Solution

Create a layer, owned by the downstream team, that presents upstream functionality in the downstream's terms. Evans describes its internals as a combination of three design patterns:

- a **Facade** that simplifies access to the upstream system;
- an **Adapter** that converts the upstream's interface to the one the downstream expects; and
- a **Translator** that converts upstream data and concepts into downstream objects.

Vernon shows how this fits into [Hexagonal Architecture](02-architecture.md#hexagonal-architecture). The domain declares an interface (often a [Domain Service](04-services-and-modules.md#domain-services)) in its own language. An implementation in the infrastructure/port-adapter layer uses an adapter to talk to the upstream and a translator to produce domain objects.

```
 Collaboration context
 +-----------------------------------------------------------------------+
 |  Domain layer                                                         |
 |    Forum, Discussion ... use  CollaboratorService (interface)         |
 |                                   ^                                   |
 |  Port/adapter layer (ACL)         | implements                        |
 |    TranslatingCollaboratorService +--> UserInRoleAdapter  ---- HTTP --+--> IdOvation OHS
 |                                   +--> CollaboratorTranslator         |   GET /tenants/{t}/users/{u}/inRole/{role}
 +-----------------------------------------------------------------------+
```

#### Vernon's CollaboratorService

Collaboration doesn't care about users, groups or permissions. It cares about *who is acting in which collaborative capacity*: an Author writes a Post, a Moderator can moderate a Forum, a Participant takes part in a Discussion. Vernon models these as [Value Objects](03-entities-and-value-objects.md#value-objects) (subtypes of a `Collaborator`) and hides the Identity and Access translation behind a domain service. The code below follows the shape of his sample, simplified.

```java
// --- Collaboration domain layer: pure collaboration language ---
public abstract class Collaborator {          // Value Object
    private final String identity;             // username, opaque here
    private final String name;
    private final String emailAddress;
    protected Collaborator(String identity, String name, String emailAddress) { ... }
}
public final class Author extends Collaborator { ... }
public final class Moderator extends Collaborator { ... }
public final class Participant extends Collaborator { ... }

public interface CollaboratorService {
    Author authorFrom(Tenant tenant, String identity);
    Moderator moderatorFrom(Tenant tenant, String identity);
    Participant participantFrom(Tenant tenant, String identity);
    // plus creatorFrom / ownerFrom in Vernon's version
}

// --- Port/adapter layer: the ACL ---
public final class TranslatingCollaboratorService implements CollaboratorService {
    private final UserInRoleAdapter adapter;

    @Override
    public Moderator moderatorFrom(Tenant tenant, String identity) {
        return adapter.toCollaborator(tenant, identity, "Moderator", Moderator.class);
    }
    @Override
    public Author authorFrom(Tenant tenant, String identity) {
        return adapter.toCollaborator(tenant, identity, "Author", Author.class);
    }
    @Override
    public Participant participantFrom(Tenant tenant, String identity) {
        return adapter.toCollaborator(tenant, identity, "Participant", Participant.class);
    }
}

public final class UserInRoleAdapter {        // Adapter: speaks IdOvation's protocol
    private final HttpClient http;
    private final CollaboratorTranslator translator;

    public <T extends Collaborator> T toCollaborator(
            Tenant tenant, String identity, String roleName, Class<T> type) {
        var response = http.get("/tenants/%s/users/%s/inRole/%s"
                .formatted(tenant.id(), identity, roleName));
        if (response.status() == 200) {
            return translator.toCollaboratorFromRepresentation(response.body(), type);
        }
        return null;   // not in role: no collaborator of that kind exists for this user
    }
}

public final class CollaboratorTranslator {   // Translator: PL -> domain Value Object
    public <T extends Collaborator> T toCollaboratorFromRepresentation(
            String representation, Class<T> type) {
        var reader = new RepresentationReader(representation);  // reads IdOvation media type
        var username = reader.stringValue("username");
        var name = reader.stringValue("firstName") + " " + reader.stringValue("lastName");
        var email = reader.stringValue("emailAddress");
        return Collaborator.of(type, username, name, email);
    }
}
```

The application service then reads entirely in Collaboration's language:

```java
public void moderatePost(String tenantId, String forumId, String postId, String moderatorId, ...) {
    var tenant = new Tenant(tenantId);
    var forum = forumRepository.forumOfId(tenant, new ForumId(forumId));
    var moderator = collaboratorService.moderatorFrom(tenant, moderatorId);
    var post = postRepository.postOfId(tenant, new PostId(postId));
    forum.moderatePost(post, moderator, ...);
}
```

Three things are worth noticing. First, the Collaboration domain never sees `User`, `Role` or HTTP. Second, the translator depends on the *Published Language* (IdOvation's media type), not on IdOvation's internal classes. Third, translation goes beyond renaming: "user X in role Moderator" becomes "a Moderator", a concept that does not exist upstream at all.

#### The cargo example

The open-source DDD Sample app has a textbook ACL. The domain declares a `RoutingService` that returns candidate `Itinerary` objects for a `RouteSpecification`. The infrastructure implementation calls an external graph-traversal service, receives transit paths made of edges between location codes, and translates each edge into a `Leg` with a `Voyage` and load and unload `Location`s, looked up through domain repositories. Graph vocabulary never reaches the cargo model.

#### Messaging-based ACLs and long-running integration

Vernon's ch. 13 integrates Agile PM with its upstreams asynchronously, and the ACL there is a set of message listeners, not a synchronous client.

**Projecting upstream state locally.** Agile PM keeps its own `TeamMember` and `ProductOwner` aggregates. Listeners subscribe to Identity and Access notifications (a user being assigned to or unassigned from a role, a user's name or contact details changing) and translate them into commands on those local aggregates. Agile PM never calls IdOvation in the middle of a use case, so it keeps working when IdOvation is down.

**Long-running integration and state tracking.** When a Product is created with a discussion, Agile PM needs Collaboration to create an exclusive Discussion. This is a [Long-Running Process](02-architecture.md#long-running-processes) spanning two contexts:

```mermaid
sequenceDiagram
    participant APM as Agile PM
    participant MQ as Messaging
    participant COL as Collaboration
    APM->>APM: Product created, discussion availability = REQUESTED
    APM-->>MQ: ProductCreated (event)
    MQ-->>APM: listener translates to CreateExclusiveDiscussion
    APM-->>MQ: CreateExclusiveDiscussion (command)
    MQ-->>COL: listener creates Forum + Discussion
    COL-->>MQ: DiscussionStarted (event)
    MQ-->>APM: listener → ProductService.initiateDiscussion(...)
    APM->>APM: availability = READY, ProductDiscussionInitiated
```

The process state lives *in the domain model*. Vernon's `Product` holds a `ProductDiscussion` value with an availability state (along the lines of not requested, requested, ready) and records the correlation identity of the request. A separate process tracker records start time, retry count and a timeout. If `DiscussionStarted` does not arrive in time, the tracker re-sends the command, and after enough retries it marks the process failed so a person can intervene.

```java
public class Product extends Entity {
    private ProductDiscussion discussion;          // Value Object: availability + descriptor
    private String discussionInitiationId;         // correlates with the tracker

    public void initiateDiscussion(DiscussionDescriptor descriptor) {
        if (descriptor == null) throw new IllegalArgumentException("descriptor required");
        if (discussion.availability().isRequested()) {        // guard also de-duplicates
            this.discussion = discussion.nowReady(descriptor);
            DomainEventPublisher.instance().publish(
                new ProductDiscussionInitiated(tenantId(), productId(), discussion));
        }
        // already READY: a duplicate DiscussionStarted is harmless
    }
}
```

**Handling message de-duplication.** At-least-once delivery means listeners will see duplicates, and messages from independent streams can arrive out of order. Vernon's guidance comes down to three techniques:

1. **Idempotent domain operations.** Design the aggregate so that a repeated command is a no-op, as `initiateDiscussion` does with its state guard.
2. **Record what you have processed.** Store the IDs of handled notifications in the receiving context's database *in the same transaction* as the domain change, and skip any ID already present.
3. **Discard stale updates.** For upstream state changes such as a user's name or email, compare the event's occurrence time with the last change applied. Vernon's Agile PM keeps a small change tracker on `TeamMember` for exactly this, so an old "email changed" message arriving late cannot overwrite a newer one.

```java
@Transactional
public void handle(Notification n) {
    if (processedNotifications.exists(n.notificationId())) return;          // technique 2
    var event = translator.toUserContactChanged(n);                          // ACL translation
    var member = teamMemberRepository.memberOf(event.tenantId(), event.username());
    member.changeEmailAddress(event.emailAddress(), event.occurredOn());     // technique 3 inside
    processedNotifications.record(n.notificationId());
}

// inside TeamMember
public void changeEmailAddress(String email, Instant asOfOccurredOn) {
    if (changeTracker.canChangeEmailAddress(asOfOccurredOn)) {
        this.emailAddress = email;
        this.changeTracker = changeTracker.emailAddressChangedOn(asOfOccurredOn);
    }
}
```

**Team dynamics.** An ACL is the downstream team's declaration of independence. It says "we accept that you will not change for us, and we refuse to let that shape our model." It costs the downstream team effort, which is why it belongs in front of contexts that matter (the core domain). It also moves the integration burden entirely to the downstream side, so a politically weak team can still protect itself without anyone's permission.

### Evans vs. Vernon

Evans defines the ACL conceptually: Facade, Adapter and Translator, with emphasis on legacy-system integration, and the warning that the layer can become large. Vernon makes it concrete: a domain-layer interface implemented in the port-adapter layer, translators that read the upstream's published representation (not its classes), and, in ch. 13, messaging-based ACLs with local projections, long-running process tracking and de-duplication. Vernon also shows that when the upstream offers a good OHS/PL, the ACL becomes thin. Modern practice applies the ACL at the service edge (a translation component inside the consuming microservice), uses it as the backbone of the Strangler Fig migration, and sometimes runs it as a separate service when several consumers need the same translation of a legacy system.

### Proper Use Cases

- **Core domain consuming identity:** Collaboration translating users-in-roles into Moderator, Author and Participant; Agile PM projecting TeamMember from IdOvation events.
- **Strangling a legacy system:** the new Order context reads and writes the legacy mainframe through an ACL while functionality migrates.
- **Wrapping a third-party routing or pricing engine:** the DDD Sample's routing ACL; an insurer wrapping a rating engine.
- **Acquisitions:** integrating an acquired company's systems without letting their model leak into yours.
- **Multiple upstreams with overlapping concepts:** a customer-360 context translating CRM, billing and support models into one coherent `Customer`.
- **Cross-context long-running processes:** Agile PM's product-discussion workflow with Collaboration.

### When Not to Use / Pitfalls

- **ACLs everywhere.** Translating a generic subdomain you do not care about wastes effort; conform instead.
- **Leaky ACL.** Translators that return upstream DTOs "for now", or domain code catching upstream exceptions.
- **Business logic inside the ACL.** Translation only. Rules belong in the domain.
- **Synchronous ACL on the critical path** to an unreliable upstream, with no cache, timeout or fallback; your availability becomes the product of both.
- **No de-duplication on message-based ACLs.** Duplicate deliveries double-apply changes.
- **One giant shared ACL service** for many consumers, owned by nobody, which becomes a Big Ball of Mud of translations.

### Implementation Notes

- Keep ACL code in its own package or module (`port.adapter`, `infrastructure.acl`) and enforce with ArchUnit that the domain package never imports upstream client types.
- Generate upstream client DTOs from OpenAPI or Protobuf into the ACL module only.
- For message-based ACLs, pair an Idempotent Consumer (see the `microservices-patterns` skill) table with the Transactional Outbox (see the `microservices-patterns` skill) for anything the listener publishes in turn.
- Wrap synchronous adapters with resilience libraries (Resilience4j, Polly) and consider caching translated value objects with a short TTL.
- Test translators in isolation with recorded upstream payloads (golden files); test the domain with an in-memory fake of the domain-layer interface.

### Related Patterns

- [Open Host Service](#open-host-service) and [Published Language](#published-language): a good upstream contract keeps the ACL thin.
- Anti-Corruption Layer (Microservices Patterns) (see the `microservices-patterns` skill): the same pattern applied during service extraction.
- Strangler Application (see the `microservices-patterns` skill): migration strategy that relies on ACLs.
- Message Translator (see the `enterprise-integration-patterns` skill): the messaging-level building block of the translator.
- Idempotent Receiver (see the `enterprise-integration-patterns` skill): de-duplication for message-based ACLs.
- Process Manager (see the `enterprise-integration-patterns` skill) and [Long-Running Processes](02-architecture.md#long-running-processes): tracking cross-context workflows.
- [Use Eventual Consistency Outside the Boundary](05-aggregates.md#use-eventual-consistency-outside-the-boundary): why Agile PM projects TeamMember locally.

---

## Open Host Service

> **Intent:** Define a protocol that gives access to your context as a set of services, open to all who need to integrate, so you build one well-designed interface instead of a translator per consumer.
> **Sources:** Evans ch. 14; Vernon ch. 3, 13; DDD Reference

### Problem

An upstream context accumulates point-to-point integrations: a special endpoint for team A, a nightly export for team B, a database view for team C. Each was cheap at the time. Now every model change requires checking a dozen bespoke integrations, and the upstream team spends more time on integration support than on its own domain. Consumers, meanwhile, each reverse-engineer the upstream's internals differently.

### Forces

- Many consumers need overlapping subsets of the same capability.
- Bespoke integrations are fast to create and expensive to maintain.
- A general protocol must be stable, documented and versioned, which takes discipline.
- The protocol must not simply expose the internal model, or every internal refactoring breaks consumers.
- Special cases still arise; the protocol needs an extension story.

### Solution

Design a public protocol for your context: a coherent set of services (resources, operations, event streams) that covers the common integration needs. Document it, version it, and evolve it with backward compatibility in mind. When a consumer has a genuinely unique need, either extend the protocol in a general way or let that consumer build a one-off translator. Do not bloat the protocol with special cases.

#### RPC vs. RESTful resources vs. messaging

Vernon's ch. 13 compares three integration styles for hosting a context.

| Style | How it works | Strengths | Costs | Vernon's take |
|---|---|---|---|---|
| **RPC** (SOAP then; gRPC today) | Consumer calls remote procedures as if they were local | Familiar programming model; strong typing; efficient | Temporal coupling: the upstream must be up; tends to expose the internal model as methods; the fallacies of distributed computing bite | Usable, but leads to fragile, tightly coupled systems if overused |
| **RESTful resources** | Upstream exposes resources with representations (custom media types) and uniform methods | Cacheable; representations decoupled from the internal model; hypermedia can guide clients | Still synchronous; resource design takes skill; consumer must handle unavailability | IdOvation exposes its OHS this way, for example a resource answering "is this user in this role?" |
| **Messaging** | Upstream publishes domain events (and accepts commands) through a broker or a pollable notification log | Temporal decoupling; the highest autonomy; natural fit for [Domain Events](07-domain-events.md#domain-events) | Eventual consistency; duplicate and out-of-order delivery; operational complexity | His preference for autonomy between contexts; IdOvation and Collaboration both publish events this way |

Vernon also shows a hybrid: a **RESTful notification log**. The upstream stores its domain events and exposes them as a feed of linked, archived pages (current log, previous log) that consumers poll and track by position. It gives messaging-style decoupling over plain HTTP, with caching of immutable archived pages.

```
GET /tenants/{tenantId}/users/{username}/inRole/{role}     -> user representation, or empty if not in role
GET /notifications                                          -> current notification log (links: previous)
GET /notifications/{low}-{high}                             -> archived, immutable, cacheable
```

#### Modern OHS: OpenAPI and AsyncAPI

Today an OHS is usually specified, not just implemented. OpenAPI describes the synchronous surface, and AsyncAPI describes the event channels.

```yaml
# identity-access-ohs.openapi.yaml (OpenAPI 3.1)
openapi: 3.1.0
info: { title: Identity and Access Open Host Service, version: 2.3.0 }
paths:
  /tenants/{tenantId}/users/{username}/in-role/{role}:
    get:
      operationId: getUserInRole
      parameters:
        - { name: tenantId, in: path, required: true, schema: { type: string } }
        - { name: username, in: path, required: true, schema: { type: string } }
        - { name: role,     in: path, required: true, schema: { type: string } }
      responses:
        "200":
          description: The user plays the role
          content:
            application/vnd.saasovation.idovation.user-in-role+json:
              schema: { $ref: "#/components/schemas/UserInRole" }
        "204": { description: The user does not play the role }
```

```yaml
# identity-access-events.asyncapi.yaml (AsyncAPI 3.0)
asyncapi: 3.0.0
info: { title: Identity and Access Events, version: 1.4.0 }
channels:
  userRoleAssignments:
    address: identity-access.user-role-assignments
    messages:
      UserAssignedToRole: { $ref: "#/components/messages/UserAssignedToRole" }
operations:
  publishUserAssignedToRole:
    action: send
    channel: { $ref: "#/channels/userRoleAssignments" }
```

**Team dynamics.** OHS is how a team with many consumers stays sane. It reverses the burden of Customer-Supplier: instead of negotiating with each customer, the upstream publishes a product and consumers self-serve. That makes it the natural shape for platform teams in Team Topologies' X-as-a-Service mode. Politically, it requires the upstream to accept product-like responsibilities: documentation, deprecation policies, versioning and support. Teams that publish an "open host" without those duties have published a liability, not a service.

### Evans vs. Vernon

Evans describes OHS abstractly (a protocol of services, open to all, extended for new requirements) and usually pairs it with Published Language. Vernon shows concrete implementations: REST resources with custom media types, event notifications through messaging, and the RESTful notification log. He also warns explicitly against exposing aggregates directly as resources, because that makes the internal model the public contract. Modern practice adds contract-first specification (OpenAPI, AsyncAPI, Protobuf for gRPC), API gateways and developer portals (Backstage), and explicit API product management.

### Proper Use Cases

- **Identity and Access serving every SaaSOvation application** through user-in-role resources and role-assignment events.
- **A payments platform team** offering a payment-intent API and webhook events to dozens of product teams.
- **A cargo-tracking context** offering a public tracking API and handling-event stream to customers and partner carriers.
- **A product catalogue** publishing change events consumed by search, pricing and recommendations.
- **Public APIs for external partners**, where per-partner integrations would be unaffordable.

### When Not to Use / Pitfalls

- **Exposing the aggregate as the API.** JPA entities serialized to JSON make every internal refactoring a breaking change.
- **OHS with one consumer.** A general protocol for one client is premature; use Customer-Supplier.
- **Special-case creep.** `?includeLegacyFieldsForTeamB=true` is a bespoke integration hiding inside a general protocol.
- **No versioning or deprecation policy.** Consumers either break or never upgrade.
- **Synchronous OHS as the only option** for consumers that need autonomy; offer events too.

### Implementation Notes

- Spec first: OpenAPI 3.1 and AsyncAPI 3.0 in the upstream's repo, with linting (Spectral) and breaking-change detection (oasdiff, buf breaking for Protobuf) in CI.
- Keep dedicated representation classes or mappers between aggregates and resources; never annotate domain classes for serialization.
- Publish events from an outbox; offer a replayable log (Kafka topic with retention, EventStoreDB or Kurrent subscriptions, or a notification-log feed) so new consumers can catch up.
- Use versioned media types or URI versioning consistently, and publish a deprecation timeline.

### Related Patterns

- [Published Language](#published-language): the language the OHS speaks.
- [Customer-Supplier Development](#customer-supplier-development): the precursor when there are few consumers.
- [Domain Event Publishing](07-domain-events.md#domain-event-publishing): how the event side of an OHS is fed.
- [Event-Driven Architecture](02-architecture.md#event-driven-architecture): the messaging style of OHS at system scale.
- [Hexagonal Architecture](02-architecture.md#hexagonal-architecture): the OHS is a set of primary adapters.

---

## Published Language

> **Intent:** Use a well-documented shared language, suited to expressing the necessary domain information, as the common medium of communication between contexts.
> **Sources:** Evans ch. 14; Vernon ch. 3, 13; DDD Reference

### Problem

Even with an Open Host Service, consumers must understand the *data* that crosses the boundary. If that data is a serialization of the upstream's internal classes, consumers couple to internals. If it is ad hoc JSON with no schema, each consumer infers semantics differently ("is `amount` in cents?"). And when many organizations must exchange information, as in healthcare, banking or logistics, translating pairwise between every party's internal model is combinatorially hopeless.

### Forces

- Translation between two arbitrary models is costly; a common intermediate language reduces N×M translations to N+M.
- The language must be expressive enough for the domain, yet stable enough to build on.
- Existing industry standards may fit well, or may be bloated compromises.
- Schemas evolve; the language needs a compatibility discipline.
- A shared language can drift toward an enterprise-wide "canonical model" that serves nobody well.

### Solution

Choose or design a documented language for the information exchanged, separate from any context's internal model. Each context translates between its own model and the published language. Where a good industry standard exists, use it. Where none exists, design one deliberately: give it a schema, documentation, examples and versioning rules.

The Published Language is *what* is said; the Open Host Service is *where and how* it is said. They pair naturally but are distinct: an OHS can speak a language that is not published (a weak combination), and a published language can be exchanged with no OHS at all (for example, files in an industry format).

#### Modern published languages

| Kind | Examples | Role |
|---|---|---|
| Schema languages | JSON Schema, Avro, Protobuf | Define the structure of your own published language |
| Interface specs | OpenAPI, AsyncAPI | Bind the language to an OHS's endpoints and channels |
| Event envelopes | CloudEvents (CNCF) | Standard metadata (`id`, `source`, `type`, `subject`, `time`) around your domain payload, portable across brokers |
| Healthcare | HL7 FHIR | Resources such as Patient, Encounter and Observation with REST semantics and profiles |
| Payments and banking | ISO 20022 | Rich financial messages (for example, `pacs.008` customer credit transfer, `camt.053` statements); the basis of the SWIFT cross-border migration and many instant-payment schemes |
| Logistics and trade | UN/EDIFACT, GS1, UN/LOCODE | Shipping and trade documents and location codes (UN/LOCODE is the cargo example's location identifier) |
| Insurance | ACORD | Policy and claims data exchange |

A SaaSOvation event published as a CloudEvent, with the payload defined by IdOvation's own JSON Schema:

```json
{
  "specversion": "1.0",
  "id": "4d6f0b8e-9b1a-4b7e-9d3c-1f0a2a7f5e11",
  "source": "/saasovation/identity-access",
  "type": "com.saasovation.identityaccess.UserAssignedToRole.v1",
  "subject": "tenants/T-123/users/jdoe",
  "time": "2026-10-13T14:02:11Z",
  "datacontenttype": "application/json",
  "dataschema": "https://schemas.saasovation.com/identityaccess/user-assigned-to-role/v1.json",
  "data": {
    "tenantId": "T-123",
    "username": "jdoe",
    "roleName": "ScrumMaster",
    "firstName": "Jane",
    "lastName": "Doe",
    "emailAddress": "jane.doe@example.com"
  }
}
```

Notice that the payload carries enough data for consumers (name, email) that Agile PM can create a `TeamMember` without a call back to IdOvation. Vernon recommends this kind of event enrichment to preserve autonomy.

**Team dynamics.** A published language is a social contract that outlives the teams who wrote it. An internal one needs an owner, a change process and a review forum. An industry one shifts the politics outside the company: you cannot change FHIR or ISO 20022, but you gain interoperability with everyone who speaks it. Adopting an industry language is often the cheapest way to escape a Conformist relationship with a dominant partner, because both sides now conform to a neutral third party.

### Evans vs. Vernon

Evans's examples date from the XML era (industry-standard DTDs and schemas, chemistry and finance interchange formats). Vernon's published languages are custom REST media types and documented event notification formats, defined by the upstream team; in his examples, the translators in downstream ACLs read the published representation, never upstream classes. Modern practice has added schema registries with compatibility enforcement, CloudEvents for envelopes, and a strong warning from the microservices community against enterprise-wide canonical data models, which tend to become the very Big Ball of Mud that DDD tries to avoid.

### Proper Use Cases

- **Healthcare integration:** a scheduling context exchanges FHIR `Appointment` and `Patient` resources with EHRs; its internal model stays focused on clinic capacity.
- **Payments:** a treasury context sends ISO 20022 `pain.001` payment initiations and reads `camt.053` statements, translating to its own `Payment` and `CashPosition` models.
- **Internal event backbone:** every context publishes CloudEvents with registered Avro or JSON Schema payloads, versioned per event type.
- **SaaSOvation:** IdOvation's custom media types for users and roles, read by Collaboration's `CollaboratorTranslator`.
- **Cargo:** handling events from partner terminals exchanged with UN/LOCODE location codes and standard EDI messages.

### When Not to Use / Pitfalls

- **Serializing internal aggregates** and calling the result a published language.
- **The enterprise canonical model.** One schema for `Customer` across forty contexts forces every context into a lowest-common-denominator model. Prefer per-context published languages.
- **Adopting a heavyweight standard internally** where nobody external needs it (full ISO 20022 between two internal services).
- **No compatibility discipline.** Renaming a field in a "published" schema breaks every consumer silently.
- **Schema without semantics.** A schema that says `amount: number` but not its unit or currency is only half a language.

### Implementation Notes

- Register schemas in a registry (Confluent Schema Registry, Apicurio, AWS Glue) with BACKWARD or FULL compatibility enforced on publish.
- Version event types in the type name (`...UserAssignedToRole.v1`) and support at least one previous version during migrations.
- Use code generation from schemas in consumers' ACLs, not in their domain layers.
- For FHIR, use profiles (implementation guides) to narrow the standard to what you actually exchange; for ISO 20022, use the market-practice usage guidelines of your scheme.

### Related Patterns

- [Open Host Service](#open-host-service): the protocol that speaks the language.
- Canonical Data Model (see the `enterprise-integration-patterns` skill): the messaging-world cousin, with its enterprise-wide overreach risk.
- Normalizer (see the `enterprise-integration-patterns` skill): translating many formats into one language.
- Event Message (see the `enterprise-integration-patterns` skill) and Command Message (see the `enterprise-integration-patterns` skill): the message kinds a published language usually defines.
- Forward and Backward Compatibility (see the `designing-data-intensive-applications` skill): the evolution rules every published language needs.

---

## Separate Ways

> **Intent:** When integration's cost exceeds its benefit, declare that two contexts have no connection and let each team find its own solution.
> **Sources:** Evans ch. 14; Vernon ch. 3; DDD Reference

### Problem

Teams assume that everything in an enterprise should be integrated. They spend months building a sync between two systems that share a handful of fields used once a quarter. Or they delay a new context because it "must" reuse another team's model, when the shared functionality is small and the dependency would slow both teams down.

### Forces

- Integration has real costs: coordination, translation, runtime coupling, failure modes.
- Some overlap is cheaper to duplicate than to share.
- Users may tolerate a manual step (a copy-paste, a link, a report) instead of an automated integration.
- Separating forecloses some future options. Re-integrating later is expensive.

### Solution

Declare the contexts unrelated. No shared code, no API calls, no messaging. Each context implements what it needs within its own model, and any necessary bridging happens at the UI (a hyperlink) or through people. On the map, draw the contexts with no edge, or with an explicit "Separate Ways" annotation so that the absence of integration is visibly a decision, not an oversight.

In SaaSOvation, suppose the marketing team wanted to reuse Collaboration's discussion threads for public product announcements. The overlap (posting text) is small, and the needs (public access, SEO, scheduling) differ. A separate CMS with no integration is cheaper and keeps Collaboration's model focused.

**Team dynamics.** Separate Ways removes a relationship altogether. That is liberating for teams caught in an unproductive Customer-Supplier arrangement. It can also be politically hard, because leaders often see duplication as waste. Make the business case explicit: the duplicated functionality costs X; the integration and its coordination would cost Y; and Y exceeds X.

### Evans vs. Vernon

Evans motivates Separate Ways with the observation that integration is always expensive and sometimes the benefit is small, and that a downstream facing an unhelpful upstream may do better to build its own capability. Vernon covers it briefly with no SaaSOvation instance. Modern microservices practice, with its emphasis on autonomy and the cost of distributed coordination, has made Separate Ways more respectable: "a little duplication is better than a little dependency."

### Proper Use Cases

- **Internal tools** (a team's on-call scheduler) that overlap slightly with HR systems but need no data from them.
- **A new product line** that deliberately avoids reusing the legacy core's customer model to move faster, linking out instead.
- **Reference data** that is stable and small (a list of countries): copy it instead of integrating.
- **Cargo shipping:** a marketing site's port list maintained separately from the operational location model.
- **Experiments and prototypes** that must not take dependencies that would slow the core teams.

### When Not to Use / Pitfalls

- **Separate Ways for data that must be consistent** (customer consents, prices, credit limits). Divergence becomes a compliance or revenue problem.
- **Covert integration.** A "separate" context that secretly reads another's database.
- **Duplication of core logic.** Re-implementing the core domain's rules elsewhere means two competing versions of your most valuable model.
- **Choosing it to avoid a political conversation** that should have happened.

### Implementation Notes

- Enforce the separation: no network policies allowing traffic between the two, no shared credentials, no shared schema access.
- If a light link is needed, use UI composition (deep links) rather than data integration.
- Record the decision as an ADR with the cost argument, so it can be revisited when circumstances change.

### Related Patterns

- [Conformist](#conformist) and [Anticorruption Layer](#anticorruption-layer): the alternatives when some integration is required.
- [Generic Subdomains](11-distillation.md#generic-subdomains): often bought or built separately with no integration.
- [Bounded Context](09-bounded-contexts-and-subdomains.md#bounded-context): separation is the extreme form of an explicit boundary.

---

## Big Ball of Mud

> **Intent:** Identify the parts of the system where models are mixed and boundaries are inconsistent, draw a boundary around the whole mess, and keep it from spreading into well-modelled contexts.
> **Sources:** Vernon ch. 3; DDD Reference (formally added in the 2015 edition); Foote and Yoder, "Big Ball of Mud" (1997)

### Problem

Most real systems contain large areas where no model holds: a decade-old monolith in which `Order` has 140 columns serving five departments, business rules live in stored procedures, UI code and triggers, and every change has unpredictable effects. Teams trying to apply DDD either pretend the mess is a bounded context (and draw clean arrows to it) or try to refactor it all at once (and fail). Meanwhile, new code integrates directly with the mud and becomes mud itself.

### Forces

- The existing system works and earns money; it cannot simply be replaced.
- It has no coherent model, so modelling inside it yields little.
- Mixed models spread through direct integration, shared tables and copied code.
- Admitting that a system is a Big Ball of Mud is politically sensitive for the teams that maintain it.

### Solution

Draw a boundary around the entire mess and label it a Big Ball of Mud on the context map. Do not attempt sophisticated modelling inside it. Instead, focus on containment: every well-modelled context that must integrate with it does so through an Anticorruption Layer, and no new feature that belongs to a clean context is built inside the mud. Over time, strangle it: extract capabilities one by one behind ACLs until what remains is small enough to retire or rewrite.

```
 +------------------------------------------+            +--------------------------+
 |  Big Ball of Mud: Legacy ERP            |  U     D   |  Agile PM (core)         |
 |  orders, billing, inventory, users ...   |----------->|  ACL translating legacy  |
 |  stored procs, shared tables             |            |  projects -> Product     |
 +------------------------------------------+            +--------------------------+
        ^  no new clean features built here; extraction via Strangler Fig
```

**Team dynamics.** Labelling something a Big Ball of Mud can feel like an insult to the people who keep it running. Frame it neutrally: it describes a lack of model boundaries, not the competence of past teams (who usually worked under constraints the map's authors never faced). The label is also useful politically. It justifies funding ACLs and strangler work, and it explains to stakeholders why changes in that area are slow and risky.

### Evans vs. Vernon

The term comes from Foote and Yoder's 1997 paper. Evans's 2003 book does not name it as a context-mapping pattern, though ch. 14 discusses legacy systems and ACLs in front of them. Vernon's 2013 list includes it, reflecting Evans's evolving thinking, and the 2015 *DDD Reference* formalizes it with the guidance to draw a boundary around the mess, not to attempt sophisticated modelling within it, and to watch for it sprawling into other contexts. Modern practice pairs it with the Strangler Fig pattern and with modular-monolith refactoring.

### Proper Use Cases

- **Mapping a legacy monolith honestly** before a decomposition programme, so the plan starts from reality.
- **Integrating a new core domain** (Agile PM) with a legacy ERP through an ACL, while the ERP remains mud.
- **Acquisition integration**, where the acquired system's internals are unknown and inconsistent.
- **Spreadsheet-and-macro systems** that run important business processes and must be contained before replacement.
- **A cargo operator's 1990s booking system** wrapped by a new tracking context that never touches its tables directly.

### When Not to Use / Pitfalls

- **Modelling inside the mud.** Spending months on an elegant model for one corner of the mud, which the surrounding chaos then erodes.
- **Big-bang rewrite.** The mud has decades of undocumented behaviour; rewrites typically miss much of it.
- **Labelling as an excuse.** "It's a Big Ball of Mud" is not permission to leave it uncontained.
- **Treating any old system as mud.** Some legacy systems have coherent models; they deserve a proper relationship (OHS, Customer-Supplier).

### Implementation Notes

- Record the mud's actual integration surface (tables read, procedures called) and route all new access through ACL modules.
- Use change-data capture (Debezium) to turn the mud's table changes into events that a translator converts into clean domain events.
- Use ArchUnit or dependency-cruiser to stop new modules depending on the legacy packages.
- Characterization tests (golden-master) before touching mud behaviour.

### Related Patterns

- [Anticorruption Layer](#anticorruption-layer): the primary containment tool.
- Strangler Application (see the `microservices-patterns` skill): the standard way out.
- [Smart UI](02-architecture.md#smart-ui): a common way mud gets made.
- Derived Data Integration (see the `designing-data-intensive-applications` skill): CDC-based extraction of clean data from the mud.

---

## Choosing a Relationship

Choose with three questions. **Team power:** can the downstream influence the upstream, and is there a shared authority to settle disputes? **Coupling tolerance:** how much does it matter if the other side's model leaks in or its outages propagate? This is high for generic contexts and low for the core domain. **Change rate:** how fast are the two models changing, and is the interface still being discovered?

| Team power | Coupling tolerance | Change rate | Choose | Why | Watch out for |
|---|---|---|---|---|---|
| Equal, shared goals, same leadership | Moderate | High, both discovering | **Partnership** | Joint planning keeps a moving interface aligned | Never graduating; scaling beyond 2–3 teams |
| Equal, close teams | High for a tiny shared core | Low for the shared part | **Shared Kernel** | Removes duplication of identity, money and envelope types | Kernel growth; sharing entities |
| Downstream has a real voice; shared manager | Moderate | Moderate | **Customer-Supplier** | Downstream needs get planned; contract tests protect it | Supplier silently stops listening |
| Upstream serves many consumers | Varies by consumer | Upstream evolves steadily | **Open Host Service + Published Language** (upstream side) | One contract instead of N bespoke ones | Exposing aggregates; no versioning policy |
| Upstream indifferent or external (vendor, other BU) | High (generic or non-core context) | Any | **Conformist** | Translation would cost more than it saves | Conformity creeping into the core |
| Upstream indifferent or external | Low (core domain) | Any, especially high upstream churn | **Anticorruption Layer** | Protects the core's language; absorbs upstream churn in one place | Logic in the ACL; synchronous fragility |
| Upstream indifferent; little needed from it | n/a | n/a | **Separate Ways** | Integration cost exceeds benefit | Data that must be consistent |
| Upstream is a legacy mess with no coherent model | Low | Low upstream change, high risk per change | **Big Ball of Mud** boundary + **ACL** + strangler | Contain, then extract | Modelling inside the mud; big-bang rewrite |
| Industry partners, regulators | Low | Slow (standards bodies) | **Published Language** (industry standard) + ACL | Neutral third-party language; interoperability | Leaking the standard's bloat into the domain |

A compact decision path:

```mermaid
flowchart TD
    A[Do we need data or behaviour from the other context?] -->|Barely| SW[Separate Ways]
    A -->|Yes| B{Does the other side have a coherent model?}
    B -->|No| BBM[Mark Big Ball of Mud, integrate via ACL, plan strangler]
    B -->|Yes| C{Is power shared and are goals joint?}
    C -->|Yes, interface still moving| P[Partnership]
    C -->|Yes, tiny stable overlap| SK[Shared Kernel, kept small]
    C -->|No| D{Will the upstream plan for our needs?}
    D -->|Yes, few consumers| CS[Customer-Supplier + contract tests]
    D -->|It serves everyone the same way| OHS[Consume its OHS/PL]
    D -->|No| E{Is our context core or easily distorted?}
    OHS --> E
    E -->|Yes| ACL[Anticorruption Layer]
    E -->|No| CF[Conformist]
```

Two closing heuristics. First, upstream and downstream patterns combine on one edge: a typical healthy edge is "U: OHS/PL, Customer-Supplier → D: ACL" (as in SaaSOvation). Second, the relationship should follow the *subdomain* classification. Spend ACL effort where the core domain is downstream; accept conformity where a generic subdomain is downstream; and invest in OHS/PL where your context is upstream of many.

---

## Context Mapping as a Discovery Tool

A context map is first a tool for finding out what is really going on, and only then a design artifact. Evans's advice in ch. 14 is to describe the existing terrain before planning any transformation, and Vernon repeats it: map what *is*, not what you hope will be.

**Mapping the as-is state.** Gather the people who build and run the systems (not only architects) and walk real business flows end to end, for example "a product owner creates a product with a discussion" or "a cargo is misdirected and rerouted". For each hop, ask: which model handles this, who owns it, how does data cross, who translates, and what happens when the other side changes? Useful signals:

- **Translation points.** Wherever someone says "well, in *their* system that's called…", there is a boundary, and possibly an unacknowledged ACL living in a spreadsheet or a person's head.
- **Meetings and escalations.** Recurring cross-team syncs reveal Partnerships; tickets that wait months reveal Conformist relationships wearing Customer-Supplier labels.
- **Shared databases and libraries.** These are Shared Kernels whether anyone agreed to them or not.
- **Areas where nobody can answer "what does this field mean?"**. These are Big Ball of Mud candidates.
- **Incidents.** Cross-context outages show which edges are synchronous and fragile.

**Mapping the to-be state.** Only after the as-is map is agreed, draw the target: which edges should change relationship (Conformist to ACL in front of the new core; bespoke integrations to an OHS), which contexts to split or merge, and where to put the Big Ball of Mud boundary for the strangler. The *difference* between the two maps is the strategic roadmap, and each changed edge usually implies both a code change and a team or organizational change. Keep both maps, date them, and revisit them quarterly. They drift as the organization moves.

**Collaborative techniques.** EventStorming (popularized for DDD practice by Brandolini and in Vernon's *DDD Distilled*) surfaces contexts and their boundaries from the flow of domain events; the DDD Crew's open-source Context Mapping cheat sheet and Bounded Context Canvas give teams a shared notation for edges and a per-context summary; and Domain Message Flow Modelling sketches the commands, events and queries between contexts for a specific scenario.

**Context Mapper DSL.** Context Mapper (contextmapper.org) is an open-source modelling toolkit whose Context Mapping Language (CML) describes contexts, relationships and even aggregates as text. It supports the full pattern vocabulary in this file, marks a map as `AS_IS` or `TO_BE`, and can generate graphical context maps, PlantUML diagrams and service-contract stubs. It also provides "architectural refactorings" such as splitting a bounded context or extracting aggregates, which let you transform a model step by step. The SaaSOvation map in CML:

```
ContextMap SaaSOvationMap {
    type = SYSTEM_LANDSCAPE
    state = AS_IS

    contains IdentityAccessContext, CollaborationContext, AgilePMContext

    IdentityAccessContext [U,OHS,PL] -> [D,ACL] CollaborationContext {
        implementationTechnology = "RESTful HTTP, custom media types"
    }

    IdentityAccessContext [U,OHS,PL] -> [D,ACL] AgilePMContext {
        implementationTechnology = "Messaging (domain event notifications)"
    }

    CollaborationContext [U,S,OHS,PL] -> [D,C,ACL] AgilePMContext {
        implementationTechnology = "Messaging (commands and events)"
    }
}

BoundedContext IdentityAccessContext implements IdentityAndAccess { type = APPLICATION }
BoundedContext CollaborationContext  implements Collaboration      { type = APPLICATION }
BoundedContext AgilePMContext        implements AgileProjectManagement {
    type = APPLICATION
    domainVisionStatement = "Help agile teams plan and track products, releases and sprints."
}

Domain SaaSOvation {
    Subdomain IdentityAndAccess      { type = GENERIC_SUBDOMAIN }
    Subdomain Collaboration          { type = SUPPORTING_DOMAIN }
    Subdomain AgileProjectManagement { type = CORE_DOMAIN }
}
```

Keep the `.cml` file in the repository, generate the diagram in CI, and maintain an `AS_IS` and a `TO_BE` variant side by side. Reviewing a pull request that changes `[D,CF]` to `[D,ACL]` on the edge into your core domain is a far better architecture conversation than any slide deck. Organizational maps are possible too: CML's `ORGANIZATIONAL` map type relates teams rather than systems, which makes the Team Topologies overlay explicit.

**Verifying the map against reality.** A drawn map is a hypothesis. Check it against runtime evidence (service-mesh and OpenTelemetry dependency graphs, schema-registry consumers, database grants) and against code (ArchUnit or dependency-cruiser reports of cross-context imports). Undrawn edges in the evidence are the most valuable finding of all, because they are integrations nobody is managing.

---

[← Back to Overview](00-overview.md)
