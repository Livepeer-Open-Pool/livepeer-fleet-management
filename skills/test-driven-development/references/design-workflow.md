# Design workflow

How to plan a test-driven implementation of a new feature, module or service before the first cycle: which behaviors, which test levels, which seams, which doubles, which first test. The output is a short plan that PRACTICE mode then executes. In TDD, design is not finished up front; this plan fixes only what is expensive to change later (boundaries, seams, test levels) and leaves the internal design to emerge from refactoring ([Patterns That Emerge vs Patterns You Impose](catalog/08-design-patterns.md#patterns-that-emerge-vs-patterns-you-impose)).

## When to run it

| Situation | Depth |
|---|---|
| A pure function or small module | Skip most steps: write the test list and start |
| A feature touching storage, time, network or other services | The full workflow, in about a page |
| A new service or subsystem | Full workflow plus an outer acceptance test and a walking skeleton |
| Legacy code you must change | Steps 1, 3 and 4 at the change point; characterization tests first ([Switching to TDD Midstream](catalog/10-mastering-tdd.md#switching-to-tdd-midstream)) |

## The procedure

### 1. Behaviors and risks

Write what the feature must *do*, as observable outcomes, and what could go wrong.

- Collect concrete examples from the requirement, with numbers.
- Mark the risk hot spots: money and rounding, time and time zones, concurrency, limits and boundaries, untrusted input, external services, data migrations.
- List ambiguities as open questions. Do not resolve business rules yourself.

Risk decides depth: test hard where you are afraid, lightly where you are bored ([What Don't You Have to Test](catalog/10-mastering-tdd.md#what-dont-you-have-to-test)).

### 2. Test levels

Choose levels by the Test Desiderata each one buys ([The tradeoffs](catalog/11-beyond-the-book.md#the-tradeoffs)).

| Level | Buys | Pays with | Use for |
|---|---|---|---|
| Small: in-process, no I/O | Fast, deterministic, specific | Not predictive of wiring | Domain rules, parsing, calculations: where TDD cycles happen |
| Medium: real database or broker in a container, one process | Predictive for persistence and queries | Slower | Adapters, repositories, SQL, serialization |
| Large: full stack or across services | Most predictive | Slow, less specific, flakier | A few journeys and smoke tests |
| Contract | Predictive across a service boundary without full end-to-end | Setup and broker | Service-to-service APIs (see the microservices-patterns skill) |

Decide whether you need a **double loop**: one failing acceptance test that stays red across many inner cycles and goes green when the slice is done ([Application-Level Tests](catalog/10-mastering-tdd.md#application-level-tests)). Use it when a slice crosses layers; skip it for a pure module. For a brand-new service, start with a walking skeleton: the thinnest end-to-end path, deployed and tested ([London school](catalog/11-beyond-the-book.md#the-london-school-mockist)).

### 3. Seams and ports

Find every source of nondeterminism or slowness and give it a seam you own.

| Source | Seam | Double in small tests |
|---|---|---|
| Current time | `Clock` port or `now: () => Instant` parameter | Fake clock the test advances |
| Randomness, IDs, tokens | Generator parameter | Deterministic stub |
| Database | Repository port | In-memory fake + a contract test shared with the real adapter |
| Third-party API or SDK | Adapter you own | Stub or fake of the adapter; the real SDK only in adapter tests ([Learning Test](catalog/05-red-bar-patterns.md#learning-test)) |
| Outgoing effects that are the behavior (email, events, charges) | Port | Spy, asserting the message ([test doubles guide](test-doubles-guide.md)) |
| File system | Path or stream parameter; temp directories | Real temp dir with cleanup ([External Fixture](catalog/07-green-bar-and-xunit-patterns.md#external-fixture)) |

Rules: no seam for things that are already fast and deterministic; no interface until a second implementation (a fake counts) exists; never a double for a value object; no global singletons ([Singleton](catalog/08-design-patterns.md#singleton)).

### 4. The test list

Build and order it per the [test list guide](test-list-guide.md): behaviors only, starter test first, known to unknown, boundaries and error paths explicit, open questions marked `[?]`, properties added once the examples are green.

### 5. The starter test and the interface it forces

Write down the first test and the decisions it makes: names, parameter shape, return type (value, `Result`, union), where time comes from, error shape. These are the cheapest decisions to make now and the most expensive to change across fifty tests later ([Starter Test](catalog/05-red-bar-patterns.md#starter-test)).

### 6. Working agreement

- **Gear expectations:** where the rule is fuzzy (Triangulate), where it is obvious (Obvious Implementation).
- **Commits:** behavior commits at green; `tidy:` commits separate; tidy first when the next test is hard because of tangled code ([Tidy First](catalog/11-beyond-the-book.md#tidy-first)).
- **Agent roles:** who owns the list, who reads tests before implementations, whether tests are written by a separate session ([agent TDD loop](agent-tdd-loop.md)).

### 7. Definition of done

- Every list item `[x]`, `[=]` or `[-]` with a reason; every `[?]` answered.
- Full suite green, with the count reported; no new skips.
- Optional for risky modules: a mutation run with survivors reviewed ([Mutation Testing](catalog/11-beyond-the-book.md#mutation-testing)); a property for any round trip or law.

## Worked mini-example: password reset

Requirement: "A user can request a password reset. We email a link with a token valid for 30 minutes. A token works once. At most 3 requests per account per hour."

**1. Behaviors and risks.** Expiry at exactly 30 minutes (time boundary); single use (state); rate limit (boundary, time window); email is the visible effect; token secrecy (randomness).
Open questions: is 30:00 still valid? Should a 4th request fail visibly or silently (account enumeration)?

**2. Levels.** Small tests for the reset policy (expiry, single use, limit). Medium tests for the token store adapter against real Postgres in a container. One large test: request, then reset through HTTP. No double loop needed for the policy; one acceptance test for the slice.

**3. Seams.**

| Need | Seam | Small-test double |
|---|---|---|
| Time | `clock: () => Date` | Fake clock |
| Token value | `newToken: () => string` | Stub returning `"tok-1"`, `"tok-2"` |
| Storage | `ResetTokens` port | `InMemoryResetTokens` + contract suite run against `PgResetTokens` |
| Email | `Mailer` port | Spy: sending the link *is* the behavior |

No double for the `Email` value or the `Duration`.

**4. Test list (excerpt).**

```text
[ ] a request issues a token and emails a link containing it        <- starter
[ ] a token is valid 29 minutes after issue
[?] at exactly 30:00: valid or expired?
[ ] a token is rejected 31 minutes after issue
[ ] a token works once; the second use is rejected
[ ] the 3rd request within an hour is accepted, the 4th is refused
[?] a refused request: error to the caller, or silent (no enumeration)?
[ ] requests for different accounts are limited independently
[ ] the limit resets an hour after the first request
later: invalidate older tokens when a new one is issued?
```

**5. Starter test and the decisions it forces.**

```ts
it("issues a token and emails a link containing it", async () => {
  const sent: Email[] = [];
  const reset = new PasswordReset({
    clock: () => t0, newToken: () => "tok-1",
    tokens: new InMemoryResetTokens(), mailer: { send: async (m) => { sent.push(m); } },
  });
  await reset.request("ada@example.com");
  expect(sent).toEqual([resetEmail("ada@example.com", "https://app.example/reset?t=tok-1")]);
});
```

Decided here: dependencies arrive in one constructor object; `request` is async and returns nothing; the email is a value compared whole; the URL shape is fixed. The expiry and rate-limit logic do not exist yet.

**6 and 7.** Policy rules in Obvious Implementation except the rate window (Triangulate: boundary examples at 59:59, 60:00, 60:01 once the `[?]` is answered). Done means the list is complete, the contract suite passes for both stores, and the one HTTP journey is green.

## Fill-in template

```markdown
# TDD plan: <feature>

## Behaviors and risks
- Behaviors (observable, with examples):
- Risk hot spots:
- Open questions ([?]):

## Test levels
| Level | What it covers | Why this level |
|---|---|---|
| Small | | |
| Medium | | |
| Large / contract | | |
Double loop: yes/no, because ...

## Seams and doubles
| Source | Seam | Double in small tests | How the double is kept honest |
|---|---|---|---|

## Test list (ordered)
[ ] <starter>
[ ] ...
[?] ...
later: ...

## Starter test
<code sketch>
Decisions it forces: <names, types, error shape, time source>

## Working agreement
- Gears:
- Commits (behavior vs tidy):
- Who owns the list / reviews tests first:

## Definition of done
- [ ] list complete, [?] answered
- [ ] full suite green (<command>, count)
- [ ] optional: mutation run on <module>, survivors reviewed
```

## Common planning mistakes

| Mistake | Remedy |
|---|---|
| Designing the class diagram before any test | Plan seams and levels only; let internals emerge |
| An interface and a mock per layer for simple CRUD | A few medium tests against a real database |
| Every collaborator mocked in the plan | Classicist core; doubles at ports only |
| No predictive layer at all | One or two large tests or contract tests |
| Open questions answered by the planner | Mark `[?]`, ask the owner |
| Plan includes "write all tests first" | One item at a time ([Canon TDD](catalog/11-beyond-the-book.md#canon-tdd)) |
