# Test-Driven Development Patterns

Chapter 25 opens Part III of *Test-Driven Development: By Example* with the most basic questions of all: what a test is, when you write it, where you start, and what data you put in it. These patterns sit underneath every other pattern in the book. Test and Isolated Test define the unit of work. Test List and Test First decide what you work on and in what order. Assert First tells you where to begin inside a single test. Test Data and Evident Data govern what goes into a test so that a reader can understand it. Taken together they describe a good test from the outside, which is why this file closes by mapping them onto Beck's later Test Desiderata.

**Patterns in this file:**

- [Test](#test)
- [Isolated Test](#isolated-test)
- [Test List](#test-list)
- [Test First](#test-first)
- [Assert First](#assert-first)
- [Test Data](#test-data)
- [Evident Data](#evident-data)
- [Test Desiderata Applied](#test-desiderata-applied)

## Test

> **Intent:** Verify software with an automated procedure that anyone can run at any time, rather than with manual checks that disappear under pressure.
>
> **Sources:** TDD by Example ch. 25, Appendix I (Influence Diagrams); Test Desiderata (2019)

### Problem

How do you know your change works? Most programmers "test" by running the program and poking at it: click through the screen, eyeball the log, try one input in a REPL. That is a verb, an activity. It leaves nothing behind, it is only as thorough as your attention that day, and it is the first thing to go when a deadline arrives. Symptoms: "it worked on my machine", fixes that break something two screens away, and release weeks dominated by manual regression passes.

### The Pattern

Beck asks you to treat *test* as a noun: a procedure that runs automatically and reports pass or fail without a human interpreting the output. Each test is an artifact you keep, run thousands of times, and share.

The reason is stress. The book's influence diagram describes a reinforcing loop: under stress you test less, testing less lets more errors through, and more errors create more stress. Manual testing feeds that loop, because manual testing is exactly what you cut when you are stressed. An automated test costs nothing to run again, so you run it most when you are most anxious, and the loop reverses. Pressing a button that answers "is everything still working?" in seconds is one of the best stress reducers a programmer has.

A test in TypeScript, for a shopping cart:

```ts
import { describe, it, expect } from "vitest";
import { Cart } from "./cart";

describe("Cart", () => {
  it("totals the line items", () => {
    const cart = new Cart();
    cart.add({ sku: "PEN", unitPrice: 3, quantity: 4 });
    cart.add({ sku: "PAD", unitPrice: 5, quantity: 1 });
    expect(cart.total()).toBe(3 * 4 + 5);
  });
});
```

And in Rust, where the test lives next to the code:

```rust
#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn totals_the_line_items() {
        let mut cart = Cart::default();
        cart.add(LineItem { sku: "PEN", unit_price: 3, quantity: 4 });
        cart.add(LineItem { sku: "PAD", unit_price: 5, quantity: 1 });
        assert_eq!(cart.total(), 3 * 4 + 5);
    }
}
```

The property that makes these tests rather than demos is that they decide pass or fail on their own. No one reads output.

### Proper Use Cases

- Replacing a "click through checkout before every release" ritual with a test per checkout rule.
- Capturing a production incident as a test before writing the fix.
- Verifying a pure calculation (payroll deductions, shipping rates) where the answer is unambiguous.
- Pinning the behavior of a library you depend on, so an upgrade that changes it fails loudly.
- Documenting an edge case the next developer would otherwise rediscover the hard way.
- Running the full suite in CI on every pull request, so "does it still work?" has an answer before merge.

### When Not to Use / Pitfalls

- **Tests that need a human.** A test that prints output for someone to inspect is a demo. Make it assert.
- **Assuming automation replaces exploration.** Exploratory testing finds what nobody thought to automate. Use it to discover cases, then turn the discoveries into tests.
- **Visual and UX qualities.** Layout, feel, and copy are hard to assert. Snapshot and visual-regression tools help, but they are noisy and need human review.
- **Counting tests as progress.** The book's goal is confidence, not a number. A thousand weak tests can give less confidence than fifty sharp ones.

### Modern Practice

Every mainstream ecosystem now ships a test runner: Vitest or Jest for TypeScript, `cargo test` and cargo-nextest for Rust, pytest for Python, JUnit 5 for the JVM. CI runs them on every push, which turns the noun into a gate. Property-based tools (fast-check, proptest, Hypothesis) let a single test check thousands of generated inputs. Mutation testing (Stryker, cargo-mutants, PIT) tests the tests, by checking whether they fail when the code is deliberately broken. Beck's Test Desiderata (2019) lists "automated" as one of twelve properties a test should have, which is this pattern in one word.

### Related Patterns

- [Test First](#test-first): when to write the test.
- [Isolated Test](#isolated-test): what makes a set of tests trustworthy together.
- [Assertion](07-green-bar-and-xunit-patterns.md#assertion): how a test decides pass or fail without a human.
- [All Tests](07-green-bar-and-xunit-patterns.md#all-tests): gathering every test so one command runs them.
- [Managing Fear](01-the-tdd-rhythm.md#managing-fear): the stress loop that automated tests break.
- Executable Specifications (see the `event-modeling` skill): the same idea applied to event-modeled slices.

## Isolated Test

> **Intent:** Make every test independent of every other, so that tests can run in any order, alone or together, and one failure never causes another.
>
> **Sources:** TDD by Example ch. 25; Test Desiderata (2019)

### Problem

Tests that share state fail in confusing ways. Test A inserts a row and test B quietly depends on it. Run B alone and it fails; run the suite in a different order and three unrelated tests go red. A single real defect produces a cascade of failures, and you spend the morning working out which one is the cause. Symptoms: "run the whole suite, not just that test", order-dependent failures in CI, tests that pass locally and fail in parallel, and a long setup that rebuilds a world for every test.

### The Pattern

Each test should set up what it needs, exercise it, and leave nothing behind. Beck's criteria are simple: the tests should run in any order, and one broken behavior should produce one failure (or a small cluster), not a page of red. He also wants them fast enough to run often, which isolation helps with, because isolated tests do not need shared expensive resources.

The less obvious payoff is design. To make tests isolated, you have to be able to construct the thing under test without dragging the rest of the system along. That pushes you toward a design of small, cohesive objects with few dependencies on each other: isolated tests nudge you to build solutions out of many highly cohesive, loosely coupled parts. When a test is hard to isolate, the test is reporting a coupling problem in the code.

A broken suite in TypeScript, with module-level state shared between tests:

```ts
const cart = new Cart(); // shared: test order now matters

it("adds an item", () => {
  cart.add({ sku: "PEN", unitPrice: 3, quantity: 1 });
  expect(cart.count()).toBe(1);
});

it("starts empty", () => {
  expect(cart.count()).toBe(0); // fails if it runs second
});
```

The fix gives each test its own fixture:

```ts
let cart: Cart;
beforeEach(() => {
  cart = new Cart();
});
```

In Rust, ownership makes isolation the default: each test builds its own value, and the compiler stops you from sharing mutable state across tests without an explicit `static` and a lock. When you see `static` and `Mutex` in a test module, treat it as a warning.

```rust
#[test]
fn starts_empty() {
    assert_eq!(Cart::default().count(), 0);
}

#[test]
fn adds_an_item() {
    let mut cart = Cart::default();
    cart.add(LineItem { sku: "PEN", unit_price: 3, quantity: 1 });
    assert_eq!(cart.count(), 1);
}
```

When the dependency is a real external resource (a database, a clock, a network), inject it so each test can supply its own fake, or give each test its own instance: a fresh schema, a transaction rolled back at the end, a temporary directory.

### Proper Use Cases

- Database-backed tests: wrap each in a transaction that rolls back, or create a per-test schema.
- Time-dependent logic (token expiry, rate limits): inject a clock so no test depends on wall time or on another test's sleep.
- Parallel CI runs: tests that are already isolated get the speed-up for free.
- File-system code (a CSV importer): use a per-test temporary directory instead of a shared `fixtures/out`.
- Singletons and global registries: replace them with injected instances so each test controls its own.
- Diagnosing a flaky suite: run with shuffled order to expose hidden dependencies.

### When Not to Use / Pitfalls

- **Isolation by mocking everything.** Isolating each test from other tests is the goal. Isolating every class from every collaborator with mocks is a different idea, and overdone it produces tests that pin structure and break on every refactoring.
- **Rebuilding expensive fixtures needlessly.** Some resources (a container-backed database, a compiled grammar) are costly to create. Sharing an immutable or reset-per-test resource is fine, as long as no test can observe another's changes.
- **Hidden shared state.** Environment variables, the current working directory, locale, and the system clock are global. They break isolation quietly.
- **Isolation in name only.** Tests that pass in a fixed order and nobody has ever shuffled are not known to be isolated.

### Modern Practice

Test runners now enforce or expose isolation. Vitest runs test files in separate workers and can shuffle tests with `--sequence.shuffle`. `cargo test` runs tests on parallel threads by default, and cargo-nextest goes further by running each test in its own process. pytest-randomly and JUnit 5's random method orderer randomize order. Testcontainers gives each suite a throwaway real database. Beck's Test Desiderata lists "isolated" as the first property, alongside "composable": if tests are isolated, you can combine any subset and get the same results.

### Related Patterns

- [Fixture](07-green-bar-and-xunit-patterns.md#fixture): per-test setup is the main tool for isolation.
- [External Fixture](07-green-bar-and-xunit-patterns.md#external-fixture): tearing down external resources so the next test starts clean.
- [Mock Object](06-testing-patterns.md#mock-object): isolating a test from an expensive or nondeterministic resource.
- [Singleton](08-design-patterns.md#singleton): global state, and the reason it fights isolated tests.
- Side-Effect-Free Functions (see the `domain-driven-design` skill): code with no side effects is isolated by construction.

## Test List

> **Intent:** Before you start, write down every test you can think of, then work through the list one item at a time, adding to it as you learn.
>
> **Sources:** TDD by Example ch. 25, ch. 1–17 (the running to-do list); Canon TDD (2023)

### Problem

Starting a feature, your head fills with cases: the happy path, empty input, rounding, the error message, that odd thing the product manager mentioned. If you try to hold them all in your head while coding, you will forget some and lose focus chasing others. Symptoms: half-finished branches for several cases at once, edge cases discovered in production, and the nagging sense you were supposed to handle something but cannot remember what.

### The Pattern

Write the list down. The Money example begins with one and keeps it visible throughout, crossing off items and adding new ones as the code reveals them.

1. **Before coding, list the tests you know you need.** Include operations to implement, examples to check, and refactorings you expect to want. Keep each item small.
2. **Pick one item.** Choose the one that teaches you something and that you are confident you can make pass.
3. **Turn exactly that item into a runnable test,** make it pass, and refactor.
4. **Update the list.** Cross off what is done. Add new items you noticed. Items that are out of scope for this session go on a separate "later" list rather than being worked now.
5. **Stop when the list is empty.**

Beck's Canon TDD (2023) makes this the first step of TDD. He was responding to widespread confusion about what TDD is, and he puts the list at the start of the process. He also names the most common way to misuse it: converting the whole list into test code at once and then trying to make them all pass. The list is a list of *behaviors*, written in plain language, not a batch of tests.

A test list for a CSV parser can live in the test file itself, as todos:

```ts
import { describe, it } from "vitest";

describe("parseCsv", () => {
  it.todo("empty input yields no rows");
  it.todo("one line yields one row of fields");
  it.todo("multiple lines yield multiple rows");
  it.todo("quoted field may contain a comma");
  it.todo("doubled quote inside quotes is a literal quote");
  it.todo("trailing newline does not add an empty row");
  // later: custom delimiters, streaming large files
});
```

Vitest reports these as pending, so the list stays visible every time the suite runs. In Rust, a comment block at the top of the test module or an `#[ignore]`d test with a descriptive name does the same job:

```rust
#[test]
#[ignore = "test list: quoted field may contain a comma"]
fn quoted_field_may_contain_a_comma() {}
```

A plain text file, a notepad next to the keyboard, or an issue checklist works just as well. What matters is that the list is external, visible, and updated.

### Proper Use Cases

- Kicking off a feature: five minutes of listing replaces an hour of design debate with concrete examples.
- Pair or mob programming: the list is the shared agenda, and it settles "what next?" without argument.
- Handing work to someone else mid-feature: the list tells them what is done and what remains.
- Responding to new ideas mid-cycle: write them down and keep going, instead of abandoning the current test.
- Reviewing scope with a product owner: the plain-language list is something they can read and amend.
- Directing an AI coding assistant: give it the list and ask for one item per turn.

### When Not to Use / Pitfalls

- **The list as a contract.** It is a guess. Expect it to change. Items you remove are as valuable as items you add.
- **Writing all the tests first.** This is the error Canon TDD calls out. You get a wall of red, lose the feedback of one-at-a-time, and make design decisions before you have learned anything.
- **Implementation steps on the list.** "Add a `Tokenizer` class" is a design decision. "Quoted field may contain a comma" is a behavior. Keep the list about behavior, with refactorings noted separately.
- **Abandoning the list.** If it is not updated, it drifts from reality and stops being useful.

### Modern Practice

`it.todo` in Vitest and Jest, `@Disabled` in JUnit 5, `pytest.mark.skip`, and `#[ignore]` in Rust all let a test list live in code and appear in test reports. Behavior-driven tools express a similar list as scenarios. Issue trackers can hold the list for longer-lived work, but for a single session a scratch file or index card is often better, because it is cheap to change. The test list is also a natural input for property-based testing: an item like "parsing then serializing returns the original" may be better served by one fast-check or proptest property than by ten examples.

### Related Patterns

- [Test First](#test-first): items come off the list and become tests before the code.
- [One Step Test](05-red-bar-patterns.md#one-step-test): how to choose the next item.
- [Another Test](05-red-bar-patterns.md#another-test): what to do with a new idea that arrives mid-cycle.
- [Starter Test](05-red-bar-patterns.md#starter-test): a good first item to pick.
- [Red Green Refactor](01-the-tdd-rhythm.md#red-green-refactor): the loop the list feeds.
- Given-When-Then Specifications (see the `event-modeling` skill): another way to enumerate behaviors before building them.

## Test First

> **Intent:** Write each test before the code it tests, so that testing happens while you still care and the test shapes the design.
>
> **Sources:** TDD by Example ch. 25; Canon TDD (2023)

### Problem

When should you write a test? After the code is the obvious answer, and it does not work. After the code is written, you are tired, the feature seems done, a new deadline is waiting, and the stress loop says skip it. Tests written after the fact also tend to confirm whatever the code does, bugs included. And the code they test was designed without any pressure to be testable.

### The Pattern

Write the test before the code under test. Beck's argument is mostly about stress: you will not write tests afterward, because by then you are under pressure to move on. Writing the test first moves testing to the point where you have the most energy and the least pressure.

Writing it first has other benefits:

- **Scope control.** The test says what "done" means for this step, so you stop when it passes.
- **Design pressure.** You are the first user of the API. If it is awkward to call from a test, it is awkward.
- **Proof the test works.** You see it fail before the code exists, so you know it can catch a defect.

A rate limiter, test first in TypeScript. The test exists before `RateLimiter` does:

```ts
import { it, expect } from "vitest";
import { RateLimiter } from "./rate-limiter";

it("rejects a request beyond the limit within the window", () => {
  const limiter = new RateLimiter({ limit: 1, windowMs: 1000, clock: () => 0 });
  expect(limiter.tryAcquire()).toBe(true);
  expect(limiter.tryAcquire()).toBe(false);
});
```

Writing it forced two design decisions before any implementation: the clock is injected, and the API returns a boolean instead of throwing. In Rust, the same test drives the same decisions:

```rust
#[test]
fn rejects_request_beyond_limit() {
    let mut limiter = RateLimiter::new(1, 1000, || 0);
    assert!(limiter.try_acquire());
    assert!(!limiter.try_acquire());
}
```

Run it, watch it fail (in Rust, it does not compile, which counts), then write just enough `RateLimiter` to pass.

### Proper Use Cases

- New business rules where you know the expected outcome before you know the implementation.
- Bug fixes: the failing test reproduces the bug before the fix.
- Designing a public API or library surface, where the test is the first caller.
- Code with awkward dependencies (time, randomness, I/O): writing the test first forces you to make them injectable.
- Refactoring toward a new interface: write a test against the interface you want, then move the code.

### When Not to Use / Pitfalls

- **Spikes and experiments.** When you do not yet know what you are building, explore without tests, learn, then delete the spike and rebuild test-first. A Learning Test is often the right first step.
- **Test-induced design damage.** In the 2014 "Is TDD Dead?" conversations, DHH argued that test-first can push code into needless indirection to make it mockable. The answer is not to abandon test-first, but to test at a level (a service, a component) where the design pressure is useful rather than distorting.
- **Tests-after as a guilt substitute.** Writing tests after is better than none, but expect them to be weaker. Check them by breaking the code and confirming they fail.
- **Test-first for trivial code.** A data-only type or a pass-through does not need a test written ahead of it.

### Modern Practice

Test-first is Canon TDD's second step: take one item from the list and turn it into a runnable test. Compiled languages make red cheap, since a missing function is a compile error, and editors like rust-analyzer and the TypeScript language server will generate a stub from the test's call site. In CI, mutation testing is the best check that tests written after the fact are pulling their weight. With AI assistants, writing the test yourself and asking the tool for the implementation keeps the specification in human hands.

### Related Patterns

- [Test List](#test-list): where each test-first item comes from.
- [Assert First](#assert-first): where to start inside the test you are writing first.
- [The Two Rules](01-the-tdd-rhythm.md#the-two-rules): rule 1 is test-first stated as a rule.
- [Learning Test](05-red-bar-patterns.md#learning-test): test-first applied to someone else's code.
- [Regression Test](05-red-bar-patterns.md#regression-test): test-first applied to a defect.

## Assert First

> **Intent:** Write a test's assertions before anything else, then work backwards to the setup and the action they require.
>
> **Sources:** TDD by Example ch. 25

### Problem

You know you need a test, but where do you start? Many people begin with setup: build the objects, wire the dependencies, call the method. By the time they reach the assertion, they have committed to a shape that may not even let them check what matters. The test ends up asserting whatever is convenient. Symptoms: tests with long setup and weak, vague assertions; tests whose name promises one thing and whose assertion checks another.

### The Pattern

Start with the end. Beck's analogy: you start a system with the stories you want to be able to tell about it, and you start a test with the assertion you want to be true at the end.

1. **Write the assertion.** What is the right answer? What would convince you the behavior works?
2. **Ask what produces the value in the assertion.** Write the action.
3. **Ask what the action needs.** Write the setup.

Each step answers a design question in the right order. First what (the result), then how (the call), then with what (the inputs).

For a CSV parser, start with what you want to see:

```ts
expect(rows).toEqual([["name", "city"], ["Ada", "London, UK"]]);
```

Where do `rows` come from? A parse call:

```ts
const rows = parseCsv(input);
expect(rows).toEqual([["name", "city"], ["Ada", "London, UK"]]);
```

What is `input`? Now you know exactly what it must contain, including a quoted comma:

```ts
it("keeps commas inside quoted fields", () => {
  const input = 'name,city\nAda,"London, UK"';
  const rows = parseCsv(input);
  expect(rows).toEqual([["name", "city"], ["Ada", "London, UK"]]);
});
```

The Rust version reads in the same order once built backwards:

```rust
#[test]
fn keeps_commas_inside_quoted_fields() {
    let input = "name,city\nAda,\"London, UK\"";
    let rows = parse_csv(input);
    assert_eq!(rows, vec![vec!["name", "city"], vec!["Ada", "London, UK"]]);
}
```

Because the assertion came first, the return type (a list of rows of strings) and the function name were decided by what you wanted to check, not by whatever was easiest to build.

### Proper Use Cases

- Designing a new function's return type: the assertion makes you choose a shape you can compare.
- Integration tests: decide what observable outcome proves success (a row in a table, a message on a queue) before building the harness.
- Error handling: write `expect(() => ...).toThrow(...)` first, which forces you to decide the error's type and message.
- Writing tests from a bug report: the report describes wrong output, so the correct output is the natural first line.
- Tests with large fixtures: asserting first shows you which fixture data actually matters.

### When Not to Use / Pitfalls

- **Treating it as a rule about typing order.** The point is thinking order. If your editor complains while you type, write the lines in any order, but decide the assertion first.
- **Asserting too much.** Starting with the outcome can tempt you to compare an entire object graph. Assert on what this test is about.
- **Asserting on implementation.** "The repository's `save` was called with X" is an implementation detail. Prefer the observable result when you can.

### Modern Practice

The arrange-act-assert and given-when-then structures are standard, and Assert First is how you write them, even though they read top to bottom. Matchers such as `toEqual`, `toMatchObject`, `toThrow`, and Rust's `assert_eq!` and `assert!(matches!(..))` make expressive assertions cheap. Snapshot testing inverts this pattern (the output becomes the expected value), which is why Canon TDD warns against copying computed values into expectations: you lose the step where you decide what is right.

### Related Patterns

- [Test First](#test-first): Assert First is test-first applied inside a single test.
- [Assertion](07-green-bar-and-xunit-patterns.md#assertion): the mechanics of writing good assertions.
- [Evident Data](#evident-data): once the assertion is written, make its expected value understandable.
- [Explanation Test](05-red-bar-patterns.md#explanation-test): an assertion-first test is a good way to explain intended behavior to others.
- Given-When-Then Specifications (see the `event-modeling` skill): the same "then" first thinking for event-driven slices.

## Test Data

> **Intent:** Choose test data that makes the test easy to read and follow, using only as many values as the test needs and making every difference between them meaningful.
>
> **Sources:** TDD by Example ch. 25

### Problem

What data do you use in a test? It is tempting either to grab whatever comes to hand (`foo`, `42`, a copied production record) or to be exhaustive (ten inputs where three would do). Both make tests harder to read. Arbitrary values hide which parts matter. Too many values bury the point. And reusing the same value for different roles can make a broken implementation pass.

### The Pattern

Pick data for the reader:

- **Use as few values as you need.** If three inputs exercise the behavior, do not use ten.
- **Make differences meaningful.** If two values differ, they should differ for a reason the test is about.
- **Avoid using the same number for different roles.** If you test `plus` with `2` and `2`, an implementation that doubles the first argument passes. Use `2` and `3`.
- **Prefer simple, obviously different values,** so a reader can compute the expected result in their head.

The Money example's exchange rate makes the point. Use a rate of 2 for francs to dollars, not 1, because a rate of 1 hides whether conversion happened at all:

```ts
it("reduces francs to dollars at the bank's rate", () => {
  const bank = new Bank();
  bank.addRate("CHF", "USD", 2);
  expect(bank.reduce(Money.franc(10), "USD")).toEqual(Money.dollar(5));
});
```

And in Rust, the same choice:

```rust
#[test]
fn reduces_francs_to_dollars_at_bank_rate() {
    let mut bank = Bank::default();
    bank.add_rate("CHF", "USD", 2);
    assert_eq!(bank.reduce(Money::franc(10), "USD"), Money::dollar(5));
}
```

Beck contrasts Test Data with **Realistic Data**: values drawn from the real world. Realistic data is right when you are testing real-time systems against external feeds, when you compare a new system's output to an old one's on real inputs, or when you refactor a simulation and want identical results on real scenarios. Most of the time, though, simple data serves the reader better.

### Proper Use Cases

- Arithmetic and pricing rules: choose numbers that make the expected answer computable at a glance (a 10% discount on 200, not on 187.43).
- Identity and equality tests: use two clearly different values (`"alice"` and `"bob"`) rather than near-duplicates.
- Collections: use distinct elements so ordering bugs show up (`[1, 2, 3]`, not `[1, 1, 1]`).
- Parser tests: one minimal input per syntactic feature, instead of a giant sample file.
- Migration verification: Realistic Data, by replaying production records through old and new code.

### When Not to Use / Pitfalls

- **Simple data that misses real-world mess.** Unicode names, very large numbers, time zones, and empty strings break code that only ever saw tidy values. Add them deliberately as their own test cases.
- **Copied production data.** Large realistic fixtures are hard to read, can leak personal information, and drift from the code's current assumptions.
- **Magic values with hidden meaning.** `customerId: 7` that happens to be the VIP in a shared fixture is invisible coupling.

### Modern Practice

Test data builders and factories (Fishery and similar for TypeScript, Rust builder structs with `Default`, factory_boy for Python) create valid objects with sensible defaults, so each test overrides only the fields it cares about. Property-based testing (fast-check, proptest, Hypothesis) complements hand-picked data by generating the messy cases you would not think to write, then shrinking failures to a minimal example, which is itself good test data. Faker-style libraries help for realistic-looking values, but seed them so tests stay deterministic.

### Related Patterns

- [Evident Data](#evident-data): once you choose good data, show how the expected value follows from it.
- [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate): picking a second, different example is a test-data decision.
- [Fixture](07-green-bar-and-xunit-patterns.md#fixture): where shared test data lives, and how to keep it from hiding meaning.
- [Value Object](08-design-patterns.md#value-object): small immutable values make test data easy to construct and compare.

## Evident Data

> **Intent:** Make the relationship between a test's inputs and its expected result visible in the test, by including both and showing how one follows from the other.
>
> **Sources:** TDD by Example ch. 25

### Problem

A test asserts that a function returns `1462.5`. Why? The reader has to reverse-engineer the arithmetic, and if the test fails a year later, nobody knows whether the code or the expected value is wrong. Magic numbers in expectations make tests opaque, and opaque tests get "fixed" by pasting in whatever the code now returns.

### The Pattern

Write the expected value as the computation a person would do, using the test's own inputs. The test becomes a small worked example. Beck's illustration is a currency conversion with a fee, where the expectation spells out the rate and the fee instead of giving a single result.

Here is a payroll calculation. Opaque version:

```ts
expect(netPay({ gross: 2000, taxRate: 0.25, pension: 100 })).toBe(1400);
```

Evident version:

```ts
it("deducts tax, then the flat pension contribution", () => {
  const gross = 2000;
  const taxRate = 0.25;
  const pension = 100;
  expect(netPay({ gross, taxRate, pension })).toBe(gross - gross * taxRate - pension);
});
```

Now the reader sees the rule: tax on gross, then subtract the pension. If the business changes to "pension is deducted before tax", the test's arithmetic is the obvious thing to update. The Rust version:

```rust
#[test]
fn deducts_tax_then_flat_pension() {
    let (gross, tax_rate, pension) = (2000.0, 0.25, 100.0);
    assert_eq!(net_pay(gross, tax_rate, pension), gross - gross * tax_rate - pension);
}
```

Evident Data also helps implementation. While making the test pass, the expression in the expectation is often a strong hint for the code, which is a reason Beck likes it when using [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): the faked constant can be replaced, piece by piece, with the terms from the test.

### Proper Use Cases

- Financial calculations: interest, fees, tax, currency conversion, where the reader needs to verify the arithmetic.
- Time arithmetic: `expiresAt: start + 30 * 60 * 1000` reads better than a raw timestamp.
- Capacity and limits: `limit: 3` and `expect(accepted).toBe(3)` with the 4th request rejected.
- Offsets and slicing in parsers: show `header.length + 1` rather than a bare `17`.
- Any test likely to be read by a domain expert, who can check the formula against the rule.

### When Not to Use / Pitfalls

- **Re-implementing the algorithm in the test.** Showing simple arithmetic is evident. Copying the production algorithm into the expectation is a tautology: if both are wrong in the same way, the test passes. Keep the expectation at the level of a hand calculation.
- **Floating-point traps.** An expression like `0.1 + 0.2` evaluated in the test may not equal the code's result computed in a different order. Use integer cents, decimal types, or `toBeCloseTo`.
- **Copying actual output into expected values.** Canon TDD names this as a common mistake. It is the opposite of Evident Data: the expected value is no longer derived from anything a human decided.
- **Overly long expressions.** If the computation needs ten terms, consider a named helper, or split the test.

### Modern Practice

Test names, local variables, and small builders all serve evidence. Table-driven tests (`it.each` in Vitest, `#[rstest]` cases in Rust, `@ParameterizedTest` in JUnit 5, `pytest.mark.parametrize`) are a natural home for Evident Data when each row includes the inputs and a readable expectation. Property-based tests take the idea further: instead of one example, they state the relationship itself ("net pay equals gross minus deductions for all inputs"). For money, prefer integer minor units or decimal libraries, which keep evident expressions exact.

### Related Patterns

- [Test Data](#test-data): choose simple inputs, and the arithmetic becomes easy to show.
- [Assert First](#assert-first): when writing the assertion first, write it as an evident expression.
- [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): an evident expectation makes it clear how to replace the fake with real code.
- [Explanation Test](05-red-bar-patterns.md#explanation-test): evident data turns a test into a worked example for others.
- Value Object (see the `domain-driven-design` skill): money and quantities modeled as values keep evident arithmetic precise.

## Test Desiderata Applied

In 2019, years after the book, Beck published Test Desiderata: twelve properties that good tests tend to have. He presents them as trade-offs rather than a checklist; no test has all twelve at maximum, and improving one often costs another. The chapter 25 patterns are, in effect, the first techniques for getting several of them at once. The table maps each property to the patterns in this file (and elsewhere) that deliver it.

| Property | What it asks of a test | Patterns that deliver it |
| --- | --- | --- |
| Isolated | Same result regardless of the order tests run in | [Isolated Test](#isolated-test), [Fixture](07-green-bar-and-xunit-patterns.md#fixture) |
| Composable | Any subset of tests can run together and agree with a full run | [Isolated Test](#isolated-test), [All Tests](07-green-bar-and-xunit-patterns.md#all-tests) |
| Deterministic | Given unchanged code and inputs, the result never varies | [Isolated Test](#isolated-test) (injected clocks, no shared state), [Test Data](#test-data) (seeded, fixed values) |
| Fast | Runs quickly enough to run constantly | [Test](#test), [Isolated Test](#isolated-test), [Mock Object](06-testing-patterns.md#mock-object) |
| Writable | Cheap to write relative to the code it covers | [Test List](#test-list), [Assert First](#assert-first), [Test Data](#test-data) |
| Readable | A reader can tell why the test exists and what it checks | [Assert First](#assert-first), [Test Data](#test-data), [Evident Data](#evident-data) |
| Behavioral | Sensitive to changes in the behavior under test | [Test First](#test-first) (seen failing first), [Assert First](#assert-first) |
| Structure-insensitive | Doesn't change when only the code's structure changes | [Assert First](#assert-first) (assert observable results), [Red Green Refactor](01-the-tdd-rhythm.md#red-green-refactor) |
| Automated | Runs without human intervention | [Test](#test) |
| Specific | When it fails, the cause is obvious | [Isolated Test](#isolated-test), [Test List](#test-list) (one behavior per item), [Evident Data](#evident-data) |
| Predictive | If all tests pass, the code is suitable for production | [Test List](#test-list) (coverage of real behaviors), [Test Data](#test-data) (realistic data where it matters) |
| Inspiring | A passing suite gives confidence | [Test](#test), [Managing Fear](01-the-tdd-rhythm.md#managing-fear) |

A few observations about the mapping:

- **Isolated Test pays out across five properties.** Isolation is what makes tests deterministic, composable, fast, and specific. That is why the book lists it so early, and why a shared-state suite feels bad in so many ways at once.
- **Readable and specific come mostly from data.** Test Data and Evident Data cost almost nothing, yet they decide whether a failure message is a diagnosis or a puzzle.
- **Behavioral and structure-insensitive pull against each other.** A test that checks every internal call is very sensitive to behavior and also to structure. Assert First, applied to observable results, is the main tool for keeping both high. Mock-heavy tests usually sacrifice structure-insensitivity.
- **Predictive and fast are the classic trade-off.** Small isolated tests are fast but may miss integration failures. Beck's position is not to pick one, but to know which properties a given test is buying and to keep a suite that, taken together, earns all twelve. Consumer-driven contract tests (see the `microservices-patterns` skill) and service component tests (see the `microservices-patterns` skill) are modern ways to raise predictiveness without giving up too much speed.
- **Inspiring is the sum of the others.** A suite that is deterministic, fast, readable, and predictive is one you trust, and trust is what lets you change the code. That brings chapter 25 back to the book's starting point: tests are how you manage fear.

---

[← Back to Overview](00-overview.md)
