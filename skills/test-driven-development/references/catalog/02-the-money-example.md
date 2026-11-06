# Part I: The Money Example

Part I of *Test-Driven Development: By Example* spends seventeen short chapters building one small thing: a multi-currency money object that can multiply, add, and convert between dollars and francs. The money is not the point. Beck uses the example to show a rhythm (test, fail, pass, clean up) at a resolution most books never show. He writes tests he knows are naive, makes them pass with code he knows is wrong, and then lets duplication pull the design into shape. By the end, two concrete classes have become an `Expression` abstraction with an imposter, a composite, and a bank, and nearly every step along the way has a name.

This essay walks the same path again in TypeScript (Vitest-style tests), with Rust versions at the key stages. The code is a fresh implementation, not a copy of the book's Java, and the places where TypeScript or Rust pushes back are part of the lesson. Each step is annotated with the pattern it applies and linked to that pattern's full treatment, so you can read this as a guided tour and jump to the reference whenever a move looks like a trick.

*Sources: TDD by Example ch. 1–17 (Part I), cross-referenced to the pattern chapters 25–31.*

**How to read the annotations.** Each move ends with a line like this:

> **Patterns:** [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) · [Red Green Refactor](01-the-tdd-rhythm.md#red-green-refactor)

Those are the names Part III gives to what you just watched. Part I uses them before it explains them. That ordering is deliberate: you see the move first and learn its name later.

---

## The Test List

Beck opens with a small business problem. A report lists holdings: a number of shares in each company, a price per share, and a total. That is easy while everything is in dollars. Once some prices are quoted in Swiss francs, the report needs exchange rates and the ability to add amounts in different currencies. From that scenario he writes down the two behaviors the report needs, and those become the first [Test List](04-test-driven-development-patterns.md#test-list):

```markdown
- [ ] $5 + 10 CHF = $10 if rate is 2:1
- [ ] $5 * 2 = $10
```

Start with the list rather than with a test. The list is the only planning artifact TDD asks for, and it does real work. It holds everything you know you'll need, so your head doesn't have to. It is also where every distraction goes: when you notice something mid-step, you write it on the list and go back to the test you're on. Over the next sixteen chapters Beck's list grows, shrinks, and changes shape. By the end it holds items he never anticipated (equality, hash codes, an identity rate) and has lost items that turned out not to matter.

**Which item first?** The mixed-currency addition is the reason the project exists, and it is also the item Beck can't yet see how to implement. Multiplication is smaller, and it forces a few interface decisions without forcing the hard one. So he starts there. That is the [Starter Test](05-red-bar-patterns.md#starter-test) and [One Step Test](05-red-bar-patterns.md#one-step-test) logic at work: pick a test that teaches you something and that you're confident you can make pass. The hardest item can wait.

**What counts as red in TypeScript.** Beck counts a compile error as a red bar. In Java that comes for free, because the code doesn't run until it compiles. In a modern TypeScript setup it doesn't: Vitest transpiles with esbuild and strips types without checking them, so a test that calls a method that doesn't exist fails at runtime ("`times` is not a function"), and a type mismatch may not fail at all. If you want the book's experience, where the compiler is your first critic, run `tsc --noEmit --watch` next to `vitest --watch`, or turn on Vitest's typecheck mode. In Rust, `cargo test` won't run anything until the crate compiles, so you get the Java behavior by default.

**Write the test you wish you could write.** Before any code exists, Beck writes the test as if the ideal interface were already there. That is [Test First](04-test-driven-development-patterns.md#test-first) in its purest form: the test is the first client of the API, and its awkwardness or elegance is your first design feedback.

> **Patterns:** [Test List](04-test-driven-development-patterns.md#test-list) · [Starter Test](05-red-bar-patterns.md#starter-test) · [Test First](04-test-driven-development-patterns.md#test-first)

---

## Multiplication and Degenerate Objects

### The first test

Here is the first test, deliberately naive:

```ts
// money.test.ts
import { describe, expect, it } from "vitest";
import { Dollar } from "./money";

describe("Dollar", () => {
  it("multiplies", () => {
    const five = new Dollar(5);
    five.times(2);
    expect(five.amount).toBe(10);
  });
});
```

There's a lot wrong with it, and Beck knows it. The amount is a public field. `times` mutates in place. The amount is an integer, with no thought yet about rounding. Rather than fix these now, he adds them to the list:

```markdown
- [ ] $5 + 10 CHF = $10 if rate is 2:1
- [ ] $5 * 2 = $10
- [ ] Make "amount" private
- [ ] Dollar side effects?
- [ ] Money rounding?
```

That restraint is the first lesson. A test exists to drive one behavior, so you don't design everything you can already see is wrong before it has passed.

The test doesn't compile: there is no `Dollar`, no constructor, no `times`, and no `amount`. Fix them one at a time, each with the smallest stub that makes the error go away. With the type errors gone, the test fails for the right reason: `amount` is wrong.

### Fake It

Now the move that offends people the first time they see it:

```ts
// money.ts
export class Dollar {
  amount = 10;
  constructor(_amount: number) {}
  times(_multiplier: number): void {}
}
```

Green. The code is obviously wrong, and that's fine. It is a [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) implementation: return a constant to get to green, then turn the constant into a real expression one refactoring at a time.

What keeps Fake It honest is the second of [The Two Rules](01-the-tdd-rhythm.md#the-two-rules): *eliminate duplication*. Here, the duplication is between the test and the code. The `10` in `Dollar` and the `5` and `2` in the test are the same number written two ways. Beck removes the duplication in deliberately tiny steps:

```ts
// step 1: show where 10 comes from
export class Dollar {
  amount = 5 * 2;
  constructor(_amount: number) {}
  times(_multiplier: number): void {}
}

// step 2: the computation belongs in times()
export class Dollar {
  amount = 0;
  constructor(_amount: number) {}
  times(_multiplier: number): void {
    this.amount = 5 * 2;
  }
}

// step 3: 5 is the constructor argument, 2 is the multiplier
export class Dollar {
  amount: number;
  constructor(amount: number) {
    this.amount = amount;
  }
  times(multiplier: number): void {
    this.amount *= multiplier;
  }
}
```

The tests run green after every step. That run of steps is the whole of [Red Green Refactor](01-the-tdd-rhythm.md#red-green-refactor) in miniature. You can see the abstraction (amount times multiplier) come out of the duplication rather than being guessed in advance.

Do you have to go this slowly? No. Beck says plainly that he's showing the smallest steps he can take, not the steps he always takes. The point is to show that you *can* go this small when you're unsure. With the gears in low, you can't really get lost. Once you trust the road, shift up. [Step Size](01-the-tdd-rhythm.md#step-size) covers that "gears" idea.

> **Patterns:** [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) · [The Two Rules](01-the-tdd-rhythm.md#the-two-rules) · [Red Green Refactor](01-the-tdd-rhythm.md#red-green-refactor) · [Step Size](01-the-tdd-rhythm.md#step-size)

### Degenerate objects

One item on the list is a vague worry: "Dollar side effects?" Beck turns the worry into a test. If you multiply the same five dollars twice, the second answer should not depend on the first:

```ts
it("multiplies without changing the original", () => {
  const five = new Dollar(5);
  five.times(2);
  expect(five.amount).toBe(10);
  five.times(3);
  expect(five.amount).toBe(15); // fails: 30
});
```

It fails, because the first `times` mutated `five`. Beck's answer is to change the test to describe the interface he wants. `times` should return a new object and leave the receiver untouched:

```ts
it("multiplies without changing the original", () => {
  const five = new Dollar(5);
  let product = five.times(2);
  expect(product.amount).toBe(10);
  product = five.times(3);
  expect(product.amount).toBe(15);
});
```

This time he doesn't fake it. The real implementation is obvious and small, so he types it in:

```ts
export class Dollar {
  constructor(readonly amount: number) {}
  times(multiplier: number): Dollar {
    return new Dollar(this.amount * multiplier);
  }
}
```

That is [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation), the second of the three ways to get to green. The rule of thumb: if you know what to type and can type it quickly, type it. If you get a surprise red bar, drop back to Fake It.

The larger move is turning an aesthetic discomfort ("side effects here feel wrong") into an executable expectation. TDD doesn't ask you to stop having design opinions. It asks you to express them as tests so that the opinion either earns its place or doesn't. Returning new objects instead of mutating is the same idea Domain-Driven Design calls side-effect-free functions (see the `domain-driven-design` skill).

### The Rust view

In Rust, the degenerate version announces itself in the signature:

```rust
#[derive(Debug)]
pub struct Dollar {
    pub amount: i64,
}

impl Dollar {
    pub fn new(amount: i64) -> Self {
        Dollar { amount }
    }
    pub fn times(&mut self, multiplier: i64) {
        self.amount *= multiplier;
    }
}

#[test]
fn multiplication_mutates() {
    let mut five = Dollar::new(5); // the `mut` is a confession
    five.times(2);
    assert_eq!(five.amount, 10);
}
```

The `&mut self` and the `let mut` in the test make the side effect visible at every call site. The value-returning version reads naturally, and with `Copy` it costs nothing:

```rust
#[derive(Debug, Clone, Copy)]
pub struct Dollar {
    amount: i64,
}

impl Dollar {
    pub fn new(amount: i64) -> Self {
        Dollar { amount }
    }
    pub fn times(&self, multiplier: i64) -> Dollar {
        Dollar::new(self.amount * multiplier)
    }
}

#[test]
fn multiplication_returns_new_value() {
    let five = Dollar::new(5);
    assert_eq!(five.times(2).amount, 10);
    assert_eq!(five.times(3).amount, 15);
}
```

The language doesn't make the decision for you, but it makes the cost of each choice visible. That is part of what tests do too.

> **Patterns:** [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation) · [Another Test](05-red-bar-patterns.md#another-test) · [Value Object](08-design-patterns.md#value-object)

---

## Value Objects and Equality

### Dollars are values

Once `times` returns new objects, `Dollar` has become a [Value Object](08-design-patterns.md#value-object): an object whose identity is its value, and which nobody changes after construction. Value objects free you from aliasing worries. If two parts of the program share a `Dollar(5)`, neither can surprise the other. They also come with an obligation: equality must be by value. Two separately constructed five-dollar objects have to be equal. (DDD's treatment of value objects (see the `domain-driven-design` skill) reaches the same conclusion from the modeling side.)

Equality goes on the list, and then into a test:

```ts
it("is equal by value", () => {
  expect(new Dollar(5).equals(new Dollar(5))).toBe(true);
});
```

### Fake it, then triangulate

Beck fakes it again:

```ts
equals(_other: Dollar): boolean {
  return true;
}
```

This time, instead of refactoring the constant away, he shows the third route to green, [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate). Add a second example that the fake can't satisfy, and generalize only when two examples force you to:

```ts
it("is equal by value", () => {
  expect(new Dollar(5).equals(new Dollar(5))).toBe(true);
  expect(new Dollar(5).equals(new Dollar(6))).toBe(false);
});
```

```ts
equals(other: Dollar): boolean {
  return this.amount === other.amount;
}
```

Beck is candid that he triangulates only when he truly doesn't know the right abstraction. In this case he knows it, and Obvious Implementation would have done. He triangulates anyway because it's the clearest place in the book to show the technique. Triangulation earns its keep when the general case is murky: a pricing rule, a date boundary, a parser that has to handle a second format. Two concrete examples then pin the shape down better than reasoning alone.

> **Patterns:** [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) · [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate) · [Value Object](08-design-patterns.md#value-object)

### Privacy, and a risk worth naming

With equality in hand, Beck goes back to the multiplication test. Comparing a raw field is less expressive than comparing two Dollars, so he rewrites it:

```ts
it("multiplies", () => {
  const five = new Dollar(5);
  expect(five.times(2).equals(new Dollar(10))).toBe(true);
  expect(five.times(3).equals(new Dollar(15))).toBe(true);
});
```

Now no test reads `amount`, so it can become `private readonly`, and that list item gets crossed off. Beck points out the price of this: the multiplication test now depends on equality working. If `equals` broke, the multiplication tests could pass or fail for the wrong reason. He accepts the risk knowingly. That is the right posture, and it is also a reminder that tests have structure, and that structure has failure modes. Later writing gives this a name. In Beck's [Test Desiderata](11-beyond-the-book.md), a good test is *specific*: when it fails, the cause should be obvious.

### The Vitest equality trap

A modern reader might ask why `equals` is needed at all, since Vitest has `toEqual`. Here's why it matters:

```ts
class Franc {
  constructor(readonly amount: number) {}
}

expect(new Dollar(5)).toEqual(new Franc(5));       // passes
expect(new Dollar(5)).toStrictEqual(new Franc(5)); // fails: different classes
```

`toEqual` compares structure recursively and *ignores the class*. Five dollars "equal" five francs. That is exactly the bug Beck finds a few chapters later, and a `toEqual`-based suite would never catch it. `toStrictEqual` checks types and is the safer default for value objects. Better still, put the domain's own notion of equality behind a custom matcher, so failure messages print money instead of `expected false to be true`:

```ts
expect.extend({
  toEqualMoney(received: Money, expected: Money) {
    return {
      pass: received.equals(expected),
      message: () => `expected ${received} to equal ${expected}`,
    };
  },
});
```

### The hashCode note

When Beck adds `equals`, he also adds `hashCode()` to the list, along with "equal null" and "equal object". In Java, overriding `equals` without `hashCode` silently breaks every hash-based collection. He doesn't deal with it right away. Writing it down is enough. It comes back in the Bank chapters, where a currency-pair key needs a hash code, and Beck writes one that returns a constant. That is legal, and awful, and he says so.

TypeScript has no hash protocol at all. `Map` and `Set` compare object keys by reference (SameValueZero), so no value object can be a key with value semantics. You'll see that bite in the Bank section.

Rust ties the two together. `#[derive(PartialEq, Eq, Hash)]` generates consistent equality and hashing from the same fields, `HashMap` keys require both traits, and Clippy warns if you hand-write one and derive the other:

```rust
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub struct Dollar {
    amount: i64,
}

#[test]
fn equality() {
    assert_eq!(Dollar::new(5), Dollar::new(5));
    assert_ne!(Dollar::new(5), Dollar::new(6));
}
```

In Rust, derive *is* the obvious implementation. Triangulating a derived `PartialEq` mostly tests the compiler. The equality tests become valuable later, once equality has real logic in it, which is to say once currency gets involved.

> **Patterns:** [Value Object](08-design-patterns.md#value-object) · [Assertion](07-green-bar-and-xunit-patterns.md#assertion) · [Test List](04-test-driven-development-patterns.md#test-list)

---

## Duplication Between Dollar and Franc

### Committing the sin on purpose

Multiplication works for dollars. The mixed-currency test is still too big a step, so Beck picks a smaller one that moves toward it: francs should multiply too.

```ts
it("multiplies francs", () => {
  const five = new Franc(5);
  expect(five.times(2).equals(new Franc(10))).toBe(true);
  expect(five.times(3).equals(new Franc(15))).toBe(true);
});
```

The quickest way to green is shameless: copy `Dollar`, rename it `Franc`, and run the tests.

```ts
export class Franc {
  constructor(private readonly amount: number) {}
  times(multiplier: number): Franc {
    return new Franc(this.amount * multiplier);
  }
  equals(other: Franc): boolean {
    return this.amount === other.amount;
  }
}
```

Beck calls this out as a sin and does it anyway. The cycle has distinct phases, each with its own job. During the green phase, *any* code that passes is acceptable, including copy-paste. The cleanup comes in the refactor phase, and it isn't optional. Pausing the design work to get the bar green is fine. Leaving the duplication there is not. The list grows:

```markdown
- [ ] $5 + 10 CHF = $10 if rate is 2:1
- [x] $5 * 2 = $10
- [x] Make "amount" private
- [x] Dollar side effects?
- [ ] Money rounding?
- [x] equals()
- [ ] hashCode()
- [ ] Equal null
- [ ] Equal object
- [x] 5 CHF * 2 = 10 CHF
- [ ] Dollar/Franc duplication
- [ ] Common equals
- [ ] Common times
```

That is the meaning of "make it work, then make it right." Splitting the two isn't laziness. It recognizes that holding "does it pass?" and "is it clean?" in your head at the same moment is how people stall. See [Clean Code That Works](01-the-tdd-rhythm.md#clean-code-that-works).

### A common superclass

The cleanup starts with a common parent. Beck introduces `Money`, moves `amount` up as a protected field, and then works on `equals`, the easier of the two duplicated methods.

The technique is [Reconcile Differences](09-refactoring.md#reconcile-differences). You can't merge two methods that differ, so first make them identical, then delete one. The two `equals` methods differ only in their parameter types, so change both to accept `Money`:

```ts
export class Money {
  constructor(protected readonly amount: number) {}
  equals(other: Money): boolean {
    return this.amount === other.amount;
  }
}

export class Dollar extends Money {
  times(multiplier: number): Dollar {
    return new Dollar(this.amount * multiplier);
  }
}

export class Franc extends Money {
  times(multiplier: number): Franc {
    return new Franc(this.amount * multiplier);
  }
}
```

There's an honest moment here. Before moving `Franc.equals` up, Beck notices that francs have no equality tests. He copied the class but not the tests. Refactoring code that has no tests is how refactorings go quietly wrong, so he first writes the missing francs-equal-francs tests, then moves the code. Building a safety net *before* the refactoring it protects is a habit worth stealing.

### Apples and oranges

With `equals` in the superclass, the obvious question gets asked, and the answer is alarming:

```ts
it("does not equate francs and dollars", () => {
  expect(new Franc(5).equals(new Dollar(5))).toBe(false); // fails: true
});
```

Five francs equal five dollars. The smallest fix compares classes:

```ts
equals(other: Money): boolean {
  return (
    this.amount === other.amount && this.constructor === other.constructor
  );
}
```

Beck admits this is a little smelly. Using the runtime class to stand in for a domain concept ("which currency?") is a hack. The concept the domain actually wants is *currency*. But no test asks for currency yet, so he doesn't introduce it. He adds "Currency?" to the list and moves on. This is one of the subtler disciplines in the book: notice the better design, write it down, and wait until a test motivates it.

> **Patterns:** [Reconcile Differences](09-refactoring.md#reconcile-differences) · [Move Method](09-refactoring.md#move-method) · [Regression Test](05-red-bar-patterns.md#regression-test) · [Clean Code That Works](01-the-tdd-rhythm.md#clean-code-that-works)

### Moving times up (or trying to)

Next comes `times`. The two versions differ in two ways: their return types, and the class they construct. The return type is easy to reconcile. Both can return `Money`:

```ts
// Dollar
times(multiplier: number): Money {
  return new Dollar(this.amount * multiplier);
}
// Franc
times(multiplier: number): Money {
  return new Franc(this.amount * multiplier);
}
```

The constructors are the real difference, and they can't be reconciled while two classes exist. To make the `times` methods identical, the code needs a way to build "the same kind of money as me" without naming a subclass. That's what the next section works out. For now `equals` lives in `Money`, `times` has two nearly identical copies, and the list says so.

### The Rust detour: types instead of tests

Rust has no inheritance, so "move it to the superclass" isn't available. The idiomatic ways to remove duplication between `Dollar` and `Franc` are a generic struct or a single struct with a currency field. The generic version is worth a look because it changes what the apples-and-oranges test means:

```rust
use std::marker::PhantomData;

#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Usd;
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Chf;

#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Money<C> {
    amount: i64,
    currency: PhantomData<C>,
}

impl<C> Money<C> {
    pub fn new(amount: i64) -> Self {
        Money { amount, currency: PhantomData }
    }
    pub fn times(&self, multiplier: i64) -> Self {
        Money::new(self.amount * multiplier)
    }
}

// Money::<Chf>::new(5) == Money::<Usd>::new(5)
//   => error[E0308]: mismatched types
```

Comparing francs to dollars no longer compiles, so the test can't even be written. That's a real benefit, and in some domains (units of measure, say) it's exactly right. Here it's a trap. The goal on the list is to *add* dollars and francs, which takes a currency known at run time, and a type-level currency would have to be undone. The types-versus-tests trade-off is real: types rule out whole classes of bugs, and tests describe behavior the types can't express. Choose the encoding the next few tests will need, not the cleverest one available.

---

## Eliminating Subclasses

### Factory methods hide the subclasses

The tests mention `Dollar` and `Franc` everywhere. As long as they do, the subclasses can't be deleted. So Beck's first move is to decouple the tests from them with a [Factory Method](08-design-patterns.md#factory-method) on `Money`:

```ts
export abstract class Money {
  constructor(protected readonly amount: number) {}

  static dollar(amount: number): Money {
    return new Dollar(amount);
  }
  static franc(amount: number): Money {
    return new Franc(amount);
  }

  abstract times(multiplier: number): Money;

  equals(other: Money): boolean {
    return (
      this.amount === other.amount && this.constructor === other.constructor
    );
  }
}
```

```ts
it("multiplies", () => {
  const five = Money.dollar(5);
  expect(five.times(2).equals(Money.dollar(10))).toBe(true);
  expect(five.times(3).equals(Money.dollar(15))).toBe(true);
});
```

`times` becomes abstract in `Money` so that the factory's return type `Money` still supports it. Look at what changed. The tests now talk only to `Money`. The subclasses are an implementation detail, and implementation details can be deleted without touching the tests. Writing tests against the narrowest public surface is what keeps them *structure-insensitive*, to use the vocabulary Beck added later.

### Currency, one small step at a time

Now the concept that has been waiting on the list gets a test:

```ts
it("knows its currency", () => {
  expect(Money.dollar(1).currency).toBe("USD");
  expect(Money.franc(1).currency).toBe("CHF");
});
```

Beck's route to green is a little parade of small steps, and every one of them leaves the tests green:

1. Give each subclass a getter that returns its literal: `"USD"` in `Dollar`, `"CHF"` in `Franc`. That is Fake It again, with the subclass standing in for the constant.
2. Replace each getter with a field set in the subclass constructor. The two implementations now have the same shape.
3. Move the field up to `Money` and make it a constructor parameter.
4. Have the subclass constructors pass the literal through, and then have the *factory methods* pass it: `new Dollar(amount, "USD")`.
5. Have each `times` call the factory method instead of its own constructor: `return Money.dollar(this.amount * multiplier)`.

Somewhere in this sequence Beck stops and asks whether he should keep going or let the code sit. He's in the middle of a refactoring that isn't motivated by a failing test. He keeps going because each step is small and the bar stays green. That's the right test for whether to continue a refactoring: are you still getting feedback, and is the code getting clearer? It isn't about whether a test demanded it.

Migrating from "currency is the class" to "currency is a field" is an instance of [Migrate Data](09-refactoring.md#migrate-data): introduce the new representation next to the old one, move every user across, then delete the old one.

### Making the two times methods identical

The two `times` methods now read:

```ts
// Dollar
times(multiplier: number): Money {
  return new Dollar(this.amount * multiplier, this.currency);
}
// Franc
times(multiplier: number): Money {
  return new Franc(this.amount * multiplier, this.currency);
}
```

They differ only in which constructor they call. Beck tries the bold move. What if both construct a plain `Money`?

```ts
times(multiplier: number): Money {
  return new Money(this.amount * multiplier, this.currency);
}
```

That requires `Money` to be concrete, so `abstract` comes off. Then the tests go red. `equals` still compares constructors, and a `Money` is not a `Franc`. The failure message is unreadable (two objects, no description), so Beck adds a `toString` *without a test*. His reasoning: it affects only debug output, the risk is tiny, and he needs it right now to see what's happening.

```ts
toString(): string {
  return `${this.amount} ${this.currency}`;
}
```

Then comes the important part: **he backs out the change to get back to green before going further.** A refactoring that turns the bar red has stopped being a refactoring. It's a behavior change, and behavior changes start with a test. Once back on green, he writes the test that expresses the new rule:

```ts
it("compares by currency, not by class", () => {
  expect(new Money(10, "CHF").equals(new Franc(10, "CHF"))).toBe(true);
});
```

This one fails for the right reason, and the fix is the design that has been waiting all along:

```ts
equals(other: Money): boolean {
  return this.amount === other.amount && this.currency === other.currency;
}
```

Now both `times` methods can construct `Money`, the two copies are identical, and the method moves up. "Retreat to green, then write the test" is the most underrated habit in the book. It's a small cousin of [Do Over](05-red-bar-patterns.md#do-over): if a step went wrong, don't debug forward. Undo, take a smaller step, or write the test that makes the step safe.

> **Patterns:** [Factory Method](08-design-patterns.md#factory-method) · [Migrate Data](09-refactoring.md#migrate-data) · [Reconcile Differences](09-refactoring.md#reconcile-differences) · [Do Over](05-red-bar-patterns.md#do-over)

### The root of all evil: deleting the subclasses

`Dollar` and `Franc` now contain nothing but constructors. The factory methods can construct `Money` directly, which leaves no references to the subclasses, and they can be deleted:

```ts
export class Money {
  constructor(readonly amount: number, readonly currency: string) {}

  static dollar(amount: number): Money {
    return new Money(amount, "USD");
  }
  static franc(amount: number): Money {
    return new Money(amount, "CHF");
  }

  times(multiplier: number): Money {
    return new Money(this.amount * multiplier, this.currency);
  }
  equals(other: Money): boolean {
    return this.amount === other.amount && this.currency === other.currency;
  }
  toString(): string {
    return `${this.amount} ${this.currency}`;
  }
}
```

Beck then reviews the tests and deletes some. The franc multiplication test duplicates the dollar one now that there's only one class. The class-versus-currency equality test was scaffolding for a transition that's finished. Some tests are permanent specifications. Others exist to get you safely across a refactoring, and once you're across they're clutter. Deleting them is part of the job.

A few modern notes:

- **Currency as a type.** A TypeScript reader would reach for `type Currency = "USD" | "CHF"`, and that's a good instinct for a closed set. Beck keeps open strings because currencies are data, and new ones arrive without code changes. Either is defensible. Pick deliberately.
- **`amount` became public.** Beck made `amount` package-visible in Java because the coming `Bank` code needs it. Here it's `readonly` and public. Read-only public fields on a value object are fine, because no one can mutate them.
- **Rust gets here in one step.** With no inheritance to unwind, the natural Rust code was always going to be one struct with a currency:

```rust
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub struct Money {
    amount: i64,
    currency: &'static str,
}

impl Money {
    pub fn dollar(amount: i64) -> Self {
        Money { amount, currency: "USD" }
    }
    pub fn franc(amount: i64) -> Self {
        Money { amount, currency: "CHF" }
    }
    pub fn times(self, multiplier: i64) -> Money {
        Money { amount: self.amount * multiplier, ..self }
    }
}

#[test]
fn francs_are_not_dollars() {
    assert_ne!(Money::franc(5), Money::dollar(5));
}
```

That doesn't make the Java detour wasted. Beck's subclasses were a stand-in, the simplest representation he could test with before he knew what the domain needed. The detour shows that TDD can safely *undo* a structural decision once the tests reveal it was a placeholder. In real codebases you'll inherit placeholders you didn't choose, and the same moves get you out.

---

## Addition and the Expression Metaphor

### A fresh list

With multiplication finished and the subclasses gone, Beck rewrites the list. The scaffolding items are crossed off, and the mixed-currency test is back on top:

```markdown
- [ ] $5 + 10 CHF = $10 if rate is 2:1
- [ ] $5 + $5 = $10
```

He takes the smaller one first, and the obvious implementation passes:

```ts
it("adds the same currency", () => {
  const sum = Money.dollar(5).plus(Money.dollar(5));
  expect(sum.equals(Money.dollar(10))).toBe(true);
});
```

```ts
plus(addend: Money): Money {
  return new Money(this.amount + addend.amount, this.currency);
}
```

That's too easy, and it leads nowhere, because it can't stretch to dollars plus francs. The design question can't be dodged any longer: what *is* $5 + 10 CHF before you know the exchange rate?

### Choosing a metaphor

This is where Beck's experience shows. He says he has implemented multi-currency money many times, usually with a "money bag": a container that holds amounts in several currencies and converts on demand. This time he tries a different metaphor. **$5 + 10 CHF is an expression**, like `(2 + 3) × 5` in arithmetic. You can build expressions, combine them, and multiply them, and at the end you *reduce* the expression to a single currency using a set of exchange rates.

Who knows the rates? A bank. So the API sketch becomes "build an expression, then ask the bank to reduce it to dollars." Beck writes that sketch as a test, from the assertion backwards ([Assert First](04-test-driven-development-patterns.md#assert-first)): start with what you want to be true, then work out what objects you need to say it:

```ts
it("reduces a sum through the bank", () => {
  const five = Money.dollar(5);
  const sum: Expression = five.plus(five);
  const bank = new Bank();
  const reduced: Money = bank.reduce(sum, "USD");
  expect(reduced.equals(Money.dollar(10))).toBe(true);
});
```

Look at what this test commits to. There's an `Expression` type, `plus` returns one, and a `Bank` reduces expressions to `Money` in a target currency. None of that is implemented, and all of it is design. To get green, fake it:

```ts
export interface Expression {}

export class Money implements Expression {
  // ...
  plus(addend: Money): Expression {
    return new Money(this.amount + addend.amount, this.currency);
  }
}

export class Bank {
  reduce(_source: Expression, _to: string): Money {
    return Money.dollar(10);
  }
}
```

**A TypeScript warning.** In Java, an empty marker interface is a real type. In TypeScript, typing is structural, and an empty interface is satisfied by *everything*: numbers, strings, `{}`. `const e: Expression = 42` compiles. Linters flag empty interfaces for this reason. The fake is fine for one green bar, but get a real method onto `Expression` quickly, or the type checker isn't checking anything. Structural typing cuts both ways, and the next section shows the good side.

> **Patterns:** [Assert First](04-test-driven-development-patterns.md#assert-first) · [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) · [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation)

### Making it real: Sum

The fake `Money.dollar(10)` in `Bank.reduce` duplicates the test's `five.plus(five)`. Removing that duplication means `plus` has to return something that *remembers* its operands. Beck writes a test for that object:

```ts
it("plus returns a Sum", () => {
  const five = Money.dollar(5);
  const result = five.plus(five);
  expect(result).toBeInstanceOf(Sum);
  const sum = result as Sum;
  expect(sum.augend.equals(five)).toBe(true);
  expect(sum.addend.equals(five)).toBe(true);
});
```

Even Beck notes that this test is about implementation, not behavior. It pins down *how* `plus` represents a sum, not what reducing it yields. It's useful as a stepping stone, and it's the kind of test that breaks the moment the representation changes. Hold that thought. It comes back at the end.

```ts
export class Sum implements Expression {
  constructor(readonly augend: Money, readonly addend: Money) {}
}

// Money
plus(addend: Money): Expression {
  return new Sum(this, addend);
}
```

Then `Bank.reduce` gets real, crudely:

```ts
reduce(source: Expression, to: string): Money {
  const sum = source as Sum;
  return new Money(sum.augend.amount + sum.addend.amount, to);
}
```

and gets a test that reduces a hand-built sum directly:

```ts
it("reduces a sum", () => {
  const sum = new Sum(Money.dollar(3), Money.dollar(4));
  const result = new Bank().reduce(sum, "USD");
  expect(result.equals(Money.dollar(7))).toBe(true);
});
```

Next: what happens if you give the bank a plain `Money`?

```ts
it("reduces money", () => {
  const result = new Bank().reduce(Money.dollar(1), "USD");
  expect(result.equals(Money.dollar(1))).toBe(true);
});
```

Red, because the cast lied. The quick fix is a type check:

```ts
reduce(source: Expression, to: string): Money {
  if (source instanceof Money) return source;
  const sum = source as Sum;
  return new Money(sum.augend.amount + sum.addend.amount, to);
}
```

Green. The refactoring step then points at the smell: any time you check an object's class to decide what to do, the object should be deciding. Move the behavior onto the objects and give `Expression` its first real method:

```ts
export interface Expression {
  reduce(to: string): Money;
}

// Money
reduce(_to: string): Money {
  return this;
}

// Sum
reduce(to: string): Money {
  return new Money(this.augend.amount + this.addend.amount, to);
}

// Bank
reduce(source: Expression, to: string): Money {
  return source.reduce(to);
}
```

The conditional is gone, `Bank.reduce` is one line, and the empty interface has a real method. Pulling `reduce` into the shared interface is [Extract Interface](09-refactoring.md#extract-interface) plus [Move Method](09-refactoring.md#move-method), and the result is polymorphism replacing a conditional.

### The imposter insight

Step back and look at what just happened. `Sum` is not money, yet anywhere the code expects an `Expression` it behaves like money. The bank can't tell them apart. `Sum` is an [Imposter](08-design-patterns.md#imposter): a new object with the same protocol as an existing one, but a different implementation underneath. Beck presents the Imposter as one of the main ways TDD introduces variation into a design. When a test demands new behavior, you can often add an object that speaks the existing protocol instead of adding a conditional.

`Sum` is also on its way to becoming a [Composite](08-design-patterns.md#composite). Once its operands are `Expression`s rather than `Money`, sums can contain sums, and the client never needs to know how deep the tree goes. DDD calls this property closure of operations (see the `domain-driven-design` skill). `plus` takes an expression and returns an expression, so expressions can be combined freely without leaving the type.

TypeScript's structural typing makes the imposter almost free. Anything with the right methods *is* an `Expression`, no declaration needed. The `implements` clause is documentation plus a compile-time check, not a requirement.

Rust spells the same idea with a trait:

```rust
pub trait Expression {
    fn reduce(&self, to: &'static str) -> Money;
}

impl Expression for Money {
    fn reduce(&self, _to: &'static str) -> Money {
        *self
    }
}

pub struct Sum {
    augend: Money,
    addend: Money,
}

impl Expression for Sum {
    fn reduce(&self, to: &'static str) -> Money {
        Money { amount: self.augend.amount + self.addend.amount, currency: to }
    }
}

pub struct Bank;

impl Bank {
    pub fn reduce(&self, source: &dyn Expression, to: &'static str) -> Money {
        source.reduce(to)
    }
}
```

> **Patterns:** [Imposter](08-design-patterns.md#imposter) · [Composite](08-design-patterns.md#composite) · [Extract Interface](09-refactoring.md#extract-interface) · [Move Method](09-refactoring.md#move-method)

---

## Reduce and the Bank

### Converting currency, the ugly way first

Reduction so far ignores rates. The next test brings them in, and its numbers make the conversion obvious ([Evident Data](04-test-driven-development-patterns.md#evident-data)): two francs at two francs per dollar is one dollar.

```ts
it("reduces francs to dollars at the bank's rate", () => {
  const bank = new Bank();
  bank.addRate("CHF", "USD", 2);
  const result = bank.reduce(Money.franc(2), "USD");
  expect(result.equals(Money.dollar(1))).toBe(true);
});
```

The quickest way to green puts the rate in the wrong place, on purpose:

```ts
// Money
reduce(to: string): Money {
  const rate = this.currency === "CHF" && to === "USD" ? 2 : 1;
  return new Money(this.amount / rate, to);
}
```

Beck says plainly that this is wrong: money shouldn't know exchange rates. That's the bank's job. But it's green, and the duplication (the `2` in the code and the `2` in `addRate`) shows where to go next. The bank needs to reach `Money.reduce`, so it becomes a parameter, which is [Add Parameter](09-refactoring.md#add-parameter):

```ts
export interface Expression {
  reduce(bank: Bank, to: string): Money;
}

// Money
reduce(bank: Bank, to: string): Money {
  const rate = bank.rate(this.currency, to);
  return new Money(this.amount / rate, to);
}

// Bank
reduce(source: Expression, to: string): Money {
  return source.reduce(this, to);
}
```

At first `Bank.rate` holds the same hard-coded conditional. That's fine: the ugliness is now in the right object, and the next step replaces it with a real table.

### The rate table, and a learning test

The bank needs a map from (from, to) pairs to rates. Beck's Java version uses a small `Pair` value object as the key. Because it's a hash key, it needs `equals` and `hashCode`. That's the `hashCode` item from the list coming due. He writes a hash code that returns a constant, notes that it makes every lookup a linear scan, and decides that's fine for a table with a handful of entries. It's correct, it's simple, and the list remembers it.

Before settling on a key, he checks a language question he isn't sure of (whether Java arrays compare by value) by writing a quick test against the language itself. That is a [Learning Test](05-red-bar-patterns.md#learning-test): an executable question about code you didn't write. The TypeScript version of the question is just as worth asking:

```ts
it("Map compares object keys by reference", () => {
  const rates = new Map<{ from: string; to: string }, number>();
  rates.set({ from: "CHF", to: "USD" }, 2);
  expect(rates.get({ from: "CHF", to: "USD" })).toBeUndefined();
});
```

The test passes, which tells you that two structurally equal objects are different keys. In TypeScript, the easy way out is a string key:

```ts
export class Bank {
  private readonly rates = new Map<string, number>();

  addRate(from: string, to: string, rate: number): void {
    this.rates.set(`${from}->${to}`, rate);
  }

  rate(from: string, to: string): number {
    if (from === to) return 1;
    const rate = this.rates.get(`${from}->${to}`);
    if (rate === undefined) throw new Error(`No rate from ${from} to ${to}`);
    return rate;
  }

  reduce(source: Expression, to: string): Money {
    return source.reduce(this, to);
  }
}
```

Rust needs no learning test here. Tuples implement `Eq` and `Hash` field by field, so a `HashMap<(&str, &str), i64>` keyed by `(from, to)` just works. The final Rust code in the retrospective uses exactly that, with no `Pair` class and no hand-written hash.

### Identity rates

The first time the map-based `rate` runs, a test that reduced dollars to dollars fails: there's no ("USD", "USD") entry. The hard-coded fake had quietly handled that case (`: 1`), and the generalization lost it. Beck makes the rule explicit with its own test:

```ts
it("has an identity rate", () => {
  expect(new Bank().rate("USD", "USD")).toBe(1);
});
```

This is a small, perfect example of why fakes and the tests that replace them should line up. When a fake handles a case by accident, generalizing can silently drop it. The test you write afterwards turns an accident into a specification.

**Two deliberate departures from the book.** First, the missing-rate case. Beck's Java returns whatever the map yields, which fails with a null-pointer error. Here a missing rate throws a named error, and you'd pin that down with an [Exception Test](07-green-bar-and-xunit-patterns.md#exception-test). In production Rust you'd return `Result<Money, MissingRate>` rather than panicking. Second, division. The book uses integer amounts and integer division, and "Money rounding?" stays on the list to the end. JavaScript `number` is a binary float, so `0.1 + 0.2` will eventually embarrass you. Real money code uses integer minor units, `bigint`, or a decimal library, and a property-based test (fast-check, proptest) asserting that reducing `a + b` equals reducing `a` plus reducing `b` would surface rounding drift quickly.

> **Patterns:** [Add Parameter](09-refactoring.md#add-parameter) · [Learning Test](05-red-bar-patterns.md#learning-test) · [Evident Data](04-test-driven-development-patterns.md#evident-data) · [Regression Test](05-red-bar-patterns.md#regression-test)

---

## Mixed Currencies

### The test that started it all

Fourteen chapters in, the first item on the list finally becomes a test:

```ts
it("adds dollars and francs", () => {
  const fiveBucks = Money.dollar(5);
  const tenFrancs = Money.franc(10);
  const bank = new Bank();
  bank.addRate("CHF", "USD", 2);
  const result = bank.reduce(fiveBucks.plus(tenFrancs), "USD");
  expect(result.equals(Money.dollar(10))).toBe(true);
});
```

It fails, and thanks to `toString` the failure is readable: the result is `15 USD`. `Sum.reduce` adds the raw amounts (5 + 10) and ignores the fact that ten of them are francs. The fix is one line of insight: a sum reduces by reducing its *operands* first.

```ts
// Sum
reduce(bank: Bank, to: string): Money {
  const amount =
    this.augend.reduce(bank, to).amount + this.addend.reduce(bank, to).amount;
  return new Money(amount, to);
}
```

Green. The original goal from chapter 1 passes. Beck doesn't stop there, though, because the types are still narrower than the design.

### Generalizing from the leaves

`Sum` still holds `Money` operands, and `Money.plus` still accepts only `Money`. So sums can't contain sums, and the composite is only half-built. Beck generalizes one declaration at a time, letting the compiler say what to do next:

1. Change `Sum`'s fields from `Money` to `Expression`. They're only used through `reduce`, which `Expression` has.
2. Change the parameter of `Money.plus` to `Expression`.
3. Change `Money.times` to return `Expression`. This is the step that matters for composition. In TypeScript you can keep `Money` as the declared return type, since an implementing class may narrow its return type. That keeps `Money.dollar(5).times(2).equals(...)` compiling in the tests.
4. Change the test's local variables from `Money` to `Expression`.

At step 4 the compiler objects: `Expression` has no `plus`. Add it to the interface. Now `Sum` has to implement it. No test demands that yet, so Beck stubs it and adds a list item:

```ts
export interface Expression {
  reduce(bank: Bank, to: string): Money;
  plus(addend: Expression): Expression;
}

// Sum
plus(_addend: Expression): Expression {
  throw new Error("TODO: Sum.plus");
}
```

A stub that throws is better than one that returns `null`, which is what Java code of that era tended to do. A throwing stub can't fail silently three calls later.

Generalizing from the leaves inward, one declaration per green bar, is how you widen a type without a big-bang change. The compiler acts as a [Test List](04-test-driven-development-patterns.md#test-list) you don't have to write down.

> **Patterns:** [One Step Test](05-red-bar-patterns.md#one-step-test) · [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation) · [Composite](08-design-patterns.md#composite)

### Abstraction, finally: Sum.plus and Sum.times

Now the stub gets a test. Adding money to a sum should give the obvious total:

```ts
it("adds money to a sum", () => {
  // same fiveBucks, tenFrancs, and CHF->USD 2:1 bank as the mixed test
  const sum = new Sum(fiveBucks, tenFrancs).plus(fiveBucks);
  expect(bank.reduce(sum, "USD").equals(Money.dollar(15))).toBe(true);
});
```

```ts
// Sum
plus(addend: Expression): Expression {
  return new Sum(this, addend);
}
```

Then multiplication. Multiplying a sum multiplies each operand:

```ts
it("multiplies a sum", () => {
  const sum = new Sum(fiveBucks, tenFrancs).times(2);
  expect(bank.reduce(sum, "USD").equals(Money.dollar(20))).toBe(true);
});
```

```ts
export interface Expression {
  reduce(bank: Bank, to: string): Money;
  plus(addend: Expression): Expression;
  times(multiplier: number): Expression;
}

// Sum
times(multiplier: number): Expression {
  return new Sum(this.augend.times(multiplier), this.addend.times(multiplier));
}
```

Both tests repeat the mixed test's setup line for line (two moneys, a bank, a rate). In the book they're written out in full, and the repetition is the cue for a [Fixture](07-green-bar-and-xunit-patterns.md#fixture): move it into `beforeEach`. Beck notes the duplication and leaves it, and the final suite below cleans it up.

### The test Beck deleted

One item remains: "$5 + $5 should return a `Money`, not a `Sum`". The idea is an optimization. Adding two amounts in the same currency shouldn't need a tree. Beck writes the test, which has to inspect the *type* of the result, and then can't find a clean implementation that the test motivates. So he deletes it. The test was about representation, not behavior, and no observable result depended on it.

Modern vocabulary makes the call easy to defend. A test that asserts `instanceof Money` is *structure-sensitive* in the Test Desiderata sense: it would break under a refactoring that changes no behavior. If the optimization ever matters (say, deep trees in a hot path), a benchmark or a property test is a better way to motivate it. The earlier "plus returns a Sum" test has the same weakness. It was a useful stepping stone, and in a production suite you might retire it now that the reduction tests cover the behavior.

### The Rust stage: where trait objects start to hurt

Doing this generalization with Rust trait objects works, and it's instructive about why:

```rust
pub trait Expression {
    fn reduce(&self, bank: &Bank, to: &'static str) -> Money;
    fn plus(self: Box<Self>, addend: Box<dyn Expression>) -> Box<dyn Expression>;
    fn times(self: Box<Self>, multiplier: i64) -> Box<dyn Expression>;
}

pub struct Sum {
    augend: Box<dyn Expression>,
    addend: Box<dyn Expression>,
}

impl Expression for Sum {
    fn reduce(&self, bank: &Bank, to: &'static str) -> Money {
        let amount =
            self.augend.reduce(bank, to).amount + self.addend.reduce(bank, to).amount;
        Money { amount, currency: to }
    }
    fn plus(self: Box<Self>, addend: Box<dyn Expression>) -> Box<dyn Expression> {
        Box::new(Sum { augend: self, addend })
    }
    fn times(self: Box<Self>, multiplier: i64) -> Box<dyn Expression> {
        let Sum { augend, addend } = *self;
        Box::new(Sum {
            augend: augend.times(multiplier),
            addend: addend.times(multiplier),
        })
    }
}
```

It compiles, and the tests pass. But every call site boxes (`Box::new(Money { .. })`), `Money` has to implement the same three boxed methods, and you can't `assert_eq!` two trait objects without extra machinery. The friction is feedback. In Rust, a closed set of expression shapes wants to be an `enum`, and that's where the final design goes.

---

## Retrospective

Beck ends Part I by stepping back from the code to ask what happened, using numbers where he has them. The subsections below follow his retrospective, then add the final design and what's worth keeping two decades on.

### What's next?

Is the code finished? Not quite, and Beck says so. A few list items are still open: rounding, the `$5 + $5` optimization, the constant hash code. There's also one more bit of duplication he points to: `Money.plus` and `Sum.plus` are identical (`new Sum(this, addend)`). In 2002-era Java an interface couldn't hold an implementation, so removing it meant turning `Expression` into an abstract class, and he leaves it. In TypeScript you could use a shared base class or a free function. In Rust's enum version, shown below, it's naturally a single method.

The more general lesson is the question he asks: *what tests are missing?* He suggests looking for untested behavior and for code that isn't pulling its weight. In this design, "is `Bank.rate` too simple, or too clever?" counts as a good question. TDD gets you a suite you trust. It doesn't tell you when you're done. That remains a judgment.

### Metaphor

The most striking claim in the retrospective is about metaphor. Beck reports that, having written money code many times, this version (built around expressions rather than a money bag) came out different, and simpler, than any of his earlier attempts. TDD did not *produce* the expression metaphor. Beck chose it from experience. What TDD did was make trying it cheap. The tests described behavior, not structure, so a different internal metaphor could be tried without rewriting them. Mechanical refactorings polish a design. Metaphor *picks* one, and it moves the result far more than any single refactoring. Hunting for a better metaphor is design work that no test will do for you.

### JUnit usage

Beck kept a log of his test runs while writing Part I. The numbers he reports amount to this: well over a hundred runs over the course of the example, usually only a minute or so apart, and many much closer together. That's the empirical shape of TDD: not occasional verification, but a nearly continuous stream of small checks.

Today, watch mode makes that the default rather than a discipline: `vitest --watch`, `cargo watch -x test` or `bacon`, and IDE test runners that re-run on save. The lesson carries over directly. If your suite takes long enough that you hesitate to run it, you'll run it less, take bigger steps, and lose the feedback the method depends on. Keep the inner-loop suite fast enough that running it costs nothing.

### Code metrics

Beck compares the finished model code with the test code. Roughly:

| Measure | Model code | Test code |
| --- | --- | --- |
| Classes | about 5 (`Money`, `Sum`, `Bank`, `Pair`, `Expression`) | 1 test class |
| Lines | about 90 | about 90 |
| Cyclomatic complexity | about 1 per method | 1 per method |
| Lines per method | about 4 | about 6 |

Two observations stand out. First, there's about as much test code as model code, which is typical for TDD and alarming only if you think of tests as overhead rather than as the specification. Second, the model has almost no branching. The conditionals that could have existed (is it a `Sum` or a `Money`? which currency pair?) became polymorphism (`Expression.reduce`) or data (the rate table). The one remaining `if` is the identity rate. Low complexity wasn't a target. It's what the refactoring step tends to produce when you keep moving conditionals onto objects.

### Process

The cycle Beck followed for every test is the one he summarizes in the book's preface:

1. Add a little test.
2. Run all the tests and see the new one fail.
3. Make a little change.
4. Run all the tests and see them all pass.
5. Refactor to remove duplication.

Looking back, the striking thing is how much of the design arrived during step 5. Steps 1–4 produced fakes, copies, casts, and a hard-coded exchange rate. Every abstraction in the final design (`Money` as one class, currency as data, `Expression`, `Sum`, the bank's rate table) arrived during refactoring, and every one of them was removing duplication. Most often that was duplication between the test and the code.

### Test quality

Beck is careful not to oversell. Tests written this way are a by-product of design, and they don't replace other testing: performance, load, security, and usability all need their own work. He looks at two measures of how good the TDD suite is anyway:

- **Statement coverage.** The Money tests cover every statement. TDD tends to give you that for free, because no line gets written without a failing test asking for it. Beck also points out that you can improve the ratio of tests to code by *removing* code. Simpler logic needs fewer tests to cover it.
- **Defect insertion.** He describes a tool for that era's Java, Jester, that deliberately changes the code to check whether some test notices. That's mutation testing before it went mainstream. Today it's Stryker for TypeScript and cargo-mutants for Rust, and running either on a TDD'd codebase is a humbling and useful check that your assertions are as strong as your coverage suggests.

### One last review

Beck closes the retrospective with three things he hopes the reader takes from the example:

1. **Three ways to get to green:** [Fake It](07-green-bar-and-xunit-patterns.md#fake-it), [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate), and [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation).
2. **Removing duplication between test and code drives the design.** The fakes made it visible, and the refactoring turned it into abstractions.
3. **You control the gap between tests.** Shrink the steps when the road is slippery, and lengthen them when traction is good.

### The final design

```mermaid
classDiagram
    class Expression {
        <<interface>>
        +reduce(bank, to) Money
        +plus(addend) Expression
        +times(multiplier) Expression
    }
    class Money {
        +amount
        +currency
        +dollar(amount)$ Money
        +franc(amount)$ Money
        +equals(other) boolean
    }
    class Sum {
        +augend: Expression
        +addend: Expression
    }
    class Bank {
        -rates
        +addRate(from, to, rate)
        +rate(from, to) number
        +reduce(source, to) Money
    }
    Expression <|.. Money
    Expression <|.. Sum
    Sum o-- "2" Expression : operands
    Bank ..> Expression : reduces
    Money ..> Bank : asks for rate
```

The shape is small enough to keep in your head. `Money` is a value object and the leaf of the tree. `Sum` is the composite and the imposter. `Expression` is the protocol both speak. `Bank` owns the rates and starts the reduction. Responsibility moves in a loop: the bank asks an expression to reduce itself, and money asks the bank for a rate. That's a small double dispatch, and it keeps rates out of `Money` and money arithmetic out of `Bank`.

### The final code in TypeScript

```ts
// money.ts
export interface Expression {
  reduce(bank: Bank, to: string): Money;
  plus(addend: Expression): Expression;
  times(multiplier: number): Expression;
}

export class Money implements Expression {
  constructor(readonly amount: number, readonly currency: string) {}

  static dollar(amount: number): Money {
    return new Money(amount, "USD");
  }
  static franc(amount: number): Money {
    return new Money(amount, "CHF");
  }

  times(multiplier: number): Money {
    return new Money(this.amount * multiplier, this.currency);
  }
  plus(addend: Expression): Expression {
    return new Sum(this, addend);
  }
  reduce(bank: Bank, to: string): Money {
    return new Money(this.amount / bank.rate(this.currency, to), to);
  }
  equals(other: Money): boolean {
    return this.amount === other.amount && this.currency === other.currency;
  }
  toString(): string {
    return `${this.amount} ${this.currency}`;
  }
}

export class Sum implements Expression {
  constructor(readonly augend: Expression, readonly addend: Expression) {}

  times(multiplier: number): Expression {
    return new Sum(this.augend.times(multiplier), this.addend.times(multiplier));
  }
  plus(addend: Expression): Expression {
    return new Sum(this, addend);
  }
  reduce(bank: Bank, to: string): Money {
    const amount =
      this.augend.reduce(bank, to).amount + this.addend.reduce(bank, to).amount;
    return new Money(amount, to);
  }
}

export class Bank {
  private readonly rates = new Map<string, number>();

  addRate(from: string, to: string, rate: number): void {
    this.rates.set(`${from}->${to}`, rate);
  }
  rate(from: string, to: string): number {
    if (from === to) return 1;
    const rate = this.rates.get(`${from}->${to}`);
    if (rate === undefined) throw new Error(`No rate from ${from} to ${to}`);
    return rate;
  }
  reduce(source: Expression, to: string): Money {
    return source.reduce(this, to);
  }
}
```

```ts
// money.test.ts
import { beforeEach, describe, expect, it } from "vitest";
import { Bank, Expression, Money, Sum } from "./money";

describe("Money", () => {
  const fiveBucks = Money.dollar(5);
  const tenFrancs = Money.franc(10);
  let bank: Bank;
  const inDollars = (e: Expression) => bank.reduce(e, "USD");

  beforeEach(() => {
    bank = new Bank();
    bank.addRate("CHF", "USD", 2);
  });

  it("multiplies", () => {
    expect(fiveBucks.times(2)).toStrictEqual(Money.dollar(10));
    expect(fiveBucks.times(3)).toStrictEqual(Money.dollar(15));
  });

  it("compares by amount and currency", () => {
    expect(Money.dollar(5).equals(Money.dollar(5))).toBe(true);
    expect(Money.dollar(5).equals(Money.dollar(6))).toBe(false);
    expect(Money.franc(5).equals(Money.dollar(5))).toBe(false);
  });

  it("adds the same currency", () => {
    expect(inDollars(fiveBucks.plus(fiveBucks))).toStrictEqual(Money.dollar(10));
  });

  it("reduces another currency at the bank's rate", () => {
    expect(inDollars(Money.franc(2))).toStrictEqual(Money.dollar(1));
  });

  it("has an identity rate", () => {
    expect(bank.rate("USD", "USD")).toBe(1);
  });

  it("adds mixed currencies", () => {
    expect(inDollars(fiveBucks.plus(tenFrancs))).toStrictEqual(Money.dollar(10));
  });

  it("adds money to a sum", () => {
    const sum = new Sum(fiveBucks, tenFrancs).plus(fiveBucks);
    expect(inDollars(sum)).toStrictEqual(Money.dollar(15));
  });

  it("multiplies a sum", () => {
    const sum = new Sum(fiveBucks, tenFrancs).times(2);
    expect(inDollars(sum)).toStrictEqual(Money.dollar(20));
  });
});
```

`toStrictEqual` is safe here because there's only one money class left, so class and fields together mean the same thing as `equals`, and the diffs on failure are far more readable. The dedicated equality test still exercises `equals` directly, since that's the domain's contract.

### The final code in Rust: an enum-based Expression

```rust
// src/lib.rs
use std::collections::HashMap;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub struct Money {
    amount: i64,
    currency: &'static str,
}

#[derive(Debug, Clone, PartialEq)]
pub enum Expression {
    Money(Money),
    Sum(Box<Expression>, Box<Expression>),
}

impl Money {
    pub fn dollar(amount: i64) -> Self {
        Money { amount, currency: "USD" }
    }
    pub fn franc(amount: i64) -> Self {
        Money { amount, currency: "CHF" }
    }
    pub fn times(self, multiplier: i64) -> Money {
        Money { amount: self.amount * multiplier, ..self }
    }
    pub fn plus(self, addend: impl Into<Expression>) -> Expression {
        Expression::from(self).plus(addend)
    }
}

impl From<Money> for Expression {
    fn from(money: Money) -> Self {
        Expression::Money(money)
    }
}

impl Expression {
    pub fn plus(self, addend: impl Into<Expression>) -> Expression {
        Expression::Sum(Box::new(self), Box::new(addend.into()))
    }
    pub fn times(self, multiplier: i64) -> Expression {
        match self {
            Expression::Money(m) => m.times(multiplier).into(),
            Expression::Sum(a, b) => (*a).times(multiplier).plus((*b).times(multiplier)),
        }
    }
    pub fn reduce(&self, bank: &Bank, to: &'static str) -> Money {
        let amount = match self {
            Expression::Money(m) => m.amount / bank.rate(m.currency, to),
            Expression::Sum(a, b) => a.reduce(bank, to).amount + b.reduce(bank, to).amount,
        };
        Money { amount, currency: to }
    }
}

#[derive(Default)]
pub struct Bank {
    rates: HashMap<(&'static str, &'static str), i64>,
}

impl Bank {
    pub fn add_rate(&mut self, from: &'static str, to: &'static str, rate: i64) {
        self.rates.insert((from, to), rate);
    }
    pub fn rate(&self, from: &'static str, to: &'static str) -> i64 {
        if from == to {
            return 1;
        }
        *self.rates.get(&(from, to)).unwrap_or_else(|| panic!("no rate {from} -> {to}"))
    }
    pub fn reduce(&self, source: &Expression, to: &'static str) -> Money {
        source.reduce(self, to)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn bank() -> Bank {
        let mut bank = Bank::default();
        bank.add_rate("CHF", "USD", 2);
        bank
    }

    #[test]
    fn multiplication() {
        assert_eq!(Money::dollar(5).times(2), Money::dollar(10));
        assert_eq!(Money::dollar(5).times(3), Money::dollar(15));
    }

    #[test]
    fn equality() {
        assert_eq!(Money::dollar(5), Money::dollar(5));
        assert_ne!(Money::dollar(5), Money::dollar(6));
        assert_ne!(Money::franc(5), Money::dollar(5));
    }

    #[test]
    fn reduce_money_different_currency() {
        let francs = Expression::from(Money::franc(2));
        assert_eq!(bank().reduce(&francs, "USD"), Money::dollar(1));
    }

    #[test]
    fn identity_rate() {
        assert_eq!(bank().rate("USD", "USD"), 1);
    }

    #[test]
    fn mixed_addition() {
        let sum = Money::dollar(5).plus(Money::franc(10));
        assert_eq!(bank().reduce(&sum, "USD"), Money::dollar(10));
    }

    #[test]
    fn sum_plus_money() {
        let sum = Money::dollar(5).plus(Money::franc(10)).plus(Money::dollar(5));
        assert_eq!(bank().reduce(&sum, "USD"), Money::dollar(15));
    }

    #[test]
    fn sum_times() {
        let sum = Money::dollar(5).plus(Money::franc(10)).times(2);
        assert_eq!(bank().reduce(&sum, "USD"), Money::dollar(20));
    }
}
```

The enum version makes a trade-off that Beck's interface version doesn't, and it's worth stating plainly. With an interface, adding a new kind of expression (a `Product`, a `Negation`) means writing one new class, and no existing code changes: the set of *variants* is open. With an enum, adding a new *operation* (`toString`, `simplify`) is one new `match`, and the set of variants is closed. Adding a variant means editing every `match`, though the compiler lists each one for you. That's the classic "expression problem," and the money example happens to sit right on top of it. Neither choice is wrong. The tests are identical either way, and that's the point: tests written against behavior let you change your mind about representation.

Notice also what the enum does to the leftover duplication from the retrospective. `Money.plus` and `Sum.plus` were identical in TypeScript. In Rust there's a single `Expression::plus`, and `Money::plus` is a one-line conversion into it. The "$1 + $1 returns Money" optimization becomes a match arm in a smart constructor. Different languages leave different leftovers.

### On the size of the steps

Most readers' first reaction to Part I is that the steps are absurdly small. Returning `10`? Moving `5 * 2` from a field initializer into a method, as its own step? Beck anticipates the objection. The steps are small *to show that they can be*. When he's confident he takes bigger ones, and he does so visibly in later chapters, where several changes go in between test runs. The skill being taught isn't "always take tiny steps." It's *being able to* take tiny steps when you need to: when a test fails unexpectedly, when you don't understand the code, when you're tired. A developer who can only take big steps has no recovery move when a big step fails. That's the "gears" idea in [Step Size](01-the-tdd-rhythm.md#step-size), and it's tied directly to [Managing Fear](01-the-tdd-rhythm.md#managing-fear). Small steps are what you do when you're unsure, and the method's job is to make uncertainty survivable.

Two modern pressures push on this. Fast tooling (watch mode, incremental compilation) makes small steps nearly free, which argues for taking them more often than you think you need to. AI code generation pushes the other way: it hands you large steps whether you asked for them or not. The test list and "one test at a time" matter *more* when code arrives in bulk, because they're how you check that the bulk does what one test at a time would have made it do. That is the heart of Beck's later [Canon TDD](11-beyond-the-book.md) restatement, and [TCR](11-beyond-the-book.md) pushes it to the extreme by reverting any change that doesn't pass.

### What a modern reader should take away

- **The test list is your working memory.** Write it first, add to it constantly, and let it hold your doubts so your head doesn't have to. Beck's list in Part I captures every design worry (side effects, hash codes, rounding) the moment it appears and resolves each one on its own schedule.
- **Fake It isn't cheating, as long as you refactor.** It separates "make it work" from "make it right." The second rule, removing duplication between test and code, is what turns the fake into a design.
- **Turn discomfort into a test.** Degenerate objects, francs equaling dollars, the identity rate: each began as a feeling and ended as an executable expectation.
- **When a refactoring goes red, retreat.** Get back to green, write the test that makes the change safe, then make the change.
- **Delete scaffolding tests and structural tests.** Tests that fix a representation (`instanceof Sum`, `$1 + $1` returns `Money`) helped Beck move, then got in the way. Keep the tests that describe behavior.
- **Metaphor beats mechanics.** The biggest improvement in Part I came from choosing "expression" over "money bag," and that choice came from experience, not from the cycle. TDD makes it cheap to try a metaphor. It doesn't hand you one.
- **Emergent design has a designer.** It would be easy to read Part I as "the design fell out of the tests." It didn't. Beck steered every refactoring with taste and with experience of earlier attempts. What the tests give you is the safety to steer boldly and the feedback to know when you've steered wrong.
- **Know your language's equality and typing.** Vitest's `toEqual` ignores classes, TypeScript's empty interfaces accept anything, JavaScript maps compare object keys by reference, and Rust derives `Eq` and `Hash` together. Every one of those facts shows up in this tiny example. A [Learning Test](05-red-bar-patterns.md#learning-test) is the cheapest way to check what you're not sure of.
- **Don't ship float money.** The book leaves rounding on the list. You shouldn't.

Part II turns the same method on the testing framework itself; see [The xUnit Example](03-the-xunit-example.md). Then Part III names everything you just watched happen.

---

[← Back to Overview](00-overview.md)
