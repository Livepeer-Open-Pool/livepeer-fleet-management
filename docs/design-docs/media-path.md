# Media path

Status: accepted (2026-11-06). Decision: option C.

## The question

A live-video session has three flows between the node and the app on a server:

1. **Requests** from the node to the app, through `runner_url`. These must pass
   through a relay, because the node dials `runner_url` and servers accept no
   inbound connections.
2. **Callbacks** from the app to the node: create channels, create a session
   proxy, stop.
3. **Media** between the app and the node's trickle server, continuous and in
   both directions.

Flows 2 and 3 go to `RunnerServiceURL`, one setting for the whole node, which
also builds the `Livepeer-Session-Control` header and each channel's
`internal_url`. Single-shot apps use only flow 1.

Every flow rides on a connection the server opens. The options differ in which
connection carries flows 2 and 3.

## Options

| Option | How | Gains | Costs |
| --- | --- | --- | --- |
| A · through the tunnel | `RunnerServiceURL` names a host that resolves to the node at the relay and to the agent's tunnel listener on the server | Members never reach the node; one connection per server | Every video byte crosses a relay. The distance is the same as B, since relays sit beside the node; the cost is relay capacity, and on a TCP tunnel one lost packet stalls every stream on it. |
| B · direct to the node | `RunnerServiceURL` is the node's public HTTPS address; only requests use the tunnel | The node's trickle server carries what it was built for; relays carry control traffic only and scale far further; servers still open no ports | Members learn the node's public address, which public discovery already shows. Callbacks need the session's token, so a member reaches only its own sessions. |
| **C · B, with A per server** | B by default; the agent sends the node's hostname through the tunnel for a server that cannot reach it directly, passing TLS through untouched | B's scale wherever it works; A where a network blocks the direct path or the operator wants the node hidden | Two paths to test |
| D · overlay, no relay | Servers join a WireGuard-style overlay and register with their overlay addresses; relays only register and meter | Highest throughput | The node's 512-registration limit applies and servers are listed one by one; the operator's network gains a route into members' machines unless every rule is right; servers need UDP and a TUN device or a userspace network stack |

## Decision

**C.** `RunnerServiceURL` is the node's public HTTPS address. The agent decides
per server whether that hostname resolves to the network or to its local
tunnel listener; in the second case the relay forwards raw TCP to the node's TLS
proxy and nowhere else, so TLS stays end to end between app and node.

D stays in reserve for an operator who wants maximum throughput and accepts the
network exposure.

## Tunnel transport

QUIC (quic-go) is preferred: it keeps one lost packet from stalling every
stream and copes better with loss. It needs UDP, which many networks block, so
every agent falls back to a TCP connection on port 443: a WebSocket carrying
yamux streams, the transport the go-livepeer pool already built and tested.
Load tests compare the two under packet loss before either becomes the only one.

## Consequences

- A relay's limits are connections and request rate, not video bandwidth.
- The node's public listener serves runner callbacks and trickle, which it does
  by default (`RunnerServiceURL` defaults to `ServiceURL`).
- Fallback A must never become an open proxy: the agent forwards only the node's
  hostname, and the relay forwards only to the node's TLS proxy.
