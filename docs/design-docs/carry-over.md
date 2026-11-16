# Carry-over from the go-livepeer pool

Status: accepted (2026-11-06).

The first Open Pool was built inside a fork of go-livepeer:
`github.com/Livepeer-Open-Pool/go-livepeer-openpool`, branch
`feat/open-pool-enhancements`, its `pool/` module and the node changes beside
it. This repository replaces it. Code ports **with its tests**, renamed to this
repository's language; nothing is ported without the tests that pin it.

That is the code. A region that runs the fork with real members moves its
people and its money as
[the runbook](../../deploy/MOVING-FROM-THE-FORK.md) says: the fork pays out,
and its members apply again. No data is imported.

## What moves, and where

| In the fork | Becomes | Renamed |
| --- | --- | --- |
| `pool/internal/core`: applications, members, terms | `pool/`: people, terms | — |
| `pool/internal/auth`: wallet sign-in, admin code, session tokens | `pool/`: sign-in | — |
| `pool/internal/ledger`, `pool/internal/payouts` | `pool/`: ledger and payouts, with new inputs and calendar windows | fee events → usage records |
| `pool/internal/mail` | `pool/`: mail | — |
| `pool/internal/core`: machines, assignments, credentials, catalog | `fleet/`: servers, deployments, assignments, credentials | machine → server, app → deployment, runner → instance |
| `pool/internal/compose`: compose files and signing, the allowlist | `fleet/internal/desired`, ported with its tests, without the tunnel containers: the agent holds a server's one tunnel | — |
| `pool/internal/agent` | `fleet/`: the fleet agent | — |
| `pool/internal/core`: rollouts, test specs; `pool/internal/orchestrator`: the prober | `fleet/`: deployments' rollouts and tests. The test spec and its checks are ported, with their tests, to `fleet/internal/apptest` | probe → test |
| `pool/internal/core`: promotion and suspension | `fleet/`: fleet control's rotation rules, for every server; the pool adds bans, as holds | runner state → rotation |
| `ai/runner/tunnelconn` | `fleet/internal/providers/tunnel`: the TCP 443 tunnel transport (ported, with its tests) | subprotocol `livepeer-runner-tunnel/1` → `lfm-tunnel/1` |
| `ai/runner/tunnelclient` | Not ported as code: it registered with the forked orchestrator, which servers never do here. Its reconnect loop is the model for the fleet agent's | — |
| `pool/web` (Lit, Effect) | Not ported as code. Its pages and end-to-end tests are the acceptance specs for the Gyral sites | — |

## What is dropped

- The admission webhook, the CLI-port client and the probe secret: relays
  replace all three.
- The Kafka consumer of the fork's events: the usage log and the redemption
  reader replace it.
- Every change the fork made to go-livepeer itself (`ai/runner`, `server`,
  `monitor`, `pm`): `livepeer/node` is used unchanged.
- The separate `livepeer_runner_tunnel` container: the agent opens the tunnel.

## Known defects to fix while porting

A review of the fork (2026-11-06) found these in code that ports. Each is fixed
with a regression test as its code moves, not copied:

- Windows after the first skipped the settle delay, and events booked between a
  window's reads and its close were lost ([settlement](settlement.md#windows)).
- Revoking a credential did not remove servers already connected with it.
- The admin sites resolved `config.json` relative to the page, so any nested page
  failed to load; admin emails linked to routes that did not exist.
- The admin payout page's checkboxes could show a state the server did not hold.
- A regional terms edit could be published to the wrong region.

A survey of the fork's pool for roadmap step 7 (2026-11-07) found more:

- Asking for the operator's sign-in code answered differently for the admin's
  address, so anyone could find it.
- An application's signature covered the number of machines, not the
  machines themselves.
- A ban was checked when a window closed, not when its batch was approved,
  and a banned member's session still reached the member endpoints.
- A stuck payout transaction blocked every later payment. A receipt index
  that lagged could mark a payment failed, and Retry then paid it again.
- Nothing in the database stopped two pending applications from one address,
  and an excluded batch line stayed "pending" forever.
