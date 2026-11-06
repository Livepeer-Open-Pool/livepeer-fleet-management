# Reliability

How each part fails, what it takes down with it, and how it recovers. The design
behind this is in [the Fleet Manager design](design-docs/fleet-manager.md).

## Failures

| Failure | What breaks | Recovery |
| --- | --- | --- |
| A server's network drops | Its sessions end | The relay releases them on the node and lowers capacity at once. The agent reconnects, to the same relay or another. Usage closes at the last moment the server was seen. |
| A relay crashes | Its sessions end. Until its registration expires (the node's `HeartbeatTTL`, 30 s by default) the node still sends it new sessions. If it restarts at the same address in that time, those sessions are served but go unlogged: the node refuses its bootstrap secret while it still holds the old registration, so the relay cannot follow the o2r channel until the registration expires (measured: 30 s) | A clean shutdown unregisters first and has no gap. Its servers reconnect to another relay. After the registration expires the relay registers again under the same app ids. `lfm-3d3` keeps the relay's credential across restarts, closing the gap. |
| Fleet control is down | No config changes, no new credentials, no tests | Relays serve from their cached config; usage waits in their outboxes. |
| The pool is down | Sign-ups, trust decisions and payouts pause | Serving is unaffected; the ledger catches up from its cursors. |
| The node restarts | Every session ends; the node keeps them in memory | The node refuses the relays' heartbeat secrets (401); each relay registers again with the bootstrap secret under the same app ids and closes open usage. |
| A usage record or redemption arrives twice | Nothing | The ledger keeps one copy per id. |
| `reserved` arrives after the first request, or never | Nothing for the customer | The relay binds on the first request and reconciles against the node's session list. |
| A node upgrade changes its payments database | The redemption reader stops, so the pot stops growing | The reader refuses migrations it does not know and alerts; the contract test against the new version runs before the upgrade. |
| The node is unreachable | Relays cannot register or heartbeat | A relay retries every 2 s and serves sessions already open. |

## Observability

Every service emits:

- **Logs** with `log/slog` as JSON, with fixed field names: `component`,
  `event`, `outcome`, and the ids that apply (`server_id`, `deployment_id`,
  `session_id`, `relay_id`). Never secrets, credentials, request bodies or raw
  URLs with tokens.
- **Metrics** for Prometheus, with bounded labels (never a session or request id).
- **Traces** with OpenTelemetry, propagated from the node's request into the
  relay and across the tunnel.

`make up` boots a local stack per worktree, so an agent can check its own change
against real logs (VictoriaLogs), metrics (VictoriaMetrics) and traces (Jaeger,
fed over OTLP). Every service the stack gains must send all three there; see
[the local stack](../dev/README.md).

## Limits

The node's limits apply per node: 256 runners, 128 apps per runner, 512 apps,
10,000 concurrent sessions. The [scaling stages](design-docs/fleet-manager.md#scaling)
say when to add relays and nodes. Targets for latency and throughput are set
from the load tests (roadmap step 8), not before.
