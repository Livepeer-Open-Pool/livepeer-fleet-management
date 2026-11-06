# Glossary

Precise definitions as this skill uses them, with the source tradition marked: **[Book]** *TDD by Example* (2002), **[Beck later]** Canon TDD, Test Desiderata, TCR, *Tidy First?*, **[Community]** later practice (Meszaros, GOOS, Feathers, property and mutation testing). Commonly confused pairs follow the alphabetical list.

## Terms

| Term | Definition | Source |
|---|---|---|
| **All Tests** | One command runs every test; modern runners discover tests automatically | [Book] |
| **Another Test** | A tangential idea goes on the test list; you return to the current test | [Book] |
| **Assert First** | Write the assertion first, then the action, then the setup | [Book] |
| **Assertion** | A boolean check of observable behavior that decides pass or fail without a human | [Book] |
| **Behavioral** (property) | A test fails when the behavior it covers changes | [Beck later] |
| **Break** | Step away when tired or stuck | [Book] |
| **Broken Test** | Solo only: end a session on one failing test as a bookmark | [Book] |
| **Canon TDD** | Beck's 2023 restatement: test list; one item becomes a runnable test; make it and all previous pass; optionally refactor; repeat | [Beck later] |
| **Characterization test** | A test that records what legacy code currently does, right or wrong, as a safety net before change | [Community] (Feathers) |
| **Cheap Desk Nice Chair** | Spend on the body's comfort and keep a sustainable pace | [Book] |
| **Child Test** | A smaller test written when the current test is too big to pass; the parent returns afterwards | [Book] |
| **Clean Check-in** | On a team, integrate only with all tests green | [Book] |
| **Clean code that works** | The goal; reached by "make it work, then make it right" | [Book] (phrase credited to Ron Jeffries) |
| **Collecting Parameter** | An object passed through calls to accumulate results | [Book] |
| **Command** | A request represented as an object (today often a closure or record) | [Book] |
| **Composable** (property) | Tests can be combined; any subset agrees with the full run | [Beck later] |
| **Composite** | A collection that acts like one of its members | [Book] |
| **Contract test** | One suite run against both a fake and the real implementation (or across a service boundary) | [Community] |
| **Crash Test Dummy** | A double that fails on demand to exercise error handling | [Book] |
| **Deterministic** (property) | Same result whenever nothing has changed | [Beck later] |
| **Do Over** | When lost, revert to the last green and start again with a smaller step | [Book] |
| **Double loop** | Outer failing acceptance test, inner unit TDD cycles | [Community] (GOOS) |
| **Dummy** | A double passed only to fill a parameter | [Community] (Meszaros) |
| **Equivalent mutant** | A mutation that does not change behavior; no test can kill it | [Community] |
| **Evident Data** | Expected values written as visible computation over the test's inputs | [Book] |
| **Explanation Test** | Explaining or asking about behavior in the form of a test | [Book] |
| **External Fixture** | Releasing external resources (files, sockets, rows) even when a test fails | [Book] |
| **Extract Interface / Extract Method / Inline Method / Move Method / Method Object / Add Parameter / Method Parameter to Constructor Parameter** | The book's refactorings (ch. 31); see [refactoring catalog](catalog/09-refactoring.md) | [Book] |
| **Factory Method** | Create objects through a method so callers depend on what they get, not the concrete class | [Book] |
| **Fake** | A working lightweight implementation (in-memory repository) used as a double | [Community] (Meszaros) |
| **Fake It** | Green-bar strategy: return the expected constant, then replace it with real expressions by removing test-code duplication | [Book] |
| **Fast** (property) | Runs quickly enough to run constantly | [Beck later] |
| **Fixture** | The objects a test runs against; built fresh per test | [Book] |
| **Gear** | Metaphor for step size: Triangulate (lowest), Fake It, Obvious Implementation (top) | [Book] |
| **Imposter** | A new implementation of an existing protocol (Sum as an Expression; a double for a collaborator) | [Book] |
| **Inspiring** (property) | A passing suite gives the confidence to act | [Beck later] |
| **Isolate Change** | Wall off the part to change before changing it | [Book] |
| **Isolated Test** | Tests independent of each other; any order, alone or together | [Book] |
| **Learning Test** | A test of a third-party API's behavior that your code relies on; kept as an upgrade tripwire | [Book] |
| **Log String** | Record call order in a string or list and assert on the whole log | [Book] |
| **Migrate Data** | Change a representation by keeping old and new forms live during the move (expand and contract) | [Book] |
| **Mock** (strict) | A double pre-programmed with expectations that fails on unexpected calls and verifies itself | [Community] (Meszaros) |
| **Mock Object** (book) | Beck's broad term for any controllable stand-in for an expensive or complicated resource | [Book] |
| **Mutation testing** | Deliberately altering code to check that some test fails; score = killed mutants over total | [Community] |
| **Null Object** | A do-nothing object implementing the protocol, so callers need no null checks | [Book] |
| **Obvious Implementation** | Green-bar strategy: type the real code when you know it; downshift on surprise | [Book] |
| **One Step Test** | Choose the next test that teaches something and needs one move | [Book] |
| **One to Many** | Make an operation work for one object, then a collection, keeping green | [Book] |
| **Pluggable Object** | Replace a repeated conditional with an object chosen once | [Book] |
| **Pluggable Selector** | Store which operation to call (a name or function) instead of subclassing | [Book] |
| **Predictive** (property) | Passing means the code is suitable for production | [Beck later] |
| **Property-based testing** | State a rule for all inputs; a generator searches for counterexamples and shrinks them | [Community] |
| **Readable** (property) | A reader can tell why the test exists and what it checks | [Beck later] |
| **Reconcile Differences** | Make two similar pieces identical step by step, then merge them | [Book] |
| **Red / green / refactor** | Failing test seen; passing suite; structure improved with the suite green | [Book] |
| **Refactoring** (TDD sense) | A change that keeps the current tests passing; only as strong as the suite | [Book] |
| **Regression Test** | Before fixing a defect, the smallest test that fails because of it | [Book] |
| **Seam** | A place to change behavior without editing the code there, for example a constructor parameter | [Community] (Feathers) |
| **Self Shunt** | The test itself (closure or local struct) plays the collaborator | [Book] |
| **Singleton** | One global instance; in TDD, refactored away | [Book] |
| **Specific** (property) | When it fails, the cause is obvious | [Beck later] |
| **Spy** | A stub that records calls for assertions afterwards | [Community] (Meszaros) |
| **Sprout / wrap** | Add new behavior in a new, test-driven function (sprout) or around an existing one (wrap) | [Community] (Feathers) |
| **Starter Test** | A first test so simple (empty, zero) that it settles the interface | [Book] |
| **Step size** | How much code changes between green bars | [Book] |
| **Structure-insensitive** (property) | A test does not fail when only the code's structure changes | [Beck later] |
| **Stub** | A double returning canned answers (indirect inputs) | [Community] (Meszaros) |
| **TCR** | test && commit \|\| revert: commit on green, discard on red | [Beck later] |
| **Template Method** | A fixed sequence with overridable steps (setUp, run, tearDown) | [Book] |
| **Test** | An automated procedure that decides pass or fail on its own; a noun, not an activity | [Book] |
| **Test Data** | Few, simple, distinct values chosen for the reader | [Book] |
| **Test Desiderata** | Twelve desirable, sometimes conflicting test properties | [Beck later] |
| **Test double** | Umbrella term for dummy, stub, spy, mock and fake | [Community] (Meszaros) |
| **Test First** | Write the test before the code it tests | [Book] |
| **Test List** | Written list of behaviors to test, updated as you learn | [Book] |
| **Test Method** | One method or `it` block per behavior, named as a claim | [Book] |
| **Test-induced design damage** | Indirection added only to make code mockable | [Community] (DHH, 2014) |
| **Tidying** | A tiny structure-only change (guard clause, explaining variable) | [Beck later] |
| **Triangulate** | Generalize only when two or more examples force it | [Book] |
| **Two Rules** | Write new code only when an automated test fails; eliminate duplication | [Book] |
| **Value Object** | Immutable object compared by value | [Book] |
| **Walking skeleton** | Thinnest end-to-end slice built, deployed and tested first | [Community] (GOOS) |
| **Writable** (property) | Cheap to write relative to the code it checks | [Beck later] |

## Supporting terms

| Term | Definition | Source |
|---|---|---|
| **Acceptance test (ATDD)** | A test of a whole slice, in domain language, driving development from the outside; Beck was cautious about it in 2002 | [Book] / [Community] |
| **Approval / golden-master test** | Record a large output once, review it, then fail on any change; tool-supported characterization | [Community] |
| **BDD** | Behavior-Driven Development (Dan North, 2006): tests named and structured as behavior sentences, often Given/When/Then | [Community] |
| **Expand and contract (parallel change)** | Add the new form alongside the old, migrate callers, then remove the old; the large-scale form of Migrate Data and One to Many | [Community] |
| **Flaky test** | A test whose result varies without a code change; violates Deterministic | [Community] |
| **Given / When / Then** | Arrange / act / assert phrased as context, event, outcome | [Community] |
| **Green bar** | All tests pass | [Book] |
| **Indirect input / indirect output** | Values a collaborator feeds into the SUT (stub them) / calls the SUT makes outward (spy or mock them) | [Community] (Meszaros) |
| **Influence diagram** | Appendix I's loops: stress reduces testing, which raises errors, which raises stress | [Book] |
| **Listen to the tests** | Treat painful tests (long setup, many mocks) as design feedback | [Community] (GOOS) |
| **Port / adapter** | An interface in your domain's terms (port) and its implementation against a real technology (adapter); the usual home for doubles | [Community] |
| **Spike** | Throwaway exploratory code written to learn, deleted before test-driving the real thing | [Community] (XP) |
| **Quarantine** | Moving a flaky test out of the gating suite with an owner and a deadline | [Community] |
| **Red bar** | At least one test fails; a compile error counts in the book | [Book] |
| **Relaxed TCR** | TCR variant that reverts only production code, or skips reverting on build errors | [Community] |
| **Shrinking** | A property-testing tool reducing a failing input to a minimal counterexample | [Community] |
| **Snapshot test** | The tool records output as the expected value; must be reviewed like any assertion change | [Community] |
| **SUT** | System under test: the unit whose behavior a test checks | [Community] |
| **Tell, don't ask** | Send commands to collaborators rather than querying their state; makes interaction testing natural | [Community] |
| **Test impact analysis** | Running only tests affected by a change; keeps the inner loop fast at scale | [Community] |
| **Test sizes (small / medium / large)** | Classification by resources used (in-process, one machine, distributed) rather than "unit vs integration" | [Community] |
| **Three amigos** | Product, test and development discuss examples together before building | [Community] |

## Commonly confused pairs

| Pair | The difference |
|---|---|
| **Fake It** vs **fake** | Fake It is a way to reach green (return a constant, then derive it). A fake is a test double (working lightweight implementation). Unrelated. |
| **Mock Object** (book) vs **mock** (strict) | Beck's term covers any stand-in. Meszaros's mock specifically pre-programs and verifies expectations. Use the precise word in reviews. |
| **Stub** vs **mock** | A stub feeds inputs and you assert on the SUT's result (state). A mock verifies the calls the SUT made (interaction). |
| **Spy** vs **mock** | Both check interactions; a spy records and you assert afterwards; a mock is told its expectations up front and fails on surprises. |
| **Isolated Test** vs isolating from collaborators | Isolated Test means tests independent of *each other*. Mocking every collaborator is a different idea, and overdone it makes tests structure-sensitive. |
| **Behavioral** vs **structure-insensitive** | A pair, not opposites: fail on behavior change, survive structure change. Mock-heavy tests usually fail the second. |
| **Specific** vs **predictive** | Narrow tests point at the broken line; broad tests predict production but only say "something in checkout broke". |
| **Test First** vs **TDD** | Test First is writing the test before the code. TDD adds the list, one test at a time, minimal code, refactoring and the two rules. |
| **TDD** vs **unit testing** | TDD is a development process; unit tests are an artifact. TDD does not prescribe test size; a failing integration test can drive code. |
| **Unit** = class? | No. The unit under test is best a behavior, often spanning several objects (Ian Cooper's argument, per the catalog). |
| **Refactoring** vs **tidying** vs **rewriting** | Refactoring keeps current tests green; tidyings are tiny refactorings; a rewrite changes behavior or lacks a green bar between steps. |
| **Regression Test** vs **characterization test** | A regression test asserts the *correct* behavior a bug violated. A characterization test asserts *current* behavior, right or wrong. |
| **Learning Test** vs **characterization test** | Learning tests target someone else's library; characterization tests target your own legacy code. |
| **Child Test** vs **Starter Test** | A starter test begins a module; a child test splits a test that turned out too big. |
| **Broken Test** vs **Clean Check-in** | Solo bookmark on a private branch vs team rule that shared code is always green. They do not conflict; context decides. |
| **Triangulate** vs **property-based testing** | Triangulation picks two or three bearings by hand to force a generalization; a property states the rule and lets a generator pick hundreds. |
| **Coverage** vs **mutation score** | Coverage: lines executed. Mutation score: changes your tests would notice. |
| **Test Data** vs **Evident Data** | Test Data is choosing inputs; Evident Data is showing how the expected value follows from them. |
| **Fixture** vs **External Fixture** | Setup of objects vs guaranteed release of external resources. |
| **Pluggable Object** vs **Pluggable Selector** | An object carrying varying behavior vs a stored name or function selecting one operation. |
| **Imposter** vs **test double** | Every double is an imposter for its collaborator, but imposters are also production designs (Sum posing as Expression). |
| **Composite** vs **Collecting Parameter** | A group acting as one item vs an object accumulating results across calls. |
| **Value Object** vs **entity** | Identity by value vs identity that persists through change (see the domain-driven-design skill). |
| **Null Object** vs **Option** | A neutral stand-in that hides absence vs a type that forces callers to handle it; use Option when absence is a business fact. |
| **Step size** vs **test size** | Step size is how much code changes between greens; a short test can still demand a big step. |
| **Canon TDD** vs **ATDD / BDD** | Canon TDD is the inner developer loop; ATDD and BDD drive slices from acceptance-level examples, usually as an outer loop. |
| **TCR** vs **commit on green** | TCR also reverts on red automatically; commit-on-green only makes reverting cheap. |
| **Inside-out** vs **outside-in** | Core domain first (classicist) vs from the system boundary inward with doubles for the next layer (mockist). |
