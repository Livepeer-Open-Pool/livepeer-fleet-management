# References

Copies of the outside documents this system depends on, pinned to the version
the code is built against. They are kept verbatim: do not edit them, and do not
expect their internal links to work here. To update one, copy the new version
over it and change its pin below in the same pull request.

| Reference | Source | Pinned at | Why we need it |
| --- | --- | --- | --- |
| [`livepeer-node/`](livepeer-node/) | github.com/livepeer/node, `docs/` and `configs/orchestrator/` | v1.0.7, `eee09c4` | The orchestrator relays register with: its HTTP API, runner callbacks, configuration, metrics, payments database |
| [`live-runner-standard/`](live-runner-standard/) | github.com/NE-Build-Track/live-runner-standard: `SPEC.md`, `capabilities.json`, `schemas/` | v0.3.0, `1b1914725913` | The envelope relays pass through, and the capability names deployments use |

Both are MIT-licensed; each folder carries its source's `LICENSE`.

## `livepeer/node` facts the design relies on

Read at v1.0.7; the contract tests prove them against the pinned image. Move
the pin only with those tests green.

| Fact | Where |
| --- | --- |
| A runner registers several apps in one heartbeat (`apps` snapshot), each with its own price, capacity and metadata | `http-api.md`, Live Runner HTTP |
| Limits: 256 runners, 512 apps per runner, 1,024 apps, 10,000 sessions, capacity 1–10,000 per app | `orchestrator.md`, Resource limits |
| Prices come only from the registration; no operator override exists | `orchestrator.md`, Register runners |
| `RunnerServiceURL` is node-wide and builds callbacks, `internal_url` and o2r | `orchestrator.md`, Public URLs and TLS |
| The node forwards every inbound header to the runner, payment headers included, except those the operator names in `ExcludedHeaders` and `ExcludedCookies` | `orchestrator.md`, Sessions and proxies; node source, `orchestrator/http.go` |
| The node answers 404 to a request whose `Host` is not `ServiceURL`'s (or `APIOriginURL`'s); runner routes (`/runners/`, `/runner/`, `/ai/trickle/`) are also served under `RunnerServiceURL`'s `Host` | `orchestrator.md`, Sessions and proxies; node source, `orchestrator/http.go` |
| An app a heartbeat omits takes no new sessions, and its sessions end after `DrainTimeout`, 12 hours unless set lower | `orchestrator.md`, Sessions and proxies |
| A heartbeat may carry an increasing `seq`; a runner that never sends one is not held to it | `http-api.md`, Live Runner HTTP; node source, `orchestrator/registry.go` |
| For a paid session, o2r `reserved` is sent only after payment is accepted; `released` carries no reason | node source, `orchestrator/registry.go`, `orchestrator/http.go` |
| A runner can release a session with `POST /runner/{app_id}/session/{session_id}/stop` | `http-api.md` |
| `winning_tickets.redeemed_at` is set when a redemption reaches `confirmed` or `used`; migrations are recorded with checksums | `payment-recovery.md`; node source, `redemption/redemption_store.go` |
| The node redeems a winning ticket only if its face value is more than the redemption's gas limit times its fee cap; otherwise it retries, logging no error | node source, `eth/payment.go`, `redemption/worker.go`; proven on the devnet |
| `livepeer orchestrator redemptions` opens the database read-write and migrates it | node source, `redemption/command.go`, `redemption/redeemer_db.go` |

## Gyral

Gyral's documentation is not copied here. Agents read it through the `gyral` MCP
server and the vendored `skills/gyral` (0.3.10).
