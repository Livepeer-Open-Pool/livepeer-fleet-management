# The TDD Rhythm

Before *Test-Driven Development: By Example* catalogs a single named pattern, it teaches a rhythm: a short loop of failing test, passing code, and cleanup, repeated until the work is done. The preface, the introduction, the running commentary of Part I, and the Mastering TDD chapter keep coming back to the same few ideas, and this file treats them as patterns in their own right. Red Green Refactor is the loop itself. The Two Rules are the constraints that generate it. Clean Code That Works names the goal and the order in which you chase it. Managing Fear explains why the loop is worth the trouble. Step Size describes how you adjust the loop's speed to the terrain. Everything else in the book, from Fake It to the refactorings, is a way of executing one beat of this rhythm well.

**Patterns in this file:**

- [Red Green Refactor](#red-green-refactor)
- [The Two Rules](#the-two-rules)
- [Clean Code That Works](#clean-code-that-works)
- [Managing Fear](#managing-fear)
- [Step Size](#step-size)
- [The Rhythm in One Example](#the-rhythm-in-one-example)

## Red Green Refactor

> **Intent:** Grow software in very short cycles: write a test that fails, make it pass by any means, then remove the duplication you just introduced.
>
> **Sources:** TDD by Example preface, introduction, ch. 1–17 commentary; Canon TDD (2023)

### Problem

You have a feature to build and a blank file. If you design the whole thing first, you will spend an hour without feedback and guess wrong about half of it. If you start typing code, you will not know when you are done, and you will discover your mistakes in a debugger days later. Symptoms of working without a loop: long stretches where nothing runs, "I'll write the tests after", big-bang integrations, and refactoring that never happens because nobody can tell whether it broke anything.

### The Pattern

The book's loop has five beats, which most people compress into three colors:

1. **Quickly add a test.** Write just enough test to express the next small piece of behavior.
2. **Run all the tests and see the new one fail.** This is red. A compile error or a missing type counts. Watching it fail proves the test can fail and that it fails for the reason you expect.
3. **Make a small change.** Do whatever gets the bar green fastest, even if it is embarrassing.
4. **Run all the tests and see them all pass.** This is green. You now have working code and a safety net.
5. **Refactor to remove duplication.** With the bar green, change the structure without changing the behavior, running the tests after each move.

The refactor step is the one people misunderstand. In the book, refactoring means *removing duplication*, and the most important duplication is often not between two pieces of production code but **between the test and the code**. When you fake a result to get green, the expected value now lives in two places: the test and the implementation. Removing that duplication forces you to replace the constant with the computation that produces it, which is how the real implementation emerges.

Here is the very first Money-example cycle, re-implemented in TypeScript.

**Red.** The test refers to a class that does not exist yet:

```ts
import { describe, it, expect } from "vitest";
import { Dollar } from "./money";

describe("Dollar", () => {
  it("multiplies an amount by an integer", () => {
    expect(new Dollar(5).times(2).amount).toBe(10);
  });
});
```

**Green.** The quickest way to pass is to return the answer:

```ts
export class Dollar {
  constructor(readonly amount: number) {}
  times(_multiplier: number): Dollar {
    return new Dollar(10); // sin committed on purpose
  }
}
```

**Refactor.** The `10` in the code duplicates the `10` in the test. Where did it come from? It is `5 * 2`. Replace the constant with the inputs that produce it, one step at a time, until the duplication is gone:

```ts
times(multiplier: number): Dollar {
  return new Dollar(this.amount * multiplier);
}
```

The same end state in Rust:

```rust
#[derive(Debug, PartialEq)]
pub struct Dollar { pub amount: i64 }

impl Dollar {
    pub fn times(&self, multiplier: i64) -> Dollar {
        Dollar { amount: self.amount * multiplier }
    }
}

#[test]
fn multiplies_an_amount_by_an_integer() {
    assert_eq!(Dollar { amount: 5 }.times(2), Dollar { amount: 10 });
}
```

Refactoring covers tests too. When three tests build the same fixture, or a test reaches into a field the code no longer needs to expose, clean it on green as well.

### Proper Use Cases

- Adding a pricing rule ("bulk orders over 50 units get 8% off") to a checkout service where inputs and outputs are crisp.
- Fixing a reported bug: reproduce it as a red test first, so the fix is proven and the bug cannot quietly return.
- Extending a parser with one new construct (quoted fields in a CSV reader) while every existing construct stays covered.
- Ping-pong pairing: one person writes the red test, the other makes it green and refactors, then they swap.
- Building a pure domain module (interest accrual, tax brackets) where each cycle takes two to five minutes.
- Reshaping an internal API: the green bar after each refactoring step tells you the reshaping is behavior-preserving.

### When Not to Use / Pitfalls

- **Skipping red.** A test you never saw fail may be asserting nothing. Mutation testing finds a lot of these after the fact.
- **Staying red for a long time.** If the bar has been red for more than a few minutes, the step was too big. Revert and take a smaller one.
- **Skipping refactor.** Teams that loop red-green, red-green accumulate exactly the mess TDD was meant to prevent. Canon TDD lists not refactoring as a common mistake, and so is the opposite: refactoring further than the current tests justify, or abstracting too soon.
- **Refactoring while red.** Change behavior or change structure, never both at once. *Tidy First?* turns this into a commit discipline: structural changes and behavioral changes go in separate commits.
- **Treating duplication removal as the only design force.** The 2002 book leans heavily on it. Modern practice is warier, because a premature abstraction is often more expensive than a little repetition. The rule of three is a reasonable default.
- **Exploratory spikes and visual layout** rarely benefit from the loop. Spike, learn, throw the spike away, then drive the real thing.

### Modern Practice

Watch mode closes the loop for you: `vitest --watch`, `cargo watch -x test` or `bacon`, `pytest-watch`, and IDE runners for JUnit 5 re-run affected tests on save, so a cycle can take seconds. cargo-nextest makes large Rust suites fast enough to run on every change. Many teams commit on every green, which makes "revert to the last green" a one-keystroke recovery; TCR (test && commit || revert, 2018) takes this to its extreme by discarding any change that does not pass. Canon TDD (2023) restates the loop with one important addition at the front: keep a test list, and turn exactly one item into a runnable test per cycle. It also makes refactoring explicitly optional per cycle rather than mandatory, as long as you do it before the mess compounds.

### Related Patterns

- [The Two Rules](#the-two-rules): the rules that, applied together, produce this loop.
- [Test List](04-test-driven-development-patterns.md#test-list): where the next red test comes from.
- [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): the quickest route to green, and the setup for refactoring out test-code duplication.
- [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate): a second example that forces the generalization when duplication alone does not.
- [Reconcile Differences](09-refactoring.md#reconcile-differences): the refactoring move most often used in the third beat.
- [Do Over](05-red-bar-patterns.md#do-over): what to do when a cycle has gone sideways.

## The Two Rules

> **Intent:** Constrain your work with two simple rules (write new code only when an automated test has failed, and eliminate duplication) and let the process and the design follow from them.
>
> **Sources:** TDD by Example preface; Canon TDD (2023)

### Problem

"Test-driven" can mean anything from "we have some tests" to an elaborate ceremony. Without a crisp definition, teams drift: tests get written after the code, or only for the easy parts, and duplication piles up because nothing forces anyone to look for it. You need a definition small enough to remember and strict enough to change behavior.

### The Pattern

Beck reduces TDD to two rules:

1. **Write new code only if an automated test has failed.** No production code without a failing test that demands it.
2. **Eliminate duplication.** Between production code paths, between tests, and between tests and code.

These rules look modest, but the book draws several consequences from them. You design organically, with running code giving feedback between decisions. You write your own tests, because you cannot wait for someone else to write them several times an hour. Your environment has to respond quickly to small changes, or the rules become unbearable. And your design has to consist of many cohesive, loosely coupled pieces, because only those are easy to test in isolation. The rules also imply the order of work: red (rule 1 demands a failing test), green (write the code that rule 1 now permits), refactor (rule 2).

Rule 1 in action, on a payroll calculator. Overtime is not supported yet, so the new behavior starts as a failing test:

```ts
import { it, expect } from "vitest";
import { grossPay } from "./payroll";

it("pays time-and-a-half for hours beyond 40", () => {
  expect(grossPay({ hours: 45, rate: 20 })).toBe(40 * 20 + 5 * 20 * 1.5);
});
```

Only now are you allowed to write the overtime branch. Rule 2 then looks at the result. Suppose the green code reads:

```ts
export function grossPay({ hours, rate }: { hours: number; rate: number }) {
  if (hours <= 40) return hours * rate;
  return 40 * rate + (hours - 40) * rate * 1.5;
}
```

The `40` appears three times and `rate` multiplication twice. Remove it:

```ts
const STANDARD_WEEK = 40;
const OVERTIME_MULTIPLIER = 1.5;

export function grossPay({ hours, rate }: { hours: number; rate: number }) {
  const regular = Math.min(hours, STANDARD_WEEK);
  const overtime = Math.max(hours - STANDARD_WEEK, 0);
  return rate * (regular + overtime * OVERTIME_MULTIPLIER);
}
```

The same rule-2 result in Rust:

```rust
const STANDARD_WEEK: f64 = 40.0;
const OVERTIME_MULTIPLIER: f64 = 1.5;

pub fn gross_pay(hours: f64, rate: f64) -> f64 {
    let regular = hours.min(STANDARD_WEEK);
    let overtime = (hours - STANDARD_WEEK).max(0.0);
    rate * (regular + overtime * OVERTIME_MULTIPLIER)
}

#[test]
fn pays_time_and_a_half_beyond_forty_hours() {
    assert_eq!(gross_pay(45.0, 20.0), 40.0 * 20.0 + 5.0 * 20.0 * 1.5);
}
```

### Proper Use Cases

- Onboarding a team to TDD: two rules are easier to coach and audit in review than a page of guidelines.
- A code review question: "Which failing test asked for this branch?" catches speculative code.
- Bug triage: rule 1 says the fix starts with a test that fails because of the bug.
- Spotting design pressure: if rule 1 is painful because the code is hard to test, rule 2's cohesion-and-coupling consequence is telling you to split something.
- Cleaning up after a feature lands: rule 2 gives a concrete target ("where is the same knowledge expressed twice?") instead of a vague "tidy up".

### When Not to Use / Pitfalls

- **Rule 1 applied to everything.** Configuration files, generated code, framework wiring, and one-line delegations often do not earn a dedicated failing test. Beck himself has long said he tests what he is not confident about, not every line.
- **"Automated test" read as "unit test".** The rule does not prescribe granularity. A failing integration or acceptance test can also be the trigger.
- **Rule 2 applied too eagerly in tests.** Tests are documentation. Collapsing every repeated setup into helpers can make each test unreadable on its own. Prefer readable tests with a little repetition over clever, DRY ones.
- **Rule 2 applied to coincidental similarity.** Two pieces of code that look alike but change for different reasons are not duplication. Merging them couples things that should evolve separately.

### Modern Practice

The two rules survive almost unchanged in Canon TDD, which adds the test list and the "exactly one test at a time" discipline around them. Linters and static analysis (jscpd, clippy's similar-name lints, Sonar duplication reports) find textual duplication, but the duplication rule 2 cares about most is duplicated *knowledge*, which tools cannot see. Coverage gates in CI are a weak proxy for rule 1. Mutation testing with Stryker or cargo-mutants is a stronger one, because it reveals code that no failing test ever demanded.

### Related Patterns

- [Red Green Refactor](#red-green-refactor): the loop the two rules generate.
- [Test First](04-test-driven-development-patterns.md#test-first): rule 1 stated as a pattern.
- [Isolated Test](04-test-driven-development-patterns.md#isolated-test): the cohesion and low coupling the rules demand show up first in the tests.
- [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): deliberately creates test-code duplication so rule 2 can drive the real implementation.
- [Clean Code That Works](#clean-code-that-works): the goal the two rules serve.

## Clean Code That Works

> **Intent:** Aim for code that is both correct and clean, and get there by solving "works" first and "clean" second rather than both at once.
>
> **Sources:** TDD by Example preface, introduction, ch. 1–17 commentary

### Problem

Clean code that works, a phrase Beck credits to Ron Jeffries, is the goal of TDD. It is also out of reach most of the time if you try to hit both halves at once. You stare at a problem, imagine an elegant design, and then spend the afternoon discovering that the elegant design does not handle the third case. Or you hack until it works and never come back. Symptoms: long design discussions with no running code, beautiful abstractions with failing edge cases, and "temporary" hacks that are three years old.

### The Pattern

Split the goal in two and do the halves in a fixed order:

1. **Make it work.** Get the bar green with whatever code is fastest. Copy and paste, hard-code constants, add special cases. The book calls these sins and commits them deliberately.
2. **Make it right.** Now that you have a green bar and a test that pins the behavior, clean the code: remove duplication, name things, extract concepts.

This is the reverse of architecture-driven development, which tries to solve "clean" first and then struggles to make the clean design work. Solving "works" first means that when you design, you are designing something real, with running examples in front of you.

The Money example's most famous sin is copying all of `Dollar` to make `Franc` work. Here is the same move on a shopping cart. The member discount already exists. A bulk discount is needed, and the fastest way to green is a copy:

```ts
export function memberDiscount(subtotal: number): number {
  return subtotal >= 100 ? subtotal * 0.1 : 0;
}

export function bulkDiscount(subtotal: number): number {
  return subtotal >= 500 ? subtotal * 0.15 : 0; // pasted, then tweaked
}
```

Both tests pass. It works. Now make it right: the two functions are the same idea with different thresholds and rates.

```ts
type DiscountRule = { threshold: number; rate: number };

export const MEMBER: DiscountRule = { threshold: 100, rate: 0.1 };
export const BULK: DiscountRule = { threshold: 500, rate: 0.15 };

export function discount(rule: DiscountRule, subtotal: number): number {
  return subtotal >= rule.threshold ? subtotal * rule.rate : 0;
}
```

In Rust, the "right" version is a small value type:

```rust
pub struct DiscountRule { pub threshold: f64, pub rate: f64 }

impl DiscountRule {
    pub fn apply(&self, subtotal: f64) -> f64 {
        if subtotal >= self.threshold { subtotal * self.rate } else { 0.0 }
    }
}

#[test]
fn bulk_discount_applies_at_threshold() {
    let bulk = DiscountRule { threshold: 500.0, rate: 0.15 };
    assert_eq!(bulk.apply(500.0), 500.0 * 0.15);
}
```

The ordering is often extended to "make it work, make it right, make it fast", a maxim widely attributed to Beck. Performance comes last, because only then do you know what the code actually does and can measure it.

### Proper Use Cases

- A new integration with an unfamiliar third-party API: get one call working end to end, then shape the adapter.
- A complex calculation (amortization schedule, tax withholding) where a correct but ugly first version gives you a reference to refactor against.
- Duplicating a class to support a second variant (a second payment provider, a second currency), then extracting the common parent once both are green.
- Spiking a performance-sensitive algorithm: correct first, profile, then optimize under test.
- Legacy code: make the change work behind a characterization test, then improve the surrounding structure.

### When Not to Use / Pitfalls

- **Stopping at "works".** The sins are only acceptable because the next step removes them. A team that never returns to "make it right" is just hacking with extra steps.
- **Sinning too far.** Hard-coding a constant is cheap to undo. Copying a whole module and diverging it for a week is not.
- **Ignoring known architectural constraints.** Some decisions (data residency, a public API's shape, a security boundary) are expensive to change later and deserve thought before the first test. "Works first" applies inside those constraints, not instead of them.
- **Speed as an afterthought for latency-critical code.** Where performance is a requirement, write a test or benchmark for it early.

### Modern Practice

*Tidy First?* (2023) refines the "make it right" half: it distinguishes small structural tidyings from behavior changes and asks whether to tidy before a change (to make the change easy), after it, later, or never, based on cost. Property-based testing (fast-check, proptest, Hypothesis) is a strong ally in the "right" phase: once a crude implementation works, a property such as "discount never exceeds subtotal" checks the cleaned-up version across thousands of inputs. Benchmarks with Vitest's `bench`, criterion, or JMH make "make it fast" a measured step instead of a guess.

### Related Patterns

- [Red Green Refactor](#red-green-refactor): green is "works", refactor is "clean".
- [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): the most common sin committed in the "works" phase.
- [Reconcile Differences](09-refactoring.md#reconcile-differences): how the copied `Franc` (or `bulkDiscount`) is folded back into shared code.
- [Value Object](08-design-patterns.md#value-object): a frequent destination when "right" emerges from "works".
- [The Money Example](02-the-money-example.md): the extended demonstration of working first and cleaning second.

## Managing Fear

> **Intent:** Use a growing suite of fast automated tests as a feedback loop that turns fear about changing code into the confidence to change it.
>
> **Sources:** TDD by Example preface, ch. 32, Appendix I (Influence Diagrams); "Is TDD Dead?" (2014)

### Problem

Programming under uncertainty is frightening, and fear changes behavior in predictable ways. You become tentative and stop making the changes the code needs. You communicate less. You avoid feedback because feedback might be bad news. You get irritable. In a codebase, fear looks like modules nobody touches, refactorings deferred "until after the release", manual smoke tests before every deploy, and a growing list of "don't change this, it works".

### The Pattern

Beck presents TDD explicitly as a way of managing fear during programming. Not eliminating it: some fear is useful information. Managing it.

The mechanism is feedback. Each test is a small, concrete question with an immediate answer. When you are uncertain, you ask more questions and take smaller steps. When the answers come back green, uncertainty shrinks and so does the fear. The book uses the image of hauling a heavy bucket up a well: with a light bucket you can crank freely, but a heavy one needs a ratchet so you can rest without losing ground. Passing tests are the ratchet teeth. The heavier the problem, the closer together you want them.

The appendix on influence diagrams shows why this matters. Stress reduces testing; less testing lets more errors through; more errors increase stress. That is a reinforcing loop, and it spirals the wrong way. Automated tests reverse it: more testing reduces errors, fewer errors reduce stress, and lower stress makes it easier to keep testing.

In practice, the most useful move is to **write a test for the thing you are afraid of**. Suppose you are anxious about a token-bucket rate limiter at the exact moment the window rolls over. Do not stare at the code. Pin the clock and ask:

```ts
import { it, expect } from "vitest";
import { RateLimiter } from "./rate-limiter";

it("grants a fresh allowance exactly when the window rolls over", () => {
  let now = 0;
  const limiter = new RateLimiter({ limit: 2, windowMs: 1000, clock: () => now });

  expect(limiter.tryAcquire()).toBe(true);
  expect(limiter.tryAcquire()).toBe(true);
  expect(limiter.tryAcquire()).toBe(false);

  now = 1000;
  expect(limiter.tryAcquire()).toBe(true);
});
```

The Rust version uses the same injected-clock idea:

```rust
#[test]
fn grants_fresh_allowance_at_window_rollover() {
    let now = std::cell::Cell::new(0u64);
    let mut limiter = RateLimiter::new(2, 1000, || now.get());

    assert!(limiter.try_acquire());
    assert!(limiter.try_acquire());
    assert!(!limiter.try_acquire());

    now.set(1000);
    assert!(limiter.try_acquire());
}
```

Either the test passes and the fear goes away, or it fails and you have found the bug cheaply. Both outcomes beat worrying.

### Proper Use Cases

- Before refactoring a module nobody has touched in a year: write tests around its current behavior until changing it feels routine.
- Off-by-one and boundary anxieties: window rollovers, month-end billing, leap days, the 40th hour of overtime.
- Late-night production fixes, where stress is highest and the influence-diagram spiral is strongest.
- Concurrency or ordering worries that you can make deterministic with an injected clock or scheduler.
- A junior engineer afraid to touch shared code: a reliable suite gives them permission to experiment.
- Upgrading a major dependency: a green suite before and after is the cheapest evidence the upgrade is safe.

### When Not to Use / Pitfalls

- **Tests that cause fear instead of curing it.** Flaky, slow, or brittle suites make every change scarier. A test that fails randomly is worse than no test, because it teaches people to ignore red.
- **False confidence.** Green only means the questions you asked have the answers you expected. Tests that mock everything can pass while production fails.
- **Testing what you are not afraid of.** In the 2014 "Is TDD Dead?" conversations, Beck described adjusting how much he tests to how confident he is. A trivial getter does not need a test to be trusted.
- **Fear as a reason never to delete tests.** Tests that pin implementation details make refactoring scarier, not safer. Replace them with behavioral tests.

### Modern Practice

Fast feedback is the whole point, so speed is a first-class concern: Vitest's watch mode, cargo-nextest, and test impact analysis in CI keep the loop short. Flaky-test quarantines and retry dashboards exist because unreliable tests destroy the confidence this pattern depends on. Mutation testing (Stryker, cargo-mutants, PIT) tells you whether your confidence is justified, by checking that the suite would actually notice a broken implementation. Beck's Test Desiderata (2019) names "inspiring" as a property: a passing suite should give you confidence. That is this pattern restated as a property of tests.

### Related Patterns

- [Step Size](#step-size): when fear rises, shorten your steps.
- [Regression Test](05-red-bar-patterns.md#regression-test): captures a past failure so you never have to fear it again.
- [Break](05-red-bar-patterns.md#break): fatigue amplifies fear; sometimes the right move is to walk away.
- [Clean Check-in](06-testing-patterns.md#clean-check-in): leaving the suite green so the next session starts confident.
- [Mastering TDD](10-mastering-tdd.md): the Q&A chapter returns to fear, confidence, and how much to test.

## Step Size

> **Intent:** Vary the size of your steps with your confidence: tiny steps when the way is unclear, bigger steps when it is obvious, and shift down the moment you are surprised.
>
> **Sources:** TDD by Example ch. 1–17 commentary, ch. 28, ch. 32, Appendix II (Fibonacci); Canon TDD (2023)

### Problem

Readers of the Money example often conclude that TDD means absurdly small steps forever: return a constant, then add a parameter, then multiply. Experienced developers find this tedious and abandon TDD. Others take huge steps, write a hundred lines between test runs, and end up debugging a red bar for an hour. Neither is the point. The question is how to choose step size moment to moment.

### The Pattern

Beck's answer is a gearbox. On a bicycle, you shift into a low gear for a steep hill and a high gear on the flat. In TDD:

- **Low gear (tiny steps).** Use [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) and [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate). Return a constant, add a second example, generalize. Use this when the design is unclear, the domain is unfamiliar, or you have just been surprised.
- **High gear (larger steps).** Use [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation). Type in the real code because you know what it is. Use this when the solution is clear and you have been green for a while.
- **Shift down on surprise.** If an obvious implementation turns the bar red unexpectedly, that is information: you were going faster than your understanding. Back up and take smaller steps.

The Mastering TDD chapter makes the key claim: the skill is not tiny steps; it is being *able* to take tiny steps when you need them. Most of the time, experienced practitioners run in a middle gear.

The Fibonacci appendix shows both gears on one problem. Low gear in TypeScript:

```ts
it("fib(0) is 0", () => expect(fib(0)).toBe(0));
// green: const fib = (_n: number) => 0;

it("fib(1) is 1", () => expect(fib(1)).toBe(1));
// green: const fib = (n: number) => (n === 0 ? 0 : 1);

it("fib(2) is 1 and fib(3) is 2", () => {
  expect(fib(2)).toBe(1);
  expect(fib(3)).toBe(2);
});
// green, after triangulating toward the recurrence:
export const fib = (n: number): number => (n <= 1 ? n : fib(n - 1) + fib(n - 2));
```

High gear in Rust, when you already know the answer, is one test and one implementation:

```rust
pub fn fib(n: u32) -> u64 {
    let (mut a, mut b) = (0u64, 1u64);
    for _ in 0..n { (a, b) = (b, a + b); }
    a
}

#[test]
fn fibonacci_sequence() {
    let got: Vec<u64> = (0..8).map(fib).collect();
    assert_eq!(got, vec![0, 1, 1, 2, 3, 5, 8, 13]);
}
```

Both are legitimate. What matters is matching the gear to your confidence and noticing when the road changes.

### Proper Use Cases

- **Tiny steps:** implementing a parser for a format you only half understand (an ISO 8601 duration, a quirky CSV dialect).
- **Tiny steps:** concurrency, money rounding, and time-zone logic, where intuition is unreliable.
- **Large steps:** mapping a DTO to a domain object, or a straightforward CRUD handler you have written fifty times.
- **Downshift:** an obvious implementation of a discount rule fails on the third test; switch to Fake It and Triangulate for that rule.
- **Upshift:** after five Fake It cycles all generalized the way you expected, write the next one directly.
- **Teaching or pairing:** smaller steps make your reasoning visible to the person next to you, even when you could go faster alone.

### When Not to Use / Pitfalls

- **Permanent low gear.** Faking every result long after the pattern is obvious is ceremony, and it is what makes people quit TDD. The book's tiny steps were a demonstration of capability, not a prescription.
- **Permanent high gear.** If the bar is often red for more than a few minutes, your steps are too big. Revert to the last green and go smaller.
- **Confusing test size with step size.** A large step is a large change to code between green bars. A test can be short and still demand a large step.
- **Several list items at once.** Canon TDD calls out converting the whole test list into tests before making any pass. That is not a big step; it is many steps without feedback.

### Modern Practice

TCR makes step size self-correcting: if a change does not pass, it is reverted, so you quickly learn to take steps small enough to succeed. Frequent commits on green (or `git stash` checkpoints) make downshifting cheap. Property-based tests often let you upshift safely: instead of triangulating through example after example, state the property (for example, "fib(n) equals fib(n-1) + fib(n-2) for n ≥ 2") and let fast-check or proptest generate cases. AI coding assistants tend to take very large steps by default; asking for one test and its minimal implementation at a time is the same gear-shifting discipline applied to a tool.

### Related Patterns

- [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): the lowest gear.
- [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate): the gear for when you cannot yet see the generalization.
- [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation): the high gear.
- [One Step Test](05-red-bar-patterns.md#one-step-test): choosing the next test so the step it demands is the right size.
- [Do Over](05-red-bar-patterns.md#do-over): the recovery when a step turns out to be far too big.
- [Managing Fear](#managing-fear): fear is the signal that tells you to downshift.

## The Rhythm in One Example

A string calculator in TypeScript shows the whole loop. The function takes a string of numbers and returns their sum. Start with the test list:

- empty string returns 0
- a single number returns itself
- two comma-separated numbers return their sum
- any count of numbers
- newlines also separate numbers
- negative numbers throw, naming every negative

**Cycle 1: empty string.** Red:

```ts
import { describe, it, expect } from "vitest";
import { add } from "./calculator";

describe("add", () => {
  it("returns 0 for an empty string", () => {
    expect(add("")).toBe(0);
  });
});
```

Green with the smallest possible code:

```ts
export function add(_input: string): number {
  return 0;
}
```

Refactor: nothing to remove yet.

**Cycle 2: a single number.** Red:

```ts
it("returns a single number unchanged", () => {
  expect(add("7")).toBe(7);
});
```

Green:

```ts
export function add(input: string): number {
  if (input === "") return 0;
  return Number(input);
}
```

Refactor: still small. Leave it.

**Cycle 3: two numbers.** Red:

```ts
it("sums two comma-separated numbers", () => {
  expect(add("2,3")).toBe(2 + 3);
});
```

The generalization is obvious now, so shift into a higher gear:

```ts
export function add(input: string): number {
  if (input === "") return 0;
  return input.split(",").map(Number).reduce((sum, n) => sum + n, 0);
}
```

Refactor: is the empty-string special case still needed? `"".split(",")` yields `[""]`, and `Number("")` is `0`, so the general path already handles it. Delete the guard and run the tests. Still green. One special case removed.

**Cycle 4: any count.** Write the test:

```ts
it("sums any number of values", () => {
  expect(add("1,2,3,4")).toBe(10);
});
```

It passes immediately. The test did not drive any code, but it documents a requirement and protects it. Keep it, and cross the item off the list.

**Cycle 5: newlines.** Red:

```ts
it("accepts newlines as separators", () => {
  expect(add("1\n2,3")).toBe(6);
});
```

Green by widening the split:

```ts
export function add(input: string): number {
  return input.split(/[,\n]/).map(Number).reduce((sum, n) => sum + n, 0);
}
```

Refactor: the parsing and the summing are two ideas in one line. Name them:

```ts
const SEPARATORS = /[,\n]/;

function parseNumbers(input: string): number[] {
  return input.split(SEPARATORS).map(Number);
}

export function add(input: string): number {
  return parseNumbers(input).reduce((sum, n) => sum + n, 0);
}
```

**Cycle 6: negatives.** Red, with an assertion that pins the message:

```ts
it("rejects negatives and lists all of them", () => {
  expect(() => add("1,-2,3,-4")).toThrow("negatives not allowed: -2, -4");
});
```

Green:

```ts
export function add(input: string): number {
  const numbers = parseNumbers(input);
  const negatives = numbers.filter((n) => n < 0);
  if (negatives.length > 0) {
    throw new Error(`negatives not allowed: ${negatives.join(", ")}`);
  }
  return numbers.reduce((sum, n) => sum + n, 0);
}
```

Refactor: `add` now validates and sums. Extracting a `rejectNegatives(numbers)` helper is reasonable, but with one rule it is optional. Canon TDD would call this cycle done either way. The test list is empty, the bar is green, and every line of `add` exists because a failing test asked for it.

Notice the variation in gear. Cycles 1 and 2 were tiny. Cycle 3 jumped straight to the general solution because it was obvious, and its refactor removed the special case that cycle 2 had introduced. Cycle 4 needed no code at all. That is the rhythm: steady, but never mechanical.

---

[← Back to Overview](00-overview.md)
