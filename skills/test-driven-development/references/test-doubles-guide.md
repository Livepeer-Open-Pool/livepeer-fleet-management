# Test doubles guide

How to choose between a real collaborator and a dummy, stub, spy, mock or fake, and how the classicist and mockist schools differ. The book's own section is broad ("Mock Object" covers any controllable stand-in); the precise vocabulary below is Gerard Meszaros's, from *xUnit Test Patterns* (2007), and the schools were named by Martin Fowler in "Mocks Aren't Stubs". Both are later or community additions to Beck's canon. Source sections: [Mock Object](catalog/06-testing-patterns.md#mock-object), [Test Doubles Cheat Sheet](catalog/06-testing-patterns.md#test-doubles-cheat-sheet), [Classicist and Mockist Schools](catalog/11-beyond-the-book.md#classicist-and-mockist-schools).

## First question: do you need a double at all?

Use the real thing when it is fast, deterministic, local and yours. Most domain objects qualify.

```text
Is the collaborator a value (Money, Date, DTO, config record)?
  yes -> build a real one. Never double a value.
Is it pure, fast and deterministic (in-process domain logic)?
  yes -> use the real one (classicist default).
Is it slow, nondeterministic, external or expensive (DB, network, clock, random, filesystem, email)?
  yes -> put it behind a port you own, then choose a double below.
Is it a third-party API (SDK, HTTP client, ORM)?
  yes -> do NOT double it directly. Wrap it in an adapter you own;
         test the adapter against the real thing (integration or Learning Test);
         double the adapter's interface in everything else.
```

## The taxonomy

| Double | What it does | Verifies | Use for | Main risk |
|---|---|---|---|---|
| **Dummy** | Fills a parameter that this path never uses | Nothing | Required constructor arguments irrelevant to the test | Hides a parameter that maybe should not exist |
| **Stub** | Returns canned answers | Nothing itself; you assert on the SUT's output (state) | Indirect inputs: a rate, a user lookup, a feature flag | Canned answers drift from reality |
| **Spy** | Stub that records calls | Calls, asserted afterwards | Indirect outputs when the call is the behavior | Asserting every call makes tests structure-sensitive |
| **Mock** (strict sense) | Pre-programmed expectations; fails on unexpected calls | Interactions, verified by the double | Protocol-critical interactions: "charge exactly once" | Tightest coupling to implementation |
| **Fake** | Working lightweight implementation (in-memory repo, fake clock) | Nothing itself; you assert on state | Owned collaborators used by many tests | Diverges from the real one (constraints, ordering, transactions) |
| **Self Shunt** | The test plays the collaborator (closure or local struct) | Calls, recorded in test-local state | Listeners, callbacks, one-method roles ([Self Shunt](catalog/06-testing-patterns.md#self-shunt)) | Grows into an ad-hoc fake; extract it when reused |
| **Crash Test Dummy** | Fails on demand | The SUT's handling of failure | Error paths: disk full, timeout, 5xx ([Crash Test Dummy](catalog/06-testing-patterns.md#crash-test-dummy)) | Unrealistic errors exercise the wrong branch |

"Fake" (a test double) is unrelated to **Fake It** (returning a constant to get green). Keep the words apart in reviews.

## Choosing among doubles

```text
What does the test need from the collaborator?
├─ nothing, it just has to exist ............................ Dummy
├─ answers (indirect inputs) ................................ Stub, or Fake if many tests share it
├─ to fail in a specific way ................................ Crash Test Dummy (a failing stub)
└─ to observe what the SUT sent (indirect outputs)
   ├─ is the outgoing message itself the behavior?
   │   (email sent, event published, card charged once)
   │   ├─ order matters ..................................... Spy + Log String
   │   └─ order doesn't matter .............................. Spy, assert on the recorded set
   │       (strict Mock only if unexpected calls must fail the test)
   └─ no, it's an internal step ............................. Don't verify it. Assert on the outcome.
```

## State verification by default

Assert on what came out (returned values, the contents of a fake repository, the final state). Use interaction verification only when the interaction is the behavior. This is what keeps tests **structure-insensitive**: you can inline, extract or move code without breaking them ([Refactoring Safety Net](catalog/09-refactoring.md#refactoring-safety-net)).

```ts
// Interaction-pinned: breaks on harmless refactors
expect(repo.save).toHaveBeenCalledWith(expect.objectContaining({ status: "paid" }));

// State-based with a fake: survives restructuring
const repo = new InMemoryOrders();
await new PayOrder(repo, fakeGateway).run(orderId);
expect((await repo.get(orderId))?.status).toBe("paid");
```

```rust
// State-based with a hand-written fake: idiomatic Rust, no mocking crate
let mut repo = InMemoryOrders::default();
PayOrder::new(&mut repo, &mut FakeGateway::default()).run(order_id)?;
assert_eq!(repo.get(order_id).unwrap().status, Status::Paid);
```

## Keep doubles honest

- **Contract tests.** Every fake that many tests rely on gets a shared suite run against both the fake and the real implementation (`describe.each` over implementations; in Rust a `fn contract(r: &mut dyn Repo)` called from one test per impl).
- **Learning tests** pin what the real dependency does (does `fetch` reject on 404? how does the driver map `NULL`?) so stubs return realistic shapes.
- **Consumer-driven contract tests** do the same across a service boundary (see the microservices-patterns skill).
- **A few predictive tests** run the real thing end to end (Testcontainers for databases and brokers), so "all green with mocks, broken in production" is caught.

### A contract suite in practice

TypeScript, one suite parameterized over implementations:

```ts
describe.each([
  ["in-memory", () => new InMemoryResetTokens()],
  ["postgres", () => new PgResetTokens(testDb)],   // container-backed, slower tier
])("ResetTokens contract: %s", (_name, make) => {
  it("returns undefined for an unknown token", async () => {
    expect(await make().find("nope")).toBeUndefined();
  });
  it("refuses to store the same token twice", async () => {
    const store = make();
    await store.save(token("tok-1"));
    await expect(store.save(token("tok-1"))).rejects.toThrow(DuplicateToken);
  });
});
```

Rust, one function per contract and one test per implementation:

```rust
fn reset_tokens_contract(store: &mut dyn ResetTokens) {
    assert_eq!(store.find("nope"), None);
    store.save(token("tok-1")).unwrap();
    assert_eq!(store.save(token("tok-1")), Err(StoreError::Duplicate));
}

#[test]
fn in_memory_store_honors_contract() { reset_tokens_contract(&mut InMemoryResetTokens::default()); }
```

The second assertion is the one fakes usually miss: the real store enforces uniqueness, and a fake that silently overwrites lets every domain test pass while production fails.

## Classicist vs mockist

| | Classicist (Chicago/Detroit) | Mockist (London, GOOS) |
|---|---|---|
| Closest to | *TDD by Example* | Freeman and Pryce, *Growing Object-Oriented Software, Guided by Tests* (2009) |
| Collaborators | Real objects; doubles only for awkward ones | Roles mocked; interfaces discovered from the caller |
| Verifies | State | Interactions |
| Direction | Inside-out: core domain first | Outside-in: from the boundary, double loop with an acceptance test |
| Design pressure | Duplication removal in refactoring | "Listen to the tests": painful mocks reveal design problems |
| Strength | Survives refactoring; realistic | Interface discovery; precise failure location; coordination logic |
| Typical failure | Big slow tests, shared fixtures, one bug fails 50 tests | Tests restating the implementation; mock chains; green with broken integration |

**Pick by area, not by tribe** ([When each fits](catalog/11-beyond-the-book.md#when-each-fits)):

- Rich computational domain (pricing, payroll, parsing), value objects, pure functions, heavy expected refactoring: classicist.
- Orchestration (controllers, sagas, event handlers), outgoing side effects as the point, unknown lower layers: mockist, at the ports.
- The common 2026 blend: an outer acceptance test to find the shape, doubles at architectural ports, classicist state-based tests in the core, adapters tested against the real dependency.

Beck said in the 2014 "Is TDD Dead?" conversations that he personally mocks very little; GOOS's authors also warned against mock misuse. Neither camp endorses "mock every collaborator of every class".

## Smells that say the doubles are wrong

| Smell | Threshold | Meaning | Remedy |
|---|---|---|---|
| Many doubles per test | Five or more | Too many collaborators, or mocking at the wrong level | Split the class; separate policy from plumbing |
| Mock returning a mock | Any chain | Law of Demeter violation | Change the design so the SUT asks one collaborator |
| Mocking a value | Any | Values have no behavior to substitute | Build the value |
| Mocking a third-party type | Any | Encodes your guess about their API into every test | Adapter you own + learning/integration tests |
| Module-level mocking (`vi.mock`, `jest.mock`, `mock.patch` on an import path, `mockStatic`) everywhere | Habitual | Hidden seam; dependency not visible in the constructor | Pass the dependency in; patch only at true edges |
| `verify(...)` or `toHaveBeenCalled...` with no state assertion | Most tests | Testing the wiring diagram | Assert outcomes; keep interaction checks for boundary effects |
| Expectations on call counts everywhere (`.times(1)`) | Habitual | Structure-sensitive | Drop counts unless "exactly once" is a business rule |
| Fake with no contract test | Shared by many tests | Drift | Contract suite against the real implementation |

## Per-language idioms

| Language | Stub / fake | Spy / mock | Notes |
|---|---|---|---|
| TypeScript | Object literal typed as the interface; small class for fakes; msw for HTTP at the network edge | `vi.fn()` / `vi.spyOn()` (Jest: `jest.fn()`); Vitest has no strict mock, assert afterwards | Prefer constructor injection over `vi.mock("module")`; restore spies (`restoreMocks`) |
| Rust | Trait + hand-written struct; closures (`impl Fn() -> u64`) for one-method roles | `mockall` (`#[automock]`, `.times()`, `Sequence`) | Start with a fake; reach for `mockall` only for call-count or argument expectations |
| Python | Plain class or `SimpleNamespace`; fakes for repositories | `unittest.mock.Mock`, `create_autospec` (keeps the real signature), pytest-mock's `mocker` | Patch where the name is looked up, not where it is defined; prefer injection |
| Go | Small interface defined by the consumer + struct fake | `go.uber.org/mock` (gomock), testify `mock` | Consumer-side interfaces make hand fakes cheap; avoid `gomock.Any()` everywhere |
| Java / Kotlin | In-memory implementations of your ports | Mockito (`when`/`verify`), MockK for Kotlin | `mockStatic` / mocking final or static types is a design smell to fix with a seam |

Verify library-specific APIs against the installed version before relying on them.

## Time, randomness and IDs

These are the most common reasons for a double, and the cheapest to do well:

- **Clock:** inject `now: () => Instant` or a `Clock` port; a fake clock the test advances. Avoid global fake timers when an injected clock will do; if you use them (`vi.useFakeTimers`), restore them in teardown.
- **Randomness:** inject the generator or the seed; log seeds in property tests.
- **IDs and UUIDs:** inject a generator so tests can predict IDs, or assert on structure rather than value.
