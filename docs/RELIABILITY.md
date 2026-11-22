# Reliability

How each part fails, what it takes down with it, and how it recovers. The design
behind this is in [the Fleet Manager design](design-docs/fleet-manager.md).

## Failures

| Failure | What breaks | Recovery |
| --- | --- | --- |
| A server's network drops | Its sessions end; until its relay notices, new sessions sent to it fail | The relay notices when the tunnel goes quiet, at QUIC's 15 s idle timeout or TCP's 30 s (measured in the contract test on QUIC: 20 s from the cut to the node releasing the session), then releases its sessions on the node and lowers capacity at once. A server stopped cleanly closes its tunnel, and is noticed at once. The agent reconnects to its relay's address. Usage closes when the node releases the session, so it includes the seconds the tunnel was silent. |
| A server's QUIC handshake takes longer than its agent waits, 5 s, on a loaded or lossy host | The server serves over TCP, which carries far less under loss | The agent tries QUIC again every `quic_retry_every`, 10 minutes, while no request and no stream to the node runs on its tunnel, and moves to it if it opens. The relay takes the move only while no session is bound to the server's tunnel, which a new tunnel would drop, and answers 409 otherwise (`tunnel_move_refused`); the agent answers what still runs on the old tunnel before it closes it. A server always busy for longer stays on TCP until its tunnel ends (`lfm-47y`) |
| A relay crashes | Its sessions end. It forgets which server held each one, while the node goes on holding them. The relay keeps its meter's checkpoint in its state directory every second, and once it starts again books the sessions it had open, each ended at the last checkpoint (`usage_recovered`), and the single-shot requests it had counted. It then releases each of those sessions on the node, so the customer stops paying (`session_stopped`), and answers 410 to a request for one that still comes (`session_ended_request`); a session whose token it never had cannot be released (`session_not_stopped`), and stays refused until the customer stops it. Until its registration expires (the node's `HeartbeatTTL`, 30 s by default) the node still sends it new sessions | A clean shutdown unregisters first. Its servers reconnect to it once it is back: an agent on TCP notices the crash at once; one on QUIC at the restarted relay's stateless reset, or within the 15 s idle timeout (measured in the contract test: 17 to 21 s from crash to serving again). A relay restarted at the same address re-attaches to its registration on its first heartbeat (measured: under 2 s), using the runner credential it keeps in its state directory. Without that file, the node refuses the bootstrap secret until the old registration expires, and sessions it sends meanwhile are served, and metered from their first request. |
| Fleet control is down | No config changes, no new credentials, no changes of rotation; retiring servers, and instances taken off their servers, wait to be removed. Agents keep the desired state they accepted, which they also keep across restarts | Relays serve the catalog they hold, and a relay restarted meanwhile serves the one kept in its state directory; they ask again with growing waits (1 s to 30 s). Relays keep testing; up to 1,000 results wait in each relay's memory, the oldest dropped first, and are reported once fleet control is back. Usage waits in their outboxes. |
| The pool is down | Sign-ups, trust decisions and payouts pause | Serving is unaffected; the ledger catches up from its cursors. The redemption reader keeps what it read and delivers it once the pool answers; a reader restarted meanwhile reads every settled ticket again, and the pool keeps one per ticket. |
| The node restarts | Every session ends; the node keeps them in memory | Stopped, the node releases its sessions as it goes, and relays close their usage as for any release. Either way, it then refuses the relays' heartbeat secrets (401), and each relay registers again with the bootstrap secret under the same app ids. A node that crashed releases nothing: the relay ends the usage of the sessions it still had open when the node refuses it (`sessions_ended_by_node`), freeing their servers' places. |
| Mail is down, or not set up | The operator cannot sign in to the pool, and is not told of new applications, requests for servers or payouts that wait; members can sign in and apply | The failure is logged (`operator_code_not_sent`, `application_notice_not_sent`, `request_notice_not_sent`, `payout_notice_not_sent`, `mail_not_set_up`); asking again once mail works, a minute or more after the last try, sends a code. Applications are kept whether or not the mail went, and the operator lists them through the API. |
| Fleet control does not answer a ban or an unban | Nothing in the pool: the member's standing changes at once, and their session is refused or let in accordingly | The holds and new credentials, or the release, are applied on the pool's next pass, every 30 s (`member_standing_waiting` until then); the member shows `standing_applied: false` meanwhile. |
| Fleet control does not answer the admin site's fleet pages | Those pages (502) | The operator tries again; the pool's own pages are unaffected. |
| Fleet control does not answer when a member's server is retired | Retiring it (503) | Nothing changes in the pool; the operator or member tries again. |
| Fleet control does not answer the public deployments | `/v1/public/deployments` (503) | The public site says so; the pool's other public answers are unaffected. |
| Fleet control does not answer a member | Members' server pages and new credentials (503); nothing else a member does | The member tries again. Requests for more servers are still taken, and wait for the operator. |
| Fleet control does not answer an approval | The approval: the pool checks its deployments with fleet control first, and refuses it (503), changing nothing | The operator approves again once fleet control answers. If it stops answering after the check, the member is made and their servers stay registering until the pool's next pass, every 30 s, registers them (`member_server_waiting` until then). A server fleet control has already as the member's counts as registered, so a lost answer registers nothing twice; one it refuses stays refused, with its reason (`member_server_refused`). |
| The pool restarts | Nonces and the operator's code, kept in memory, are lost; sessions are not | Whoever was signing in signs in again. |
| The ledger cannot be read when a payout is due | That week's payout waits | The pool's next pass, every 10 s, makes it, and each one after it, in order (`payout_not_made` until then). A payout is made once per week; the database refuses a second. If whether batches need approval cannot be read, the payout waits for the operator's approval, without the mail that says so (`settings_unread`). |
| The pool stops while paying | Nothing paid twice | Each payment's transaction is kept before it is broadcast; after a restart the kept one is sent again, never signed anew. A payment already mined is found by its receipt. |
| The payout chain's node does not answer, or answers for another chain | Payments wait | Each pass, every 10 s, tries again (`payment_waiting`, `payout_chain_refused`); nothing is sent through a node on another chain. |
| A payment's transaction is not mined | That payment, and those after it, wait | After `replace_after` (5 minutes) it is replaced at its own nonce with a higher fee (`payment_replaced`); whichever is mined pays it, once. |
| The chain's receipt index lags, or the node is still indexing after it starts | The payment waits | A payment whose nonce is spent with no receipt to show stays sending (`payment_receipt_late`) until the receipt shows; it is never failed, so it cannot be paid again. A node that answers "transaction indexing is in progress" counts as showing no receipt yet, so a transaction it lost is still sent again. |
| The payout wallet cannot cover the next payment | Payments stop | The payout says how much to add; sending resumes on the first pass after the wallet is funded. |
| A payment's transaction is mined and reverts, or the transfer is refused before it is signed | That payment fails (`payment_failed`); the payments after it go on | Nothing signed for it can pay, so the operator puts it back in line: `openpool retry <monday>`, or Retry on the payout's page. |
| The audit log cannot be written | The operator action it would record: the change rolls back with it, and the operator sees 500 | The operator tries again; nothing in the pool was changed without its entry. A fleet call the pool forwards is the exception: fleet control has already made the change, the operator sees it succeed, and the pool logs `audit_failed`. |
| Fleet control's disk is slow, or many write to it at once: relays' reports, usage, tests, the operator | Writes take longer; none fails for want of the lock | Fleet control writes through one connection, so writers take their turns, each for as long as its request allows, and reads go on meanwhile. SQLite's own wait for the lock is not fair: with a connection per writer, some waited out its 5 s and failed while others came and went, which once kept a leaving instance on its server for 25 s (`lfm-968`). Measured on a disk other work kept busy (load average over 250), 20 writers at once for 20 s: through one connection, 18,000 writes, none failed, the slowest 250 ms; with a connection each, 47 failed after 5 s |
| Fleet control's audit log cannot be written | The operator's change it would record: it rolls back with its entry, and the operator sees 500 | The operator tries again; nothing an operator changed in fleet control is without its entry. |
| The pool's disk is slow, or many write to it at once: the ledger's booking, the redemption reader's deliveries, payouts, members, the operator | Writes take longer; none fails for want of the lock | The ledger, payouts, people and settings stores and the audit log keep their tables in one SQLite file, which the pool opens once and all of them write through one connection, so writers take their turns, each for as long as its request allows, and reads go on meanwhile. Each had a pool of connections of its own before, and SQLite's wait for the lock, which is not fair, failed some writers after its 5 s while others came and went (`lfm-0rj`). Measured at a load average of 13 to 22, 20 writers through five handles on the file for 20 s: 61 of 21,576 writes failed after 5 s, and 38 of 14,712; through one connection, 11,515 and 10,126 writes, none failed, the slowest 382 ms |
| A usage record or redemption arrives twice | Nothing | The ledger keeps one copy per id. |
| The pool stops while a window closes, or two pools close it at once | Nothing | A window closes in one transaction, after the one before it, and only once; one that did not commit closes when the pool is back, and a pool down for weeks closes each window it missed, in order. |
| Another process holds the pool's database past SQLite's 5 s wait while a window closes, such as a second pool that shares it | That close fails (`window_close_failed`) | The close is one transaction, so none of it is kept; the pool tries it again at its next pass, and records booked meanwhile are in its batch or in the next window, never in neither. Within one pool, booking only makes the close wait its turn |
| An o2r event is lost: the node's trickle channel holds its four newest events, and a relay further behind than that, after a burst, reads those and has lost the older ones; so `reserved` comes after the first request or never, and `released` never | Nothing for the customer | The relay binds, and starts metering, on the first request. Each heartbeat's answer lists the node's live sessions, and the relay ends those it no longer lists, freeing their places and closing their usage (`sessions_reconciled`), within a heartbeat (5 s). Events for a session that ended are ignored for ten minutes. |
| An app does not take a session event: it is starting again, or slow | That app hears of the session late | The relay sends the event again after a second, then at waits that double up to half a minute (`session_event_retrying`, then `session_event_delivered`), the session's later events behind it. After ten minutes, when the app refuses the event with a 4xx, when the session's tunnel is gone, or with 10,000 events already waiting, it stops (`session_event_undelivered`, with the reason). The session itself is unaffected: the node's release ends it whatever the app hears. A relay that stops takes the events it held with it. |
| A node upgrade changes its payments database | The redemption reader stops, so the pot stops growing | The reader refuses migrations it does not know and alerts; the contract test against the new version runs before the upgrade. |
| Docker refuses a desired state (an image that will not pull, a full disk) | The server keeps running what it ran; its new apps do not start, so their instances fail their tests and stay out of rotation | The agent applies the state again every 30 s, logging why Docker refused it; a restarted agent applies the state it kept. Relays test an instance not in rotation every 30 s, so it enters rotation soon after its app starts |
| The image a desired state names for the agent cannot be pulled, or does not stay up | Nothing: the server's apps run throughout, and its tunnel is down only while the new agent is tried, twenty seconds at most | The old agent keeps its place, or takes it back from a new one that stopped within twenty seconds, and logs `agent_upgrade_failed` with the step (`pull`, `start` or `settle`); it tries again every five minutes. A new agent that stops later is Docker's to start again, as any agent is. An old agent set aside and started again by a reboot removes itself (`agent_superseded`). |
| An agent told its new image does not come back with it | Its server stays out of rotation, up to fifteen minutes | Fleet control then puts the server's instances back on probation, for their tests to return them, leaves the agent as it is (`agent_move_give_up`), moves on to the next, and tries this one again an hour later. `fleet agents` shows it as behind. |
| A server held for its agent's move does not empty: its sessions are long, or its relay goes on counting one that ended | Its instances take no new sessions, up to fifteen minutes; up to twelve hours for a server that runs a persistent deployment, whose sessions may be live streams, which fleet control says after fifteen minutes (`agent_move_slow`) | Fleet control then puts them back in rotation, logs `agent_move_give_up` with the sessions the relay still reports, and tries again an hour later: a server always busy for longer is never moved, and `fleet agents` shows it as behind. Its sessions are never cut |
| A server does not come back from a rollout (its new app fails its test, or never starts) | That instance stays out of rotation; the deployment keeps the instances not yet moved | After 15 minutes the rollout moves on to the next instance, and stops before the last one serving: a spec that fails its test leaves the deployment served on the old one. The stuck instances stay out until their test passes, and `fleet rollouts` and the console's deployments page show each as on the spec and out of rotation, and the last as waiting. Fix the spec and put the deployment again. Holding an instance keeps a rollout off it |
| An instance held for a rollout does not empty: its sessions are long, or its relay goes on counting one that ended | It takes no new sessions, up to fifteen minutes; up to twelve hours for a persistent deployment's, whose sessions may be live streams, which fleet control says after fifteen minutes (`rollout_slow`) | Fleet control then puts it back on the spec it runs, on probation for its test to return it, logs `rollout_give_up` with the sessions the relay still reports, moves on to the next instance, and holds this one again an hour later. `fleet rollouts` shows it waiting. Its sessions are never cut |
| A deployment's other servers are gone during a rollout (off, or their tunnels down) | The last instance serving waits for one of them, for 15 minutes from when a relay last reported it | Then it moves, as a lone instance does: the deployment serves nothing while it does. Retire a server that is gone for good |
| The node is unreachable | Relays cannot register or heartbeat | A relay retries every 2 s (`heartbeat_failed`) and serves sessions already open. A relay reaches the node at its public address, so the proxy in front of the node being down, or lacking its certificate, is the node being unreachable. A node that refuses with 404 `route not found` is being called by a name other than its `RunnerServiceURL`'s: correct the relay's `node_url`. |
| Usage parts from what the node charged: the relay lost usage the node charged for, or metered work the node charged nothing for | Members are paid for too little or too much of the pot | A relay whose config names the node's metrics (`node_metrics_url`, for a node that charges) reconciles every minute, per priced deployment, what it metered with what the node charged its app ([below](#usage-against-what-the-node-charged)), and warns (`usage_drift`). |

## Observability

Every service of ours logs with `log/slog` as JSON, with fixed field names:
`component`, `event`, and the ids that apply (`server_id`, `deployment_id`,
`session_id`, `relay_id`). Never secrets, credentials, request bodies or raw
URLs with tokens. An operator watches the services by their events; the
failures above name them, and [Events to alert on](EVENTS.md) lists every
one a service logs as a warning or an error, with what it means and what to
do.

The fleet console reports its own errors to fleet control, and the admin,
member and public sites to their first region's pool. Each service logs a
report as `client_error`, with the app, the page, the message, the start of
the stack and the component it happened in; `client_errors_limited` says it
is dropping reports beyond thirty a minute. An error in a page was otherwise seen only
by whoever had the browser's console open.

### Metrics

Every service of ours serves metrics in Prometheus's text format, as the
node does, each on a listener of its own that its config names
(`metrics_listen`): the address a service offers anyone else never answers
`/metrics`. The install and the local stack give fleet control `:9100`, the
relay `:9101`, the pool `:9102` and the reader `:9103`, on the host's own
network. An agent serves none unless whoever runs its server sets
`FLEET_METRICS_LISTEN`: the command a credential comes with opens no
listener on a member's machine. A label is a deployment, a route, a state or
a status: never a server, a session, a member or a request.

Most are read from what the service already keeps, when it is scraped:

| Metric | Says |
| --- | --- |
| `fleet_relay_servers_connected` | Servers whose tunnels the relay holds |
| `fleet_relay_capacity{deployment}` | Sessions the relay tells the node a deployment takes |
| `fleet_relay_sessions_open{deployment}`, `fleet_relay_sessions_total{deployment}` | Sessions open now, and opened since the relay started |
| `fleet_relay_metered_seconds_total{deployment}`, `fleet_relay_metered_requests_total{deployment}` | What the relay metered since it started |
| `fleet_relay_usage_waiting_records` | Usage records kept and not yet delivered to fleet control |
| `fleet_relay_catalog_revision` | The revision of fleet control's state the relay serves |
| `fleet_relay_requests_total{route,method,code}`, `fleet_relay_request_duration_seconds{route}` | The node's requests to the relay |
| `fleet_control_servers{state}` | Servers connected, not connected and retiring |
| `fleet_control_instances{deployment,rotation}` | Instances in rotation, on probation and out |
| `fleet_control_sessions{deployment}` | Sessions relays report |
| `fleet_control_agents{state}` | Agents current, behind, draining, upgrading, unknown and not connected |
| `fleet_control_revision` | The revision every change relays serve raises |
| `fleet_control_api_requests_total{route,method,code}`, `fleet_control_api_request_duration_seconds{route}` | Control API requests |
| `fleet_agent_tunnel_open` | Whether the agent's tunnel to its relay is open: 1 or 0 |
| `fleet_agent_tunnel_opens_total{transport}` | Tunnels the agent has opened since it started |
| `fleet_agent_requests_total{route,method,code}`, `fleet_agent_request_duration_seconds{route}` | What the relay sent the agent |
| `pool_members{status}` | Members active and banned |
| `pool_applications_waiting` | Applications waiting for the operator |
| `pool_payouts{status}` | Weeks' payouts waiting, approved, paid and empty |
| `pool_payments{state}` | Payments to pay, sending, paid and failed |
| `pool_api_requests_total{route,method,code}`, `pool_api_request_duration_seconds{route}` | The pool's API requests |
| `pool_reader_redemptions_delivered_total`, `pool_reader_redemptions_refused_total` | Redemptions the pool took, and settled tickets set aside |
| `pool_reader_redemptions_waiting` | Redemptions read and not yet delivered |
| `pool_reader_read_failures_total`, `pool_reader_last_read_timestamp_seconds` | Readings of the node's payments database that failed, and when one last worked |

All also serve Go's runtime and process metrics (`go_*`, `process_*`).

Worth an alert:

- `fleet_relay_capacity` at 0 for a deployment that should serve: no
  instance of it is in rotation on a connected server.
- `fleet_relay_usage_waiting_records` rising: fleet control is not taking
  the relay's usage.
- `fleet_relay_catalog_revision` behind `fleet_control_revision` for more
  than a minute: the relay is not following fleet control.
- `fleet_control_servers{state="not_connected"}` above what you expect.
- `fleet_control_agents{state="behind"}` not falling after an upgrade.
- `rate(fleet_control_api_requests_total{code=~"5.."}[5m])` above 0.
- `pool_payments{state="failed"}` above 0: a payment waits for the operator
  to retry it. `pool_payments{state="sending"}` not falling: the chain is
  not mining them.
- `pool_payouts{status="waiting"}` above 0 for longer than you take to
  approve a week.
- `time() - pool_reader_last_read_timestamp_seconds` above a few of the
  reader's polls: the pot has stopped growing. `pool_reader_redemptions_waiting`
  rising: the pool is not taking what the reader read.

`make up` boots a local stack per worktree, so an agent can check its own change
against real logs (VictoriaLogs), and the node's metrics (VictoriaMetrics).
Jaeger waits there for traces, fed over OTLP; see
[the local stack](../dev/README.md).

### Traces

Fleet control, the relay, the agent and the pool each record a span for
every request they serve, and send their spans to the collector their
config names (`otlp_endpoint`, or `FLEET_OTLP_ENDPOINT` for an agent), over
OTLP/HTTP in its JSON encoding, which OpenTelemetry's collector and Jaeger
take. A service with no collector records nothing.

A trace travels in the W3C `traceparent` header. The pinned node starts no
trace and continues none, but passes a customer's header through. So a
trace begins at the customer's gateway, or at the relay when the customer
sent none: the relay's span is a child of the customer's, the agent's a
child of the relay's, and the app is handed the agent's place in it. The
same way, a call the admin site makes through the pool to fleet control is
one trace across both.

A span is named by the route that matched (`GET /d/{deployment}/{path...}`),
never the path, which holds ids and may hold a token, and carries the
method and the status; a 5xx marks it an error. A trace its caller does not
sample is handed on and not recorded.

Spans are sent every two seconds. A collector that is down costs the
service nothing else: up to 2,048 spans wait, the oldest going first, and
the service logs `traces_unsent` once, and `traces_sent_again` when the
collector is back.

A post to the collector has five seconds, whatever else the service does: a
service that stops lets a post on its way finish, since one cut off may
have arrived, and would be sent again. Spans a collector took and did not
answer for within the five seconds are sent again, so a collector can see a
span twice. No service waits for its last spans when it stops: those of its
last two seconds may never be sent.

### Usage against what the node charged

A relay set beside a node that charges reads the node's charges for its own
apps from the node's metrics every minute: `livepeer_payment_billed_seconds_total`
for a persistent deployment, `livepeer_payment_fixed_charges_total` for a
single-shot one, by `app_id` and `runner_id`. It sets beside each what it
metered for the deployment over the same span, from the check that began the
span, its open sessions so far included. A deployment priced at nothing is not
reconciled; the node charges nothing for it.

The node charges each paid live session every second, in whole seconds, from
when it is paid for, so it charges a little less than the relay meters: up to
two seconds a session is how it charges, not drift. It charges a single-shot
request once, as it proxies it, so only requests under way at either end of
the span may be counted on one side alone. Beyond that, the relay warns:

```json
{"level":"WARN","event":"usage_drift","deployment_id":"live","app_id":"relay-1-live",
 "unit":"seconds","node":600,"relay":60,"allowed":2,"since":"2026-11-08T10:00:00Z"}
```

`node` above `relay` is usage the relay lost; `relay` above `node` is work the
node charged nothing for. Each drift is warned of once, and the next span
begins there; so does one after the node restarts and its counts fall. A
relay that cannot read the node's metrics warns once (`usage_unreconciled`)
and checks nothing until it can again (`usage_reconciled_again`). Alert on
either warning; in the local stack with the devnet laid over it, `event:usage_drift` in VictoriaLogs.

## Limits

The node's limits apply per node: 256 runners, 512 apps per runner, 1,024 apps,
10,000 concurrent sessions. The [scaling stages](design-docs/fleet-manager.md#scaling)
say when to add relays and nodes, from what one relay carries, below.

### What one relay carries

`make load` measured the local stack on 2026-11-08, on one machine: an
Intel i5-10400 (6 cores, 12 threads), 31 GiB, rootless Docker 29.9. The node, the relay,
the agents and the fake apps all ran on it, so the relay shared the CPU with
the rest, and each figure is a floor for a relay on a machine of its own.

| Measure | What it carried |
| --- | --- |
| Single-shot requests through one relay, 1 in flight | 1,050 a second; p50 0.9 ms, p99 1.6 ms. Straight to the app: 6,700 a second, p99 0.2 ms. The node, the relay and the tunnel add under a millisecond. |
| 8 in flight | 2,800 a second; p99 6 ms. The relay used 1.4 cores and 24 MiB. |
| 32 in flight | 3,200 a second; p99 27 ms. |
| 128 in flight | 3,600 a second, the peak; p99 77 ms. The relay used 1.5 cores and 39 MiB; nothing failed. |
| Sessions held | 500 open through the relay at 3% of a core and 40 MiB; they opened at 12,000 a second. Not measured beyond 500; the scaling stages use the node's limit of 10,000. |
| Packet loss on the agent's link, 8 in flight | QUIC: 2,960, 2,890 and 2,880 a second at 0, 1 and 5% loss, p99 5.5 ms or less. TCP: 2,690, 2,230 and 410 a second, p99 216 ms at 5%. |
| Media, 64 MiB from a live app | 750 MiB a second straight to the node. 400 MiB a second through the agent's tunnel, and the relay carried every byte both ways. |

From these:

- **A relay's limit is its request rate**, about 3,600 single-shot requests a
  second here at 1.5 cores, not its sessions or its memory.
- **Media through tunnels is a relay's bandwidth.** Option C sends media
  straight to the node by default, so a relay carries requests only. Each
  server tunnelled for media, because it does not reach the node or its
  operator said so (`node_fallback_listen`), adds its media to its relay's
  bandwidth, both ways. An agent says so when it begins,
  `node_fallback_on`, and goes on until its container is made again or it
  runs no app, even if the server comes to reach the node meanwhile.
- **QUIC holds where TCP collapses.** At 5% loss QUIC lost nothing
  measurable, while TCP carried a seventh as much with a p99 40 times
  QUIC's, which is why QUIC is the default and TCP the fallback.

**Targets** for one relay, which `make load`'s first table shows against:

- p99 under 2 ms at 1 request in flight, and under 10 ms at 8;
- 2,400 single-shot requests a second at 8 in flight;
- no request refused while the deployment has capacity.

### Redemptions, one payer at a time

The pinned node redeems a payer's winning tickets one at a time: it submits
the next once the last one's transaction is mined (v1.0.7,
`redemption/worker.go`). It counts a ticket settled later, when the chain's
`finalized` block shows the redemption. On Arbitrum One a block is final
when the Ethereum block carrying its batch is: the time to post the batch,
plus about 13 minutes of Ethereum finality
([Arbitrum's docs](https://docs.arbitrum.io/how-arbitrum-works/reference/finality-and-reorgs)).
So a backlog of winning tickets from one signer drains as fast as the chain
mines its transactions, and each ticket reaches the pool's ledger, which
books settled tickets, a quarter of an hour or more after it is redeemed.
A ticket can be redeemed until two rounds after the round it was made in (a
round is 5,760 Ethereum blocks, about 19 hours). Tickets from different
signers redeem side by side.

The node redeems a ticket only if its face value is more than the
redemption's gas costs: the gas limit times the fee cap, twice the base fee
plus the tip (v1.0.7, `eth/payment.go`). A ticket worth less is tried again
until gas is cheaper or the ticket expires, and the node's log repeats
`event=redemption_transition` with `outcome=retryable`, naming no error. So
an operator sets `TicketFaceValue` well above that cost. The devnet's is
0.001 ETH for this reason: at 0.0000004 ETH, the value in the node's example
config, the pinned node redeemed nothing there.

The backlog shows in `livepeer_redemption_queue_tickets{state="eligible"}`
and the age of its oldest ticket. The node's reference suggests alerting at
an eligible ticket ten minutes old. A ticket waits there only until the one
before it from the same signer is mined, so that threshold fits Arbitrum
One. The devnet finalizes two blocks deep, so that a ticket settles there in
seconds (`dev/README.md`, the devnet).

QUIC wants larger UDP buffers than Linux gives by default; quic-go says so on
standard error at start. Raise `net.core.rmem_max` and `net.core.wmem_max` on
relays and servers (quic-go's wiki, "UDP Buffer Sizes").
