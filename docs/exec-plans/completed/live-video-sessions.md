# Live-video sessions

Epic: `lfm-6nx`. Roadmap step 3.

## Purpose

When this is done, a persistent session's app sends and receives media with
the node directly, over the node's public HTTPS address; a server whose
network cannot reach that address does the same through its agent's tunnel,
with TLS untouched; and an app that asks is told when the node reserves and
releases its sessions.

## Context

- [Media path](../../design-docs/media-path.md): option C, the decision this
  epic builds. Requests reach the app through the relay; callbacks and media go
  from the app to `RunnerServiceURL`, the node's public address.
- The node's [HTTP API](../../references/livepeer-node/http-api.md): runner
  callbacks (`/runner/{app_id}/session/{session_id}/channels`, `/stop`) take the
  session's token; trickle channels are `/ai/trickle/{channel}/{seq}`, published
  with POST and read with GET.
- The [live runner standard](../../references/live-runner-standard/SPEC.md):
  a live runner's session endpoint, its channels, and its idle and drain
  timeouts.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| Media straight to the node over its public HTTPS address | `lfm-6nx.1` | — |
| Fallback: the node's hostname through the agent's tunnel | `lfm-6nx.2` | `lfm-6nx.1` |
| The relay tells apps when sessions are reserved and released | `lfm-6nx.3` | `lfm-6nx.1` |

## Decision log

- **2026-11-06. The local stack has a TLS proxy for the node's public
  address** (`tools/tlsproxy`, as `node-public:8443`), standing in for the
  HTTPS reverse proxy an operator runs in front of the node. It is
  `RunnerServiceURL`, so runner callbacks, trickle channels and the o2r channel
  all go through it, as in production.
- **2026-11-06. The relay trusts the node's public address by
  `node_ca_file`**: the node names that address for the o2r channel, so the
  relay follows it there.
- **2026-11-06. A fourth network, "public"**, stands for the internet between
  servers and the node's public address. The relay is not on it, so the app
  stays out of the relay's reach.
- **2026-11-06. The fake app starts live sessions as a live runner does**: on
  `POST /v1/live/start` it creates an `out` channel with the runner callback,
  at the control URL the node sent, and publishes a segment to it.

- **2026-11-06. The fallback is a stream the agent opens** (`lfm-6nx.2`): its
  first line is `node`, and the relay passes the rest, untouched, to
  `node_tls_address`, the node's TLS proxy. Any other first line, or a relay
  with no node address, closes the stream without dialing. The relay reads that
  line a byte at a time, so the TLS handshake after it stays in the stream.
- **2026-11-06. The agent's fallback listener is on the server's own network
  only** (`node_fallback_listen`). In the local stack it listens at
  `node-public:8443`, which resolves, inside the agent's container, to its own
  address on the server's network, where it answers for the node's hostname.
  On a real server the agent will point the app's containers at it when it
  starts them (roadmap step 4).

- **2026-11-06. Apps learn of their sessions from the relay**
  (`lfm-6nx.3`): apps live behind the relay and cannot follow the node's o2r
  channel, so for a deployment with an `events_path` the relay POSTs each
  `reserved` and `released` event, as JSON with the session's headers, to that
  path on the session's server, over its tunnel. Delivery is tried once and a
  failure logged: the app still has the session's requests, and the node's
  release revokes the session whatever the app hears.

## Surprises

- **2026-11-06.** Discovery lists a persistent app as
  `/apps/<id>/session`, not `/apps/<id>/app`.
- **2026-11-06.** An app keeps its TLS connection to the node open, so the
  relay logs a passthrough when it opens (`node_passthrough`) as well as when it
  closes.

## Outcome

Closed 2026-11-06, with roadmap step 3 done. Three pull requests (#16, #18,
#19) built option C of the media path against the pinned node:

- **Media straight to the node.** A live session's app creates its channels
  with the node's runner callback and publishes to them at the node's public
  HTTPS address, which is `RunnerServiceURL`; requests alone pass through the
  relay.
- **The fallback.** A server whose network cannot reach the node sends the
  same connections to its agent, which carries them through its tunnel; the
  relay passes them, TLS untouched, to the node's TLS proxy and nowhere else.
- **Session events.** Apps behind the relay are told when the node reserves
  and releases their sessions, at a path they name.

The contract test proves all three with a fake live app; no real live runner
has been run yet. Open threads: session events are delivered once, without
retry; in production the agent will point the app's containers at its fallback
listener when it starts them, which waits for desired state (`lfm-6sx.3`).
