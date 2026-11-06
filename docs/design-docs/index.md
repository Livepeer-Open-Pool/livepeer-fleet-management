# Design documents

Each document records a decision and its reasons. **Status** says how far to
trust it:

- **Accepted**: agreed, and the code may rely on it.
- **Verified**: accepted, and tests or production prove it holds.
- **Superseded**: replaced; the document names its successor.

A document is verified only when the tests that prove it exist; until then it
stays accepted, however confident it sounds.

| Document | Status | Decides |
| --- | --- | --- |
| [Core beliefs](core-beliefs.md) | Accepted | How agents and people work in this repository |
| [Fleet Manager](fleet-manager.md) | Accepted | The parts, their language, data ownership, the hot path, scaling |
| [Media path](media-path.md) | Accepted | How live-video media travels between servers and the node |
| [Settlement](settlement.md) | Accepted | Where the pot and the weights come from, and how windows close |
| [Testing strategy](testing-strategy.md) | Accepted | Test levels, contract tests against the pinned node, fault and load tests |
| [Carry-over from the fork](carry-over.md) | Accepted | What moves here from the go-livepeer pool, and what is dropped |
| [Contracts](contracts.md) | Accepted | How the shapes our parts exchange are defined, generated and changed |

Agreed with the operator on 2026-11-06, after a review of the earlier
go-livepeer fork and a reading of `livepeer/node` at commit `d5af6f1`.
