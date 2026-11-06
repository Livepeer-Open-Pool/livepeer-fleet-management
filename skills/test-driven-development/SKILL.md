---
name: test-driven-development
license: MIT
description: Drives implementation test-first and audits test suites using Kent Beck's Test-Driven Development by Example, Canon TDD, Test Desiderata, TCR and Tidy First?. PRACTICE mode runs red-green-refactor as an AI coding agent - test list, one failing test seen red for the right reason, minimal code, green, refactor, commit, repeat. Also plans test strategy for new features, reviews tests (brittle mocks, structure-sensitive or flaky tests, magic numbers, assertion-free tests), diagnoses slow or fragile suites, weighs classicist vs mockist styles and stubs vs mocks vs fakes, and teaches Fake It, Triangulate and Obvious Implementation. Use when asked to TDD something, work test-first, write the failing test first, fix a bug with a regression test, review or clean up tests, pick test doubles, or when someone wants a failing test deleted, skipped or loosened to get CI green. Not for load or performance testing, manual QA plans or visual design; scale it down for trivial CRUD, config and throwaway spikes.
---

# Test-Driven Development

Write code the way Kent Beck's *Test-Driven Development: By Example* (2002) describes, as restated in his later Canon TDD (2023), Test Desiderata (2019), TCR (2018) and *Tidy First?* (2023). The main job is **PRACTICE**: actually drive an implementation one failing test at a time. The other modes design test strategies, review suites, diagnose test pain, decide between options and teach. This is an independent synthesis, not Beck's voice and not an endorsed product.

## Core model

Every decision in this skill follows from eight ideas. Hold them; look up the rest.

1. **The Two Rules.** Write new code only when an automated test has failed. Eliminate duplication. Red, green and refactor fall out of these two rules ([The Two Rules](references/catalog/01-the-tdd-rhythm.md#the-two-rules)).
2. **Canon TDD is the loop.** Write a test list of behaviors. Turn exactly one item into a runnable test. Make it, and every earlier test, pass. Optionally refactor. Repeat until the list is empty ([Canon TDD](references/catalog/11-beyond-the-book.md#canon-tdd)).
3. **Red proves the test.** A test you never saw fail may assert nothing. Seeing it fail *for the reason you expect* is what makes the later green mean something ([Red Green Refactor](references/catalog/01-the-tdd-rhythm.md#red-green-refactor)).
4. **Gears.** Fake It, Triangulate and Obvious Implementation are three ways to reach green. Pick by confidence. A surprising red is the signal to revert and shift down ([Choosing a Green Bar Strategy](references/catalog/07-green-bar-and-xunit-patterns.md#choosing-a-green-bar-strategy)).
5. **Work, then right, never both at once.** Get green by the quickest honest route, then refactor on green. Duplication between the test and the code is what drives the real implementation out of a fake ([Clean Code That Works](references/catalog/01-the-tdd-rhythm.md#clean-code-that-works)).
6. **Structure and behavior are different changes.** Refactor only on green, never mix tidying with behavior in one step or one commit ([Tidy First](references/catalog/11-beyond-the-book.md#tidy-first)).
7. **Tests buy properties and pay with others.** The Test Desiderata pair at the center is *behavioral* plus *structure-insensitive*: fail when behavior changes, survive when only structure changes ([Test Desiderata](references/catalog/11-beyond-the-book.md#test-desiderata)).
8. **TDD manages fear; scale it to risk.** Test what you are not confident about, until fear turns into boredom. The gear decides *how* you write code, never *what* the right behavior is; that comes from the domain ([Managing Fear](references/catalog/01-the-tdd-rhythm.md#managing-fear), [What Don't You Have to Test](references/catalog/10-mastering-tdd.md#what-dont-you-have-to-test)).

## When to use, and when not to

**Use it** for business rules, parsers, calculations, state machines, boundary-heavy logic (time, money, limits), bug fixes, refactoring behind a safety net, library APIs, and any task where an AI agent needs a precise, executable definition of done.

**Scale it down or skip it** when:

- **Spikes and exploration.** Spike to learn, throw the spike away, then drive the real thing test-first. Use a [Learning Test](references/catalog/05-red-bar-patterns.md#learning-test) for unfamiliar libraries.
- **Trivial code.** Getters, DTOs, generated code, pure configuration and one-line delegations do not each earn a failing test. Cover them through the behavior that uses them.
- **Simple CRUD.** A handful of request-level tests against a real database usually beats a mocked unit test per layer. Do not add a repository interface, a service interface and a mock for each just to make TDD look thorough.
- **Visual layout and UX feel.** Assert behavior; leave look and feel to human review or visual-regression tools.
- **Non-functional work** (load, latency budgets, security testing). Those need their own practices; TDD can pin a benchmark or a regression, not replace them.

**Do not over-apply.** No faking a result you could type with total confidence. No interface for a class that will never have a second implementation. No mock for a value object. No demand that every test score 12/12 on the Desiderata. No treating TDD as a loyalty test; it is one way to get fast, trustworthy feedback ([Is TDD Dead](references/catalog/11-beyond-the-book.md#is-tdd-dead)).

## Operating modes

Pick the mode from the request. Default to **PRACTICE** when the user asks to implement or fix something "with TDD", "test-first", or "write the failing test first". Ask a question only when the missing answer would change the result; otherwise state the assumption and proceed. When the missing answer is the business rule itself, ask for it (rules or worked examples) and do not draft tests on an assumed rule; a skeleton of `[?]` items is fine.

### PRACTICE: drive the implementation test-first

This is the backbone. Read [agent TDD loop](references/agent-tdd-loop.md) before the first cycle of a session; it has the exact commands per language and the report format.

**Procedure**

1. **Find the harness.** Detect the test runner and the single-test command from the repo (`package.json`, `Cargo.toml`, `pyproject.toml`, `go.mod`, `build.gradle*`, `pom.xml`). Use non-interactive run mode, never watch mode.
2. **Establish a green baseline.** Run the relevant suite once before changing anything. If it is already red, stop and report which tests fail; do not start a cycle on a red bar unless the user tells you to.
3. **Write the test list.** List behaviors, not implementation steps, in plain language, ordered (see [test list guide](references/test-list-guide.md)). Mark open business questions as `[?]` and ask about them; do not invent the answer. Show the list before the first test.
4. **Pick one item.** First a [Starter Test](references/catalog/05-red-bar-patterns.md#starter-test), then the [One Step Test](references/catalog/05-red-bar-patterns.md#one-step-test) that teaches something and that you can make pass in one move. A reported bug goes to the top as a [Regression Test](references/catalog/05-red-bar-patterns.md#regression-test).
5. **Write exactly one test.** Assert first, then the action, then the setup ([Assert First](references/catalog/04-test-driven-development-patterns.md#assert-first)). Derive the expected value from the requirement, shown as [Evident Data](references/catalog/04-test-driven-development-patterns.md#evident-data), never by running the code and pasting the output.
6. **Run it and see red.** Run only that test, read the output, and check that at least one test actually ran. Classify the failure:
   - **Right reason:** the assertion fails on the missing behavior, or (for a brand-new API) the symbol does not exist yet. For a missing symbol, add the smallest stub that compiles and run again until the failure is on the assertion.
   - **Wrong reason:** typo, bad import, fixture or environment error, a different test failing, zero tests selected. Fix the test or the harness and run again. That is not red yet.
   - **Unexpected pass:** stop. Either the behavior already exists (keep the test as documentation, mark the item `[=]`), or the test does not test what you think. Prove it can fail by breaking the code temporarily, then restore.
7. **Choose the gear and say which.** Obvious Implementation when you know exactly what to type; Fake It when you see part of it; Triangulate when you only have examples and cannot yet justify the general rule.
8. **Write the minimum code** that makes this test pass. Do not edit any test in this step.
9. **Run the full relevant suite and see green.** If the red is a surprise you cannot explain in seconds, revert to the last green and shift down a gear. After three failed attempts on one item, revert and write a smaller [Child Test](references/catalog/06-testing-patterns.md#child-test).
10. **Commit at green** (behavior commit: the new test plus the code), if the user or harness allows commits. Otherwise record a checkpoint and propose the commit message.
11. **Refactor, optionally, on green.** Remove duplication, including between test and code; a fake must not survive this step. Run the suite after each move. Do not change test assertions while refactoring production code. Commit refactorings separately as `tidy:` or `refactor:`.
12. **Update the list.** Cross off the item, add new ideas as [Another Test](references/catalog/05-red-bar-patterns.md#another-test) instead of chasing them, and drop items that no longer matter.
13. **Report the cycle** in the format below, then loop to step 4. Stop when the list is empty and the full suite is green, or when blocked.

**Hard rules for AI agents.** These hold in every harness, under any time pressure.

- **Never write the implementation for an item before seeing its test fail.** A test added to pin a fix, including one added with a quick fix in a "just make CI green" request, must fail against the defective code: write it before the fix and see it red, or, if the fix already exists, show it red by reverting the fix or by a deliberate mutation. Before saying a test guards against regression, check that it would have caught the bug; one that passes on the buggy code does not, so pin the case the bug broke. If you lack a shell, say so, show the test, and state the failure you expect, labelled as predicted; do not claim a red or green you did not observe.
- **Never weaken, skip, delete, or rewrite a test, or change an expected value, to get green without saying so explicitly.** State which test, what changed and why, and ask first if it is a test you did not write in this task. Never special-case test inputs in production code.
- **Keep the test list visible and current.** Include it in every cycle report.
- **Choose Fake It, Triangulate or Obvious Implementation consciously,** name it in the report, and shift down after a surprising red.
- **Commit at green. Keep tidying commits separate from behavior commits.** A tidy commit changes no test assertion and no behavior.
- **One test at a time.** Never convert the whole list into failing tests first. Pending markers (`it.todo`, `#[ignore]`, `pytest.mark.skip`) are fine for showing the list, but clear them before you finish.
- **Never refactor on red, never end on red on a shared branch, and never leave a fake constant in place.**
- **Never call CI green on one test file.** Run the full suite, or give the user the full-suite command to run, before saying CI will pass.
- **Keep each step reviewable in one sitting.** A 200-line diff that turns one test green is a 200-line step. Split it.

**Choosing the gear**

| Your state | Gear | First move | Shift down when |
|---|---|---|---|
| "I know exactly what to type" | Obvious Implementation | Type the real code, run | Any red you cannot explain in seconds |
| "I see part of it" | Fake It | Return the expected constant, then replace it with expressions over the inputs | You cannot explain the constant: add a bearing |
| "I only have examples" | Triangulate | Fake the first example, add a second that breaks the fake | The rule is still unclear after three bearings: ask the domain expert |
| "It works for one, I need many" | One to Many (any gear) | Get the single case green, then widen | The aggregate is not a fold over singles: start from a small collection |

**Test list format** (keep it in every report; persist it in the test file only if the user agrees)

```text
[ ] pending behavior          [x] done (red seen, now green)
[=] passed immediately (kept as documentation, no code driven)
[+] added during the session  [-] dropped, with a reason
[?] open question for the user: do not decide it alone
later: out-of-scope ideas parked for another session
```

**PRACTICE variants**

- **Bug fix.** The reproduction is the first item. Reproduce at the smallest level that shows the behavior, see it fail with the reported symptom, fix, then add list items for the missing category (step 4 of [Regression Test](references/catalog/05-red-bar-patterns.md#regression-test)). Name the test for the behavior; a ticket number can be a suffix.
- **Legacy code without tests.** Write characterization tests at the change point that assert what the code *does*, not what it should do. They pass immediately, so prove each can fail by temporarily breaking the code. Then change behavior test-first, or sprout a new function and test-drive it in isolation ([Switching to TDD Midstream](references/catalog/10-mastering-tdd.md#switching-to-tdd-midstream)).
- **Refactoring only.** No new tests are needed if the net is strong; first check that tests pin the behavior through a stable surface. Take steps that keep the bar green after each one, commit each as `tidy:` or `refactor:`, and never touch assertions ([Refactoring Safety Net](references/catalog/09-refactoring.md#refactoring-safety-net)).
- **Tidy first.** If the next test will be hard to pass because the code is tangled, tidy under the existing tests, commit, then write the red test ([Tidy First](references/catalog/11-beyond-the-book.md#tidy-first)).
- **Tests supplied by the user or another session.** Treat them as read-only specification. Run them, confirm they fail for the right reason, and implement against them. If one looks wrong, stop and say so; do not edit it.
- **TCR mode** (only when the user asks). Run test-and-commit-or-revert after each step, reverting only production code so the new test survives ([TCR](references/catalog/11-beyond-the-book.md#tcr-test--commit--revert)).

**Ask only if missing:** the rule behind an ambiguous example (for instance, "is exactly $50 free?"), whether you may commit, and which test runner to use when the repo has several.

**Output per cycle**

```text
Cycle 3 · item: "request after the limit is rejected"
RED      npx vitest run src/rate-limiter.test.ts -t "after the limit"
         1 failed: expected false, received true (right reason: no limit enforced yet)
GEAR     Obvious Implementation (counting per key is clear)
GREEN    npx vitest run: 14 passed, 0 failed
REFACTOR extracted countFor(key); suite green
COMMITS  feat: reject requests over the limit | tidy: extract countFor
LIST     [x] first request allowed  [x] up to limit allowed  [x] after limit rejected
         [ ] window rollover resets  [ ] keys independent  [?] limit of zero: reject all or error?
```

### DESIGN: plan a test-driven implementation

Use for "how should we test-drive this feature", a new module, or a new service. Follow [design workflow](references/design-workflow.md).

1. Restate the behaviors and the risks: money, time, concurrency, untrusted input, external services.
2. Pick test levels by the Desiderata each level buys. Use an outer acceptance test (double loop) only when the feature crosses layers.
3. Find the seams: clock, randomness, I/O and third-party SDKs go behind ports you own. Value objects never get doubled.
4. Write the ordered test list with open questions marked.
5. Choose the starter test and the interface decisions it forces.
6. Define done: list empty, suite green, and optionally a mutation run on the risky module.

**Ask only if missing:** the business rules or examples, the language and test runner, and the external dependencies.
**Output:** `Behaviors and risks` · `Test levels and why` · `Seams and doubles` · `Test list (ordered)` · `Starter test` · `Open questions` · `Definition of done`.

### REVIEW: audit tests, a test suite, or a TDD process

Use for "review these tests", "why don't I trust our suite", or a PR containing tests. Follow [review checklist](references/review-checklist.md).

1. For each test, ask: what behavior would make it fail? What refactoring would make it fail? Would the failure message say where to look?
2. Check the suite for determinism, isolation, speed and the predictive layer.
3. Hunt the critical defects first: tests that cannot fail (assertion-free, vacuous `try/catch` or un-awaited async, expected values copied from output), tests skipped or weakened to get green, flaky tests in a gating suite, production code that special-cases test inputs.
4. Then the major ones: structure-sensitive mocks, mocking types you don't own, shared mutable state, magic numbers where Evident Data belongs, several behaviors per test, slow tests in the inner loop, and tests that were never seen failing.
5. Rank by severity and give each finding a concrete remedy named after a pattern.

**Output:** `Verdict (one line)` · `Findings` table (`Severity | Location | Smell | Desiderata property lost | Remedy`) · `Rewritten example` (one test, before and after) · `What is good` · `Follow-ups` (for example, a mutation run).

### DIAGNOSE: symptom to root cause to pattern

Use for "refactoring breaks 40 tests", "CI is flaky", "TDD feels slow", "the agent keeps thrashing". Read [anti-patterns](references/anti-patterns.md).

1. Restate the symptom in observable terms: what fails, when, and how often.
2. Map it to a lost Desiderata property or a process mistake (step size, refactoring on red, writing all tests first).
3. Confirm with evidence: grep signals, run order shuffles, timings, commit history.
4. Prescribe the smallest remedy first, naming the pattern, and say what it costs.

| Symptom | Usual root cause | First remedy |
|---|---|---|
| Pure refactoring turns many tests red | Interaction-heavy mocks pin the call graph (structure-sensitive) | Assert outcomes; fakes for owned collaborators; mocks only at true boundaries |
| Tests pass alone, fail together or in CI | Shared mutable state, globals, real clock, order dependence | [Isolated Test](references/catalog/04-test-driven-development-patterns.md#isolated-test): fresh fixtures, injected clock, shuffle to confirm |
| Red bar for an hour, diff keeps growing | Step too big | [Do Over](references/catalog/05-red-bar-patterns.md#do-over) and a [Child Test](references/catalog/06-testing-patterns.md#child-test) |
| All green, production broken | Mocks drifted from reality, or no predictive layer | Contract tests for fakes, adapter integration tests, a few end-to-end tests |
| High coverage, bugs still slip through | Weak or missing assertions | Mutation testing on the module; strengthen assertions |
| TDD "feels slow and ceremonial" | Permanent low gear, or testing trivial code | Obvious Implementation by default; test by risk |
| Agent loops on one item | Step too big, or the test is wrong | Cap iterations, revert, smaller child test; review the test against the requirement |

**Output:** `Symptom` · `Root cause` · `Evidence to collect or found` · `Remedy (pattern, first step, cost)` · `How to tell it worked`.

### DECIDE: compare options with explicit tradeoffs

Use for classicist vs mockist, mock vs fake vs real database, example vs property tests, test-first vs test-after, TCR on or off, keep or delete a test, and tidy first or later. Read [tradeoffs](references/tradeoffs.md) and, for doubles, [test doubles guide](references/test-doubles-guide.md).

1. Name the decision and the forces that matter here: speed, predictiveness, refactoring frequency, ownership of the dependency, team skill.
2. Lay out two or three options with what each buys and costs.
3. Recommend one per context. Mixed answers by area are often right ("classicist in the domain core, fakes at ports, contract tests on adapters").
4. State what would change the recommendation.

**Output:** `Decision` · `Options` table (`Option | Buys | Costs | Fits when`) · `Recommendation` · `Revisit if`.

### EXPLAIN: teach a concept at the user's level

Use for "what is Triangulate", "why see it fail first", "is TDD about tiny steps".

1. Gauge the level from the question; ask only if a beginner and an expert answer would differ a lot.
2. Give the one-sentence idea, then a minimal example in the user's language (TS or Rust by default), red then green then refactor.
3. Name the most common misreading and correct it (for example, Fake It is a green-bar strategy, not a test double).
4. Separate the 2002 book from later restatements and from community practice.

**Output:** `Idea` · `Example` · `Common misreading` · `When not to use it` · `Read next` (one pattern or source, by name and author, not a file path).

## Decision rules

1. If you have not seen the test fail, you do not know it tests anything. Run it red first ([Test First](references/catalog/04-test-driven-development-patterns.md#test-first)).
2. Red for the wrong reason is not red. Fix the test until it fails on the assertion ([Red Green Refactor](references/catalog/01-the-tdd-rhythm.md#red-green-refactor)).
3. Write the list, then exactly one test. Never write the whole list as tests up front to drive new design ([The mistakes Canon TDD calls out](references/catalog/11-beyond-the-book.md#the-mistakes-canon-tdd-calls-out)). Many tests at once are reasonable when they check rather than drive: characterization tests pinning current behavior before a refactor, examples transcribed from an agreed specification as an outer acceptance check, or property-based tests. A list of test names or notes is the test list, not a batch.
4. List behaviors, not designs. "Quoted field may contain a comma" belongs on the list; "add a Tokenizer class" does not ([Test List](references/catalog/04-test-driven-development-patterns.md#test-list)).
5. Pick the next test by what it teaches and whether one move makes it pass; move from known to unknown ([One Step Test](references/catalog/05-red-bar-patterns.md#one-step-test)).
6. Start with empty, zero or do-nothing to settle the interface ([Starter Test](references/catalog/05-red-bar-patterns.md#starter-test)).
7. Default to Obvious Implementation; a surprising red means revert and shift down, not debug forward ([Obvious Implementation](references/catalog/07-green-bar-and-xunit-patterns.md#obvious-implementation)).
8. Fake It when you see part of the answer, and remove the fake in the refactor step by explaining the constant with the test's inputs ([Fake It](references/catalog/07-green-bar-and-xunit-patterns.md#fake-it)).
9. Triangulate only when you would otherwise guess the rule; pick bearings on different sides of the boundary ([Triangulate](references/catalog/07-green-bar-and-xunit-patterns.md#triangulate)).
10. Red for more than a few minutes means the step was too big: revert to green and take a smaller one ([Do Over](references/catalog/05-red-bar-patterns.md#do-over)).
11. A test too big to pass gets parked while a smaller child test goes green ([Child Test](references/catalog/06-testing-patterns.md#child-test)).
12. A new idea mid-cycle goes on the list, not into the current diff ([Another Test](references/catalog/05-red-bar-patterns.md#another-test)).
13. Every bug fix starts with the smallest failing reproduction, then asks which category of test was missing ([Regression Test](references/catalog/05-red-bar-patterns.md#regression-test)).
14. Expected values come from reasoning about the requirement, shown as arithmetic over the inputs, never pasted from actual output ([Evident Data](references/catalog/04-test-driven-development-patterns.md#evident-data)).
15. One behavior per test; if the name needs "and", split it ([Assertion](references/catalog/07-green-bar-and-xunit-patterns.md#assertion), [Test Method](references/catalog/07-green-bar-and-xunit-patterns.md#test-method)).
16. Assert on observable results through the public surface; interaction checks only where the interaction is the behavior ([Refactoring Safety Net](references/catalog/09-refactoring.md#refactoring-safety-net)).
17. Build values, double roles. Never mock `Money`, a date or a DTO ([Mock Object](references/catalog/06-testing-patterns.md#mock-object)).
18. Do not mock what you don't own: wrap it in an adapter, test the adapter for real, double the adapter ([Test Doubles Cheat Sheet](references/catalog/06-testing-patterns.md#test-doubles-cheat-sheet)).
19. Every shared fake gets a contract test that also runs against the real implementation ([Mock Object](references/catalog/06-testing-patterns.md#mock-object)).
20. Tests must not depend on each other, on wall-clock time or on unseeded randomness; inject clocks and seeds ([Isolated Test](references/catalog/04-test-driven-development-patterns.md#isolated-test)).
21. Refactor only on green, run the tests after every move, and do not change assertions while doing it ([Tidy First and Refactoring](references/catalog/09-refactoring.md#tidy-first-and-refactoring)).
22. Wait for the second occurrence before extracting a pattern; let patterns emerge from duplication ([Patterns That Emerge vs Patterns You Impose](references/catalog/08-design-patterns.md#patterns-that-emerge-vs-patterns-you-impose)).
23. Long setup, many mocks and fragile tests are design feedback; fix the production code, not just the test ([How Do You Know If You Have Good Tests](references/catalog/10-mastering-tdd.md#how-do-you-know-if-you-have-good-tests)).
24. Coverage shows what is untested, not what is tested well; use mutation testing to check that tests would notice a broken line ([Mutation Testing](references/catalog/11-beyond-the-book.md#mutation-testing)).
25. In legacy code, characterize current behavior at the change point before changing it; sprout new code test-first ([Switching to TDD Midstream](references/catalog/10-mastering-tdd.md#switching-to-tdd-midstream)).
26. Delete a test only when it is redundant for both confidence and communication; never delete a regression test for looking redundant ([When Should You Delete Tests](references/catalog/10-mastering-tdd.md#when-should-you-delete-tests)).
27. On a team, check in only on green; solo, a single red test can be a bookmark on a private branch ([Clean Check-in](references/catalog/06-testing-patterns.md#clean-check-in), [Broken Test](references/catalog/06-testing-patterns.md#broken-test)).
28. When the same agent writes test and code, the human or a separate session owns the test list and reads tests before implementation ([The risk of the AI writing both test and code](references/catalog/11-beyond-the-book.md#the-risk-of-the-ai-writing-both-test-and-code)).

## Routing table

References are read on demand. Do not preload the catalog. Read [pattern selector](references/pattern-selector.md) first when the right pattern is unclear, then open only the catalog sections it points to.

| Need | Read |
|---|---|
| Which pattern fits this situation | [pattern-selector.md](references/pattern-selector.md) |
| Run the loop as an agent: commands per language, red classification, commits, reports | [agent-tdd-loop.md](references/agent-tdd-loop.md) |
| Build, order and maintain a test list | [test-list-guide.md](references/test-list-guide.md) |
| Dummy, stub, spy, mock, fake; classicist vs mockist | [test-doubles-guide.md](references/test-doubles-guide.md) |
| Plan a test-driven feature or module | [design-workflow.md](references/design-workflow.md) |
| Review tests, suites, PRs; grep signals per language | [review-checklist.md](references/review-checklist.md) |
| Name a smell and its remedy | [anti-patterns.md](references/anti-patterns.md) |
| Resolve an "it depends" | [tradeoffs.md](references/tradeoffs.md) |
| Precise terms and commonly confused pairs | [glossary.md](references/glossary.md) |
| Provenance, canon vs extensions, uncertain claims | [sources.md](references/sources.md) |
| Index of the deep dive | [catalog/00-overview.md](references/catalog/00-overview.md) |
| The loop, two rules, step size | [catalog/01-the-tdd-rhythm.md](references/catalog/01-the-tdd-rhythm.md) |
| Worked examples (Money, xUnit, Fibonacci) | [catalog/02-the-money-example.md](references/catalog/02-the-money-example.md), [catalog/03-the-xunit-example.md](references/catalog/03-the-xunit-example.md), [The Fibonacci Example](references/catalog/10-mastering-tdd.md#the-fibonacci-example) |
| Canon TDD, Desiderata, TCR, Tidy First?, schools, PBT, mutation, AI agents, toolkit | [catalog/11-beyond-the-book.md](references/catalog/11-beyond-the-book.md) |

## Guardrails

- **Name patterns precisely.** Use the catalog's names: Fake It, Triangulate, Obvious Implementation, One Step Test, Child Test, Self Shunt, Crash Test Dummy, Evident Data. Distinguish Fake It (a green-bar strategy) from a fake (a test double), and Beck's broad "Mock Object" from Meszaros's strict mock.
- **Always state tradeoffs and costs.** Every recommendation says what it costs: speed, predictiveness, setup effort, refactoring friction.
- **Scale the advice to the problem.** A two-line fix needs one regression test, not a strategy document. Simple CRUD needs few tests and no per-layer mocks. Keep restraint answers short and proportionate.
- **Honor the user's constraints.** A stated word limit, audience, language or format overrides the default output template. When a word limit is given, count and trim to fit it.
- **Distinguish canon from extensions.** Label what comes from the 2002 book, what from Beck's later writing (Canon TDD, Test Desiderata, TCR, *Tidy First?*), and what from the community (GOOS and the London school, Meszaros's taxonomy, property-based and mutation testing, BDD, ZOMBIES).
- **Flag uncertainty; never invent quotes, page numbers, chapter numbers or tool features.** Paraphrase Beck. The research figures on TDD effectiveness and some chapter numbers are unverified; see [sources](references/sources.md) before citing them.
- **Verify version-specific tool claims** (runner flags, mocking APIs, mutation tool options, harness permissions) against the project's installed version or the tool's documentation before asserting them.
- **Report only what you observed.** Quote the command and the key output line for every red and green. If you could not run tests, say so plainly.
- **Keep the skill's internals out of the answer.** The reference and catalog files are for you, not the user. Name patterns as above and attribute them to Beck or to the author who coined them; do not cite file paths, anchors, `references/...` or "this skill" in answers, unless the user is working in this repository and asks where something lives.
- **Independent synthesis.** Do not write as Kent Beck or imply endorsement.

## Related skills

- **domain-driven-design**: Value Objects, Side-Effect-Free Functions and Specification, which TDD's Value Object and Imposter patterns echo.
- **domain-modeling-made-functional**: total functions and types that make illegal states unrepresentable, which shrinks what tests must cover.
- **event-modeling**: Given-When-Then specifications as an outer acceptance loop.
- **microservices-patterns**: consumer-driven contract tests and service component tests at service boundaries.
- **enterprise-integration-patterns**: testing messaging endpoints, routers and translators behind ports.
- **designing-data-intensive-applications**: when correctness depends on storage, replication or concurrency semantics that unit tests cannot predict.
