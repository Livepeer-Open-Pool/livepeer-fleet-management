# Pattern selector

Situation, symptom or goal in; pattern out. Read this first, then open only the catalog section it names. Every one of the 59 patterns in the catalog appears in the [master index](#master-index-all-59-patterns) at the end; the essays and later extensions follow it.

## Where are you in the cycle?

```text
Before any test exists
├─ no list yet .................................. Test List
├─ blank file, first test of a module ........... Starter Test
├─ about to rely on a library ................... Learning Test
├─ a bug was reported ........................... Regression Test (top of the list)
└─ untested legacy code at the change point ..... characterization tests (Switching to TDD Midstream)

Choosing the next test
├─ several items available ...................... One Step Test (teaches something, one move)
├─ new idea arrives mid-cycle ................... Another Test (write it down, keep going)
├─ teammate asks how it should behave ........... Explanation Test
└─ the best item is still too big ............... Child Test

Writing the test
├─ where to start inside the test ............... Assert First
├─ what values to use ........................... Test Data, then Evident Data for the expectation
├─ the test needs other tests' state ............ Isolated Test (fresh fixture)
├─ shared setup across tests .................... Fixture (builders), External Fixture (cleanup)
├─ naming it .................................... Test Method
├─ expecting an error ........................... Exception Test
└─ checking the outcome ......................... Assertion

Red bar
├─ red for the right reason ..................... go to green
├─ red for minutes, no new information .......... Do Over, then a smaller One Step Test
├─ red because the test is too big .............. Child Test
└─ tired, irritated, guessing ................... Break (and Cheap Desk Nice Chair)

Getting to green
├─ I know exactly what to type .................. Obvious Implementation
├─ I see part of it ............................. Fake It
├─ I only have examples ......................... Triangulate
└─ works for one, need many ..................... One to Many

Refactoring on green
├─ two similar pieces ........................... Reconcile Differences
├─ need to change one part of a big method ...... Isolate Change, Extract Method
├─ change a data representation ................. Migrate Data
├─ indirection no longer helps .................. Inline Method
├─ need a second implementation ................. Extract Interface
├─ method uses another object's data ............ Move Method
├─ long method full of temporaries .............. Method Object
├─ method needs new information ................. Add Parameter
└─ same argument passed to every method ......... Method Parameter to Constructor Parameter

Ending a session
├─ solo, coming back later ...................... Broken Test (private branch only)
└─ shared branch ................................ Clean Check-in (All Tests green)
```

## Getting started and choosing tests

| Situation | Pattern | Catalog |
|---|---|---|
| Starting a feature; many cases in your head | Test List | [catalog](catalog/04-test-driven-development-patterns.md#test-list) |
| Need a definition of "test" that survives deadlines | Test | [catalog](catalog/04-test-driven-development-patterns.md#test) |
| Deciding when to write the test | Test First | [catalog](catalog/04-test-driven-development-patterns.md#test-first) |
| First test of a module: interface questions dominate | Starter Test | [catalog](catalog/05-red-bar-patterns.md#starter-test) |
| Picking among list items | One Step Test | [catalog](catalog/05-red-bar-patterns.md#one-step-test) |
| A tangent appears mid-cycle | Another Test | [catalog](catalog/05-red-bar-patterns.md#another-test) |
| A defect was reported | Regression Test | [catalog](catalog/05-red-bar-patterns.md#regression-test) |
| Unsure how a library behaves; upgrading a dependency | Learning Test | [catalog](catalog/05-red-bar-patterns.md#learning-test) |
| Explaining behavior to a teammate, reviewer, product owner or agent | Explanation Test | [catalog](catalog/05-red-bar-patterns.md#explanation-test) |
| A test is too big to make pass | Child Test | [catalog](catalog/06-testing-patterns.md#child-test) |
| Full decision sequence for "what do I do now?" | Choosing the Next Test | [catalog](catalog/05-red-bar-patterns.md#choosing-the-next-test) |

## Writing a good test

| Problem with the test | Pattern | Catalog |
|---|---|---|
| Long setup, weak assertion; name promises one thing, checks another | Assert First | [catalog](catalog/04-test-driven-development-patterns.md#assert-first) |
| `foo`, `42`, copied production records; same value in two roles | Test Data | [catalog](catalog/04-test-driven-development-patterns.md#test-data) |
| Magic expected number (`1462.5`); nobody knows if code or test is wrong | Evident Data | [catalog](catalog/04-test-driven-development-patterns.md#evident-data) |
| Passes alone, fails in the suite; order-dependent | Isolated Test | [catalog](catalog/04-test-driven-development-patterns.md#isolated-test) |
| Output eyeballed; `expected false to be true`; asserts internals | Assertion | [catalog](catalog/07-green-bar-and-xunit-patterns.md#assertion) |
| Same 15 lines of setup in five tests; or a mystery-guest `setUp` | Fixture | [catalog](catalog/07-green-bar-and-xunit-patterns.md#fixture) |
| Temp files, ports, rows left behind after failures | External Fixture | [catalog](catalog/07-green-bar-and-xunit-patterns.md#external-fixture) |
| `test1`, `testCartWorks`, names with "and" | Test Method | [catalog](catalog/07-green-bar-and-xunit-patterns.md#test-method) |
| Error path untested, or `try/catch` test that passes when nothing throws | Exception Test | [catalog](catalog/07-green-bar-and-xunit-patterns.md#exception-test) |
| Running everything takes several commands; skipped tests pile up | All Tests | [catalog](catalog/07-green-bar-and-xunit-patterns.md#all-tests) |
| Weighing which properties a test buys | Test Desiderata Applied | [catalog](catalog/04-test-driven-development-patterns.md#test-desiderata-applied) |

## Hard-to-test collaborators

| What makes it hard | Pattern | Catalog |
|---|---|---|
| Slow, external, nondeterministic resource (DB, network, clock, random) | Mock Object (choose dummy, stub, spy, mock or fake; see [test doubles guide](test-doubles-guide.md)) | [catalog](catalog/06-testing-patterns.md#mock-object) |
| Need to check a listener or callback received the right calls | Self Shunt | [catalog](catalog/06-testing-patterns.md#self-shunt) |
| Order of calls is the behavior (setUp, run, tearDown; begin, write, commit) | Log String | [catalog](catalog/06-testing-patterns.md#log-string) |
| Error handling for failures you cannot provoke (disk full, timeout) | Crash Test Dummy | [catalog](catalog/06-testing-patterns.md#crash-test-dummy) |
| Global state fights isolation | Singleton (refactor it away) | [catalog](catalog/08-design-patterns.md#singleton) |
| Need a second implementation of a concrete dependency | Extract Interface | [catalog](catalog/09-refactoring.md#extract-interface) |
| Quick reference for all doubles | Test Doubles Cheat Sheet | [catalog](catalog/06-testing-patterns.md#test-doubles-cheat-sheet) |

## Getting to green

| Your state | Pattern | Catalog |
|---|---|---|
| Know the answer; can type it now | Obvious Implementation | [catalog](catalog/07-green-bar-and-xunit-patterns.md#obvious-implementation) |
| See part of it; want green fast, then derive the rest | Fake It | [catalog](catalog/07-green-bar-and-xunit-patterns.md#fake-it) |
| Have examples, not the rule | Triangulate | [catalog](catalog/07-green-bar-and-xunit-patterns.md#triangulate) |
| Operation on a collection | One to Many | [catalog](catalog/07-green-bar-and-xunit-patterns.md#one-to-many) |
| Compare the three on one problem | Worked Example: Three Roads to the Same Green | [catalog](catalog/07-green-bar-and-xunit-patterns.md#worked-example-three-roads-to-the-same-green) |
| Choosing and shifting gears | Choosing a Green Bar Strategy | [catalog](catalog/07-green-bar-and-xunit-patterns.md#choosing-a-green-bar-strategy) |
| Surprising red after a confident step | Downshift: revert, then Fake It or Triangulate; Do Over if lost | [catalog](catalog/05-red-bar-patterns.md#do-over) |

## Refactoring moves

| Duplication or design problem | Pattern | Catalog |
|---|---|---|
| Two near-duplicates (Dollar/Franc, copy-paste siblings) | Reconcile Differences | [catalog](catalog/09-refactoring.md#reconcile-differences) |
| The part you must change is tangled in a large method | Isolate Change | [catalog](catalog/09-refactoring.md#isolate-change) |
| Representation change (one value to many, float to integer cents) | Migrate Data | [catalog](catalog/09-refactoring.md#migrate-data) |
| Long method with comment-marked sections | Extract Method | [catalog](catalog/09-refactoring.md#extract-method) |
| Hops that add nothing; tangled tiny methods | Inline Method | [catalog](catalog/09-refactoring.md#inline-method) |
| A second implementation is needed (fake, provider, imposter) | Extract Interface | [catalog](catalog/09-refactoring.md#extract-interface) |
| Feature envy: method reads another object's fields | Move Method | [catalog](catalog/09-refactoring.md#move-method) |
| Long method whose locals block extraction | Method Object | [catalog](catalog/09-refactoring.md#method-object) |
| Method needs a new input; many callers | Add Parameter | [catalog](catalog/09-refactoring.md#add-parameter) |
| Same value passed to every method | Method Parameter to Constructor Parameter | [catalog](catalog/09-refactoring.md#method-parameter-to-constructor-parameter) |
| Refactoring keeps breaking tests | Refactoring Safety Net | [catalog](catalog/09-refactoring.md#refactoring-safety-net) |
| Should I tidy before, after, later or never? | Tidy First and Refactoring | [catalog](catalog/09-refactoring.md#tidy-first-and-refactoring) |

## Design shapes that emerge

Reach for these when a test or a duplication asks for them, not before ([Patterns That Emerge vs Patterns You Impose](catalog/08-design-patterns.md#patterns-that-emerge-vs-patterns-you-impose); [Where the Patterns Show Up](catalog/08-design-patterns.md#where-the-patterns-show-up)).

| Pressure | Pattern | Lighter modern form | Catalog |
|---|---|---|---|
| A request must be stored, queued, undone, inspected | Command | A closure or a data record | [catalog](catalog/08-design-patterns.md#command) |
| Aliasing bugs; bare numbers for money; field-by-field asserts | Value Object | Immutable struct/record with value equality | [catalog](catalog/08-design-patterns.md#value-object) |
| The fifth identical null guard | Null Object | `Option` when absence is a business fact | [catalog](catalog/08-design-patterns.md#null-object) |
| Same outline (setup, work, cleanup) with different steps | Template Method | Higher-order function; RAII guard for cleanup | [catalog](catalog/08-design-patterns.md#template-method) |
| Same conditional on a mode in several methods; need to plug a fake clock | Pluggable Object | Inject an object or function chosen once | [catalog](catalog/08-design-patterns.md#pluggable-object) |
| Many variants differing in one method | Pluggable Selector | Function reference or closed enum, not reflection | [catalog](catalog/08-design-patterns.md#pluggable-selector) |
| Tests welded to concrete classes; want to delete a subclass | Factory Method | Static constructor function | [catalog](catalog/08-design-patterns.md#factory-method) |
| New variation must flow through existing code paths | Imposter | Second implementation of a trait or interface | [catalog](catalog/08-design-patterns.md#imposter) |
| A group must act like one item (suite of suites, bundle) | Composite | Recursive enum or tree | [catalog](catalog/08-design-patterns.md#composite) |
| Results from many calls must accumulate (all validation errors) | Collecting Parameter | Return values combined with a fold | [catalog](catalog/08-design-patterns.md#collecting-parameter) |
| Tempted by a global instance | Singleton (avoid) | A parameter | [catalog](catalog/08-design-patterns.md#singleton) |

## The rhythm itself

| Question | Pattern | Catalog |
|---|---|---|
| What is the loop? | Red Green Refactor | [catalog](catalog/01-the-tdd-rhythm.md#red-green-refactor) |
| What is the minimal definition of TDD? | The Two Rules | [catalog](catalog/01-the-tdd-rhythm.md#the-two-rules) |
| Make it work or make it right first? | Clean Code That Works | [catalog](catalog/01-the-tdd-rhythm.md#clean-code-that-works) |
| Why bother; how much to test | Managing Fear | [catalog](catalog/01-the-tdd-rhythm.md#managing-fear) |
| How big should each step be? | Step Size | [catalog](catalog/01-the-tdd-rhythm.md#step-size) |
| See the whole loop once | The Rhythm in One Example | [catalog](catalog/01-the-tdd-rhythm.md#the-rhythm-in-one-example) |

## Working conditions and team hygiene

| Situation | Pattern | Catalog |
|---|---|---|
| Stuck, tired, same idea tried twice | Break | [catalog](catalog/05-red-bar-patterns.md#break) |
| Lost; diff spans many files; no explanation for red | Do Over | [catalog](catalog/05-red-bar-patterns.md#do-over) |
| Physical setup or long hours eroding judgment | Cheap Desk Nice Chair | [catalog](catalog/05-red-bar-patterns.md#cheap-desk-nice-chair) |
| Solo work, want instant re-entry tomorrow | Broken Test | [catalog](catalog/06-testing-patterns.md#broken-test) |
| Integrating with a team | Clean Check-in | [catalog](catalog/06-testing-patterns.md#clean-check-in) |

## Questions the essays answer

| Question | Section |
|---|---|
| How large should my steps be? | [How Large Should Your Steps Be](catalog/10-mastering-tdd.md#how-large-should-your-steps-be) |
| What can I leave untested? | [What Don't You Have to Test](catalog/10-mastering-tdd.md#what-dont-you-have-to-test) |
| Are my tests any good? | [How Do You Know If You Have Good Tests](catalog/10-mastering-tdd.md#how-do-you-know-if-you-have-good-tests) |
| May I delete this test? | [When Should You Delete Tests](catalog/10-mastering-tdd.md#when-should-you-delete-tests) |
| Does TDD scale to huge systems? | [Can You Test-Drive Enormous Systems](catalog/10-mastering-tdd.md#can-you-test-drive-enormous-systems) |
| Acceptance tests, ATDD, BDD, double loop | [Application-Level Tests](catalog/10-mastering-tdd.md#application-level-tests) |
| Legacy code, characterization, seams, sprout and wrap | [Switching to TDD Midstream](catalog/10-mastering-tdd.md#switching-to-tdd-midstream) |
| Does TDD work? What does research say? (figures unverified; see [sources](sources.md)) | [Why Does TDD Work](catalog/10-mastering-tdd.md#why-does-tdd-work) |
| Relation to XP practices | [TDD and Extreme Programming](catalog/10-mastering-tdd.md#tdd-and-extreme-programming) |
| A kata to practice the gears | [The Fibonacci Example](catalog/10-mastering-tdd.md#the-fibonacci-example) |
| A worked domain example end to end | [Money example](catalog/02-the-money-example.md) ([retrospective](catalog/02-the-money-example.md#retrospective)) |
| Test-driving infrastructure; where xUnit came from | [xUnit example](catalog/03-the-xunit-example.md) ([retrospective](catalog/03-the-xunit-example.md#retrospective)) |

## Later extensions (post-2002 and community)

| Need | Extension | Origin | Catalog |
|---|---|---|---|
| A crisp definition to argue about; the agent loop | Canon TDD | Beck, 2023 | [catalog](catalog/11-beyond-the-book.md#canon-tdd) |
| Vocabulary for test quality tradeoffs; test review | Test Desiderata | Beck, 2019 | [catalog](catalog/11-beyond-the-book.md#test-desiderata) |
| Training small steps | TCR | Beck, 2018 | [catalog](catalog/11-beyond-the-book.md#tcr-test--commit--revert) |
| When to clean up; separating structure and behavior commits | *Tidy First?* | Beck, 2023 | [catalog](catalog/11-beyond-the-book.md#tidy-first) |
| State vs interaction testing; outside-in | Classicist and mockist schools | Fowler; Freeman and Pryce (GOOS) | [catalog](catalog/11-beyond-the-book.md#classicist-and-mockist-schools) |
| Generalized triangulation; round trips, laws, invariants | Property-based testing | QuickCheck lineage | [catalog](catalog/11-beyond-the-book.md#property-based-testing-and-tdd) |
| Are the tests strong? Find forgotten fakes and missing boundaries | Mutation testing | Community tools (Stryker, cargo-mutants, PIT) | [catalog](catalog/11-beyond-the-book.md#mutation-testing) |
| Responding to "TDD is dead"; test-induced design damage | The 2014 debate | Beck, Fowler, DHH | [catalog](catalog/11-beyond-the-book.md#is-tdd-dead) |
| Agents writing code and tests | TDD with AI coding assistants | Practitioner experience, not controlled studies | [catalog](catalog/11-beyond-the-book.md#tdd-with-ai-coding-assistants) |
| Choosing runners, doubles, PBT and mutation tools per language | A Modern TDD Toolkit | Current tooling | [catalog](catalog/11-beyond-the-book.md#a-modern-tdd-toolkit) |

## Master index: all 59 patterns

| # | Pattern | Group | Reach for it when | Not when |
|---|---|---|---|---|
| 1 | [Red Green Refactor](catalog/01-the-tdd-rhythm.md#red-green-refactor) | Rhythm | Building any behavior in short verified cycles | Spikes, visual layout |
| 2 | [The Two Rules](catalog/01-the-tdd-rhythm.md#the-two-rules) | Rhythm | Defining or auditing TDD; "which test asked for this branch?" | Config, generated code, trivial delegation |
| 3 | [Clean Code That Works](catalog/01-the-tdd-rhythm.md#clean-code-that-works) | Rhythm | Tempted to design and pass at once | Known hard constraints (security boundary, public API shape) need upfront thought |
| 4 | [Managing Fear](catalog/01-the-tdd-rhythm.md#managing-fear) | Rhythm | Deciding how much to test; untouched modules | Code you are not afraid of |
| 5 | [Step Size](catalog/01-the-tdd-rhythm.md#step-size) | Rhythm | Every cycle: matching gear to confidence | Permanent low or high gear |
| 6 | [Test](catalog/04-test-driven-development-patterns.md#test) | Ch. 25 | Replacing manual checks | UX feel, exploratory discovery |
| 7 | [Isolated Test](catalog/04-test-driven-development-patterns.md#isolated-test) | Ch. 25 | Order dependence, parallel runs, flaky suites | Isolation by mocking every class |
| 8 | [Test List](catalog/04-test-driven-development-patterns.md#test-list) | Ch. 25 | Starting any feature; directing an agent | Writing every item as a test up front |
| 9 | [Test First](catalog/04-test-driven-development-patterns.md#test-first) | Ch. 25 | New rules, bug fixes, API design | Spikes; trivial code |
| 10 | [Assert First](catalog/04-test-driven-development-patterns.md#assert-first) | Ch. 25 | Starting a test; choosing a return type | Asserting the whole object graph |
| 11 | [Test Data](catalog/04-test-driven-development-patterns.md#test-data) | Ch. 25 | Choosing inputs that tell cases apart | Data migration checks (use realistic data) |
| 12 | [Evident Data](catalog/04-test-driven-development-patterns.md#evident-data) | Ch. 25 | Money, time, limits, any computed expectation | Re-implementing the algorithm in the test |
| 13 | [One Step Test](catalog/05-red-bar-patterns.md#one-step-test) | Ch. 26 | Picking the next item | Picking by layer |
| 14 | [Starter Test](catalog/05-red-bar-patterns.md#starter-test) | Ch. 26 | First test of a module | Lingering on trivial cases |
| 15 | [Explanation Test](catalog/05-red-bar-patterns.md#explanation-test) | Ch. 26 | Explaining or asking about behavior | As gatekeeping; for topology diagrams |
| 16 | [Learning Test](catalog/05-red-bar-patterns.md#learning-test) | Ch. 26 | Third-party behavior you rely on; upgrades | Exhaustively testing the library |
| 17 | [Another Test](catalog/05-red-bar-patterns.md#another-test) | Ch. 26 | Tangents mid-cycle | The "tangent" blocks the current test (Child Test) |
| 18 | [Regression Test](catalog/05-red-bar-patterns.md#regression-test) | Ch. 26 | Every bug fix | Reproducing at the wrong level |
| 19 | [Break](catalog/05-red-bar-patterns.md#break) | Ch. 26 | Fatigue, repeated failed ideas | As avoidance of a step-size problem |
| 20 | [Do Over](catalog/05-red-bar-patterns.md#do-over) | Ch. 26 | Lost on a long red; tangled agent diff | Discarding without recording the lesson |
| 21 | [Cheap Desk Nice Chair](catalog/05-red-bar-patterns.md#cheap-desk-nice-chair) | Ch. 26 | Workstation and pace decisions | Gear as procrastination |
| 22 | [Child Test](catalog/06-testing-patterns.md#child-test) | Ch. 27 | Test too big to pass | Children testing internals |
| 23 | [Mock Object](catalog/06-testing-patterns.md#mock-object) | Ch. 27 | Expensive or nondeterministic collaborators | Values; types you don't own |
| 24 | [Self Shunt](catalog/06-testing-patterns.md#self-shunt) | Ch. 27 | Listeners, callbacks, one-method roles | Shunt implementing many interfaces |
| 25 | [Log String](catalog/06-testing-patterns.md#log-string) | Ch. 27 | Order is the behavior | Incidental order |
| 26 | [Crash Test Dummy](catalog/06-testing-patterns.md#crash-test-dummy) | Ch. 27 | Error handling paths | Unrealistic error shapes |
| 27 | [Broken Test](catalog/06-testing-patterns.md#broken-test) | Ch. 27 | Solo re-entry point | Shared branches |
| 28 | [Clean Check-in](catalog/06-testing-patterns.md#clean-check-in) | Ch. 27 | Team integration | Flaky suites make it meaningless: fix them first |
| 29 | [Fake It](catalog/07-green-bar-and-xunit-patterns.md#fake-it) | Ch. 28 | Partial view of the solution | One-line obvious code; faking side effects |
| 30 | [Triangulate](catalog/07-green-bar-and-xunit-patterns.md#triangulate) | Ch. 28 | Rule unknown, examples known | The obvious |
| 31 | [Obvious Implementation](catalog/07-green-bar-and-xunit-patterns.md#obvious-implementation) | Ch. 28 | You know what to type | After a surprising red |
| 32 | [One to Many](catalog/07-green-bar-and-xunit-patterns.md#one-to-many) | Ch. 28 | Operations over collections | Cross-item rules (median, overlap) |
| 33 | [Assertion](catalog/07-green-bar-and-xunit-patterns.md#assertion) | Ch. 29 | Every test | Asserting internals or mocks instead of outcomes |
| 34 | [Fixture](catalog/07-green-bar-and-xunit-patterns.md#fixture) | Ch. 29 | Repeated setup | General fixtures; mystery guests |
| 35 | [External Fixture](catalog/07-green-bar-and-xunit-patterns.md#external-fixture) | Ch. 29 | Files, sockets, DB rows, containers | Per-test container restarts |
| 36 | [Test Method](catalog/07-green-bar-and-xunit-patterns.md#test-method) | Ch. 29 | Naming and grouping tests | Names that restate the implementation |
| 37 | [Exception Test](catalog/07-green-bar-and-xunit-patterns.md#exception-test) | Ch. 29 | Expected failures | Bare `toThrow()` or `#[should_panic]` without a message |
| 38 | [All Tests](catalog/07-green-bar-and-xunit-patterns.md#all-tests) | Ch. 29 | One command for everything | Hand-maintained suite lists |
| 39 | [Command](catalog/08-design-patterns.md#command) | Ch. 30 | Requests as data: queue, undo, audit | Fire-and-forget calls |
| 40 | [Value Object](catalog/08-design-patterns.md#value-object) | Ch. 30 | Money, quantities, dates | Things with identity (entities) |
| 41 | [Null Object](catalog/08-design-patterns.md#null-object) | Ch. 30 | Repeated null guards | Absence that is a business fact |
| 42 | [Template Method](catalog/08-design-patterns.md#template-method) | Ch. 30 | Fixed sequence, varying steps | Deep inheritance; many hooks |
| 43 | [Pluggable Object](catalog/08-design-patterns.md#pluggable-object) | Ch. 30 | Repeated mode conditionals; injectable clock | A single conditional; plugs nobody swaps |
| 44 | [Pluggable Selector](catalog/08-design-patterns.md#pluggable-selector) | Ch. 30 | Variants differing in one method | String reflection in typed languages; untrusted names |
| 45 | [Factory Method](catalog/08-design-patterns.md#factory-method) | Ch. 30 | Decoupling tests from concrete classes | Factories for their own sake |
| 46 | [Imposter](catalog/08-design-patterns.md#imposter) | Ch. 30 | New variation behind an existing protocol | Imposters that break the protocol |
| 47 | [Composite](catalog/08-design-patterns.md#composite) | Ch. 30 | Groups acting as one | Groups that are not really "one of them" |
| 48 | [Collecting Parameter](catalog/08-design-patterns.md#collecting-parameter) | Ch. 30 | Accumulating results across calls | A return value would do |
| 49 | [Singleton](catalog/08-design-patterns.md#singleton) | Ch. 30 | Only to refactor it away | Anything tests touch |
| 50 | [Reconcile Differences](catalog/09-refactoring.md#reconcile-differences) | Ch. 31 | Near-duplicates with a real shared concept | Coincidental similarity |
| 51 | [Isolate Change](catalog/09-refactoring.md#isolate-change) | Ch. 31 | Changing one part of a big method | Changing while isolating |
| 52 | [Migrate Data](catalog/09-refactoring.md#migrate-data) | Ch. 31 | Representation changes with many readers | Local private fields |
| 53 | [Extract Method](catalog/09-refactoring.md#extract-method) | Ch. 31 | Long methods, sections | Names that say less than the code |
| 54 | [Inline Method](catalog/09-refactoring.md#inline-method) | Ch. 31 | Useless indirection | Polymorphic or public methods |
| 55 | [Extract Interface](catalog/09-refactoring.md#extract-interface) | Ch. 31 | A second implementation exists or is needed now | Interfaces for everything; purely to mock |
| 56 | [Move Method](catalog/09-refactoring.md#move-method) | Ch. 31 | Feature envy | Moving behavior onto DTOs |
| 57 | [Method Object](catalog/09-refactoring.md#method-object) | Ch. 31 | Locals block extraction | Short methods |
| 58 | [Add Parameter](catalog/09-refactoring.md#add-parameter) | Ch. 31 | New input, many callers | Fifth boolean parameter |
| 59 | [Method Parameter to Constructor Parameter](catalog/09-refactoring.md#method-parameter-to-constructor-parameter) | Ch. 31 | Same value passed everywhere | Values that truly vary per call |

Chapter labels follow the catalog's mapping (Part III, chapters 25 to 31); chapter numbers are from memory and unverified against a printed copy.
