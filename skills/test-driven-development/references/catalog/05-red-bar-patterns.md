# Red Bar Patterns

The red bar is where Test-Driven Development is actually steered. Each time you write a failing test you make a decision about what to learn next, how large a step to take, and what to defer until later, and those decisions matter far more than the keystrokes that follow. Chapter 26 of *Test-Driven Development: By Example* collects the patterns that govern those choices. Some are technical (which test to write first, how to learn a library, how to respond to a bug). Others are frankly human: what to do when you are tired, lost, or hurting. Beck puts them side by side on purpose, because a programmer who is exhausted or stuck makes poor test choices no matter how good their technique is.

**Patterns in this file:**

- [One Step Test](#one-step-test)
- [Starter Test](#starter-test)
- [Explanation Test](#explanation-test)
- [Learning Test](#learning-test)
- [Another Test](#another-test)
- [Regression Test](#regression-test)
- [Break](#break)
- [Do Over](#do-over)
- [Cheap Desk Nice Chair](#cheap-desk-nice-chair)

The file closes with [Choosing the Next Test](#choosing-the-next-test), a decision guide that pulls the patterns together.

## One Step Test

> **Intent:** Pick the next test from your list by choosing one that teaches you something and that you are confident you can make pass in a single step.
> **Sources:** TDD by Example ch. 26; Canon TDD (2023)

### Problem

You have a [Test List](04-test-driven-development-patterns.md#test-list) with a dozen items on it. Some are trivial and some are terrifying. If you pick the terrifying one, you sit on a red bar for forty minutes, the diff balloons, and you lose the thread. If you always pick the trivial one, you write lots of tests and learn nothing. You need a rule for picking.

Symptoms of picking badly:

- The red bar lasts longer than a few minutes and you start commenting things out.
- You need three new classes to make a single test pass.
- You find yourself picking tests by where they sit in the code ("let's do the repository layer first") rather than by what they teach you.

### The Pattern

Scan the list and ask two questions of each item: *Will this teach me something I don't know yet?* and *Can I make it pass with one small, confident move?* Choose the item that scores well on both. Beck's framing is that every test should be one step toward the whole goal. He explicitly sets aside the top-down versus bottom-up debate: the direction that matters is from *known to unknown*. You grow outward from what already works.

A rate limiter test list might read:

- First request for a key is allowed
- Requests up to the limit inside one window are allowed
- The request after the limit is rejected
- A new window resets the count
- Different keys are counted independently
- Concurrent callers never exceed the limit

"Concurrent callers" is the scary one. It is not the next step. "The request after the limit is rejected" is: it introduces counting, which is new, but needs only one small change.

```ts
// red
it("rejects the request after the limit within one window", () => {
  const clock = () => 0;
  const limiter = new RateLimiter({ limit: 2, windowMs: 1_000 }, clock);
  limiter.tryAcquire("alice");
  limiter.tryAcquire("alice");
  expect(limiter.tryAcquire("alice")).toBe(false);
});

// green: the smallest change from "always return true"
class RateLimiter {
  private used = new Map<string, number>();
  constructor(private cfg: { limit: number; windowMs: number }, private now: () => number) {}
  tryAcquire(key: string): boolean {
    const n = (this.used.get(key) ?? 0) + 1;
    this.used.set(key, n);
    return n <= this.cfg.limit;
  }
}
```

```rust
#[test]
fn rejects_the_request_after_the_limit() {
    let mut limiter = RateLimiter::new(2, Duration::from_secs(1), || 0);
    limiter.try_acquire("alice");
    limiter.try_acquire("alice");
    assert_eq!(limiter.try_acquire("alice"), false);
}
```

The window logic is untouched, and the clock is unused so far. That is fine. The next one-step test ("a new window resets the count") will exercise it.

### Proper Use Cases

- Starting the second or third test of a feature, when the [Starter Test](#starter-test) is green and the list is full of options.
- Returning to a list after a meeting, when you need a quick, confident way back into flow.
- Pair programming, where "which test teaches us the most for the least?" makes a crisp question for the navigator.
- Recovering from a long red bar: after a [Do Over](#do-over), pick a smaller one-step test than the one that bit you.
- Working in an unfamiliar codebase, where "known to unknown" means beginning next to code you have just read and understood.

### When Not to Use / Pitfalls

- "One step" is relative to your confidence, not a fixed size. When things are going well, a step can be large; this is the gears idea from [Step Size](01-the-tdd-rhythm.md#step-size). Don't force microscopic steps when an [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation) is right there.
- Avoiding hard tests forever. A one-step choice still has to move toward the goal. If the scary item never gets picked, the list is telling you to break it into [Child Tests](06-testing-patterns.md#child-test).
- Picking by layer. Writing every repository test before any domain test is the structure-driven ordering this pattern is meant to replace.

### Modern Practice

Canon TDD makes this choice explicit: turn *exactly one* item from the list into a concrete, runnable test. Beck names converting the whole list into tests up front as a common mistake, because each test you make pass changes what you know about the next one. In Vitest, keep the remaining items as `it.todo("…")` so the list lives in the test file and shows up in the runner output. In Rust, a comment block at the top of the `mod tests` does the same job. Watch mode (`vitest`, `cargo watch -x test` or `bacon`) keeps the feedback loop short enough that one step really does feel like one step.

### Related Patterns

- [Test List](04-test-driven-development-patterns.md#test-list): the menu this pattern chooses from.
- [Starter Test](#starter-test): the special case for the very first choice.
- [Step Size](01-the-tdd-rhythm.md#step-size): how big "one step" is depends on your confidence.
- [Child Test](06-testing-patterns.md#child-test): what to do when no item on the list is a single step.

## Starter Test

> **Intent:** Begin with a test so simple that it barely tests anything, such as the empty case or the zero case, so that you can settle the interface before you tackle any real logic.
> **Sources:** TDD by Example ch. 26; Canon TDD (2023)

### Problem

The first test of a new feature carries too many questions at once: what the type is called, what the method signature looks like, where the file lives, how the test gets built and run, *and* what the logic should do. If you start with a realistic case, you are answering all of those at the same time, and the red bar stays red for a long time. Beck's observation is that an operation's first test should be one that you can get running quickly. When the very first test is ambitious, you end up debugging the build, the imports and the algorithm all at once.

### The Pattern

Pick a case where the output is trivially known: an empty input, a zero, an identity, or a case where the operation does nothing. Use it to answer the interface questions. Make it pass with [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) if necessary. Then move on to tests that carry real logic.

A shopping cart:

```ts
// red: forces the module, class, and method to exist
import { Cart } from "./cart";

it("an empty cart totals zero", () => {
  expect(new Cart().total()).toEqual(Money.zero("USD"));
});

// green: a constant is fine
export class Cart {
  total(): Money { return Money.zero("USD"); }
}
```

```rust
#[test]
fn empty_cart_totals_zero() {
    assert_eq!(Cart::new().total(), Money::zero(Currency::Usd));
}

impl Cart {
    pub fn new() -> Self { Cart { lines: Vec::new() } }
    pub fn total(&self) -> Money { Money::zero(Currency::Usd) }
}
```

That test made you decide that `total` returns `Money` rather than a `number` or `f64`, that the cart can be built without arguments, and that currency is part of the answer. These are interface decisions, and they are cheap to make here. The next test ("one line item of $5 totals $5") brings in the real logic, and now the logic is the only thing that can go wrong.

Beck also suggests picking a starter test that still teaches you *something*. If a fully empty case is meaningless for your domain, choose the simplest case that produces a real answer: a single element, a one-row CSV, or a payroll run for one salaried employee with no deductions.

### Proper Use Cases

- A parser: `parse("")` returns an empty document, or an error you have deliberately chosen. Either way, you've settled the return type.
- A collection operation such as `dedupe([])` returning `[]`, or a polygon simplifier that returns an empty shape unchanged.
- A payroll calculator: zero hours worked produces zero gross pay. This establishes the `Pay` type and the rounding representation.
- A new HTTP handler: `GET /health` returns 200. This wires up the router, the test client and the app factory before any business logic.
- A Rust crate's first test, which mostly proves that `Cargo.toml`, the module path and `pub` visibility are right.
- Introducing TDD into legacy code, where the starter test proves you can build the class in a harness at all.

### When Not to Use / Pitfalls

- Staying on starter tests too long. Three variations on "empty returns empty" teach nothing after the first.
- Empty cases with real semantics. Whether `average([])` should return `0`, `NaN`, `None` or an error is a genuine design decision. It may still be the right first test, but treat it as a decision and not a formality.
- Skipping it out of pride. Strong engineers often jump straight to the interesting case, and then spend twenty minutes on a module-resolution error while the algorithm sits half-written.

### Modern Practice

Scaffolding tools reduce some of what the starter test used to flush out, but not the interface decisions. In typed languages the starter test is often where you discover that you want `Result<Money, CartError>` instead of `Money`. Property-based testing pairs well with starter tests. Once the empty case is green, a fast-check or proptest property such as "total equals the sum of line totals for any list of lines" covers the general case, and the empty case remains the readable example a newcomer sees first. Canon TDD's guidance to pick *one* test and make it run is the starter test in miniature.

### Related Patterns

- [One Step Test](#one-step-test): what you use for every choice after this one.
- [Fake It](07-green-bar-and-xunit-patterns.md#fake-it): the usual way to get a starter test green.
- [Assert First](04-test-driven-development-patterns.md#assert-first): writing the assertion first is a natural fit for a trivial expected value.
- [Null Object](08-design-patterns.md#null-object): empty and zero cases often reveal a natural null object, such as `Money.zero`.

## Explanation Test

> **Intent:** Spread test-driven habits through a team by asking for explanations in the form of tests, and by giving your own explanations that way.
> **Sources:** TDD by Example ch. 26

### Problem

You practise TDD; your teammates don't, yet. Mandates don't work and lectures work even less. Meanwhile the team explains behaviour through whiteboard sequence diagrams, Slack threads and long bug reports, all of which go stale, are ambiguous, and can't be run.

### The Pattern

Change the medium of explanation rather than the methodology. When someone describes how something should behave, ask: "Could you show me that as a test?" When you explain something, do it with a test. Beck's suggestion is that this is how TDD spreads without a crusade: you ask for explanations in terms of tests, and you offer yours in the same terms. A sequence diagram becomes a test of the messages; a "what happens when…" question becomes an assertion.

A colleague says: "If the coupon expires while they're still checking out, we charge full price, but we still show the discount line, struck through." You answer:

```ts
it("charges full price when the coupon expires mid-checkout", () => {
  const checkout = startCheckout(cartOf(usd(100)), coupon("SAVE10", { expiresAt: t(10) }));
  const receipt = checkout.complete({ at: t(11) });
  expect(receipt.total).toEqual(usd(100));
  expect(receipt.lines).toContainEqual({ label: "SAVE10", amount: usd(-10), voided: true });
});
```

Now there is something to argue about precisely. Is `voided: true` the right representation? Is "expires at 10, completed at 11" the right boundary, and what about exactly at 10? The test makes those questions visible in a way that prose doesn't.

### Proper Use Cases

- Code review: rather than writing "I think this breaks when the list is empty", push a failing test to the branch.
- Bug triage: ask the reporter, or translate their report yourself, into a failing test before anyone touches the fix (see [Regression Test](#regression-test)).
- Onboarding: walk a new hire through a module by reading and extending its tests together.
- Product conversations: turn acceptance criteria into Given/When/Then style tests that the product owner can read.
- Architecture discussions: a sequence diagram on a whiteboard becomes a test of a [Log String](06-testing-patterns.md#log-string) or of a recorded message order.

### When Not to Use / Pitfalls

- Weaponising it. "Show me a test or I won't listen" is gatekeeping, not coaching. Offer to write the test together.
- Over-specified explanation tests. A test written to explain one conversation can pin incidental details. Edit it into a proper behavioural test before it lands.
- Sometimes a diagram really is better, for instance for system topology or deployment. Tests explain behaviour, not every kind of structure.

### Modern Practice

This is the cultural engine behind BDD and specification by example. Executable specifications, whether Gherkin or plain `describe`/`it` names that read as sentences, are explanation tests that went formal; see Given-When-Then specifications (see the `event-modeling` skill) and executable specifications (see the `event-modeling` skill). The Test Desiderata properties *readable* and *inspiring* are what make an explanation test persuasive. A test nobody can read explains nothing. Today the habit extends to AI pair programmers as well: asking a coding agent to "write the failing test that shows the bug" before it touches the fix is the Explanation Test applied to a non-human teammate.

### Related Patterns

- [Regression Test](#regression-test): an explanation test for a defect.
- [Evident Data](04-test-driven-development-patterns.md#evident-data): explanation tests persuade only when the numbers tell the story.
- [Test](04-test-driven-development-patterns.md#test): the test as a durable, runnable artefact, not a one-off check.

## Learning Test

> **Intent:** Before you use a third-party API in production code, write tests that state your understanding of how it behaves, and keep them as a tripwire for upgrades.
> **Sources:** TDD by Example ch. 26

### Problem

You're about to rely on a library you didn't write: a date library, an HTTP client, a payment SDK. Your mental model of it comes from a README, a blog post and some intuition. If the model is wrong, the error shows up deep in your own code, tangled with your logic, and you debug both at once. Then the library ships a new major version and quietly changes a default.

### The Pattern

Write small tests whose subject is the *library*, not your code. Each one asserts something you believe about its behaviour. If a test passes, your belief is confirmed and recorded. If it fails, you've learned something cheaply, before it cost you a production incident. Beck's twist is to keep these tests and run them whenever a new version of the package arrives. If an upgrade breaks a learning test, you know at once which assumption no longer holds.

A date library: what does "add one month" do to January 31st?

```ts
import { addMonths } from "date-fns";

describe("learning: date-fns addMonths", () => {
  it("clamps to the last day of a shorter month", () => {
    const d = addMonths(new Date(2024, 0, 31), 1);   // Jan 31, 2024
    expect([d.getMonth(), d.getDate()]).toEqual([1, 29]); // Feb 29: leap year
  });
});
```

```rust
use chrono::{Months, NaiveDate};

#[test]
fn learning_chrono_add_months_clamps_to_month_end() {
    let jan31 = NaiveDate::from_ymd_opt(2024, 1, 31).unwrap();
    let next = jan31.checked_add_months(Months::new(1)).unwrap();
    assert_eq!(next, NaiveDate::from_ymd_opt(2024, 2, 29).unwrap());
}
```

This is exactly the assumption a billing system relies on when it computes the next renewal date. Now it's written down.

An HTTP client: does a 404 reject?

```ts
it("learning: fetch resolves (does not reject) on HTTP 404", async () => {
  const server = http.createServer((_, res) => { res.statusCode = 404; res.end(); });
  await new Promise<void>((r) => server.listen(0, r));
  const { port } = server.address() as AddressInfo;
  const res = await fetch(`http://localhost:${port}/missing`);
  expect(res.ok).toBe(false);
  expect(res.status).toBe(404);
  server.close();
});
```

The Rust counterpart for `reqwest` would assert that `reqwest::get(url).await` returns `Ok` for a 404, and that only `.error_for_status()` turns it into an `Err`. Many teams learn this from a production bug instead.

### Proper Use Cases

- Date and time arithmetic: month-end clamping, daylight-saving transitions, time-zone parsing, and leap years (date-fns, Luxon, Temporal, chrono, jiff).
- HTTP clients: whether non-2xx statuses throw, default timeouts (often *none*), redirect following, and retry behaviour.
- Decimal and money libraries: rounding mode defaults, such as banker's rounding versus half-up, in `decimal.js` or `rust_decimal`.
- Serialisation: how `serde` treats unknown fields, or how Zod handles extra keys (stripped, passed through or rejected).
- Database drivers: whether a query returns `bigint` as a string, how `NULL` maps, and transaction isolation defaults.
- Dependency upgrades: a major-version bump of any of the above, run with the learning tests first.

### When Not to Use / Pitfalls

- Testing the library exhaustively. You're recording *your* assumptions, not doing the maintainers' QA. Write only the tests your code depends on.
- Slow or flaky learning tests that hit real external services. Keep them local (an in-process server, as above) or mark them and run them separately. Determinism, from the Test Desiderata, still applies.
- Leaving them scattered. Put them in a clearly named place (`learning/` or `*.learning.test.ts`) so that someone upgrading knows to look there.

### Modern Practice

Learning tests are the cheapest insurance in a Renovate or Dependabot workflow: the bot opens the upgrade PR, CI runs the learning tests, and a red bar names the broken assumption. They also motivate the adapter boundary behind "don't mock what you don't own" (see [Mock Object](06-testing-patterns.md#mock-object)). Once your assumptions are captured in learning tests, you wrap the library in your own small interface and test-drive your code against that. For services, learning tests grow into consumer-driven contract tests (see the `microservices-patterns` skill), which are the same idea run across a network boundary.

### Related Patterns

- [Mock Object](06-testing-patterns.md#mock-object): learning tests justify the adapter you then fake.
- [Extract Interface](09-refactoring.md#extract-interface): the refactoring that creates that adapter seam.
- [Exception Test](07-green-bar-and-xunit-patterns.md#exception-test): many learning tests are about *when* a library throws.
- [Regression Test](#regression-test): a missing learning test often turns up later as a bug.

## Another Test

> **Intent:** When a tangential idea comes up mid-task, write it on the test list and return to the current test.
> **Sources:** TDD by Example ch. 26; Canon TDD (2023)

### Problem

You're making a test pass and you notice something: "Wait, what happens with negative quantities?" Or your pair says, "We should really handle currency mismatch here." Now you have a choice. You can chase it, and your green bar is suddenly three concerns away, or you can ignore it and risk forgetting. Tangents are how a ten-minute task becomes an afternoon.

### The Pattern

Write it down, as a test, and keep going. Beck's advice is about staying on track: when a new idea comes up, add a test for it to the list and return to the topic you were working on. The list is a pressure valve. Nothing is lost and nothing derails you.

```ts
describe("Cart", () => {
  it("totals a single line item", () => { /* current work */ });

  it.todo("rejects a negative quantity");
  it.todo("refuses to total lines in mixed currencies");
});
```

```rust
// Test list:
// - [ ] rejects a negative quantity
// - [ ] refuses to total lines in mixed currencies
#[test]
fn totals_a_single_line_item() { /* current work */ }
```

`it.todo` shows up in Vitest's output as pending, so the list can't silently rot. In Rust, `#[test] #[ignore = "todo"]` with an empty body does the same if you want the runner to count them.

### Proper Use Cases

- Mid-refactor, when you spot an unrelated smell. It goes on the list (or into a *Tidy First?* style follow-up), not into the current diff.
- Pairing, when the navigator raises a valid concern that isn't on the current path.
- Code review comments that raise new edge cases: capture them as `todo` tests rather than expanding the PR.
- Design meetings that drift. "Let's put that on the list" is a polite and effective way to bring people back.
- A failing test reveals a second bug: fix the first and list the second.

### When Not to Use / Pitfalls

- The tangent is actually a blocker. If the current test can't pass without it, it isn't a tangent; switch to a [Child Test](06-testing-patterns.md#child-test).
- The list as a graveyard. Items added and never revisited are worse than nothing, because they suggest coverage that doesn't exist. Review the list when the feature is "done".
- Canon TDD also warns against putting implementation design decisions on the test list. "Use a HashMap here" is not a test; "lookups by SKU are case-insensitive" is.

### Modern Practice

Most teams split this in two. Behavioural tangents become `it.todo` items or test-list comments in the file; larger or cross-cutting tangents become tickets or beads. AI coding agents benefit from the same discipline: an agent told to "add new concerns to the test list, don't implement them" produces far smaller, more reviewable diffs.

### Related Patterns

- [Test List](04-test-driven-development-patterns.md#test-list): where the other test goes.
- [One Step Test](#one-step-test): how it eventually gets picked.
- [Isolated Test](04-test-driven-development-patterns.md#isolated-test): tangents written as separate tests stay independent.

## Regression Test

> **Intent:** When a defect is reported, first write the smallest test that fails because of it, then fix it, and ask what that test reveals about the tests you didn't write.
> **Sources:** TDD by Example ch. 26; Canon TDD (2023)

### Problem

A bug escaped. The tempting response is to find the line, fix it, eyeball the result and ship. That fixes this instance and teaches nothing: there's no proof the fix works, nothing stops the bug from returning, and nobody asks why the tests missed it.

### The Pattern

1. Reproduce the bug as the *smallest possible* failing test, written in terms of the system's behaviour rather than its internals.
2. Watch it fail for the right reason.
3. Fix the code and watch it pass.
4. Ask the reflective question: *what test would I have written if I had known about this originally?* Beck frames a regression test as exactly that, the test you would have written with perfect foresight. The bug shows that a whole category is missing from your test list, not just one case.

Bug #412: "Customer names with commas are split into two columns in the import."

```ts
// red: smallest reproduction
it("keeps a comma inside a quoted field (bug #412)", () => {
  expect(parseLine('"Smith, Jane",42')).toEqual(["Smith, Jane", "42"]);
});
// green: replace naive split(",") with a small state machine that tracks inQuotes
```

```rust
#[test]
fn keeps_comma_inside_quoted_field_bug_412() {
    assert_eq!(parse_line(r#""Smith, Jane",42"#), vec!["Smith, Jane", "42"]);
}
```

Now step 4. The missing category is *quoting*, and the bug was only one symptom of it. The list grows:

```ts
it.todo("unescapes a doubled quote inside a quoted field");
it.todo("handles an empty quoted field");
it.todo("handles a quoted field in the last position");
```

And the strongest answer is often a property that covers the whole category:

```ts
it("round-trips any fields through toLine/parseLine", () => {
  const field = fc.string().filter((s) => !s.includes("\n"));
  fc.assert(fc.property(fc.array(field, { minLength: 1 }), (fields) => {
    expect(parseLine(toLine(fields))).toEqual(fields);
  }));
});
```

There's a further lesson. If the bug was *hard* to reproduce in a small test, if you needed a database, three services and a clock to isolate it, the design is talking to you. Beck notes that difficulty isolating a defect is itself a signal: the code is too entangled, and the fix may include a refactoring that makes the next defect easy to pin down.

### Proper Use Cases

- Production incidents: the post-incident action list starts with "regression test merged", not just "hotfix deployed".
- Customer bug reports with concrete inputs: the input goes straight into an [Evident Data](04-test-driven-development-patterns.md#evident-data) test.
- Fuzzing or property-test failures: the shrunk counterexample becomes a permanent named test (proptest saves these in `proptest-regressions/`; with fast-check, copy the seed and path or the minimal case).
- Flaky behaviour you have finally pinned down, such as a race or time-zone bug, captured with an injected clock or scheduler.
- Security fixes: an exploit input becomes a test so that the vulnerability can't reopen.

### When Not to Use / Pitfalls

- Reproducing at the wrong level. An end-to-end test for a parsing bug is slow and vague. Reproduce at the smallest level that shows the behaviour.
- Bug-numbered tests and nothing else. `test_bug_412` alone records history but not intent. Name the behaviour, and add the ticket as a suffix if you like.
- Fixing before seeing red. If you never saw the test fail, you don't know that it tests the bug.
- Stopping at one test. Skipping step 4 means you've fixed a symptom and left the category uncovered.

### Modern Practice

Mutation testing (Stryker, cargo-mutants) is the proactive version of step 4. Surviving mutants mark the places where a bug *could* hide without any test noticing. Pairing a regression test with a mutation run on the touched module is a strong habit. Canon TDD's process absorbs regression tests naturally: a bug report is simply a new item on the test list, handled like any other.

### Related Patterns

- [Explanation Test](#explanation-test): a regression test explains the bug to everyone else.
- [Child Test](06-testing-patterns.md#child-test): use it when the reproduction is too big to get green in one step.
- [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate): the extra cases from step 4 triangulate the real rule.
- [Mastering TDD](10-mastering-tdd.md): discusses how defect rates and test design feed each other.

## Break

> **Intent:** When you are tired or stuck, step away from the keyboard, because fatigue degrades judgment and poor judgment creates more fatigue.
> **Sources:** TDD by Example ch. 26

### Problem

It's late afternoon. The test has been red for an hour. You've tried four fixes, and each one made the code a little worse. You *feel* close. You aren't. Beck describes the loop plainly: tiredness leads to bad judgment, bad judgment leads to more mistakes, and the mistakes make you more tired. Grinding through it doesn't break the loop; stopping does.

### The Pattern

Stop. Get a drink, take a walk, or have a nap. Beck lists these small breaks and also scales the idea up: stop for the day at a reasonable hour, keep weekends work-free, take vacations. The insight often comes the moment you stop typing, because the problem has been taken out of the narrow focus that was failing to solve it.

Practical triggers for taking a break:

- You've tried the same idea twice.
- You're changing code without a hypothesis ("let's see if this works").
- You've lost track of which tests were green ten minutes ago.
- You notice irritation directed at the code, the tool, or your pair.

Before you go, leave yourself a breadcrumb. A [Broken Test](06-testing-patterns.md#broken-test) or a one-line note in the test list makes re-entry fast.

### Proper Use Cases

- A long red bar with no new information coming in.
- After a production incident, before you write the regression test. A rushed post-incident fix is how a second incident happens.
- Pairing that has gone tense. A five-minute break resets things better than arguing.
- The end of a long day, especially before anything irreversible: a migration, a force-push, a release.
- Debugging concurrency or time-zone bugs, which punish exhausted reasoning especially hard.

### When Not to Use / Pitfalls

- Breaking as avoidance. If you take a break every time a test goes red, the issue is step size, not fatigue. Take smaller steps ([One Step Test](#one-step-test)).
- Ignoring a real incident. During an outage, rotate people rather than having everyone walk away.
- Treating it as weakness. Experienced engineers take breaks *more* deliberately, not less.

### Modern Practice

Pomodoro-style timers, pairing and mob rotations (swap the driver every few minutes) build micro-breaks into the work. TCR and tight watch-mode loops reduce the cost of stopping, because the code is never far from a green state. Remote work makes the "walk away" step easy to skip, so many teams make it explicit in working agreements. With AI agents running long tasks, the same advice applies to the human reviewing their output: tired review is rubber-stamp review.

### Related Patterns

- [Do Over](#do-over): sometimes the break shows that the code you left should be thrown away.
- [Managing Fear](01-the-tdd-rhythm.md#managing-fear): fatigue makes fear worse, and TDD's rhythm is a fear-management tool.
- [Cheap Desk Nice Chair](#cheap-desk-nice-chair): a physical setup that causes fatigue makes breaks more necessary.
- [Broken Test](06-testing-patterns.md#broken-test): the breadcrumb you leave on your way out.

## Do Over

> **Intent:** When you are lost, throw away the code and start again, because a fresh start is often faster than untangling a mess.
> **Sources:** TDD by Example ch. 26; TCR (2018)

### Problem

You took a wrong turn somewhere. The test is still red, the diff touches eleven files, and you can no longer say which changes were necessary. Sunk-cost thinking tells you that an hour of work is too valuable to lose. In reality the hour has bought you *understanding*, and the code is the least valuable thing it produced.

### The Pattern

Revert to the last green state and start over, keeping the lesson but not the code. Beck's advice is direct: when you are lost, throw the code away and begin again. In pairs, he adds a variation: switch partners, because a fresh mind brings fresh options and doesn't carry the mental history of the dead end.

```bash
git stash push -m "dead end: tried caching in the parser"   # keep it, just in case
# or, once you're sure:
git restore . && git clean -fd
```

Then pick a *smaller* next test than the one that defeated you. You'll usually find the second attempt takes a fraction of the time, because you now know where the trap is.

TCR makes Do Over automatic and tiny:

```bash
# TS
npx vitest run && git commit -am "tcr" || git restore src/
# Rust
cargo test && git commit -am "tcr" || git restore src/
```

Every failing attempt is reverted on the spot, so you're never more than one small step from green. The discipline it teaches is step size: if your changes keep getting reverted, they're too big.

### Proper Use Cases

- A red bar that has outlived a [Break](#break) and you still can't explain the failure.
- A refactoring that has spread across modules with no green checkpoint in between.
- A spike: exploratory code written to learn, deliberately thrown away before test-driving the real thing.
- Pairing at an impasse: rotate partners and restart the task from the last commit.
- Reviewing an AI agent's large, tangled diff: discard it and re-prompt with a narrower, test-first task rather than patching it.

### When Not to Use / Pitfalls

- Throwing away work that contained an important discovery without recording it. Write the lesson into the test list or a commit message first.
- Starting over at the same step size. Repeating the same leap yields the same mess.
- Infrequent commits make a Do Over expensive. If your last green commit was yesterday, the remedy is committing on every green bar, not avoiding Do Overs.

### Modern Practice

Cheap version control turned Do Over from a painful decision into a reflex. Commit on green (or squash later), use `git stash` and worktrees for side experiments, and treat branches as disposable. TCR (2018) is the most extreme form, and teams often use it as a kata to train small steps rather than as a daily workflow. *Tidy First?* (2023) complements it: separating structural commits from behavioural ones means a Do Over can discard the behaviour change while keeping the tidying.

### Related Patterns

- [Break](#break): often the step before a Do Over.
- [Step Size](01-the-tdd-rhythm.md#step-size): a Do Over should be followed by a smaller step.
- [One Step Test](#one-step-test): how to choose the restart test.
- [Clean Check-in](06-testing-patterns.md#clean-check-in): frequent green commits are what make a Do Over cheap.

## Cheap Desk Nice Chair

> **Intent:** Spend on the things your body touches all day, the chair above all, because sustainable programming depends on a sustainable body.
> **Sources:** TDD by Example ch. 26

### Problem

Beck's point is blunt: you can't program well when your back hurts. Organisations happily spend on fancy desks, monitors that impress visitors and office decor, then skimp on the chair someone sits in for eight hours. Physical discomfort quietly erodes concentration, patience and judgment, and with them the willingness to take the small careful steps TDD relies on.

### The Pattern

Prioritise spending by contact time and impact on the body. In Beck's framing, use a cheap table and a good chair. Generalised:

1. **Chair:** adjustable, supportive, fitted to you. This is the highest-value item.
2. **Input devices and screen position:** keyboard and mouse that don't strain wrists, with the monitor at eye height.
3. **Pairing station:** if you pair, two keyboards, two mice, one large shared screen, and a desk wide enough for two people to sit side by side as equals.
4. **The desk:** a plain table is fine, as long as it's the right height (or adjustable).

Pair this with a *sustainable pace*: working hours that you could keep up indefinitely. Long hours produce the fatigue that the [Break](#break) pattern fights, plus defects that cost more time than the overtime saved.

### Proper Use Cases

- Setting up a new team room or remote-work stipend: allocate for chairs and input devices first.
- Building a pairing or mobbing station: equal access for both people matters more than a fancy desk.
- Remote work: a laptop on a kitchen table for months is a slow injury. Prioritise an external keyboard, a screen at eye height, and a real chair.
- Crunch planning: if a deadline needs sustained overtime, treat that as a scope problem, not a staffing solution.
- Personal health: wrist or back pain is a signal to fix the setup now, not after the release.

### When Not to Use / Pitfalls

- Gear as procrastination. Endless keyboard and desk optimisation isn't the point. Get it good enough and get back to work.
- Equating "sustainable" with "slow". Rested teams take smaller, more confident steps and usually ship faster over weeks and months.
- Ignoring individual needs: one person's ideal setup can injure another. Adjustability beats uniformity.

### Modern Practice

XP's original "40-hour week" practice became "sustainable pace", and in the second edition of *Extreme Programming Explained* (2004), "energized work". The principle is the same: only work as many hours as you can stay productive. Remote and hybrid work moved the responsibility onto individuals, so the best teams make ergonomic stipends and working-hour norms explicit. The "Is TDD Dead?" conversations (2014) are a useful reminder that a practice that feels miserable won't survive. Comfort and pace are part of what makes the feedback loop rewarding enough to keep doing.

### Related Patterns

- [Break](#break): the short-term remedy for the fatigue a bad setup causes.
- [Managing Fear](01-the-tdd-rhythm.md#managing-fear): a tired, uncomfortable programmer is a fearful one.
- [Clean Code That Works](01-the-tdd-rhythm.md#clean-code-that-works): the goal requires a programmer who can think clearly.

## Choosing the Next Test

The red bar patterns answer one recurring question: *what do I do right now?* Work through these in order:

1. **Are you tired, sore or frustrated?** Take a [Break](#break). Check your setup ([Cheap Desk Nice Chair](#cheap-desk-nice-chair)). Nothing below works well on an exhausted mind.
2. **Is the current test red, and have you been lost for a while?** Do a [Do Over](#do-over): revert to green, then come back to this list with a smaller step in mind.
3. **Is the current test red and too big to make pass?** Write a [Child Test](06-testing-patterns.md#child-test) for the part that's broken, get it green, and return.
4. **Is there a reported bug?** Write a [Regression Test](#regression-test) first. It goes to the top of the list.
5. **Is this the first test of a new feature or module?** Write a [Starter Test](#starter-test): empty, zero, or do-nothing.
6. **Are you about to rely on unfamiliar third-party behaviour?** Write a [Learning Test](#learning-test) before you write production code against it.
7. **Otherwise, pick a [One Step Test](#one-step-test).** Choose the item that teaches you something *and* that you can make pass with confidence. Move from known to unknown.
8. **Did a new idea come up while you were choosing?** It's [Another Test](#another-test): put it on the list and go back to step 7.
9. **Is someone asking how something should behave?** Answer with an [Explanation Test](#explanation-test).

| Situation | Pattern | Typical first test |
|---|---|---|
| Blank file, new feature | [Starter Test](#starter-test) | `total()` of an empty cart is zero |
| Several options on the list | [One Step Test](#one-step-test) | the item that adds exactly one new idea |
| New library or SDK | [Learning Test](#learning-test) | "fetch resolves on 404" |
| Bug report | [Regression Test](#regression-test) | smallest input that reproduces the bug |
| Idea arrives mid-task | [Another Test](#another-test) | `it.todo("…")` |
| Teammate describes behaviour | [Explanation Test](#explanation-test) | their sentence turned into an assertion |
| Red for too long | [Do Over](#do-over) then [One Step Test](#one-step-test) | a smaller step than last time |
| Fatigued or in pain | [Break](#break), [Cheap Desk Nice Chair](#cheap-desk-nice-chair) | none until you're back |

Step size is a judgment call that the person at the keyboard must make. When you're confident, take bigger steps. When surprises start appearing, take smaller ones. The patterns above are the tools you use to keep making that call well.

---

[← Back to Overview](00-overview.md)
