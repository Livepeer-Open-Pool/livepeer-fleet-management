# Green Bar and xUnit Patterns

Once you have a red bar, the only thing that matters is getting back to green, and how you get there is the most tactical decision in TDD. Chapter 28 names Beck's three ways to reach green (Fake It, Triangulate, Obvious Implementation), plus One to Many, a technique for growing an operation from one object to a collection. These are gears: you shift between them as your confidence rises and falls, and that shifting is what makes TDD feel smooth and keeps it from feeling ceremonial. Chapter 29 then turns to the framework underneath the rhythm, the xUnit vocabulary of assertions, fixtures, teardown, test methods, exception tests, and suites, that every modern runner from Vitest to `cargo test` still speaks. Read the first half to learn how to move. Read the second half to learn what you are standing on while you move.

**Patterns in this file:**

- [Fake It](#fake-it): return a constant, then turn it into the real thing one variable at a time
- [Triangulate](#triangulate): generalize only when two or more examples force you to
- [Obvious Implementation](#obvious-implementation): when you know the answer, type it
- [One to Many](#one-to-many): get it working for one object, then for a collection
- [Assertion](#assertion): let the computer judge, with boolean checks on behavior
- [Fixture](#fixture): build the common objects a group of tests needs
- [External Fixture](#external-fixture): release external resources reliably
- [Test Method](#test-method): one method (or `it` block) per test case, named as a claim
- [Exception Test](#exception-test): assert that the expected failure happens
- [All Tests](#all-tests): run everything, easily and often

Also in this file: [Worked Example: Three Roads to the Same Green](#worked-example-three-roads-to-the-same-green) and [Choosing a Green Bar Strategy](#choosing-a-green-bar-strategy).

---

## Fake It

> **Intent:** Get to green as fast as possible by returning a constant, then replace the constant with real expressions, step by step, until the duplication between test and code is gone.
> **Sources:** TDD by Example ch. 1, 28; xUnit example ch. 18–24; Canon TDD (2023)

### Problem

You have just written a failing test. You can see roughly what the implementation will look like, but not all of it. Maybe it involves an abstraction you have not named yet, or two concerns tangled together. The symptoms are familiar: you stare at the red bar for minutes, you start sketching a class hierarchy, you open three other files "just to check," and twenty minutes later the bar is still red and you have half-written code in four places. Red time is risky time. Every minute spent there is a minute in which you have no feedback and an expanding pile of unverified changes.

### The Pattern

Make the test pass in the most direct way available, usually by returning exactly the value the test expects. Then refactor. That refactoring is not cosmetic: the constant in the code *duplicates* data in the test, and the second of Beck's [Two Rules](01-the-tdd-rhythm.md#the-two-rules) says to eliminate duplication. Removing it means replacing the constant with the expression that produces it, then replacing the literals in that expression with variables. When the duplication is gone, the fake has become real.

Beck gives two reasons it works. The first is psychological: a green bar is a different place to work from. You are refactoring known-good code instead of debugging unknown code, and you can proceed with confidence. The second is scope control: faking lets you solve one problem at a time, so the next test is not muddled by an implementation you have not finished deciding on.

This is how the book starts. In the Money example, the first `times` test passes by returning a hard-coded amount; in the xUnit example, the first result summary is a literal string. Here is the same move in our code:

**Red**

```ts
import { describe, it, expect } from "vitest";
import { Dollar } from "./money";

describe("Dollar", () => {
  it("multiplies its amount", () => {
    const five = new Dollar(5);
    expect(five.times(2).amount).toBe(10);
  });
});
```

**Green, by faking**

```ts
export class Dollar {
  constructor(readonly amount: number) {}
  times(multiplier: number): Dollar {
    return new Dollar(10); // a lie, and we both know it
  }
}
```

**Refactor, removing duplication one step at a time**

```ts
// Step 1: the 10 in the code is really the 5 and the 2 from the test
return new Dollar(5 * 2);
// Step 2: the 5 is our own amount
return new Dollar(this.amount * 2);
// Step 3: the 2 is the argument
return new Dollar(this.amount * multiplier);
```

Run the tests after each step. Each one is boring, and that is the point: if the bar goes red, you know exactly which keystroke did it.

The Rust version follows the same arc:

```rust
#[derive(Debug, PartialEq)]
pub struct Dollar { pub amount: i64 }

impl Dollar {
    pub fn times(&self, multiplier: i64) -> Dollar {
        // green:      Dollar { amount: 10 }
        // refactor 1: Dollar { amount: 5 * 2 }
        // refactor 2: Dollar { amount: self.amount * 2 }
        Dollar { amount: self.amount * multiplier } // refactor 3
    }
}

#[test]
fn multiplies_its_amount() {
    assert_eq!(Dollar { amount: 5 }.times(2), Dollar { amount: 10 });
}
```

The key discipline is that **the fake does not survive the refactor step**. A constant left in place after the bar turns green is not Fake It. It is a bug with a passing test.

### Proper Use Cases

- **A formatter whose output shape you have not decided.** For `formatInvoiceLine(item)`, return the exact expected string first. Then introduce the template piece by piece (quantity, padding, price) while the bar stays green.
- **A summary or report string,** like the xUnit example's run count. Return `"1 run, 0 failed"`, then replace each number with a counter once the counter exists.
- **An algorithm you only half-see,** such as a tax bracket calculation or a token-bucket refill formula. Fake the first expected number, then write it as arithmetic over the test's inputs. The structure of the formula often reveals itself as you "explain" the constant.
- **Wiring a new endpoint or CLI command end to end.** Have the handler return a canned response so the routing, serialization, and status code are proven before any domain logic exists. That puts the walking skeleton on green before you go deep.
- **Recovering from a surprising red bar** while using [Obvious Implementation](#obvious-implementation). Back out, fake it, and rebuild in smaller steps.
- **A test you wrote to pin down an interface,** not behavior. Faking lets you settle names and types before committing to an algorithm.

### When Not to Use / Pitfalls

- **Leaving the fake in.** The most common failure. The test list moves on, the constant stays, and production returns `10` for every multiplication. Treat "remove the duplication" as part of the cycle, not an optional extra.
- **Faking when the real thing is one line.** If you can type `a + b` with total confidence, faking it is theater. Beck himself shifts to [Obvious Implementation](#obvious-implementation) when the answer is plain.
- **Faking side effects.** Returning a constant is cheap and local; faking a database write by doing nothing can make an integration test pass for the wrong reason. Fake values, not effects.
- **Faking across a commit boundary.** On a team, a pushed fake becomes someone else's surprise. Keep fakes inside a single red-green-refactor loop, and keep [Clean Check-in](06-testing-patterns.md#clean-check-in) honest.
- **Critics' objection: "this is silly."** For trivial code, it can be. The technique pays off in proportion to the uncertainty you face. Modern practice treats it as a gear to reach for, not a ritual to perform on every test.

### Modern Practice

Fake It is alive and well. What has changed is the safety net around it. **Mutation testing** (Stryker for TypeScript, cargo-mutants for Rust) is the natural enemy of a forgotten fake: if a constant survives because no test distinguishes it from the real expression, the surviving mutant tells you. **Property-based testing** (fast-check, proptest) is the opposite of faking. A property like "`times(n).amount === amount * n` for all integers" cannot be satisfied by a constant, so properties are a good way to force the fake out once the example-based tests have shaped the code.

Beck's 2023 "Canon TDD" describes the loop as: pick one item from the test list, make it a runnable test, make it pass, optionally refactor. Fake It is a way to do the "make it pass" step with minimum risk. Canon TDD also warns against mixing refactoring into the step that makes the test pass, and Fake It enforces that separation: you can't refactor a constant until you have a green bar to refactor from. TCR ("test && commit || revert," 2018) makes the case even more sharply. When any red bar reverts your work, tiny faked steps stop being a stylistic choice and become a survival strategy.

### Related Patterns

- [Triangulate](#triangulate): the alternative way to drive a fake toward generality, using a second example instead of refactoring.
- [Obvious Implementation](#obvious-implementation): the higher gear you shift into when faking feels like busywork.
- [The Two Rules](01-the-tdd-rhythm.md#the-two-rules): "eliminate duplication" is what turns a fake into the real thing.
- [Step Size](01-the-tdd-rhythm.md#step-size): Fake It is the lowest gear.
- [Reconcile Differences](09-refactoring.md#reconcile-differences): replacing a constant with an expression is a tiny reconciliation of two pieces of "the same" logic.
- [The Money Example](02-the-money-example.md): the book's opening chapters are an extended demonstration.

---

## Triangulate

> **Intent:** Generalize code only when two or more examples demand it, so that the abstraction is chosen by evidence and not by guesswork.
> **Sources:** TDD by Example ch. 3, 28; Appendix II (Fibonacci)

### Problem

You have a passing test and a fake (or a narrow) implementation. You suspect a general rule, but you are not sure which one. Is shipping cost proportional to weight, or stepped by bracket? Is the discount a percentage or a fixed amount with a cap? If you guess and generalize now, you may build the wrong abstraction and then defend it. If you do not generalize, the fake stays. You need a way to let the problem tell you its shape.

### The Pattern

Navigators fix a position by taking bearings on two or more landmarks. Triangulation applies that to code: add a second example that the current implementation cannot satisfy, and let the conflict force the abstraction.

1. You have one test and a constant implementation.
2. Write a second test with different inputs and a different expected output.
3. The constant fails. Now, and only now, write the general expression.
4. Optionally, delete one of the tests if it adds nothing once the abstraction is in place.

In the Money example, Beck triangulates on `equals`. One test checks that two fives are equal, so `return true` passes. A second assertion, that five is not equal to six, kills the fake and forces a real comparison.

```ts
describe("Dollar equality", () => {
  it("treats equal amounts as equal", () => {
    expect(new Dollar(5).equals(new Dollar(5))).toBe(true);
  });
  it("treats different amounts as unequal", () => {
    // the second bearing: `return true` can no longer pass
    expect(new Dollar(5).equals(new Dollar(6))).toBe(false);
  });
});
```

```ts
// after the first test:   equals(other: Dollar) { return true; }
// after the second test:
equals(other: Dollar): boolean {
  return this.amount === other.amount;
}
```

The Rust equivalent, where `PartialEq` is usually derived, shows the same shape on a function you would actually write by hand:

```rust
pub fn shipping_cents(weight_grams: u32) -> u32 {
    // first test only (500 g -> 700): `700`
    // second test (1500 g -> 1100) forces the general form:
    500 + weight_grams.div_ceil(500) * 200
}

#[test]
fn half_kilo_costs_seven_dollars() { assert_eq!(shipping_cents(500), 700); }

#[test]
fn one_and_a_half_kilos_costs_eleven_dollars() { assert_eq!(shipping_cents(1500), 1100); }
```

Here two data points could fit several formulas. That is a reason for a third bearing (say, 501 g, which pins down the rounding direction), not a reason to guess.

Beck is candid about how often he uses this. He says he triangulates only when he is really unsure of the right abstraction; the rest of the time he relies on Fake It or Obvious Implementation. Triangulation is the slowest of the three roads, and he treats it as the tool for genuine fog, not for every test.

### Proper Use Cases

- **Pricing rules with unclear structure.** Bulk discounts, tiered shipping, or surcharge caps where the business stakeholder gave you examples rather than a formula. Turn each example into a test and let the formula emerge.
- **Boundary-heavy logic.** A rate limiter that allows N requests per window: triangulate on "first request allowed," "Nth allowed," "N+1th rejected," "first request of next window allowed." Each bearing pins a different edge.
- **Parsing edge cases.** A CSV field parser: a plain field, a quoted field, a quoted field containing a comma, and an escaped quote. Each example rules out a simpler, wrong parser.
- **Reverse-engineering legacy behavior.** When you replace an old payroll routine, characterization tests built from real historical inputs triangulate the rule the old code actually implemented, quirks included.
- **When you notice you are guessing.** If you can't explain why the general form is right, you don't know it yet. Add a bearing.
- **Teaching or pairing with someone new to TDD.** Triangulation makes the logic of test-driven abstraction visible in a way the faster gears do not.

### When Not to Use / Pitfalls

- **Triangulating the obvious.** Writing three tests to discover that `add(a, b)` returns `a + b` is a waste of everyone's time. Beck agrees, which is why he rarely triangulates.
- **Redundant tests left behind.** After the abstraction exists, several triangulating tests may check the same equivalence class. Keep the ones that document distinct behavior and delete the rest; they slow the suite and cost upkeep without improving coverage.
- **Mistaking two points for a proof.** Two examples fit infinitely many curves. Triangulation reduces guessing; it does not eliminate it. Pick bearings that sit on different sides of the boundaries you care about.
- **Using triangulation as an excuse to avoid thinking.** The examples guide design; they don't replace it. If a domain expert can tell you the rule, ask them.
- **Modern disagreement:** some practitioners (following the "Transformation Priority Premise" line of thought) argue for a strict sequence of small generalizations driven by each new test. Others find that heavy triangulation produces brittle, example-shaped code. The pragmatic middle is Beck's own: triangulate when uncertain, move faster when not.

### Modern Practice

**Property-based testing is triangulation at scale.** Instead of choosing two or three bearings by hand, you state the rule as a property and let fast-check or proptest generate hundreds of cases, shrinking any failure to a minimal counterexample. A good workflow is to triangulate with two or three hand-picked examples to find the abstraction, then lock it in with a property:

```ts
import fc from "fast-check";

it("equality matches amount equality", () => {
  fc.assert(
    fc.property(fc.integer(), fc.integer(), (a, b) =>
      new Dollar(a).equals(new Dollar(b)) === (a === b)),
  );
});
```

Table-driven tests (`it.each` in Vitest, `#[rstest]` with `#[case]` in Rust, `@ParameterizedTest` in JUnit 5) keep the triangulation examples compact and readable as a group. **Mutation testing** shows when your bearings are too close together: if mutating `<=` to `<` survives, you are missing a boundary example.

### Related Patterns

- [Fake It](#fake-it): triangulation usually starts from a fake.
- [Another Test](05-red-bar-patterns.md#another-test): each bearing is "another test" added deliberately.
- [Test Data](04-test-driven-development-patterns.md#test-data) and [Evident Data](04-test-driven-development-patterns.md#evident-data): choose bearings whose relationship to the expected output is easy to read.
- [Test List](04-test-driven-development-patterns.md#test-list): candidate bearings belong on the list before you need them.
- [Step Size](01-the-tdd-rhythm.md#step-size): triangulation is the gear for maximum uncertainty.

---

## Obvious Implementation

> **Intent:** When you know what to type and can type it quickly, type the real implementation, and drop to a lower gear the moment a red bar surprises you.
> **Sources:** TDD by Example ch. 2, 28; Canon TDD (2023)

### Problem

Faking and triangulating everything is slow and, for simple code, condescending to your own skill. Most of the operations in a real system (adding two money values, checking a string is non-empty, mapping a DTO field) are things you could write correctly in your sleep. Making them pass one constant at a time would turn TDD into a ritual and give its critics their best argument. You need permission to go fast, and a clear signal for when going fast has stopped working.

### The Pattern

If you know the implementation, write it. Then run the tests.

- **Green:** keep going at this speed. Your understanding matched reality.
- **Red, and you see why at a glance:** fix it and continue.
- **Red, and you're surprised:** stop. That surprise means your model of the code is wrong. Revert to the last green, and [Fake It](#fake-it) or [Triangulate](#triangulate) your way forward in smaller steps.

Beck frames the tradeoff around "clean code that works." Obvious Implementation asks you to solve both halves, *works* and *clean*, at once. When that's easy, it is the fastest path. When it isn't, splitting the problem (make it work with a fake, then make it clean by refactoring) is safer. The skill is noticing which situation you are in, and it is perfectly normal to shift gears several times within one feature.

```ts
// Red
it("adds two amounts in the same currency", () => {
  expect(Money.dollar(5).plus(Money.dollar(3))).toEqual(Money.dollar(8));
});

// Green, obviously
plus(addend: Money): Money {
  return new Money(this.amount + addend.amount, this.currency);
}
```

```rust
impl Money {
    pub fn plus(&self, addend: &Money) -> Money {
        Money { amount: self.amount + addend.amount, currency: self.currency }
    }
}

#[test]
fn adds_two_amounts_in_the_same_currency() {
    assert_eq!(Money::dollar(5).plus(&Money::dollar(3)), Money::dollar(8));
}
```

That is obvious, as long as both values share a currency. The Money example's turn toward `Expression` and `Bank.reduce` comes precisely when "obvious" addition meets mixed currencies, and the obvious design no longer fits. Beck slows down there, and so should you.

**How to downshift, concretely:**

1. Notice the red bar was a surprise, not a typo.
2. `git restore` (or undo) back to the last green. Don't debug forward from a confusing state.
3. Rewrite the test you were on, or a smaller version of it, and fake its result.
4. Refactor toward the real thing in steps small enough that each red bar has one obvious cause.
5. Once you're back on firm ground, shift up again.

### Proper Use Cases

- **Value-object plumbing:** equality, hashing, simple arithmetic, accessors, and `toString` on money, quantities, or coordinates.
- **Mapping and validation code:** converting a request DTO to a domain command, checking required fields, normalizing an email address to lowercase.
- **Well-known algorithms you have written before:** a binary search, a running average, a token-bucket refill once you understand the domain rule.
- **The second, third, and fourth test of a feature** after a fake or a triangulation has revealed the structure. By then the obvious thing really is obvious.
- **Experienced pairs on familiar code,** where shared understanding is high and the cost of a surprise is a quick revert.
- **Glue code under good integration tests,** where faking adds no information.

### When Not to Use / Pitfalls

- **Overconfidence streaks.** Three green bars in a row tempt you to take bigger and bigger steps. Then one red bar hides three mistakes. Watch for the moment your steps stop being "one thought" each.
- **Debugging forward.** The worst response to a surprising red is to keep typing. Revert. Beck's advice here is unambiguous: a surprise is information that your step was too big.
- **"Obvious" code that encodes a misunderstanding.** Code you typed with confidence passes tests you wrote with the same misunderstanding. Obvious Implementation needs good [Test Data](04-test-driven-development-patterns.md#test-data), preferably checked by someone else or derived independently, not copied from the code's output.
- **Skipping the refactor step.** Obvious Implementation can produce working code that's messy. "It went green on the first try" is not a reason to skip cleanup.
- **Modern disagreement:** some TDD critics (for example, in the 2014 "Is TDD Dead?" conversations) argue that for experienced developers, Obvious Implementation is the norm and the lower gears are rarely needed. Beck's position in those talks was not that you must always take tiny steps, but that you should be *able* to, and to choose based on how confident you are.

### Modern Practice

In practice, most TDD time is spent in this gear. Fast tooling makes it work: Vitest's watch mode or `cargo watch -x test` / `bacon` show the result of each step within a second or two, so a surprise is caught while the change is still small. IDE-integrated runners and coverage gutters show at a glance which code your tests exercise.

TCR is a strong teacher here: under "test && commit || revert," an overconfident Obvious Implementation is simply erased, which quickly calibrates how big your "obvious" steps can be. Canon TDD's warning against copying computed actual values into expected values applies with special force here: the expected value must come from your understanding of the domain, not from running the code you just typed.

### Related Patterns

- [Fake It](#fake-it) and [Triangulate](#triangulate): the lower gears to drop into.
- [Do Over](05-red-bar-patterns.md#do-over): the revert-and-retry move when a step goes wrong.
- [Step Size](01-the-tdd-rhythm.md#step-size): Obvious Implementation is the high gear.
- [Clean Code That Works](01-the-tdd-rhythm.md#clean-code-that-works): this pattern tries to deliver both halves at once.
- [Value Object](08-design-patterns.md#value-object): the most common home for obvious code.

---

## One to Many

> **Intent:** To implement an operation on a collection, first make it work for a single object, then extend it to many while keeping the tests green.
> **Sources:** TDD by Example ch. 28; ch. 31 (Isolate Change, Migrate Data)

### Problem

Collections add a dimension of complexity: empty cases, ordering, iteration, aggregation. If your first test is "total of a cart with three items, two discounted, one out of stock," you are fighting the loop and the domain at the same time. The red bar lasts too long, and the abstraction you reach for (a reducer? a fold? a strategy per item?) gets chosen under pressure.

### The Pattern

Separate the problem into two steps: "what does the operation mean for one thing?" and "how does it combine across many?"

1. Write a test for the single-object case and make it pass.
2. Add the collection parameter *alongside* the single-object one, so existing tests keep passing. (Beck does this with a sum over a single value that he then extends to an array.)
3. Move the tests to the collection form.
4. Delete the single-object parameter once nothing uses it.

Each step keeps the bar green. The trick is that steps 2 and 4 are refactorings, not new behavior.

```ts
// Step 1: one line item
it("totals a single line item", () => {
  expect(total(lineItem("tea", 300, 2))).toBe(600);
});
export function total(item: LineItem): number {
  return item.unitCents * item.qty;
}

// Step 2: add the collection without breaking the single case
export function total(item: LineItem, items: LineItem[] = [item]): number {
  return items.reduce((sum, i) => sum + i.unitCents * i.qty, 0);
}

// Step 3: migrate the tests
it("totals several line items", () => {
  expect(total(lineItem("tea", 300, 2), [lineItem("tea", 300, 2), lineItem("mug", 1200, 1)]))
    .toBe(1800);
});

// Step 4: remove the single-item parameter
export function total(items: LineItem[]): number {
  return items.reduce((sum, i) => sum + subtotal(i), 0);
}
const subtotal = (i: LineItem) => i.unitCents * i.qty;
```

In Rust the same shape falls out naturally: get `subtotal` right for one item, then sum an iterator.

```rust
pub fn subtotal(item: &LineItem) -> u64 { item.unit_cents * item.qty as u64 }

pub fn total(items: &[LineItem]) -> u64 { items.iter().map(subtotal).sum() }

#[test]
fn empty_cart_totals_zero() { assert_eq!(total(&[]), 0); }

#[test]
fn totals_several_items() {
    let items = [LineItem::new("tea", 300, 2), LineItem::new("mug", 1200, 1)];
    assert_eq!(total(&items), 1800);
}
```

Notice the `empty_cart_totals_zero` test. The "many" step is where the zero case first becomes meaningful, and it belongs on the [Test List](04-test-driven-development-patterns.md#test-list) as soon as you shift from one to many.

### Proper Use Cases

- **Cart, invoice, and order totals,** where the per-item rule (price × quantity, minus line discount) is the hard part and summing is easy.
- **Validation:** validate one field, then validate a form by collecting all field errors. One to Many leads naturally into [Collecting Parameter](08-design-patterns.md#collecting-parameter).
- **Batch APIs:** `send(notification)` first, then `sendAll(notifications)` with partial-failure reporting added as its own test.
- **The Money example's `Sum`:** reduce one money to a currency, then a sum of two, then sums of sums. The step from one to many is where [Composite](08-design-patterns.md#composite) emerges.
- **Rate limiting:** decide whether one request is allowed, then process a burst and assert how many are admitted.
- **Payroll:** compute one employee's pay correctly before computing a pay run across a department.

### When Not to Use / Pitfalls

- **Collections whose meaning isn't a fold over singles.** A median, a deduplication, or a constraint across items (no two meetings overlap) is not "the single rule, many times." Start from the smallest collection that shows the cross-item rule instead.
- **Keeping both signatures forever.** The temporary dual-parameter form is scaffolding. Remove it in the same session or it becomes API debt.
- **Forgetting empty and one-element collections.** These are the classic off-by-one homes. Put them on the test list explicitly.
- **Modern disagreement:** in languages with rich iterator and collection libraries, step 2 often seems pointless because `items.map(f).sum()` is itself obvious. That's fine; One to Many survives as a *thinking* pattern (get the per-item function right first) even when the mechanical migration step is skipped.

### Modern Practice

Functional style makes One to Many almost automatic: write and test the per-element function, then compose it with `map`/`reduce` or `iter().map().sum()`. Property tests express the relationship between one and many directly: "the total of a concatenation is the sum of the totals" (`total([...a, ...b]) === total(a) + total(b)`) catches aggregation bugs that example tests miss. When the migration is a real API change across a codebase, the step-2 "both signatures" phase is the familiar expand-and-contract (parallel change) technique, the same move as [Migrate Data](09-refactoring.md#migrate-data).

### Related Patterns

- [Isolate Change](09-refactoring.md#isolate-change) and [Migrate Data](09-refactoring.md#migrate-data): the refactorings that move you from one to many without a red bar.
- [Add Parameter](09-refactoring.md#add-parameter): how the collection argument enters.
- [Composite](08-design-patterns.md#composite): the design that often appears when "many" can nest.
- [Collecting Parameter](08-design-patterns.md#collecting-parameter): accumulating results across many objects.
- [Child Test](06-testing-patterns.md#child-test): when the many-case test is too big, write the one-case child first.

---

## Worked Example: Three Roads to the Same Green

One problem, solved three ways. The domain is payroll: gross pay for an hourly worker, with hours above 40 paid at time and a half. Money is in integer cents to avoid floating-point drift.

The test list:

- [ ] 40 hours at $10.00 → $400.00
- [ ] 20 hours at $15.00 → $300.00
- [ ] 45 hours at $10.00 → $475.00 (400 + 5 × 15)
- [ ] 50 hours at $20.00 → $1,100.00 (800 + 10 × 30)
- [ ] odd rate with odd overtime hours: what is the rounding policy? (ask payroll)

### Road 1: Fake It

```ts
it("pays straight time up to 40 hours", () => {
  expect(grossPay(40, 1000)).toBe(40_000);
});

// green:      return 40_000;
// refactor:   return 40 * 1000;
// refactor:   return hours * rateCents;
```

Next item, the overtime test, goes red. Fake it again, guarded so the first test stays green:

```ts
it("pays time and a half above 40 hours", () => {
  expect(grossPay(45, 1000)).toBe(47_500);
});

export function grossPay(hours: number, rateCents: number): number {
  if (hours > 40) return 47_500;   // fake
  return hours * rateCents;
}
```

Now "explain" the constant until it disappears. Run the tests after every line:

```ts
if (hours > 40) return 40 * 1000 + 5 * 1000 * 3 / 2;
if (hours > 40) return 40 * rateCents + (hours - 40) * rateCents * 3 / 2;
```

Refactor away the branch, since both paths are "regular hours at rate plus overtime hours at 1.5×":

```ts
export function grossPay(hours: number, rateCents: number): number {
  const regular = Math.min(hours, 40);
  const overtime = Math.max(hours - 40, 0);
  return regular * rateCents + (overtime * rateCents * 3) / 2;
}
```

### Road 2: Triangulate

Start the same way: the first test passes with `return 40_000`. Rather than refactor the constant away, add a second bearing:

```ts
it("pays straight time for a part-time week", () => {
  expect(grossPay(20, 1500)).toBe(30_000);
});
```

No constant satisfies both, so the multiplication is forced: `return hours * rateCents`. For overtime, take two bearings at once so no single fake can survive them:

```ts
it.each([
  [45, 1000, 47_500],
  [50, 2000, 110_000],
])("pays %i hours at %i cents as %i", (hours, rate, expected) => {
  expect(grossPay(hours, rate)).toBe(expected);
});
```

The two cases differ in both overtime hours and rate, so the rule has to account for each. You arrive at the same function as Road 1, but the generality was demanded by examples rather than reasoned out by refactoring. That is the right choice when you don't trust your reading of the rule, for instance when the payroll spec is a scanned PDF with three contradictory footnotes.

### Road 3: Obvious Implementation, with a downshift

You've written overtime calculations before, so you write both tests and type the answer:

```ts
export function grossPay(hours: number, rateCents: number): number {
  return hours > 40 ? hours * rateCents * 1.5 : hours * rateCents;
}
```

The 40-hour test passes. The 45-hour test fails: expected 47,500, received 67,500. That is a surprise, not a typo; your mental model said "overtime is 1.5×," and the code applied it to every hour. This is the moment to downshift. Revert, fake the overtime case (`return 47_500`), and refactor in small steps as in Road 1. Five minutes later you're back on the same function, and you have learned that "obvious" was off by one concept.

### The Rust version, landed

```rust
pub fn gross_pay(hours: u32, rate_cents: u64) -> u64 {
    let regular = u64::from(hours.min(40));
    let overtime = u64::from(hours.saturating_sub(40));
    regular * rate_cents + overtime * rate_cents * 3 / 2
}

#[cfg(test)]
mod tests {
    use super::gross_pay;

    #[test] fn straight_time_at_forty() { assert_eq!(gross_pay(40, 1000), 40_000); }
    #[test] fn part_time_week() { assert_eq!(gross_pay(20, 1500), 30_000); }
    #[test] fn overtime_at_time_and_a_half() { assert_eq!(gross_pay(45, 1000), 47_500); }
    #[test] fn overtime_scales_with_rate() { assert_eq!(gross_pay(50, 2000), 110_000); }
}
```

The last test-list item is still open. With an odd rate and odd overtime hours, `* 3 / 2` truncates half a cent. None of the three roads answers that question; it's a business decision. Ask payroll, then write the test that pins down the rule. That is the general lesson: the green bar strategies decide *how* you write code, never *what* the right behavior is.

---

## Assertion

> **Intent:** Have the computer decide whether a test passed by writing boolean checks of observable behavior, so that no human has to inspect output.
> **Sources:** TDD by Example ch. 29; xUnit example ch. 18–24; Test Desiderata (2019)

### Problem

A test that prints a result for someone to eyeball isn't automated; it's a demo. Tests that check internal fields break every time you refactor, even when behavior is unchanged. Tests that check twelve things at once fail with a message that tells you nothing about which of the twelve matters. The symptoms: CI logs nobody reads, refactorings that turn half the suite red, and failure messages like `expected false to be true`.

### The Pattern

Beck's rules for assertions are simple:

- **Make them boolean.** The computer decides pass or fail. A person shouldn't have to judge whether "the output looks right."
- **Expected first, actual second** in the classic `assertEquals(expected, actual)` form, so failure messages read correctly. Modern matchers fix this ordering by construction (`expect(actual).toBe(expected)`).
- **Test through the public protocol.** Assert on what the object *does* (its return values and visible effects), not on private state. Beck admits he sometimes peeks at internals when it's the only practical option, but treats it as a compromise.

Boolean assertion versus rich matcher:

```ts
// Boolean: works, but the failure says "expected false to be true"
expect(cart.items.length === 2 && cart.total() === 1800).toBe(true);

// Rich matchers: each failure explains itself
expect(cart.total()).toBe(1800);
expect(cart.lines()).toEqual([
  { sku: "tea", qty: 2 },
  { sku: "mug", qty: 1 },
]);
```

```rust
// assert! only reports the expression text
assert!(cart.total() == 1800);
// assert_eq! prints both sides via Debug; add context when it helps
assert_eq!(cart.total(), 1800, "total after adding tea x2 and mug x1");
```

**Behavior, not internals:**

```ts
// Brittle: couples the test to a private cache structure
expect((limiter as any).buckets.get("alice").tokens).toBe(0);

// Behavioral: survives any reimplementation
expect(limiter.allow("alice")).toBe(false);
```

**One logical assertion per test.** "One assertion" is often misread as "one `expect` call." The real rule is one *behavior* per test. Checking that a parsed row has the right three fields is one logical assertion even if it takes three `expect`s, or better, a single `toEqual` on the whole row. Checking that parsing works *and* that the parser logs a warning *and* that it rejects empty input is three tests wearing one name.

### Proper Use Cases

- **Value objects:** compare the whole value with `toEqual` / `assert_eq!` instead of field by field. Derived `PartialEq` and `Debug` give you good diffs for free.
- **Domain results:** `expect(payroll.run(week)).toEqual(expectedPayslips)`, one structural comparison for one logical outcome.
- **Partial matching for large objects:** `toMatchObject` or `expect.objectContaining` when only a few fields of an API response matter to this test.
- **Collections where order doesn't matter:** `expect(arr).toEqual(expect.arrayContaining([...]))` plus a length check, or sort before comparing in Rust.
- **Snapshot assertions for large stable output** (Vitest `toMatchInlineSnapshot`, Rust `insta`), such as a rendered invoice or a CLI help text, as long as someone actually reviews snapshot diffs.
- **Approximate numbers:** `toBeCloseTo` or an explicit epsilon for floating-point results; never `===` on floats.

### When Not to Use / Pitfalls

- **Assertion-free tests.** A test that calls code and checks nothing passes forever. Canon TDD calls out tests written just for coverage; mutation testing finds them quickly.
- **Asserting on mocks instead of outcomes.** Verifying that `repo.save` was called with exact arguments ties the test to implementation. Prefer asserting on state you can observe, and use interaction assertions only at true boundaries.
- **Snapshot rot.** Snapshots that are updated with `-u` without review assert nothing. Keep them small and readable.
- **Overspecification.** `toStrictEqual` on a 40-field object when the test is about one field makes every unrelated change break it. Match what matters.
- **Copying actual into expected.** Running the code, pasting its output into the assertion, and calling it a test only proves the code is deterministic.

### Modern Practice

Matcher libraries (Vitest/Jest `expect`, AssertJ and Hamcrest on the JVM, pytest's assertion rewriting, Rust's `assert_eq!` with `pretty_assertions` for readable diffs) have made Beck's boolean assertions far more informative without changing the principle. Vitest's `expect.soft` lets one test report several failures when you truly need to see them all, useful for data-validation tests, though it shouldn't be an excuse to stack unrelated behaviors.

Beck's Test Desiderata names the properties this pattern serves: **specific** (a failure points to the cause), **behavioral** (sensitive to behavior changes), and **structure-insensitive** (not sensitive to refactoring). A good assertion buys all three.

### Related Patterns

- [Assert First](04-test-driven-development-patterns.md#assert-first): write the assertion before anything else in the test.
- [Evident Data](04-test-driven-development-patterns.md#evident-data): make the expected value's derivation visible.
- [Value Object](08-design-patterns.md#value-object) and DDD value objects (see the `domain-driven-design` skill): value equality makes whole-object assertions natural.
- Side-Effect-Free Functions (see the `domain-driven-design` skill): pure functions are the easiest things to assert on.
- [Mock Object](06-testing-patterns.md#mock-object): when interaction is the behavior, assert on it carefully.

---

## Fixture

> **Intent:** Create the common objects several tests need in one place, while keeping each test readable on its own.
> **Sources:** TDD by Example ch. 29; xUnit example ch. 19 (setUp)

### Problem

Five tests each build the same cart with the same three products, the same customer, and the same pricing rules. The setup is fifteen lines and the assertion is one. When the `Customer` constructor gains a parameter, you edit five places. But when you move the setup into a shared `setUp`, the tests become puzzles: you read `expect(cart.total()).toBe(4200)` and have to scroll up to find out why 4200.

### The Pattern

A fixture is the set of objects a test runs against. xUnit gives you `setUp` (now `beforeEach`, `@BeforeEach`, pytest fixtures) to build it fresh before every test method, so tests stay isolated even though they share setup code.

Beck is clear-eyed about the tradeoff:

- **Inline creation** duplicates code but keeps each test self-contained and readable top to bottom.
- **`setUp`** removes duplication but separates cause from effect; the reader must hold the fixture in their head.

He suggests letting the duplication appear first (write the setup inline), then factoring it into `setUp` when the same lines recur. He also notes that tests sharing a fixture belong together, so a fixture becomes a way of grouping tests, and that the mapping from test classes to production classes doesn't need to be one-to-one.

```ts
describe("Cart with a loyalty customer", () => {
  let cart: Cart;

  beforeEach(() => {
    cart = new Cart(customer({ tier: "gold" }));
    cart.add(product("tea", 300), 2);
  });

  it("applies the gold discount", () => {
    expect(cart.total()).toBe(540); // 600 less 10%
  });

  it("awards loyalty points on the discounted total", () => {
    expect(cart.pointsEarned()).toBe(54);
  });
});
```

Today's preferred middle ground is **builders and factory helpers**: small functions that make the default case one call and let each test state only what it cares about.

```ts
// test/builders.ts
export const aCart = (overrides: Partial<CartSpec> = {}) =>
  new CartBuilder({ tier: "standard", lines: [], ...overrides });

it("applies the gold discount", () => {
  const cart = aCart({ tier: "gold" }).with("tea", 300, 2).build();
  expect(cart.total()).toBe(540);
});
```

```rust
#[derive(Default)]
struct CartBuilder { tier: Tier, lines: Vec<(&'static str, u64, u32)> }

impl CartBuilder {
    fn gold(mut self) -> Self { self.tier = Tier::Gold; self }
    fn with(mut self, sku: &'static str, cents: u64, qty: u32) -> Self {
        self.lines.push((sku, cents, qty)); self
    }
    fn build(self) -> Cart { Cart::from_parts(self.tier, self.lines) }
}

#[test]
fn applies_the_gold_discount() {
    let cart = CartBuilder::default().gold().with("tea", 300, 2).build();
    assert_eq!(cart.total(), 540);
}
```

The test now reads like a sentence, the irrelevant defaults are hidden, and a constructor change touches one builder.

### Proper Use Cases

- **A group of tests about one scenario** ("cart for a gold customer," "rate limiter at capacity"). A `describe` with `beforeEach` names the scenario and builds it once per test.
- **Expensive-but-pure setup** that's identical across tests, such as parsing a fixture CSV file into memory, held in a shared, read-only fixture.
- **Domain objects with many required fields:** a test data builder (`anEmployee().salaried().build()`) so payroll tests only mention the fields that matter.
- **Factory helpers for common states:** `paidOrder()`, `expiredToken()`, `fullBucket()`. These are named states that read like the [Test List](04-test-driven-development-patterns.md#test-list).
- **Parameterized fixtures** (pytest `params`, `rstest` `#[fixture]`) that run the same tests against several configurations.

### When Not to Use / Pitfalls

- **Mystery guest.** The assertion depends on a value set far away in `setUp` or in a shared helper file. If a reader can't see why the expected value is right, inline the relevant part.
- **General fixture.** A single giant `beforeEach` that builds everything for every test in the file. Each test uses a fraction, setup is slow, and changes ripple everywhere. Split by scenario.
- **Shared mutable fixtures across tests** (`beforeAll` with mutation) break [Isolated Test](04-test-driven-development-patterns.md#isolated-test) and create order dependencies.
- **Object Mother sprawl.** A central factory with `customerWithThreeOrdersAndAnExpiredCardInOhio()` grows without bound. Builders with defaults scale better.
- **Modern disagreement:** many teams now prefer inline setup and builders over `setUp` entirely, because readability beats DRY in tests. Beck's book treats duplication removal as central; most practitioners today apply it more loosely to test code than to production code.

### Modern Practice

Vitest's `test.extend` gives typed, lazily created fixtures that tests request by name, similar to pytest fixtures. JUnit 5 has `@BeforeEach`, `@Nested` classes for scenario grouping, and parameter resolvers. In Rust, there's no built-in setup hook; plain helper functions and builders are idiomatic, and the `rstest` crate adds `#[fixture]` injection. Across all of them, the trend matches Test Desiderata's **readable** and **writable** properties: the test should tell its own story, and setup should be cheap to write.

### Related Patterns

- [External Fixture](#external-fixture): the teardown half, for fixtures that hold resources.
- [Isolated Test](04-test-driven-development-patterns.md#isolated-test): fresh fixtures per test keep tests independent.
- [Test Data](04-test-driven-development-patterns.md#test-data) and [Evident Data](04-test-driven-development-patterns.md#evident-data): what goes into a fixture, and how to keep it legible.
- [Factory Method](08-design-patterns.md#factory-method): factory helpers are factory methods for tests.
- Given-When-Then Specifications (see the `event-modeling` skill): "given" is a fixture with a name.

---

## External Fixture

> **Intent:** Release any external resource a fixture acquires, such as files, sockets, or database rows, so that every test leaves the world as it found it.
> **Sources:** TDD by Example ch. 29; xUnit example ch. 20 (tearDown)

### Problem

A test opens a temp file, connects to a database, or starts a server on a port. It fails halfway through. The file stays on disk, the row stays in the table, the port stays bound. The next test, or the next CI run, fails for reasons unrelated to its own code. Symptoms: tests that pass alone and fail in the full suite, "address already in use," and a `/tmp` full of debris.

### The Pattern

Pair every acquisition with a release that runs **even when the test fails**. In xUnit, that's `tearDown`: the framework calls it after each test method regardless of the outcome. In Part II, Beck builds this into the framework test-first, using a log string to prove `setUp`, the test method, and `tearDown` run in order.

Modern languages give you several ways to guarantee the release.

**Vitest hooks:**

```ts
describe("CSV import from disk", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "csv-"));
    return async () => { await rm(dir, { recursive: true, force: true }); }; // teardown
  });

  it("imports every row", async () => {
    await writeFile(join(dir, "in.csv"), "sku,qty\ntea,2\n");
    expect(await importCsv(join(dir, "in.csv"))).toEqual([{ sku: "tea", qty: 2 }]);
  });
});
```

Returning a cleanup function from `beforeEach` keeps acquisition and release next to each other; `afterEach` and `onTestFinished` serve the same purpose. TypeScript's `using` declarations (explicit resource management with `Symbol.dispose` / `Symbol.asyncDispose`) can make cleanup scope-based inside the test itself.

**Rust RAII:** in Rust, the idiomatic tearDown is `Drop`. Acquire the resource as a value; when the test function returns, even by panic, destructors run during unwinding.

```rust
#[test]
fn imports_every_row() {
    let dir = tempfile::tempdir().unwrap(); // deleted when `dir` drops
    let path = dir.path().join("in.csv");
    std::fs::write(&path, "sku,qty\ntea,2\n").unwrap();
    assert_eq!(import_csv(&path).unwrap(), vec![Row { sku: "tea".into(), qty: 2 }]);
} // `dir` drops here, pass or fail
```

For your own resources, write a guard:

```rust
struct TestServer { handle: ServerHandle }
impl Drop for TestServer {
    fn drop(&mut self) { self.handle.shutdown(); }
}
```

**Testcontainers** extends this to real infrastructure. Start a disposable Postgres, Redis, or Kafka in Docker per suite or per test, and let the library tear it down:

```ts
let pg: StartedPostgreSqlContainer;
beforeAll(async () => { pg = await new PostgreSqlContainer("postgres:16").start(); });
afterAll(async () => { await pg.stop(); });
```

In Rust, the `testcontainers` crate's container handle stops and removes the container when it is dropped, the same RAII idea at a larger scale.

### Proper Use Cases

- **Filesystem tests:** temp directories for a CSV importer or log rotator, removed after each test.
- **Database integration tests:** wrap each test in a transaction and roll it back in teardown, or truncate tables, so tests don't see each other's rows.
- **Network servers:** start an HTTP server on port 0 (OS-assigned) in setup, shut it down in teardown. This avoids port collisions in parallel runs.
- **Environment and global state:** restore `process.env`, the system clock (`vi.useRealTimers()`), or a global logger after each test.
- **Real dependencies via Testcontainers:** verifying a repository's SQL against the actual database engine rather than an in-memory stand-in.
- **Mock restoration:** `vi.restoreAllMocks()` in `afterEach` (or `restoreMocks: true` in config) so spies don't leak across tests.

### When Not to Use / Pitfalls

- **Teardown that can itself fail silently** and leave state behind. Make cleanup idempotent (`force: true`, `DROP ... IF EXISTS`).
- **Relying on teardown when setup fails.** In many frameworks, including Beck's original, if `setUp` throws partway through, `tearDown` may not run. Acquire resources so partial setup is still cleaned up (RAII, `using`, or registering cleanup immediately after each acquisition).
- **Expensive per-test teardown.** Restarting a container for every test makes the suite crawl. Share the container per suite and isolate per test with transactions or unique schemas.
- **Shared external state with parallel runners.** nextest and Vitest run tests concurrently; two tests writing the same file name or table row will collide. Use unique names.
- **Panics in `Drop`.** A panic during unwinding aborts the process. Keep destructors simple and non-panicking.

### Modern Practice

The direction of travel is from hooks toward **scope-bound cleanup**: RAII in Rust and C++, `using` in TypeScript and C#, context managers and `yield` fixtures in pytest, `@TempDir` and extension callbacks in JUnit 5. They all put release next to acquisition, which makes a forgotten tearDown much harder. Testcontainers has largely replaced shared, long-lived test databases in CI, which makes integration tests [Isolated Test](04-test-driven-development-patterns.md#isolated-test)s again. Test Desiderata's **isolated** and **deterministic** properties are what this pattern protects.

### Related Patterns

- [Fixture](#fixture): the setup half of the same lifecycle.
- [Isolated Test](04-test-driven-development-patterns.md#isolated-test): the property external fixtures exist to preserve.
- [Log String](06-testing-patterns.md#log-string): how Beck test-drives the setUp/run/tearDown sequence.
- [Template Method](08-design-patterns.md#template-method): `run` = setUp, test, tearDown is the classic template method.
- Service Component Test (see the `microservices-patterns` skill): Testcontainers-style infrastructure fixtures at the service level.
- [The xUnit Example](03-the-xunit-example.md): where tearDown is built test-first.

---

## Test Method

> **Intent:** Represent each test case as a single method (or `it` block) whose name states the behavior it checks.
> **Sources:** TDD by Example ch. 29; xUnit example ch. 18; Test Desiderata (2019)

### Problem

Tests are documentation that runs. If they're named `test1`, `testCart`, and `testCartWorks`, a failing CI run tells you nothing, and a new team member can't learn the system's behavior by reading the test list. Worse, vaguely named tests tend to accumulate unrelated assertions, because nothing in the name says what belongs.

### The Pattern

In classic xUnit, a test is a method whose name begins with `test`; the framework discovers methods by that prefix and runs each against a fresh fixture. Beck describes a three-level hierarchy: a module or package for the area, a class for a shared fixture, and a method per test case. He also says test names should tell a future reader why the test exists, and suggests writing short test outlines as names first, then filling them in.

Modern frameworks have loosened the mechanics but kept the idea: one test, one behavior, one clear name.

```ts
describe("RateLimiter", () => {
  describe("with a limit of 3 per minute", () => {
    it("allows the third request", () => { /* ... */ });
    it("rejects the fourth request in the same window", () => { /* ... */ });
    it("allows requests again once the window rolls over", () => { /* ... */ });
  });
});
```

```rust
mod rate_limiter {
    mod with_limit_of_three_per_minute {
        #[test] fn allows_the_third_request() { /* ... */ }
        #[test] fn rejects_the_fourth_request_in_the_same_window() { /* ... */ }
        #[test] fn allows_requests_after_the_window_rolls_over() { /* ... */ }
    }
}
```

Nested `describe` blocks or nested modules give you Beck's hierarchy, and the full name reads as a sentence in the runner's output: `RateLimiter > with a limit of 3 per minute > rejects the fourth request in the same window`.

Common naming conventions, all fine if applied consistently:

- **Behavior sentences:** `rejects_the_fourth_request_in_the_same_window`.
- **Given/when/then:** `given_full_bucket_when_request_arrives_then_rejected`.
- **Unit_State_Expected** (popularized by Roy Osherove): `allow_FullBucket_ReturnsFalse`.

### Proper Use Cases

- **Turning a test list into tests:** each list item becomes a method name before it becomes a body.
- **CI triage:** a failure named `pays_time_and_a_half_above_40_hours` tells the on-call engineer what broke without opening the file.
- **Living documentation:** `vitest --reporter=verbose` or `cargo test -- --list` prints the system's behavior specification.
- **Scenario grouping:** nested describes for "empty cart," "cart with discounts," and so on, mirroring fixtures.
- **Regression tests:** name them for the behavior, with the issue number in a comment, not `test_bug_4521`.

### When Not to Use / Pitfalls

- **Names that restate the implementation** (`calls_compute_total_and_returns_it`). They break on refactoring and don't explain why.
- **Several behaviors in one method.** If the name needs "and," split it.
- **Generic names generated by tooling** (`it("works")`, `should handle correctly`).
- **Over-long names** that try to encode every input. Put the inputs in [Evident Data](04-test-driven-development-patterns.md#evident-data); keep the name about the behavior.
- **Modern note:** the `test` prefix convention was a discovery mechanism, not a naming principle. With attributes and `it` blocks, drop the prefix and use the freed space for meaning.

### Modern Practice

Discovery is by annotation (`#[test]`, `@Test`), by function (`it`/`test`), or by convention (pytest's `test_` prefix still survives). Parameterized tests (`it.each`, `#[rstest]` with cases, `@ParameterizedTest`) generate several named cases from one method, with case values in the name. BDD-style naming has been widely absorbed into ordinary unit tests. Test Desiderata's **readable** and **specific** properties are what good test method names deliver.

### Related Patterns

- [Test List](04-test-driven-development-patterns.md#test-list): list items become test method names.
- [Fixture](#fixture): methods sharing a fixture belong together in one class or `describe`.
- [Pluggable Selector](08-design-patterns.md#pluggable-selector): classic xUnit invokes test methods by name, a pluggable selector.
- Given-When-Then Specifications (see the `event-modeling` skill): a naming and structuring convention for behavior.
- [The xUnit Example](03-the-xunit-example.md): `WasRun` and method-by-name invocation.

---

## Exception Test

> **Intent:** Verify that code fails in the expected way by asserting that the expected error occurs, and failing the test if it doesn't.
> **Sources:** TDD by Example ch. 29

### Problem

Error paths are behavior too, and often the most important behavior: a payroll calculation that silently accepts negative hours, or a CSV parser that returns garbage on an unterminated quote. But a naive test of an error path is wrong in a sneaky way. If you call the code inside a `try` and assert in the `catch`, the test passes when no exception is thrown at all, because the assertion never runs.

### The Pattern

The classic xUnit idiom Beck describes: call the code, and if execution reaches the next line, fail explicitly; catch the expected exception type and do nothing. Anything else propagates and fails the test as an error. Modern frameworks package this into a single matcher.

**TypeScript (Vitest):**

```ts
it("rejects negative hours", () => {
  expect(() => grossPay(-1, 1000)).toThrow(InvalidHoursError);
});

it("explains which row is malformed", () => {
  expect(() => parseCsv('a,"b\n')).toThrowError(/unterminated quote on line 1/);
});

it("rejects an unknown customer", async () => {
  await expect(orders.place("nobody", cart)).rejects.toThrow(UnknownCustomer);
});
```

Note the arrow function: `expect(grossPay(-1, 1000))` would throw before `expect` ever sees it.

**Rust with `Result`:** in Rust, expected failures are usually values, so an exception test is an ordinary assertion on the `Err` variant.

```rust
#[derive(Debug, PartialEq)]
pub enum ParseError { UnterminatedQuote { line: usize }, Empty }

#[test]
fn reports_unterminated_quote_with_line() {
    assert_eq!(parse_csv("a,\"b\n"), Err(ParseError::UnterminatedQuote { line: 1 }));
}

#[test]
fn empty_input_is_an_error() {
    assert!(matches!(parse_csv(""), Err(ParseError::Empty)));
}
```

`matches!` is handy when the error carries data you don't want to pin down. Tests can also return `Result`, which lets you use `?` for setup steps and keeps the error assertion explicit:

```rust
#[test]
fn parses_header_then_rejects_bad_row() -> Result<(), Box<dyn std::error::Error>> {
    let mut reader = CsvReader::new("sku,qty\ntea,two\n")?;
    let header = reader.header()?;
    assert_eq!(header, ["sku", "qty"]);
    assert!(reader.next_row().is_err());
    Ok(())
}
```

**`#[should_panic]`** is for genuine panics: invariant violations and programmer errors.

```rust
#[test]
#[should_panic(expected = "rate limit must be positive")]
fn zero_limit_is_a_programming_error() {
    RateLimiter::new(0);
}
```

Always supply `expected = "..."`; a bare `#[should_panic]` passes on *any* panic, including an unrelated `unwrap` on line one.

### Proper Use Cases

- **Input validation at the boundary:** negative hours, malformed emails, a quantity of zero. Assert the specific error type or variant.
- **Parsers:** each malformed-input class (unterminated quote, wrong column count, invalid UTF-8) gets its own test with its own error.
- **Domain rule violations:** withdrawing more than the balance, scheduling a shift that overlaps another.
- **Async failures:** a rejected promise from an HTTP client on a 404, tested with `rejects.toThrow`.
- **Constructor invariants in Rust:** `#[should_panic(expected = ...)]` for `new` functions that assert their preconditions, or better, a `try_new` returning `Result` with ordinary assertions.
- **Error messages that users see:** a regex match on the message to make sure it stays helpful.

### When Not to Use / Pitfalls

- **Asserting only "something threw."** `toThrow()` with no argument passes on a `TypeError` from a typo. Match the type or message.
- **Over-matching the message.** Exact full-string matches break when wording improves. Match the stable part.
- **Using panics for expected failures in Rust.** If a caller is expected to handle it, return `Result` and test the `Err`; reserve `#[should_panic]` for bugs.
- **Hand-rolled try/catch without the explicit fail.** The classic "test passes when nothing throws" bug. Use the framework's matcher.
- **Forgetting `await`** on `rejects`: the test finishes before the promise settles and passes vacuously. Lint rules for floating promises catch this.

### Modern Practice

JUnit 5's `assertThrows` returns the exception for further assertions; pytest has `with pytest.raises(E, match=...)`. Typed-error approaches (Rust's `Result`, TypeScript `Result` libraries, Effect's typed failures) move many "exception tests" into ordinary value assertions, which makes the error track part of the function's signature and its tests no different from happy-path tests. Property tests can check error behavior broadly: "for any string with an odd number of unescaped quotes, the parser returns `UnterminatedQuote`."

### Related Patterns

- [Crash Test Dummy](06-testing-patterns.md#crash-test-dummy): make a collaborator throw so you can test your error handling.
- [Assertion](#assertion): an exception test is a specialized assertion.
- Total Functions (see the `domain-modeling-made-functional` skill): returning errors as values makes exception tests ordinary tests.
- [Regression Test](05-red-bar-patterns.md#regression-test): many error-path tests begin as bug reports.
- [The xUnit Example](03-the-xunit-example.md): where the framework learns to report failures without stopping.

---

## All Tests

> **Intent:** Make running every test one command, so that the whole suite runs often and nothing gets skipped.
> **Sources:** TDD by Example ch. 29; xUnit example ch. 23 (TestSuite)

### Problem

Tests that aren't run don't protect anything. If running "all the tests" means remembering six commands, three directories, and an environment variable, developers run the one file they're editing and CI becomes the first place regressions show up, hours later. Tests that are run rarely also rot; they break and stay broken because no one notices.

### The Pattern

Collect all tests into a single suite that can be run with one action. In Beck's era, that meant an `AllTests` class with a static `suite()` method in each package, composing package suites into a whole. In the xUnit example, `TestSuite` is itself a test, a composite, so suites can contain suites.

The modern pattern is the same intent with much less ceremony: the runner **discovers** tests automatically, and "all tests" is the default command.

```bash
npx vitest run          # every *.test.ts / *.spec.ts in the project
cargo test              # unit tests in src/, integration tests in tests/, doc tests
cargo nextest run       # same tests, process-per-test, parallel, better output
```

Vitest finds files matching its `include` globs; `cargo test` finds every `#[test]` in the crate (and with `--workspace`, every crate). Nothing needs registering, so nothing can be forgotten.

Subsets are for speed during the inner loop, not a replacement for the whole:

```bash
npx vitest rate-limiter            # filter by file name
npx vitest --changed               # only tests affected by uncommitted changes
cargo test overtime                # filter by test name substring
cargo nextest run -E 'test(csv)'   # nextest filter expressions
```

### Proper Use Cases

- **Before every commit:** the full suite, green, is the entry ticket to [Clean Check-in](06-testing-patterns.md#clean-check-in).
- **Watch mode during development:** `vitest` (watch by default) or `bacon` / `cargo watch` reruns relevant tests on save, and periodically the whole suite.
- **CI on every push:** one command, the same one developers use, so "works on my machine" means the same thing as "works in CI."
- **Monorepos:** workspace-aware runners (`cargo test --workspace`, Vitest projects, Nx/Turborepo affected-test graphs) keep "all tests" meaningful at scale.
- **Sharding for large suites:** `vitest --shard=1/4`, nextest partitioning across CI machines. Still "all tests," just in parallel.
- **Separating slow tiers explicitly:** mark slow or infrastructure tests (`#[ignore]`, a separate Vitest project) and run them in CI on a schedule, so the default "all" stays fast.

### When Not to Use / Pitfalls

- **Skipped tests that never come back.** `it.skip`, `#[ignore]`, and `@Disabled` accumulate. Track them and treat each as debt with an owner.
- **A slow default suite.** If "all tests" takes 20 minutes, people stop running it. Keep the default fast and put slow tests in a clearly named tier.
- **Order dependence hidden by a fixed order.** Runners that shuffle (`vitest --sequence.shuffle`, nextest's process isolation) expose tests that only pass in a particular order.
- **Flaky tests in the main suite.** One intermittent failure teaches the team to ignore red. Quarantine and fix flakes promptly.
- **Hand-maintained suite lists** in modern projects. If your runner supports discovery, don't recreate `AllTests` by hand.

### Modern Practice

Auto-discovery has made Beck's `AllTests` class obsolete, but not the principle behind it. What modern teams add is speed engineering: parallel execution by default, test impact analysis (`--changed`, affected-graph tools), sharding, and caching. Test Desiderata names **fast** and **automated** as properties of good tests, and suite design is where they live. Mutation testing runs (Stryker, cargo-mutants) are usually run on a schedule or on changed files only, because they multiply suite time. They complement "all tests" rather than replace it.

### Related Patterns

- [Composite](08-design-patterns.md#composite): a suite of suites is the classic composite.
- [Clean Check-in](06-testing-patterns.md#clean-check-in): all tests green before you push.
- [Isolated Test](04-test-driven-development-patterns.md#isolated-test): only isolated tests can be run all together, in any order, in parallel.
- [Test Method](#test-method): discovery finds test methods by name or attribute.
- [The xUnit Example](03-the-xunit-example.md): where `TestSuite` is built test-first.

---

## Choosing a Green Bar Strategy

Beck compares the green bar strategies to the gears on a bicycle. In low gear you climb steep, uncertain ground slowly but surely; in high gear you cover flat, familiar ground fast. Neither is "proper TDD." Using the right gear for the terrain, and shifting the moment it changes, is.

```
 confidence in the implementation
 low ─────────────────────────────────────────────────────────────▶ high

 ┌──────────────┐    ┌──────────────┐    ┌──────────────────────────┐
 │ TRIANGULATE  │    │   FAKE IT    │    │ OBVIOUS IMPLEMENTATION   │
 │ 1st gear     │◀──▶│ 2nd gear     │◀──▶│ top gear                 │
 │ examples     │    │ constant →   │    │ type the real thing,     │
 │ force the    │    │ refactor     │    │ run, keep going          │
 │ abstraction  │    │ duplication  │    │                          │
 └──────────────┘    └──────────────┘    └──────────────────────────┘
        ▲                                             │
        └──────── surprising red bar: revert, ────────┘
                  downshift, take smaller steps

 One to Many is orthogonal: use any gear for the single case first,
 then extend to the collection with refactorings that keep the bar green.
```

| Your state of mind | Gear | First move | A red bar means | Shift up when | Shift down when |
|---|---|---|---|---|---|
| "I don't know the rule; I have examples" | **Triangulate** | Fake the first example, add a second that breaks the fake | The examples disagree with your current generalization, which is expected and informative | The abstraction is clear after two or three bearings | (lowest gear) Write a smaller test |
| "I sort of see it, but not all of it" | **Fake It** | Return the expected constant, then refactor the duplication away | A refactoring step went wrong; undo one step | Each refactor step feels trivially safe | You can't see how to explain the constant: add a bearing |
| "I know exactly what to type" | **Obvious Implementation** | Type the real implementation and run | Your model of the code is wrong | (top gear) Stay while greens keep coming | Any *surprising* red: revert, then fake or triangulate |
| "It works for one; I need many" | **One to Many** (any gear) | Get the single-object case green | The per-item rule or the aggregation is wrong; the one-case test tells you which | The collection form has replaced the single form | The aggregation isn't a simple fold: start from a small collection instead |

A few rules of thumb from practice:

- **Default to Obvious Implementation; earn the right to stay there.** Most code is obvious. The discipline is noticing when it stops being so.
- **A surprise is the shift signal.** An expected red (a typo, a missing import) is not a reason to downshift. A red you can't explain in five seconds is.
- **Revert rather than debug.** Downshifting from a confused state starts with returning to the last green, not with adding print statements.
- **Triangulate when you'd otherwise guess.** If you're about to write a general rule you can't justify, you need another example, not more confidence.
- **None of the gears decides the behavior.** As in the payroll rounding question, the strategy controls how you write code, not what correct means. That still comes from the domain.

Beck's later work keeps this idea and gives it new tools. TCR penalizes overconfident top-gear steps automatically; Canon TDD keeps "make it pass" and "refactor" as separate steps, which is what makes Fake It work; and property-based and mutation testing act as safety checks that catch the fakes and the over-specific triangulations that example-based tests miss.

---

[← Back to Overview](00-overview.md)
