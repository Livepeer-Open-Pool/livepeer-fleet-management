# Refactoring in TDD

Refactoring is the third beat of red/green/refactor, and the one that turns "code that works" into "clean code that works." Beck takes a narrower and more practical definition than the general literature: in TDD, a refactoring is any change that keeps the tests you have *right now* passing. That isn't the same as observational equivalence, which means no behavior changes for any caller. It's a weaker guarantee, and an honest one, because your test suite is the only oracle you actually have. The patterns in this chapter fall into three groups. **Reconcile Differences**, **Isolate Change** and **Migrate Data** are strategies for getting from one design to another. **Extract Method**, **Inline Method**, **Move Method** and **Method Object** reshape behavior across methods and objects. **Extract Interface**, **Add Parameter** and **Method Parameter to Constructor Parameter** change signatures and seams. All of them share one rule: take steps small enough that the bar stays green after every one.

**Patterns in this file:**

- [Reconcile Differences](#reconcile-differences)
- [Isolate Change](#isolate-change)
- [Migrate Data](#migrate-data)
- [Extract Method](#extract-method)
- [Inline Method](#inline-method)
- [Extract Interface](#extract-interface)
- [Move Method](#move-method)
- [Method Object](#method-object)
- [Add Parameter](#add-parameter)
- [Method Parameter to Constructor Parameter](#method-parameter-to-constructor-parameter)

The file closes with two short essays: [Refactoring Safety Net](#refactoring-safety-net) and [Tidy First and Refactoring](#tidy-first-and-refactoring).

## Reconcile Differences

> **Intent:** Unify two similar pieces of code by making them more alike, one small step at a time, until they're identical and one can be deleted.
> **Sources:** TDD by Example ch. 31; Money example ch. 5–11 (Dollar/Franc)

### Problem

You have duplication, but it isn't literal duplication. Two loops walk the same collection with slightly different bodies. Two methods differ in a constant and a return type. Two classes, like `Dollar` and `Franc`, grew up as copy-and-paste siblings and have drifted. You can see that they *want* to be one thing, but you can't merge them in one move without a leap of faith. The usual symptoms: a fix lands in one sibling but not the other, reviewers ask "why are these different?", and no one is sure whether the differences are intentional.

### The Pattern

Don't merge. Instead, **make the two pieces more alike**, one change at a time, running the tests after each change. When they're textually identical, deleting one is trivial and obviously safe. Beck applies this at every scale:

- **Statements.** Two loops or two branches of a conditional. Rewrite one until it reads like the other, then hoist or collapse.
- **Methods.** Two methods with nearly the same body. Turn the differences into parameters or data until the bodies match.
- **Classes.** Two classes with similar protocols. Pull identical members up into a shared parent or type, one at a time, until the subclasses are empty and can go.

A statement-level warm-up from a shopping cart:

```ts
// Before: two loops that differ only in the filter
let subtotal = 0;
for (const line of cart.lines) subtotal += line.price * line.qty;
let taxable = 0;
for (const line of cart.lines) if (line.taxable) taxable += line.price * line.qty;

// Step 1: make the first loop look like the second (a filter that always passes)
const sumWhere = (keep: (l: Line) => boolean) =>
  cart.lines.filter(keep).reduce((s, l) => s + l.price * l.qty, 0);
const subtotal2 = sumWhere(() => true);
const taxable2 = sumWhere((l) => l.taxable);
```

Now the class-level case Beck walks through in the Money example. Here's the starting point, re-implemented in TypeScript:

```ts
class Dollar {
  constructor(private readonly amount: number) {}
  times(n: number): Dollar { return new Dollar(this.amount * n); }
  equals(o: Dollar): boolean { return this.amount === o.amount; }
}
class Franc {
  constructor(private readonly amount: number) {}
  times(n: number): Franc { return new Franc(this.amount * n); }
  equals(o: Franc): boolean { return this.amount === o.amount; }
}
```

**The safe step sequence:**

1. Introduce an empty `Money` superclass, have both extend it, and move `amount` up as `protected`. Run the tests: green.
2. Make the two `equals` methods identical: both take `Money` and compare `amount`. Pull `equals` up and delete both copies. Green.
3. **Stop and write the test that the step just revealed:** `expect(new Franc(5).equals(new Dollar(5))).toBe(false)`. It fails, because pulling up `equals` made francs equal dollars. Make it pass by also comparing the concrete class. This is the moment where the reconciling exposed a missing test.
4. Route construction through factory methods (`Money.dollar(5)`, `Money.franc(5)`) so that callers stop naming the subclasses. Green.
5. Add a `currency` field set by each subclass constructor. Now `times` can be written the same way in both: `new Money(this.amount * n, this.currency)`. Pull it up. Green.
6. Change `equals` to compare `currency` rather than class. The subclasses are now empty shells, so delete them. Green.

```ts
class Money {
  constructor(readonly amount: number, readonly currency: string) {}
  static dollar(a: number) { return new Money(a, "USD"); }
  static franc(a: number) { return new Money(a, "CHF"); }
  times(n: number): Money { return new Money(this.amount * n, this.currency); }
  equals(o: Money): boolean {
    return this.amount === o.amount && this.currency === o.currency;
  }
}

describe("Money", () => {
  it("multiplies", () => expect(Money.dollar(5).times(2).equals(Money.dollar(10))).toBe(true));
  it("francs are not dollars", () =>
    expect(Money.franc(5).equals(Money.dollar(5))).toBe(false));
});
```

Rust has no inheritance, so "pull up" becomes "make the struct shapes identical, then collapse them":

```rust
// Before
#[derive(Debug, PartialEq)]
struct Dollar { amount: i64 }
impl Dollar { fn times(&self, n: i64) -> Dollar { Dollar { amount: self.amount * n } } }
#[derive(Debug, PartialEq)]
struct Franc { amount: i64 }
impl Franc { fn times(&self, n: i64) -> Franc { Franc { amount: self.amount * n } } }
```

Here's the Rust sequence. First, route all construction through `Dollar::new` and `Franc::new`, which is the factory step. Second, add a `currency: Currency` field to both structs. Third, make the two `impl` blocks textually identical apart from the type name. Fourth, introduce `Money`, turn `Dollar::new` and `Franc::new` into `Money::dollar` and `Money::franc`, and delete the old structs.

```rust
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum Currency { Usd, Chf }

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
struct Money { amount: i64, currency: Currency }

impl Money {
    fn dollar(amount: i64) -> Self { Self { amount, currency: Currency::Usd } }
    fn franc(amount: i64) -> Self { Self { amount, currency: Currency::Chf } }
    fn times(self, n: i64) -> Self { Self { amount: self.amount * n, ..self } }
}

#[test]
fn franc_is_not_dollar() {
    assert_ne!(Money::franc(5), Money::dollar(5));
}
```

Before unification, the Rust compiler refused to compare a `Dollar` with a `Franc` at all. Unification turns that type error into a runtime `false`, so the test becomes necessary at exactly that step.

**IDE automation today.** No IDE has a "reconcile" button, but the steps are built from automated pieces. In TypeScript, use rename (F2), "Extract to function in module scope", and "Convert parameters to destructured object" to make signatures match. WebStorm also offers "Pull Members Up" for TS classes. rust-analyzer can't pull members up, but "Extract into function", "Inline call" and rename do most of the mechanical work. `cargo check` lists every place the two shapes still differ.

### Proper Use Cases

- Two payment-provider adapters (Stripe and Adyen) written months apart, with near-identical retry and idempotency code.
- Two report exporters, CSV and TSV, whose bodies differ only in the delimiter and quoting rule.
- Two `if` branches in a pricing function that compute the same discount with slightly different rounding. Reconciling forces you to decide whether the rounding difference is a bug.
- Sibling React components (`AdminUserRow` and `UserRow`) that diverged by props and styling.
- Two Rust structs for v1 and v2 API payloads that you want to collapse into one with an enum field.
- Two near-duplicate test fixtures you want to merge into one builder.

### When Not to Use / Pitfalls

- **Coincidental similarity.** Two pieces of code that look alike but change for different reasons should stay apart. Merging them creates coupling, which is the "wrong abstraction" problem Sandi Metz warns about. Reconcile only when the shared concept is real (Money is real; "things that loop over lines" usually isn't).
- **Skipping the test that the merge reveals.** Every unification step erases a distinction. Ask what test would notice if the distinction mattered, and write it before taking the step.
- **One giant leap.** Rewriting both into a new abstraction at once is the opposite of this pattern. If the bar goes red and you can't see why, back out (see [Do Over](05-red-bar-patterns.md#do-over)).
- The 2002 book reaches for inheritance first. Modern TS and Rust code usually reconciles toward a single value type plus data (a currency field, a strategy function) rather than a class hierarchy.

### Modern Practice

Property-based tests make reconciliation much safer. While both versions still exist, assert that they agree on generated inputs: `fc.assert(fc.property(fc.integer(), fc.integer(), (a, n) => oldDollarTimes(a, n) === newMoneyTimes(a, n)))`, or the proptest equivalent. Mutation testing (Stryker, cargo-mutants) shows whether your suite would even notice if the distinction you're erasing mattered. In *Tidy First?* (2023), Beck gives the statement-level version a name, "Normalize Symmetries": make code that does the same thing look the same, so that real differences stand out.

### Related Patterns

- [Value Object](08-design-patterns.md#value-object): what Dollar and Franc reconcile into.
- [Factory Method](08-design-patterns.md#factory-method): the step that stops callers naming the subclasses.
- [Triangulate](07-green-bar-and-xunit-patterns.md#triangulate): generalization driven by two examples; reconciling is generalization driven by two implementations.
- [The Two Rules](01-the-tdd-rhythm.md#the-two-rules): "eliminate duplication" is the rule this pattern serves.
- Value Objects in DDD (see the `domain-driven-design` skill): why Money ends up as a value object.

## Isolate Change

> **Intent:** Before changing one part of a method or object, first wall that part off so the change happens in one small, well-named place.
> **Sources:** TDD by Example ch. 31; Refactoring (Fowler, 1999/2018)

### Problem

You need to change one aspect of a large method: a formula, a lookup, a rounding rule. The relevant lines are interleaved with others. Any edit risks disturbing the rest, and the test that will drive the change can't easily target just that aspect. The symptoms: a diff that touches 40 lines to change one rule, and a failing test that can't tell you *which* of the touched lines broke.

### The Pattern

Isolate first, change second:

1. With the bar green, extract the part that will change into its own method or object. This is a pure refactoring, so the tests stay green.
2. Write the failing test for the new behavior (red).
3. Change only the isolated piece (green).
4. Optionally, if the isolation no longer earns its keep, inline it back.

Beck names the tools for isolation: [Extract Method](#extract-method) (most common), Extract Object, and [Method Object](#method-object). The fourth step is easy to forget. Isolation is scaffolding, and it's fine to take it down.

A token-bucket rate limiter, before:

```ts
class TokenBucket {
  private tokens: number;
  private last: number;
  constructor(private capacity: number, private perSec: number, now: number) {
    this.tokens = capacity;
    this.last = now;
  }
  tryTake(now: number): boolean {
    const elapsed = (now - this.last) / 1000;
    this.tokens = Math.min(this.capacity, this.tokens + elapsed * this.perSec);
    this.last = now;
    if (this.tokens < 1) return false;
    this.tokens -= 1;
    return true;
  }
}
```

The new requirement comes from the API gateway. It reports remaining tokens in an integer response header, so refill must add only whole tokens and carry the fractional remainder forward. Start by isolating the refill:

```ts
  tryTake(now: number): boolean {
    this.refill(now);
    if (this.tokens < 1) return false;
    this.tokens -= 1;
    return true;
  }
  private refill(now: number): void {
    const elapsed = (now - this.last) / 1000;
    this.tokens = Math.min(this.capacity, this.tokens + elapsed * this.perSec);
    this.last = now;
  }
```

Run the tests: green. Now the red test:

```ts
it("reports whole tokens remaining and carries the fraction", () => {
  const b = new TokenBucket(5, 1, 0);
  for (let i = 0; i < 5; i++) b.tryTake(0);  // drain
  b.tryTake(1500);                           // earns 1.5, spends 1
  expect(b.remaining()).toBe(0);             // red today: 0.5
  expect(b.tryTake(2000)).toBe(true);        // the half token carried over
});
```

`remaining()` is a one-line getter added alongside the test. The change lands entirely inside `refill`. It advances `last` only by the time that produced whole tokens, so the fractional remainder carries over. The Rust shape is the same:

```rust
impl TokenBucket {
    fn try_take(&mut self, now_ms: u64) -> bool {
        self.refill(now_ms);
        if self.tokens == 0 { return false; }
        self.tokens -= 1;
        true
    }
    fn refill(&mut self, now_ms: u64) {
        let ms_per_token = (1000 / self.per_sec).max(1);
        let earned = now_ms.saturating_sub(self.last_ms) / ms_per_token;
        self.tokens = (self.tokens + earned).min(self.capacity);
        self.last_ms += earned * ms_per_token;
    }
}
```

**IDE automation today.** The isolation step is almost always a one-keystroke extract. In TS, select the lines and choose "Extract to method in class 'TokenBucket'". In rust-analyzer, choose "Extract into function", which correctly infers `&mut self` when the selection mutates fields.

### Proper Use Cases

- Changing a tax rule inside a 200-line `calculateInvoice` function.
- Swapping the hash function inside a cache-key builder without touching the key's assembly.
- Changing retry backoff from linear to exponential inside an HTTP client's request loop.
- Changing how a CSV parser treats escaped quotes while leaving field splitting alone.
- Preparing a seam for a feature flag: isolate the old rule, then branch between old and new in one place.

### When Not to Use / Pitfalls

- **Changing during isolation.** If the extract step also "fixes" something, you no longer have a pure refactoring, and a red bar is ambiguous. Commit the extract, then change.
- **Permanent scaffolding.** If the isolated method is a one-line wrapper with no explanatory value, inline it after the change.
- **Isolating too much.** If you extract half the method, you haven't isolated anything. Aim for the smallest region that contains the change.

### Modern Practice

Isolate Change is the code-level ancestor of "branch by abstraction" and feature-flagged rollouts: isolate the decision, then vary it. With [TCR](11-beyond-the-book.md), isolation becomes almost mandatory, because a change that's too big gets reverted. A tiny isolated edit is the only kind that reliably survives. Coverage tools (c8, cargo-llvm-cov) help you confirm the isolated method is actually exercised before you change it.

### Related Patterns

- [Extract Method](#extract-method): the usual tool for isolation.
- [Method Object](#method-object): the tool when the region has too many locals to extract cleanly.
- [Inline Method](#inline-method): removes the scaffolding afterward.
- [Step Size](01-the-tdd-rhythm.md#step-size): isolation is how you keep each step small.

## Migrate Data

> **Intent:** Change a data representation by temporarily keeping both the old and new forms live, so you can move readers and writers across one at a time.
> **Sources:** TDD by Example ch. 31; One to Many (ch. 28)

### Problem

You need to change how something is represented: a single value becomes a collection, a string becomes a structured type, or cents-as-float becomes integer minor units. Every reader and writer of the field is affected. If you change the type in place, the compiler (or worse, the runtime) breaks everywhere at once, and you're red until you've fixed every site.

### The Pattern

Duplicate the data temporarily. Beck describes two directions.

**Internal to external** (change the guts first, the public interface last):

1. Add a field in the new format alongside the old one.
2. Everywhere the old field is *set*, also set the new one. Green.
3. Everywhere the old field is *read*, read the new one instead. Green after each site.
4. Delete the old field. Green.
5. Change the external interface to fit the new representation. This is usually a behavior change, so do it test-first.

**External to internal** (change the interface first):

1. Add the new interface, and convert its input to the *old* internal representation.
2. Move callers to the new interface one at a time. Green after each.
3. Delete the old interface.
4. Now migrate the internals as above.

A cart that supported one discount code now needs several. Before:

```ts
class Cart {
  private code: string | null = null;
  applyCode(code: string) { this.code = code; }
  discountRate(): number { return this.code === "SAVE10" ? 0.1 : 0; }
}
```

Internal to external, with both fields live:

```ts
class Cart {
  private code: string | null = null;         // old, about to go
  private codes: string[] = [];               // new
  applyCode(code: string) {
    this.code = code;
    this.codes = [code];                      // mirror the old semantics exactly: replace, not append
  }
  discountRate(): number {
    return this.codes.includes("SAVE10") ? 0.1 : 0; // reader moved
  }
}
```

Then delete `code`. Only then write the red test for the behavior you actually wanted: `applyCode("SAVE10"); applyCode("FREESHIP")` keeps both. Change `applyCode` to append. Mirroring the old semantics in step 2 is the whole trick. The refactoring stays a refactoring, and the behavior change gets its own test.

The same migration in Rust, external to internal this time. The new API arrives first and is adapted to the old field:

```rust
pub struct Cart { code: Option<String> }

impl Cart {
    pub fn apply_codes(&mut self, codes: &[&str]) {
        assert!(codes.len() <= 1, "multi-code not supported yet");
        self.code = codes.first().map(|c| c.to_string());
    }
    pub fn discount_rate(&self) -> f64 {
        if self.code.as_deref() == Some("SAVE10") { 0.10 } else { 0.0 }
    }
}
```

After callers move to `apply_codes`, the internal field becomes `codes: Vec<String>` (set both, switch readers, delete `code`). Then the `assert!` gives way to a test for multiple codes.

**IDE automation today.** Nothing automates the dual-field phase, and you wouldn't want it to. The compiler is your tool. In TS, temporarily mark the old field `/** @deprecated */` and the language server will strike through every remaining use. In Rust, add `#[deprecated]` to the old accessor and `cargo check` lists every caller as a warning. rust-analyzer's "Find all references" on the old field is your checklist.

### Proper Use Cases

- A user's single `email` becomes a list of verified emails.
- A `price: number` (float dollars) becomes `price: { minor: bigint; currency: string }`.
- A rate limiter keyed by IP migrates to keys of `(tenant, ip)`.
- A `status: string` becomes a discriminated union or a Rust enum.
- A database column split (`name` into `given_name`/`family_name`) using expand/contract migrations.
- A test framework's single test becomes a suite of tests, which is the shape of Beck's xUnit TestSuite.

### When Not to Use / Pitfalls

- **Forgetting to delete the old form.** Dual representations that live for months drift apart and invite bugs. Put the deletion on the [Test List](04-test-driven-development-patterns.md#test-list).
- **Writers that don't mirror exactly.** If step 2 changes semantics (append rather than replace), you've smuggled a behavior change into a refactoring.
- **Overkill for local data.** A private field used in two places can just be changed. The compiler will show you both sites in one go.

### Modern Practice

At system scale this pattern is called *parallel change* or *expand/contract*. You expand the schema, dual-write, backfill, switch readers, and contract. It's the standard way to change persistent data or public APIs without downtime. While both forms are live, add an invariant check or a property test (`fc.property(arbitraryCart, c => legacyView(c) === newView(c))`) that asserts the two agree. In *Tidy First?*, "New Interface, Old Implementation" is the external-to-internal half of this pattern, recast as a tidying.

### Related Patterns

- [One to Many](07-green-bar-and-xunit-patterns.md#one-to-many): the TDD-side twin, implementing for one and then generalizing to many.
- [Add Parameter](#add-parameter): often the external-interface step of a migration.
- [Clean Check-in](06-testing-patterns.md#clean-check-in): each phase of a migration should be its own green commit.

## Extract Method

> **Intent:** Turn a fragment of a long method into its own named method, so the original reads as a sequence of intentions.
> **Sources:** TDD by Example ch. 31; Refactoring (Fowler, 1999/2018)

### Problem

A method has grown to the point where you have to simulate it in your head to know what it does. There are comments marking sections ("// compute overtime"), local variables reused for different purposes, and conditions nested three deep. You also need to change one part of it, which is the [Isolate Change](#isolate-change) problem.

### The Pattern

1. Find a region that does one thing and that you can name.
2. Check its data flow. Which locals does it read (they become parameters)? Which does it write and are read afterward (they become return values)? If it writes more than one, consider a [Method Object](#method-object) or returning a small struct.
3. Copy the region into a new method, with parameters and a return value.
4. Replace the original region with a call.
5. Run the tests. Green.
6. Rename until the call site reads like a sentence.

Before, a weekly payroll function:

```ts
export function weeklyPay(e: { hours: number; rate: number; union: boolean }): number {
  const regular = Math.min(e.hours, 40) * e.rate;
  // overtime: 1.5x, union members 2x after 50 hours
  const otHours = Math.max(e.hours - 40, 0);
  const premiumHours = e.union ? Math.max(e.hours - 50, 0) : 0;
  const overtime = (otHours - premiumHours) * e.rate * 1.5 + premiumHours * e.rate * 2;
  return regular + overtime;
}
```

After:

```ts
export function weeklyPay(e: Employee): number {
  return regularPay(e) + overtimePay(e);
}
function regularPay(e: Employee): number {
  return Math.min(e.hours, 40) * e.rate;
}
function overtimePay(e: Employee): number {
  const otHours = Math.max(e.hours - 40, 0);
  const premiumHours = e.union ? Math.max(e.hours - 50, 0) : 0;
  return (otHours - premiumHours) * e.rate * 1.5 + premiumHours * e.rate * 2;
}
```

In Rust, using integer cents and tenths of an hour to stay exact:

```rust
pub fn weekly_pay_cents(e: &Employee) -> i64 {
    regular_pay(e) + overtime_pay(e)
}
fn regular_pay(e: &Employee) -> i64 {
    e.tenths.min(400) * e.rate_cents / 10
}
fn overtime_pay(e: &Employee) -> i64 {
    let ot = (e.tenths - 400).max(0);
    let premium = if e.union { (e.tenths - 500).max(0) } else { 0 };
    ((ot - premium) * e.rate_cents * 15 + premium * e.rate_cents * 20) / 100
}

#[test]
fn union_premium_after_fifty_hours() {
    let e = Employee { tenths: 550, rate_cents: 2000, union: true };
    assert_eq!(weekly_pay_cents(&e), 80_000 + 30_000 + 20_000);
}
```

The comment disappeared. Its content became the name `overtimePay`.

**IDE automation today.** TS: select the region, then use the Refactor menu (Ctrl+Shift+R in VS Code) to choose "Extract to function in module scope", "Extract to inner function", or "Extract to method in class". The language server works out parameters and the return value, and refuses when the data flow is too tangled. That refusal is useful, because it tells you a Method Object is needed. rust-analyzer: "Extract into function" infers parameters, borrows (`&`/`&mut`) and return values. It also handles `?` and early returns by wrapping them in `Result` or `ControlFlow` as needed. "Extract variable" and "Extract type alias" cover the smaller cases. Because these are automated, behavior-preserving transforms, many teams do them on a green bar without even rerunning tests. Run them anyway. It costs nothing.

### Proper Use Cases

- A payroll or pricing function with commented sections; each comment is a candidate method name.
- An HTTP handler that parses, validates, executes and formats. Extract each stage so the handler is four lines.
- A test with 20 lines of arrange code; extract a builder or a `givenACartWith(...)` helper.
- A loop body inside a CSV parser that handles one record.
- Preparing to move behavior: extract first, then [Move Method](#move-method).
- Making a complicated condition readable: `if (isEligibleForRefund(order))`.

### When Not to Use / Pitfalls

- **Extracting for its own sake.** A sea of three-line private methods each called once can be harder to follow than the original. If the name doesn't say more than the code does, don't extract.
- **Bad boundaries.** Extracting a region that writes three locals produces a method that returns a tuple nobody understands. Re-cut the region, or use a Method Object.
- **Testing private extractions directly.** Exporting helpers just to test them couples tests to structure. Keep testing through the public behavior; the extracted method is covered already.
- The 2002 book emphasizes class methods. In modern TS and Rust a module-level pure function is often the better destination, being easier to test and to reuse.

### Modern Practice

Extract Method is the most-used refactoring in practice, and it's fully automated in every mainstream editor. AI coding assistants also do it well, but check that the result is a pure extraction with no "improvements" slipped in. A pure function produced by extraction is a natural target for property-based tests. In *Tidy First?* the tidyings "Extract Helper", "Chunk Statements" and "Explaining Variables" are all forms of this pattern.

### Related Patterns

- [Inline Method](#inline-method): the inverse, which you'll use when an extraction doesn't pay.
- [Method Object](#method-object): what to use when the data flow blocks extraction.
- [Isolate Change](#isolate-change): the main reason to extract during TDD.
- Side-Effect-Free Functions (see the `domain-driven-design` skill): the ideal shape of an extracted calculation.

## Inline Method

> **Intent:** Replace calls to a method with the method's body, removing indirection that no longer helps.
> **Sources:** TDD by Example ch. 31; Refactoring (Fowler, 1999/2018)

### Problem

You follow a call, and then another, and another, and each hop adds nothing: `parse` calls `lines`, which calls `splitOnNewline`, which calls `text.split`. Or the control flow among a cluster of small methods has become so tangled that you can't see the algorithm. Indirection costs reading time, and when it no longer buys flexibility or clarity, it's pure cost.

### The Pattern

1. Check that the method isn't polymorphic. If it's overridden or part of an interface, inlining changes behavior for some receivers.
2. Copy the body to each call site, substituting arguments for parameters.
3. Run the tests. Green.
4. Delete the method. Green.

Beck uses inlining in a distinctive way: **inline everything to see what's really happening, then re-extract with better boundaries.** When a design has been carved up wrongly, it's often easier to melt it into one blob and re-carve than to move pieces between the wrong boxes. *Tidy First?* calls this "One Pile."

Before, a CSV parser with pass-through layers:

```ts
class CsvParser {
  parse(text: string): string[][] {
    return this.lines(text).map((l) => this.fields(l));
  }
  private lines(text: string): string[] { return this.splitOnNewline(text); }
  private splitOnNewline(text: string): string[] {
    return text.split(/\r?\n/).filter((l) => l.trim() !== "");
  }
  private fields(line: string): string[] { return line.split(","); }
}
```

After inlining `lines` into `parse`, and then `splitOnNewline` too:

```ts
class CsvParser {
  parse(text: string): string[][] {
    return text
      .split(/\r?\n/)
      .filter((l) => l.trim() !== "")
      .map((l) => this.fields(l));
  }
  private fields(line: string): string[] { return line.split(","); }
}
```

Rust:

```rust
pub fn parse(text: &str) -> Vec<Vec<&str>> {
    text.lines()
        .filter(|l| !l.trim().is_empty())
        .map(|l| l.split(',').collect())
        .collect()
}

#[test]
fn skips_blank_lines() {
    assert_eq!(parse("a,b\n\nc,d"), vec![vec!["a", "b"], vec!["c", "d"]]);
}
```

**IDE automation today.** rust-analyzer has a solid "Inline call" assist. Invoked on the function's definition, it offers "Inline into all callers" and removes the function. "Inline local variable" and "Inline type alias" round it out. For TypeScript, recent versions of the built-in language service offer "Inline variable", but inlining a whole function is a WebStorm feature ("Inline Function/Method") rather than a VS Code built-in. In VS Code you do it by hand: copy, paste, substitute, and let `tsc --noEmit` catch mistakes.

### Proper Use Cases

- Wrappers left over after [Isolate Change](#isolate-change) that no longer explain anything.
- A "manager" class whose methods each forward to one collaborator.
- A cluster of tiny methods with tangled call order that you want to re-extract along better lines.
- Removing a now-pointless indirection after a feature flag is fully rolled out.
- The final step of [Move Method](#move-method): inlining the temporary delegating method at its callers.

### When Not to Use / Pitfalls

- **Polymorphic methods.** Inlining a method that subclasses override (or a trait method with several impls) changes behavior. The compiler won't always tell you.
- **Public API.** Inlining a published method breaks external callers. Deprecate it first, then remove it in a later release.
- **Inlining a good name.** If the method name explains intent that the body doesn't, you're trading clarity for fewer hops. Usually that's a bad trade.
- **Recursion and side effects in arguments.** Substituting an argument expression that has side effects can change how many times it runs. Bind it to a local first.

### Modern Practice

Inlining is the refactoring people forget, and it matters more than ever in codebases where AI-generated code tends to over-abstract. Mutation testing tools such as Stryker and cargo-mutants report fewer equivalent mutants in flatter code, which is a side benefit. After a large inline-then-re-extract, a quick property test comparing old and new public entry points is cheap insurance.

### Related Patterns

- [Extract Method](#extract-method): the inverse; together they're Beck's "melt and re-carve" move.
- [Do Over](05-red-bar-patterns.md#do-over): the same spirit at a larger scale, throwing structure away to see more clearly.
- [Move Method](#move-method): ends with an inline of the delegating stub.

## Extract Interface

> **Intent:** Introduce an interface (or trait) for an existing class's operations, so that a second implementation can stand in its place.
> **Sources:** TDD by Example ch. 31; Refactoring (Fowler, 1999/2018)

### Problem

Code depends on a concrete class, and you need a second implementation. That might be a fake for tests, a new provider, or an [Imposter](08-design-patterns.md#imposter) like Money's `Expression` when `Sum` arrives. Symptoms: tests that call the real system clock and sleep; constructors that hard-wire `new SmtpMailer()`; or, in the Money example, the moment you realize `Bank.reduce` should accept both a `Money` and a `Sum`.

### The Pattern

1. Declare an interface with the operations the *clients* need (not every public method of the class).
2. Make the existing class implement it. Green.
3. Change declarations at use sites (fields, parameters, return types) from the class to the interface, one at a time. Green.
4. Now the new implementation is a separate, test-driven change.

There's a naming tension. If the interface is the new, important abstraction, it deserves the good name, so rename the old class to something more specific. `Clock` is the interface and `SystemClock` the class, not `IClock` and `Clock`.

Before, a rate limiter hard-wired to wall-clock time:

```ts
class SystemClock { now(): number { return Date.now(); } }

class RateLimiter {
  constructor(private clock: SystemClock, private limit: number) {}
  // ...uses this.clock.now()
}
```

After:

```ts
interface Clock { now(): number }
class SystemClock implements Clock { now() { return Date.now(); } }

class RateLimiter {
  constructor(private clock: Clock, private limit: number) {}
}

// The new behavior this enables, test-driven separately:
class FakeClock implements Clock {
  constructor(public t = 0) {}
  now() { return this.t; }
}

it("allows again after the window passes", () => {
  const clock = new FakeClock();
  const rl = new RateLimiter(clock, 1);
  expect(rl.allow("a")).toBe(true);
  expect(rl.allow("a")).toBe(false);
  clock.t += 60_000;
  expect(rl.allow("a")).toBe(true);
});
```

TypeScript is structurally typed, so `SystemClock` satisfied `Clock` before you wrote `implements`. The `implements` clause is documentation plus an early error if they drift. In Rust the trait must be explicit:

```rust
pub trait Clock { fn now_ms(&self) -> u64; }

pub struct SystemClock;
impl Clock for SystemClock {
    fn now_ms(&self) -> u64 {
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH).unwrap().as_millis() as u64
    }
}

pub struct RateLimiter<C: Clock> { clock: C, limit: u32 }
```

Rust adds a choice: generic `C: Clock` (static dispatch, zero cost, but the type parameter spreads to every holder) or `Box<dyn Clock>`/`&dyn Clock` (dynamic dispatch, contained). Start with generics where the type is local, and `dyn` where the parameter would leak through half the codebase.

**IDE automation today.** rust-analyzer's "Generate trait from impl" turns an inherent `impl` block into a trait plus a trait impl in one step; delete the methods you don't need. TS: VS Code's "Extract to interface" applies to type literals, not classes. WebStorm offers "Extract Interface" for TS classes. Otherwise, write the interface by hand; `implements` plus `tsc` will check it immediately.

### Proper Use Cases

- Injecting a fake clock, random source or UUID generator for deterministic tests.
- Putting a payment gateway behind a port so you can add a second provider.
- Introducing `Expression` in the Money example so `Money` and `Sum` can both be reduced.
- Defining a `Repository` trait so domain logic can be tested with an in-memory store.
- Branch by abstraction: putting an interface in front of a legacy module before swapping its implementation.

### When Not to Use / Pitfalls

- **Interfaces for everything.** One interface per class, with exactly one implementation forever, is ceremony. In TS, structural typing means you rarely need the interface until a second implementation appears.
- **Header interfaces.** Copying every public method into the interface couples clients to the whole class. Extract the role the client needs.
- **Extracting purely to mock.** If the only reason for the interface is to verify call sequences in tests, you're likely building structure-sensitive tests (see the [Refactoring Safety Net](#refactoring-safety-net)).
- Modern practice disagrees mildly with the 2002 book's Java-era reflex: pass a function (`now: () => number`, `impl Fn() -> u64`) when the role has a single operation.

### Modern Practice

Ports-and-adapters architectures make Extract Interface routine at boundaries (clock, network, storage) and rare inside the domain. In Rust, `mockall` can generate mocks from traits, but hand-written fakes are usually clearer and less brittle. In TS, Vitest's `vi.fn()` or a tiny fake object literal suffice. Consumer-driven contract tests sit at the same seam when the "second implementation" is another team's service.

### Related Patterns

- [Imposter](08-design-patterns.md#imposter): the design pattern this refactoring enables.
- [Mock Object](06-testing-patterns.md#mock-object) and [Self Shunt](06-testing-patterns.md#self-shunt): common second implementations.
- Consumer-Driven Contract Test (see the `microservices-patterns` skill): the same seam at service scale.

## Move Method

> **Intent:** Move a method to the object whose data it actually uses.
> **Sources:** TDD by Example ch. 31; Refactoring (Fowler, 1999/2018)

### Problem

A method lives on one class but spends its time poking at another's fields: `payroll.grossFor(employee)` reads `employee.rate`, `employee.hours` and `employee.union`, and nothing of `payroll`'s own. This is "feature envy." Symptoms: long chains of getters, changes to `Employee` that ripple into `PayrollRun`, and the same calculation duplicated wherever an `Employee` is handled.

### The Pattern

1. Copy the method to the target class. Adjust references: the envied object becomes `this`/`self`, and anything still needed from the original becomes a parameter.
2. Make the original method delegate to the new one. Green.
3. Inline the delegating method at each caller (see [Inline Method](#inline-method)). Green after each.
4. Delete the original. Green.

Beck flags one limit. If the method assigns to several fields of the *original* object, moving it is awkward, so either extract the envious part first and move just that, or leave it.

Before:

```ts
class PayrollRun {
  grossFor(e: Employee): number {
    const ot = Math.max(e.hours - 40, 0);
    return (e.hours - ot) * e.rate + ot * e.rate * 1.5;
  }
}
```

After:

```ts
class Employee {
  constructor(readonly hours: number, readonly rate: number) {}
  grossPay(): number {
    const ot = Math.max(this.hours - 40, 0);
    return (this.hours - ot) * this.rate + ot * this.rate * 1.5;
  }
}
// PayrollRun.grossFor deleted; callers use employee.grossPay()
```

In Rust, moving between `impl` blocks is mostly a change of receiver:

```rust
impl Employee {
    pub fn gross_pay_cents(&self) -> i64 {
        let ot = (self.hours - 40).max(0);
        (self.hours - ot) * self.rate_cents + ot * self.rate_cents * 3 / 2
    }
}

#[test]
fn time_and_a_half_over_forty() {
    let e = Employee { hours: 45, rate_cents: 2000 };
    assert_eq!(e.gross_pay_cents(), 80_000 + 15_000);
}
```

If the target type lives in another crate, you can't add an inherent method. Define an extension trait in your crate instead, or reconsider whether the move is right.

**IDE automation today.** TS: VS Code's "Move to a new file" and "Move to file" handle top-level declarations, not methods between classes. WebStorm has "Move" for instance methods. Otherwise it's manual, guided by the compiler. Rust: there's no dedicated assist for moving a method between impl blocks. Cut and paste, change the receiver, and let `cargo check` enumerate broken call sites. "Move module to file" and "Extract module" help with larger moves.

### Proper Use Cases

- Moving pricing logic from a `CheckoutService` onto `Cart` or `LineItem`.
- Moving date-range checks from a controller onto a `DateRange` value object.
- Moving `formatAmount(money)` from a utils module onto `Money` itself.
- Moving a CSV dialect's quoting rule from the parser onto the `Dialect` struct.
- Pulling behavior out of an anemic domain model's service layer back into the entities.

### When Not to Use / Pitfalls

- **Envy of a DTO.** If the target is a serialization type or generated code, putting behavior there couples it to your wire format.
- **Moving across module or crate boundaries casually.** A method moved into a widely shared type becomes everyone's API.
- **Breaking mock-heavy tests.** If tests assert that `PayrollRun` called `employee.getRate()`, they'll fail on a correct move. The tests are the problem.

### Modern Practice

In functional-leaning TS, the "move" is often from a class method to a module-level function next to the data type, or the reverse. The principle is the same: put behavior where its data lives. Rust's orphan rules and crate boundaries make the destination choice more consequential. After a move, behavior-level tests should pass untouched; if they don't, that tells you something about the tests.

### Related Patterns

- [Extract Method](#extract-method): extract the envious fragment first, then move it.
- [Inline Method](#inline-method): removes the temporary delegate.
- [Value Object](08-design-patterns.md#value-object): a common destination for moved behavior.

## Method Object

> **Intent:** Turn a long method with many parameters and temporaries into an object whose fields are those parameters and temporaries, so the body can then be split freely.
> **Sources:** TDD by Example ch. 31; Refactoring (Fowler, 1999/2018)

### Problem

You want to extract parts of a long method, but every candidate region reads and writes four or five locals, so Extract Method produces helpers with long parameter lists and tuple returns. Or the method is genuinely a small algorithm with state, such as a parser loop or a pricing engine, and it's crammed into one function. The IDE's extract command refuses, or produces something worse than the original.

### The Pattern

1. Create a class whose constructor takes the original method's parameters.
2. Give it a field for each local variable.
3. Add a method (`run`, `compute`, or something domain-specific) and copy the original body into it, replacing locals with fields.
4. Replace the original method's body with `return new X(params).run()`. Green.
5. Now extract methods inside the new class freely. They share state through fields and need no parameters. Green after each.

Beck notes a second use: when you're about to add a new kind of logic to a system, a Method Object can be a convenient way to write that logic first, before deciding where it ultimately belongs.

Before, a CSV line parser with quoted fields:

```ts
function parseLine(line: string, delim = ",", quote = '"'): string[] {
  const fields: string[] = [];
  let cur = "";
  let inQuotes = false;
  for (let i = 0; i < line.length; i++) {
    const ch = line[i];
    if (inQuotes && ch === quote && line[i + 1] === quote) { cur += quote; i++; }
    else if (ch === quote) inQuotes = !inQuotes;
    else if (ch === delim && !inQuotes) { fields.push(cur); cur = ""; }
    else cur += ch;
  }
  fields.push(cur);
  return fields;
}
```

After steps 1–5:

```ts
class LineParser {
  private fields: string[] = [];
  private cur = "";
  private inQuotes = false;
  private i = 0;
  constructor(private line: string, private delim: string, private quote: string) {}

  run(): string[] {
    for (; this.i < this.line.length; this.i++) this.step(this.line[this.i]);
    this.endField();
    return this.fields;
  }
  private step(ch: string) {
    if (this.isEscapedQuote(ch)) { this.cur += this.quote; this.i++; }
    else if (ch === this.quote) this.inQuotes = !this.inQuotes;
    else if (ch === this.delim && !this.inQuotes) this.endField();
    else this.cur += ch;
  }
  private isEscapedQuote(ch: string) {
    return this.inQuotes && ch === this.quote && this.line[this.i + 1] === this.quote;
  }
  private endField() { this.fields.push(this.cur); this.cur = ""; }
}

export const parseLine = (line: string, delim = ",", quote = '"') =>
  new LineParser(line, delim, quote).run();
```

In Rust, consuming `self` in `run` makes the one-shot nature explicit:

```rust
struct LineParser<'a> {
    chars: std::iter::Peekable<std::str::Chars<'a>>,
    delim: char,
    fields: Vec<String>,
    cur: String,
    in_quotes: bool,
}

impl<'a> LineParser<'a> {
    fn run(mut self) -> Vec<String> {
        while let Some(ch) = self.chars.next() { self.step(ch); }
        self.end_field();
        self.fields
    }
    fn step(&mut self, ch: char) {
        match ch {
            '"' if self.in_quotes && self.chars.peek() == Some(&'"') => {
                self.chars.next();
                self.cur.push('"');
            }
            '"' => self.in_quotes = !self.in_quotes,
            c if c == self.delim && !self.in_quotes => self.end_field(),
            c => self.cur.push(c),
        }
    }
    fn end_field(&mut self) { self.fields.push(std::mem::take(&mut self.cur)); }
}

#[test]
fn doubled_quotes_inside_quoted_field() {
    let p = LineParser { chars: r#"a,"b""c",d"#.chars().peekable(), delim: ',',
                         fields: vec![], cur: String::new(), in_quotes: false };
    assert_eq!(p.run(), vec!["a", "b\"c", "d"]);
}
```

The public function's tests never change. They don't know a Method Object exists.

**IDE automation today.** IntelliJ's Java tooling has "Replace Method with Method Object." Neither the TS language server nor rust-analyzer automates it. The manual steps are mechanical, though, and once the struct exists, "Extract to method" and "Extract into function" work well inside it, because the locals are now fields.

### Proper Use Cases

- A pricing or tax engine with a dozen intermediate subtotals.
- A tokenizer, CSV parser or state machine written as one big loop.
- A payroll calculation with many deductions computed in sequence.
- A long test-setup routine that you want to turn into a builder.
- Writing new, complicated logic in isolation before deciding which domain object should own it.

### When Not to Use / Pitfalls

- **Objects for short methods.** If plain Extract Method works, a new class is overhead.
- **Leaking mutable state.** A Method Object is single-use. Reusing an instance across calls carries stale state. In Rust, `fn run(mut self)` prevents this; in TS, keep the class unexported and construct it inside the function.
- **Testing the object instead of the function.** Keep tests on the original public entry point, which keeps the internals free to change.
- In FP-leaning codebases, a fold over an explicit state record (`reduce` with an accumulator) is often a cleaner destination than a mutable class.

### Modern Practice

Property-based tests shine here. A round-trip property (`parseLine(formatLine(fields)) == fields`, with fast-check or proptest generating fields that contain delimiters and quotes) catches the edge cases a parser refactor tends to break. Fuzzing with `cargo fuzz` is a natural next step for Rust parsers.

### Related Patterns

- [Extract Method](#extract-method): becomes possible once locals are fields.
- [Command](08-design-patterns.md#command): a Method Object is a command you construct and immediately run.
- [Collecting Parameter](08-design-patterns.md#collecting-parameter): an alternative when the shared state is only an accumulator.

## Add Parameter

> **Intent:** Give a method a new parameter it needs, in steps that keep every caller compiling and every test green.
> **Sources:** TDD by Example ch. 31; Refactoring (Fowler, 1999/2018)

### Problem

A method needs information it doesn't have. Maybe the rate limiter's `allow(client)` must now take a request `cost`, or a price calculation needs a `currency`. Changing the signature in one go breaks every call site at once, and in a large codebase that's a long red bar.

### The Pattern

1. If the method is part of an interface or trait, add the parameter there first.
2. Add the parameter with a value that preserves today's behavior, then update callers.
3. Run the tests. Green. This is still a pure refactoring, because the parameter isn't used yet, or is used only to reproduce the old behavior.
4. Now write the failing test for the new behavior that the parameter enables.

Beck points out that Add Parameter is often an *extension* step: the refactoring sets the stage, and the behavior change follows under its own red test.

In TypeScript, a default value lets you stage the change:

```ts
// Step 1: add with a default; no caller breaks
class RateLimiter {
  allow(client: string, cost = 1): boolean { /* uses cost where it used 1 */ }
}
// Step 2: update callers to pass cost explicitly, one at a time
// Step 3 (optional): remove the default so new callers must decide
```

Then comes the new behavior:

```ts
it("charges weighted requests by cost", () => {
  const rl = new RateLimiter(new FakeClock(), 10);
  expect(rl.allow("a", 8)).toBe(true);
  expect(rl.allow("a", 3)).toBe(false);
});
```

Rust has no default arguments, so stage it through a new function:

```rust
impl RateLimiter {
    pub fn allow_cost(&mut self, client: &str, cost: u32) -> bool {
        /* the real logic, now parameterized */
    }
    pub fn allow(&mut self, client: &str) -> bool {
        self.allow_cost(client, 1) // old entry point delegates
    }
}
```

Migrate callers to `allow_cost`, then inline `allow`, and rename `allow_cost` to `allow` if you like. Alternatively, change the signature directly and let `cargo check` give you a punch list. For a private function with three callers, that's faster and still safe.

**IDE automation today.** TS: VS Code has no general "change signature", but "Convert parameters to destructured object" turns positional parameters into an options object, after which adding a field is non-breaking. WebStorm's "Change Signature" adds a parameter with a default value at every call site. Rust: rust-analyzer has no change-signature assist. The compiler error list (and "Find all references") is the tool, and `cargo fix` won't help here. For a public crate API, add a new function or a builder rather than changing the signature.

### Proper Use Cases

- Threading a `Clock` or `now` value into a function that called `Date.now()` directly.
- Adding `currency` to a price formatter that assumed USD.
- Adding a `cost` or `weight` to a rate limiter's `allow`.
- Passing a `locale` into a CSV writer that hard-coded the decimal separator.
- Adding a `tenantId` to repository queries during a move to multi-tenancy.
- Making a hidden dependency explicit ("Explicit Parameters" in *Tidy First?*).

### When Not to Use / Pitfalls

- **Parameter creep.** The fifth boolean parameter is a smell. Introduce a parameter object, or move the value to the constructor (see [Method Parameter to Constructor Parameter](#method-parameter-to-constructor-parameter)).
- **Defaults that hide decisions.** A permanent `cost = 1` default means new callers never think about cost. Remove the default once the migration is done, if the choice matters.
- **Mixing the signature change with the behavior change.** Add the parameter (green), commit, then test-drive its use.

### Modern Practice

Options objects (`{ cost, priority }`) in TS and builder or `Default` structs in Rust make future parameter additions non-breaking, and they're now the standard API style for anything public. For library code, semver tools (`cargo-semver-checks`, API Extractor for TS) tell you whether an added parameter is a breaking change before you publish.

### Related Patterns

- [Method Parameter to Constructor Parameter](#method-parameter-to-constructor-parameter): where a parameter goes when every call passes the same value.
- [Migrate Data](#migrate-data): Add Parameter is often its external-interface step.
- [Extract Interface](#extract-interface): add the parameter to the interface first.

## Method Parameter to Constructor Parameter

> **Intent:** When the same value is passed to several methods of an object, make it a constructor parameter and a field instead.
> **Sources:** TDD by Example ch. 31

### Problem

Every call to the CSV parser passes the delimiter: `parseLine(line, ",")`, `parseHeader(line, ",")`, `escape(field, ",")`. Callers repeat themselves, and a caller that passes `";"` to one method and `","` to another gets nonsense. The value is really part of the object's configuration, not of each request.

### The Pattern

1. Add a constructor parameter and a field for the value. Callers pass the same value they already pass to the methods. Green.
2. Change each method body to use the field instead of the parameter, one method at a time. Green after each. The parameter is now unused.
3. Remove the parameter from each method (Add Parameter in reverse) and update callers. Green.
4. Delete any now-unused locals at call sites.

Before:

```ts
class CsvParser {
  parseHeader(line: string, delim: string): string[] { return line.split(delim); }
  parseLine(line: string, delim: string): string[] { return line.split(delim); }
}
const p = new CsvParser();
p.parseHeader(header, ";");
p.parseLine(row, ";");
```

After:

```ts
class CsvParser {
  constructor(private readonly delim: string = ",") {}
  parseHeader(line: string): string[] { return line.split(this.delim); }
  parseLine(line: string): string[] { return line.split(this.delim); }
}

it("uses the configured delimiter for header and rows", () => {
  const p = new CsvParser(";");
  expect(p.parseHeader("a;b")).toEqual(["a", "b"]);
  expect(p.parseLine("1;2")).toEqual(["1", "2"]);
});
```

Rust:

```rust
pub struct CsvParser { delim: char }

impl CsvParser {
    pub fn new(delim: char) -> Self { Self { delim } }
    pub fn parse_line<'a>(&self, line: &'a str) -> Vec<&'a str> {
        line.split(self.delim).collect()
    }
}

#[test]
fn semicolon_dialect() {
    assert_eq!(CsvParser::new(';').parse_line("1;2"), vec!["1", "2"]);
}
```

**IDE automation today.** TS: "Generate constructor" and parameter-property shorthands make step 1 quick. Removing the now-unused method parameter is flagged by `noUnusedParameters` and offered as a quick fix. Once the parameter is gone, `tsc` flags every caller that still passes the extra argument. Rust: rust-analyzer's "Generate new" creates the constructor from the struct fields. The compiler warns on the unused parameter, and the "Remove unused parameter" assist deletes it and updates call sites.

### Proper Use Cases

- A CSV dialect (delimiter, quote, line ending) passed to every parse call.
- A tenant ID or locale passed to every method of a service.
- A rate limiter's `limit` and window passed on every `allow` call.
- A `Bank` that received exchange rates per call and should own them.
- An HTTP client receiving `baseUrl` and auth on every request.

### When Not to Use / Pitfalls

- **Values that really vary per call.** If callers legitimately use different values on different calls, the field forces them to build multiple objects. That may be fine, but decide deliberately.
- **Mutable configuration.** If the field later needs a setter, you've reinvented the problem with worse visibility. Prefer immutable configuration and construct a new object.
- **Hidden global state.** Moving a value into a long-lived singleton's constructor makes it implicit for everyone. See [Singleton](08-design-patterns.md#singleton).

### Modern Practice

This is how most dependency-injection designs come about: a value threaded through calls becomes a constructor dependency, and then possibly an [Extract Interface](#extract-interface) seam. In Rust, it often pairs with a builder (`CsvParser::builder().delimiter(';').build()`). In functional TS, the equivalent move is partial application, `const parse = makeParser(";")`.

### Related Patterns

- [Add Parameter](#add-parameter): this pattern runs it in reverse on the methods.
- [Extract Interface](#extract-interface): constructor dependencies are natural seams.
- [Pluggable Object](08-design-patterns.md#pluggable-object): constructor-injected behavior instead of data.

## Refactoring Safety Net

Beck's definition, that refactoring preserves behavior *under the existing tests*, is liberating and dangerous at once. It's liberating because you don't need a formal proof of equivalence; a green bar is enough. It's dangerous because the guarantee is only as strong as the suite. A change that alters untested behavior is, by this definition, a legal refactoring. So the quality of your refactoring depends directly on the quality of the tests you refactor under.

**What makes the net strong.** The tests that make refactoring safe pin down *behavior* through a stable surface, such as a module's public functions, a service's API, or a domain object's operations. They need to be fast enough to run after every step (seconds, not minutes) and deterministic enough that a red bar always means something. Beck's Test Desiderata (2019) lists this as one property among twelve: tests should be **structure-insensitive**, meaning they shouldn't change when the structure of the code changes. Pair that with **behavioral** (tests change when behavior changes) and you have the two properties that matter most for refactoring. Every pattern in this chapter (Extract Method, Move Method, Method Object, Migrate Data) changes structure and nothing else, so a structure-insensitive suite passes through them untouched. That's how you know it's doing its job.

**How to check the net.** Coverage tells you which lines ran, not whether anything was checked. Mutation testing (Stryker for TS, cargo-mutants for Rust) is the better probe. If a mutant survives in code you're about to refactor, your net has a hole right there. Before refactoring legacy code with thin tests, write characterization tests that pin current behavior, even if that behavior looks wrong. Snapshot or approval tests are a quick way to do this, and you can tighten them later.

**How over-mocking blocks refactoring.** Mock-heavy tests verify *interactions*: `expect(repo.save).toHaveBeenCalledWith(...)`, or `mockall` expectations on the order of trait calls. Those tests encode the current call graph. Then [Move Method](#move-method) relocates a calculation, [Inline Method](#inline-method) removes a hop, or [Extract Interface](#extract-interface) introduces a seam, and the mocks fail although behavior is unchanged. Now every refactoring needs test edits, so the tests no longer show that the refactoring was safe. They're just a second copy of the implementation. Teams in this state stop refactoring, which is the opposite of what TDD is for. This was a recurring theme of the 2014 "Is TDD Dead?" conversations. DHH's complaint about "test-induced design damage" was largely about mock-driven layering, and Beck and Fowler agreed that over-mocking is a real failure mode.

Practical guidance:

- Prefer state verification over interaction verification. Assert on returned values and observable state.
- Use fakes (an in-memory repository, a `FakeClock`) over mocks for collaborators you own. Fakes survive internal restructuring.
- Mock only at true boundaries: outgoing messages whose *sending* is the behavior, such as "an email was sent" or "an event was published." Following GOOS, avoid mocking types you don't own.
- When a refactoring breaks a test, decide which it is. If the test was structure-sensitive, fix the test in its own commit. If the refactoring changed behavior, revert it.

## Tidy First and Refactoring

In *Tidy First?* (2023), Beck revisits this chapter's territory from a different angle: economics and timing instead of mechanics. The book's central distinction is between **structure changes** and **behavior changes**. Behavior changes alter what the system computes, and they're where value (and risk) lives. Structure changes alter only how the code is arranged. They're usually reversible and cheap, and they create *options*, making the next behavior change easier. The book's "tidyings" are deliberately smaller than most catalog refactorings: Guard Clauses, Dead Code, Normalize Symmetries, New Interface Old Implementation, Reading Order, Cohesion Order, Explaining Variables and Constants, Explicit Parameters, Chunk Statements, Extract Helper, One Pile, and a few more. Several map directly onto this chapter. Normalize Symmetries is Reconcile Differences at the statement level. New Interface Old Implementation is external-to-internal Migrate Data. Explicit Parameters is Add Parameter. One Pile is the inline-then-re-extract move.

The question in the title is about timing: tidy **first** (before the behavior change, when it makes that change easier), **after** (once you understand what the code wanted to be), **later** (when it's worth it but not urgent), or **never** (when the code won't change again). Beck frames this in terms of the time value of money and optionality. Tidying first pays only if it makes the behavior change cheaper soon. That refines the 2002 book's red/green/refactor loop, where refactoring always comes after green. In practice you also refactor *before* red, to make the next test easy to write. [Isolate Change](#isolate-change) was already a tidy-first move.

The most practical advice is about **keeping structure and behavior in separate commits** (and, ideally, separate pull requests):

- A structure-only commit should pass the existing tests with **no changes to test assertions**. That makes it quick to review ("it's a rename, the tests didn't move") and safe to revert.
- A behavior commit should be small and should come with its red-then-green test, uncluttered by reshuffling.
- Use `git add -p` to split a mixed working tree. Some teams mark commits by kind (for example, a `tidy:` or `refactor:` prefix, or Arlo Belshee's commit notation, which records intent and risk).
- When you've tangled the two anyway, *Tidy First?* lays out the options: ship as is, untangle into separate commits, or throw the work away and redo it, tidying first. The last option is often fastest, and it's [Do Over](05-red-bar-patterns.md#do-over) applied to commits.

TCR (test && commit || revert) makes this separation almost automatic. Each green step commits, so structure steps land as their own tiny commits. A behavior step that breaks something is simply reverted. Taken together, the 2002 chapter supplies the mechanics, the Desiderata say which tests let those mechanics run safely, and *Tidy First?* supplies the judgment about when the structural work is worth doing at all.

---

[← Back to Overview](00-overview.md)
