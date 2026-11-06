# References

Copies of the outside documents this system depends on, pinned to the version
the code is built against. They are kept verbatim: do not edit them, and do not
expect their internal links to work here. To update one, copy the new version
over it and change its pin below in the same pull request.

| Reference | Source | Pinned at | Why we need it |
| --- | --- | --- | --- |
| [`livepeer-node/`](livepeer-node/) | github.com/livepeer/node, `docs/` and `configs/orchestrator/` | `main` commit `d5af6f1` (v1.0.6 plus 13 commits) | The orchestrator relays register with: its HTTP API, runner callbacks, configuration, metrics, payments database |
| [`live-runner-standard/`](live-runner-standard/) | github.com/NE-Build-Track/live-runner-standard: `SPEC.md`, `capabilities.json`, `schemas/` | v0.2.0, `6eb406e09bc4` | The envelope relays pass through, and the capability names deployments use |

Both are MIT-licensed; each folder carries its source's `LICENSE`.

## `livepeer/node` facts the design relies on

Read at `d5af6f1`; the contract tests (`lfm-mha.5`) prove them against the pinned
image. Move the pin only with those tests green (`lfm-10z`).

| Fact | Where |
| --- | --- |
| A runner registers several apps in one heartbeat (`apps` snapshot), each with its own price, capacity and metadata | `http-api.md`, Live Runner HTTP |
| Limits: 256 runners, 128 apps per runner, 512 apps, 10,000 sessions, capacity 1–10,000 per app | `orchestrator.md`, Resource limits |
| Prices come only from the registration; no operator override exists | `orchestrator.md`, Register runners |
| `RunnerServiceURL` is node-wide and builds callbacks, `internal_url` and o2r | `orchestrator.md`, Public URLs and TLS |
| The node forwards every inbound header to the runner, payment headers included | node source, `orchestrator/http.go` |
| For a paid session, o2r `reserved` is sent only after payment is accepted; `released` carries no reason | node source, `orchestrator/registry.go`, `orchestrator/http.go` |
| A runner can release a session with `POST /runner/{app_id}/session/{session_id}/stop` | `http-api.md` |
| `winning_tickets.redeemed_at` is set when a redemption reaches `confirmed` or `used`; migrations are recorded with checksums | `payment-recovery.md`; node source, `orchestrator/redemption_store.go` |
| `livepeer orchestrator redemptions` opens the database read-write and migrates it | node source, `orchestrator/redemptions.go` |

## Gyral

Gyral's documentation is not copied here. Agents read it through the `gyral` MCP
server and the vendored `skills/gyral` (0.3.10).
