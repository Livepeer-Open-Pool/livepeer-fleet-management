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

## Surprises

None yet.

## Outcome

Written when `lfm-6nx` closes.
