# Core beliefs

Status: accepted.

How this repository is worked on. People decide what to build and judge the
result; agents write the code, tests, docs and tooling. These beliefs keep that
arrangement reliable.

## The repository is the system of record

What an agent cannot read in the repository does not exist for it. Decisions
made in conversation, a rule learned in review, a constraint of the node: each
is written into a document here, or encoded in a lint or a test, before the
work that depends on it is finished. `AGENTS.md` is a short map; the knowledge
lives in `docs/`, and each document is found from an index.

## Enforce boundaries, not style

Agents copy what they find. A rule that matters is therefore made mechanical:
layer edges, structured logging, parsing at the boundary, docs that link and
stay indexed. A lint's message says how to fix what it found, because an agent
reads it as an instruction. Inside those boundaries, how code is written is the
author's choice.

## Tests first, and seen to fail

Every behavior starts as a failing test that fails for the reason expected.
A test that was never red proves nothing. Where the system meets something it
does not own, `livepeer/node` above all, the test runs against the real thing,
pinned to a known version.

## Parse, don't guess

Data is parsed into typed values where it enters: an HTTP body, a database
row, a message, a file. Nothing inward handles raw JSON or checks a field "just
in case". The web parses with Zod; Go decodes and validates into its own types.

## Integrity before timeliness

Money and usage are correct first and prompt second. Every record that moves
between parts carries an id, and receiving it twice changes nothing. A late
record is booked late rather than lost; a doubtful one stops the pipeline and
raises an alert rather than guessing.

## Boring technology, understood in full

Prefer what an agent can read and reason about: the standard library, SQLite
until a measured need says otherwise, plain HTTP, small dependencies. Where a
dependency's behavior is opaque or a poor fit, a small, fully tested piece of
our own is better.

## Small changes, cleaned up continuously

One bead per pull request, reviewable in one sitting. Debt is written down when
it is created (`docs/exec-plans/tech-debt-tracker.md`) and paid in small
pieces. Patterns that start to drift are fixed where they spread, and the fix
becomes a rule.

## The node is upstream

`livepeer/node` is used as released, never forked or patched. When it lacks
something, the answer is found in our own parts first; a request upstream is
the last resort, raised as a decision with the operator.
