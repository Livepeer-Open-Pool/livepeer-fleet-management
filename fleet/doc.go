// Package fleet is the Fleet Manager: fleet control, the relays, the fleet
// agent on each GPU server, and the operator's CLI. ARCHITECTURE.md at the
// repository root describes the parts and the rules they follow.
//
// Commands live in cmd/<name>. Each domain lives in internal/<domain> and is
// split into the layers types, config, store, service and runtime;
// cross-cutting concerns live in internal/providers/<name>. tools/archlint and
// tools/structure enforce this layout.
package fleet
