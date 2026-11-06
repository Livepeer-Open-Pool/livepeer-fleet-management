# Test list guide

The test list is the only planning artifact TDD asks for. It holds every behavior you know you need so your head does not have to, absorbs every distraction that arrives mid-cycle, and tells you when you are done. Canon TDD makes it step 1 ([catalog](catalog/11-beyond-the-book.md#the-workflow-step-by-step)); the book keeps one visible throughout the Money example ([catalog](catalog/02-the-money-example.md#the-test-list)). For an AI agent it doubles as the task spec, the plan and the progress record that survives context limits.

## What an item is

An item is **one observable behavior, stated in plain language, small enough for one cycle**.

| Good item | Why | Bad item | Why it is bad |
|---|---|---|---|
| "a quoted field may contain a comma" | Behavior, testable, one cycle | "add a Tokenizer class" | Implementation decision; locks design before tests teach anything |
| "the request after the limit is rejected" | Observable outcome | "store timestamps in a Map<string, number[]>" | Structure; produces structure-sensitive tests |
| "45 hours at $10.00 pays $475.00 (400 + 5 × 15)" | Example with evident arithmetic | "overtime works" | Not checkable; no example |
| "negative hours are rejected with InvalidHours" | Error path with a named outcome | "handle errors" | Unbounded |
| "round trip: parse(format(rows)) == rows for rows without empty fields" | A property is a fine item | "test the parser thoroughly" | No stopping point |

Rules from Canon TDD and the book:

- **Behavior, not design.** Implementation notes go in a separate "refactoring ideas" line, not on the list ([catalog](catalog/11-beyond-the-book.md#the-mistakes-canon-tdd-calls-out)).
- **A list, not a batch of tests.** Do not convert every item into test code up front. One item becomes one test at a time ([Test List](catalog/04-test-driven-development-patterns.md#test-list)). Batches are fine for tests that check rather than drive design: characterization tests before a refactor, examples transcribed from an agreed specification as an acceptance check, property-based tests.
- **A guess, not a contract.** Expect to add, split and drop items. Removing an item is as useful as adding one.

## Where items come from

Work through these sources in a few minutes. Stop when new items stop appearing, not when you reach a count.

1. **The requirement's examples.** Each concrete example a stakeholder gave becomes an item, with its numbers.
2. **The degenerate cases.** Empty, zero, one, none, null-equivalent. These are [Starter Test](catalog/05-red-bar-patterns.md#starter-test) candidates.
3. **One, then many.** The single-object rule first, then the collection ([One to Many](catalog/07-green-bar-and-xunit-patterns.md#one-to-many)); empty and one-element collections explicitly.
4. **Boundaries.** Exactly at the limit, one below, one above; window edges; month ends, leap days, time zones; integer overflow; precision.
5. **Error paths.** Invalid input, missing collaborator answers, timeouts, partial failure. Each with a named outcome ([Exception Test](catalog/07-green-bar-and-xunit-patterns.md#exception-test), [Crash Test Dummy](catalog/06-testing-patterns.md#crash-test-dummy)).
6. **Interactions that are the behavior.** "Sends exactly one receipt", "publishes OrderPlaced once".
7. **Fears.** Anything you are worried about gets an item; that is what the tests are for ([Managing Fear](catalog/01-the-tdd-rhythm.md#managing-fear)).
8. **Unfamiliar libraries.** Assumptions about third-party behavior become [Learning Test](catalog/05-red-bar-patterns.md#learning-test) items, kept apart from domain items.
9. **Properties.** Algebraic laws, round trips, invariants, oracle comparisons ([catalog](catalog/11-beyond-the-book.md#common-property-shapes)), usually after the first few examples are green.

A community mnemonic for steps 2 to 5 is ZOMBIES (Zero, One, Many, Boundaries, Interface, Exceptions, Simple), from James Grenning. It is not in Beck's book; use it as a prompt, not a rule.

## Open questions are items too

Some items cannot be written until a human decides. Mark them `[?]` and ask. Never decide a business rule silently by picking the expected value yourself.

```text
[?] exactly $50.00: free shipping or not? ("free over $50" is ambiguous)
[?] odd rate with odd overtime hours: round half-cents up, down, or banker's?
[?] limit of zero: reject everything, or reject the configuration?
```

The green-bar strategies decide *how* code is written, never *what* correct means ([catalog](catalog/07-green-bar-and-xunit-patterns.md#worked-example-three-roads-to-the-same-green)).

## Ordering the list

Order once at the start, then re-pick before every cycle. The rule is **known to unknown**: each test grows outward from what already works ([One Step Test](catalog/05-red-bar-patterns.md#one-step-test)).

```text
Is there a reported bug?                         -> its reproduction goes first (Regression Test)
Is this the first test of the module?            -> a Starter Test: empty / zero / do-nothing
Relying on unknown third-party behavior?         -> a Learning Test before production code
Otherwise                                        -> the item that teaches something AND needs one move
Is the best item still too big?                  -> split it: write the child items above it
Scary item that never gets picked?               -> it needs child items, not avoidance
```

Ordering heuristics:

| Prefer earlier | Prefer later |
|---|---|
| Items that force interface decisions cheaply (names, return types, error shape) | Items that need several new concepts at once |
| One object | Many objects |
| Happy path of the core rule | Rare error combinations |
| Pure calculation | I/O, concurrency, time |
| Items with known answers | `[?]` items still waiting on a decision |

Do not order by layer ("all repository tests, then all service tests"). That is the structure-driven ordering One Step Test replaces.

## Keeping it alive

Markers:

```text
[ ] pending                     [x] done: red seen, now green
[=] passed immediately          [+] added this session
[-] dropped (say why)           [?] open question for a human
later: out-of-scope ideas, parked
refactor ideas: structural notes, kept off the behavior list
```

- **After every cycle**, cross off, add what you noticed ([Another Test](catalog/05-red-bar-patterns.md#another-test)), and drop what no longer matters.
- **When a test passes immediately**, keep it if it documents a requirement (mark `[=]`), and note that it drove no code.
- **When a bug escapes**, add the reproduction and then the category it reveals (step 4 of [Regression Test](catalog/05-red-bar-patterns.md#regression-test)).
- **At the end**, review `later` and `[?]` with the user. Items left unreviewed suggest coverage that does not exist.

## Where to keep it

| Place | Good for | Watch out |
|---|---|---|
| In the agent's report each cycle | Always; the user sees progress | Must be reprinted, not summarized away |
| In the test file as pending markers (`it.todo`, `#[ignore = "..."]`, `pytest.mark.skip(reason=...)`, `t.Skip`, `@Disabled`) | The runner shows the list every run | Clear or convert them before finishing; skipped tests rot |
| A comment block at the top of the test module | Rust and Go, where pending markers are clumsy | Easy to forget to update |
| A tracker (issue checklist, beads) | Work that spans sessions or people | Too heavy for one sitting |

```ts
describe("parseCsv", () => {
  it("returns no rows for empty input", () => { expect(parseCsv("")).toEqual([]); });
  it.todo("one line yields one row of fields");
  it.todo("a quoted field may contain a comma");
  // later: custom delimiters, streaming
});
```

```rust
// Test list: parse_csv
// [x] empty input yields no rows
// [ ] one line yields one row of fields
// [ ] a quoted field may contain a comma
// later: custom delimiters, streaming
```

## Worked example: a list from a vague request

Request: "Add a late fee to tool rentals. $3 per day late, first day is a grace day, never more than the tool's replacement cost."

```text
Late fee (integer cents)
[ ] returned on time: fee 0                                   <- starter; settles signature + Money type
[ ] returned 1 day late: fee 0 (grace day)
[ ] returned 2 days late: fee 300 (1 chargeable day × 300)
[ ] returned 5 days late: fee 1200 (4 × 300)                  <- triangulates days - 1
[ ] fee is capped at replacement cost: 30 days late, cost 5000 -> 5000
[ ] exactly at the cap: fee equals cost, not more             <- boundary
[ ] return before due date: fee 0                              <- negative days
[?] is "a day" a calendar day in the store's time zone, or 24 hours?
[?] does the grace day apply when the rental itself was 1 day?
later: holidays, member discounts
refactor ideas: maybe a LateFeePolicy value once a second policy exists
```

Notice what is absent: no "LateFeeCalculator class", no "use a strategy", no mocks. The only seam the list implies is time, and only if the `[?]` answer is "24 hours".

## Handing a list to an agent

When a human gives the list to an agent (or an agent proposes one for approval), include the working rules with it:

```markdown
## Task: late fee (src/late-fee.ts)
Work through this list one item at a time. For each item: write one failing test,
run it and confirm it fails for the right reason, make it pass with the smallest
change, run the whole suite, commit, then show me the cycle report.
Do not modify existing tests. Do not decide [?] items; ask.
Propose new items as [+]; do not implement them until I accept them.
```

The human keeps ownership of *what*; the agent's implementation is judged by the tests and by review, not prescribed by the list ([catalog](catalog/11-beyond-the-book.md#writing-the-test-list-for-the-agent)).

## Test list smells

| Smell | Remedy |
|---|---|
| Items name classes, methods or data structures | Rewrite as observable behavior; move design notes to "refactor ideas" |
| Every item already written as a failing test | Keep one; return the rest to the list |
| No degenerate, boundary or error items | Run the sources checklist above |
| One giant item ("checkout works end to end") | Keep it as the outer acceptance item; list child items under it ([Child Test](catalog/06-testing-patterns.md#child-test)) |
| Items without examples or numbers | Add a concrete example with evident arithmetic |
| `[?]` items answered by the agent's own guess | Ask the user; record the answer in the item |
| The list was written once and never updated | Update after every cycle; reprint it in each report |
| `later` grows forever | Review it with the user at the end of the session |
