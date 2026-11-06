// Package contracttest holds the tests that run fleet components against the
// real livepeer/node image, pinned in dev/compose.yaml. They need Docker with
// Compose and run under the contract build tag:
//
//	make contract
//
// Each run starts its own Compose project on free ports, so it never touches
// a worktree's running stack, and removes everything it started.
package contracttest
