# Fleet Manager

Status: accepted (2026-11-06).

How GPU servers that open no ports serve an unchanged `livepeer/node`
orchestrator, for pool and non-pool operators alike. Companions:
[media path](media-path.md), [settlement](settlement.md),
[reliability](../RELIABILITY.md), [security](../SECURITY.md).

## Decisions

| Topic | Decision |
| --- | --- |
| `livepeer/node` | Used as released: no fork, no patch, no upstream change. Every integration goes through its HTTP API, its documented runner callbacks, and a read-only view of its payments database. |
| Registration and prices | Only relays register with the node, using its bootstrap credential. Servers never touch the node's registration endpoint, so every price the node sees is the operator's. |
| Servers | Open no ports and need no DNS. Each holds one outbound tunnel to one relay. |
| Media | Option C: the app dials the node directly for callbacks and live-video media; a server whose network blocks that sends the same calls through its tunnel. See [media path](media-path.md). |
| Scale | Relays are shards from day one, and fleet control is a separate part. Start with one of each per node; add relays and nodes as the fleet grows. Each server serves one node. |
| Settlement | The pot from each node's `payments.sqlite`; weights from metered usage in USD; 7-day calendar windows. See [settlement](settlement.md). |
| Tests of servers | Sent by each relay, on its own schedule, straight to every instance connected to it. Fleet control holds each deployment's test and decides rotation from the results. Paid test sessions through the node, for live-video apps, are a later addition. |
| What servers run | Containers the catalog describes. Relays forward `reserved` and `released` to apps that need them. |
| Language | Go for fleet control, relays, the agent, the CLI and the pool. Web in TypeScript with Gyral and Zod. |
| Operator tools | The Control API, a CLI and the fleet console, all in the first build. The pool's admin site reuses the console's fleet pages. |

## Language

Each part keeps its own words; the same word meaning two things across a
boundary is where bugs start.

| Term | Means |
| --- | --- |
| GPU server | One box, owned by a member or by the operator. |
| Fleet agent | The process on a server: opens the tunnel and applies the desired state with Docker Compose. It reports nothing itself: fleet control learns of a server from the relay it is connected to, and from its tests. |
| Deployment | A capability served by a pinned container and model revision, with its envelope, mode, test and price. |
| Instance | One deployment running on one server. The go-livepeer pool called this a runner. |
| Rotation | Whether an instance takes new sessions. Fleet control decides it from test results by its rules, and enforces it; an operator, or the pool's bans, hold an instance where they choose. |
| Relay | A Fleet Manager shard: holds servers' tunnels, registers their deployments with the node, routes sessions, meters usage. To the node, a relay is a runner. |
| Fleet control | The Fleet Manager's durable state and API, one per region. |
| Usage record | What one session, or one instance's single-shot requests in one minute, was worth at the agreed price. |
| Runner | The node's word for whoever registers apps. Here, always a relay. |
| App (node) | One registration on the node. Here, one deployment on one relay. |
| Capability | What an app does, from the live runner standard's list (`chat`, `video-transcode`, …). The node's `App` field. |
| Envelope | The live runner standard's registration metadata: contract version, model, wire profiles, `deployment_revision`. |
| Member, applicant, trust policy, pot, window | Pool words; see [settlement](settlement.md) and the [member journey](../product-specs/member-journey.md). |

## Parts

| Part | Owns | Kind | Relationship |
| --- | --- | --- | --- |
| Fleet Manager | Servers, credentials, deployments, prices, which instance runs where, rotation, sessions in flight, usage | Supporting, and a product of its own | Adapts to the node and translates at the relays. Offers the pool a Control API and a usage feed. |
| Pool | Applicants, members, terms, trust policy, ledger, payouts, public pages | Core | A client of the Fleet Manager. Reads the node's database through a guarded, read-only reader. |
| `livepeer/node` | Registration, sessions, payments, ticket redemption | External | Upstream; nothing in it changes. |
| Live runner standard | Capabilities, the envelope, wire profiles | Shared language | The operator writes each deployment's envelope, fleet control keeps it, and relays register it as the app's metadata, byte for byte, so customer gateways find it. Fleet control checks only that it is a JSON object of at most 1,024 bytes; its keys are the standard's. |
| Customer side | Gateways, signers, the clearinghouse | External | No integration beyond the node's public API. |

## Components

```mermaid
flowchart LR
  subgraph sgNode["livepeer/node, unchanged"]
    nreg["Runner registry"]
    nproxy["App proxy"]
    ntrk["Trickle server"]
    ndb[("payments.sqlite")]
  end
  subgraph sgRelay["Relay, one of N"]
    reg["Registrar"]
    route["Session router"]
    ep["Runner endpoint"]
    tun["Tunnel endpoint"]
    out["Usage outbox"]
    tester["Tester"]
  end
  subgraph sgCtl["Fleet control, one per region"]
    api["Control API"]
    fleet["Servers, credentials, deployments, prices, rotation"]
    tests["Tests and their results"]
    log["Usage log"]
  end
  subgraph sgSrv["GPU server"]
    agent["Fleet agent"]
    app["App container"]
  end
  subgraph sgTools["Operator tools"]
    console["Fleet console"]
    cli["Fleet CLI"]
  end
  subgraph sgPool["Pool, for pool operators"]
    people["Members, applications, terms"]
    policy["Bans"]
    rr["Redemption reader"]
    ledger["Ledger and payouts"]
  end
  reg -->|"heartbeat: apps, capacity, prices"| nreg
  nreg -->|"o2r: reserved, released"| route
  nproxy -->|"requests to runner_url"| ep
  ep -->|"which server?"| route
  ep -->|"forward"| tun
  tun ---|"tunnel opened by the server"| agent
  agent -->|"requests"| app
  app -->|"callbacks and media"| ntrk
  route -->|"session start and end"| out
  out -->|"usage records"| log
  fleet -->|"config"| reg
  fleet -->|"credentials, desired state"| tun
  tests -->|"each deployment's test"| tester
  tester -->|"run a test"| tun
  tester -->|"results"| tests
  api --> fleet
  api --> tests
  console --> api
  cli --> api
  people -->|"servers for members"| api
  policy -->|"holds, new credentials"| api
  log -->|"usage feed"| ledger
  rr -->|"read-only"| ndb
  rr -->|"pot"| ledger
```

| Component | Lives in | Owns |
| --- | --- | --- |
| Registrar | Relay | The node's view of this relay: one app registration per deployment, with capacity summed over the in-rotation instances connected here, at the operator's price. Keeps stable app ids, so discovery URLs survive restarts. |
| Session router | Relay | Binds each session to one instance and frees the slot when it ends. In memory, and lost with the relay: one that starts again releases on the node the sessions it held, and refuses them. |
| Runner endpoint | Relay | The `runner_url` the node dials. Finds the session's server, strips payment headers, forwards over the tunnel. |
| Tunnel endpoint | Relay | Accepts servers' outbound connections (QUIC, with TCP 443 as fallback) and checks each server's credential. |
| Usage outbox | Relay | Usage records written locally in batches and delivered to fleet control at least once. |
| Control API | Fleet control | Servers, credentials, deployments, prices, assignments, rotation and tests. |
| Tester | Relay | Sends each deployment's test straight to the app on every instance connected here, when its server connects and every 10 minutes, or every 30 seconds while it is out of rotation, and reports the results to fleet control, which decides rotation. |
| Usage log | Fleet control | Every usage record, append-only and numbered, read by the pool with a cursor. |
| Fleet agent | GPU server | Opens the tunnel and applies the signed desired state. Where its server does not reach the node's public address, answers for the node's name on the networks of the apps it runs, and carries every connection it accepts there through the tunnel to the node; for apps its operator started, it does so where its config names a fallback listener ([media path](media-path.md)). Started by the one command each credential comes with: the published image, run with the Docker socket and, read-only, the server's registry logins, the credential, the relays' addresses, the relays' QUIC certificate where no public authority signed it, and fleet control's public key in its environment. |
| Fleet console and CLI | Operator tools | The operator's view of servers, deployments, prices, rotation, tests and usage, through the Control API. |
| Trust policy | Fleet control and pool | Probation, promotion and suspension are fleet control's rules, the same for every server. The pool adds what concerns a member rather than an instance: a ban holds every instance of the member's servers out of rotation and replaces their credentials, and lifting it releases those holds. |
| Redemption reader | Pool, on the node's host | Reads settled tickets without writing; refuses unknown schema versions; gives the ledger the pot. |

## Who owns which data

Every fact has one authoritative home; everything else is a copy that can be
rebuilt from it.

| Data | System of record | Copies |
| --- | --- | --- |
| Servers, credentials, deployments, prices, assignments, rotation | Fleet control's database | Each relay caches its config. The node's registrations are derived from it. |
| Tunnels, and which server holds each session | The relay's memory | None. Lost with the relay, as the sessions are. |
| Sessions and payments | The node, in memory | Usage records carry what each session was worth. |
| Usage | Fleet control's usage log, fed from relay outboxes | Pool ledger, member pages. |
| Settled tickets | The node's `payments.sqlite` | Pool ledger (the pot). |
| Members, applications, terms | Pool database | None. |
| Bans | Pool database | Fleet control's holds and credentials. |
| Batches and payments | Pool database | The transfers on chain. |

A usage record's id is the relay's id with the session id, or the relay, the
instance, the minute and the price for single-shot traffic. A redemption's id is the ticket's signature.
The pool reads the usage log by number, so no broker is needed until more than
one service consumes usage.

## The hot path

A customer's request crosses the node, one relay and one tunnel. The relay does
a map lookup and a stream copy; nothing on that path waits on a disk or another
service.

- **Binding.** A session is bound when the node reports it `reserved`, or when
  the first request carrying its id arrives, whichever comes first. The router
  picks the in-rotation instance with the fewest sessions, ties at random,
  and gives none more than its cap. An instance's sessions are its own: a
  server that runs two deployments takes each one's, as the relay told the
  node it would.
- **Lost events.** The node publishes `reserved` and `released` as trickle
  segments on the o2r channel, which holds only its four newest. A relay
  more than four events behind has lost the older ones, so under a burst
  either event can be lost. It resumes at the oldest segment the node still
  holds, so it loses no more than the node dropped, and never the newest
  event. A session opens for metering when it is bound, by either path. Each heartbeat's answer lists the node's live
  sessions per app; the relay ends, as released then, the sessions it saw
  before that heartbeat which the node no longer lists, freeing their places
  and closing their usage. Late events for a session that ended change
  nothing.
- **Telling the app.** An app sits behind the relay and cannot follow the
  node's o2r channel, so the relay tells it: for a deployment with an
  `events_path`, each `reserved` and `released` is POSTed there, on the
  session's server, over its tunnel. A session's events arrive in order, and
  sessions do not wait on each other. An event the app did not take (a 5xx,
  408 or 429, no answer in five seconds, or no connection) is sent again
  after a second, then at waits that double up to half a minute, for ten
  minutes, with the session's later events behind it. So an app may hear an
  event twice, when its answer was lost; a session has one of each, so the
  session and the event name it. The relay stops when the app refuses the
  event with any other status, or when the session's tunnel is gone, since
  its sessions went with it. Events wait in the relay's memory.
- **Capacity.** The registrar advertises the total capacity of the in-rotation
  instances, and heartbeats as soon as that number changes (at most once a
  second), not on the interval. The node counts the sessions in use itself. A
  deployment with no instance stays registered as `unavailable`, so its app id
  and URL do not change.
- **Heartbeat order.** The relay sends one heartbeat at a time, each once the
  last is answered or has failed, and sends no `seq`: the node holds a runner
  that never sends one to none (`lfm-s91`). Only a heartbeat the relay gave up
  on could reach the node after a newer one, and the snapshot it carries
  stands only until the next heartbeat, a whole snapshot too. A `seq` would
  not keep two relays with one id from overwriting each other's apps either,
  since the second resumes from the `seq` the node's 409 names.
- **Overbooking.** A session for a deployment with no free instance (a server
  just dropped) gets a 503, and the relay releases it with the node's runner stop
  callback (`POST /runner/{app_id}/session/{session_id}/stop`), so the customer
  stops paying. It makes at most 16 such calls at once, over connections to
  the node it keeps and reuses, so a burst of drops cannot use up its ports
  and stall its heartbeat.
- **Metering.** Usage accumulates in memory and reaches the relay's outbox once a
  second. Single-shot requests are summed per instance per minute.
- **Grouping.** One registration covers every instance of a deployment on a
  relay, whatever GPUs its servers have: neither fleet control nor the relay
  knows a server's GPU model. Registering by GPU model, for signers that filter
  discovery by GPU name, was dropped (`lfm-epy`). An operator who wants signers
  to tell models apart makes one deployment per model, such as `chat-4090` and
  `chat-h100`, each served by its own servers.

## Sequences

### A GPU server joins and goes into rotation

```mermaid
sequenceDiagram
  autonumber
  participant G as Fleet agent
  participant R as Relay
  participant C as Fleet control
  participant N as livepeer/node
  G->>R: open tunnel with the server's credential (outbound)
  R->>R: check the credential against the catalog fleet control gave it
  R-->>G: signed desired state
  G->>G: docker compose up
  R->>C: status: this server is connected
  R->>G: the deployment's test, over the tunnel, straight to the app
  G-->>R: answer
  R->>C: test result
  C->>C: a pass ends probation
  C->>R: instance in rotation
  R->>N: heartbeat: capacity raised, at the operator's price
  N-->>R: app id and o2r channel, the first time
```

Fleet control's rules decide rotation for every server, a pool member's or
the operator's own: the go-livepeer pool's, ported. A new instance is on
probation and takes no sessions; a passing test puts it in rotation; three
failures in a row take it out, and three passes in a row bring it back. An
operator overrides them by holding an instance on probation, in rotation or
out of it. The pool's bans use the same holds: a banned member's instances
are held out of rotation, with the ban's reason, until the ban is lifted.

Retiring a server holds its instances out of rotation. Each relay reports
every few seconds the servers connected to it and their sessions; once the
relay holding the retiring server reports, knowing of the retirement, that
no session is left on it, or once no relay has reported it for 20 seconds,
fleet control removes it, and its relay closes its tunnel.

A deployment's container spec (image, command, environment, port, GPUs,
shared memory, cache path) is its version, and each instance keeps the spec its
server was last given. When the spec changes, a rollout moves the instances
a quarter at a time, at least one, idle ones first: each is held out of
rotation, given the new spec once its relay reports no session left on it,
and is done when its test puts it back in rotation, or after 15 minutes. An
instance nothing serves moves at once, and one the operator holds stays.
One not found empty in time is put back on the spec it runs, on probation
for its test to return it, and held again an hour later, so that no
instance is out of rotation for good and no session is cut. In time is as
for an agent's move: 15 minutes for a deployment of requests, and twelve
hours for a persistent one, whose sessions may be live streams, which is
said to be slow, once a hold, after 15 minutes.

A rollout never takes the last instance serving a deployment while another
is around: connected, or reported by a relay in the last 15 minutes. So a
spec whose test fails stops there, with the deployment still served on the
old spec, and after a relay starts again the first server back is not the
first to go. An instance that serves nothing, being out of rotation, moves
first. A lone instance moves, since there is nothing to wait for, and so
does one whose fellows have been gone 15 minutes: fleet control keeps when a
relay last reported each server, after its status is gone.

The signed desired state may name the image the agent itself should run
(`x-fleet-agent-image`, a key Compose passes over). An agent that runs
another pulls it, lets go of its tunnel, since a relay holds one tunnel a
server, and starts the new image in its own place: same name, environment,
volume, user, restart policy and network, read from its own container. The
old container is set aside, still running, while the new one settles for
twenty seconds; then the old one removes itself. If the new one does not
stay up, the old one removes it, takes its name and its tunnel back, and
tries again in five minutes. The server's apps are other containers, and run
throughout.

An agent says what image it runs with every answer to its desired state.
Its relay reports that with the server's status, and `GET /v1/agents` sets
it beside the image fleet control's config names: current, behind, or
unknown for an agent that does not say, as one not run from the image does
not.

Fleet control moves agents that are behind, as a rollout moves instances: a
quarter of the connected servers at a time, at least one, idle ones first.
Replacing an agent drops its tunnel, and the sessions on its server with
it, so a server's instances are first held out of rotation, and its state
names the image only once a relay that knew of the hold reports no session
left on it. When the agent comes back saying it runs the image, its
instances go on probation, and the move is done when their tests have put
them back, so that the next server is not taken while this one serves
nothing yet. A server is not taken while it alone serves a deployment that
others run: after a relay starts again its servers come back one by one,
and the first back must not be the first to go. Another is waited for while
it is connected or a relay reported it in the last fifteen minutes, as a
deployment's rollout waits, so that a dead server beside the last live one
does not keep that one's agent behind for good. An agent not back in
fifteen minutes is left, its instances put back, and tried again an hour
later; so is a server not found empty in time, since its sessions may be
long or their count wrong, and no server is to stay out of rotation for
good. In time is fifteen minutes for a server of requests alone, and twelve
hours for one that runs a persistent deployment, whose sessions may be live
streams, as long as livepeer/node itself lets an app it no longer lists
finish its sessions, by default; such a server not empty after fifteen
minutes is said to be slow, once, so that a relay counting a session that
ended is seen long before. A server always busy for longer is never moved
by fleet control: it stays behind, and its sessions are never cut. A
server with an instance the operator holds, one a rollout is
moving, or one that is retiring, is left alone; and a rollout leaves alone
the instances an agent's move holds.

`GET /v1/rollouts` says where each instance of each deployment is on that
way: waiting its turn, held by the operator, finishing its sessions, waiting
for its test, done, or on the spec and out of rotation, which is where a
rollout leaves an instance that did not come back. One put back for not
emptying in time is waiting its turn again. It keeps nothing of its
own: it reads what the rollout itself goes by.

### A paid live-video session

```mermaid
sequenceDiagram
  autonumber
  participant C as Customer gateway
  participant N as livepeer/node
  participant R as Relay
  participant G as Fleet agent
  participant A as App container
  C->>N: GET /discovery
  N-->>C: the deployment at the relay's app id, at the operator's price
  C->>N: POST /apps/:id/session with payment
  N->>N: payment accepted, session active
  N-)R: o2r: reserved (session id, token)
  R->>R: bind the session to an instance with a free slot
  R->>R: usage: session started at the agreed price
  C->>N: request to the session's app URL
  N->>R: proxy to runner_url with session headers
  R->>G: over the tunnel, payment headers removed
  G->>A: request
  alt default: the app dials the node
    A->>N: create channels (session token), outbound HTTPS
    A->>N: subscribe to input, publish output (trickle)
  else fallback: through the tunnel
    A->>G: the same calls, to the node's hostname
    G->>R: over the tunnel, TLS untouched
    R->>N: forwarded
  end
  C->>N: publish input, read output (trickle)
  loop every payment interval
    C->>N: payment
  end
  C->>N: stop, or payments lapse
  N-)R: o2r: released
  R-)G: session released
  R->>R: usage: session ended, duration times price, to the outbox
```

For a paid session the node sends `reserved` only after it accepts the payment,
so unpaid reservations never become usage. A single-shot request is the same
exchange compressed: a transient session, one proxied request, then `released`.

The payout sequence is in [settlement](settlement.md#closing-a-window).

## Scaling

Each stage adds capacity without changing the design. Moving on is triggered by
a measurement from the load tests, not a guess. The relay's thresholds come
from one machine that also ran the node, the agents and the apps; run
`make load` on the relay's own hardware before relying on them.

| Stage | Shape | Move on when |
| --- | --- | --- |
| 1 | One node. Fleet control and one relay on the node's host, each its own process, fleet control on SQLite. | The relay sustains 2,900 single-shot requests a second, 80% of the 3,600 it carried in `make load`; or its p99 at the requests it carries exceeds 10 ms; or the media tunnelled through it nears its network's bandwidth; or relay upgrades must not drop sessions. [RELIABILITY](../RELIABILITY.md#what-one-relay-carries) says where these come from. |
| 2 | One node, N relays, one fleet control. | The node nears 10,000 concurrent sessions or 1,024 registrations, or one region outgrows one node. |
| 3 | Several nodes per region, and more regions. Each node has its own relays and redemption reader; fleet control and the pool stay one per region, fleet control on PostgreSQL once it must survive a host failure. | — |

The node's limits per instance, read at v1.0.7: 256 runners, 512 apps per
runner, 1,024 apps, 10,000 concurrent sessions, capacity at most 10,000 per app.
One registration a deployment keeps registrations far below them. With
media going directly to the node, a relay carries requests and responses only,
so its limits are connections and request rate, not video bandwidth.
