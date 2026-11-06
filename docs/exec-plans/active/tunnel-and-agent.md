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

## Surprises

None yet.

## Outcome

Written when `lfm-6kd` closes.
