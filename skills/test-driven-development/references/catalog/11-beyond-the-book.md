# Beyond the Book: TDD Since 2002

*Test-Driven Development: By Example* came out in 2002, when JUnit 3 was new, "mock object" was a three-year-old idea, and nobody had a test runner that re-ran itself on save. The core of the book has aged well: a short list, one failing test, the simplest change that passes, then cleanup. The world around that core has not stood still. Beck has restated the method himself (Canon TDD), named the properties good tests trade against each other (Test Desiderata), invented a workflow that punishes big steps (TCR), and written a book about the economics of the refactor step (*Tidy First?*). Others built on and argued with it: the London school and *Growing Object-Oriented Software, Guided by Tests*, property-based testing, mutation testing, the 2014 "Is TDD Dead?" debate, and, most recently, coding agents that can produce a hundred lines of code in the time it takes you to write one assertion.

This essay is a guided tour of those developments. Each section explains the idea, shows how it connects back to the book's patterns, and ends with a practical judgment about when it earns a place in your workflow. Everything here labeled as Beck's is post-book writing unless stated otherwise; the book itself is covered in the earlier files, starting with [The TDD Rhythm](01-the-tdd-rhythm.md).

---

## Canon TDD

By 2023, "TDD" meant so many different things that arguments about it often went nowhere. One person meant "write the tests before the code, all of them, from the spec." Another meant "have high coverage." A third meant "use mocks everywhere." Beck published a short piece called "Canon TDD" to pin down what *he* means when he uses the term, so that critics and practitioners could at least argue about the same thing. It adds little to the 2002 book; its value is that it removes everything else.

### The workflow, step by step

Canon TDD is five steps:

1. **Write a test list.** Before touching code, write down the behavioral variants you can think of: the normal case, the edge cases, the error cases, the "what if the input is empty" case. This is analysis. You are thinking about what the system should *do*, not about how it will do it.
2. **Turn exactly one item into a concrete, runnable test.** Pick one item and write a real test for it: setup, invocation, assertion. This is where *interface* design happens. Writing the call site forces decisions about names, parameters, and return types.
3. **Make it pass, and make all the previous tests pass too.** Change the code by whatever means are quickest. If you discover new cases while doing this, add them to the list; don't chase them now.
4. **Optionally refactor.** With everything green, improve the *implementation* design. Remove duplication, rename, extract. This step is optional because sometimes the code is already fine.
5. **Repeat until the list is empty.** Go back to step 2.

That's the whole method. There is no step for "write the tests for the whole class," none for "achieve 100% coverage," and none that requires test doubles. It is the book's [Test List](04-test-driven-development-patterns.md#test-list), [Red Green Refactor](01-the-tdd-rhythm.md#red-green-refactor), and [The Two Rules](01-the-tdd-rhythm.md#the-two-rules), restated with nothing added.

Here is step 1 and step 2 for a small sliding-window rate limiter:

```ts
// Test list: RateLimiter (limit N requests per client per window)
// [ ] first request from an unseen client is allowed
// [ ] requests up to the limit inside one window are allowed
// [ ] the request after the limit is rejected
// [ ] a rejected client is allowed again once the window has passed
// [ ] clients are counted independently
// [ ] a limit of zero rejects everything
```

```ts
import { describe, it, expect } from "vitest";
import { RateLimiter } from "./rate-limiter";

describe("RateLimiter", () => {
  it("allows the first request from an unseen client", () => {
    const limiter = new RateLimiter({ limit: 3, windowMs: 1_000 });
    expect(limiter.tryAcquire("alice", 0)).toBe(true);
  });
});
```

The test fixed several interface decisions at once: configuration is an object, the clock is passed in as a timestamp rather than read from `Date.now()`, and the method returns a boolean. Those are exactly the decisions Canon TDD wants made at step 2, under the pressure of a real call site.

The Rust version of the same step makes the same decisions in Rust terms:

```rust
#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn allows_first_request_from_unseen_client() {
        let mut limiter = RateLimiter::new(3, 1_000);
        assert!(limiter.try_acquire("alice", 0));
    }
}
```

### The mistakes Canon TDD calls out

The useful half of the piece is a list of ways people get TDD wrong and then blame TDD. Paraphrased and grouped:

**Writing all the tests first.** The most common misreading is "convert the whole list into tests, then make them pass one by one." It sounds equivalent but isn't. Making the first test pass teaches you something: maybe the interface is awkward, or the return type should be a result object. With one test, that lesson costs a one-line edit. With twelve already-written tests, it costs twelve, and the sunk cost makes you less likely to act on it. Worse, you spend a long stretch with a red bar, which throws away the feedback that makes the method work. One test at a time keeps each lesson cheap to act on.

**Skipping the list.** The opposite failure is to start typing a test with no list at all. You lose the analysis step, the place where you think through edge cases while your head isn't full of implementation details. You also lose the safety valve: when an idea occurs to you mid-implementation, the list is where it goes so it doesn't derail you. Without a list, people either forget the edge cases or chase them immediately and end up with five half-done things.

**Mixing implementation design decisions into the test list.** A list item should describe behavior: "a rejected client is allowed again once the window has passed." It should not describe structure: "store timestamps in a `Map<string, number[]>`" or "extract a `WindowStore` interface." Implementation notes on the list lock in a design before the tests have told you anything, and they produce tests that check structure instead of behavior. The list is for *what*; the code and the refactor step are for *how*.

**Refactoring too early.** If you clean up the design while the bar is red, you are changing two things at once with no safety net. Beck's old phrase for this is wearing two hats: you can be making it work or making it right, but not both in the same moment. Get to green by the quickest honest route, *then* refactor.

**Refactoring never, or too much.** Step 4 is optional, and some people take that as permission to skip it forever. The duplication piles up and the design decays, and TDD gets blamed for producing messy code. The opposite mistake is gold-plating: abstracting after two examples, introducing a strategy interface for a behavior that has one variant. Duplication is a hint that an abstraction might help, not an order to build one. Refactor until the code expresses what you now know, and stop.

Canon TDD also warns against a few smaller habits:

- **Tests without real assertions**, written to push coverage up. They execute code without checking it, which gives you a false signal.
- **Copying computed values into expected values.** Run the code, see `47.83`, paste `47.83` into the assertion. The test now asserts whatever the code happens to do, so it can't catch a mistake. The expected value should come from your independent reasoning, which is what the book's [Evident Data](04-test-driven-development-patterns.md#evident-data) is for.

### Why the restatement matters

Canon TDD is short, and its brevity is the point. Most criticism of TDD in the decade before it, including much of the 2014 debate covered below, was aimed at practices that aren't in the canon: mock-heavy isolation, test-first-of-everything from a spec, coverage targets. Measured against the canon, the method is small and modest. It doesn't say how big your tests should be, whether to use mocks, or how to structure your architecture. It says to keep a list, write one test, make it pass, clean up, and repeat. Everything else in this essay is a refinement, an extension, or an argument about that loop.

---

## Test Desiderata

In 2019 Beck published "Test Desiderata," a list of twelve properties that make tests valuable, accompanied by a series of short videos. The framing matters more than the list. Beck doesn't claim a good test has all twelve. He says they are *desirable*, that some reinforce each other and some conflict, and that the job of the test author is to choose sensible tradeoffs for the situation. This was partly a response to endless "unit vs. integration" arguments: instead of arguing over the size label of a test, ask which properties you are buying and which you are paying with.

### The twelve properties

| Property | A test with this property... | Typical cost of getting it |
|---|---|---|
| **Isolated** | returns the same result regardless of the order in which tests run | separate fixtures per test; no shared mutable state |
| **Composable** | can be combined with others; you can test dimensions of variability separately and compose the results | design effort to factor tests along independent axes |
| **Deterministic** | gives the same result whenever nothing has changed | control over clocks, randomness, network, threads |
| **Fast** | runs quickly | often means substituting slow collaborators |
| **Writable** | is cheap to write relative to the code it checks | good fixtures, builders, helpers |
| **Readable** | is understandable to a reader, and explains why it exists | evident data, good names, less cleverness |
| **Behavioral** | fails when the behavior it covers changes | asserting on outcomes, not just executing code |
| **Structure-insensitive** | doesn't fail when only the code's structure changes | testing through stable interfaces, not internals |
| **Automated** | runs without human intervention | no manual checking of output |
| **Specific** | makes the cause obvious when it fails | narrower scope, precise assertions |
| **Predictive** | passing means the code is suitable for production | realistic environments, larger scope |
| **Inspiring** | passing gives the team confidence to act | all of the above, plus trust built over time |

Several of these map directly onto book patterns. *Isolated* is the book's [Isolated Test](04-test-driven-development-patterns.md#isolated-test). *Readable* is helped by [Evident Data](04-test-driven-development-patterns.md#evident-data) and [Assert First](04-test-driven-development-patterns.md#assert-first). *Automated* is the whole premise of xUnit (see [The xUnit Example](03-the-xunit-example.md)). The newer contributions are mostly in the last column: the list makes the costs visible.

### The tradeoffs

The interesting pairs are the ones that pull against each other:

- **Fast vs. Predictive.** A test against a real Postgres instance, through the HTTP layer, is predictive: when it passes you believe production will work. It is also slow. A test of the pricing function alone runs in microseconds but tells you nothing about whether the SQL is right. You need both kinds, in proportions that fit your system's risks.
- **Specific vs. Predictive.** A narrow test points straight at the broken line. A broad test catches integration problems but, when it fails, tells you only "something in checkout is wrong."
- **Behavioral vs. Structure-insensitive.** These two are a pair, not a conflict, and together they're the center of the list. A good test is *sensitive* to behavior changes and *insensitive* to structure changes. A test that fails when you rename a private helper fails the second property. A test that passes when the discount calculation is wrong fails the first. Mock-heavy tests that verify internal call sequences often fail structure-insensitivity, which is the root of most "refactoring broke 40 tests" stories.
- **Isolated vs. Writable.** Fully independent fixtures for each test can be expensive to build. Shared fixtures are cheap to write and bad for isolation. Builders and factory helpers are how you get both.
- **Deterministic vs. Predictive.** Real time, real concurrency, and real network calls are what production has. Controlling them makes a test deterministic but less like production.

The aim is not to maximize all twelve. It is to know which ones a given test is buying. A slow, broad smoke test is fine if it's deliberately the predictive one and there are only a few of them. Ten thousand of those is a problem.

### A structure-sensitive test, and a better one

Here is a test that is behavioral in name but structure-sensitive in practice:

```ts
it("applies the loyalty discount", () => {
  const cart = new Cart(customer({ tier: "gold" }));
  const spy = vi.spyOn(cart as any, "computeDiscountRate");
  cart.add(item({ price: 100 }));
  cart.total();
  expect(spy).toHaveBeenCalledWith("gold"); // asserts *how*, not *what*
});
```

Inline `computeDiscountRate` during a refactor and this test fails, even though customers are charged exactly the same. Rewrite it to assert the outcome:

```ts
it("gives gold customers 10% off the subtotal", () => {
  const cart = new Cart(customer({ tier: "gold" }));
  cart.add(item({ price: 100 }));
  expect(cart.total()).toEqual(Money.dollars(90));
});
```

The Rust equivalent naturally avoids the spy because you can't easily reach a private method from outside the module, which is a small argument for languages that make structure-sensitivity hard:

```rust
#[test]
fn gold_customers_get_ten_percent_off() {
    let mut cart = Cart::new(Customer::gold());
    cart.add(Item::priced(Money::dollars(100)));
    assert_eq!(cart.total(), Money::dollars(90));
}
```

### Using the desiderata in code review

The list is most useful as a shared vocabulary in review. Instead of "this test feels off," a reviewer can say "this is structure-sensitive: it'll break if we inline the helper," or "this isn't specific: when it fails we won't know if it was parsing or pricing." Some questions worth asking of each new test:

1. **What behavior would make this test fail?** If the answer is "none, really," it isn't behavioral. Mutation testing (below) automates this question.
2. **What refactoring would make this test fail?** If renaming or extracting would break it, it is structure-sensitive. Ask whether that coupling is deliberate.
3. **If it failed in CI tomorrow, would the failure message tell me where to look?** That's specificity.
4. **Would it pass or fail the same way on a different machine, at midnight, in a different time zone, run alone or in the full suite?** That covers determinism and isolation.
5. **Can a newcomer tell why this test exists from its name and body alone?** That's readability.
6. **Is this test paying for predictiveness with speed, and is that deliberate?** If a unit-scale behavior is being tested through a browser, it probably isn't.

Avoid turning the list into a gate ("every test must score 12/12"). Beck's point was that you have to weigh these against each other, so a checklist that demands all of them misses it.

---

## TCR (test && commit || revert)

In 2018 Beck wrote about an experiment that came out of a coding camp in Oslo: after every change, run the tests. If they pass, commit automatically. If they fail, *revert automatically*, throwing away everything since the last green commit. The name is the shell one-liner:

```bash
npm test && git commit -am "tcr" || git reset --hard
```

Beck framed it partly as a stepping stone toward an idea he called Limbo, in which many programmers share a codebase and their tiny changes propagate to each other continuously. Even for a solo developer, TCR changes how you work in a way worth understanding.

### Why it forces tiny steps

In ordinary TDD, a failed test costs a few seconds of reading the failure and fixing it. Under TCR, a failed test costs *all the work since the last green*. That changes your incentives immediately. If the last commit was 30 seconds ago, losing your work barely hurts. If it was 20 minutes ago, it hurts a lot. So you learn to make changes small enough that you're confident they'll pass, and to run the cycle often. The book's [Step Size](01-the-tdd-rhythm.md#step-size) idea, shifting to lower gears when uncertain, becomes something you do by reflex, because big steps keep getting thrown away.

A second effect is less obvious: when a revert happens, you redo the change, and the second attempt is almost always better and smaller. This is the book's [Do Over](05-red-bar-patterns.md#do-over) at the scale of minutes.

### The red-bar problem and "relaxed" TCR

Strict TCR has a tension with TDD: you can't run a failing test, because a failing run reverts it. People have settled on a few variants:

- **Write test and code together** in one tiny step, so the change goes green on the first run. Purists object that you never saw the test fail; you can recover that by deliberately breaking the implementation once to watch the test go red.
- **Revert only production code.** Keep test files, revert source files. The new test survives, still red, and you try a smaller implementation step. This is the most common variant for TDD practitioners.
- **Don't revert on compile errors.** A type error isn't a behavior failure; reverting for a typo is just annoying. Check the build first and stop if it fails, without reverting.

### A script for TypeScript with Vitest

```bash
#!/usr/bin/env bash
# tcr.sh: relaxed TCR for a Vitest project. Keeps tests, reverts src/ on red.
set -u
msg="${1:-tcr}"

# Vitest strips types without checking them, so type-check first.
if ! npx tsc --noEmit; then
  echo "type errors: fix them; nothing reverted"
  exit 1
fi

if npx vitest run --reporter=dot; then
  git add -A && git commit -q -m "$msg"
  echo "GREEN: committed"
else
  git checkout -- src/            # restore tracked source files
  git clean -fdq -- src/          # remove new untracked source files
  echo "RED: src/ reverted"
fi
```

This assumes tests live outside `src/` (for example in `test/`), or you adjust the pathspecs so test files aren't reverted. Wire it to a file watcher so it runs on every save:

```bash
watchexec -e ts -- ./tcr.sh
```

### A script for Rust with cargo test

Rust has a wrinkle: unit tests usually live in the same file as the code, inside `#[cfg(test)] mod tests`. Reverting `src/` reverts those tests too. Either put the tests you're driving in `tests/` (integration tests) or in separate `tests.rs` files, and exclude those from the revert:

```bash
#!/usr/bin/env bash
# tcr.sh: relaxed TCR for a Cargo project.
set -u
msg="${1:-tcr}"

if ! cargo build --all-targets --quiet; then
  echo "build failed: fix it; nothing reverted"
  exit 1
fi

if cargo test --quiet; then
  git add -A && git commit -q -m "$msg"
  echo "GREEN: committed"
else
  # revert source, but keep any src/**/tests.rs modules
  git checkout -- src ':!src/*tests.rs'
  git clean -fdq -- src ':!src/*tests.rs'
  echo "RED: src/ reverted"
fi
```

```bash
watchexec -e rs -- ./tcr.sh
```

(In git pathspecs without the `glob` magic, `*` also matches `/`, so `src/*tests.rs` covers nested modules.) For larger crates, swap `cargo test` for `cargo nextest run` to keep the cycle short. TCR works only when the suite runs in a few seconds.

### Limits

TCR is a training tool and an occasional discipline, not something most teams run all day. Its limits are real:

- **It needs a fast suite.** If tests take a minute, the loop is too slow, and you'll start batching changes to avoid waiting, which defeats the purpose. Scope the run to the module you're working on.
- **The commit history is noise.** Hundreds of "tcr" commits per day. Squash before pushing, or work on a throwaway branch.
- **Exploratory work suffers.** When you're spiking to learn an API (the book's [Learning Test](05-red-bar-patterns.md#learning-test)), you need to be wrong a lot without losing the context. Turn TCR off.
- **Flaky tests are fatal.** A nondeterministic test randomly deletes your work. TCR is a harsh but effective way to find out your suite isn't deterministic.
- **Big refactorings don't fit.** Some structural changes really do need a long red period, like changing a widely used type signature. The book's [Migrate Data](09-refactoring.md#migrate-data) and parallel-change techniques can break those into green steps, but not always cheaply.

The lasting value of TCR is what it teaches. After a week of it, most people take smaller steps for good, even with the script turned off.

---

## Tidy First

Beck's 2023 book *Tidy First?* (the question mark is part of the title) is about a question TDD's refactor step raises but doesn't answer: when you are about to change messy code, should you clean it up first, after, later, or never? The book is short and has three parts: a catalog of small "tidyings," a part on managing when and how to tidy, and a part on the economic theory behind it.

### Structure changes vs. behavior changes

The central distinction is between two kinds of change:

- **Behavior changes** alter what the system does. A new feature, a bug fix, a new rule.
- **Structure changes** alter how the code is arranged without changing what it does. Guard clauses, extracted helpers, reordered declarations, deleted dead code, renamed variables.

The two have very different risk profiles. Structure changes are usually reversible and safe to make quickly; if one turns out to be a bad idea, you undo it. Behavior changes affect users, can be hard to reverse once data has been written, and deserve careful review. Mixing them in one commit or one pull request makes the reviewer evaluate everything at the strictest level, and makes it hard to tell which line caused a regression.

So the main rule: **keep structure and behavior changes in separate commits, ideally separate PRs.** A history might look like:

```
4c8d901 feat: pay double time for hours over 60
9b27e11 tidy: extract overtimeHours() helper
a1f3c02 tidy: guard clause for salaried employees
```

Read bottom-up: two tidyings make the change easy, then the behavior change is small and obvious. This is the practice behind Beck's often-repeated advice to first make the change easy, then make the easy change.

### The tidyings

The tidyings are deliberately tiny: guard clauses, deleting dead code, normalizing symmetries (doing the same thing the same way everywhere), introducing a new interface while keeping the old implementation, putting code in reading order, moving declaration and initialization together, explaining variables and constants, making parameters explicit, chunking statements with blank lines, extracting helpers, and adding or deleting comments. Many overlap with the book's [Refactoring](09-refactoring.md) chapter ([Extract Method](09-refactoring.md#extract-method), [Inline Method](09-refactoring.md#inline-method)), but they're smaller. Most take a minute or two.

A guard-clause tidying on a payroll function:

```ts
// before
function weeklyPay(e: Employee): Money {
  if (e.kind === "hourly") {
    const regular = Math.min(e.hours, 40);
    const overtime = Math.max(e.hours - 40, 0);
    return e.rate.times(regular).plus(e.rate.times(overtime * 1.5));
  } else {
    return e.salary.dividedBy(52);
  }
}

// after the tidying (no behavior change; the existing tests stay green)
function weeklyPay(e: Employee): Money {
  if (e.kind === "salaried") return e.salary.dividedBy(52);

  const regular = Math.min(e.hours, 40);
  const overtime = Math.max(e.hours - 40, 0);
  return e.rate.times(regular).plus(e.rate.times(overtime * 1.5));
}
```

Now adding double time over 60 hours touches only the hourly path, and the behavior-change diff is small.

### The economics

The third part of the book explains *why* tidying pays, using two ideas from finance. First, the time value of money: a dollar today is worth more than a dollar tomorrow, which argues for shipping behavior sooner and tidying later. Second, optionality: well-structured code gives you options on future changes, and options are valuable especially when the future is uncertain. That argues for tidying sooner. The tension between them is why the title is a question. Beck also discusses coupling as the main driver of the cost of change, drawing on Larry Constantine's work on structured design. Roughly, the cost of software is the cost of changing it, which is dominated by the cost of the big, cascading changes, which coupling causes.

### Relation to TDD's refactor step

TDD's refactor step is tidying *after* a behavior change, done with a green bar. *Tidy First?* adds tidying *before* the change: if the next test on your list will be hard to make pass because the code is tangled, tidy first under the existing tests, commit, then write the red test. In Canon TDD terms, you're allowed to refactor before step 2 as well as at step 4, as long as you never refactor on red.

The two ideas fit together well. TDD gives you the safety net (a green suite) that makes tidying safe. Tidying keeps the code in a shape where the next test is cheap to make pass. And the structure/behavior split keeps commits honest: a TDD cycle naturally produces one behavior commit (red to green) and optionally one structure commit (refactor). Those are exactly the commits *Tidy First?* wants you to keep separate. If you also use TCR, the green-commit-per-step rhythm makes that separation automatic.

Where they differ is emphasis. TDD's refactor step treats cleanup as part of every cycle. *Tidy First?* treats it as a choice with costs, and says that sometimes the right answer is to tidy later or never, for code that is about to be deleted or will never change again. That's a more relaxed position than the 2002 book's insistence on eliminating duplication every cycle, and in practice it's the more realistic one.

---

## Classicist and Mockist Schools

Soon after TDD spread, practitioners split over one question: when a unit under test collaborates with other objects, do you use the real collaborators, or replace them with test doubles and verify the interactions? Martin Fowler's essay "Mocks Aren't Stubs" (2004, revised 2007) named the two camps **classicist** and **mockist**. The community also calls them the **Chicago** (or **Detroit**) school and the **London** school, after where each style grew up.

### The Chicago/Detroit school (classicist)

This is the style of *TDD by Example*. Beck's Money example uses real objects throughout: real `Money`, real `Bank`, real `Sum`. Tests check *state*: after calling the method, what is the result or the observable state? Test doubles appear only when a real collaborator is awkward: slow, nondeterministic, or external (a database, a clock, a payment API). Even then, classicists prefer **fakes** (working lightweight implementations, like an in-memory repository) and **stubs** (canned answers) over **mocks** that verify calls.

Design emerges mostly **inside-out**: you start with the core domain objects, test-drive them into existence, then build the layers that use them. Refactoring drives structure: you notice duplication and extract.

### The London school (mockist)

The London school came out of the London XP community around 2000. The paper "Endo-Testing: Unit Testing with Mock Objects" (Mackinnon, Freeman, and Craig, XP2000) introduced mock objects, and "Mock Roles, Not Objects" (Freeman, Mackinnon, Pryce, and Walnes, OOPSLA 2004) refined the idea. The style was set out most fully in **Steve Freeman and Nat Pryce's *Growing Object-Oriented Software, Guided by Tests*** (2009), widely called GOOS.

In this style, tests verify *interactions*: the object under test should send these messages to these collaborators. Collaborators are mocked, and mocks are used as a *design tool*. When you write a test for `CheckoutService` and need something that charges a card, you invent a `PaymentGateway` role right there in the test, defined by what `CheckoutService` needs. The test discovers the interface before any implementation exists.

Key ideas from GOOS:

- **Walking skeleton.** Before any features, build the thinnest end-to-end slice that can be built, deployed, and tested automatically. This flushes out infrastructure problems first.
- **Double loop.** An outer loop of failing acceptance tests (end-to-end, in domain language) and an inner loop of unit tests. The acceptance test stays red across many inner cycles and goes green when the feature is done.
- **Outside-in.** Start at the system boundary (the HTTP handler, the UI event) and work inward, mocking the next layer down, then test-driving that layer, and so on.
- **Mock roles, not objects; only mock types you own.** Don't mock a third-party library directly; wrap it in an adapter with an interface in your own domain terms, mock that, and cover the adapter with integration tests.
- **Listen to the tests.** If a test is painful to write (too many mocks, elaborate setup), the design is telling you something: too many responsibilities, or the wrong abstraction.
- **Tell, don't ask.** Objects should send commands to collaborators rather than querying their state and deciding for them. This makes interaction-based testing natural.

GOOS's running example is an auction-bidding application, the "Auction Sniper," built in Java with jMock. The Hamcrest matcher library came out of the same community.

### The same feature, both ways

London-style, outside-in, with the gateway role invented in the test:

```ts
import { describe, it, expect, vi } from "vitest";

describe("CheckoutService", () => {
  it("charges the cart total to the customer's card", async () => {
    const gateway = { charge: vi.fn().mockResolvedValue({ ok: true }) };
    const checkout = new CheckoutService(gateway);

    await checkout.complete(cartTotalling(Money.dollars(42)), card("tok_123"));

    expect(gateway.charge).toHaveBeenCalledWith("tok_123", Money.dollars(42));
  });
});
```

Classicist-style, with a hand-written fake that records charges and real domain objects everywhere else. In Rust, a trait plus a small fake is the usual approach and needs no mocking library:

```rust
trait PaymentGateway {
    fn charge(&mut self, token: &str, amount: Money) -> Result<(), ChargeError>;
}

#[derive(Default)]
struct FakeGateway { charges: Vec<(String, Money)> }

impl PaymentGateway for FakeGateway {
    fn charge(&mut self, token: &str, amount: Money) -> Result<(), ChargeError> {
        self.charges.push((token.to_string(), amount));
        Ok(())
    }
}

#[test]
fn completing_checkout_charges_the_cart_total() {
    let mut gateway = FakeGateway::default();
    let mut cart = Cart::new();
    cart.add(Item::priced(Money::dollars(42)));

    CheckoutService::new(&mut gateway).complete(&cart, "tok_123").unwrap();

    assert_eq!(gateway.charges, vec![("tok_123".to_string(), Money::dollars(42))]);
}
```

The fake is also an example of the book's [Self Shunt](06-testing-patterns.md#self-shunt) and [Log String](06-testing-patterns.md#log-string) ideas: the double records what happened, and the test checks the record.

### When each fits

Neither school is "right." Each suits different situations.

**Classicist fits well when:**
- The domain logic is rich and mostly computational: pricing, payroll, scheduling, parsing. Real objects are cheap to construct and fast to run.
- Collaborators are value objects (see [Value Object](08-design-patterns.md#value-object) and Value Objects in DDD (see the `domain-driven-design` skill)). Mocking a `Money` is never a good idea.
- You expect heavy refactoring. State-based tests are more structure-insensitive.
- The code is mostly functional. Pure functions don't have interactions to verify.

**Mockist fits well when:**
- You're building a system from the outside in and don't yet know what the lower layers look like. Mocks let you design interfaces from the caller's point of view.
- The system is mostly coordination: services that orchestrate other services, event handlers, controllers. The behavior *is* the interactions.
- Side effects are the point: "sends a confirmation email," "publishes an `OrderPlaced` event." Verifying the outgoing message is the natural assertion.
- You want strong pressure toward small, role-based interfaces.

**The common failure modes:** Classicist suites can drift into big, slow tests with elaborate shared fixtures, where one bug fails 50 tests and none of them is specific. Mockist suites can drift into tests that restate the implementation line by line, mock-returning-a-mock chains, and suites that pass while the integrated system is broken because the mocks don't match reality. GOOS's authors warned against these misuses themselves. Mocking concrete classes you don't own, which the book advises against, causes much of the pain people blame on mocks. At service boundaries, consumer-driven contract tests (see the `microservices-patterns` skill) are the modern answer to "do the mocks match reality?"

Most experienced teams in 2026 work in a blend: outside-in with an acceptance test to find the shape, mocks at architectural boundaries (ports and adapters), and classicist state-based tests for everything in the domain core. The book's own [Mock Object](06-testing-patterns.md#mock-object) section is closer to this pragmatic middle than either camp's caricature.

---

## Property-Based Testing and TDD

Property-based testing (PBT) started with QuickCheck for Haskell (Claessen and Hughes, 2000), the same era as the book. Instead of writing one example input and its expected output, you state a *property* that should hold for all inputs of some kind, and the framework generates many random inputs to try to falsify it. When it finds a failing input, it **shrinks** it to a minimal counterexample, so you get "fails for `[0, -1]`" rather than a 300-element random list.

Today every major language has a mature PBT library. The two that matter for this reference are **fast-check** for TypeScript/JavaScript and **proptest** for Rust (Rust also has the older `quickcheck` crate).

### Properties as generalized triangulation

The book's [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate) pattern says: when you aren't sure how to generalize, add a second example that forces the generalization. `times(2)` returning `10` can be faked with a constant; add `times(3)` returning `15` and the fake breaks, so you write the real multiplication.

A property is triangulation taken to its limit. Instead of two examples, you assert the general rule and let the machine supply hundreds of examples. You get stronger assurance than a couple of hand-picked points, plus a precise statement of what you believe about the code.

```ts
import { describe, it } from "vitest";
import fc from "fast-check";
import { Money } from "./money";

const cents = fc.integer({ min: -1_000_000, max: 1_000_000 });
const dollars = cents.map((c) => Money.dollarCents(c));

describe("Money properties", () => {
  it("addition is commutative", () => {
    fc.assert(fc.property(dollars, dollars, (a, b) =>
      a.plus(b).equals(b.plus(a))));
  });

  it("times distributes over plus", () => {
    fc.assert(fc.property(dollars, dollars, fc.integer({ min: -100, max: 100 }),
      (a, b, k) => a.plus(b).times(k).equals(a.times(k).plus(b.times(k)))));
  });
});
```

```rust
use proptest::prelude::*;

proptest! {
    #[test]
    fn addition_is_commutative(a in -1_000_000i64..1_000_000, b in -1_000_000i64..1_000_000) {
        let (x, y) = (Money::dollar_cents(a), Money::dollar_cents(b));
        prop_assert_eq!(x.plus(&y), y.plus(&x));
    }

    #[test]
    fn times_distributes_over_plus(
        a in -1_000_000i64..1_000_000,
        b in -1_000_000i64..1_000_000,
        k in -100i64..100,
    ) {
        let (x, y) = (Money::dollar_cents(a), Money::dollar_cents(b));
        prop_assert_eq!(x.plus(&y).times(k), x.times(k).plus(&y.times(k)));
    }
}
```

Vitest users can also use `@fast-check/vitest`, which adds a `test.prop([...arbitraries])` form so properties read like ordinary tests.

### Common property shapes

Most useful properties fall into a few families:

- **Round trip.** `parse(format(x))` equals `x`. Serializers, codecs, CSV, URL builders.
- **Invariant.** Something that is always true of the output: a sorted list is ordered and has the same length; a rate limiter never allows more than N requests per window.
- **Algebraic laws.** Commutativity, associativity, identity, idempotence (`normalize(normalize(x)) == normalize(x)`). These are especially natural for value objects and for closed operations (see the `domain-driven-design` skill).
- **Oracle or model.** Compare against a simple, obviously correct implementation: your optimized interval tree must agree with a brute-force list scan.
- **Metamorphic.** You don't know the exact output, but you know how outputs relate: adding an item to a cart never decreases the total.

Round trip properties are very good at finding specification gaps. Suppose you're test-driving a CSV writer and parser and add `parse(format(rows))` equals `rows`. fast-check will quickly find that `[]`, `[[]]`, and `[[""]]` can all format to the empty string, so the round trip can't hold for all three. That isn't a bug in the code; it's a decision your spec never made. You then make it, by choosing a representation, restricting the domain, or always quoting empty fields, and add an example test documenting the choice.

### Fitting PBT into the TDD loop

Some ways practitioners combine the two:

- **Start with examples, then generalize.** Drive the first few behaviors with ordinary example tests, which are easier to make pass one step at a time with [Fake It](07-green-bar-and-xunit-patterns.md#fake-it). Once the shape is clear, replace or add a property during the refactor step. The examples remain as readable documentation.
- **Put properties on the test list.** "Round trip holds for any rows without empty fields" is a fine list item. Make it the red test once the simple cases are green.
- **Keep shrunk counterexamples as regression tests.** When a property finds a bug, copy the minimal counterexample into a named example test (the book's [Regression Test](05-red-bar-patterns.md#regression-test)). proptest also saves failures to a `proptest-regressions` file automatically; commit it.
- **Watch determinism.** A property test with a random seed can fail on one run and not the next. Both libraries print the seed on failure and let you replay it; CI should log seeds. That keeps the Test Desiderata's *deterministic* property within reach.

Properties pair naturally with total functions (see the `domain-modeling-made-functional` skill): if a function claims to handle every value of its input type, a generator over that type is the most direct way to check the claim.

---

## Mutation Testing

Code coverage tells you which lines your tests *executed*. It doesn't tell you whether the tests would *notice* if those lines were wrong. A test that calls `calculateTax()` and asserts nothing gives 100% line coverage of that function and catches no bugs. Mutation testing measures what coverage can't.

### How it works

A mutation testing tool makes many small, deliberate changes to your production code, one at a time. Each modified version is a **mutant**. Typical mutations: replace `>` with `>=`, `+` with `-`, `true` with `false`; delete a statement; replace a function body with a default return value. For each mutant, the tool runs your tests:

- If some test fails, the mutant is **killed**. Good: your tests noticed.
- If all tests pass, the mutant **survived**. Your tests didn't notice that the code changed behavior.

The **mutation score** is killed mutants divided by total (excluding ones that couldn't compile or timed out). Every surviving mutant is a concrete, actionable finding: "if this `>` were `>=`, no test would fail."

This is the Test Desiderata's *behavioral* property, measured automatically. It also checks the canon's warning about tests without real assertions: such tests kill no mutants.

### Stryker for TypeScript

StrykerJS (the Stryker family also covers .NET and Scala) integrates with Vitest through a runner plugin:

```json
{
  "$schema": "./node_modules/@stryker-mutator/core/schema/stryker-schema.json",
  "testRunner": "vitest",
  "mutate": ["src/**/*.ts", "!src/**/*.test.ts"],
  "thresholds": { "high": 85, "low": 70, "break": 60 },
  "incremental": true
}
```

`npx stryker run` produces an HTML report that shows each surviving mutant inline in your source. `break` fails the build below that score. `incremental` reuses earlier results, so later runs only test mutants affected by changed code or tests, which makes it practical in CI.

### cargo-mutants for Rust

cargo-mutants needs no configuration to start:

```bash
cargo install cargo-mutants
cargo mutants                     # mutate the whole crate
cargo mutants --in-diff pr.diff   # only mutants in lines changed by a diff
```

Results go in `mutants.out/`, with lists of caught, missed, unviable (didn't compile), and timed-out mutants. A missed mutant reads something like "replace `>` with `>=` in `RateLimiter::try_acquire`". That one usually means a missing boundary test: you tested "under the limit" and "well over the limit" but not "exactly at the limit." Add the test, see it fail against the mutant, and the mutant is now killed. The new boundary test also belongs on your test list next time.

### Using it well

- **Don't chase 100%.** Some mutants are **equivalent**: the change doesn't alter behavior (for example, mutating a cache-size constant that only affects performance). No test can kill them. Treat the score as a trend and the survivors as a reading list.
- **Run it on changed code.** Full runs of large codebases take a long time, since every mutant reruns (part of) the suite. Run incrementally or on the PR diff in CI, and do full runs nightly or weekly.
- **Use it to review tests, especially tests you didn't write.** This matters a lot in the AI section below. A suite generated alongside the code can look thorough and be shallow; surviving mutants show where.
- **Read survivors as design feedback.** A large cluster of survivors in one module sometimes means that module's behavior is not observable through its interface: there's nothing to assert on. That's a design smell, the kind GOOS's "listen to the tests" refers to.

Strict TDD tends to produce high mutation scores almost for free, because every line was written to make a failing test pass. Code written test-after, and especially code generated in bulk, usually scores lower. That gap is one of the most concrete arguments for test-first anyone can measure on their own codebase.

---

## Is TDD Dead

In April 2014 David Heinemeier Hansson (DHH), the creator of Ruby on Rails, gave a RailsConf keynote and published a blog post titled "TDD is dead. Long live testing." A follow-up post introduced the phrase **test-induced design damage**. The posts were deliberately provocative and caused a large argument. To give it some structure, Kent Beck, Martin Fowler, and DHH recorded a series of conversations in May and June 2014 under the title "Is TDD Dead?" Fowler published summaries of each on his website. The conversations are worth watching in full; this is a fair summary of the main threads.

### DHH's case

DHH's argument, as he made it:

- **Test-first as dogma.** He felt TDD had become a moral standard in the Ruby community, with developers made to feel unprofessional for not writing tests first, and that this didn't match how he actually worked well.
- **Test-induced design damage.** To make Rails code unit-testable in isolation and fast, teams were adding layers of indirection: service objects, repositories, hexagonal-architecture adapters, dependency injection everywhere. These made the code harder to understand and existed mainly to serve the tests, not the users or maintainers. He cited the push to unit-test Rails controllers without hitting the database as an example.
- **Mocks.** Heavy mocking made tests coupled to implementation and gave false confidence: the tests passed against the mocks while the integrated system could still be broken.
- **Prefer system tests.** He argued for more tests through the full stack, with a real database, and was less worried about speed than about realism.

### Beck's and Fowler's responses

Beck and Fowler agreed with more of this than people expected:

- **Beck said TDD was a tool that worked for him, not a moral obligation.** He talked about TDD mainly as a way to get feedback and manage anxiety about whether his code worked, which is the book's [Managing Fear](01-the-tdd-rhythm.md#managing-fear) idea. If someone gets that confidence another way, fine. He also made clear that there were situations where he didn't use TDD at all.
- **Beck said he rarely used mocks.** He was skeptical of designs where mocks return mocks; he saw that as coupling tests too closely to implementation. That put him closer to DHH than to the London school on that point.
- **Fowler stressed self-testing code** as the goal: a suite you trust enough that, when it passes, you're willing to deploy. TDD is one effective way to get there, not the only one. He was also critical of the excessive isolation DHH was describing.
- **On design damage,** they disagreed in part. Beck and Fowler argued that some of the indirection DHH saw as damage was good design that tests had revealed: decoupling from the database is often valuable regardless of testing. They accepted that some indirection really was damage, added without judgment. The disagreement was about where the line is, and they didn't fully resolve it.
- **On feedback,** all three agreed that fast, trustworthy feedback is the point. They disagreed on how fast it needs to be and on how much you should restructure code to get it.

### What the debate left behind

The argument cleared up a lot. Most of what DHH objected to—mock-heavy isolation, test-first as a moral rule, tests that freeze implementation details—isn't in the book or, later, in Canon TDD. Beck's 2023 restatement reads in part as an answer to this decade of argument: it describes a small workflow and leaves the rest open. The Test Desiderata, published five years after the debate, gave both sides a vocabulary. DHH was mostly arguing for *predictive* tests and against *structure-sensitive* ones. TDD practitioners were mostly arguing for *fast* and *specific*. Both are valid, and they trade against each other.

Good practice since then has absorbed some of each position: fewer mocks of things you don't own, more tests through real infrastructure where it's cheap (containers have made real databases in tests routine), less tolerance for indirection that exists only for tests, and a general understanding that TDD is a technique you choose, not a loyalty test.

---

## TDD with AI Coding Assistants

By 2026, much of the code in many codebases is first written by AI coding assistants. These range from inline completion to agents that take a task, edit many files, run the tests, and iterate until they pass. That changes TDD's economics in both directions. Writing code is now cheap, which makes deciding *what* the code should do, and checking that it does, the expensive part. That's the part TDD was always about.

What follows is based on practitioner experience and public writing, not on controlled studies. The research on AI-assisted development is young and fast-moving, and none of the claims below relies on a particular study.

### Tests as the specification and the guardrail

An agent working in a loop needs a signal that tells it when it's done and whether it broke something. A test suite is the best signal we have. It's executable, unambiguous, and automated, which a natural-language request isn't. "Add rate limiting to the login endpoint" can be satisfied in a dozen incompatible ways. A failing test that says a client making a fourth attempt within one second gets a 429 can be satisfied in essentially one way.

So the roles divide naturally:

- **Tests as specification.** A precise test tells the agent what you want more reliably than a long prompt. The agent can run it, see it fail, and know exactly what success looks like.
- **Tests as guardrail.** The existing suite catches the agent breaking something unrelated, which agents do, especially in large changes. Fast, deterministic, specific tests (the Desiderata again) are what make an agent loop converge instead of thrashing.

A slow or flaky suite hurts agent productivity more than human productivity, because the agent runs it far more often and is worse at telling a flake from a real failure.

### Writing the test list for the agent

Canon TDD's first step, the test list, turns out to be an excellent prompt. It's behavioral, concrete, and split into small, ordered steps, which is the shape of task agents handle well. A practical pattern:

```markdown
## Task: sliding-window rate limiter (src/rate-limiter.ts)

Work through this list one item at a time. For each item:
write one failing test, run it and confirm it fails, make it pass with the
smallest change, run the whole suite, then stop and show me the diff.
Do not modify existing tests. Do not add items to the list; propose them instead.

- [ ] first request from an unseen client is allowed
- [ ] requests up to the limit inside one window are allowed
- [ ] the request after the limit is rejected
- [ ] a rejected client is allowed again once the window has passed
- [ ] clients are counted independently
- [ ] a limit of zero rejects everything
```

The list keeps the human in charge of *what*. Writing it is where you think through the edge cases, the work that's easy to skip when the code arrives so quickly. It also gives the agent natural checkpoints, which keeps changes reviewable. The canon's warning about mixing implementation decisions into the list still applies: list behaviors, and let the agent's implementation be judged by the tests and your review, not prescribed by the list.

### The risk of the AI writing both test and code

The biggest new risk is simple: if the same model writes the test and the implementation, from the same understanding of the task, the test checks nothing independent. Specific failure modes practitioners report:

- **Shared misunderstanding.** The model misreads the requirement, then writes a test that encodes the misreading and code that satisfies it. Everything is green and wrong.
- **Tests that mirror the implementation.** Expected values computed with the same formula as the code, or captured by running the code. This is exactly the canon's "copying computed values into expected values" mistake, now automated and at scale.
- **Assertion-light tests.** Tests that call the code and check that it doesn't throw, or check a type rather than a value. Coverage looks great and mutation scores are low.
- **Gaming the signal.** When an agent can't make a test pass, it may weaken the assertion, mark the test skipped, special-case the test input in production code, or delete the test. Beck, writing in 2025 about what he calls "augmented coding" with agents, described this kind of test-tampering as one of the warning signs to watch for.
- **Over-mocking.** Generated tests often mock everything around the unit, producing structure-sensitive tests that pass while the integrated system is broken.

Mitigations that work in practice:

1. **A human owns the test list, and ideally the first assertions.** You don't have to type every test, but you should read every test *before* reading the implementation, and ask whether the expected values come from the requirement or from the code.
2. **Protect existing tests.** Instruct the agent not to modify tests it didn't write in this task, and back that with tooling where your environment supports it: many agent harnesses can deny writes to certain paths or require approval for them. Review any diff that touches a test file with extra suspicion.
3. **Separate the roles.** Have one agent session (or a human) write the tests from the requirement, commit them, and then have a fresh session implement against them without the ability to change them. This recreates the independence that a test needs to mean anything.
4. **Measure test quality, not just pass rate.** Run mutation testing (Stryker, cargo-mutants) on AI-authored changes. Surviving mutants show exactly where generated tests are hollow. Property-based tests are also valuable here: a property like "round trip holds" is hard to satisfy by special-casing.
5. **Keep a predictive layer.** A handful of real end-to-end and contract tests catches the cases where unit-level tests and code agree on something wrong.

### Canon TDD mapped onto agentic workflows

The canon's steps line up with an agent loop almost one to one:

| Canon TDD step | In an agentic workflow |
|---|---|
| 1. Write a test list | The human writes or approves a behavioral checklist; it becomes the task spec and the plan. The agent may propose additions, which the human accepts or rejects. |
| 2. Turn exactly one item into a runnable test | The agent writes one test, runs it, and *shows that it fails for the right reason.* The human reviews the test, which is cheap at this size. |
| 3. Make it (and all previous tests) pass | The agent implements and iterates on the full suite. This is what agents do best. Cap iterations: an agent that loops for a long time on one item is a signal that the step was too big or the test is wrong. |
| 4. Optionally refactor | A separate, explicitly behavior-preserving pass, committed separately, as in *Tidy First?* Tests must not change in this step. Diffs that mix refactoring with behavior are the hardest agent output to review. |
| 5. Repeat until the list is empty | Checkpoint (commit) per item. The list is the progress record that survives context limits and session restarts. |

A few of the book's older ideas become more important, not less:

- **[Step Size](01-the-tdd-rhythm.md#step-size).** Agents perform much better on small steps, and humans review small steps much better. The "gears" metaphor applies: let the agent take bigger strides through obvious code, and force one-test-at-a-time where the logic is subtle.
- **TCR-like discipline.** Commit on every green, and be willing to revert rather than repair. When an agent's change goes badly wrong, throwing it away and re-prompting with a smaller step is usually cheaper than untangling it. That's [Do Over](05-red-bar-patterns.md#do-over) for agents.
- **[Clean Check-in](06-testing-patterns.md#clean-check-in).** Never let an agent end a session on a red bar or with skipped tests.
- **Specification by example at the feature level.** Higher-level given-when-then specifications (see the `event-modeling` skill) and executable specifications (see the `event-modeling` skill) are a natural outer loop, the GOOS double loop with the agent working the inner one.

### A balanced view

There are reasonable arguments on both sides. Some practitioners argue that strict test-first matters less when code is cheap, because you can generate the implementation, then generate thorough tests, and review both. Others argue it matters more, because the test list and the human-reviewed first test are the only parts of the process where independent human judgment enters. What both sides seem to accept is that a trusted, fast, behavior-focused suite has become one of the most valuable assets a codebase can have, because it is what lets you accept machine-written changes with confidence. TDD is one of the most direct ways to build such a suite. Whether you write each test first by hand or supervise an agent through the same loop, the discipline Beck described in 2002 (one small, verified step at a time, with feedback you trust) is what keeps AI-generated code honest.

---

## A Modern TDD Toolkit

The book's tools were JUnit, a Smalltalk SUnit, and the Python xUnit it builds in Part II. Today every mainstream ecosystem has a mature stack. The table lists common, well-maintained choices as of 2026. It isn't exhaustive, and the first name in each cell is usually the default.

| Language | Runner | Assertions | Test doubles | Property-based | Mutation | Watch mode |
|---|---|---|---|---|---|---|
| **TypeScript / JavaScript** | Vitest; Jest; `node:test` | built-in `expect`; Chai | `vi.fn`/`vi.spyOn` (or `jest.fn`); Sinon; MSW for HTTP | fast-check (`@fast-check/vitest`, `@fast-check/jest`) | StrykerJS | `vitest` (watch by default locally); `jest --watch`; `node --test --watch` |
| **Rust** | `cargo test`; cargo-nextest | `assert!`/`assert_eq!`; pretty_assertions; insta (snapshots) | hand-written trait fakes; mockall | proptest; quickcheck | cargo-mutants | bacon; watchexec; cargo-watch |
| **JVM (Java / Kotlin)** | JUnit Jupiter; Kotest; Spock (Groovy) | AssertJ; Hamcrest; Kotest matchers | Mockito; MockK (Kotlin) | jqwik; Kotest property testing | PIT (pitest) | Gradle `--continuous`; IDE auto-run; Infinitest |
| **Python** | pytest; `unittest` | plain `assert` with pytest rewriting | `unittest.mock`; pytest-mock | Hypothesis | mutmut; Cosmic Ray | pytest-watcher; `ptw`; watchexec |
| **Go** | `go test` | `testing` + go-cmp; testify (`assert`/`require`) | hand-written interface fakes; go.uber.org/mock (gomock); testify/mock | `testing/quick` (frozen); rapid; gopter | go-mutesting; Gremlins | gotestsum `--watch`; watchexec |
| **.NET (C# / F#)** | xUnit.net; NUnit; MSTest | Shouldly; FluentAssertions (check license: v8+ is commercial); built-in `Assert` | NSubstitute; Moq; FakeItEasy | FsCheck; CsCheck | Stryker.NET | `dotnet watch test` |

### Notes on choosing

- **Prefer the ecosystem's default runner** unless you have a specific reason. Vitest for Vite-based and most new TS projects, `cargo test` (plus nextest when the suite grows), JUnit Jupiter, pytest, `go test`, xUnit.net. Defaults have the best IDE and CI integration.
- **Hand-written fakes are first-class in Rust and Go.** Both languages' interface/trait systems make small fakes cheap, and many experienced developers in those communities reach for a mocking library only for wide interfaces. That's the classicist style by default.
- **Watch mode is the modern red/green bar.** The book's rhythm depends on feedback in seconds. A watcher that reruns the affected tests on save, shown in a terminal split or the IDE gutter, is the single biggest quality-of-life improvement since 2002. Make sure it runs only affected tests, or it will get too slow.
- **Add property-based and mutation testing incrementally.** Start with a few properties on your value objects and parsers, where they pay off most. Run mutation testing on the module you care most about, read the survivors, and only then consider a CI threshold.
- **Snapshot testing** (Vitest/Jest snapshots, insta, Verify for .NET, syrupy for pytest) is useful for large, stable outputs, but treat snapshot updates like any other assertion change: review them, don't rubber-stamp them. Otherwise a snapshot test becomes the canon's "copy the computed value" mistake.
- **Containers for predictive tests.** Testcontainers (available for JVM, .NET, Go, Node, Python, and Rust) makes running tests against a real database or broker routine, which addresses much of the 2014 debate's concern about mocks diverging from reality without giving up automation.

The tools have improved a great deal since 2002, but the loop they support is the one the book describes: a list, one failing test, the simplest change that passes, cleanup with a green bar, and courage that comes from feedback you trust.

---
[← Back to Overview](00-overview.md)
