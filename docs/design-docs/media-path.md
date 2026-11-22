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
| D · overlay, no relay | Servers join a WireGuard-style overlay and register with their overlay addresses; relays only register and meter | Highest throughput | The node's 1,024-registration limit applies and servers are listed one by one; the operator's network gains a route into members' machines unless every rule is right; servers need UDP and a TUN device or a userspace network stack |

## Decision

**C.** `RunnerServiceURL` is the node's public HTTPS address. On a server that
cannot reach it, that hostname resolves, on the app's network, to the agent's
fallback listener (`node_fallback_listen`); the agent carries every connection
it accepts there through the tunnel, and the relay forwards raw TCP to the
node's TLS proxy and nowhere else, so TLS stays end to end between app and
node.

Who points the name at the agent depends on who started the app:

- **An app the agent started**, from its signed desired state. Fleet control
  is told the node's public address (`node_address`) and names it in every
  server's state. With each state, the agent tries the address itself: its
  container is on the server's own network, as its apps' are. Where the
  node takes the connection, the agent does nothing, and its apps go there
  themselves. Where it does not, the agent listens on the node's port in
  its own container and joins each app's network under the node's name as
  well as its own, so that the name leads to it there. So the choice is the
  server's network's, and nobody configures it. An agent that carries
  cannot ask again where the node is, since on those networks the node's
  name is now its own: an address of its own is never taken for the
  node's, and it goes on carrying until it is on those networks no longer,
  when its container is made again, as an upgrade does, or it runs no app.
- **An app the server's operator started.** The operator names the listener
  (`node_fallback_listen`) and points the name at the agent, as the local
  stack does with a network alias.

D stays in reserve for an operator who wants maximum throughput and accepts the
network exposure.

## Tunnel transport

QUIC (quic-go) is preferred: it keeps one lost packet from stalling every
stream and copes better with loss. It needs UDP, which many networks block, so
every agent falls back to a TCP connection on port 443: a WebSocket carrying
yamux streams, the transport the go-livepeer pool already built and tested.
Load tests compare the two under packet loss before either becomes the only one.

Both run the same tunnel: the relay opens a stream per forwarded request, and
the agent answers it as HTTP. QUIC always runs TLS, so a relay that takes QUIC
has a certificate, and the agent checks it (`relay_ca_file`, or the
certificates the command fleet control gives carries, or the system's
roots). The agent offers ALPN `lfm-tunnel/1`, sends its credential on the first
stream it opens, and the relay answers `OK` or `REFUSED <status> <reason>`. An
agent tries QUIC first every time it dials, with a 5 s limit, then the
WebSocket.

An agent that fell back keeps trying QUIC. On a loaded or lossy host one
handshake can take longer than 5 s, and a server would otherwise stay on TCP
until its tunnel ends, where loss costs most: at 5% loss, 410 requests a
second against QUIC's 2,880 ([RELIABILITY](../RELIABILITY.md)). So every
`quic_retry_every` (10 minutes by default), while no request and no stream to
the node runs on its tunnel, the agent dials QUIC again and sends ` switch`
after its credential. A relay holds one tunnel a server, and a tunnel that
replaces another drops the sessions bound to it, so the relay takes the new
tunnel in the old one's place only while no session is bound to the old one,
and otherwise answers `REFUSED 409`. Once it is taken, the agent answers what
still runs on the old tunnel, to the last byte, and then closes it. A server
always busy for longer stays on TCP until its tunnel ends. A relay that does
not know the word refuses the line as an unknown credential, and the agent
stays where it is.

A dying TCP connection is reset by the kernel, so an agent on TCP notices a
relay crash at once. QUIC has no such reset: an agent learns it from the
restarted relay's stateless reset, whose key the relay derives from its TLS
key so it survives restarts, or else from the idle timeout, 15 s on QUIC
(5 s keepalive) against 30 s on TCP.

## Consequences

- A relay's limits are connections and request rate, not video bandwidth.
- The node's public listener serves runner callbacks and trickle, which it does
  by default (`RunnerServiceURL` defaults to `ServiceURL`).
- Fallback A must never become an open proxy: the agent listens only on the
  server's own network, and the relay forwards only to the node's TLS proxy.
