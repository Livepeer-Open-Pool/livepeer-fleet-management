# Generated documents

Documents here are written by tools, never by hand, and CI fails when one is
stale. None exists yet; database schema references arrive with the first store.

Generated code lives beside the code that uses it, not here:
`contracts/contracts.gen.go` and `web/packages/contracts/src/generated.ts`, both
written by `make generate` (see [contracts](../design-docs/contracts.md)).
