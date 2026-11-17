# Contracts

Status: accepted (2026-11-06).

The Fleet Manager, Open Pool and the web sites exchange every body of the
Control API and the pool's API: deployments, servers, usage records,
redemptions, applications, payouts, errors. Each is defined once, as a
JSON Schema in `contracts/schemas/`, and both sides use code generated from it,
so a Go relay and a TypeScript page accept and refuse the same documents.

## Where things are

| Path | Holds |
| --- | --- |
| `contracts/schemas/*.schema.json` | One contract per file: an object type, its fields and what each may hold |
| `contracts/openapi/control-api.yaml`, `contracts/openapi/pool-api.yaml` | The Control API's and the pool API's endpoints, whose bodies refer to those schemas |
| `contracts/examples/valid/`, `contracts/examples/invalid/` | Documents each side must accept, and must refuse; named `<contract>[.<case>].json` |
| `contracts/contracts.gen.go` | Generated Go types, in the `contracts` module |
| `web/packages/contracts/src/generated.ts` | Generated Zod schemas, in the `@lfm/contracts` package |
| `tools/contractgen` | The generator |

## The rules a contract follows

The generator supports a small part of JSON Schema on purpose, and refuses the
rest, so a schema never promises more than the generated code checks.

- A contract is an object; **every field is required**.
- A string says what a valid value looks like: a `pattern`, an `enum`, or
  `format: date-time`.
- Integers may have `minimum` and `maximum`; booleans are plain.
- A field may be another contract (`$ref`), a list of one, or a list of
  strings, each with a `pattern` or an `enum`.
- **Money is a decimal string**, never a number: wei as an integer string, USD as
  a decimal string with at most 18 decimal places.
- Readers ignore fields they do not know, so a producer may add a field before
  every reader knows it.

Go decodes strictly: `json.Unmarshal` into a generated type fails on a missing
field, a `null`, a wrong type or a value its schema refuses. Code that builds a
value calls `Validate` before sending it. The web parses every answer with the
Zod schema before using it.

## Changing a contract

1. Change the schema, and add or update examples, valid and invalid, that show
   the change.
2. Run `make generate`; commit the schema, the examples and both generated files
   together. `make check` fails when the generated files are stale.
3. Adding a field: readers ignore unknown fields, so add it to producers first,
   then readers. Every field is required, so a field that some producers will not
   send needs the generator to learn optional fields first, with its own tests.
4. Removing or renaming a field breaks readers. Add the new field, move every
   reader to it, then remove the old one in a later pull request.

## Why our own generator

Off-the-shelf generators cover far more of JSON Schema and OpenAPI than this
repository uses, and each side's generator would interpret the schema in its own
way. A few hundred lines of our own, with tests, emit both sides from one reading
of the schema, refuse anything they cannot enforce, and produce messages an
agent can act on.
