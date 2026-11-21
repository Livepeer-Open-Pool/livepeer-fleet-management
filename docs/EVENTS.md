# Events to alert on

Every service of ours logs JSON, one event a line, with an `event` field
([Reliability](RELIABILITY.md#observability)). This lists every event a
service logs as a warning or an error: what it means, and what to do.
`make docs` holds it to the code both ways: a warning or an error the code
logs has a row here, and a row here names an event the code still logs.

Events logged for information, such as `registered` or `session_reserved`,
are not listed. [Reliability](RELIABILITY.md#failures) says how each part
fails as a whole; this is the list to build alerts from.

**Alert** marks what wants a person: money or usage at risk, or something
that does not mend itself. The rest mend themselves or name one request,
and are worth a look when they repeat.

## Every service

| Event | Level | Means | Do |
| --- | --- | --- | --- |
| `request_failed` | error | A request to the service's API failed inside it: its database, or a bug. The caller saw a 500. | **Alert.** Read the `error` field; check the database's disk. |
| `client_error` | warn | A web app reported an error of its own: the console to fleet control, a site to the pool. | Read `app`, `page`, `message` and `stack`; it is a defect in the app. |
| `client_errors_limited` | warn | More than thirty error reports came in a minute; the rest are dropped. | A page failing in a loop, or someone writing to the log. Look at the reports before it. |
| `traces_unsent` | warn | The collector the config names is not taking traces. Up to 2,048 spans wait. | Check the collector. The service is unaffected; `traces_sent_again` follows. |

## The relay

| Event | Level | Means | Do |
| --- | --- | --- | --- |
| `heartbeat_failed` | warn | The relay could not heartbeat with the node. It serves the sessions it has and tries again every 2 s. | **Alert** if it repeats past 30 s: the node drops the registration then. A 404 `route not found` means `node_url` is not the node's `RunnerServiceURL`. |
| `sessions_ended_by_node` | warn | The node no longer knows this relay: it restarted. The relay ends the usage of the sessions it had and registers again. | Expected at a node restart. |
| `sessions_reconciled` | warn | The node no longer lists sessions whose `released` never reached the relay; they end now. | Nothing, unless it is constant: then the o2r channel is losing events under load. |
| `o2r_ended` | warn | The relay's reading of the node's session events ended; it follows them again on its next heartbeat, and reconciles what it missed. | Nothing, unless it repeats with `heartbeat_failed`. |
| `unregister_failed` | warn | A stopping relay could not unregister; the node drops it when its heartbeat expires. | Nothing. |
| `credential_not_saved` | warn | The relay could not keep its runner credential. A restart will wait up to 30 s for the node to forget it. | Check `state_dir` is writable. |
| `credential_unreadable` | warn | The kept runner credential could not be read; the relay registers afresh. | Check `state_dir`. |
| `catalog_failed` | warn | Fleet control did not give the relay its catalog; it serves the one it holds. | **Alert** if it lasts: changes of price and rotation are not reaching the relay. |
| `catalog_not_kept` | warn | The relay could not keep the catalog on disk; a restart while fleet control is down would serve nothing. | Check `state_dir`. |
| `catalog_unreadable` | warn | The kept catalog could not be read at start; the relay waits for fleet control. | Check `state_dir`. |
| `status_unreported` | warn | Fleet control did not take the relay's status. Rollouts, retirements and agents' moves wait for it. | **Alert** if it lasts. |
| `test_results_unreported` | warn | Fleet control did not take test results; up to 1,000 wait in memory. | Passes with `status_unreported`. |
| `test_results_dropped` | warn | More than 1,000 results waited; the oldest are gone. | Fleet control has been unreachable for a long time. |
| `desired_state_undelivered` | warn | A server's agent did not take its desired state; sent again every 5 s. | If it repeats for one server, read that agent's log for `desired_state_refused`. |
| `usage_undelivered` | warn | Fleet control did not take usage; it waits in the relay's outbox. | **Alert** if it lasts: members are not credited until it arrives. |
| `usage_unkept` | error | The relay could not write usage to its outbox. | **Alert.** Usage is being lost; check `state_dir`'s disk. |
| `usage_unread` | error | The relay could not read its outbox. | **Alert.** As above. |
| `usage_uncleared` | error | Delivered usage could not be removed from the outbox; it is sent again, and fleet control keeps one copy. | Check `state_dir`. |
| `meter_checkpoint_unkept` | error | The meter's checkpoint could not be written. A relay that stops now loses its open sessions' usage. | **Alert.** Check `state_dir`'s disk. |
| `usage_unrecovered` | error | At start, the relay could not book the usage it held when it stopped. | **Alert.** That usage is lost unless the checkpoint can be read by hand. |
| `usage_drift` | warn | What the relay metered for a deployment parted from what the node charged, beyond what is expected. | **Alert.** `node` above `relay`: usage was lost. `relay` above `node`: work the node did not charge for. |
| `usage_unreconciled` | warn | The relay cannot read the node's metrics, so it checks nothing. | Check `node_metrics_url`; `usage_reconciled_again` follows. |
| `session_unplaced` | warn | The node sent a session for a deployment with no free instance; the customer got a 503 and the relay stops the session. | Frequent means capacity is advertised that is not there: look for servers dropping. |
| `session_stop_failed` | warn | The node did not stop a session the relay dropped; the customer may go on paying until it expires. | Check the node. |
| `session_not_stopped` | warn | A dropped session cannot be stopped, since its token never reached the relay. | Nothing can be done; the customer stops it. |
| `session_ended_request` | warn | A request came for a session the relay ended when it restarted; answered 410. | Expected for a while after a relay restart. |
| `session_event_retrying` | warn | An app did not take a session event; it is sent again. | Nothing; `session_event_delivered` follows. |
| `session_event_undelivered` | warn | The relay stopped sending an event: see `reason` (`refused`, `server_gone`, `gave_up`, `too_many_waiting`). | `refused` is the app's defect. `gave_up`: the app was down ten minutes. |
| `proxy_failed` | warn | A server did not answer a request sent over its tunnel; the customer got a 502. | One is noise; many for one server mean its app or its network. |
| `passthrough_failed` | warn | The relay could not reach the node's TLS proxy for a server's fallback connection. | Check `node_tls_address`. |
| `passthrough_refused` | warn | An agent asked the relay to connect it somewhere other than the node; refused. | Should not happen with our agent: look at which server. |
| `tunnel_refused` | warn | A tunnel was refused: an unknown or replaced credential. Logged by the relay and by the agent. | A server whose credential was replaced, or a retired one still running. |
| `tunnel_failed` | warn | A tunnel could not be set up. Logged by the relay and by the agent. | See the agent's section. |

## The agent

| Event | Level | Means | Do |
| --- | --- | --- | --- |
| `tunnel_ended` | warn | The tunnel to the relay ended; the agent dials again, with growing waits. | Expected at a relay restart; otherwise the server's network. |
| `desired_state_refused` | warn | The agent refused a desired state: a bad signature, another server's, or a file outside what an agent runs. | **Alert.** Fleet control's signing key changed, or something is wrong upstream. |
| `desired_state_unkept` | error | The agent could not keep an accepted state on disk. | Check the agent's volume. |
| `desired_state_unloaded` | warn | The state kept from before does not hold; the agent waits for a new one. | Nothing: the relay sends one on connect. |
| `desired_state_unapplied` | warn | Docker refused the state: an image that will not pull, a full disk. Tried again every 30 s. | Read `error`; the server keeps running what it ran. |
| `app_failed` | warn | An app did not answer a request; the customer got a 502. | The app on that server. |
| `fallback_failed` | warn | An app's connection to the node could not be carried through the tunnel. | The tunnel is down, or the relay has no `node_tls_address`. |
| `agent_upgrade_failed` | warn | The agent could not move to the image its state names; see `step` (`pull`, `start`, `settle`). It goes on as it is and tries again in five minutes. | `pull`: the image is not where the server can reach it. Fleet control gives up after fifteen minutes and tries again in an hour. |
| `agent_not_removed` | warn | An old agent, replaced, could not remove its own container. | Remove the container named `<name>-old` on that server by hand. |

## Fleet control

| Event | Level | Means | Do |
| --- | --- | --- | --- |
| `rollout_failed` | error | A pass of the rollouts failed, on the database. | **Alert** if it repeats: no instance moves to a new spec. |
| `rollout_give_up` | warn | A rollout put an instance it held back on the spec it runs, since its sessions did not finish in time (15 minutes; 12 hours for a persistent deployment), and holds it again in an hour. `why` says what it waited on: the sessions its relay still reports on the instance, or the revision the relay has reported since the hold. | Repeating for one instance: read `why`. One that does not empty with no customer on it is a relay counting sessions that ended (`lfm-qdj`). |
| `rollout_slow` | warn | An instance a rollout holds has not emptied in 15 minutes, and its deployment is persistent, whose sessions may be live streams of hours: the rollout waits for it up to 12 hours, and says this once a hold. `why` as for `rollout_give_up`. | Expected when a long stream is on the instance. Look if no customer is on it. |
| `agent_moves_failed` | error | A pass of the agents' moves failed, on the database. | **Alert** if it repeats: no agent is upgraded. |
| `agent_move_give_up` | warn | Fleet control stopped moving a server's agent, put the server back to work, and tries again in an hour. `why` says what it waited on: an agent told its image that did not come back with it within 15 minutes, or a server held for the move that was not found empty in time (15 minutes; 12 hours for one that runs a persistent deployment), with the sessions its relay still reports on it, or the revision the relay has reported. | Repeating for one server: read `why`. A server that does not empty with no customer on it is a relay counting sessions that ended (`lfm-42n`). |
| `agent_move_slow` | warn | A server held for its agent's move has not emptied in 15 minutes, and runs a persistent deployment, whose sessions may be live streams of hours: fleet control waits for it up to 12 hours, and says this once a hold. `why` as for `agent_move_give_up`. | Expected when a long stream is on the server. Look if no customer is on it: a relay counting a session that ended keeps the server out of rotation until the 12 hours are up. |
| `retirements_failed` | error | Finishing retirements failed. | Retiring servers stay; check the database. |
| `leaving_failed` | error | Removing instances taken off their servers failed. | As above. |

## The pool

| Event | Level | Means | Do |
| --- | --- | --- | --- |
| `usage_read_failed` | warn | The ledger could not read fleet control's usage log; it reads again from its cursor. | **Alert** if it lasts: nothing is booked meanwhile. |
| `window_close_failed` | error | A week could not be closed into its batch. | **Alert.** No payout is made for it until it closes; it is tried again each pass. |
| `payout_not_made` | error | A closed week's batch could not be read to make its payout. | **Alert.** Tried again every 10 s. |
| `settings_unread` | error | Whether batches need approval could not be read; the payout waits for the operator's approval. | Approve it by hand; check the database. |
| `payouts_store_failed` | error | The payouts' database failed. | **Alert.** |
| `people_store_failed` | error | The members' database failed. | **Alert.** |
| `settings_store_failed` | error | The settings' database failed. | **Alert.** |
| `payout_wallet_missing` | warn | The config names no payout wallet: payouts are approved and not sent. | Give the pool its `payouts` section, unless that is meant. |
| `payout_wallet_short` | warn | The wallet cannot cover the next payment. | **Alert.** Send the wallet what the payout says is missing. |
| `payout_chain_refused` | error | The chain's node answers for another chain; nothing is sent. | **Alert.** Check the RPC address and `chain_id`. |
| `payment_waiting` | warn | A payment did not move this pass: the chain's node did not answer. | Passes by itself; alert if it lasts. |
| `payment_not_broadcast` | warn | A stored transaction was not broadcast; it is sent again next pass. | As above. |
| `payment_receipt_late` | warn | A payment's nonce is spent and no receipt shows yet. | Passes when the node has indexed it. |
| `payment_replaced` | warn | A transaction waited past `replace_after` and was replaced with a higher fee. | Nothing: whichever is mined pays once. |
| `payment_failed` | error | A payment reverted, or was refused before it was signed. | **Alert.** Retry it: `openpool retry <monday>`. |
| `payout_notice_not_sent` | warn | The mail telling the operator of a payout could not be sent. | Check mail; the payout is listed in the API. |
| `operator_code_not_sent` | error | The operator's sign-in code could not be mailed. | **Alert.** The operator cannot sign in to the sites; the API token still works. |
| `operator_code_failed` | error | A sign-in code could not be made. | Should not happen; read `error`. |
| `nonce_failed` | error | A sign-in nonce could not be made. | As above. |
| `sign_in_failed` | error | A sign-in failed inside the pool. | As above. |
| `mail_not_set_up` | warn | The config has no `mail` section, so nothing was sent. | Set mail up, unless that is meant. |
| `clock_offset` | warn | The pool's clock runs ahead of the real one. | **Alert** anywhere but a test stack: it is refused on a real chain. |
| `approval_unchecked` | warn | Fleet control did not answer an approval's check; the approval was refused. | The operator approves again. |
| `member_server_waiting` | warn | Fleet control did not take a member's server; tried again every 30 s. | Alert if it lasts. |
| `member_server_refused` | error | Fleet control refused a member's server. | **Alert.** Read the reason; the member has no server until it is fixed. |
| `member_standing_waiting` | warn | Fleet control did not apply a ban or an unban yet; tried again every 30 s. | Alert if it lasts: a banned member's servers still serve. |
| `deployments_unchecked` | warn | Fleet control did not answer when a server's deployments were changed. | The operator tries again. |
| `deployments_not_set` | warn | Fleet control did not change what a member's server runs. | The operator tries again. |
| `credential_not_issued` | warn | Fleet control did not issue a member's credential. | The member asks again. |
| `server_not_retired` | warn | Fleet control did not retire a member's server. | The operator or member tries again. |
| `fleet_call_failed` | warn | Fleet control did not answer a call the admin site made through the pool. | The operator tries again. |
| `member_server_lookup_failed` | error | The pool could not tell whether a server is a member's; the call was refused. | Check the database. |
| `audit_failed` | error | A forwarded fleet call succeeded and its audit entry could not be written. | **Alert.** The change was made without its entry: note it by hand. |
| `public_fleet_unavailable` | warn | Fleet control did not answer for the public site's deployments. | Passes with fleet control. |
| `public_failed` | error | A public answer failed inside the pool. | Check the database. |

## The redemption reader

| Event | Level | Means | Do |
| --- | --- | --- | --- |
| `untested_migrations` | error | The node's payments database has a layout the reader was not tested against. The reader stops. | **Alert.** The pot stops growing. Move the pool to a release tested with this node. |
| `read_failed` | warn | The reader could not read the node's payments database this pass. | Alert if it lasts; before a node that charges has made its database, it is expected. |
| `redemptions_undelivered` | warn | The pool did not take what the reader read; it waits. | Passes with the pool. |
| `redemption_refused` | error | A settled ticket does not hold to the contract and was set aside. | **Alert.** That ticket is not in the pot; read `sig` and `error`. |
