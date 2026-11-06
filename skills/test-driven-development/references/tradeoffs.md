# Tradeoffs

The recurring "it depends" questions in TDD, resolved into explicit criteria. Each matrix states what an option buys, what it costs, and the signals that should decide it. When two criteria conflict, say so and pick by the risk that matters most in this codebase.

## 1. Which gear: Fake It, Triangulate, Obvious Implementation

| Criterion | Obvious Implementation | Fake It | Triangulate |
|---|---|---|---|
| Your confidence | High: you can type it now | Partial | Low: you have examples, not the rule |
| Cost per test | Lowest | Low, plus refactor steps | Highest: extra tests, some deleted later |
| Risk | A surprising red hides several mistakes | Leaving the fake in | Over-fitted, example-shaped code |
| Shift signal | Surprising red: shift down | Cannot explain the constant: add a bearing | Rule clear after two or three bearings: shift up |

**Default:** Obvious Implementation; earn the right to stay there. A typo-red is not a shift signal; a red you cannot explain in seconds is ([Choosing a Green Bar Strategy](catalog/07-green-bar-and-xunit-patterns.md#choosing-a-green-bar-strategy)).

## 2. Step size

| Take small steps when | Take larger steps when |
|---|---|
| Unfamiliar domain or code; time, money, concurrency | The code is familiar and the rule obvious |
| You were just surprised | You have had a run of expected greens |
| Teaching, pairing, or reviewing an agent's work | Mapping, wiring, glue under good integration tests |
| The suite is fast | (A slow suite pushes you to batch; fix the suite instead) |

The skill is being *able* to take tiny steps, not always taking them ([Step Size](catalog/01-the-tdd-rhythm.md#step-size)). For agents, "larger" still means a diff reviewable in one sitting.

## 3. Test-first, test-after, or no automated test

| Option | Buys | Costs | Fits when |
|---|---|---|---|
| Test-first (TDD) | Tests proven able to fail; design pressure on interfaces; scope control; a spec an agent can execute | Discipline; upfront thought on each behavior | Business rules, parsers, bug fixes, APIs, anything risky |
| Test-after | Coverage of code already written | Tests tend to confirm what the code does; never seen failing; less design pressure | Spike code kept anyway, legacy characterization; check by breaking the code or mutation testing |
| No dedicated test | Zero upkeep | No protection | Trivial getters, generated code, pure config, code covered by a higher-level test |

The research suggests short, steady cycles explain more of the benefit than test-first order alone (Fucci et al., 2017, per the catalog; unverified here, see [sources](sources.md)). Order still matters for agents, because red is the only proof a generated test can fail.

## 4. Classicist vs mockist

| Criterion | Lean classicist | Lean mockist |
|---|---|---|
| Nature of the code | Computation: pricing, payroll, parsing, rules | Coordination: controllers, sagas, event handlers |
| Collaborators | Values and pure functions | Ports to external effects |
| Expected refactoring | Heavy | Interfaces still being discovered |
| What "done" looks like | A returned value or final state | A message sent, an event published, a charge made |
| Failure mode to watch | Big shared fixtures, unspecific failures | Tests restating the implementation; mock drift |

**Usual answer:** both, by area. Classicist in the domain core, doubles at architectural ports, adapters tested against the real dependency ([When each fits](catalog/11-beyond-the-book.md#when-each-fits)).

## 5. Real dependency, fake, stub or mock

| Option | Speed | Predictive | Structure-insensitive | Use when |
|---|---|---|---|---|
| Real (in-process) | Fast | High | High | Values, domain objects, pure functions |
| Real infrastructure (container) | Slow-ish | Highest | High | Adapter tests: SQL, serialization, broker semantics |
| Fake | Fast | Medium (needs contract test) | High | Owned ports used by many tests |
| Stub | Fast | Low to medium | High | Canned indirect inputs |
| Spy / mock | Fast | Low | Low | Outgoing effect *is* the behavior |

## 6. Fast vs predictive: the suite mix

| Signal | Shift the mix toward |
|---|---|
| Bugs escape at integration seams (SQL, wiring, serialization) | More medium tests against real infrastructure; contract tests |
| Inner loop is slow; people stop running tests | More small tests; move behavior checks out of UI and full-app tests |
| Refactoring breaks many tests | Fewer interaction tests; more behavior-level tests at module boundaries |
| End-to-end tests flaky | Fewer of them; push assertions down; keep a thin set of real journeys |

A slow broad test is fine if it is deliberately the predictive one and there are few ([The tradeoffs](catalog/11-beyond-the-book.md#the-tradeoffs)).

## 7. Inline setup, `beforeEach`, or builders

| Option | Buys | Costs | Use when |
|---|---|---|---|
| Inline setup | Each test reads top to bottom | Duplication; constructor changes ripple | Few tests, or setup that is the point of the test |
| `beforeEach` fixture | Less duplication; groups tests by scenario | Mystery guest; reader scrolls for meaning | A named scenario shared by a `describe` |
| Builders / factories with defaults | Short tests stating only what matters; one place to change | A small test-only API to maintain | Domain objects with many required fields |

Readability beats DRY in tests ([Fixture](catalog/07-green-bar-and-xunit-patterns.md#fixture)).

## 8. Examples vs properties

| Criterion | Example tests | Property tests |
|---|---|---|
| Driving the first steps | Better: Fake It and Triangulate need concrete cases | Poor: hard to pass one step at a time |
| Documenting intent for readers | Better | Good for laws and round trips |
| Finding unthought-of edge cases | Weak | Strong (with shrinking) |
| Catching special-casing and forgotten fakes | Weak | Strong |
| Determinism | Fixed | Needs logged seeds and replay |

**Usual answer:** drive with examples, then add a property in the refactor step or as a later list item; keep shrunk counterexamples as named regression tests ([Fitting PBT into the TDD loop](catalog/11-beyond-the-book.md#fitting-pbt-into-the-tdd-loop)).

## 9. Coverage vs mutation testing

| | Coverage | Mutation testing |
|---|---|---|
| Answers | Which lines ran | Would a test notice if this line were wrong? |
| Cost | Cheap, every run | Expensive: reruns the suite per mutant |
| Good as | A floor showing untested code | A reading list of weak spots on risky modules |
| Misuse | As a target | Chasing 100% (equivalent mutants cannot be killed) |

Run mutation testing incrementally, on the diff or on the module you care most about; consider a CI threshold only after reading survivors ([Using it well](catalog/11-beyond-the-book.md#using-it-well)).

## 10. Tidy first, after, later or never

| Choose | When |
|---|---|
| **First** | The next test will be hard to pass because the code is tangled, and tidying makes that change easy now |
| **After** | You now understand what the code wanted to be; the refactor step of the cycle |
| **Later** | Worth doing but not urgent; record it and batch it |
| **Never** | Code about to be deleted or that will not change again |

Always in separate commits from behavior ([Tidy First](catalog/11-beyond-the-book.md#tidy-first)).

## 11. TCR: strict, relaxed or off

| Mode | Use when | Avoid when |
|---|---|---|
| Strict (revert everything on red) | Kata practice; training small steps | Real work: you can never see a test fail |
| Relaxed (revert production only; build check first) | Practicing on a real module with a fast suite | Suite takes more than a few seconds; flaky tests |
| Off | Exploration, spikes, large refactorings needing a long red period | Never forbidden; TCR is a training tool, not a requirement |

([TCR](catalog/11-beyond-the-book.md#tcr-test--commit--revert))

## 12. Keep or delete a test

| Delete when | Keep when |
|---|---|
| Triangulation scaffolding now covered by a table or property | It documents a distinct domain scenario, even on the same code path |
| It pins implementation details already covered by behavioral tests | It is a regression test that once caught something |
| The feature is gone | Removing it would let mutants survive (check with a mutation run) |
| Chronically flaky and nobody will fix it (record the gap) | You are unsure: keep it and ask |

Beck's two criteria: delete only if redundant for both confidence and communication ([When Should You Delete Tests](catalog/10-mastering-tdd.md#when-should-you-delete-tests)).

## 13. Snapshot vs explicit assertions

| Use snapshots for | Use explicit assertions for |
|---|---|
| Large, stable outputs (rendered invoice, CLI help) | Values with business meaning |
| Characterizing legacy output before changing it | Anything where the expected value must be derived from a rule |
| Log strings of call order, kept short | Single fields that matter to this test |

Every snapshot update is an assertion change and gets reviewed.

## 14. Agent workflow rigor

| Setup | Buys | Costs | Use when |
|---|---|---|---|
| One session writes tests and code, human reads tests first | Speed with a human check | Human attention per cycle | Most work |
| Separate sessions: tests committed first, implementation with read-only tests | Independence of test and code | Two sessions; coordination | Risky logic, unclear requirements |
| Add mutation testing and properties on the result | Measured test strength; resists special-casing | Run time | Money, security, parsing, anything costly to get wrong |

## 15. Where to test in a layered app (CRUD vs domain)

| Code | Test focus | Avoid |
|---|---|---|
| Simple CRUD (validation, persistence, mapping) | A few request-level tests against a real database | A mocked unit test per layer; interfaces per layer |
| Rich domain rules | Small classicist tests on values and functions | Testing rules only through HTTP |
| Orchestration across services | Ports with doubles; contract tests at boundaries | Mocking SDKs directly |
| UI | Behavior through accessible queries; a thin set of real journeys | Asserting markup structure |
