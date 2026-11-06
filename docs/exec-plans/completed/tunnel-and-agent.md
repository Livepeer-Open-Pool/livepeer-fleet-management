# Tunnel and agent

Epic: `lfm-6kd`. Roadmap step 2.

## Purpose

When this is done, a customer's single-shot request reaches an app on a GPU
server that opens no ports and has no DNS name. The server's fleet agent dials
its relay; the relay forwards the node's request over that connection. It works
over TCP 443 first, then over QUIC with TCP 443 as the fallback.

## Context

- [The Fleet Manager design](../../design-docs/fleet-manager.md): the relay's
  tunnel endpoint and runner endpoint, the agent, and how sessions bind to
  servers (the hot path).
- [Media path](../../design-docs/media-path.md#tunnel-transport): why QUIC is
  preferred and why TCP 443 must always work.
- [Carry-over](../../design-docs/carry-over.md): the go-livepeer pool's
  `ai/runner/tunnelconn` ports as the TCP 443 transport. Its `tunnelclient`
  does not: it registered with the forked orchestrator, which no server does
  here. Its reconnect loop is the model for the agent's.
- Step 1 left a relay that reaches its apps directly (`app_url`). This epic puts
  a tunnel and a server between them.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| The tunnel transport over TCP 443, as a provider | `lfm-6kd.1` | — |
| The relay's tunnel endpoint and session routing | `lfm-6kd.2` | `lfm-6kd.1` |
| The fleet agent skeleton | `lfm-6kd.3` | `lfm-6kd.1` |
| Contract test: an app reachable only through the tunnel | `lfm-6kd.4` | `lfm-6kd.2`, `lfm-6kd.3` |
| QUIC with TCP 443 fallback | `lfm-6kd.5` | `lfm-6kd.4` |
| Release unservable sessions with the node's stop callback | `lfm-6kd.6` | `lfm-6kd.2` |

## Decision log

- **2026-11-06. The tunnel is a provider** (`fleet/internal/providers/tunnel`).
  The relay and the agent are separate domains, and across domains only `types`
  may be imported; a transport both use is a cross-cutting concern.
- **2026-11-06. The provider hides yamux behind `Session`**: accept a stream,
  open a stream, and know when the tunnel ended. QUIC streams fit the same
  shape, so adding QUIC changes the provider, not the relay or the agent.
- **2026-11-06. Our own subprotocol name, `lfm-tunnel/1`.** The fork's
  `livepeer-runner-tunnel/1` named a protocol between runners and a patched
  orchestrator; this one is between agents and relays, and neither side
  interoperates with the fork.
- **2026-11-06. The relay opens streams; the agent serves them**, as in the
  fork: each forwarded request is one stream, and the agent answers it as HTTP.
- **2026-11-06. Until fleet control exists (step 4), a relay's config lists its
  servers**: each server's id, a hash of its credential, and the deployments it
  serves. The agent's config names the local app of each deployment.

- **2026-11-06. The tunnel endpoint has its own listener** (`tunnel_listen`):
  servers dial it from the internet, while the runner endpoint faces only the
  node. A server presents its credential as a bearer token; the relay keeps
  only its SHA-256.
- **2026-11-06. The relay forwards the node's path unchanged**
  (`/d/<deployment>/...`), so one agent can serve several deployments and tell
  them apart.
- **2026-11-06. A deployment with no connected server stays registered as
  `unavailable` with capacity 1**, the least the node takes, so its app id and
  discovery URL never change.
- **2026-11-06. `app_url` stays, optional, until the contract test runs through
  an agent** (`lfm-6kd.4`), which removes it.

- **2026-11-06. The agent retries a refused credential**, at the backoff's
  cap, and logs the relay's reason: the fix is usually on the relay's side,
  and an agent that gave up would need someone on the server to restart it.
  Backoff doubles from 1 s to 30 s and starts over after a tunnel that lasted a
  minute, as the fork's tunnel client did.
- **2026-11-06. The agent strips the relay's `/d/<deployment>` prefix** and
  passes the rest of the path to the deployment's app, as the relay did for
  apps it reached directly.

- **2026-11-06. `app_url` is gone** (`lfm-6kd.4`): every deployment is served
  by servers through tunnels, and a config that names one is refused.
- **2026-11-06. The local stack gives each worktree a server credential**
  (`tools/devenv`), and the relay's config moved inline into
  `dev/compose.yaml`, so Compose can fill in the credential's hash.

- **2026-11-06. A session no server can serve is stopped on the node**
  (`lfm-6kd.6`) with the runner stop callback and the session's own token: when
  its server's tunnel ends or is replaced, and when no server can take it. The
  fleet reports each such session once, outside its lock, and the relay calls
  the node on a goroutine of its own, so neither the request path nor the
  fleet waits on the node.

- **2026-11-06. QUIC's handshake is ours, and small** (`lfm-6kd.5`): ALPN
  `lfm-tunnel/1`, then the agent's credential on the first stream and the
  relay's `OK` or `REFUSED <status> <reason>`. After that QUIC streams fill the
  same `Session` as yamux ones. quic-go v0.64.1, the newest release at least
  two weeks old.
- **2026-11-06. The relay's stateless reset key comes from its TLS key**, so it
  is the same after a restart and the restarted relay can reset its earlier
  self's tunnels.
- **2026-11-06. QUIC keeps alive every 5 s and gives up after 15 s**, against
  10 s and 30 s on TCP, because nothing like a TCP reset tells a QUIC agent its
  relay died.

## Surprises

- **2026-11-06.** The design said the registrar advertises *free* slots. The
  node counts sessions in use itself, so advertising free slots would count
  them twice; the relay advertises total capacity, and the design now says so.

- **2026-11-06.** Docker 29 gives a restarted container a new random MAC
  address on the same IP. A QUIC agent's packets kept going to the old one
  until its ARP entry expired, and the restarted relay's stateless resets did
  not reach young tunnels reliably even with the MAC pinned, so the contract
  test waits out QUIC's idle timeout (17 to 21 s measured). TCP never noticed:
  the dying relay's kernel resets its connections. Hence QUIC's shorter
  timeouts above.
- **2026-11-06.** quic-go warns on standard error when Linux will not give it
  the UDP buffers it wants; `docs/RELIABILITY.md` says how to raise them.

## Outcome

Closed 2026-11-06, with roadmap step 2 done: a single-shot request reaches an
app on a server that opens no ports and has no DNS name, over QUIC or, where
UDP fails, a WebSocket on TCP 443. Six pull requests (#7 to #12):

- **The tunnel** is a provider with one `Session` shape for both transports,
  ported from the go-livepeer pool for TCP and built on quic-go for QUIC.
- **The relay** accepts servers' tunnels by credential hash, binds each
  session to the server with the fewest sessions, advertises only the capacity
  of connected servers, forwards with payment headers removed, and releases on
  the node every session no server can serve.
- **The fleet agent** keeps one tunnel open, QUIC first, and passes the relay's
  requests to the apps its config names.
- **The contract test** runs all of it against the pinned node, with the app on
  a network only the agent reaches: QUIC and the TCP fallback, an agent
  leaving, a persistent session released when its server leaves, and a relay
  killed and restarted.

What it changed elsewhere: the design now says the relay advertises total
capacity, not free slots; a relay reaches apps only through servers
(`app_url` is gone); QUIC uses shorter timeouts than TCP, because a QUIC
agent learns of a relay's crash only from a stateless reset or the idle
timeout.

Open threads: stateless resets did not reliably reach young tunnels under
Docker (see Surprises); the agent's apps come from its config, and the
relay's servers from its own, until fleet control sends them (roadmap step 4).
