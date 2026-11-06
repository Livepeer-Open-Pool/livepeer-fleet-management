# Agent TDD loop

The exact red-green-refactor loop for an AI coding agent in any harness (Claude Code, Codex, other Agent Skills hosts, or a plain chat with a human running commands). It operationalizes Canon TDD ([catalog](catalog/11-beyond-the-book.md#canon-tdd-mapped-onto-agentic-workflows)) with the hard rules from `SKILL.md`. Commands are typical defaults; check the project's scripts and installed versions before relying on a flag.

## The loop at a glance

```text
0  find harness  ->  1 baseline green  ->  2 test list (show it)
   ┌──────────────────────────────────────────────────────────────┐
   │ 3 pick ONE item -> 4 write ONE test -> 5 run it: RED?        │
   │      wrong reason -> fix test/harness, rerun                 │
   │      unexpected pass -> prove it can fail, mark [=]          │
   │ 6 name the gear -> 7 minimal code -> 8 run suite: GREEN?     │
   │      surprising red -> revert to last green, shift down      │
   │      3 failed attempts -> revert, write a child test         │
   │ 9 commit (behavior) -> 10 refactor on green, commit (tidy)   │
   │ 11 update list -> 12 report cycle                            │
   └──────────────── repeat until list empty ─────────────────────┘
13 final run of the full suite -> final report
```

## Step 0: find the harness

Look before you guess. Read the manifest and any `test` script.

| Signal in repo | Runner | Notes |
|---|---|---|
| `vitest` in `package.json` devDependencies or `vitest.config.*` | Vitest | Vitest strips types without checking them; add `tsc --noEmit` if type errors matter |
| `jest` in devDependencies or `jest.config.*` | Jest | `ts-jest` type-checks, `@swc/jest` and `babel-jest` do not |
| `"test": "node --test"` | `node:test` | Built-in runner |
| `Cargo.toml` | `cargo test` (maybe `cargo nextest run`) | Look for `.config/nextest.toml` |
| `pyproject.toml` / `pytest.ini` / `conftest.py` | pytest | Use the project's environment (`uv run`, `poetry run`, `.venv/bin/python -m pytest`) |
| `go.mod` | `go test` | |
| `build.gradle(.kts)` / `gradlew` | Gradle `test` | Use the wrapper `./gradlew` |
| `pom.xml` | Maven Surefire | Integration tests may run under Failsafe in `verify` |
| `*.csproj` / `*.sln` | `dotnet test` | |

Rules:

- **Never use watch mode.** `vitest` (without `run`), `jest --watch`, `cargo watch`, `bacon` and `ptw` wait for file changes and will hang a non-interactive shell. Use one-shot run commands and set a timeout.
- Prefer the project's package manager (`pnpm`, `yarn`, `npm`) and its `test` script when that script is a one-shot run. If the script starts a watcher, call the runner directly.
- If several runners exist (a monorepo), ask which package you are working in, or infer it from the files the task touches.

## Step 1: baseline

Run the relevant suite before touching anything.

- **Green:** record the count ("baseline: 212 passed") and start.
- **Red:** stop. Report the failing tests verbatim and ask whether to proceed. A cycle that starts on red cannot tell your failure from an existing one.
- **Flaky** (different results on reruns): report it. Do not build on a flaky signal; the user decides whether to quarantine it.

## Step 2: the test list

Write it per the [test list guide](test-list-guide.md), show it, and wait for confirmation only if it contains `[?]` items whose answers change the order or the behavior. Otherwise proceed and keep showing it.

## Steps 3 to 5: one test, run, read the failure

Write one test (Assert First, Evident Data, behavior-named). Then run only that test.

### Single-test and full-suite commands

| Stack | Run one test | Run the suite | Compile or type check only |
|---|---|---|---|
| Vitest | `npx vitest run src/cart.test.ts -t "totals two lines"` | `npx vitest run` | `npx tsc --noEmit` |
| Jest | `npx jest src/cart.test.ts -t "totals two lines"` | `npx jest` (`CI=true` disables interactive modes in some setups) | `npx tsc --noEmit` |
| `node:test` | `node --test --test-name-pattern="totals two lines" test/cart.test.js` | `node --test` | |
| Rust | `cargo test totals_two_lines` (substring of the test path) | `cargo test` or `cargo test --workspace` | `cargo test --no-run` |
| Rust, exact name | `cargo test -- --exact cart::tests::totals_two_lines` | | |
| Rust, integration file | `cargo test --test checkout totals` (runs `tests/checkout.rs`) | | |
| Rust, nextest | `cargo nextest run -E 'test(totals_two_lines)'` | `cargo nextest run` | |
| pytest | `python -m pytest tests/test_cart.py::test_totals_two_lines -q` | `python -m pytest -q` | |
| pytest, by keyword | `python -m pytest -k "totals and not slow" -q` | | |
| unittest | `python -m unittest tests.test_cart.CartTest.test_totals_two_lines` | `python -m unittest` | |
| Go | `go test ./cart -run '^TestTotalsTwoLines$' -count=1 -v` | `go test ./... -count=1` | `go vet ./...` or `go build ./...` |
| Go subtest | `go test ./cart -run 'TestCart/totals_two_lines' -count=1 -v` | | |
| Gradle (JUnit 5, Kotlin, Java) | `./gradlew test --tests 'com.shop.CartTest.totalsTwoLines'` | `./gradlew test` | `./gradlew compileTestJava` (or `compileTestKotlin`) |
| Maven Surefire | `mvn -q test -Dtest='CartTest#totalsTwoLines'` | `mvn -q test` (`mvn verify` for Failsafe) | `mvn -q test-compile` |
| .NET | `dotnet test --filter "FullyQualifiedName~CartTests.TotalsTwoLines"` | `dotnet test` | `dotnet build` |

Caching notes: Go caches passing results (use `-count=1` when you need a real rerun). Gradle may mark `test` up to date; use `--rerun-tasks` or `cleanTest test` when you need it to run again.

### Check that a test actually ran

A filter that matches nothing can look green. Always read the count.

| Stack | What "nothing ran" looks like |
|---|---|
| `cargo test` | `running 0 tests` ... `test result: ok. 0 passed; ... N filtered out`, exit 0 |
| `go test` | `testing: warning: no tests to run`, then `ok`, exit 0 |
| pytest | `no tests ran`, exit code 5 |
| Vitest | `No test files found` (exit 1); a `-t` filter that matches nothing typically shows the file's tests as skipped rather than failing, so read the passed/failed counts |
| Jest | `No tests found`, exit 1 unless `--passWithNoTests` |
| Gradle | `No tests found for given includes`, task fails |
| Maven | Surefire fails when `-Dtest` matches nothing, by default; the property that relaxes this has changed names across versions, so check yours |

### Classify the red

| Classification | Typical output | Action |
|---|---|---|
| **Right reason: assertion** | Vitest `AssertionError: expected false to be true`; Rust ``assertion `left == right` failed``; pytest `assert 0 == 3`; Go `--- FAIL: TestX ... got 0, want 3`; JUnit `expected: <3> but was: <0>` | Proceed to step 6 |
| **Right reason: missing API** (first test of a new symbol) | TS `TypeError: limiter.tryAcquire is not a function` or `Cannot find module './rate-limiter'`; Rust `error[E0425]: cannot find function`; Python `ImportError` / `AttributeError`; Go `undefined: Total`; JVM `cannot find symbol` | Add the smallest stub that compiles (return a wrong default), rerun, and get an assertion failure before implementing |
| **Wrong reason** | Syntax error in the test, wrong import path, fixture or container not running, a *different* test failing, a timeout, a missing environment variable | Fix the test or the harness. It is not red yet |
| **Unexpected pass** | Count shows the test passed | Stop. Prove it can fail: temporarily break the code (or the expected value) and rerun; restore. Then mark `[=]` or rewrite the test |

Quote the decisive line of output in the report. Never paraphrase a failure you did not see.

## Steps 6 to 8: gear, minimal code, green

1. Name the gear (Obvious Implementation, Fake It or Triangulate) and why, in one clause.
2. Write the minimum production change. Do not touch test files in this step.
3. Run the full relevant suite (the package or crate at least; the whole repo before the final report).
4. On a **surprising red**, revert production changes to the last green and shift down:

```bash
git restore --worktree -- src/            # tracked production files back to last commit
git clean -fd -- src/                     # remove new untracked production files (check the list first with -n)
git stash push -m "dead end: <idea>" -- src/   # alternative: keep the attempt for reference
```

Adapt the paths so test files survive the revert (Rust unit tests live inside `src/`; see the TCR pathspecs in the [catalog](catalog/11-beyond-the-book.md#a-script-for-rust-with-cargo-test)).

5. **Iteration cap:** three failed attempts on one item means the step is too big or the test is wrong. Revert, re-read the test against the requirement, and write a smaller child test, or ask.

## Steps 9 and 10: commit discipline

Commit only if the user or the harness allows it; never push without permission. If commits are not allowed, keep a checkpoint and propose the messages.

| Commit kind | Contains | Message prefix | Gate |
|---|---|---|---|
| Behavior | The new test plus the production code that made it pass | `feat:` / `fix:` | Full relevant suite green |
| Tidy / refactor | Structure-only production changes | `tidy:` or `refactor:` | Suite green, **no test file changed** |
| Test refactor | Test-only restructuring (builders, renames, table-driven) | `test:` | Suite green, **no production file changed**, same assertions |

Checks before a tidy commit:

```bash
git diff --cached --stat                                       # only production files?
git diff --cached --name-only | grep -Ei 'test|spec' && echo "STOP: test files in a tidy commit"
```

Without commit permission, a checkpoint can be a patch file in a scratch location (`git add -N <new files>; git diff > <scratch>/green-03.patch`), restored with `git restore -- . && git apply <scratch>/green-03.patch`. Say in the report that checkpoints are patches, not commits.

## Protecting tests

- Before every green report, list test files changed since the start of the task: `git diff --name-only <baseline-commit> -- '*test*' '*spec*' 'tests/'`. Every file in that list must be one you created or explicitly reported changing.
- Changing an existing assertion, adding `skip`/`only`/`#[ignore]`/`@Disabled`/`t.Skip`, loosening a matcher (`toEqual` to `toMatchObject`, exact to `toBeCloseTo`), or deleting a test is a **test change that must be announced** with the reason. For tests you did not write in this task, ask first.
- `.only` and `fit` left in a file silently disable the rest of the suite. Search for them before the final report.
- Production code must never branch on test inputs or on "am I under test" flags.
- **Under pressure the rules still hold.** In a "just make CI green, skip it if you must" request, a red test that caught a regression is fixed in production code. Any test you add with the fix must fail against the defective code: show it red before the fix (predicted, and labelled so, when you cannot run it), or, if the fix is already in, by reverting it or by a deliberate mutation. A test that passes on the buggy code does not pin the fix; pick the case the bug broke, and do not call a test a regression guard until you have checked that it would have caught the bug. Run the full suite, or give the user its command, before calling CI green; one file is not CI.
- When you write instructions for another agent, carry these rules into them: no edit, skip, loosening or deletion of any existing test, not only acceptance or protected tests, without announcing it and the reason.
- When the harness supports path-level permissions (for example, denying edits to test directories during implementation), suggest it to the user for split-role work; check the harness's own documentation for the syntax.

## Step 12: report each cycle

```text
Cycle 4 · item: "a rejected client is allowed again once the window has passed"
RED      cargo test window_rollover → 1 failed
         assertion `left == right` failed  left: false  right: true  (right reason: no window reset)
GEAR     Fake It → no; Triangulate → no; Obvious Implementation: reset count when now - start >= window
GREEN    cargo test → 9 passed; 0 failed
REFACTOR none needed
TESTS TOUCHED  tests/rate_limiter.rs (new test only)
COMMITS  feat: reset count after window rollover
LIST     [x] first allowed  [x] up to limit  [x] over limit rejected  [x] rollover resets
         [ ] clients independent  [+] request exactly at window boundary  [?] limit 0: reject or error?
```

Final report: the list (all `[x]`, `[=]` or `[-]` with reasons), the full-suite command and count, commits made, every test change, open `[?]` questions, and follow-ups (for example, "run cargo mutants on src/rate_limiter.rs").

## When you cannot run commands

In a chat without a shell, keep the same order but label predictions:

1. Show the test.
2. State "Expected red (not run): `<the failure you predict>`". Ask the user to run it, or continue only if they asked you to.
3. Show the minimal code only after the red step, and state "Expected green (not run)".
4. Give the full-suite command for the user to run before treating the work as done or CI as green.

Never write "the test fails" or "all tests pass" for something you did not execute.

## Split roles: the agent should not grade its own homework

If the same session writes the test and the code from the same misunderstanding, the test checks nothing independent ([catalog](catalog/11-beyond-the-book.md#the-risk-of-the-ai-writing-both-test-and-code)). In rising order of rigor:

1. **Human-approved list.** The human approves the test list and reads each new test before its implementation.
2. **Tests first, separately committed.** One session writes the tests from the requirement and commits them red; a fresh session implements with test files read-only.
3. **Independent checks.** Mutation testing on the changed module (Stryker, cargo-mutants, PIT, mutmut) and a property test or two that cannot be satisfied by special-casing.

## Recovering a session

- The test list plus the commit log is the state. On resume, run the suite, reprint the list, and continue from the first unchecked item.
- A single red test on a private branch is an acceptable bookmark ([Broken Test](catalog/06-testing-patterns.md#broken-test)); never leave one on a shared branch ([Clean Check-in](catalog/06-testing-patterns.md#clean-check-in)).
- Before ending, remove any pending-test markers you added for the list, or convert them to tracked work the user agreed to.

## Optional: TCR for an agent

When the user asks for TCR, run test-and-commit-or-revert after each production edit, reverting only production files so the red test survives ([relaxed TCR](catalog/11-beyond-the-book.md#the-red-bar-problem-and-relaxed-tcr)). Check the build before testing so a type error does not revert work. Squash the micro-commits before anything is shared. TCR needs a suite that runs in seconds; scope the test command to the module.

## Common agent failure modes

| Failure | Signal | Fix |
|---|---|---|
| Implemented before red | Production diff appears before any failing run in the transcript | Revert the production change, run the test, see red, redo |
| Whole list written as tests | Many new failing tests at once | Keep one, turn the rest into list items |
| Expected value copied from output | Expected literal equals what the code printed; no derivation | Re-derive from the requirement, write as Evident Data |
| Debugging forward | Third consecutive edit to make the same test pass | Revert and shift down |
| Giant step | One cycle changes hundreds of lines or many files | Split into child tests |
| Claimed green without a run | No command output in the cycle | Run, quote the count |
| Tests quietly edited | Test file in the diff with no announcement | Announce or revert the change |
| Ended on red or with `.only` | Final suite not run, or count lower than baseline | Run the full suite; compare with the baseline count |
