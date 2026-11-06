# Part II: The xUnit Example

Part I of the book drives a small domain model, multi-currency money, and the test framework is taken for granted. Part II turns the camera around. Beck builds the test framework itself, test-first, in a few dozen lines of Python. The result is a minimal xUnit: a `TestCase` that runs one method by name, `setUp` and `tearDown`, a `TestResult` that counts runs and failures, and a `TestSuite` that composes tests. Along the way he has to solve a real bootstrapping problem, since the framework you are building is also the tool you would normally use to check it. Nearly every design pattern from Part III shows up here as something refactoring produces, not something drawn on a whiteboard first. This essay retells those seven chapters in TypeScript, standing in for the book's Python, with short Rust notes where the languages differ in ways that teach something.

> **Sources:** TDD by Example ch. 18–24 (Part II), with cross-references to ch. 27, 29 and 30.

The code is deliberately not Vitest. We are building the thing Vitest descends from, so the only outside dependency is `node:assert/strict`, which plays the role of Python's built-in `assert`.

## Bootstrapping a Test Framework

### The chicken-and-egg problem

The first test for a test framework has nowhere to run. Without a `TestCase` there's no runner, and without a runner a failing assertion has nothing to report it. Beck's answer is to accept a crude first step: write a script that prints values and check the output by eye. That is a manual test, and it is good enough for the minute or two it takes to build something better. Then the framework takes over its own testing as soon as it can, much as a compiler becomes self-hosting.

The first thing to check is the smallest observable fact about running a test: did the method get called? So we create a test case that records whether its method ran. The book calls it `WasRun`.

```ts
// bootstrap.ts: no framework yet, so we read the console
const test = new WasRun("testMethod");
console.log(test.wasRun); // want: false
test.testMethod();
console.log(test.wasRun); // want: true
```

It doesn't compile, which is our red bar. The least code that makes it work:

```ts
class WasRun {
  wasRun = false;
  constructor(readonly name: string) {}
  testMethod(): void {
    this.wasRun = true;
  }
}
```

### Running a method by name

Calling `testMethod()` directly proves nothing about a framework. A framework has to run a method it is *told* about. The next step replaces the direct call with `test.run()`, and `run` looks the method up by the name passed to the constructor:

```ts
run(): void {
  const method = (this as unknown as Record<string, unknown>)[this.name];
  if (typeof method !== "function") throw new Error(`No test method named ${this.name}`);
  method.call(this);
}
```

This is the [Pluggable Selector](08-design-patterns.md#pluggable-selector) pattern. The instance holds the name of the behavior it should invoke, so one class can stand for many different tests. Python's `getattr` and JavaScript's bracket lookup make it a one-liner. Beck admits it is a little too clever for application code, and that argument carries over: dynamic dispatch on strings defeats static analysis, so you keep it inside infrastructure where it earns its keep.

Once `run` exists, nothing about it is specific to `WasRun`. Extract a superclass:

```ts
class TestCase {
  constructor(readonly name: string) {}

  run(): void {
    const method = (this as unknown as Record<string, unknown>)[this.name];
    if (typeof method !== "function") throw new Error(`No test method named ${this.name}`);
    method.call(this);
  }
}

class WasRun extends TestCase {
  wasRun = false;
  testMethod(): void {
    this.wasRun = true;
  }
}
```

Now the bootstrap closes. The print statements become a real test, written with the framework it tests:

```ts
import assert from "node:assert/strict";

class TestCaseTest extends TestCase {
  testRunning(): void {
    const test = new WasRun("testMethod");
    assert.equal(test.wasRun, false);
    test.run();
    assert.equal(test.wasRun, true);
  }
}

new TestCaseTest("testRunning").run();
```

Look at what the `TestCase` instance is. It holds a request ("run `testRunning`") and executes it later, on demand. That is the [Command](08-design-patterns.md#command) pattern. Each test is an object you can create, store, pass around and run. Suites, filtering, parallel execution and retry all depend on that one decision.

**Rust note.** Rust has no runtime reflection, so you can't turn a string into a method call. The Pluggable Selector becomes a function pointer, `fn(&mut WasRun)`, or a table that maps names to function pointers. This gap is why Rust's built-in harness works the way it does: `#[test]` is an attribute the compiler reads, and it collects the annotated functions into a table at build time. The selection Python does with `getattr` at run time, Rust does in the compiler. A Rust bootstrap would also start with `println!` in a `main`, for the same reason the Python one starts with `print`.

## Set Up and Tear Down

Tests commonly share some preparation. Two tests that both need a fresh `WasRun`, or a fresh account, or a fresh parser, will each build it. Beck's next test pins down a hook that runs before the test method:

```ts
testSetUp(): void {
  const test = new WasRun("testMethod");
  test.run();
  assert.equal(test.wasSetUp, true);
}
```

The implementation adds a do-nothing `setUp()` to `TestCase` and calls it from `run`. `WasRun` overrides it to raise a flag. Once `setUp` exists, `WasRun` uses it to initialize its own state, and `TestCaseTest` can use it too, building the shared `WasRun` in one place. The framework starts paying its own way.

Then comes `tearDown`, the hook after the test method, for releasing whatever `setUp` acquired. With the method lookup extracted into a private `lookUp()` helper so `run` reads at one level of abstraction, the ordering is what matters:

```ts
run(): void {
  this.setUp();
  this.lookUp().call(this);
  this.tearDown();
}
```

That three-line `run` is a [Template Method](08-design-patterns.md#template-method). The superclass fixes the order of the steps, and subclasses fill in what each step does. Every xUnit since has kept this skeleton, whatever names the hooks have taken.

The objects that `setUp` builds and `tearDown` dismantles are the [Fixture](07-green-bar-and-xunit-patterns.md#fixture). Part II quietly relies on one decision: each test method gets its own `TestCase` instance, so each test gets a fresh fixture. Nothing one test writes into `this` can leak into the next. That's the mechanical basis of [Isolated Test](04-test-driven-development-patterns.md#isolated-test), and it is why JUnit still creates a new instance of the test class for every test method by default.

**Rust note.** Setup in Rust is usually a plain constructor function (`fn fixture() -> Account`) that each test calls, and teardown is `Drop`. A guard value that cleans up in its `drop` runs when the test ends, *including* when it panics, because unwinding drops locals. That gives Rust "teardown even on failure" for free. The book has to add it by hand, as the next sections show.

## The Log String

By now `WasRun` carries a pile of booleans: `wasRun`, `wasSetUp`, and soon `wasTornDown`. Each flag tells you *that* something happened, but not *in what order*, and order is exactly what the template method promises. Beck replaces the flags with a single string that each hook appends to:

```ts
class WasRun extends TestCase {
  log = "";
  setUp(): void {
    this.log = "setUp ";
  }
  testMethod(): void {
    this.log += "testMethod ";
  }
  tearDown(): void {
    this.log += "tearDown ";
  }
}

class TestCaseTest extends TestCase {
  testTemplateMethod(): void {
    const test = new WasRun("testMethod");
    test.run();
    assert.equal(test.log, "setUp testMethod tearDown ");
  }
}
```

One assertion now covers what three tests covered, and it checks sequence as well. `testRunning` and `testSetUp` are subsumed, and Beck deletes them. That's worth noticing, because tests are not sacred: once a stronger test covers the same ground and tells the same story, the weaker ones are clutter.

This is the [Log String](06-testing-patterns.md#log-string) pattern. When the thing you need to verify is a *sequence of calls*, have each call append a token to a string and then assert on the whole string. It's cheap, readable, and gives a clear failure message: a diff of two short strings tells you which step ran out of order or never ran. It pairs naturally with [Self Shunt](06-testing-patterns.md#self-shunt), where the test object itself is the collaborator that records the calls.

Log strings have outlived Part II. You'll find them, sometimes unnamed, in:

- event-sourcing tests that assert on the list of emitted events;
- middleware pipelines, where each layer pushes its name onto an array and the test checks the array;
- snapshot testing (`toMatchSnapshot`, `insta` in Rust), which is a log string the tool records and diffs for you;
- mock libraries' "verify in order" features, which are log strings with more ceremony.

The pitfall is the same as with snapshots: a log that records too much breaks on every harmless change. Log the events that make up the contract, and leave out the incidental ones.

## Counting and Reporting

A framework that runs one test and returns nothing can't tell anyone how it went. The next requirement is a summary: how many tests ran and how many failed. Beck starts with the success case, and `run` now returns a result:

```ts
testResult(): void {
  const test = new WasRun("testMethod");
  const result = test.run();
  assert.equal(result.summary(), "1 run, 0 failed");
}
```

The first green is a [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): `summary()` returns the literal string `"1 run, 0 failed"`. Then the duplication between the test's constant and the code's constant is removed one piece at a time. A `runCount` field replaces the `1`, and `testStarted()` increments it:

```ts
class TestResult {
  private runCount = 0;
  private failureCount = 0;

  testStarted(): void {
    this.runCount++;
  }
  testFailed(): void {
    this.failureCount++;
  }
  summary(): string {
    return `${this.runCount} run, ${this.failureCount} failed`;
  }
}
```

The failure case is harder. Beck adds a method that is *supposed* to blow up, `testBrokenMethod`, and a test expecting `"1 run, 1 failed"`:

```ts
// in WasRun
testBrokenMethod(): void {
  throw new Error("broken on purpose");
}

// in TestCaseTest
testFailedResult(): void {
  const test = new WasRun("testBrokenMethod");
  const result = test.run();
  assert.equal(result.summary(), "1 run, 1 failed");
}
```

`testBrokenMethod` is a [Crash Test Dummy](06-testing-patterns.md#crash-test-dummy): a collaborator that fails on purpose so you can test the code that handles failure.

At this point Beck notices the step is too big. Making `testFailedResult` pass means catching exceptions *and* counting failures *and* formatting them. So he sets that test aside and writes a smaller one that exercises only the reporting:

```ts
testFailedResultFormatting(): void {
  const result = new TestResult();
  result.testStarted();
  result.testFailed();
  assert.equal(result.summary(), "1 run, 1 failed");
}
```

That is the [Child Test](06-testing-patterns.md#child-test) move in miniature. When a red bar turns out to cover too much, step back, write the smaller test inside it, get that green, and return. It also shows [Step Size](01-the-tdd-rhythm.md#step-size) being adjusted on the fly: the shift to a lower gear happens the moment the test's scope starts to feel uncomfortable, not after an hour of flailing.

`TestResult` is also the seed of every reporter you've used since: the dots, the green summaries, the JUnit XML that CI dashboards read. Once results are an object rather than console output, they can be formatted any way you like.

## Handling Failures

### Failed tests

With the formatting test green, the remaining work for `testFailedResult` is to catch the exception and record it:

```ts
run(): TestResult {
  const result = new TestResult();
  result.testStarted();
  this.setUp();
  try {
    this.lookUp().call(this);
  } catch {
    result.testFailed();
  }
  this.tearDown();
  return result;
}
```

The design choice is easy to miss. A failing assertion and an unexpected exception are both exceptions, and this `run` treats them the same way. The original xUnits, JUnit 3 among them, separated *failures* (an assertion said no) from *errors* (something else threw). The book's minimal version doesn't, and that's the right call for a first cut. You can split them later, once a test asks for it.

### setUp failures, and tearDown that always runs

The book ends its failure chapter with items still on the to-do list: catch errors thrown by `setUp`, and make sure `tearDown` runs even if the test method fails. Both are worth finishing, because they are where homemade test runners usually go wrong. The log string makes them easy to specify.

Add a fixture whose `setUp` explodes, and pin down two behaviors. The failure is counted rather than crashing the run, and the test method never executes:

```ts
class SetUpFails extends TestCase {
  log = "";
  setUp(): void {
    this.log += "setUp ";
    throw new Error("fixture unavailable");
  }
  testMethod(): void {
    this.log += "testMethod ";
  }
}

// in TestCaseTest
testSetUpFailureIsReported(): void {
  const test = new SetUpFails("testMethod");
  const result = test.run();
  assert.equal(result.summary(), "1 run, 1 failed");
  assert.equal(test.log, "setUp ");
}

testTearDownRunsAfterBrokenMethod(): void {
  const test = new WasRun("testBrokenMethod");
  test.run();
  assert.equal(test.log, "setUp tearDown ");
}
```

The first test is red: an exception from `setUp` escapes `run` and takes the whole run down with it. The second already passes, because the `catch` swallows the broken method's exception before `tearDown` is reached. Write it anyway. It pins a guarantee that a well-meaning refactor, such as moving `tearDown` inside the `try`, would quietly break. Make the guarantee structural with `finally`, and guard `setUp` separately:

```ts
run(result: TestResult): void {
  result.testStarted();
  try {
    this.setUp();
  } catch {
    result.testFailed();
    return; // nothing was set up, so there's nothing to tear down
  }
  try {
    this.lookUp().call(this);
  } catch {
    result.testFailed();
  } finally {
    this.tearDown();
  }
}
```

Should `tearDown` run when `setUp` fails? Reasonable frameworks disagree. JUnit 3 skipped it. JUnit 5 runs `@AfterEach` methods even after a failing `@BeforeEach`, and pytest runs a fixture's teardown only for fixtures that were successfully set up. There's no single right answer. What matters is that you *decide*, and record the decision in a test so it doesn't change by accident. (This listing already takes the `result` as a parameter. The next section explains why.)

**Rust note.** A panic is a failure in Rust's harness. Your own runner can catch one with `std::panic::catch_unwind`:

```rust
use std::panic::{self, AssertUnwindSafe};

#[derive(Default)]
pub struct TestResult { run: u32, failed: u32 }

impl TestResult {
    pub fn summary(&self) -> String { format!("{} run, {} failed", self.run, self.failed) }
}

pub struct WasRun { pub log: String }

impl WasRun {
    fn set_up(&mut self) { self.log.push_str("setUp "); }
    fn tear_down(&mut self) { self.log.push_str("tearDown "); }
    pub fn test_method(&mut self) { self.log.push_str("testMethod "); }
    pub fn test_broken_method(&mut self) { panic!("broken on purpose"); }
}

pub fn run(fixture: &mut WasRun, test: fn(&mut WasRun), result: &mut TestResult) {
    result.run += 1;
    fixture.set_up();
    if panic::catch_unwind(AssertUnwindSafe(|| test(fixture))).is_err() {
        result.failed += 1;
    }
    fixture.tear_down();
}

#[test]
fn broken_method_is_counted_and_torn_down() {
    let mut w = WasRun { log: String::new() };
    let mut r = TestResult::default();
    run(&mut w, WasRun::test_broken_method, &mut r);
    assert_eq!(r.summary(), "1 run, 1 failed");
    assert_eq!(w.log, "setUp tearDown ");
}
```

Yes, that is a Rust xUnit tested by Rust's own xUnit. Once the bootstrap is over, that's normal. The real libtest does essentially this: it runs each test on its own thread, treats a panic as a failure (or as a pass, under `#[should_panic]`), and also accepts tests that return `Result`, where `Err` counts as a failure. The [Exception Test](07-green-bar-and-xunit-patterns.md#exception-test) pattern is built into the attribute.

## Test Suites

Running one test at a time is not a framework. The last feature is a `TestSuite` that holds many tests and runs them together, and the test for it sets up the most interesting refactoring in Part II:

```ts
testSuite(): void {
  const suite = new TestSuite();
  suite.add(new WasRun("testMethod"));
  suite.add(new WasRun("testBrokenMethod"));
  const result = new TestResult();
  suite.run(result);
  assert.equal(result.summary(), "2 run, 1 failed");
}
```

Our `TestCase.run()` *creates and returns* its own `TestResult`. A suite can't just call that for each test, because it would end up with many results and need to merge them. Beck inverts it: the caller passes a result in, and every test writes into the same one. `run()` becomes `run(result)`.

That's [Collecting Parameter](08-design-patterns.md#collecting-parameter): a single object threaded through many calls, each of which adds to it. It's a better design on its own merits too. The caller now decides which kind of result to collect into: a counting one, a printing one, or one that streams JUnit XML.

With `run(result)` on both classes, a suite and a single test have the same interface, so a suite can contain other suites. That is [Composite](08-design-patterns.md#composite), and it gives you nested `describe` blocks for free, decades before anyone wrote `describe`. Here is the whole framework at the end of Part II. `TestResult` now records *which* tests failed as well as how many, and the to-do list item "build a suite from a class automatically" done using the same reflection trick as the Pluggable Selector:

```ts
import assert from "node:assert/strict";

export class TestResult {
  private runCount = 0;
  private failed: string[] = [];
  testStarted(): void { this.runCount++; }
  testFailed(name: string): void { this.failed.push(name); }
  summary(): string { return `${this.runCount} run, ${this.failed.length} failed`; }
  failures(): readonly string[] { return this.failed; }
}

export interface Test {
  run(result: TestResult): void;
}

export class TestCase implements Test {
  constructor(readonly name: string) {}
  setUp(): void {}
  tearDown(): void {}

  run(result: TestResult): void {
    result.testStarted();
    try {
      this.setUp();
    } catch {
      result.testFailed(`${this.name} (setUp)`);
      return;
    }
    try {
      this.lookUp().call(this);
    } catch {
      result.testFailed(this.name);
    } finally {
      this.tearDown();
    }
  }

  private lookUp(): () => void {
    const m = (this as unknown as Record<string, unknown>)[this.name];
    if (typeof m !== "function") throw new Error(`No test method named ${this.name}`);
    return m as () => void;
  }
}

export class TestSuite implements Test {
  private readonly tests: Test[] = [];
  add(test: Test): void { this.tests.push(test); }
  run(result: TestResult): void {
    for (const test of this.tests) test.run(result);
  }

  static fromClass(ctor: new (name: string) => TestCase): TestSuite {
    const suite = new TestSuite();
    for (const name of Object.getOwnPropertyNames(ctor.prototype)) {
      if (name.startsWith("test")) suite.add(new ctor(name));
    }
    return suite;
  }
}

// The framework runs its own tests.
const result = new TestResult();
TestSuite.fromClass(TestCaseTest).run(result);
console.log(result.summary(), result.failures());
```

Those last three lines are [All Tests](07-green-bar-and-xunit-patterns.md#all-tests): one command that runs everything and tells you whether you can trust the code. Once it exists, every new test is one method on a class. The framework has stopped being the project and become a tool.

**Rust note.** A Rust suite is `Vec<Box<dyn Test>>` with `trait Test { fn run(&self, result: &mut TestResult); }`, and the Composite carries over directly. In practice you seldom build suites by hand, because `cargo test` treats every `#[test]` in the crate as one implicit suite and selects from it by name: `cargo test money::` runs the tests in the `money` module.

## Retrospective

### What building xUnit teaches about TDD-ing infrastructure

Beck's own retrospective on Part II gives two reasons to write your own xUnit even though one already exists for every language: *mastery*, because you understand a tool better once you've built it, and *exploration*, because porting a small, well-understood program is a good way to learn a new language. Looking back with twenty years of tools since, a few more lessons stand out.

**Bootstrap briefly, then become self-hosting.** The print-and-eyeball phase lasted one test. The cost of manual checking grows with every feature, so Part II gets out of that phase as soon as `TestCase` can carry its own weight. The same applies whenever you build tools that test other things: CI pipelines, contract-test brokers, migration runners, fuzzing harnesses. Get to automated self-checking quickly, and keep the first hand-checked step tiny.

**Make sure the instrument can fail.** A framework that reports "all passed" for any input is worse than none. The book handles this by testing failure explicitly (`testBrokenMethod`, `testFailedResult`) rather than trusting the happy path. Modern versions of the same idea include running a deliberately broken commit through your CI once, and mutation testing (Stryker, cargo-mutants), which plants bugs and checks that some test notices.

**Find an observation point.** Infrastructure feels hard to test because its job is *side effects and sequencing*. The log string and the summary string turn both into values you can assert on. When infrastructure code resists testing, the fix is usually a seam that records what happened, not a heavier mocking framework.

**Patterns emerge from refactoring.** Command, Pluggable Selector, Template Method, Collecting Parameter and Composite all appear in about a hundred lines, and none was chosen ahead of time. Each one came in as the cheapest way to remove duplication or meet the next test. That's the strongest argument in the book that TDD is a design technique as well as a testing technique.

**Delete tests a stronger test makes redundant.** `testRunning` and `testSetUp` were scaffolding. Once the log string subsumed them, they went. Chapter 32's guidance on deleting tests is covered in [Mastering TDD](10-mastering-tdd.md).

### How modern frameworks descend from this design

Beck and Erich Gamma's JUnit, built on Beck's earlier Smalltalk framework SUnit, spread this design to dozens of languages under the name xUnit. Today's frameworks have changed the surface, moving from inheritance to annotations, functions and closures, but the parts from Part II are all still there:

| Part II concept | JUnit 5 | pytest | Vitest | cargo test |
|---|---|---|---|---|
| [Test Method](07-green-bar-and-xunit-patterns.md#test-method) | `@Test` method | `test_*` function | `it(...)` / `test(...)` callback | `#[test] fn` |
| Discovery (Pluggable Selector) | reflection over annotations | name-prefix collection | registration when the file loads | compile-time attribute collection |
| `setUp` / `tearDown` ([Fixture](07-green-bar-and-xunit-patterns.md#fixture)) | `@BeforeEach` / `@AfterEach` | fixtures with `yield` | `beforeEach` / `afterEach` | helper fns + `Drop` |
| Fresh fixture per test | new instance per method by default | function-scoped fixtures | closures; module-level `let` must be reset in hooks | each fn builds its own |
| `TestResult` + reporting | `TestExecutionListener`, XML reports | reporting hooks, `-ra`, JUnit XML | reporter API, `--reporter=junit` | libtest summary line, nextest JUnit output |
| Failure vs error | failed vs aborted (assumptions) | **F** failed vs **E** error in setup/teardown | test failure vs hook error | panic or `Err` = failure |
| `TestSuite` (Composite) | `@Nested`, `@Suite`, tags | directories, markers, `-k` | nested `describe`, projects | modules, name filters, workspaces |

A few points on the table:

- **pytest's split between F and E** is the setUp-failure distinction from the previous section, kept as a first-class status. A broken fixture is a different problem from a broken assertion, and the report says so.
- **Vitest and Jest replaced classes with closures.** `describe` is a suite, `it` registers a Command, and hooks are Template Method steps given as callbacks. The thing they lose is the fresh instance per test. State in a `let` at the top of a `describe` is shared unless a `beforeEach` resets it, which is the most common way modern JavaScript tests break isolation.
- **cargo test moved discovery into the compiler**, runs tests in parallel threads by default, and relies on ownership and `Drop` instead of `tearDown`. Parallel by default only works because of the decision Part II made quietly: each test is self-contained.
- **Parallelism, watch mode and snapshots** are the big additions since 2002. Parallelism raises the stakes on [Isolated Test](04-test-driven-development-patterns.md#isolated-test). Watch mode shortens the loop Beck cared about to sub-second. Snapshots are log strings recorded by the tool.

A good exercise is the one Beck recommends: build this little framework in a language you're learning, test-first, from a print statement up. It takes an afternoon, and afterward the framework you use at work no longer looks like magic.

---

[← Back to Overview](00-overview.md)
