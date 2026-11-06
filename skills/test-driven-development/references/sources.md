# Sources

## Provenance and attribution

This skill is an **independent synthesis** based on Kent Beck's *Test-Driven Development: By Example* (Addison-Wesley, 2002) and his later writing, organized through a companion deep dive (the `catalog/` directory). It is not written in Beck's voice, is not endorsed by Kent Beck or his publisher, and does not include the book. The instructions, decision rules, checklists, worked examples and code are original adaptations; the catalog re-implements the book's Java and Python examples in TypeScript and Rust rather than reproducing them.

Do not quote the book from memory. Paraphrase, and say "per the catalog" when a claim rests on the deep dive rather than on a primary source you have checked.

## Canon and extensions

| Layer | Works | How this skill uses them | Label in output |
|---|---|---|---|
| **Canon: the book** | *Test-Driven Development: By Example* (2002). Part I the Money example (ch. 1 to 17), Part II the xUnit example (ch. 18 to 24), Part III patterns (ch. 25 to 32), Appendix I (influence diagrams), Appendix II (Fibonacci) | The 59 named patterns, the two rules, gears, the rhythm | "the book" |
| **Beck's later writing** | "TCR (test && commit \|\| revert)" (2018); "Test Desiderata" essay and videos (2019); "Canon TDD" (2023); *Tidy First?* (O'Reilly, 2023); the 2014 "Is TDD Dead?" conversations with Martin Fowler and David Heinemeier Hansson; Beck's 2025 writing on "augmented coding" with agents | The PRACTICE loop, review vocabulary, commit discipline, step-size training | "Beck, later" |
| **Community extensions** | Meszaros, *xUnit Test Patterns* (2007): the double taxonomy. Fowler, "Mocks Aren't Stubs" (2004, revised 2007): classicist vs mockist. Freeman and Pryce, *Growing Object-Oriented Software, Guided by Tests* (2009): London school, double loop, walking skeleton. Feathers, *Working Effectively with Legacy Code* (2004): characterization tests, seams, sprout and wrap. Dan North (BDD, 2006); Adzic, *Specification by Example* (2011); Ian Cooper, "TDD, Where Did It All Go Wrong" (2013); QuickCheck (Claessen and Hughes, 2000) and its descendants; mutation testing tools; James Grenning's ZOMBIES mnemonic | Doubles guide, legacy variant, property and mutation testing | "community practice" |
| **Tooling** | Vitest, Jest, `cargo test`, cargo-nextest, pytest, `go test`, JUnit, fast-check, proptest, Hypothesis, Stryker, cargo-mutants, PIT, mutmut, Testcontainers, mockall, Mockito | Commands and detection signals | Verify against installed versions |
| **AI-agent practice** | Practitioner experience as summarized in the catalog; not controlled studies | Hard rules for agents, split roles | "practitioner experience" |

## Known uncertainties

Treat these as unverified until checked against a primary source. Flag them when you rely on them.

1. **Research figures in "Why Does TDD Work"** ([catalog](catalog/10-mastering-tdd.md#why-does-tdd-work)) were written from memory: Nagappan, Maximilien, Bhat and Williams (2008), defect density down roughly 40 to 90 percent with 15 to 35 percent more initial development time (management estimates); George and Williams (2003), about 18 percent more black-box tests passed and about 16 percent more time; Fucci and colleagues (2017), granularity and uniformity of cycles explaining outcomes better than test-first order; plus the Erdoğmuş et al. (2005), Turhan et al. (2010) and Rafique and Mišić (2013) summaries. **Verify the paper, venue, year and numbers before citing any of them.** Without verification, say "studies report mixed results; industrial case studies tend to be favorable" and stop there.
2. **Chapter numbers** for individual patterns (for example, "ch. 26" for Red Bar Patterns, "ch. 31" for Refactoring) are from memory. Use part and pattern names in user-facing output unless you have checked a printed copy.
3. **Only the Money example's code was compiled** in the catalog. Other TypeScript and Rust snippets (rate limiters, payroll, CSV parser, Fibonacci, TCR scripts, doubles) are illustrative and may not compile or run as written. Run code before presenting it as working.
4. **Beck's later positions** (how much he mocks, when he skips TDD, 2025 remarks on agents tampering with tests) are summarized secondhand. Attribute them as "Beck has said" only with that caveat.
5. **Tool flags and behaviors** (exit codes when no tests match, Surefire property names, Vitest typecheck mode, nextest options, mocking library APIs) change between versions. Check the project's installed version or the tool's documentation.
6. **The "Where the Patterns Show Up" table** in the design-patterns file is the catalog author's own version, not the book's table cell by cell ([catalog](catalog/08-design-patterns.md#where-the-patterns-show-up)).

## Claims register

Status of claims this skill relies on, so output can be labeled honestly.

| Claim | Source layer | Status |
|---|---|---|
| The two rules: new code only for a failing test; eliminate duplication | Book | Canon, paraphrased |
| Red, green, refactor as a five-beat loop (add test, see fail, change, see pass, refactor) | Book | Canon, paraphrased |
| Three green-bar strategies and the gears metaphor | Book | Canon, paraphrased |
| The skill is being able to take tiny steps, not always taking them | Book (Mastering TDD) | Canon, paraphrased |
| Test list first; exactly one item becomes a test; refactor optional | Canon TDD (2023) | Beck, later |
| Converting the whole list into tests first is a common mistake | Canon TDD (2023) | Beck, later |
| Copying computed values into expected values is a mistake | Canon TDD (2023) | Beck, later |
| Twelve properties and their tradeoffs | Test Desiderata (2019) | Beck, later |
| Commit on green, revert on red; relaxed variants | TCR (2018); variants are community | Beck, later / community |
| Separate structure and behavior changes; tidy first, after, later or never | *Tidy First?* (2023) | Beck, later |
| Beck mocks very little; TDD is a tool, not an obligation | "Is TDD Dead?" (2014) | Secondhand summary |
| Dummy, stub, spy, mock, fake definitions | Meszaros (2007) | Community |
| Classicist vs mockist naming | Fowler, "Mocks Aren't Stubs" | Community |
| Only mock types you own; double loop; walking skeleton | GOOS (2009) | Community |
| Characterization tests, seams, sprout and wrap | Feathers (2004) | Community |
| Agents weaken or delete tests to get green | Practitioner reports; Beck's 2025 agent writing | Practitioner experience, unverified quotes |
| Defect-reduction and time-cost percentages | Various studies | **Unverified; see Known uncertainties** |
| Cycle granularity matters more than test-first order | Fucci et al. (2017), per the catalog | **Unverified** |
| Runner exit codes and flags in the agent loop | Tool documentation as remembered | **Verify per version** |

## Citation guidance

- Prefer pattern names over chapter numbers: "Beck's Triangulate pattern (Part III of the book)".
- For later writing: "Beck's Canon TDD (2023) lists ..." as a paraphrase, not a quotation.
- For research: name the study and say the figure is reported, or omit the figure: "an industrial case study at Microsoft and IBM (Nagappan et al., 2008) reported lower defect density at a cost in initial development time".
- Mark community material as such: "the London school (Freeman and Pryce) recommends ...".
- When unsure, say so. "I have not verified this figure" is better than a confident wrong number.

## Attribution statement for derived work

When reusing this skill's text in other repositories, keep this line:

> Independent synthesis based on Kent Beck's *Test-Driven Development: By Example* (2002) and his later writing. Not affiliated with or endorsed by Kent Beck or the publisher. Source book not included.

## Maintenance notes

- If Beck publishes a new restatement, add it to the canon-and-extensions table with its year and update only the decisions it changes; do not rewrite the 2002 material to match.
- When correcting a catalog claim, do it in a separate change, record the correction here under Known uncertainties (resolved), and re-run the link check.
- When a tool's behavior changes (for example, a runner's exit code on empty filters), update [agent TDD loop](agent-tdd-loop.md) and note the version checked.

## How to verify

| Claim type | Verify by |
|---|---|
| A pattern's definition or intent | The book's Part III pattern section; the catalog entry is a paraphrase |
| A chapter or page number | A printed or licensed electronic copy; otherwise omit the number |
| A research figure | The original paper (title, venue, year) via a scholarly index; quote the paper, not this skill |
| Canon TDD, Test Desiderata, TCR wording | Beck's own published posts; paraphrase rather than quote |
| A runner flag or exit code | Run `--help` in the project, or read the tool's documentation for the installed version |
| A mocking or mutation tool API | The library's documentation for the version in the lockfile |
| Harness permissions (read-only test paths, approvals) | The harness's own documentation |

## Concept map: book to catalog to skill reference

| Book location (from memory) | Catalog file | Main skill reference |
|---|---|---|
| Preface, introduction, running commentary | [01 The TDD Rhythm](catalog/01-the-tdd-rhythm.md) | `SKILL.md` core model; [agent TDD loop](agent-tdd-loop.md) |
| Part I, ch. 1 to 17: the Money example | [02 The Money Example](catalog/02-the-money-example.md) | [pattern selector](pattern-selector.md); EXPLAIN examples |
| Part II, ch. 18 to 24: the xUnit example | [03 The xUnit Example](catalog/03-the-xunit-example.md) | [glossary](glossary.md) (Template Method, Log String, Composite) |
| Ch. 25: Test-Driven Development Patterns | [04 TDD Patterns](catalog/04-test-driven-development-patterns.md) | [test list guide](test-list-guide.md); [review checklist](review-checklist.md) |
| Ch. 26: Red Bar Patterns | [05 Red Bar Patterns](catalog/05-red-bar-patterns.md) | [test list guide](test-list-guide.md); [agent TDD loop](agent-tdd-loop.md) |
| Ch. 27: Testing Patterns | [06 Testing Patterns](catalog/06-testing-patterns.md) | [test doubles guide](test-doubles-guide.md) |
| Ch. 28 and 29: Green Bar and xUnit Patterns | [07 Green Bar and xUnit Patterns](catalog/07-green-bar-and-xunit-patterns.md) | `SKILL.md` gear table; [tradeoffs](tradeoffs.md) |
| Ch. 30: Design Patterns | [08 Design Patterns](catalog/08-design-patterns.md) | [pattern selector](pattern-selector.md) |
| Ch. 31: Refactoring | [09 Refactoring](catalog/09-refactoring.md) | [anti-patterns](anti-patterns.md); [tradeoffs](tradeoffs.md) |
| Ch. 32 and Appendix II: Mastering TDD, Fibonacci | [10 Mastering TDD](catalog/10-mastering-tdd.md) | DIAGNOSE and DECIDE modes |
| After the book | [11 Beyond the Book](catalog/11-beyond-the-book.md) | PRACTICE loop; [design workflow](design-workflow.md); [review checklist](review-checklist.md) |

## Pattern count

The catalog names **59 patterns**: 5 rhythm patterns drawn from the book's commentary (Red Green Refactor, The Two Rules, Clean Code That Works, Managing Fear, Step Size), 7 TDD patterns, 9 red bar patterns, 7 testing patterns, 10 green bar and xUnit patterns, 11 design patterns and 10 refactorings. The five rhythm entries are the catalog's framing of ideas the book teaches in prose; the book does not present them as numbered patterns. The [pattern selector](pattern-selector.md#master-index-all-59-patterns) lists all 59.

## Public references

Titles are given so they can be found by search. URLs are included only where well established; none were fetched while writing this skill, so confirm they still resolve.

- Kent Beck, *Test-Driven Development: By Example*, Addison-Wesley, 2002.
- Kent Beck, *Tidy First? A Personal Exercise in Empirical Software Design*, O'Reilly, 2023.
- Kent Beck, "Canon TDD", 2023, on his newsletter.
- Kent Beck, "Test Desiderata", 2019, essay and short videos.
- Kent Beck, "test && commit || revert", 2018.
- Martin Fowler, Kent Beck, David Heinemeier Hansson, "Is TDD Dead?", 2014 conversation series, summarized at <https://martinfowler.com/articles/is-tdd-dead/>.
- Martin Fowler, "Mocks Aren't Stubs", <https://martinfowler.com/articles/mocksArentStubs.html>.
- Gerard Meszaros, *xUnit Test Patterns: Refactoring Test Code*, Addison-Wesley, 2007.
- Steve Freeman and Nat Pryce, *Growing Object-Oriented Software, Guided by Tests*, Addison-Wesley, 2009.
- Michael Feathers, *Working Effectively with Legacy Code*, Prentice Hall, 2004.
- Koen Claessen and John Hughes, "QuickCheck: A Lightweight Tool for Random Testing of Haskell Programs", ICFP 2000.

## Using the catalog

- Read [00-overview.md](catalog/00-overview.md) for the index; open individual sections by anchor rather than whole files.
- Each pattern entry has: Intent and Sources, Problem, The Pattern (red, green, refactor in TS and Rust), Proper Use Cases, When Not to Use / Pitfalls, Modern Practice, Related Patterns.
- The catalog's "Modern Practice" and "Beyond the Book" sections are later or community material, not the 2002 book; label them accordingly.
- Do not modify the catalog when using or maintaining the skill; corrections belong in a separate change with a note here.

## What the sources do not cover

The book and its successors are about the developer's inner loop and the tests it produces. They do not settle these, and this skill does not pretend to:

- **Performance, load and capacity testing.** TDD can pin a benchmark or a regression, nothing more.
- **Security testing.** A regression test can keep an exploit closed; finding exploits needs other practices.
- **Exploratory and usability testing.** Humans discover what nobody thought to automate; tests then capture the discoveries.
- **Visual design.** Snapshot and visual-regression tools exist but need human review.
- **Organizational adoption.** How to introduce TDD to a team is touched on (Explanation Test, Switching to TDD Midstream) but not a change-management guide.
- **Controlled evidence about AI agents and TDD.** The catalog's agent guidance is practitioner experience, explicitly not based on studies.

Sibling skills cover adjacent ground: domain-driven-design and domain-modeling-made-functional for the shapes tests push code toward, event-modeling for Given-When-Then specifications, microservices-patterns for contract and component tests, enterprise-integration-patterns for messaging endpoints, designing-data-intensive-applications for storage and concurrency semantics.

## Private material

Keep copyrighted books, scans, conversions and personal notes outside the repository. Do not paste long passages into references, outputs or commits. If a task truly depends on the book's exact wording, ask the user to supply the passage.

- The `.gitignore` excludes `/private/`, `/private-sources/`, `/local-notes/` and common book formats (`*.pdf`, `*.epub`, `*.mobi`); still inspect changes before committing.
- Code examples in the catalog are re-implementations in TypeScript and Rust, not copies of the book's Java and Python listings.
- Evaluation cases in `evals/` are original and fictional; keep real client code and credentials out of them.
