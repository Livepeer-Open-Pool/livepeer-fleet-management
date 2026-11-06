# Review checklist

Checklists for reviewing tests, test suites, TDD process and testability of designs, with severity levels and concrete detection signals per language. The yardstick is Beck's Test Desiderata ([catalog](catalog/11-beyond-the-book.md#using-the-desiderata-in-code-review)): ask which properties each test buys and which it pays with. Do not demand 12 out of 12; demand that every loss is deliberate.

## Severity levels

| Severity | Meaning | Examples |
|---|---|---|
| **Critical** | The suite gives a false signal: a test cannot fail, a failure is hidden, or green is gamed | Assertion-free tests; exception tests that pass when nothing throws; un-awaited async assertions; expected values copied from output; tests skipped, deleted or loosened to get green without explanation; production code special-casing test inputs; flaky tests in a gating suite; `.only` committed; CI test step that cannot fail |
| **Major** | Tests work but cost a lot or protect little | Structure-sensitive mocks; mocking types you don't own; shared mutable state and order dependence; real clock, sleep or unseeded randomness; several behaviors per test; magic numbers in money or time logic; slow tests in the inner loop; missing boundary or error tests for risky logic; snapshots updated without review; tests never seen failing (test-after with no mutation check) |
| **Minor** | Readability and upkeep | Vague names; mystery-guest fixtures; redundant triangulation scaffolding; over-long names; inconsistent structure |

## Questions to ask of every test

1. **What behavior change would make this test fail?** If none, it is not behavioral (critical when it cannot fail at all).
2. **What pure refactoring would make it fail?** If renaming, extracting or inlining would break it, it is structure-sensitive.
3. **If it failed in CI tomorrow, would the message say where to look?** That is specificity.
4. **Same result alone, in the suite, in parallel, at midnight, in another time zone?** Isolation and determinism.
5. **Can a newcomer tell why it exists from the name and body?** Readability.
6. **Is it paying for predictiveness with speed on purpose?**

## Checklist: an individual test

- [ ] Has at least one assertion on an observable outcome (critical if not)
- [ ] Can fail: async assertions awaited; exception tests use the framework matcher; no `try/catch` that swallows the failure path (critical)
- [ ] Expected value derived from the requirement and shown as [Evident Data](catalog/04-test-driven-development-patterns.md#evident-data), not a pasted literal (critical if pasted; major if merely magic)
- [ ] One behavior; the name needs no "and" ([Test Method](catalog/07-green-bar-and-xunit-patterns.md#test-method))
- [ ] Asserts through the public surface, not private fields or private-method spies ([Assertion](catalog/07-green-bar-and-xunit-patterns.md#assertion))
- [ ] Interaction checks only where the interaction is the behavior ([test doubles guide](test-doubles-guide.md))
- [ ] No doubles for values; no direct doubles of third-party types
- [ ] No wall-clock time, sleeps, unseeded randomness or network
- [ ] Builds its own fixture or uses a fresh one; cleans up external resources ([External Fixture](catalog/07-green-bar-and-xunit-patterns.md#external-fixture))
- [ ] Inputs are simple and distinct; no value plays two roles ([Test Data](catalog/04-test-driven-development-patterns.md#test-data))
- [ ] Error tests match a type or stable message, not "anything thrown" ([Exception Test](catalog/07-green-bar-and-xunit-patterns.md#exception-test))
- [ ] Setup is short; long setup is reported as design feedback, not just test noise

## Checklist: a test suite

- [ ] One command runs everything ([All Tests](catalog/07-green-bar-and-xunit-patterns.md#all-tests)); the inner-loop subset runs in seconds
- [ ] Passes with shuffled order and in parallel ([Isolated Test](catalog/04-test-driven-development-patterns.md#isolated-test))
- [ ] No retries masking flakiness; flaky tests quarantined with an owner and a date
- [ ] Skipped tests are few, each with a reason and an owner
- [ ] A predictive layer exists: adapter tests against real infrastructure, a few end-to-end or contract tests
- [ ] Shared fakes have contract tests run against the real implementation
- [ ] Learning tests for critical third-party assumptions, grouped where upgraders will find them ([Learning Test](catalog/05-red-bar-patterns.md#learning-test))
- [ ] Coverage used as a floor; mutation testing run on risky modules, survivors reviewed ([Mutation Testing](catalog/11-beyond-the-book.md#mutation-testing))
- [ ] CI fails when tests fail (no `continue-on-error`, no `|| true`, no `--passWithNoTests` hiding an empty run)

## Checklist: a TDD process or a PR

- [ ] Every new branch in production code is demanded by some test ("which failing test asked for this?") ([The Two Rules](catalog/01-the-tdd-rhythm.md#the-two-rules))
- [ ] Bug fixes include a regression test that fails without the fix ([Regression Test](catalog/05-red-bar-patterns.md#regression-test))
- [ ] Structure and behavior changes are in separate commits; tidy commits change no test assertions ([Tidy First and Refactoring](catalog/09-refactoring.md#tidy-first-and-refactoring))
- [ ] Changes to existing tests are explained in the PR description
- [ ] Steps are small enough to review; no single commit both reshapes and changes behavior
- [ ] Main is green at every merge ([Clean Check-in](catalog/06-testing-patterns.md#clean-check-in))

## Checklist: AI-authored changes

- [ ] Tests read *before* the implementation; expected values trace to the requirement, not to the code
- [ ] No existing test modified, skipped or deleted without an explicit note
- [ ] No production branch keyed on test values, environment flags or magic inputs
- [ ] Assertions are substantive (not just "does not throw", "is defined", "has type")
- [ ] Doubles are not wrapped around everything; at least one test exercises the real collaborators
- [ ] The cycle reports show the red runs, with output
- [ ] Mutation run on the changed module, or a property test that cannot be satisfied by special-casing ([catalog](catalog/11-beyond-the-book.md#the-risk-of-the-ai-writing-both-test-and-code))

## Checklist: testability of a design

- [ ] Time, randomness, I/O and third-party APIs enter through parameters or ports you own
- [ ] Domain rules live in values or functions constructible in one line
- [ ] No singletons, service locators or module-level mutable state that tests must reset ([Singleton](catalog/08-design-patterns.md#singleton))
- [ ] Interfaces exist where a second implementation (often a fake) exists, not everywhere
- [ ] The test needs at most one or two doubles; more suggests the class coordinates too much ([How Do You Know If You Have Good Tests](catalog/10-mastering-tdd.md#how-do-you-know-if-you-have-good-tests))

## Detection signals

Grep finds candidates, not verdicts. Read each hit in context before reporting it. Patterns below are for `rg` (ripgrep); adapt to `grep -E`.

### TypeScript / JavaScript (Vitest, Jest)

```text
Focused or skipped:        rg -n '\b(it|test|describe)\.(only|skip)\b|\b(fit|fdescribe|xit|xdescribe)\(' -g '*.{test,spec}.{ts,tsx,js}'
Assertion-light:           rg -n 'toBeDefined\(\)|toBeTruthy\(\)|not\.toThrow\(\)' -g '*.test.*'
Tests with no expect:      rg -L 'expect\(' -g '*.test.*'   (files with none; then check per test)
Bare toThrow:              rg -n 'toThrow\(\)' -g '*.test.*'
Vacuous try/catch:         rg -n -A6 'try \{' -g '*.test.*'  (look for assertions only inside catch)
Floating async asserts:    rg -n '^\s*expect\(.*\)\.(rejects|resolves)' -g '*.test.*'  (missing await/return)
Private access:            rg -n 'as any\)?\.|\[.private|spyOn\([^,]+, *"_' -g '*.test.*'
Spying internals:          rg -n 'vi\.spyOn|jest\.spyOn' -g '*.test.*'  (on the SUT itself?)
Module mocking:            rg -n 'vi\.mock\(|jest\.mock\(' -g '*.test.*'
Interaction-only:          rg -n 'toHaveBeenCalled(Times|With)?' -g '*.test.*'  (compare with state assertions)
Real time / sleeps:        rg -n 'Date\.now\(\)|new Date\(\)|setTimeout\(|sleep\(' -g '*.test.*'
Randomness:                rg -n 'Math\.random|crypto\.randomUUID' -g '*.test.*'
Shared module state:       rg -n '^(let|const) \w+ = new ' -g '*.test.*'  (top-level mutable SUT)
Snapshots:                 rg -n 'toMatch(Inline)?Snapshot' -g '*.test.*'
```

### Rust

```text
Ignored:                   rg -n '#\[ignore'
Bare should_panic:         rg -n '#\[should_panic\]'          (no expected = "...")
Weak result checks:        rg -n 'assert!\(.*\.is_(ok|err|some|none)\(\)\)'
Ignored results:           rg -n 'let _ = ' -g '*test*' -g 'tests/**'
Shared mutable statics:    rg -n 'static .*(Mutex|RwLock|AtomicUsize|OnceLock)' -g 'tests/**' -g '*test*'
Real time / sleeps:        rg -n 'thread::sleep|SystemTime::now|Instant::now|Utc::now|Local::now'
Strict call counts:        rg -n '\.times\(\d+\)|expect_\w+\(\)' (mockall everywhere?)
Unseeded randomness:       rg -n 'thread_rng\(\)|rand::random'
```

Note: Rust unit tests live inside `src/` under `#[cfg(test)]`; search both `src/` and `tests/`.

### Python (pytest, unittest)

```text
Skipped / xfail:           rg -n '@pytest\.mark\.(skip|xfail)|@unittest\.skip|pytest\.skip\('
Tests without assert:      rg -L 'assert|raises|assert_' -g 'test_*.py'
Truthiness-only asserts:   rg -n '^\s*assert \w+\s*$|assert True'
Patching:                  rg -n 'mock\.patch\(|mocker\.patch\(|monkeypatch\.setattr'
Interaction-only:          rg -n 'assert_called(_once)?(_with)?'
Real time / sleeps:        rg -n 'time\.sleep|datetime\.now\(|datetime\.utcnow\(|time\.time\('
Randomness:                rg -n 'random\.(random|randint|choice)\(' -g 'test_*.py'
Broad raises:              rg -n 'pytest\.raises\(Exception\)'
Rerun plugins:             rg -n 'reruns|flaky' -g '*.{toml,ini,cfg,py}'
```

### Go

```text
Skipped:                   rg -n 't\.Skip\(' -g '*_test.go'
Sleeps / real time:        rg -n 'time\.Sleep|time\.Now\(\)' -g '*_test.go'
Error-only assertions:     rg -n 'assert\.NoError|require\.NoError' -g '*_test.go'  (any value assertion after?)
Wildcard matchers:         rg -n 'gomock\.Any\(\)' -g '*_test.go'
Global state in tests:     rg -n '^var \w+ = ' -g '*_test.go'; rg -n 'func TestMain'
```

### Java / Kotlin

```text
Disabled:                  rg -n '@Disabled|@Ignore'
Sleeps:                    rg -n 'Thread\.sleep|delay\(' -g '*Test.{java,kt}'
Verify-heavy:              rg -n 'verify\(|verifyNoMoreInteractions|coVerify' -g '*Test.{java,kt}'
Static/final mocking:      rg -n 'mockStatic|PowerMock|mockkStatic|mockkObject'
Weak asserts:              rg -n 'assertTrue\(.*(!= null|isPresent)' -g '*Test.java'
Heavy context for units:   rg -n '@SpringBootTest' (unit-level behavior booting the whole app?)
Matcher wildcards:         rg -n '\bany\(\)|anyString\(\)' -g '*Test.{java,kt}'
```

### Config and CI

```text
Retries masking flakes:    rg -n 'retry:|retries|rerunFailingTestsCount|--reruns|flakyTestRetries'
Tests that cannot fail CI: rg -n 'continue-on-error: true|\|\| true' .github .gitlab-ci.yml
Empty runs passing:        rg -n 'passWithNoTests'
Watch mode in CI scripts:  rg -n '"test": "(vitest|jest --watch)' package.json
Coverage-only gates:       rg -n 'coverageThreshold|fail_under|--cov-fail-under' (is there any mutation check?)
Huge timeouts:             rg -n 'testTimeout|timeout:\s*\d{5,}'
Mutation config present:   rg --files | rg 'stryker\.conf|mutants\.toml|pitest|mutmut'
```

### History signals (process review)

- Large behavior commits that add tests and hundreds of lines of code together suggest test-after; confirm with the author rather than accusing.
- Commits titled "fix tests" or "update snapshots" right after behavior commits: check whether expectations were loosened.
- Tidy commits that touch test assertions are mislabeled.

## Report format

```markdown
**Verdict:** <one line: e.g. "Two tests cannot fail; the rest are structure-sensitive but salvageable.">

| Severity | Location | Smell | Desiderata property lost | Remedy |
|---|---|---|---|---|
| Critical | cart.test.ts:41 | Exception test passes when nothing throws | Behavioral | Use `expect(() => ...).toThrow(InvalidQty)` (Exception Test) |

**Before / after:** one rewritten test.
**What is good:** keep these.
**Follow-ups:** shuffle run, mutation run on <module>, contract test for <fake>.
```
