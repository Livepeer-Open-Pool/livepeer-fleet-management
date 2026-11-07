# The node's payments migrations

Verbatim copies of `orchestrator/migrations/*.sql` from
github.com/livepeer/node at `d5af6f1`, the pinned commit, under its MIT
license (`docs/references/livepeer-node/LICENSE`). The store's tests build a
payments database from them, as the node does, and check that each file's
SHA-256 is the one the node records. Replace them only when the pin moves.
