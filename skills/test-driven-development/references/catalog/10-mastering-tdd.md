# Mastering TDD

The book's last chapter changes format. After two worked examples and a catalog of patterns, Beck answers the questions people ask once they've tried TDD for a few weeks: how big the steps should be, what can go untested, when a test should be deleted, whether this scales, and why it works at all. His answers in 2002 were short and often tentative, the views of someone who had practiced the technique for years but whose readers mostly hadn't. More than twenty years later we have better tools, a body of research, Beck's own later writing, and a lot of field experience, both good and bad. This essay takes the chapter's questions in turn. Each answer gives Beck's 2002 position first, then current practice, and says plainly where the two differ. It ends with Appendix II, the Fibonacci example, done again as a mini-kata in TypeScript and Rust.

> **Sources:** TDD by Example ch. 32 and Appendix II; Canon TDD (2023); Test Desiderata (2019); "Is TDD Dead?" (2014); Feathers, *Working Effectively with Legacy Code* (2004); Freeman & Pryce, *Growing Object-Oriented Software, Guided by Tests* (2009).

## How Large Should Your Steps Be

**Beck in 2002.** The question has two parts: how much new behavior each test should cover, and how many intermediate steps you take while refactoring. Beck's answer to both is that you should be *able* to take tiny steps, not that you must always take them. The book's examples crawl on purpose, to show the lowest gear exists. When you're confident, use [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation) and cover ground fast. When a surprise turns the bar red, shift down to [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) and [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate) until you feel solid again. Step size follows confidence, and the skill is noticing when your confidence has changed (see [Step Size](01-the-tdd-rhythm.md#step-size)).

**Today.** The gears metaphor has held up better than almost anything else in the book. Three refinements are worth knowing.

- **Canon TDD makes the unit of work explicit.** In Beck's 2023 restatement, one step means taking *one* item from the [Test List](04-test-driven-development-patterns.md#test-list), making it a concrete, runnable test, and getting it to pass. It isn't writing every test up front, and it isn't writing the test and implementation together in one large edit. Most "TDD doesn't work for me" stories turn out, on inspection, to be steps much larger than that.
- **Time is a useful proxy for step size.** If you've been red for more than a few minutes, the step was too big. Revert and take a smaller one: [Do Over](05-red-bar-patterns.md#do-over) is a valid move, not a failure. TCR ("test && commit || revert") turns this into a mechanism by discarding any change that doesn't pass, which pushes you hard toward steps small enough to get right first time.
- **The research agrees.** The most careful studies of TDD (see [Why Does TDD Work](#why-does-tdd-work)) suggest that short, steady cycles explain more of the benefit than writing the test first does.

One modern caution: AI coding assistants make huge steps cheap to *write* and just as expensive as ever to *understand*. If an assistant produces a 200-line diff that turns a test green, you've taken a 200-line step whatever it felt like. Keep the diff small enough to read in one sitting.

## What Don't You Have to Test

**Beck in 2002.** He gives a heuristic, credited to Phlip: keep writing tests until fear turns into boredom. More concretely, test the things *you* write that can go wrong: conditionals, loops, operations, polymorphism. You don't need to test code you didn't write, such as the language, the standard library or a vendor's framework, unless you have reason to distrust it. In that case, write a [Learning Test](05-red-bar-patterns.md#learning-test) to pin down your understanding of how it behaves.

**Today.** The fear-to-boredom rule still works because it ties testing effort to risk rather than to a metric. Current practice adds some specifics.

- **Skip:** trivial getters and setters, generated code, pure configuration with no logic, and framework wiring that is checked by your integration or smoke tests anyway. Don't write tests that restate the implementation, such as "the constructor assigns `name` to `this.name`."
- **Don't skip:** boundaries, error paths, anything involving money or time zones, concurrency, parsing untrusted input, and behavior a user or another service depends on. Property-based testing (fast-check, proptest, Hypothesis) earns its keep here. It finds the edge cases that boredom would have kept you from writing out by hand.
- **Third-party code is "don't test it, but do test your use of it."** Wrap a vendor SDK behind an interface you own, test-drive your code against that interface, and cover the real SDK with a small number of integration tests. Freeman and Pryce's "only mock types you own" comes from this.
- **Coverage is a floor, not a target.** A coverage number shows which code you have *not* tested. It can't show that your tests are good. Mutation testing (Stryker, cargo-mutants, PIT) is a much better answer to "would my tests notice if this line were wrong?"

## How Do You Know If You Have Good Tests

**Beck in 2002.** He treats tests as a canary for design and names a handful of warning signs:

- **Long setup code.** If it takes many lines to get an object into a state you can assert on, the objects are too big. Split them.
- **Setup duplication.** If you can't easily find a common place to share setup, too many objects are too tightly entangled.
- **Long-running tests.** Slow tests won't be run often, so they stop giving feedback. Beck also takes slowness as a sign that the design is coupled to something slow.
- **Fragile tests.** Tests that break unexpectedly suggest that one part of the system is affecting another in ways you can't see.

The common theme is that a test that is hard to write is telling you something about the code, not just about the test.

**Today.** Freeman and Pryce later called this "listening to the tests," and it is the most useful diagnostic habit in the practice. Here are Beck's signals, sharpened, plus one he couldn't have emphasized in 2002 because mocking libraries were still young.

**Setup length.** A long Arrange section is the most reliable smell. If a unit test needs fifteen lines to build an `Order` before checking a discount rule, the discount rule probably lives on the wrong object or depends on too much. The fix is usually in production code: extract the rule into a function or [Value Object](08-design-patterns.md#value-object) that takes only what it needs. Test-data builders and object mothers make setup *shorter*, but they can also hide the smell. Use them for readability, not to paper over a design that needs too much.

**Mock count.** One or two test doubles per test is normal. Five or more means the unit under test has too many collaborators, or you're mocking at the wrong level. Common causes:

- a class acting as a coordinator that should be split, so the policy can be tested without the plumbing;
- mocking types you don't own, such as an HTTP client or ORM session, instead of an interface shaped for your domain;
- mocks that assert *how* the code works ("`repo.save` was called once with these args") when the test only cares *what* happened ("the order is now persisted").

Interaction checks are the right tool when the interaction *is* the behavior, for example "send exactly one email." Everywhere else they couple tests to structure. A [Mock Object](06-testing-patterns.md#mock-object) is a scalpel. Pulling one out for every collaborator means you are testing the wiring diagram.

**Brittleness.** The clearest test of quality is what happens during a pure refactoring, one that changes no behavior. If tests fail, they were coupled to structure, and they're slowing you down without protecting you. Beck's 2019 Test Desiderata names this property *structure-insensitive* and places it among eleven others: tests should be isolated, composable, deterministic, fast, writable, readable, behavioral, structure-insensitive, automated, specific, predictive and inspiring. The useful part is that the list is about *trade-offs*. An end-to-end test is predictive but slow and not very specific. A tightly mocked unit test is fast and specific but often structure-sensitive. A good suite uses a mix of tests that each give up different properties, rather than one kind of test pretending to have all of them.

Two more signals worth tracking:

- **Flakiness** violates *deterministic*, and its cost goes beyond the test itself. One flaky test teaches the whole team to rerun red builds, at which point a red bar no longer means anything. Quarantine it within the day, then fix it or delete it.
- **Failure messages.** When a test fails, can you tell what broke without a debugger? If not, the test isn't *specific* enough. Better names, [Evident Data](04-test-driven-development-patterns.md#evident-data) and one behavior per test fix most of this.

## When Should You Delete Tests

**Beck in 2002.** More tests aren't automatically better, but deletion needs a reason. He offers two criteria. First, **confidence**: never delete a test if it would lower your confidence in the system's behavior. Second, **communication**: if two tests exercise the same code path but tell a reader different things, for instance two scenarios that are distinct in the domain, keep both. Delete one only if it is redundant on *both* counts.

**Today.** Those two criteria still decide the question. What has changed is a better sense of the *costs* tests carry. They take time to run, they need upkeep when behavior changes, and when they're structure-sensitive they make every refactor more expensive. With that in mind, here are the standard reasons to delete:

- **TDD scaffolding.** Triangulation leaves behind tests that one parameterized table or one property test now covers. The Fibonacci kata below ends this way. In Part II, Beck deletes `testRunning` once the log string covers it (see [Part II: The xUnit Example](03-the-xunit-example.md)).
- **Implementation-detail tests.** Tests of a private helper that you made public for testing, or tests that pin an internal call sequence, can go once behavioral tests cover the same ground. Ian Cooper's widely watched 2013 talk "TDD, Where Did It All Go Wrong" argues that the unit under test should be a *behavior*, not a class or method. Following that idea usually means deleting a layer of mock-heavy tests and keeping the ones at the API boundary.
- **Tests for removed features.** This sounds obvious, but suites collect tests for behavior nobody depends on any more.
- **Chronically flaky tests** that nobody will fix. A test that can't give a trustworthy signal has negative value. Delete it, and record the gap in an issue or on the test list.

Don't delete a [Regression Test](05-red-bar-patterns.md#regression-test) just because it looks redundant. It's there because the obvious tests missed something once. If you're unsure, a mutation-testing run shows whether removing a test lets mutants survive that it used to kill.

## Can You Test-Drive Enormous Systems

**Beck in 2002.** Yes. Beck answers from experience with large systems built test-first, and argues that TDD's local benefits don't fade with size: each change still gets a fast red-to-green loop. What doesn't scale is the *speed* of a naive suite. The problems he expects are practical ones, such as keeping the suite fast, keeping tests isolated, and handling the parts of the system that talk to the outside world.

**Today.** Two decades of very large codebases support the claim, with an important caveat: at scale the TDD loop and the *suite* become different engineering problems.

- **The inner loop stays local.** On a ten-million-line monorepo you don't run "all tests" while you code. You run the tests for the module you're in, in watch mode, in seconds. [All Tests](07-green-bar-and-xunit-patterns.md#all-tests) becomes a CI concern, served by test-impact analysis, remote caching (Bazel, Nx, Turborepo) and sharded runners (cargo-nextest, Vitest shards, pytest-xdist).
- **Tests come in sizes.** Google's small/medium/large classification, by resources used rather than by "unit vs integration," gives teams a shared vocabulary. Small tests are hermetic and fast, and TDD happens there. Large tests are fewer, slower and test-driven only loosely.
- **Service boundaries need their own tests.** In a distributed system, the riskiest seams sit between services, and neither unit tests nor full end-to-end tests cover them economically. Consumer-driven contract tests (see the `microservices-patterns` skill) (Pact and similar) and service component tests (see the `microservices-patterns` skill) fill that gap. A contract written by the consumer *before* the provider changes is TDD at the system level.
- **Flakiness and speed are now organizational problems.** Big suites need ownership, flaky-test dashboards, quarantine policies and time budgets. None of that is TDD, but without it the red bar stops meaning anything.

The honest answer, then: you can test-drive each *change* in an enormous system, and teams do this every day. The *suite* of an enormous system needs deliberate design of its own.

## Application-Level Tests

**Beck in 2002.** Can you drive development from tests written at the level of the whole application, specified by the customer? Beck calls this application test-driven development (ATDD) and is cautiously skeptical. The gap between writing such a test and seeing it pass can be days, which breaks the tight feedback loop TDD depends on. It also asks customers to write executable tests, a new and unfamiliar responsibility. And it raises the question of who owns a test that fails. He leaves it as an open problem worth exploring rather than a settled technique.

**Today.** The idea flourished, mainly by *not* trying to replace the inner loop.

**The outside-in double loop.** *Growing Object-Oriented Software, Guided by Tests* (Freeman and Pryce, 2009) gave the standard shape: an outer loop of acceptance tests and an inner loop of unit tests.

1. Write one failing acceptance test for the next slice of a feature, end to end or nearly so. It stays red for hours or days, which is expected.
2. Drop into the inner loop. Test-drive the objects the acceptance test needs, from the outside in, using mocks to discover the roles of collaborators you haven't written yet.
3. When the inner work is done, the acceptance test goes green. Refactor, then pick the next slice.

This answers Beck's objection directly. The long-lived red acceptance test isn't your feedback loop, it's your *destination*. The fast loop still runs underneath it.

**BDD.** Dan North's Behavior-Driven Development (2006) started as a way of *teaching* TDD: rename tests as sentences about behavior ("should reject an expired card") and the confusion about "what's a unit?" largely goes away. It grew into a collaboration practice, with Given/When/Then scenarios written together by product, test and development people, often in Gherkin and run by Cucumber, SpecFlow or similar. Gojko Adzic's *Specification by Example* (2011) documented how teams use these as living documentation. If you use event-driven designs, Given-When-Then specifications (see the `event-modeling` skill) over events work especially well as executable specifications (see the `event-modeling` skill).

Experience has also confirmed Beck's caution:

- Customers seldom write Gherkin themselves. What works is the *conversation*, often a short "three amigos" session, with developers writing the executable form afterward.
- A Gherkin layer that only engineers read is pure overhead. Describing scenarios as plain test functions with good names gives most of the benefit.
- Acceptance tests driven through a UI are slow and flaky. Run them against the application's service layer or API where possible, and keep a thin set of real UI journeys on top (Playwright and similar).

## Switching to TDD Midstream

**Beck in 2002.** The hardest part of adopting TDD on an existing codebase is that code written without tests usually isn't *designed* to be tested: it has hidden dependencies, large objects and side effects everywhere. Beck advises against stopping to write tests for everything, which is expensive and dull and seldom finishes. Instead, use TDD on new work and on the parts you have to change, mark off the untested areas so nobody assumes they're safe, and use whatever other feedback you have, such as pairing and application-level tests, to make the first refactorings safe enough to start writing tests.

**Today.** Michael Feathers' *Working Effectively with Legacy Code* (2004) turned that sketch into a discipline, and it is still the essential book on the subject. He defines legacy code bluntly as code without tests, and describes the *legacy code dilemma*: to change code safely you need tests, and to add tests you often have to change the code. His tools for getting out of it:

- **Characterization tests.** Before changing anything, write tests that record what the code *currently does*, not what it should do. Call it, observe the output, and assert on that output. If the output seems wrong, record it anyway and file the bug. You're building a safety net, not passing judgment. These are close relatives of [Learning Test](05-red-bar-patterns.md#learning-test), aimed at your own codebase.
- **Seams.** A seam is a place where you can change behavior without editing the code at that point, so you can substitute a test double. *Object seams* (pass in an interface instead of creating a dependency with `new`), *link seams* (swap a module at build or import time), and in some languages *preprocessing seams*. Most legacy rescue work starts with a dependency-breaking move that creates a seam: extract an interface, parameterize a constructor, or wrap a static call.
- **Sprout and wrap.** If you can't get existing code under test, don't add new logic to it. *Sprout* a new method or class, test-drive it in isolation, and call it from the old code. *Wrap* an existing method to add behavior before or after it. New code is test-driven from day one, and the untested area stops growing.
- **Cover and modify, not edit and pray.** Find the change point, find the test point, break dependencies, write tests, then change and refactor. Every legacy change goes through those steps.

Some modern tools make this faster:

- **Approval or snapshot testing** (ApprovalTests, `toMatchSnapshot`, `insta`) is characterization testing with tool support. Feed in a large range of inputs and record a golden master of the outputs.
- **Mutation testing** of the characterization suite shows how much behavior your net actually catches before you lean on it.
- **The strangler fig** approach replaces a legacy subsystem piece by piece behind a stable interface, with new pieces test-driven and old ones retired.
- **AI assistants** can draft characterization tests quickly. Treat them as a starting point: run every generated test against the real code and keep only the ones that pass *and* that you understand. A generated test that asserts what the code *should* do instead of what it *does* is not a characterization test.

The practical rule for a team adopting TDD midstream: every bug fix starts with a failing [Regression Test](05-red-bar-patterns.md#regression-test), every new feature is test-driven, and every change to an untested area starts with a characterization test at the change point. Coverage will grow where the code changes, which is where it matters most.

## Why Does TDD Work

**Beck in 2002.** He offers explanations, not proof, and says so. Fewer defects means less time debugging and less stress. Short feedback loops reduce the gap between making a mistake and noticing it. Tests document intent and give you the courage to refactor, so the design keeps improving instead of decaying. And underneath it all, TDD changes how you feel about the work: it turns fear into a steady rhythm of small, confirmed steps (see [Managing Fear](01-the-tdd-rhythm.md#managing-fear)). Beck is candid that no controlled study had settled the question.

**Today.** Plenty of studies now exist. They don't settle it either, and an honest account has to say so.

**What the studies found.**

- **Industrial case studies** tend to be favorable. In the best known, Nagappan, Maximilien, Bhat and Williams (2008) looked at four teams at Microsoft and IBM. Defect density fell by roughly 40–90% compared with similar non-TDD projects, while initial development time rose by roughly 15–35%, according to management estimates.
- **An early controlled experiment** by George and Williams (2003), with professional developers, found that the TDD group's code passed more of a set of black-box functional tests (about 18% more) and took somewhat longer to write (about 16%).
- **Academic experiments**, mostly with students, are more mixed. Erdoğmuş, Morisio and Torchiano (2005) found test-first developers wrote more tests, and that more tests went with higher productivity, but saw no significant quality difference. Several later replications found little or no difference on either measure.
- **Systematic reviews and meta-analyses** come out lukewarm. Turhan and colleagues' review in *Making Software* (2010) and Rafique and Mišić's meta-analysis (2013) found a small improvement in external quality on average, an unclear effect on productivity, and results that depend heavily on context. Industrial studies were more favorable than academic ones, and larger tasks more favorable than toy ones.
- **The most interesting result** is Fucci and colleagues (2017). They broke the TDD process into its parts and found that the *granularity and uniformity* of the cycle explained the outcomes better than whether the test was written first. Short, steady cycles mattered. Test-first order, considered alone, mattered less than people assumed.

**Why the evidence is weak.** Almost every study has serious limits:

- Subjects are often students doing tasks that take a few hours, which is far from the problems where TDD's design benefits would show up.
- *Conformance* is rarely measured. "The TDD group" may not have done TDD, and the control group may have written tests anyway.
- Industrial case studies can't randomize. Teams that choose TDD probably differ in other ways too.
- The things that matter most, such as long-term maintainability, ease of change and developer confidence, are the hardest to measure, so studies measure defect counts and hours instead.

**A fair summary.** There's moderate evidence that TDD reduces defects in industrial settings, at a cost in initial development time that is often recovered later and is sometimes not measured at all. There's no good evidence that it reliably *speeds up* development in the short term. And there are hints that much of the benefit comes from working in small, test-verified increments, which is what Beck stressed all along with gears, step size and the rhythm. Test-first order matters less than the slogan suggests.

That's consistent with how experienced practitioners describe it. TDD works by making feedback fast and cheap enough to use continually, and by shaping code into units small enough to test. If you get those two things another way, you get most of the benefit. If you write tests first in large, irregular batches, you get little of it. Beck's 2014 conversations with DHH and Martin Fowler ("Is TDD Dead?") arrived at much the same place. Beck described TDD as one way to get confidence, valuable when it fits the problem, and acknowledged there is work where he doesn't use it.

## TDD and Extreme Programming

**Beck in 2002.** TDD came out of XP, but the book presents it as something you can practice alone. Beck still points out how it reinforces the other XP practices:

- **Pairing.** Tests give a pair a shared, concrete focus, and the pair helps each other stick to the discipline when tired.
- **Working fresh.** TDD's rhythm makes it easier to stop at a clean point, and the [Break](05-red-bar-patterns.md#break) pattern says to stop before fatigue causes mistakes.
- **Continuous integration.** A thorough, fast suite is what makes frequent integration safe, and it lets each [Clean Check-in](06-testing-patterns.md#clean-check-in) leave the code in a known-good state.
- **Simple design.** You write only the code the tests ask for, so speculative generality has nowhere to go.
- **Refactoring.** The tests are the safety net, and refactoring removes the duplication that the [Two Rules](01-the-tdd-rhythm.md#the-two-rules) require you to remove.
- **Continuous delivery.** Code that's always working can be released at any time.

**Today.** Several of those practices won so completely that they've lost the XP label. Continuous integration and trunk-based development are the default at good shops, and continuous delivery is the goal. Refactoring has IDE support in every major language. Simple design survives as YAGNI. Pairing turned into ensemble (mob) programming at some companies, faded at others, and has a new and unsettled counterpart in AI pairing.

TDD itself has had a more mixed reception. It's widely taught and widely claimed, practiced in Beck's strict form less often, and has a well-known backlash. In the "Is TDD Dead?" conversations, DHH argued that strict unit-level TDD caused "test-induced design damage": layers of indirection added only to let the code be mocked. Beck's answer, roughly, was that heavy mocking had never been his practice, and that TDD is a tool for gaining confidence, not a religion. That exchange helped shift the mainstream toward behavior-level tests, fewer mocks and more pragmatic choices about where to draw the unit.

Beck's own later work keeps the XP spirit but sharpens it. *Canon TDD* (2023) restates the loop precisely, because "TDD" had come to mean too many different things. *Test Desiderata* (2019) replaces rules with trade-offs. TCR pushes step size to the extreme. *Tidy First?* (2023) separates structural changes from behavioral ones and asks when tidying pays off, which is the refactor step of red/green/refactor examined in detail. For more on all of these, see [Beyond the Book](11-beyond-the-book.md).

## The Fibonacci Example

Appendix II is Beck's smallest complete example of the rhythm. It's a good kata because the destination is obvious, so you can watch the *path*: [Fake It](07-green-bar-and-xunit-patterns.md#fake-it), then [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate), then [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation). Here it is again in TypeScript, with Rust alongside, and a modern finish at the end.

**1. Red, the starter test.** The simplest case is `fib(0) = 0`.

```ts
import { describe, it, expect } from "vitest";
import { fib } from "./fib";

describe("fib", () => {
  it("fib(0) is 0", () => {
    expect(fib(0)).toBe(0);
  });
});
```

**2. Green, Fake It.** Return the constant.

```ts
export const fib = (n: number): number => 0;
```

This isn't cheating. It proves the test runs, fails for the right reason, and passes, and it leaves a clear piece of duplication between the test's `0` and the code's `0`.

**3. Red, then green: triangulate with a second case.**

```ts
it("fib(1) is 1", () => {
  expect(fib(1)).toBe(1);
});
```

```ts
export const fib = (n: number): number => (n === 0 ? 0 : 1);
```

**4. Refactor the tests.** Two copies of the same test shape are duplication in the *tests*. Beck notices the same thing and turns the cases into a table. In Vitest that's `it.each`:

```ts
describe("fib", () => {
  it.each([
    [0, 0],
    [1, 1],
  ])("fib(%i) is %i", (n, expected) => {
    expect(fib(n)).toBe(expected);
  });
});
```

Adding a case now takes one line. That lowers the cost of each new test, so you'll add more of them.

**5. A test that passes immediately.** Add `[2, 1]`. It's green with no code change, because `fib(2)` happens to equal the constant `1`. That's normal, and worth noticing: a test that passes at once teaches you nothing about the code, but it does pin down behavior. Keep it and move on.

**6. Red: `[3, 2]`.** Now the code must change. The quickest green is to special-case it:

```ts
export const fib = (n: number): number => (n === 0 ? 0 : n <= 2 ? 1 : 2);
```

**7. Refactor: remove duplication between test and code.** This is the key step in the kata. Where does the `2` come from? It's `1 + 1`. The first `1` is `fib(2)`, which is `fib(n - 1)`. The second `1` is `fib(1)`, which is `fib(n - 2)`. Replace the constants, one at a time, with the expressions they stand for, keeping the bar green after each replacement:

```ts
// 2  →  1 + 1  →  fib(n - 1) + 1  →  fib(n - 1) + fib(n - 2)
export const fib = (n: number): number =>
  n === 0 ? 0 : n <= 2 ? 1 : fib(n - 1) + fib(n - 2);
```

Then the guards simplify. Once the recursive case exists, `n <= 2 → 1` is only needed for `n === 1`, since `fib(2) = fib(1) + fib(0) = 1 + 0`:

```ts
export const fib = (n: number): number => (n <= 1 ? n : fib(n - 1) + fib(n - 2));
```

That's what triangulation is for. You didn't *guess* the recurrence. You removed duplication until it appeared.

**8. Obvious Implementation from here.** Add `[4, 3]`, `[5, 5]`, `[10, 55]`. They all pass. Once the general form is in place, further examples confirm it rather than drive it. If you had known the recurrence from the start, which for Fibonacci you did, writing it at step 2 would have been a perfectly good Obvious Implementation. The slow path is for when you *don't* know the answer, and practicing it on a problem you do know is how you learn to trust it.

Here is the same end state in Rust:

```rust
pub fn fib(n: u32) -> u64 {
    if n <= 1 { n as u64 } else { fib(n - 1) + fib(n - 2) }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn known_values() {
        for (n, expected) in [(0, 0), (1, 1), (2, 1), (3, 2), (4, 3), (5, 5), (10, 55)] {
            assert_eq!(fib(n), expected, "fib({n})");
        }
    }
}
```

**A modern finish.** The book stops at the recursive version. A present-day practitioner would take three more steps, each protected by the table that's already in place.

*Refactor for performance.* The naive recursion takes exponential time. Switch to iteration and keep the tests green. This is a pure refactoring, exactly what a structure-insensitive suite should allow without complaint:

```ts
export const fib = (n: number): number => {
  let [a, b] = [0, 1];
  for (let i = 0; i < n; i++) [a, b] = [b, a + b];
  return a;
};
```

*Add a property.* The table checks a handful of points. A property checks the defining relation over many inputs:

```ts
import fc from "fast-check";

it("satisfies the recurrence", () => {
  fc.assert(
    fc.property(fc.integer({ min: 0, max: 70 }), (n) => fib(n + 2) === fib(n + 1) + fib(n)),
  );
});
```

*Decide the boundary, test-first.* Fibonacci grows fast. In TypeScript, `number` loses integer precision after `fib(78)`, and in Rust, `u64` overflows after `fib(93)`. The 2002 example never had to decide what happens there. Today you should, and the test should come first:

```rust
pub fn checked_fib(n: u32) -> Option<u64> {
    let (mut a, mut b) = (0u64, 1u64);
    for _ in 0..n {
        let next = a.checked_add(b)?;
        a = b;
        b = next;
    }
    Some(a)
}

#[cfg(test)]
mod boundary {
    use super::*;
    use proptest::prelude::*;

    #[test]
    fn largest_u64_fibonacci_fits_and_the_next_does_not() {
        assert_eq!(checked_fib(93), Some(12_200_160_415_121_876_738));
        assert_eq!(checked_fib(94), None);
    }

    proptest! {
        #[test]
        fn recurrence_holds(n in 0u32..92) {
            let (a, b, c) = (checked_fib(n), checked_fib(n + 1), checked_fib(n + 2));
            prop_assert_eq!(c, Some(a.unwrap() + b.unwrap()));
        }
    }
}
```

There's a subtlety in that loop. It computes one value past the one it returns, so `checked_fib(93)` returns `None` even though `fib(93)` fits. The boundary test catches this immediately: it goes red on the first assertion. That's exactly why the test is worth writing before trusting the code. The fix keeps the lookahead from overflowing by returning before the final addition:

```rust
pub fn checked_fib(n: u32) -> Option<u64> {
    if n == 0 { return Some(0); }
    let (mut a, mut b) = (0u64, 1u64);
    for _ in 1..n {
        let next = a.checked_add(b)?;
        a = b;
        b = next;
    }
    Some(b)
}
```

Returning `Option` makes the function total (see the `domain-modeling-made-functional` skill): every input gets a defined answer, and the type tells callers that "too large" is possible. (In TypeScript the equivalent is switching to `bigint`, which removes the limit entirely.)

**What the kata is for.** Nobody needs to test-drive Fibonacci. The point is to practice the *moves* on a problem small enough that you can watch yourself make them: faking, noticing duplication, turning constants into expressions, shifting gears once the shape is clear, and then, with the net in place, refactoring for speed and pinning the edges. If you do it as a timed kata a few times, try it once under TCR. Every misstep gets reverted, and you'll learn quickly how small "small enough" is.

---

[← Back to Overview](00-overview.md)
