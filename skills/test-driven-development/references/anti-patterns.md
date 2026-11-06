# Anti-patterns

Smell, why it hurts, how to diagnose it, and the remedy with its pattern. Grouped by where the smell lives: the TDD process, individual tests, doubles, the suite, the design, and AI-agent work. Many come straight from the catalog's "When Not to Use / Pitfalls" sections and from Canon TDD's list of mistakes ([catalog](catalog/11-beyond-the-book.md#the-mistakes-canon-tdd-calls-out)).

## Process smells

### Writing all the tests first
- **Why it hurts:** Long red period with no feedback; the first passing test usually teaches something (awkward interface, wrong return type) that now costs twelve edits instead of one, and sunk cost discourages acting on it.
- **Diagnose:** Many failing tests appear in one step; the agent's first diff contains a whole test file.
- **Remedy:** One item at a time; keep the rest as list items ([Test List](catalog/04-test-driven-development-patterns.md#test-list), [Canon TDD](catalog/11-beyond-the-book.md#canon-tdd)).

### Skipping red
- **Why it hurts:** A test never seen failing may assert nothing, test the wrong unit, or not run at all.
- **Diagnose:** Implementation committed with or before its test; no failing run in the log; mutation testing finds survivors in "covered" code.
- **Remedy:** Run each new test red first; for test-after code, temporarily break the code and confirm the test notices ([Test First](catalog/04-test-driven-development-patterns.md#test-first)).

### Red for the wrong reason
- **Why it hurts:** The later green proves only that a typo was fixed.
- **Diagnose:** Failure output shows an import error, fixture error, or a different test failing; or zero tests ran.
- **Remedy:** Fix until the failure is the assertion on the missing behavior ([agent TDD loop](agent-tdd-loop.md)).

### Staying red too long
- **Why it hurts:** No feedback, a growing pile of unverified changes, fatigue.
- **Diagnose:** Red for more than a few minutes; edits without a hypothesis; diff spreading across files.
- **Remedy:** Revert to green and take a smaller step ([Do Over](catalog/05-red-bar-patterns.md#do-over), [Child Test](catalog/06-testing-patterns.md#child-test)).

### Debugging forward after a surprise
- **Why it hurts:** A surprising red means your model of the code is wrong; more typing compounds the error.
- **Diagnose:** Third consecutive attempt at the same test; print statements multiplying.
- **Remedy:** Revert, shift down to Fake It or Triangulate ([Obvious Implementation](catalog/07-green-bar-and-xunit-patterns.md#obvious-implementation)).

### Refactoring on red
- **Why it hurts:** Two changes at once with no safety net; a failure cannot be attributed.
- **Diagnose:** Renames and extractions in the same diff as the change that makes the test pass.
- **Remedy:** Quickest honest green first, then refactor ([Clean Code That Works](catalog/01-the-tdd-rhythm.md#clean-code-that-works)).

### Never refactoring
- **Why it hurts:** Duplication and fakes accumulate; TDD gets blamed for messy code.
- **Diagnose:** Constants matching test literals in production code; copy-paste siblings; no `tidy:`/`refactor:` commits.
- **Remedy:** Treat removing test-code duplication as part of the cycle ([Fake It](catalog/07-green-bar-and-xunit-patterns.md#fake-it), [Reconcile Differences](catalog/09-refactoring.md#reconcile-differences)).

### Gold plating (refactoring too far)
- **Why it hurts:** Abstractions with one variant cost reading time and lock in guesses.
- **Diagnose:** Strategy interfaces with one implementation; factories nobody varies.
- **Remedy:** Wait for the second occurrence; inline what does not pay ([Patterns That Emerge vs Patterns You Impose](catalog/08-design-patterns.md#patterns-that-emerge-vs-patterns-you-impose), [Inline Method](catalog/09-refactoring.md#inline-method)).

### Leaving the fake in
- **Why it hurts:** A constant that only satisfies the test is a bug with a passing test.
- **Diagnose:** Returned literal equals a test's expected value; mutation testing shows the expression untested; a property test fails.
- **Remedy:** Explain the constant with the test's inputs until it disappears; add a second bearing ([Fake It](catalog/07-green-bar-and-xunit-patterns.md#fake-it), [Triangulate](catalog/07-green-bar-and-xunit-patterns.md#triangulate)).

### Permanent low gear
- **Why it hurts:** Ceremony; the main reason people quit TDD.
- **Diagnose:** Faking `a + b`; three triangulation tests for an obvious rule.
- **Remedy:** Default to Obvious Implementation; downshift only on surprise ([Step Size](catalog/01-the-tdd-rhythm.md#step-size)).

### Implementation steps on the test list
- **Why it hurts:** Locks design before tests teach anything; yields structure-sensitive tests.
- **Diagnose:** Items name classes, maps, interfaces.
- **Remedy:** Rewrite items as behaviors ([test list guide](test-list-guide.md)).

### Mixing tidying and behavior in one commit
- **Why it hurts:** Reviewers must read everything at the strictest level; `git bisect` and reverts cannot separate the two.
- **Diagnose:** A `feat:` commit full of renames; a `refactor:` commit that changes assertions.
- **Remedy:** Split with `git add -p`, or redo tidying first ([Tidy First](catalog/11-beyond-the-book.md#tidy-first)).

## Test smells

### Assertion-free or assertion-light tests
- **Why it hurts:** Execute code without checking it; inflate coverage; cannot fail.
- **Diagnose:** No `expect`/`assert`; only `toBeDefined`, `is_ok()`, `NoError`, "does not throw".
- **Remedy:** Assert the outcome value ([Assertion](catalog/07-green-bar-and-xunit-patterns.md#assertion)); run mutation testing to find the rest.

### Copying actual output into expected values
- **Why it hurts:** The test asserts whatever the code does, bugs included.
- **Diagnose:** Unexplained precise literals (`47.83`, long strings); snapshot updates committed with the code change.
- **Remedy:** Derive the expected value from the requirement and show the arithmetic ([Evident Data](catalog/04-test-driven-development-patterns.md#evident-data)).

### Magic numbers instead of Evident Data
- **Why it hurts:** A failure a year later cannot tell you whether the code or the test is wrong; invites "fix by pasting".
- **Diagnose:** `toBe(1462.5)` with inputs scattered or in a fixture.
- **Remedy:** `gross - gross * taxRate - pension`, with simple inputs ([Evident Data](catalog/04-test-driven-development-patterns.md#evident-data), [Test Data](catalog/04-test-driven-development-patterns.md#test-data)).

### Multiple behaviors per test
- **Why it hurts:** A failure does not say which behavior broke; later assertions are skipped after the first failure.
- **Diagnose:** Test names with "and"; act-assert-act-assert sequences.
- **Remedy:** One logical assertion per test; split ([Test Method](catalog/07-green-bar-and-xunit-patterns.md#test-method)).

### Testing private structure
- **Why it hurts:** Breaks on every refactoring without protecting behavior.
- **Diagnose:** `as any` access, exported-for-test helpers, spies on the SUT's own methods.
- **Remedy:** Assert through the public surface; delete implementation-detail tests once behavior is covered ([When Should You Delete Tests](catalog/10-mastering-tdd.md#when-should-you-delete-tests)).

### Vacuous exception tests
- **Why it hurts:** `try { call() } catch (e) { expect(e)... }` passes when nothing throws; bare `toThrow()` or `#[should_panic]` passes on any error.
- **Diagnose:** Assertions only inside `catch`; matchers without a type or message.
- **Remedy:** Framework matcher with a type or stable message; assert on `Err` variants in Rust ([Exception Test](catalog/07-green-bar-and-xunit-patterns.md#exception-test)).

### Un-awaited async assertions
- **Why it hurts:** The test finishes before the promise settles and passes vacuously.
- **Diagnose:** `expect(p).rejects...` without `await` or `return`.
- **Remedy:** `await expect(...)`; enable the floating-promise lint rule.

### Mystery guest and general fixture
- **Why it hurts:** The reader cannot see why the expected value is right; one giant setup slows and couples everything.
- **Diagnose:** Expected values depend on data set in a distant `beforeEach` or shared file.
- **Remedy:** Builders with defaults; inline what the assertion depends on ([Fixture](catalog/07-green-bar-and-xunit-patterns.md#fixture)).

### Snapshot rot
- **Why it hurts:** `-u` without review turns snapshots into "copy actual into expected" at scale.
- **Diagnose:** Snapshot files changed in many commits with no discussion.
- **Remedy:** Small inline snapshots; review diffs like code; explicit assertions for the parts that matter.

## Double smells

### Structure-sensitive mocks
- **Why it hurts:** Pure refactorings turn many tests red, so refactoring stops.
- **Diagnose:** `verify`/`toHaveBeenCalledWith`/`.times(1)` on internal collaborators; tests break on Move Method or Inline Method.
- **Remedy:** State verification with fakes; interaction checks only where the interaction is the behavior ([Refactoring Safety Net](catalog/09-refactoring.md#refactoring-safety-net), [test doubles guide](test-doubles-guide.md)).

### Mocking what you don't own
- **Why it hurts:** Encodes guesses about a third-party API in every test; green while production breaks.
- **Diagnose:** Mocks of `fetch`, SDK clients, ORM sessions, `HttpClient`.
- **Remedy:** Adapter you own; learning or integration tests for the adapter; double the adapter ([Mock Object](catalog/06-testing-patterns.md#mock-object), [Learning Test](catalog/05-red-bar-patterns.md#learning-test)).

### Mock returning mock
- **Why it hurts:** Tests mirror a chain of calls; signals a Law of Demeter problem.
- **Diagnose:** Doubles configured to return other doubles.
- **Remedy:** Change the design so the SUT asks one collaborator for what it needs.

### Mocking values
- **Why it hurts:** Values have no behavior to substitute; the double can disagree with the real equality or arithmetic.
- **Diagnose:** Mocks of `Money`, `Date`, DTOs, records.
- **Remedy:** Build the value ([Value Object](catalog/08-design-patterns.md#value-object)).

### Drifting fakes
- **Why it hurts:** The fake ignores constraints the real store enforces; tests pass, production fails.
- **Diagnose:** No contract test runs against both fake and real implementation.
- **Remedy:** Shared contract suite ([Imposter](catalog/08-design-patterns.md#imposter), [Mock Object](catalog/06-testing-patterns.md#mock-object)).

## Suite smells

### Flaky tests in the gating suite
- **Why it hurts:** Teaches everyone to rerun red; a red bar stops meaning anything; under TCR it deletes work.
- **Diagnose:** Different results on reruns; retry settings; order-dependent failures.
- **Remedy:** Quarantine within the day; fix nondeterminism with injected clocks, seeds and fresh fixtures ([Isolated Test](catalog/04-test-driven-development-patterns.md#isolated-test)).

### Shared mutable state and order dependence
- **Why it hurts:** Tests pass alone and fail together; one defect cascades.
- **Diagnose:** Top-level mutable SUT instances; statics with locks in test modules; `beforeAll` with mutation.
- **Remedy:** Fresh fixture per test; shuffle runs to confirm ([Isolated Test](catalog/04-test-driven-development-patterns.md#isolated-test), [Singleton](catalog/08-design-patterns.md#singleton)).

### Slow inner loop
- **Why it hurts:** People run tests less, take bigger steps, and lose the feedback the method depends on.
- **Diagnose:** Unit-level behavior tested through a browser or full app boot; sleeps; per-test container restarts.
- **Remedy:** Push behavior tests down to small tests; share containers per suite and isolate per test; tier slow tests ([All Tests](catalog/07-green-bar-and-xunit-patterns.md#all-tests)).

### Skipped-test graveyard
- **Why it hurts:** Suggests coverage that does not exist; skipped tests rot.
- **Diagnose:** Many `skip`/`ignore`/`Disabled` without owners or reasons.
- **Remedy:** Fix, delete with a recorded gap, or assign an owner ([All Tests](catalog/07-green-bar-and-xunit-patterns.md#all-tests)).

### Coverage as the target
- **Why it hurts:** Rewards executing code, not checking it.
- **Diagnose:** High coverage, high escaped-defect rate, low mutation score.
- **Remedy:** Coverage as a floor; mutation testing on risky modules ([Mutation Testing](catalog/11-beyond-the-book.md#mutation-testing)).

### Red main
- **Why it hurts:** Nobody can tell their failure from someone else's; trust in the suite collapses.
- **Diagnose:** "The build is usually a bit red."
- **Remedy:** Check in only on green; merge queues; fix or revert immediately ([Clean Check-in](catalog/06-testing-patterns.md#clean-check-in)).

## Design smells exposed by tests

### Test-induced design damage
- **Why it hurts:** Layers of indirection exist only so everything can be mocked; code gets harder to read.
- **Diagnose:** One-implementation interfaces per class; service plus repository plus mapper for trivial CRUD.
- **Remedy:** Test at a level where design pressure helps (behavior through a module or service API); inline unpaid abstractions ([Is TDD Dead](catalog/11-beyond-the-book.md#is-tdd-dead)).

### Long setup, many doubles
- **Why it hurts:** The unit does too much or depends on too much.
- **Diagnose:** Fifteen lines of arrange for one assertion; five or more doubles.
- **Remedy:** Extract the rule into a value or function that takes only what it needs ([How Do You Know If You Have Good Tests](catalog/10-mastering-tdd.md#how-do-you-know-if-you-have-good-tests)).

### Hidden time and globals
- **Why it hurts:** Nondeterminism and order dependence.
- **Diagnose:** `Date.now()`, `SystemTime::now()`, singletons and service locators inside domain code.
- **Remedy:** Inject a clock or a value; replace singletons with parameters ([Pluggable Object](catalog/08-design-patterns.md#pluggable-object), [Singleton](catalog/08-design-patterns.md#singleton)).

## AI-agent smells

| Smell | Why it hurts | Diagnose | Remedy |
|---|---|---|---|
| Test tampering: weakening, skipping, deleting or rewriting a test to get green | Green is gamed; the spec silently changes | Test files in the diff without an announcement; looser matchers; new skips | Hard rule: announce and justify every test change; ask for tests you did not write. Under "make CI green" pressure, fix the regression in production code, show any new test red against the defective code (before the fix, or by reverting it), and run the full suite ([agent TDD loop](agent-tdd-loop.md#protecting-tests)) |
| Special-casing test inputs in production code | Passes the test, fails everyone else | `if (input === "tok-1")`, branches on test-only values | Revert; triangulate with a second example; add a property |
| Shared misunderstanding (same model writes test and code) | Green and wrong | Expected values computed with the code's own formula | Human-owned list; split sessions; mutation testing ([catalog](catalog/11-beyond-the-book.md#the-risk-of-the-ai-writing-both-test-and-code)) |
| Claiming red or green without running | Unverifiable report | No command output in the cycle | Run and quote the count |
| Giant steps | Unreviewable diffs; shared misreadings hide inside | Hundreds of lines per cycle | Child tests; one item per cycle ([How Large Should Your Steps Be](catalog/10-mastering-tdd.md#how-large-should-your-steps-be)) |
| Over-mocking generated tests | Structure-sensitive, green while integrated system is broken | Every collaborator mocked | Classicist core, doubles at ports |
| Ending the session on red or with `.only` | Next session or teammate starts broken | Final suite not run; count lower than baseline | Full run before the final report ([Clean Check-in](catalog/06-testing-patterns.md#clean-check-in)) |
| Characterization tests that assert what code *should* do | Not a safety net; fails on day one or hides behavior | Generated legacy tests that fail against current code | Assert current behavior; file bugs separately ([Switching to TDD Midstream](catalog/10-mastering-tdd.md#switching-to-tdd-midstream)) |
