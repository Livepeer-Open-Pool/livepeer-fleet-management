# Testing Patterns

Chapter 26 was about *which* test to write. Chapter 27 of *Test-Driven Development: By Example* is about *how* to write tests that are hard to write. The test may be too big, the object may depend on something slow or awkward, the behaviour you care about may be an error that never happens on your laptop, or you may need to check the order in which things happen. Most of these patterns are techniques for substituting something controllable for something uncontrollable, and the [Mock Object](#mock-object) section grows them into the modern vocabulary of test doubles. The last two patterns, [Broken Test](#broken-test) and [Clean Check-in](#clean-check-in), concern where you leave the suite when you stop working: red for yourself, green for your team.

**Patterns in this file:**

- [Child Test](#child-test)
- [Mock Object](#mock-object)
- [Self Shunt](#self-shunt)
- [Log String](#log-string)
- [Crash Test Dummy](#crash-test-dummy)
- [Broken Test](#broken-test)
- [Clean Check-in](#clean-check-in)

The file closes with a [Test Doubles Cheat Sheet](#test-doubles-cheat-sheet).

## Child Test

> **Intent:** When a test turns out too big to make pass, set it aside, write a smaller test for the part that's broken, get that green, and then bring the big test back.
> **Sources:** TDD by Example ch. 27; Canon TDD (2023)

### Problem

You wrote a test that seemed like one step. It wasn't. To make it pass you need overtime rules, a tax bracket lookup and a retirement deduction, none of which exist yet. You've been red for twenty minutes and the diff keeps growing. The test is correct; it's just *too big*.

### The Pattern

Beck's move is to write a smaller test that represents the broken part of the bigger one, get the smaller test running, and then reintroduce the larger test. He's candid that he often deletes the big test outright rather than nursing it along, and that tests which seem the right size and then turn out too big are a normal part of the work.

The red test that ate your afternoon:

```ts
it("computes net pay for an hourly employee with overtime and 401k", () => {
  const payslip = payroll.run(hourly({ rate: usd(20), hours: 45, retirementPct: 5 }));
  expect(payslip.net).toEqual(usd(745.04));
});
```

Set it aside (`it.skip`, or delete it and keep a note on the test list) and write the child test for the first missing piece:

```ts
it("pays time-and-a-half for hours over 40", () => {
  expect(grossPay({ rate: usd(20), hours: 45 })).toEqual(usd(950)); // 800 + 5 × 30
});
```

```rust
#[test]
fn pays_time_and_a_half_over_forty_hours() {
    assert_eq!(gross_pay(usd(20), 45), usd(950));
}
```

Get it green. Write the next child test (the retirement deduction on gross pay), then the next (the tax bracket). Then restore the parent. It now passes, or fails by a small and obvious amount.

### Proper Use Cases

- An acceptance-level test written first, outside-in, that needs several units that don't exist yet.
- A [Regression Test](05-red-bar-patterns.md#regression-test) whose reproduction spans several layers, where you isolate the layer that's actually wrong.
- Parsers: a test of a whole document fails, so write a child test for the single construct that broke (one quoted field, one nested array).
- Money-style arithmetic: a mixed-currency sum fails, so write a child test for a single-currency reduction first.
- Pairing, when the navigator spots that the current test has grown three concerns and calls for a child.

### When Not to Use / Pitfalls

- Forgetting the parent. The child is a means; the parent is the goal. Keep the parent on the list or `it.skip` it with a visible reason so the runner reports it.
- Deep recursion. A child that needs a child that needs a child means your first test was a design document, not a step. Do a [Do Over](05-red-bar-patterns.md#do-over) with a smaller [Starter Test](05-red-bar-patterns.md#starter-test).
- Children that test internals. A child test should still test behaviour, such as "gross pay for overtime", not "calls the overtimeMultiplier helper".

### Modern Practice

Outside-in TDD (the GOOS style) treats this as routine: a failing acceptance test stays red, deliberately, while you drive the inner units with child tests. Vitest's `it.skip` and Rust's `#[ignore]` make the parked parent visible in output. Canon TDD's loop handles it naturally: when a test is too big, the new smaller test goes on the list and gets picked first.

### Related Patterns

- [One Step Test](05-red-bar-patterns.md#one-step-test): child tests are how you get back to one step.
- [Test List](04-test-driven-development-patterns.md#test-list): the parked parent goes here.
- [Step Size](01-the-tdd-rhythm.md#step-size): reaching for a child test means downshifting.

## Mock Object

> **Intent:** Test an object that depends on an expensive, slow or complicated resource by giving it a controllable stand-in for that resource.
> **Sources:** TDD by Example ch. 27; Meszaros, *xUnit Test Patterns* (2007); Fowler, "Mocks Aren't Stubs" (2007); Freeman & Pryce, *Growing Object-Oriented Software, Guided by Tests* (2009); "Is TDD Dead?" (2014)

### Problem

The `Bank` from the Money example needs exchange rates. In production they come from a remote rates service: slow, rate-limited, changing every minute, and sometimes down. A test that calls it is slow and non-deterministic, and it fails for reasons that have nothing to do with your code. The same problem shows up with databases, payment gateways, email senders, clocks and random-number generators.

Beck's example in the book is the database: you don't want each test to depend on a live database, so you create a fake version that answers with constants. He also notes two side effects. Mocks push you to pass collaborators in explicitly instead of reaching for globals, which is good for design. But a mock that doesn't behave like the real thing gives you false confidence, which is the core risk.

### The Pattern

1. Name the role the collaborator plays from your object's point of view (`RateSource`), and make it an interface or trait.
2. Inject it: through the constructor, a function parameter or a generic.
3. In tests, pass a stand-in whose behaviour you control.
4. Separately, check that the stand-in and the real thing agree, using a shared contract test.

Red, with a stub:

```ts
interface RateSource { rate(from: Currency, to: Currency): number | undefined }

it("reduces francs to dollars using the source's rate", () => {
  const rates: RateSource = { rate: () => 2 };
  const bank = new Bank(rates);
  expect(bank.reduce(Money.franc(10), "USD")).toEqual(Money.dollar(5));
});
```

Green:

```ts
class Bank {
  constructor(private rates: RateSource) {}
  reduce(m: Money, to: Currency): Money {
    if (m.currency === to) return m;
    const r = this.rates.rate(m.currency, to);
    if (r === undefined) throw new MissingRateError(m.currency, to);
    return new Money(m.amount / r, to);
  }
}
```

Rust uses a trait and a hand-rolled fake:

```rust
pub trait RateSource { fn rate(&self, from: Currency, to: Currency) -> Option<f64>; }

struct FixedRates(HashMap<(Currency, Currency), f64>);
impl RateSource for FixedRates {
    fn rate(&self, from: Currency, to: Currency) -> Option<f64> { self.0.get(&(from, to)).copied() }
}

#[test]
fn reduces_francs_to_dollars() {
    let bank = Bank::new(FixedRates(HashMap::from([((Currency::Chf, Currency::Usd), 2.0)])));
    assert_eq!(bank.reduce(Money::franc(10.0), Currency::Usd), Ok(Money::dollar(5.0)));
}
```

Refactor: `Bank` now states its dependency in its type, and that is the design benefit Beck points to.

#### The modern taxonomy

The book uses "mock" loosely. Gerard Meszaros's *xUnit Test Patterns* (2007) gave the field precise names, with **test double** as the umbrella term:

- **Dummy**: passed only to fill a parameter list and never used. `new Bank(rates, {} as Logger)` when the test path never logs.
- **Stub**: returns canned answers so the code under test can proceed. It is used for *indirect inputs*. `{ rate: () => 2 }` above is a stub.
- **Spy**: a stub that also *records* how it was called, for assertions afterwards. It is used for *indirect outputs*.

  ```ts
  const audit = { record: vi.fn() };
  new Bank(rates, audit).reduce(Money.franc(10), "USD");
  expect(audit.record).toHaveBeenCalledWith({ from: "CHF", to: "USD", rate: 2 });
  ```

- **Mock** (in the strict sense): pre-programmed with *expectations* before the action. It fails on unexpected calls and verifies itself at the end. Rust's `mockall` builds true mocks:

  ```rust
  #[cfg_attr(test, mockall::automock)]
  pub trait RateSource { fn rate(&self, from: Currency, to: Currency) -> Option<f64>; }

  #[test]
  fn asks_for_the_chf_to_usd_rate_exactly_once() {
      let mut rates = MockRateSource::new();
      rates.expect_rate()
          .with(eq(Currency::Chf), eq(Currency::Usd))
          .times(1)
          .return_const(Some(2.0));
      Bank::new(rates).reduce(Money::franc(10.0), Currency::Usd).unwrap();
  } // expectations verified when `rates` is dropped
  ```

  Vitest's `vi.fn()` is strictly a spy/stub hybrid; you get mock-style verification by asserting on it afterwards.
- **Fake**: a *working* lightweight implementation, such as an in-memory repository, an in-memory rate table, or SQLite instead of Postgres. It has real behaviour, just not production-grade behaviour.

  ```ts
  class InMemoryRates implements RateSource {
    private table = new Map<string, number>();
    set(from: Currency, to: Currency, r: number) { this.table.set(`${from}->${to}`, r); }
    rate(from: Currency, to: Currency) { return this.table.get(`${from}->${to}`); }
  }
  ```

Use the precise words in code review. "Mock" covers so much that it hides the real question, which is whether you are checking *state* (what came out) or *interactions* (what was called).

#### Classicist versus mockist, briefly

Martin Fowler's "Mocks Aren't Stubs" named the two schools:

- **Classicists** (Detroit/Chicago school, closest to Beck's book) use real objects wherever practical and reach for doubles only for awkward collaborators such as I/O, time and randomness. They verify *state*: the returned `Money`, the contents of the fake repository.
- **Mockists** (London school, from the original mock objects work and *Growing Object-Oriented Software, Guided by Tests*) work outside-in, mock every collaborator's role, and verify *interactions*. They use mocks as a design tool to discover the interfaces an object needs ("mock roles, not objects").

Both work. Classicist tests survive refactoring better. Mockist tests isolate failures more precisely and drive interface discovery. Most strong teams are classicist by default and use interaction checks where the interaction *is* the behaviour: "an email was sent", "the payment was captured exactly once".

### Proper Use Cases

- **Remote services**: exchange rates, payment gateways, or a geocoding API, behind your own port with a fake or stub in unit tests.
- **Time and randomness**: inject a `Clock` or `() => number`, as in the rate limiter, so that window expiry is deterministic.
- **Side effects that are the behaviour**: "sends exactly one receipt email" or "publishes an `OrderPlaced` event". A spy or mock is the honest assertion here.
- **Repositories in domain tests**: an in-memory fake repository keeps domain tests fast while integration tests cover the real database adapter.
- **Outside-in design**: you don't know yet what the collaborator looks like, and a mock lets you design its interface from the caller's needs.
- **Rare or expensive paths**: rate-limit responses and partial failures, where a stub returns what the real service seldom does (see [Crash Test Dummy](#crash-test-dummy)).

### When Not to Use / Pitfalls

- **Don't mock what you don't own.** Mocking `fetch`, the AWS SDK or an ORM directly encodes *your guess* about a third-party API into every test, and when the guess is wrong every test still passes. Instead, wrap the dependency in a thin adapter that you own (`RateSource`), test the adapter against the real thing with integration or [Learning Tests](05-red-bar-patterns.md#learning-test), and double only your own interface.
- **Mock drift.** Beck's own warning: the double stops matching reality. Counter it by running one contract suite against both the fake and the real implementation:

  ```ts
  describe.each([
    ["in-memory", () => new InMemoryRates()],
    ["http", () => new HttpRates(testServerUrl)],
  ])("RateSource contract: %s", (_, make) => {
    it("returns undefined for an unknown pair", () => {
      expect(make().rate("XXX", "YYY")).toBeUndefined();
    });
  });
  ```

  In Rust, write `fn rate_source_contract(r: &dyn RateSource)` and call it from a test for each implementation.
- **Structure-sensitive tests.** Interaction-heavy mocks couple tests to *how* the code works, so refactoring breaks tests without changing behaviour. Beck's Test Desiderata calls the desired property *structure-insensitive*. In the 2014 "Is TDD Dead?" conversations, Beck said he personally mocks very little, and DHH's "test-induced design damage" criticism was aimed largely at mock-heavy, layer-everything designs.
- **Mocking values.** Never double a `Money` or a `Date`; just build one. Doubles are for roles with behaviour or effects, not for [Value Objects](08-design-patterns.md#value-object).
- **Mock returns mock returns mock.** If a test sets up a chain of doubles, the design has a Law of Demeter problem. Change the design, not the test.

### Modern Practice

TypeScript: `vi.fn()` and `vi.spyOn()` for spies and stubs, plain object literals and small classes for stubs and fakes, msw for HTTP at the network boundary, and Testcontainers for real databases in adapter tests. Prefer passing dependencies in over `vi.mock("module")`, which patches imports and hides the seam. Rust: traits plus hand-rolled fakes are idiomatic and cheap. `mockall` is the standard true-mock crate. Generics (`Bank<R: RateSource>`) give zero-cost injection, and `dyn Trait` is fine for tests. In both languages, a fake used across many tests should earn its own contract tests. For service boundaries, consumer-driven contract tests (see the `microservices-patterns` skill) (Pact) are the network-scale form of the "keep the double honest" rule.

### Related Patterns

- [Self Shunt](#self-shunt): the lightest-weight double, where the test itself plays the collaborator.
- [Crash Test Dummy](#crash-test-dummy): a double whose job is to fail.
- [Log String](#log-string): a simple way to build a spy that checks call order.
- [Extract Interface](09-refactoring.md#extract-interface): the refactoring that creates the seam for a double.
- [Imposter](08-design-patterns.md#imposter): a double is an imposter for the real collaborator.
- [Learning Test](05-red-bar-patterns.md#learning-test): tests the adapter's assumptions about the code you don't own.

## Self Shunt

> **Intent:** Test that an object communicates correctly with a collaborator by having the test itself play that collaborator.
> **Sources:** TDD by Example ch. 27

### Problem

Your object notifies a listener, calls back to an observer, or reports progress. You want to check that it does so correctly, but writing a separate `RecordingListener` class for every test feels heavy, and the recording logic ends up far away from the assertion that uses it.

### The Pattern

Make the test case implement the collaborator's interface and pass the test itself in. Beck's example comes from the xUnit framework: a test runner reports to a listener, and the test case *is* the listener, counting the notifications it receives and then asserting on the count. Everything the test needs is in one place.

In a class-based framework (JUnit, or Python's `unittest` as in the book), the test class literally `implements` the interface. In Vitest there's no test-case object, so the modern equivalent is a closure or an inline object literal that captures test-local state:

```ts
interface RunListener { testStarted(name: string): void }

it("notifies the listener once per test", () => {
  const started: string[] = [];
  const suite = new TestSuite([passing("a"), failing("b")]);

  suite.run({ testStarted: (name) => started.push(name) }); // the test is the listener

  expect(started).toEqual(["a", "b"]);
});
```

In Rust, a test can't be an object either. Define a tiny struct inside `mod tests`, or accept a closure where the design allows it:

```rust
struct Shunt { started: Vec<String> }
impl RunListener for Shunt {
    fn test_started(&mut self, name: &str) { self.started.push(name.to_owned()); }
}

#[test]
fn notifies_listener_once_per_test() {
    let mut shunt = Shunt { started: vec![] };
    TestSuite::new(vec![passing("a"), failing("b")]).run(&mut shunt);
    assert_eq!(shunt.started, ["a", "b"]);
}
```

### Proper Use Cases

- Observer and listener interfaces: progress reporting, event subscribers, UI callbacks.
- Building your own test runner, reporter or plugin host, as in the [xUnit example](03-the-xunit-example.md).
- Callback-taking APIs: `parseStream(input, { onRow, onError })`, where an inline object records rows and errors.
- Small one-method roles where a full fake class is overkill, such as `Notifier.notify` or a `Clock.now` that the test advances by hand.
- Drafting an interface: start with a self shunt, and promote it to a reusable fake once three tests want the same thing.

### When Not to Use / Pitfalls

- Bloated test classes. In class-based frameworks, a test class implementing five interfaces becomes a confusing god object. Beck notes that you may need [Extract Interface](09-refactoring.md#extract-interface) to make the shunt possible at all, and at some point the shunt should become a named fake.
- Duplicated shunts. If ten test files inline the same recording object, extract a shared fake.
- Overreaching with `vi.fn()`. A spy that is a self shunt by another name is fine, but asserting on every argument of every call makes tests brittle.

### Modern Practice

Closures have made the self shunt the default form of lightweight double in TS and Rust: `(name) => started.push(name)` is a self shunt in one line. `vi.fn()` packages the same idea with built-in recording (`mock.calls`). In Rust, an `FnMut` parameter or a local struct in `mod tests` is idiomatic. If the interface takes `&self` rather than `&mut self`, use a `RefCell<Vec<_>>` inside the shunt.

### Related Patterns

- [Mock Object](#mock-object): a self shunt is a hand-rolled spy.
- [Log String](#log-string): often what the shunt records.
- [Pluggable Object](08-design-patterns.md#pluggable-object): the listener interface makes the collaborator pluggable, which is what lets the test plug itself in.

## Log String

> **Intent:** Check the sequence of calls by appending to a log as each one happens, then compare the whole log with a single assertion.
> **Sources:** TDD by Example ch. 27

### Problem

Some behaviour is about *order*: `setUp` before the test method, `tearDown` after it even when the test fails, "begin transaction" before "write" before "commit". Separate boolean flags (`wasSetUp`, `wasRun`) can show that each step happened, but not in what order, and they multiply with every step you add.

### The Pattern

Keep a log string (or list). Each method of interest appends a token. The test asserts on the entire log at once. Beck introduces this in the xUnit example, when separate flags for setup and running give way to a single log that records the order of the template method's steps.

Re-implementing that idea in TS:

```ts
class WasRun extends TestCase {
  log = "";
  setUp() { this.log += "setUp "; }
  testMethod() { this.log += "testMethod "; }
  tearDown() { this.log += "tearDown "; }
}

it("runs setUp, the test method, then tearDown", () => {
  const test = new WasRun("testMethod");
  test.run(new TestResult());
  expect(test.log).toBe("setUp testMethod tearDown ");
});
```

And for a domain case in Rust, a unit of work:

```rust
#[test]
fn commits_only_after_all_writes() {
    let log = RefCell::new(Vec::new());
    let db = LoggingDb { log: &log };
    save_order(&db, &order()).unwrap();
    assert_eq!(*log.borrow(), ["begin", "insert order", "insert line", "commit"]);
}
```

When a test fails, the diff of two logs tells you exactly where the sequences diverged. That's far more useful than a single `expected true, got false`.

### Proper Use Cases

- Template methods and lifecycles: setup and teardown, middleware chains, plugin hooks.
- Transactional flows: begin, writes, then commit or rollback on error.
- Event handlers: "on `OrderPlaced`, reserve stock, then charge the card, then send the email". The order is the business rule.
- Retry and backoff: `"attempt attempt attempt give-up"` shows the retry count and the ordering at once.
- Middleware and interceptors: assert the onion order (`"auth> log> handler <log <auth"`).

### When Not to Use / Pitfalls

- Logging incidental order. If order doesn't matter, a log makes tests fail on harmless reorderings. Assert on a set or on final state instead.
- Logs that are too detailed. Logging every argument turns the log into a structure-sensitive transcript. Log the tokens the behaviour is actually about.
- Concurrency. A shared log written from several threads needs synchronisation, and its order may legitimately vary.

### Modern Practice

The idea is everywhere in modern tooling. Vitest exposes `mock.invocationCallOrder` and `toHaveBeenNthCalledWith`. `mockall` has `Sequence` for ordered expectations. Snapshot testing (Vitest `toMatchInlineSnapshot`, Rust's `insta`) works well for longer logs, but review snapshot diffs as carefully as code. Event-sourced systems take this further: the "log" of emitted events *is* the assertion, which is the heart of Given-When-Then specifications (see the `event-modeling` skill).

### Related Patterns

- [Self Shunt](#self-shunt): the shunt is often what writes the log.
- [Template Method](08-design-patterns.md#template-method): the classic subject of a log string test.
- [Collecting Parameter](08-design-patterns.md#collecting-parameter): a log string passed through calls is a collecting parameter.
- [The xUnit Example](03-the-xunit-example.md): where the pattern first shows up in the book.

## Crash Test Dummy

> **Intent:** Test error-handling code by substituting a special object that fails on demand instead of doing the real work.
> **Sources:** TDD by Example ch. 27

### Problem

Error paths are where production systems break and where tests are thinnest, because errors are hard to provoke. You can't easily fill the disk, drop the network mid-response or make the payment gateway time out from a unit test. So the `catch` blocks go untested, and you find out how they behave during the incident.

### The Pattern

Create an object that looks like the real collaborator but throws (or returns an error) at the moment you choose. Beck's example is a file whose write fails because the disk is full. You override just the one operation that should fail, keep the rest of the object normal, and assert that your code handles the failure well.

An exporter that must not leave a half-written report behind:

```ts
it("reports failure and removes the temp file when the disk is full", async () => {
  const sink: Sink = {
    write: async () => { throw Object.assign(new Error("no space"), { code: "ENOSPC" }); },
    discard: vi.fn(async () => {}),
  };
  const result = await exportReport(sink, report());
  expect(result).toEqual({ ok: false, reason: "disk-full" });
  expect(sink.discard).toHaveBeenCalledOnce();
});
```

```rust
struct FullDisk;
impl std::io::Write for FullDisk {
    fn write(&mut self, _: &[u8]) -> std::io::Result<usize> { Err(std::io::Error::other("disk full")) }
    fn flush(&mut self) -> std::io::Result<()> { Ok(()) }
}

#[test]
fn export_surfaces_io_failure() {
    assert!(matches!(export_report(&mut FullDisk, &report()), Err(ExportError::Io(_))));
}
```

Green typically means adding the `catch` or `?` mapping that the dummy exposed. Refactoring often turns ad-hoc error strings into a typed error enum or a result union.

### Proper Use Cases

- I/O failures: disk full, permission denied, a file disappearing between `stat` and `open`.
- Network failures: timeouts, connection resets, 5xx responses, and malformed JSON from a payment or rates API.
- Partial failure in batches: item 3 of 5 fails, so assert on rollback or on per-item results.
- Retry logic: a dummy that fails twice and then succeeds, to test backoff and give-up limits.
- Resource exhaustion: a pool that refuses connections, or a rate limiter that says no.
- Cancellation: an `AbortSignal` that fires mid-operation.

### When Not to Use / Pitfalls

- Unrealistic errors. A dummy that throws `new Error("boom")` when the real library throws a typed error with a `code` tests the wrong branch. Use a [Learning Test](05-red-bar-patterns.md#learning-test) to find out what the real failure looks like.
- Testing only that "it throws". The interesting assertions concern the *aftermath*: cleanup, state left consistent, the user-facing message, and the metric emitted.
- Crash dummies for code you don't own. Don't monkey-patch `fs` globally; put a seam (`Sink`) in front of it.

### Modern Practice

`vi.fn().mockRejectedValueOnce(err)` makes one-shot failures trivial, and msw's `HttpResponse.error()` simulates network failure at the fetch boundary. In Rust, a hand-written failing `impl Write` or trait implementation is idiomatic. The `fail` crate's failpoints inject faults into real code paths under a feature flag. At system level the same idea becomes fault injection: Toxiproxy for latency and dropped connections, and chaos engineering in staging. Property-based tests can generate failure *schedules* (which calls fail, and when) to find ordering bugs in retry and compensation logic.

### Related Patterns

- [Mock Object](#mock-object): a crash test dummy is a stub whose canned answer is failure.
- [Exception Test](07-green-bar-and-xunit-patterns.md#exception-test): the assertion side of error-path testing.
- [Null Object](08-design-patterns.md#null-object): its opposite, a stand-in that quietly succeeds by doing nothing.

## Broken Test

> **Intent:** When you stop a solo programming session, leave the last test failing so that you know exactly where to start next time.
> **Sources:** TDD by Example ch. 27

### Problem

You end the day with everything green and a tidy commit. The next morning you sit down and spend twenty minutes rebuilding your mental context: where was I, what was next, what was I worried about? A clean finish has made the restart slow.

### The Pattern

Beck's advice for solo work is to stop with a test *red*. Write the next test, watch it fail, and walk away. When you come back, the runner tells you instantly what you were doing and what to do next, and you're back in the red/green rhythm within a minute. The failing test is a bookmark that the tools display for you.

```ts
// Last thing written on Tuesday:
it("resets the count when a new window starts", () => {
  let now = 0;
  const limiter = new RateLimiter({ limit: 1, windowMs: 1_000 }, () => now);
  limiter.tryAcquire("alice");
  now = 1_000;
  expect(limiter.tryAcquire("alice")).toBe(true); // red: windows not implemented yet
});
```

On Wednesday, `vitest` (or `cargo test`) shows one red test, and you know exactly what the next job is.

### Proper Use Cases

- Solo side projects and spikes that you return to after days or weeks.
- End of the working day on a local feature branch.
- Before a [Break](05-red-bar-patterns.md#break) long enough to lose context: lunch, a meeting block, the weekend.
- Handing a task to *yourself* across a context switch, such as an on-call interruption.
- Long-running AI-agent tasks, where leaving the next failing test is a precise and machine-checkable resume point for the next session.

### When Not to Use / Pitfalls

- Shared branches. A red test pushed to trunk breaks everyone's build. This pattern is explicitly for solo work; on a team, [Clean Check-in](#clean-check-in) wins.
- Red for the wrong reason. Make sure it fails on an assertion, not on a compile error or a missing import that might mean something else tomorrow.
- More than one red test. One failing test is a bookmark; five are a mess.

### Modern Practice

Git turns this into a local habit that doesn't conflict with team hygiene: commit the red test on your own branch with a message like `WIP(red): new window resets count`, and squash it away before you open the PR. Pre-push hooks and CI keep it from reaching shared branches. Some developers prefer an `it.todo` plus a note. That works, but it loses the immediacy of a real red bar, which is what makes re-entry fast. TCR users have a different problem, since red never persists; for them the bookmark becomes the next item on the test list.

### Related Patterns

- [Clean Check-in](#clean-check-in): the team-facing counterpart, which wins on shared branches.
- [Break](05-red-bar-patterns.md#break): where a broken test is most useful.
- [Test List](04-test-driven-development-patterns.md#test-list): the broken test is the top item on the list, made executable.

## Clean Check-in

> **Intent:** On a team, check in only when all tests pass, so that the shared codebase is always green.
> **Sources:** TDD by Example ch. 27; *Tidy First?* (2023)

### Problem

Your teammates pull your change and their build is red. Now they must work out whether it was their change or yours, and they stop trusting the suite. Once "the build is usually a bit red" becomes normal, a red bar no longer signals anything, and TDD's feedback loop is broken for the whole team.

### The Pattern

Before you integrate, run the *whole* suite with your changes merged onto the latest code, and check in only on green. Beck's rule is the opposite of [Broken Test](#broken-test) for a reason: alone, a red bar is a bookmark, but shared, it's a hazard. If integration breaks tests, you have to fix them before you push. Beck even describes the strictest option, throwing away your local work and redoing it, which sounds harsh but makes small, frequent integrations the obviously cheaper path. The one thing you never do is comment out or delete a failing test to get green.

A minimal local gate:

```bash
git pull --rebase && npx vitest run && npx tsc --noEmit && git push
git pull --rebase && cargo nextest run && cargo clippy -- -D warnings && git push
```

The `&&` chain is the pattern in miniature: nothing is pushed unless everything before it succeeded.

### Proper Use Cases

- Trunk-based development, where everyone integrates to `main` at least daily and green trunk is the core invariant.
- PR workflows with required CI checks, so that nothing merges without a green build against the target branch.
- Merge queues (GitHub merge queue, GitLab merge trains), which test each change against the queue ahead of it so that "green on my branch, red on main" can't happen.
- Release branches and hotfixes, where a red check-in under pressure is how a second incident starts.
- Monorepos, where affected-test selection (Nx, Turborepo, Bazel) keeps "all tests green" feasible at scale.

### When Not to Use / Pitfalls

- Flaky tests poison it. If green is random, people learn to ignore red. Quarantine flaky tests with an owner and a deadline, and fix the nondeterminism: injected clocks, seeded randomness, no shared state. *Deterministic* is a Test Desiderata property for good reason.
- Slow suites push people to skip the local run. Keep the unit suite fast (*fast* is another desideratum) and push slower suites to CI.
- Big-batch integration. A week-old branch can't be checked in cleanly, whatever the process says. Integrate small and often.
- Green but untested. Coverage gates and mutation testing (Stryker, cargo-mutants) catch suites that are green because they assert little.

### Modern Practice

Continuous integration is Clean Check-in automated and enforced: every push runs the suite, branch protection blocks red merges, and merge queues remove the integration race. Trunk-based development with feature flags lets unfinished work be checked in cleanly, because it ships dark. *Tidy First?* (2023) adds a refinement: put structural changes (tidyings) and behavioural changes in separate commits, each green on its own, so reviewers and `git bisect` see one kind of change at a time.

### Related Patterns

- [Broken Test](#broken-test): the solo counterpart, which never applies to a shared branch.
- [All Tests](07-green-bar-and-xunit-patterns.md#all-tests): the suite you run before checking in.
- [Do Over](05-red-bar-patterns.md#do-over): the strict response to a messy integration.
- [Isolated Test](04-test-driven-development-patterns.md#isolated-test): tests that don't depend on each other are the ones that stay reliably green.

## Test Doubles Cheat Sheet

| Double | Purpose | TypeScript example | Rust example | Risks |
|---|---|---|---|---|
| **Dummy** | Fill a parameter that this test path never uses | `new Bank(rates, {} as Logger)` | `Bank::new(rates, NoopLogger)` (a unit struct) | Hides a parameter that should perhaps not exist; fails confusingly if the path later starts using it |
| **Stub** | Supply canned *indirect inputs* | `const rates: RateSource = { rate: () => 2 }` | `struct Fixed(f64)` with an `impl RateSource` that returns `Some(self.0)` | Canned answers drift from reality; check them with a contract test |
| **Spy** | Record *indirect outputs* and assert afterwards | `const send = vi.fn()`, then `expect(send).toHaveBeenCalledWith(receipt)` | struct with a `RefCell<Vec<Msg>>` that records each call | Asserting on every call makes tests structure-sensitive |
| **Mock** | Set expectations up front; fail on unexpected calls | `vi.fn()` plus strict `toHaveBeenCalledTimes` checks (Vitest has no true mock) | `mockall`: `expect_rate().with(eq(Chf), eq(Usd)).times(1).return_const(Some(2.0))` | Tightest coupling to implementation; refactors break tests; mock chains signal a design smell |
| **Fake** | A working lightweight implementation | `class InMemoryRates implements RateSource` backed by a `Map` | `struct InMemoryRepo { rows: HashMap<OrderId, Order> }` implementing `OrderRepo` | Fake behaviour diverges from the real one (transactions, ordering, constraints); run one shared contract suite against both |
| **Self Shunt** | The test itself plays the collaborator | `suite.run({ testStarted: (n) => started.push(n) })` | local `struct Shunt` in `mod tests`, or an `FnMut` parameter | Bloats into an ad-hoc fake; extract it once it is reused |
| **Crash Test Dummy** | Fail on demand to drive error paths | `vi.fn().mockRejectedValueOnce(timeoutError)` | `impl Write for FullDisk` returning `Err(io::Error::other("disk full"))` | Unrealistic errors exercise the wrong branch; confirm the real error shape with a learning test |

**Rules of thumb:**

- Build values; double roles. Never stub a `Money`, a `Date` or a DTO.
- Prefer state verification (stubs and fakes) by default. Use interaction verification (spies and mocks) when the interaction *is* the behaviour.
- Don't mock what you don't own. Wrap it in an adapter, test the adapter for real, and double the adapter.
- Every fake that many tests rely on deserves a contract test that also runs against the real implementation.
- In Rust, start with a trait and a hand-rolled fake, and reach for `mockall` when you need call-count or argument expectations. In TypeScript, start with a plain object literal, and reach for `vi.fn()` when you need to record calls.

---

[← Back to Overview](00-overview.md)
