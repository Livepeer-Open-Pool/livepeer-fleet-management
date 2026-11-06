# Test-Driven Development: Deep-Dive Reference

This is the master index for a deep dive into *Test-Driven Development: By Example* by **Kent Beck** (Addison-Wesley, 2002). It also covers Beck's later writing, which restates and sharpens the practice:

- **Canon TDD** (2023)
- **Test Desiderata** (2019)
- **TCR**, "test && commit || revert" (2018)
- ***Tidy First?*** (2023)
- the 2014 **"Is TDD Dead?"** conversations with DHH and Martin Fowler

The book's own code is Java (Money) and Python (xUnit). Here every example is **re-implemented in TypeScript** (Vitest-style) and **Rust** (`cargo test`), and each pattern has a "Modern Practice" section on how it looks with today's tools: property-based testing, mutation testing, test-double libraries, CI.

## The Book in One Picture

Beck's aim is *clean code that works*. TDD gets there by doing the two halves in order: **make it work, then make it right**.

```mermaid
flowchart LR
    L[📝 Test List] --> R
    R["🔴 RED<br/>write one small failing test<br/>(Assert First, Evident Data)"] --> G
    G["🟢 GREEN<br/>make it pass quickly<br/>(Fake It · Triangulate · Obvious Implementation)"] --> F
    F["🔵 REFACTOR<br/>remove duplication<br/>(Reconcile Differences, Extract Method, ...)"] --> L
    F -. "new ideas" .-> L
```

**The two rules:**
1. Write new code only when an automated test has failed.
2. Eliminate duplication.

Everything else in the book follows from these two rules and from managing **fear**. Tests give you feedback, feedback gives you confidence, and confidence lets you change your **step size**, which Beck compares to shifting gears.

## How the Book Is Organized

| Part | What it is | Here |
|---|---|---|
| **I. The Money Example** (ch. 1–17) | A multi-currency `Money` object built test by test, ending in the `Expression` / `Sum` / `Bank.reduce` design | [Essay: The Money Example](02-the-money-example.md) |
| **II. The xUnit Example** (ch. 18–24) | A test framework built test-first, using itself to test itself | [Essay: The xUnit Example](03-the-xunit-example.md) |
| **III. Patterns for TDD** (ch. 25–32) | A catalog of the tactics: what to test, how to get to green, test doubles, design patterns, refactorings | Pattern files 04–09, plus [Mastering TDD](10-mastering-tdd.md) |

Every pattern file uses the same layout:

- **Intent** and **Sources**: the pattern in one sentence, and where it comes from.
- **Problem**: the situation the pattern answers.
- **The Pattern**: how it works, with red → green → refactor code in TypeScript and Rust.
- **Proper Use Cases**: concrete scenarios where it fits.
- **When Not to Use / Pitfalls**: misuse, and where modern practice disagrees with the 2002 book.
- **Modern Practice**: how it looks with today's tools.
- **Related Patterns**: cross-links to patterns that work alongside it.

---

## Full Index

### 1. [The TDD Rhythm](01-the-tdd-rhythm.md)

| Pattern | In one line |
|---|---|
| [Red Green Refactor](01-the-tdd-rhythm.md#red-green-refactor) | Write a failing test, make it pass with the least code you can, then clean up. Repeat every few minutes. |
| [The Two Rules](01-the-tdd-rhythm.md#the-two-rules) | Write new code only for a failing test, and eliminate duplication. |
| [Clean Code That Works](01-the-tdd-rhythm.md#clean-code-that-works) | The goal. Make it work first, then make it right; never both at once. |
| [Managing Fear](01-the-tdd-rhythm.md#managing-fear) | Tests turn anxiety about breaking things into concrete, checkable feedback. |
| [Step Size](01-the-tdd-rhythm.md#step-size) | Take tiny steps when unsure and bigger ones when confident; shift gears as needed. |

### 2. [Part I: The Money Example](02-the-money-example.md) (essay)
The test list → `$5 * 2 = $10` → value objects → removing the Dollar/Franc duplication → the `Expression` imposter → `Bank.reduce` → mixed-currency addition, plus the retrospective. TS and Rust throughout.

### 3. [Part II: The xUnit Example](03-the-xunit-example.md) (essay)
Bootstrapping a test framework test-first, step by step: `WasRun` → setUp/tearDown → the log string → `TestResult` → handling failures → `TestSuite`. Modern test runners descend from this design.

### 4. [Test-Driven Development Patterns](04-test-driven-development-patterns.md) (ch. 25)

| Pattern | In one line |
|---|---|
| [Test](04-test-driven-development-patterns.md#test) | An automated test you can run at any moment, not a manual check done under stress. |
| [Isolated Test](04-test-driven-development-patterns.md#isolated-test) | Tests that don't affect one another, in any order. That also pushes the design toward cohesion. |
| [Test List](04-test-driven-development-patterns.md#test-list) | Write down every test you can think of before you start, and keep adding to it. |
| [Test First](04-test-driven-development-patterns.md#test-first) | Write the test before the code it tests. |
| [Assert First](04-test-driven-development-patterns.md#assert-first) | Write the assertion first and work backwards to the setup. |
| [Test Data](04-test-driven-development-patterns.md#test-data) | Use data that is easy to read and that tells the cases apart. |
| [Evident Data](04-test-driven-development-patterns.md#evident-data) | Show how the expected value is calculated instead of using a magic number. |

### 5. [Red Bar Patterns](05-red-bar-patterns.md) (ch. 26)

| Pattern | In one line |
|---|---|
| [One Step Test](05-red-bar-patterns.md#one-step-test) | Pick the next test that teaches you something and that you can make pass. |
| [Starter Test](05-red-bar-patterns.md#starter-test) | Start with a trivial case, such as empty or zero, to get the scaffolding in place. |
| [Explanation Test](05-red-bar-patterns.md#explanation-test) | Explain behavior to others by writing it as a test. |
| [Learning Test](05-red-bar-patterns.md#learning-test) | Write tests against a third-party API to learn how it behaves and to catch changes when you upgrade. |
| [Another Test](05-red-bar-patterns.md#another-test) | When a new idea comes up, add it to the list instead of going off on a tangent. |
| [Regression Test](05-red-bar-patterns.md#regression-test) | Before fixing a bug, write the test you should have written in the first place. |
| [Break](05-red-bar-patterns.md#break) | When you're stuck, step away. |
| [Do Over](05-red-bar-patterns.md#do-over) | When you're lost, throw the code away and start again. |
| [Cheap Desk Nice Chair](05-red-bar-patterns.md#cheap-desk-nice-chair) | Spend on your comfort and keep a pace you can sustain. |

### 6. [Testing Patterns](06-testing-patterns.md) (ch. 27)

| Pattern | In one line |
|---|---|
| [Child Test](06-testing-patterns.md#child-test) | If a test is too big to pass, write a smaller test first. |
| [Mock Object](06-testing-patterns.md#mock-object) | Replace an expensive or complicated resource with a fake version. Covers the dummy/stub/spy/mock/fake taxonomy. |
| [Self Shunt](06-testing-patterns.md#self-shunt) | The test object stands in for the collaborator itself. |
| [Log String](06-testing-patterns.md#log-string) | Record the order of calls in a string and assert on it. |
| [Crash Test Dummy](06-testing-patterns.md#crash-test-dummy) | A fake object that throws on purpose, to test error handling. |
| [Broken Test](06-testing-patterns.md#broken-test) | Working alone, end the day on a failing test so you know where to restart. |
| [Clean Check-in](06-testing-patterns.md#clean-check-in) | Working on a team, check in only when every test passes. |

### 7. [Green Bar and xUnit Patterns](07-green-bar-and-xunit-patterns.md) (ch. 28–29)

| Pattern | In one line |
|---|---|
| [Fake It](07-green-bar-and-xunit-patterns.md#fake-it) | Return a constant, then replace constants with real expressions step by step. |
| [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate) | Generalize only when two or more examples force you to. |
| [Obvious Implementation](07-green-bar-and-xunit-patterns.md#obvious-implementation) | If you know the answer, type it. If the bar turns red, slow down. |
| [One to Many](07-green-bar-and-xunit-patterns.md#one-to-many) | Make the operation work for one object first, then for a collection. |
| [Assertion](07-green-bar-and-xunit-patterns.md#assertion) | Boolean checks that verify behavior, not internals. |
| [Fixture](07-green-bar-and-xunit-patterns.md#fixture) | Shared setup for tests, via setUp, builders or factory helpers. |
| [External Fixture](07-green-bar-and-xunit-patterns.md#external-fixture) | Release external resources in tearDown, or with `Drop` in Rust. |
| [Test Method](07-green-bar-and-xunit-patterns.md#test-method) | One method per test case, named after the behavior. |
| [Exception Test](07-green-bar-and-xunit-patterns.md#exception-test) | Check that the expected errors are raised, or returned as a `Result` in Rust. |
| [All Tests](07-green-bar-and-xunit-patterns.md#all-tests) | One command runs every test. |

### 8. [Design Patterns in TDD](08-design-patterns.md) (ch. 30)

| Pattern | In one line |
|---|---|
| [Command](08-design-patterns.md#command) | Package an invocation as an object (today, often a closure). |
| [Value Object](08-design-patterns.md#value-object) | Immutable objects compared by value, like `Money`. |
| [Null Object](08-design-patterns.md#null-object) | A do-nothing object instead of null checks (compare `Option`). |
| [Template Method](08-design-patterns.md#template-method) | A fixed sequence of steps with overridable parts, like setUp → run → tearDown. |
| [Pluggable Object](08-design-patterns.md#pluggable-object) | Replace repeated conditionals with polymorphism. |
| [Pluggable Selector](08-design-patterns.md#pluggable-selector) | Choose behavior by name or by passing a function, as in running a test method by name. |
| [Factory Method](08-design-patterns.md#factory-method) | Create objects through a method, like `Money.dollar(5)`, so you can change the class behind it later. |
| [Imposter](08-design-patterns.md#imposter) | A new implementation of an existing interface, like `Sum` acting as an `Expression`. |
| [Composite](08-design-patterns.md#composite) | A collection that behaves like a single item, like `TestSuite`. |
| [Collecting Parameter](08-design-patterns.md#collecting-parameter) | Pass an object in to collect results, like `TestResult`. |
| [Singleton](08-design-patterns.md#singleton) | A single global instance. Beck's advice is not to use it; modern code uses dependency injection. |

### 9. [Refactoring in TDD](09-refactoring.md) (ch. 31)

| Pattern | In one line |
|---|---|
| [Reconcile Differences](09-refactoring.md#reconcile-differences) | Make two similar pieces of code identical step by step, then merge them. |
| [Isolate Change](09-refactoring.md#isolate-change) | Isolate the part that needs to change before changing it. |
| [Migrate Data](09-refactoring.md#migrate-data) | Change a data representation while keeping both the old and new forms live. |
| [Extract Method](09-refactoring.md#extract-method) | Move part of a long method into a new, named method. |
| [Inline Method](09-refactoring.md#inline-method) | Replace a call with the method's body, to undo an abstraction that's in the way. |
| [Extract Interface](09-refactoring.md#extract-interface) | Introduce an interface so a second implementation can exist. |
| [Move Method](09-refactoring.md#move-method) | Move behavior to the object whose data it uses. |
| [Method Object](09-refactoring.md#method-object) | Turn a complicated method into an object of its own. |
| [Add Parameter](09-refactoring.md#add-parameter) | Widen a method's signature safely. |
| [Method Parameter to Constructor Parameter](09-refactoring.md#method-parameter-to-constructor-parameter) | When a parameter is passed to every call, move it into the constructor. |

### 10. [Mastering TDD](10-mastering-tdd.md) (essay, ch. 32 + Appendix II)
Step size, what not to test, how to tell whether tests are good, when to delete tests, enormous systems, application-level tests, switching to TDD partway through a project (legacy code), and why TDD works (and what the research says). Also its relation to XP, and the Fibonacci kata.

### 11. [Beyond the Book: TDD Since 2002](11-beyond-the-book.md) (essay)
- Beck's later writing: Canon TDD, Test Desiderata, TCR and *Tidy First?*.
- Schools and techniques: classicist vs mockist (GOOS), property-based testing, mutation testing.
- Debates and current practice: "Is TDD Dead?", TDD with AI coding assistants, and a modern toolkit for each language.

---

## Quick-Finder

| If you're… | Reach for |
|---|---|
| Staring at a blank editor and don't know the first test | [Test List](04-test-driven-development-patterns.md#test-list), [Starter Test](05-red-bar-patterns.md#starter-test) |
| Unsure how to make a test pass | [Fake It](07-green-bar-and-xunit-patterns.md#fake-it), then [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate) |
| Getting surprising red bars | Smaller [Step Size](01-the-tdd-rhythm.md#step-size), [Child Test](06-testing-patterns.md#child-test), [Do Over](05-red-bar-patterns.md#do-over) |
| Facing a slow database, network or clock | [Mock Object](06-testing-patterns.md#mock-object), [Self Shunt](06-testing-patterns.md#self-shunt), [Crash Test Dummy](06-testing-patterns.md#crash-test-dummy) |
| Learning an unfamiliar library | [Learning Test](05-red-bar-patterns.md#learning-test) |
| Fixing a production bug | [Regression Test](05-red-bar-patterns.md#regression-test) |
| Looking at two near-duplicate classes | [Reconcile Differences](09-refactoring.md#reconcile-differences) |
| Dealing with tests that break on every refactor | [Test Desiderata](11-beyond-the-book.md) (structure-insensitive), [Refactoring Safety Net](09-refactoring.md#refactoring-safety-net) |
| Working with untested legacy code | [Switching to TDD Midstream](10-mastering-tdd.md#switching-to-tdd-midstream) |
| Wondering whether your tests are any good | [How Do You Know If You Have Good Tests](10-mastering-tdd.md#how-do-you-know-if-you-have-good-tests), mutation testing in [Beyond the Book](11-beyond-the-book.md) |
| Using an AI agent to write code | [TDD with AI Coding Assistants](11-beyond-the-book.md#tdd-with-ai-coding-assistants) |

## Connections to the Other Deep Dives

| TDD | Related elsewhere |
|---|---|
| Value Object (the Money example) | DDD Value Objects (see the `domain-driven-design` skill), DDD Closure of Operations (see the `domain-driven-design` skill) (`Money + Money → Money`) |
| Imposter / Expression | DDD Specification (see the `domain-driven-design` skill) (composable objects behind one interface) |
| Isolated Test, pure code that is easy to test | DDD Side-Effect-Free Functions (see the `domain-driven-design` skill), DMMF Total Functions (see the `domain-modeling-made-functional` skill) |
| Application-level tests (ATDD/BDD) | Event Modeling Given-When-Then Specifications (see the `event-modeling` skill), Executable Specifications (see the `event-modeling` skill) |
| Mock Object at service boundaries | MSP Consumer-Driven Contract Test (see the `microservices-patterns` skill), Service Component Test (see the `microservices-patterns` skill) |

## Suggested Reading Paths

- **New to TDD:** [The TDD Rhythm](01-the-tdd-rhythm.md), then [The Money Example](02-the-money-example.md), [Green Bar Patterns](07-green-bar-and-xunit-patterns.md), and [Canon TDD](11-beyond-the-book.md#canon-tdd).
- **Practicing TDD but it feels slow or brittle:** [Step Size](01-the-tdd-rhythm.md#step-size), then [Testing Patterns](06-testing-patterns.md), [Mastering TDD](10-mastering-tdd.md) and [Test Desiderata](11-beyond-the-book.md#test-desiderata).
- **Leading a team:** [Clean Check-in](06-testing-patterns.md#clean-check-in), then [Refactoring](09-refactoring.md) and [Beyond the Book](11-beyond-the-book.md).
- **Building infrastructure or a framework:** [The xUnit Example](03-the-xunit-example.md), then [Design Patterns in TDD](08-design-patterns.md).
