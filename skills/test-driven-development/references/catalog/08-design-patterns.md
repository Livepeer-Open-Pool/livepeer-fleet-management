# Design Patterns in TDD

Chapter 30 is not another catalog of patterns. Beck asks a narrower question: when you work test-first, which patterns keep turning up, and at what point in the cycle? Some arrive while you are writing a test, because the test needs an object that says what you mean: a value you can compare, a command you can hold, a protocol you can fake. Others arrive during refactoring, because the cheapest way to remove a duplicated conditional or a repeated sequence is a well-known shape. Read this file as a field guide to the shapes your code takes when tests push on it, not as a list of designs to choose up front; it closes with a short essay on patterns that emerge versus patterns you impose.

**Patterns in this file:**

- [Command](#command)
- [Value Object](#value-object)
- [Null Object](#null-object)
- [Template Method](#template-method)
- [Pluggable Object](#pluggable-object)
- [Pluggable Selector](#pluggable-selector)
- [Factory Method](#factory-method)
- [Imposter](#imposter)
- [Composite](#composite)
- [Collecting Parameter](#collecting-parameter)
- [Singleton](#singleton)
- [Patterns That Emerge vs Patterns You Impose](#patterns-that-emerge-vs-patterns-you-impose)

## Where the Patterns Show Up

Beck's chapter includes a table sorting these patterns by whether they appear while you write tests or while you refactor. The table below is my own version of that idea. It records where I usually meet each pattern in day-to-day TDD, not what the book's table says cell by cell. "Writing a test" means the pattern answers the question "what do I need in order to express this test?" "Refactoring" means it answers "what shape removes this duplication?"

| Pattern | While writing a test | While refactoring |
|---|---|---|
| Command | Often. You want to hold a request, assert on it, or run it later. Every xUnit test case is one. | Sometimes. A long method with a queue or undo requirement gets its steps turned into objects. |
| Value Object | Almost always. `expect(a).toEqual(b)` demands equality, and aliasing bugs demand immutability. | Sometimes. A primitive (a bare number for money) gets promoted to a type. |
| Null Object | Rarely. | Usually. It's how you delete the fifth identical `if (x != null)`. |
| Template Method | Rarely. | Usually. Two classes run the same sequence with different steps. |
| Pluggable Object | Often, when you need to plug in a fake clock or gateway. | Often, when the same conditional repeats across methods. |
| Pluggable Selector | Sometimes. A test runner selects a method by name. | Sometimes, and sparingly. It replaces a swarm of one-method subclasses. |
| Factory Method | Often. Tests that call `Money.dollar(5)` stop depending on concrete classes. | Often. It's the first move when you want to delete or merge subclasses. |
| Imposter | Often. A mock is an imposter, and so is `Sum` posing as an `Expression`. | Often. You introduce a second implementation of an existing protocol. |
| Composite | Sometimes. A suite of tests is itself a test. | Sometimes. A collection starts needing to behave like one of its members. |
| Collecting Parameter | Sometimes. A test passes in a result object to capture outcomes. | Often. Results from many methods need to accumulate in one place. |
| Singleton | Never. | Only in reverse: you refactor singletons away. |

There's no fixed rule here. The point of the table is that a pattern usually arrives *in response to* something specific: a test you could not write, or duplication you could not stand.

## Command

> **Intent:** Represent a request as an object, so it can be stored, inspected, queued, undone, or run later instead of right away.
> **Sources:** TDD by Example ch. 30; ch. 18–24 (each xUnit test case is a command object).

### Problem

A plain method call happens immediately and leaves nothing behind. That stops being enough once a requirement treats the call itself as data. Some typical symptoms:

- A feature needs undo, and you have no record of what was done.
- A job has to be queued, retried, or scheduled, and the code that decides *what* to do is tangled up with the code that *does* it.
- A test needs to check "the system would send this email" without sending one, and the only way to observe that is to intercept the side effect.
- An audit log is assembled by hand in five places, each with a slightly different format.

### The Pattern

Wrap the invocation in an object that has a single "do it" method, plus whatever else the requirement needs, such as undo or a description. Part II starts here: a `TestCase` is an object that knows which test to run and has a `run()` method, so the framework can collect test cases, order them, and run them later.

Test pressure usually shows up as a test that wants to talk about an action without performing it. Take undo in a shopping cart.

**Red.** The first test says undo should reverse the last change:

```ts
import { describe, it, expect } from "vitest"

describe("cart history", () => {
  it("undo reverses the last command", () => {
    const cart = new Cart()
    const history = new History(cart)
    history.run(new AddItem("sku-1", 2))
    history.undo()
    expect(cart.quantityOf("sku-1")).toBe(0)
  })
})
```

**Green.** The simplest design that passes turns each cart change into an object that knows how to apply itself and how to reverse itself:

```ts
class Cart {
  private lines = new Map<string, number>()
  add(sku: string, qty: number) { this.lines.set(sku, this.quantityOf(sku) + qty) }
  remove(sku: string, qty: number) { this.lines.set(sku, Math.max(0, this.quantityOf(sku) - qty)) }
  quantityOf(sku: string) { return this.lines.get(sku) ?? 0 }
}

interface CartCommand { apply(cart: Cart): void; undo(cart: Cart): void }

class AddItem implements CartCommand {
  constructor(private readonly sku: string, private readonly qty: number) {}
  apply(cart: Cart) { cart.add(this.sku, this.qty) }
  undo(cart: Cart) { cart.remove(this.sku, this.qty) }
}

class History {
  private done: CartCommand[] = []
  constructor(private readonly cart: Cart) {}
  run(cmd: CartCommand) { cmd.apply(this.cart); this.done.push(cmd) }
  undo() { this.done.pop()?.undo(this.cart) }
}
```

**Refactor.** In Rust, the idiomatic Command is often an enum. That gives you something a closure can't: commands you can compare with `==`. Now a test can check the *plan* without touching a cart at all:

```rust
#[derive(Debug, Clone, PartialEq, Eq)]
enum CartCommand {
    Add { sku: String, qty: u32 },
    Remove { sku: String, qty: u32 },
}

impl CartCommand {
    fn apply(&self, cart: &mut Cart) {
        match self {
            CartCommand::Add { sku, qty } => cart.add(sku, *qty),
            CartCommand::Remove { sku, qty } => cart.remove(sku, *qty),
        }
    }
}

/// Decide what to do; don't do it.
fn plan_sync(current: &Cart, wanted: &[(String, u32)]) -> Vec<CartCommand> { /* ... */ }

#[test]
fn syncing_an_empty_cart_plans_one_add_per_line() {
    let plan = plan_sync(&Cart::default(), &[("sku-1".into(), 2)]);
    assert_eq!(plan, vec![CartCommand::Add { sku: "sku-1".into(), qty: 2 }]);
}
```

### Proper Use Cases

- Undo and redo in editors, carts, form builders, and drawing tools.
- Job queues and background workers, where the enqueued payload *is* the command and has to survive serialization.
- Retry with backoff: the retry loop needs something it can run again.
- A "functional core, imperative shell" split, where a pure planner returns commands and a thin executor runs them. Tests cover the planner by comparing lists of commands.
- Migrations and infrastructure diffs (plan, review, then apply).
- Test runners, where every test is a deferred invocation.

### When Not to Use / Pitfalls

- **Inverse operations that lose information.** In the cart above, `remove` clamps at zero, so "remove 5, then undo" can add back more than was removed. A correct undo captures the prior state, not just the inverse operation. Write a test for that edge before you trust your undo.
- **Command classes for fire-and-forget calls.** If nobody stores, queues, compares, or undoes the request, a class is ceremony. Call the method.
- **Commands that reach into globals.** A command should carry what it needs or receive it in `apply`. Otherwise you can't test it in isolation.

### Modern Practice

In languages with first-class functions, the minimal Command is a closure: `() => void` in TypeScript, or `Box<dyn FnOnce(&mut Cart)>` in Rust. That is the 1994 pattern with the boilerplate removed, and it's enough for "run this later." Closures fall short when you need equality, serialization, or inspection. You can't `assert_eq!` two closures or put one on a Kafka topic. That's why many modern codebases keep commands as *data* (enums, discriminated unions, Redux-style actions) and keep the interpreter separate. Effect systems take this all the way: an effect describes work, and a runtime executes it. Property-based testing pairs well with data commands. Generate random command sequences with fast-check or proptest, apply them, and check that undoing all of them returns you to the start.

### Related Patterns

- [Pluggable Selector](#pluggable-selector): another way to make a test case "know" what to run.
- [Composite](#composite): a list of commands can be run as one command (a macro, a transaction).
- [Log String](06-testing-patterns.md#log-string): a cheap way to test that commands ran in the right order.
- [Method Object](09-refactoring.md#method-object): the refactoring that turns a long method into a command-like object.

## Value Object

> **Intent:** Model a small concept as an immutable object whose identity is its value, so you can share it freely and compare it by content.
> **Sources:** TDD by Example ch. 30; ch. 1–17 (Money).

### Problem

Objects that are shared and mutable alias each other. Two pieces of code hold the "same" five dollars, one of them multiplies, and the other one's balance quietly changes. Symptoms:

- A test passes on its own and fails when run after a test that "shares" a fixture value.
- Defensive copies sprinkled through the code "just in case."
- Assertions that compare fields one at a time because the type has no meaningful equality.
- Bare `number`s standing in for money, durations, or percentages, with unit bugs at the boundaries.

### The Pattern

This is the first design pattern the Money example teaches, and it arrives through two tests in a row.

**Red, round one.** The first version of `times` mutated the receiver. A test that multiplies the same five dollars twice exposes the problem:

```ts
it("multiplying twice does not compound", () => {
  const five = Money.dollar(5)
  five.times(2)
  expect(five.times(3).amount).toBe(15) // red: a times() that mutates five gives 30
})
```

**Green.** Make `times` return a new object and leave the receiver alone. The test now compares *results*, which leads straight to the second requirement:

```ts
type Currency = "USD" | "CHF"

class Money {
  constructor(readonly amount: number, readonly currency: Currency) {
    Object.freeze(this)
  }
  static dollar(amount: number) { return new Money(amount, "USD") }
  static franc(amount: number) { return new Money(amount, "CHF") }
  times(multiplier: number) { return new Money(this.amount * multiplier, this.currency) }
  equals(other: Money) {
    return this.amount === other.amount && this.currency === other.currency
  }
}

it("times returns a new value", () => {
  const five = Money.dollar(5)
  expect(five.times(2).equals(Money.dollar(10))).toBe(true)
  expect(five.times(3).equals(Money.dollar(15))).toBe(true)
})
```

**Red, round two, and Triangulate.** Once `equals` exists, you write `expect(Money.dollar(5).equals(Money.franc(5))).toBe(false)` to force currency into the comparison. That's the same move the book uses, where a second example pins down what equality really means.

In Rust the language does most of the work. Ownership rules out silent aliasing, and `derive` writes the equality for you:

```rust
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum Currency { Usd, Chf }

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub struct Money { amount: i64, currency: Currency }

impl Money {
    pub fn dollar(amount: i64) -> Self { Self { amount, currency: Currency::Usd } }
    pub fn franc(amount: i64) -> Self { Self { amount, currency: Currency::Chf } }
    pub fn times(self, multiplier: i64) -> Self { Self { amount: self.amount * multiplier, ..self } }
}

#[test]
fn equality_includes_currency() {
    assert_eq!(Money::dollar(5).times(2), Money::dollar(10));
    assert_ne!(Money::dollar(5), Money::franc(5));
}
```

### Proper Use Cases

- Money, with amount and currency together. Never a bare float.
- Date ranges, durations, and time windows, such as a rate limiter's "100 requests per 60 seconds" as a single type.
- Identifiers with structure: SKUs, IBANs, email addresses, validated once at construction.
- Coordinates, colors, and dimensions in UI or geometry code.
- Keys in maps and sets, where you need hashing and equality by content.
- Configuration snapshots that get passed around and must not change underneath a reader.

### When Not to Use / Pitfalls

- **Things with identity.** A customer who changes her name is still the same customer. Make that an entity, not a value.
- **Floating-point money.** The book's example uses integers for clarity. Production code uses integer minor units or a decimal type. Write a test for `0.1 + 0.2` early.
- **Shallow immutability in TypeScript.** `readonly` and `Object.freeze` stop at the first level. A value that holds an array needs a frozen copy or a `ReadonlyArray`.
- **Test-framework equality that hides gaps.** Vitest's `toEqual` compares structure and ignores the class. It can pass even when your own `equals` is wrong, or when a `Franc` is compared with a `Dollar`. Test your `equals` directly, or use `toStrictEqual`.

### Modern Practice

Every mainstream language now has a direct way to say "this is a value": Rust `#[derive(PartialEq, Eq, Hash)]`, Java records, Kotlin data classes, C# records, Python `@dataclass(frozen=True)`, and TypeScript `readonly` types plus branded primitives. The pattern now costs one line. The design question that remains is *which* concepts deserve their own type. Property-based tests are a cheap check on value semantics: with fast-check or proptest, assert that equality is reflexive and symmetric, that `a == b` implies `hash(a) == hash(b)`, and that `times` distributes over `plus`. A mutation tool such as Stryker or cargo-mutants will quickly point out an `equals` that ignores a field.

### Related Patterns

- Value Objects in DDD (see the `domain-driven-design` skill): the same idea, seen from domain modeling.
- Side-Effect-Free Functions (see the `domain-driven-design` skill): value objects make it natural to write operations that return new values.
- [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate): how Money's equality was driven out.
- [Factory Method](#factory-method): `Money.dollar` is how you construct the value without naming a subclass.
- [The Money Example](02-the-money-example.md): the full story.

## Null Object

> **Intent:** Represent "nothing here" with an object that responds to the same protocol and does nothing, or does the neutral thing, so callers don't need to check.
> **Sources:** TDD by Example ch. 30.

### Problem

Code that might receive "no collaborator" ends up guarding every use of it. Symptoms:

- The same `if (discount)` or `if (logger != null)` appears in several methods of one class.
- A forgotten guard shows up as a crash in production, never in tests, because every test supplied a real collaborator.
- Tests for the "absent" case are missing or duplicated for each method.

### The Pattern

Null Object usually shows up while refactoring. You already have passing tests for the "no discount" case, and you're looking at duplicated guards:

```ts
class Checkout {
  constructor(private readonly discount?: Discount) {}
  total(subtotal: number) { return this.discount ? this.discount.apply(subtotal) : subtotal }
  savings(subtotal: number) { return this.discount ? subtotal - this.discount.apply(subtotal) : 0 }
}
```

The duplication is the decision "is there a discount?", made twice. Push it into an object that already knows the answer:

```ts
interface Discount { apply(subtotalCents: number): number }

const noDiscount: Discount = { apply: (subtotalCents) => subtotalCents }

class Checkout {
  constructor(private readonly discount: Discount = noDiscount) {}
  total(subtotal: number) { return this.discount.apply(subtotal) }
  savings(subtotal: number) { return subtotal - this.discount.apply(subtotal) }
}

it("with no discount, total is the subtotal and savings are zero", () => {
  const checkout = new Checkout()
  expect(checkout.total(4_000)).toBe(4_000)
  expect(checkout.savings(4_000)).toBe(0)
})
```

The tests you had before stay green, which is how you know the refactoring was safe.

Rust programmers reach for `Option` first, and they're right to. Both shapes are worth seeing side by side:

```rust
trait Discount { fn apply(&self, cents: i64) -> i64; }

struct NoDiscount;
impl Discount for NoDiscount { fn apply(&self, cents: i64) -> i64 { cents } }

// Null Object: absence is a behavior.
fn total(discount: &dyn Discount, subtotal: i64) -> i64 { discount.apply(subtotal) }

// Option: absence is information the caller must handle.
fn total_opt(discount: Option<&dyn Discount>, subtotal: i64) -> i64 {
    discount.map_or(subtotal, |d| d.apply(subtotal))
}

#[test]
fn no_discount_is_identity() {
    assert_eq!(total(&NoDiscount, 4_000), 4_000);
    assert_eq!(total_opt(None, 4_000), 4_000);
}
```

### Proper Use Cases

- No-op loggers, metrics sinks, and tracers in libraries, so callers never check whether observability is configured.
- Default policies such as "no discount," "no retry," or "allow all" in a rate limiter or authorization layer.
- Identity elements: zero `Money` as the starting point of a sum, an empty collection, an empty `Expression`.
- UI placeholders, such as an anonymous user object that has a display name and no permissions.
- Test doubles: a do-nothing collaborator in tests that don't care about it (see [Crash Test Dummy](06-testing-patterns.md#crash-test-dummy) for the opposite).

### When Not to Use / Pitfalls

- **When absence is a real business fact.** "No shipping address" during checkout is something the user must fix, not something to paper over. Use `Option`, `undefined` with strict null checks, or a sum type, and let the compiler force the decision.
- **Silent failure.** A null object that swallows writes can hide configuration bugs. If a no-op payments gateway reaches production, nothing will warn you.
- **Null objects that need many "neutral" answers.** If you can't say what the neutral behavior is for every method, the abstraction is wrong.

### Modern Practice

The 2002 book was written for languages where `null` could be anywhere. Today TypeScript's `strictNullChecks`, Kotlin's nullable types, and Rust's `Option` make absence visible in the type. The best modern use of Null Object is the narrow case where "nothing" has an obvious behavior: the identity of an operation. A good way to find those is algebraic. If an operation is associative and has an identity, that identity is your null object, and a fast-check or proptest property (`combine(x, identity) == x`) pins it down.

### Related Patterns

- [Imposter](#imposter): a null object is an imposter that does nothing.
- [Pluggable Object](#pluggable-object): the null object is often the default plug.
- Total Functions (see the `domain-modeling-made-functional` skill): the functional view of handling absence explicitly.
- [Crash Test Dummy](06-testing-patterns.md#crash-test-dummy): the mirror image, a collaborator that deliberately fails.

## Template Method

> **Intent:** Fix the order of a sequence of steps in one place and let variants supply the individual steps.
> **Sources:** TDD by Example ch. 30; ch. 18–24 (`setUp`, test method, `tearDown`).

### Problem

Two or more pieces of code follow the same outline, such as set up, do the work, clean up, with different details. Symptoms:

- Copy-pasted `try`/`finally` blocks with different bodies.
- A bug fixed in the cleanup step of one variant and not the others.
- New variants that forget a step, because the sequence lives only in people's heads.

### The Pattern

The xUnit example builds this test-first. The book uses a log string to record the order of calls. Here's the same idea in TypeScript.

**Red:**

```ts
class WasRun extends TestCase {
  log = ""
  setUp() { this.log += "setUp " }
  protected runTest() { this.log += "testMethod " }
  tearDown() { this.log += "tearDown " }
}

it("runs setUp, the test, then tearDown", () => {
  const test = new WasRun("testMethod")
  test.run(new TestResult())
  expect(test.log).toBe("setUp testMethod tearDown ")
})
```

**Green.** The base class owns the sequence. Subclasses fill in the steps:

```ts
abstract class TestCase {
  constructor(readonly name: string) {}
  setUp(): void {}
  tearDown(): void {}
  protected abstract runTest(): void

  run(result: TestResult): void {
    result.testStarted()
    this.setUp()
    try { this.runTest() }
    catch { result.testFailed(this.name) }
    finally { this.tearDown() }
  }
}
```

**Refactor.** The next test, "tearDown runs even when the test fails," is what moves `tearDown` into `finally`. Each guarantee the template makes should have its own test.

Rust uses a trait with a provided method. The template lives in the default `run`:

```rust
trait Job {
    fn set_up(&mut self) {}
    fn body(&mut self) -> Result<(), String>;
    fn tear_down(&mut self) {}

    fn run(&mut self) -> Result<(), String> {
        self.set_up();
        let outcome = self.body();
        self.tear_down();
        outcome
    }
}

#[derive(Default)]
struct WasRun { log: Vec<&'static str> }

impl Job for WasRun {
    fn set_up(&mut self) { self.log.push("set_up") }
    fn body(&mut self) -> Result<(), String> { self.log.push("body"); Err("boom".into()) }
    fn tear_down(&mut self) { self.log.push("tear_down") }
}

#[test]
fn tear_down_runs_even_when_body_fails() {
    let mut job = WasRun::default();
    assert!(job.run().is_err());
    assert_eq!(job.log, ["set_up", "body", "tear_down"]);
}
```

### Proper Use Cases

- Test frameworks and fixtures: the setup, exercise, teardown lifecycle.
- Import pipelines: open the source, parse each record, validate, write, close. A CSV importer and a JSON importer differ only in the parsing step.
- Payroll runs: gather hours, compute gross, apply deductions, emit payslips, where the deduction rules vary by region.
- HTTP handlers with fixed authentication, logging, and error-mapping around a variable core.
- Any "acquire, use, release" sequence where release must never be skipped.

### When Not to Use / Pitfalls

- **Deep inheritance.** Template Method uses inheritance, and inheritance hierarchies get fragile. Two levels is usually the limit.
- **Too many hooks.** A base class with eight optional overrides is a framework nobody can read. If every subclass overrides a different subset, you have the wrong template.
- **Panics in Rust.** The trait above skips `tear_down` if `body` panics. Idiomatic Rust puts cleanup in `Drop` on a guard value, which runs during unwinding.

### Modern Practice

Most modern code expresses a template as a higher-order function rather than a base class: `withTransaction(db, (tx) => ...)`, `tempDir(|path| ...)`, or React's `useEffect` returning a cleanup function. Test frameworks moved the same way. Vitest's `beforeEach` and `afterEach`, pytest fixtures with `yield`, and JUnit 5's `@BeforeEach` are template-method hooks, but you register them instead of overriding them. In Rust, RAII guards (`Drop`) and closure-taking helpers do the job without trait inheritance. The idea still matters: one place owns the sequence. The mechanism usually isn't subclassing anymore.

### Related Patterns

- [Fixture](07-green-bar-and-xunit-patterns.md#fixture): `setUp` is the template step that builds the fixture.
- [Log String](06-testing-patterns.md#log-string): the tool that test-drives the order of the steps.
- [Pluggable Selector](#pluggable-selector): picks which test method fills the "run the test" step.
- [Extract Method](09-refactoring.md#extract-method): how a template's steps are usually discovered.
- [The xUnit Example](03-the-xunit-example.md): where this template is built.

## Pluggable Object

> **Intent:** Replace a repeated conditional with an object, chosen once, that carries the behavior that varies.
> **Sources:** TDD by Example ch. 30.

### Problem

A class checks the same flag or mode in several methods. The conditional is duplicated, so it breaks the second rule of TDD. Symptoms:

- `if (mode === "strict")` appears in three methods of the same class.
- Adding a mode means editing every one of those methods.
- Tests for one mode have to set up state the other modes never use.
- A test can't control something like the current time, because the class decides internally where it comes from.

### The Pattern

Pluggable Object shows up in both halves of TDD.

**While writing a test.** A rate limiter test needs to control time. You can't wait sixty real seconds, so the test pressure says "let me plug in the clock":

```ts
interface Clock { now(): number }

class FakeClock implements Clock {
  constructor(private t = 0) {}
  now() { return this.t }
  advance(ms: number) { this.t += ms }
}

class RateLimiter {
  private hits: number[] = []
  constructor(private limit: number, private windowMs: number, private clock: Clock) {}
  tryAcquire(): boolean {
    const now = this.clock.now()
    this.hits = this.hits.filter((t) => now - t < this.windowMs)
    if (this.hits.length >= this.limit) return false
    this.hits.push(now)
    return true
  }
}

it("allows requests again after the window passes", () => {
  const clock = new FakeClock()
  const limiter = new RateLimiter(2, 1_000, clock)
  expect([limiter.tryAcquire(), limiter.tryAcquire(), limiter.tryAcquire()]).toEqual([true, true, false])
  clock.advance(1_000)
  expect(limiter.tryAcquire()).toBe(true)
})
```

**While refactoring.** Now suppose the limiter grows a `mode` field, and both `tryAcquire` and `retryAfterMs` start branching on `fixed` versus `sliding` windows. That duplicated `if` tells you to extract a `WindowPolicy` interface with one implementation per mode, pick the policy once in the constructor, and delete the branches. The tests for each mode stay as they are and go green against the new structure.

In Rust, the plug is a trait. A generic parameter keeps it zero-cost:

```rust
pub trait Clock { fn now_ms(&self) -> u64; }

pub struct RateLimiter<C: Clock> { limit: usize, window_ms: u64, hits: Vec<u64>, clock: C }

impl<C: Clock> RateLimiter<C> {
    pub fn try_acquire(&mut self) -> bool {
        let now = self.clock.now_ms();
        self.hits.retain(|&t| now - t < self.window_ms);
        if self.hits.len() >= self.limit { return false; }
        self.hits.push(now);
        true
    }
}

struct FixedClock(std::cell::Cell<u64>);
impl Clock for FixedClock { fn now_ms(&self) -> u64 { self.0.get() } }
```

### Proper Use Cases

- Clocks, random number generators, and ID generators plugged in for deterministic tests.
- Payment gateways, email senders, and storage backends, where production and tests plug in different implementations.
- Pricing or tax strategies in a payroll or checkout system, chosen once from configuration.
- Retry and backoff policies in an HTTP client.
- Editor or drawing-tool modes, where each tool handles input events differently.

### When Not to Use / Pitfalls

- **A single conditional.** One `if` in one place isn't duplication. Wait for the second occurrence.
- **Plugs nobody swaps.** An interface with one implementation and no test double is indirection with no payoff.
- **Mocking what you own too finely.** Plugging in a fake for every collaborator produces tests that pin implementation details. Beck's later [Test Desiderata](11-beyond-the-book.md) calls the property you lose "structure-insensitive."

### Modern Practice

This is the Strategy and State pattern under a TDD name, and it's the foundation of dependency injection. Modern TypeScript often uses a function instead of a one-method interface (`now: () => number`). Rust uses traits with generics, or `Box<dyn Trait>` when the plug is chosen at runtime. Test-doubles libraries (Vitest's `vi.fn`, `mockall` in Rust) generate plugs for you, but a hand-written fake like `FakeClock` is often clearer and holds up better under change. Vitest also has `vi.useFakeTimers()`, which plugs in a fake clock globally. That's convenient, but explicit injection makes the dependency visible in the constructor.

### Related Patterns

- [Imposter](#imposter): a plug is an imposter for the real collaborator.
- [Null Object](#null-object): frequently the default plug.
- [Mock Object](06-testing-patterns.md#mock-object): a plug built to verify interactions.
- [Singleton](#singleton): the anti-pattern that Pluggable Object replaces.
- [Extract Interface](09-refactoring.md#extract-interface): the refactoring that creates the socket for the plug.

## Pluggable Selector

> **Intent:** Vary behavior per instance by storing *which* operation to call, a method name or a function reference, instead of creating a subclass per variant.
> **Sources:** TDD by Example ch. 30; ch. 18–24 (running a test method by name).

### Problem

You need many variants that differ in exactly one method, and a subclass for each one would be absurd. Symptoms:

- Dozens of tiny subclasses that each override one method with a one-line body.
- A test framework where every test would otherwise need its own class.
- Dispatch code shaped like a long `switch` on a string that maps names to handlers.

### The Pattern

In Part II, a `TestCase` is constructed with the *name* of the method to run, and `run()` looks that method up dynamically. One class can then host many tests:

```ts
class TestCase {
  constructor(readonly name: string) {}
  run(): void {
    const method = (this as unknown as Record<string, unknown>)[this.name]
    if (typeof method !== "function") throw new Error(`no test method named ${this.name}`)
    method.call(this)
  }
}

class WasRun extends TestCase {
  wasRun = false
  testMethod() { this.wasRun = true }
}

it("runs the method named at construction", () => {
  const test = new WasRun("testMethod")
  test.run()
  expect(test.wasRun).toBe(true)
})
```

That's the reflection version. It works because JavaScript and Python let you look up a method by string. The cost is that a typo or a rename fails at runtime, and your IDE's "rename symbol" won't follow the string.

Languages with first-class functions offer a better selector: store the function itself.

```ts
type TestFn = () => void
const tests: Array<[name: string, fn: TestFn]> = [
  ["adds two amounts", () => { /* ... */ }],
  ["rejects negative quantities", () => { /* ... */ }],
]
```

That is precisely what `it("name", fn)` is. Rust has no runtime reflection, so its selector is always a function pointer or a closure. The standard test harness works this way: `#[test]` registers a name and a `fn()` at compile time.

```rust
struct TestCase { name: &'static str, body: fn() -> Result<(), String> }

fn run_all(cases: &[TestCase]) -> Vec<(&'static str, bool)> {
    cases.iter().map(|c| (c.name, (c.body)().is_ok())).collect()
}

#[test]
fn runs_each_selected_body() {
    let cases = [
        TestCase { name: "passes", body: || Ok(()) },
        TestCase { name: "fails", body: || Err("nope".into()) },
    ];
    assert_eq!(run_all(&cases), vec![("passes", true), ("fails", false)]);
}
```

### Proper Use Cases

- Test runners: one class or file, many test bodies, selected by name or reference.
- CLI subcommand dispatch: a table that maps `"sync"`, `"status"`, and `"push"` to handler functions.
- JSON-RPC or message-bus handlers keyed by method or event type.
- CSV import, where each column name in the header selects a parsing function.
- Routing tables in HTTP frameworks.

### When Not to Use / Pitfalls

- **String-based reflection in a typed language.** You lose refactoring safety and compile-time checks. Use a function reference or a closed enum with exhaustive matching.
- **Overuse.** Beck himself treats this pattern with caution. When the variants differ in more than one method, you want real polymorphism ([Pluggable Object](#pluggable-object) or [Imposter](#imposter)), not a bag of selectors.
- **Selectors chosen from untrusted input.** Looking up a method by a name taken from a request is a classic injection hole. Map external names through an explicit allowlist.

### Modern Practice

Test frameworks show the shift clearly. JUnit 3 found tests through reflection on a `test` name prefix. JUnit 4 and 5 use annotations, which are still reflective but checked by tooling. Vitest, Jest, and Go's `t.Run` pass closures directly. Rust's `#[test]` and nextest's per-test processes rely on compile-time registration. With functions as values, the pattern mostly disappears into ordinary code: a `Map<string, Handler>` or a `match` expression. Keep the name string for reporting and filtering (`vitest -t "adds"`, `cargo test adds`). Don't use it for dispatch.

### Related Patterns

- [Test Method](07-green-bar-and-xunit-patterns.md#test-method): the thing being selected.
- [Command](#command): a selector plus a receiver is a command.
- [Template Method](#template-method): the selected method fills the template's central step.
- [Pluggable Object](#pluggable-object): the heavier alternative when variants differ in more than one method.

## Factory Method

> **Intent:** Create objects through a method instead of a constructor, so callers depend on what they get and not on which concrete class makes it.
> **Sources:** TDD by Example ch. 30; ch. 1–17 (`Money.dollar`, `Money.franc`).

### Problem

Tests and client code that call constructors directly are welded to concrete classes. Symptoms:

- You want to delete a subclass, and two hundred tests say `new Dollar(5)`.
- A constructor can't return a cached instance, a subtype, or an error.
- Building valid test data takes six lines, repeated in every test.

### The Pattern

In the Money example, `Dollar` and `Franc` began as separate classes. To merge them into one `Money` class, the tests first had to stop naming the subclasses. Doing that one step at a time is the lesson:

**Before:**

```ts
expect(new Dollar(5).times(2).equals(new Dollar(10))).toBe(true)
```

**Step 1: add the factory while the subclasses still exist.** Return the general type:

```ts
abstract class Money {
  static dollar(amount: number): Money { return new Dollar(amount, "USD") }
  static franc(amount: number): Money { return new Franc(amount, "CHF") }
  // ...
}
```

**Step 2: change the tests to call the factory.** They stay green, because the same objects come back:

```ts
expect(Money.dollar(5).times(2).equals(Money.dollar(10))).toBe(true)
```

**Step 3: move behavior up and delete the subclasses.** Only the factory bodies change. No test edits are needed, which shows the decoupling worked.

Rust has no constructors, only associated functions, so every Rust type already uses this pattern. `Money::dollar` is the idiomatic shape:

```rust
impl Money {
    pub fn dollar(amount: i64) -> Self { Self { amount, currency: Currency::Usd } }
    pub fn franc(amount: i64) -> Self { Self { amount, currency: Currency::Chf } }
}

#[test]
fn factories_produce_comparable_values() {
    assert_eq!(Money::dollar(5).times(2), Money::dollar(10));
}
```

A factory can also return `Result`, which gives you a smart constructor that rejects invalid input:

```rust
impl Percent {
    pub fn new(value: u8) -> Result<Self, String> {
        if value <= 100 { Ok(Self(value)) } else { Err(format!("{value} is over 100")) }
    }
}
```

### Proper Use Cases

- Removing or merging subclasses without touching every caller, as in the Money example.
- Named constructors that say what they make: `Duration.fromSeconds(30)`, `Money.zero("USD")`.
- Smart constructors that validate: an email address, a SKU, a non-empty cart.
- Test data builders and object mothers: `aPayslip({ hours: 45 })` hides irrelevant fields and keeps tests readable.
- Returning cached or interned instances, such as a currency table.

### When Not to Use / Pitfalls

- **Factories for their own sake.** If the constructor is clear and nothing will vary, a factory is one more indirection to read.
- **Factory sprawl in tests.** Object mothers can grow into a second, untested domain model. Keep builders thin, and keep [Evident Data](04-test-driven-development-patterns.md#evident-data) visible in the test.
- **Abstract factories nobody asked for.** The book's factory is a static method. You rarely need a factory *object* until a test needs to plug one in.

### Modern Practice

Rust makes `new`, `from`, and `try_from` the default. In TypeScript, static methods or plain exported functions do the job, often with a private constructor to force callers through them. Parse-don't-validate style turns factories into the boundary where invalid data is rejected. Property tests (fast-check `fc.record`, proptest `prop_compose!`) are factories too. They generate many valid instances where a hand-written builder makes one.

### Related Patterns

- [Value Object](#value-object): factories are the natural way to build values.
- [Migrate Data](09-refactoring.md#migrate-data) and [Reconcile Differences](09-refactoring.md#reconcile-differences): the refactorings that the factory makes safe.
- [Test Data](04-test-driven-development-patterns.md#test-data): builders as test-side factories.
- [Imposter](#imposter): a factory can return an imposter without the caller knowing.

## Imposter

> **Intent:** Introduce a new variation by creating an object that speaks the same protocol as an existing one, so the rest of the code can't tell them apart.
> **Sources:** TDD by Example ch. 30; ch. 1–17 (`Expression`, `Money`, `Sum`).

### Problem

You need new behavior, and the existing code already knows how to talk to a certain kind of object. Symptoms:

- You're about to add a type check (`instanceof Sum`) to code that handles `Money`.
- A test needs a stand-in for a real collaborator such as a database or a gateway.
- A new concept, like "five dollars plus ten francs, not yet converted," doesn't fit any existing class but has to flow through the same code paths.

### The Pattern

The most important design move in the Money example is an imposter. `$5 + 10 CHF` can't simply be a `Money`, because there's no exchange rate yet. Instead, `plus` returns a `Sum`, and both `Money` and `Sum` implement `Expression`. The bank reduces any expression to a single currency.

**Red:**

```ts
it("adds mixed currencies through the bank", () => {
  const bank = new Bank()
  bank.addRate("CHF", "USD", 2)
  const sum = Money.dollar(5).plus(Money.franc(10))
  expect(bank.reduce(sum, "USD").equals(Money.dollar(10))).toBe(true)
})
```

**Green.** `Sum` poses as an expression:

```ts
interface Expression {
  reduce(bank: Bank, to: Currency): Money
  plus(addend: Expression): Expression
}

class Sum implements Expression {
  constructor(readonly augend: Expression, readonly addend: Expression) {}
  reduce(bank: Bank, to: Currency): Money {
    const amount = this.augend.reduce(bank, to).amount + this.addend.reduce(bank, to).amount
    return new Money(amount, to)
  }
  plus(addend: Expression): Expression { return new Sum(this, addend) }
}

// Money implements Expression too:
//   reduce(bank, to) { return new Money(this.amount / bank.rate(this.currency, to), to) }
//   plus(addend)     { return new Sum(this, addend) }
```

`Bank.reduce` never asks what kind of expression it got. That's the whole point.

In Rust you have a choice the book didn't need to make. A trait gives an open set of imposters, which suits plugins and test doubles. An enum gives a closed set with exhaustive matching, which suits a small expression language like this one:

```rust
pub enum Expr { Money(Money), Sum(Box<Expr>, Box<Expr>) }

impl Expr {
    pub fn reduce(&self, bank: &Bank, to: Currency) -> Money {
        match self {
            Expr::Money(m) => bank.convert(*m, to),
            Expr::Sum(a, b) => {
                let (a, b) = (a.reduce(bank, to), b.reduce(bank, to));
                Money { amount: a.amount + b.amount, currency: to }
            }
        }
    }
}

#[test]
fn mixed_addition() {
    let bank = Bank::with_rate(Currency::Chf, Currency::Usd, 2);
    let sum = Expr::Sum(Box::new(Expr::Money(Money::dollar(5))), Box::new(Expr::Money(Money::franc(10))));
    assert_eq!(sum.reduce(&bank, Currency::Usd), Money::dollar(10));
}
```

### Proper Use Cases

- Test doubles of every kind. A mock, stub, or fake is an imposter for a real collaborator.
- Deferred or symbolic computation: expression trees, query builders, and pricing rules evaluated later.
- Caching or logging decorators that wrap a repository and expose the same interface.
- An in-memory implementation of a storage port, used both in tests and for local development.
- Feature-flagged rewrites, where the new implementation poses as the old one behind the same interface.

### When Not to Use / Pitfalls

- **Imposters that don't really honor the protocol.** If a fake repository ignores uniqueness constraints that the real one enforces, tests pass and production fails. Run one shared contract test suite against both.
- **Leaky protocols.** If callers have to downcast to get at a feature, the protocol is incomplete.
- **Open versus closed sets in Rust.** Choosing a trait when you needed exhaustiveness, or an enum when you needed extensibility, makes every later change harder. Choose on purpose.

### Modern Practice

Structural typing in TypeScript makes imposters almost free: any object with the right shape qualifies, no `implements` needed. Rust's traits and enums make the open-or-closed choice explicit. A modern habit worth adopting is the *contract test*: one parameterized test suite (Vitest's `describe.each`, a Rust macro or generic test function) that runs against every implementation of a protocol, real and fake. Across service boundaries, that becomes consumer-driven contract testing.

### Related Patterns

- [Mock Object](06-testing-patterns.md#mock-object) and [Self Shunt](06-testing-patterns.md#self-shunt): imposters built for testing.
- [Composite](#composite): `Sum` is also a composite of expressions.
- Closure of Operations (see the `domain-driven-design` skill): `plus` returns an `Expression` from `Expression`s, which is why sums can nest.
- Consumer-Driven Contract Test (see the `microservices-patterns` skill): keeping imposters honest across services.
- [Extract Interface](09-refactoring.md#extract-interface): how the shared protocol is usually born.

## Composite

> **Intent:** Let a collection of objects act as one of those objects, so clients treat a single item and a group the same way.
> **Sources:** TDD by Example ch. 30; ch. 18–24 (`TestSuite`).

### Problem

Clients need to handle "one" and "many" through the same code path, and right now they can't. Symptoms:

- Code that loops over a list and then calls the same method on each element, everywhere a group appears.
- A runner that can run one test or a list of tests, but not a list of lists.
- `if (Array.isArray(x))` checks in client code.

### The Pattern

In Part II, once single tests run, the next item on the test list is running many. A `TestSuite` that is itself a test answers that, and nesting comes for free:

**Red:**

```ts
it("a suite runs its tests and reports a combined result", () => {
  const suite = new TestSuite()
    .add(new PassingTest())
    .add(new TestSuite().add(new FailingTest()))
  const result = new TestResult()
  suite.run(result)
  expect(result.summary()).toBe("2 run, 1 failed")
})
```

**Green:**

```ts
interface Test { run(result: TestResult): void }

class TestSuite implements Test {
  private tests: Test[] = []
  add(test: Test) { this.tests.push(test); return this }
  run(result: TestResult) { for (const t of this.tests) t.run(result) }
}
```

Notice that the nested suite needed no extra code. That's the payoff, and it comes from both `TestCase` and `TestSuite` implementing `Test`.

Composite works just as well in domain code. In Rust, a product catalog where a bundle's price is the sum of its parts, minus a discount, is naturally a recursive enum:

```rust
pub enum Item {
    Product { price_cents: i64 },
    Bundle { items: Vec<Item>, discount_pct: i64 },
}

impl Item {
    pub fn price(&self) -> i64 {
        match self {
            Item::Product { price_cents } => *price_cents,
            Item::Bundle { items, discount_pct } => {
                let total: i64 = items.iter().map(Item::price).sum();
                total - total * discount_pct / 100
            }
        }
    }
}

#[test]
fn nested_bundles_price_recursively() {
    let inner = Item::Bundle { items: vec![Item::Product { price_cents: 1_000 }], discount_pct: 0 };
    let outer = Item::Bundle { items: vec![inner, Item::Product { price_cents: 1_000 }], discount_pct: 10 };
    assert_eq!(outer.price(), 1_800);
}
```

### Proper Use Cases

- Test suites, nested `describe` blocks, and test module trees.
- Product bundles, kits, and bills of materials.
- UI component trees, where a panel is a component made of components.
- Expression trees and rule engines: `All(rules)` and `Any(rules)` are rules.
- File-system-like hierarchies, organization charts, and permission groups that contain groups.

### When Not to Use / Pitfalls

- **When the group is not really "one of them."** Beck's caution is worth keeping: a composite has to make sense in the domain, not just save a loop. If a "group" needs operations a single item can't support, or vice versa, you'll end up with methods that throw "not supported."
- **Unbounded recursion.** Cycles in a composite turn `price()` into a stack overflow. Build composites only from values that can't refer back to themselves, or detect cycles.
- **Aggregation semantics hidden in the composite.** Does a failed child fail the suite? Does a bundle's discount compound with an inner bundle's? Write a test for each such rule.

### Modern Practice

Vitest's nested `describe`, JUnit 5's `@Nested`, and Rust's module tree under `cargo test` are all composites. Filtering by name works at any level. In Rust and TypeScript, a recursive enum or discriminated union is often clearer than a class hierarchy, and exhaustive `match` catches missing cases. Property-based testing fits composites well: generate random trees with fast-check's `fc.letrec` or proptest's `prop_recursive`, and check invariants such as "a bundle with 0% discount costs the sum of its leaves."

### Related Patterns

- [Collecting Parameter](#collecting-parameter): the composite passes the same result object down the tree.
- [Imposter](#imposter): a composite is an imposter for its elements.
- [All Tests](07-green-bar-and-xunit-patterns.md#all-tests): the top-level suite that composes everything.
- Specification (see the `domain-driven-design` skill): composite specifications built with and, or, and not.

## Collecting Parameter

> **Intent:** Pass one object through a chain of calls so each call can add its results to it, and the caller can read the combined outcome at the end.
> **Sources:** TDD by Example ch. 30; ch. 18–24 (`TestResult`).

### Problem

Results come from many places, and you need them together. Symptoms:

- Each method returns a partial result, and callers stitch them together with fragile concatenation.
- Validation stops at the first error when the user needs to see every error.
- A test runner needs counts and failure details from deeply nested tests.

### The Pattern

In the xUnit example, `run()` first returns a fresh result. That stops working when suites contain suites, because each level would have to merge results by hand. The refactoring is to pass the result *in*:

```ts
class TestResult {
  private runCount = 0
  private failures: string[] = []
  testStarted() { this.runCount++ }
  testFailed(name: string) { this.failures.push(name) }
  summary() { return `${this.runCount} run, ${this.failures.length} failed` }
}

// Every Test has: run(result: TestResult): void
it("counts runs and failures across one shared result", () => {
  const result = new TestResult()
  new PassingTest().run(result)
  new FailingTest().run(result)
  expect(result.summary()).toBe("2 run, 1 failed")
})
```

The same shape helps any parser that must report every problem. Here's a CSV row parser that collects errors and keeps going:

```rust
#[derive(Debug, PartialEq)]
pub struct RowError { pub line: usize, pub message: String }

pub fn parse_rows(input: &str, errors: &mut Vec<RowError>) -> Vec<(String, u32)> {
    let mut rows = Vec::new();
    for (i, line) in input.lines().enumerate() {
        match line.split_once(',').map(|(sku, qty)| (sku, qty.trim().parse::<u32>())) {
            Some((sku, Ok(qty))) => rows.push((sku.to_string(), qty)),
            _ => errors.push(RowError { line: i + 1, message: format!("bad row: {line}") }),
        }
    }
    rows
}

#[test]
fn reports_every_bad_line_not_just_the_first() {
    let mut errors = Vec::new();
    let rows = parse_rows("a,1\nbroken\nb,x\nc,3", &mut errors);
    assert_eq!(rows.len(), 2);
    assert_eq!(errors.iter().map(|e| e.line).collect::<Vec<_>>(), vec![2, 3]);
}
```

Rust's standard library uses this pattern constantly. `Display::fmt(&self, f: &mut Formatter)` is a collecting parameter, and so is anything that writes into `&mut impl Write`.

### Proper Use Cases

- Test results, coverage counters, and benchmark statistics gathered across a test tree.
- Form and import validation that should report every problem in one pass.
- Rendering and serialization: writing into a buffer, `Formatter`, or stream instead of concatenating strings.
- Compiler and linter diagnostics, gathered across a whole file.
- Payroll audit trails, where each calculation step appends an explanation line.

### When Not to Use / Pitfalls

- **Hidden mutation.** A collecting parameter is shared mutable state with a narrow scope. If it leaks beyond one call tree, tests get harder to isolate.
- **Concurrency.** Parallel test runners can't share one plain result object. Use per-thread results merged at the end, or a channel.
- **When a return value would do.** For two or three results, returning them and combining with a `reduce` is clearer.

### Modern Practice

Functional programmers make the collector explicit in return types. A `Validation` or `Either` with error accumulation (Effect's `Effect.all` with `{ mode: "validate" }`, or Rust's `Iterator::partition` and `collect::<Result<Vec<_>, _>>()`) returns everything gathered without mutation. The Writer monad is a collecting parameter made pure. Inside test frameworks the pattern is alive: Vitest reporters, JUnit 5 listeners, and libtest's output all receive events and accumulate them. Pick mutation for performance and simplicity in a tight scope, and return values when the results cross module boundaries.

### Related Patterns

- [Composite](#composite): composites pass the collecting parameter down to their children.
- [Log String](06-testing-patterns.md#log-string): a very simple collecting parameter used to test call order.
- [Template Method](#template-method): the template's `run` is where the result gets updated.
- [Add Parameter](09-refactoring.md#add-parameter): the refactoring that introduces it.

## Singleton

> **Intent:** Provide one globally reachable instance of something. In TDD, the right move is almost always to avoid it.
> **Sources:** TDD by Example ch. 30 (where the entry is essentially a warning against global variables); later DI practice.

### Problem

Code needs access to a shared resource, such as configuration, a connection pool, or a tax table, and the quickest route is a global. Symptoms once that global exists:

- Tests pass alone and fail when run together, or in a different order.
- Tests mutate global state in `beforeEach` and restore it in `afterEach`, and sometimes forget.
- `cargo test` fails intermittently because tests run on parallel threads and share a `static`.
- You can't test the 2025 and 2026 tax rules in the same run.

### The Pattern

Beck lists Singleton with a clear message: don't use globals; design so you don't need them. The TDD pattern is really the *refactoring away* from a singleton, toward passing the dependency in.

**Before.** The payroll module reaches for a module-level singleton:

```ts
// taxTables.ts
export const TaxTables = { current: loadTables(2026) }

// payroll.ts
export function netPay(grossCents: number) {
  return grossCents - TaxTables.current.withholding(grossCents)
}

// payroll.test.ts: mutates shared state and leaks it into other tests
it("uses the 2025 rules", () => {
  TaxTables.current = loadTables(2025)
  expect(netPay(500_000)).toBe(412_000)
})
```

**After.** Pass the dependency in. The composition root, typically `main`, creates one instance and hands it down. Production still has exactly one, without anything being global:

```ts
export function makePayroll(tables: TaxTables) {
  return { netPay: (grossCents: number) => grossCents - tables.withholding(grossCents) }
}

it("uses the 2025 rules", () => {
  const payroll = makePayroll(loadTables(2025))
  expect(payroll.netPay(500_000)).toBe(412_000)
})
```

Rust makes the cost of globals obvious. A `static TABLES: OnceLock<TaxTables>` can be set only once per process, and `cargo test` runs tests as threads in one process. Two tests that need different tables simply can't coexist. The fix is the same as in TypeScript:

```rust
pub fn net_pay(gross_cents: i64, tables: &TaxTables) -> i64 {
    gross_cents - tables.withholding(gross_cents)
}

#[test]
fn rules_for_different_years_coexist() {
    let t25 = TaxTables::for_year(2025);
    let t26 = TaxTables::for_year(2026);
    assert_ne!(net_pay(500_000, &t25), net_pay(500_000, &t26));
}
```

### Proper Use Cases

These are cases for *recognizing and removing* a singleton, plus the narrow cases where a process-wide instance is fine:

- Refactoring a global config object into a value passed from `main`.
- Replacing a global database connection with an injected pool or repository, so tests can plug in an in-memory one.
- Replacing `Date.now()` and `Math.random()` calls (hidden singletons) with an injected clock and RNG.
- Acceptable: immutable, stateless, process-wide things such as a compiled regex in a `LazyLock`, a static lookup table, or a logger whose output tests never assert on.
- Acceptable: a single instance created at the composition root and injected everywhere. That's "one instance," not "global access."

### When Not to Use / Pitfalls

- **Any mutable global that tests touch.** This is the core failure. It breaks [Isolated Test](04-test-driven-development-patterns.md#isolated-test) directly.
- **Service locators.** A global registry you look things up in is a singleton under another name. Dependencies stay hidden from the constructor signature.
- **Module-level state in JavaScript.** An ES module is a singleton. Vitest isolates test *files* by default, but tests within one file share that module's state.
- **DI containers as a reflex.** You can avoid singletons with plain parameters. A container is optional and can bring its own hidden globals.

### Modern Practice

The modern consensus matches the book's warning: prefer explicit dependencies. Pass them through constructors or function parameters, wire them once at a composition root, and let tests build their own. In TypeScript that's often a factory function that closes over its dependencies, or Effect's `Context` and `Layer` for capability-style injection. In Rust it's trait-bounded generics or `&dyn Trait` parameters. If you're stuck with a global in legacy code, the minimum fix is a seam: wrap the global behind an interface, inject the interface, and leave the global as the default until callers migrate. Beck's later [Test Desiderata](11-beyond-the-book.md) puts "isolated" and "deterministic" near the top of the list, and singletons damage both.

### Related Patterns

- [Pluggable Object](#pluggable-object): the replacement, where the dependency is plugged in instead of reached for.
- [Isolated Test](04-test-driven-development-patterns.md#isolated-test): the property singletons break.
- [Method Parameter to Constructor Parameter](09-refactoring.md#method-parameter-to-constructor-parameter): a common step when threading an injected dependency.
- [Isolate Change](09-refactoring.md#isolate-change): wrap the global first, then replace it.

## Patterns That Emerge vs Patterns You Impose

The most useful thing in chapter 30 is not any single pattern. It's how the chapter treats patterns: as shapes your code *arrives at*. In Part I, nobody decided up front that Money would need an Imposter. A test asked for `$5 + 10 CHF`, `Money` couldn't represent an unconverted sum, and `Expression` was the smallest abstraction that let the test pass and the duplication go away. In Part II, nobody planned a Composite. The test list said "run multiple tests," and a suite that is itself a test was the cheapest answer.

That's the difference between a pattern that emerges and a pattern you impose. An emergent pattern has a test that needed it and a duplication it removed. You can point to both, and the pattern is exactly as big as that pressure required. An imposed pattern starts from a diagram: "we'll need a strategy here," "let's put a factory in front of this," "the config should be a singleton." It might be right. The problem is that you have no evidence yet, so you can't tell whether you're paying for flexibility you'll use or ceremony you'll maintain.

A few heuristics I trust:

- **Wait for the second occurrence.** A single conditional isn't a Pluggable Object waiting to happen. Two copies of the same conditional are. The second rule of TDD, eliminate duplication, decides when a pattern pays for itself.
- **Let the test describe the protocol before you name it.** Write the test as if `Expression` already existed. If the test reads well, the abstraction is probably right. If you need three lines of setup to explain it, it's probably wrong.
- **Prefer the lightest form your language offers.** A closure before a Command class, a function reference before a reflective Pluggable Selector, `Option` before a Null Object when absence carries meaning, and a parameter before a Singleton. Modern languages have absorbed much of the 1994 catalog into ordinary syntax, and TDD rewards using it.
- **Treat imposed patterns as hypotheses.** Sometimes you know the domain well enough to put a pattern in early: you've built three payment integrations, and a gateway interface is a safe bet. Fine. Write the test that needs it first anyway, and remove the pattern if the tests never put weight on it.
- **Refactor toward patterns, and away from them too.** A pattern that emerged can stop earning its place. If the second `WindowPolicy` gets deleted, inline the interface. Beck's later *Tidy First?* makes this explicit: structure is an investment you make, and reverse, according to what the next behavior change needs.

Experience still matters. Knowing the catalog helps you recognize, partway through a refactoring, that you're halfway to a Composite, so you can take the remaining steps on purpose. The catalog is a vocabulary for naming where the tests are taking you. It shouldn't be a plan for where you think they ought to go.

---
[← Back to Overview](00-overview.md)
