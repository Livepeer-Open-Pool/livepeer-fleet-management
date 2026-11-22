# The local stack

`make up` starts the whole system for this git worktree; `make down` stops it
and deletes its data. Each worktree gets its own Compose project, its own block
of ports and its own runner bootstrap secret, so several worktrees, and several
agents, can run at once.

## What runs

| Service | Is | Local address (`dev/q urls`) |
| --- | --- | --- |
| `node` | `livepeer/node`, pinned, off-chain, taking only dynamic registrations | the node port; metrics on the next one |
| `nodeproxy` | TLS in front of the node (`tools/tlsproxy`), as `node-public:8443`: the node's public HTTPS address and its `RunnerServiceURL`, where runner callbacks, trickle and the o2r channel go | — |
| `fleet-control` | Fleet control (`fleet/cmd/fleet-control`): the stack's deployments and servers, seeded through its Control API. Use it with the `LFM_API_TOKEN` in `dev/.state/env` | the control port |
| `relay` | A relay (`fleet/cmd/fleet-relay`) serving what fleet control says: deployment `echo` as app `relay-1-echo`, served by server `gpu-1`, and the others below. Its runner credential survives restarts in the `relay-state` volume | the relay port; tunnels on 7443 inside the project, QUIC over UDP or a WebSocket over TCP |
| `agent` | Server `gpu-1`'s fleet agent (`fleet/cmd/fleet-agent`): dials the relay, over QUIC when it can, and passes its requests to the fake app. It listens on no port | — |
| `agent2`, `fakeapp2` | Server `gpu-2`, serving deployment `live-far`. Its network, `server2`, has no route to the node: there `node-public` is the agent, which carries the app's TLS connection through its tunnel, and the relay passes it to the node's TLS proxy | — |
| `agent3` | Server `gpu-3`'s agent, which names no app in its config: it runs the apps of the desired state fleet control signs for it, with this machine's Docker (it mounts the Docker socket and runs as root), as Compose project `<project>-gpu-3`, joins their networks and routes to them. It serves deployment `applied`, the fake app from `registry`: `curl <node>/apps/relay-1-applied/app/hello`. It is on no network that reaches the node, so it answers for `node-public` on its apps' networks and carries what they send there through its tunnel | — |
| `registry` | A registry `dev/up.sh` pushes the fake app to, so a desired state can pin its image by digest; this machine's Docker pulls it from here for `gpu-3` | the registry port, `LFM_REGISTRY_PORT` in `dev/.state/env` |
| `agent-tcp` | The same agent with a QUIC address that leads nowhere, so it falls back to TCP. The contract test and `make load` start it (profile `fallback`) | — |
| `fakeapp` | A stand-in app container on the server's own network, which also reaches the node's public address: `/healthz`; `POST /v1/live/start`, which starts a live session as a live runner does, creating a channel and publishing to it; `/v1/live/events`, where the relay tells it of its sessions (`GET ?session=` lists what it was told); and a JSON echo of every other request with its headers. `curl <node>/apps/relay-1-echo/app/hello` reaches it through node, relay and tunnel | the fake app port, for poking it by hand |
| `victoriametrics` | Metrics, scraping each service in `victoria-metrics-scrape.yaml` every 5 s | the metrics port |
| `victorialogs` + `vector` | Logs of every container in this project; JSON log fields become queryable fields | the logs port |
| `jaeger` | Traces: OTLP over HTTP in, query API out | the traces port; OTLP on its own |
| `pool` | The pool service (`pool/cmd/pool`), region `local`: its ledger reads fleet control's usage log, from the day this worktree's stack was set up, and its API serves the operator and the sites. It mails nothing, so the admin site's sign-in code goes nowhere; `openpool` works with the pool's API token | the pool port |
| `reader` | The redemption reader (`pool/cmd/pool-redemption-reader`), delivering what the node settled to the pool. The node is off-chain and settles nothing, so it delivers nothing | — |
| `payments-db` | Runs once: the pinned node creates its payments database, with its own migrations, in the `payments` volume the reader reads | — |

Five networks stand for where each part runs. `default` is the node's
private network, which the relay shares; `wan` is the internet between the
relay's tunnel endpoint and the agents that dial it; `public` is the internet
between servers and the node's public HTTPS address; `server` is a GPU
server's own network. The relay is on neither `public` nor `server`, so it
cannot reach the fake app except through the agent's tunnel. A second server's
network, `server2`, reaches neither the node nor the internet. `observe`
joins `gpu-3`'s agent to the metrics and traces services alone, so its
metrics are scraped and its traces arrive without it being on the node's
network.

Logs, metrics and traces are the Compose profile `observability`, which the dev
scripts always turn on. The contract tests (`make contract`) start the node
and its TLS proxy, fleet control, the relay, the agents, the fake apps and
the registry, as a project of their own on free ports, and remove it afterwards, with what `gpu-3`'s agent ran.

## Commands

```bash
make up                      # start, or update after a change; prints the addresses
dev/q urls                   # the addresses again
dev/q status                 # the containers
dev/q node /discovery        # GET any path on the node
dev/q metrics 'up'           # MetricsQL, e.g. 'livepeer_runners', 'fleet_relay_capacity' or 'fleet_control_servers'
dev/q logs 'container_name:~"node" _time:10m'   # LogsQL; JSON fields too: 'event:request'
dev/q logs 'event:session_released'            # the sessions the relay saw end
dev/q traces fleet-relay     # the last hour of a service's traces: fleet-relay, fleet-control, fleet-agent or pool
make down                    # stop and delete the data
```

Answers are JSON, for agents to parse; `urls` and `status` answer in text.

The fleet CLI drives the stack's fleet control as an operator would:

```bash
. dev/lib.sh   # LFM_CONTROL_PORT and LFM_API_TOKEN
FLEET_API_URL=http://127.0.0.1:$LFM_CONTROL_PORT FLEET_TOKEN=$LFM_API_TOKEN go run ./fleet/cmd/fleet servers
```

So does the fleet console, at <http://127.0.0.1:5173>; sign in with
`$LFM_API_TOKEN`. The stack's fleet control allows that origin. The admin
site, below, takes port 5173 too: run one of the two at a time, since the
second would move to 5174, the member site's.

```bash
FLEET_API_URL=http://127.0.0.1:$LFM_CONTROL_PORT pnpm -C web/apps/fleet-console dev --host 127.0.0.1
```

`openpool` drives the stack's pool as the operator would:

```bash
. dev/lib.sh   # LFM_POOL_PORT and LFM_POOL_API_TOKEN
OPENPOOL_API_URL=http://127.0.0.1:$LFM_POOL_PORT OPENPOOL_TOKEN=$LFM_POOL_API_TOKEN go run ./pool/cmd/openpool windows
```

The sites run against it as region `local`. The stack's pool lets the admin
site call it from `127.0.0.1:5173`, the member site from `127.0.0.1:5174`
(where wallets may sign in) and the public site from `127.0.0.1:4173`:

```bash
regions='[{"id":"local","name":"Local","api":"http://127.0.0.1:'$LFM_POOL_PORT'"}]'
POOL_REGIONS=$regions pnpm -C web/apps/admin dev --host 127.0.0.1
POOL_REGIONS=$regions pnpm -C web/apps/member dev --host 127.0.0.1 --port 5174
SITE_CONFIG='{"regions":'$regions',"member_site":"http://127.0.0.1:5174","origin":"http://127.0.0.1:4173"}' pnpm -C web/apps/marketing dev
```

The stack's pool mails nothing, so the admin site cannot sign the operator
in; use `openpool`, or a pool of your own with a `mail` section.

Their browser tests start two such regions of their own:
`pnpm -C web/apps/admin e2e`, `pnpm -C web/apps/member e2e` and
`pnpm -C web/apps/marketing e2e`, as
`make web-browser` does.

## How it is kept apart

`tools/cmd/devenv` writes `dev/.state/env` the first time: the project name
(`lfm-` and 8 hex digits from the worktree's path), a block of 20 ports
between 20000 and 24000 with the first 12 free, a fresh bootstrap secret,
fleet control's API token and relay token, the pool's API token, reader token
and session secret, and the day the pool counts from: the day it is written. Later runs reuse the file, because the stack itself
holds those ports; delete it to choose again. The contract tests choose
their ports from 24000 up to 32768, where the kernel's own range starts, so
that neither a dev stack nor a port the kernel hands out takes one first:
the fleet's below 28384 and the pool's from there, since `make contract`
runs both at once, and neither package chooses a port twice in a run.
A file written before a service
existed gains that service's port from its own block, and any token it
lacked. Beside the file it writes a self-signed certificate for `relay`, which
the relay serves QUIC with and the agents trust, and one for `node-public`,
which the node's TLS proxy serves and the relay and the apps trust.

`make up` starts everything but the agents, then `tools/cmd/devseed` puts the
stack's deployments and servers into fleet control through the Control API,
as an operator would, with a test for each deployment, writes fleet
control's public key to `dev/.state/operator.key` for the agents, and writes
each server's credential to
`dev/.state/<server>.credential`; then the agents start. Seeding again changes
nothing. The relay and the agents read their secrets from Compose secret
files, never from their environment.
Every port listens on 127.0.0.1 only.

## The devnet

`make devnet` builds `dev/devnet`: anvil with Livepeer's protocol contracts,
deployed by the protocol's own scripts from a pinned commit of its `delta`
branch, then checks it with the pinned node's chain commands. The image keeps
anvil's state once deployed, so it starts in seconds; a cold build fetches and
compiles the protocol, which takes minutes, so `make check` leaves it out.

- `/devnet/addresses.json` in the image names every contract, the Controller
  among them: the node and its signer reach the rest through it.
- `DevnetPriceFeed` stands in for Chainlink's ETH/USD feed at 2,000 USD an
  ether. Anvil mines a block a second, so its answer is never stale.
- The protocol's `DummyL2LPTDataCache` is deployed and registered: the Minter
  reads L1's circulating supply from it, and without it no round initializes.
- Rounds are the local deployment's `AdjustableRoundsManager`, which keeps
  its own block number: anvil's blocks do not advance it. A round of 5,760
  blocks passes when anyone calls its `mineBlocks(5760)`, and `setBlockHash`
  gives the round the block hash tickets are checked against, zero until
  set. Then `livepeer chain round initialize` starts the round.
- Anvil finalizes a block two blocks deep (`--slots-in-an-epoch 1`), not
  64. The node counts a redemption settled only once it is final, so 64
  blocks would cost over a minute before the pool could book a ticket.
- The chain id is 31337, and anvil's test accounts are funded; the first
  deployed the contracts and owns them.

Point the node's chain commands at it as a custom network:

```sh
docker run --rm --network <its network> -e LIVEPEER_CHAIN_RPC_URL=http://devnet:8545 \
  --entrypoint livepeer ghcr.io/livepeer/node:<pinned> chain --config= --network devnet \
  --chain-id 31337 --controller-address <Controller> protocol get
```

### The node, paid on the devnet

`dev/devnet/compose.yaml` lays the devnet over the stack:

```sh
docker compose -f dev/compose.yaml -f dev/devnet/compose.yaml up ...
```

- `chain` runs the devnet image, and copies its addresses to a shared volume.
- `devnet-setup` (the node's image with foundry's `cast`) runs once:
  - it creates an orchestrator account, a signer account and the pool's
    payout wallet with the node's own `livepeer chain account create`;
  - funds them with ether from anvil, and the orchestrator with LPT from the
    deployer;
  - registers the orchestrator with `orchestrator register`, then passes and
    initializes a round, so it is active;
  - gives the signer a TicketBroker deposit and reserve of 10 ETH each;
  - and writes the environment the node and the signer start with.
- `node` starts paid on the devnet once the job has run: it prices through
  the stand-in feed and redeems into the payments database the reader reads.
- `pool` pays on the devnet, from the payout wallet, and reads the usage log
  every second. Its clock runs `LFM_POOL_CLOCK_OFFSET` ahead of the real
  one, none unless set, so a test can close the week by starting the pool
  again with it set.
- `signer` signs customers' payments from its deposit, within its price
  limits. It runs without Kafka, so it keeps no accounting events. It
  publishes its payment API at `127.0.0.1:$LFM_SIGNER_PORT`, for customers
  outside Compose.
- Every ticket wins: the node's winning probability is the largest it
  accepts, 2^256 − 2. A short run then redeems a known number of tickets.

A customer pays the paid node as a gateway does. The signer's address is
the second line of `/shared/accounts` in the `chain` container.

1. Ask the node for work with only the payer's address:
   `Livepeer-Payer-Address: <signer's address>`. The node answers 402 with
   a challenge: `payment_params`, its ticket parameters, and `payment_url`.
2. `POST /generate-live-payment` to the signer, with
   `{"orchestrator": <payment_params>, "type": "fixed"}` for a single-shot
   app, or `"live"` for a session. It answers `payment`, `segCreds` and
   `state`.
3. Ask again with `Livepeer-Payment: <payment>` and
   `Livepeer-Segment: <segCreds>`.
4. A session pays as it runs: ask the signer again with the last `state`,
   and `POST` the new headers to the challenge's `payment_url`.

The node redeems each winning ticket once its parameters expire, 40 blocks
after the challenge, and the redemption reader delivers it to the pool once
the redemption is final.

The contract test `TestAPaidNodeOnTheDevnet` (in `make devnet`) starts it
and checks the orchestrator is active, the signer funded, and the node
listing the relay's apps. Then a customer pays for a request and a live
session; the test waits for the node to settle every winning ticket, and
checks that the signer's deposit fell by their face value and that the
pool booked the same, even after the reader restarts and delivers them all
again.

The end-to-end run, `TestOnTheDevnetAliceIsPaidHerShareOfWhatTheNodeRedeemed`
(also in `make devnet`, and nightly in CI, `.github/workflows/nightly.yml`),
starts the stack without the operator's agents:

1. Alice, anvil's test account 5, signs in to the pool with her wallet,
   applies, and is approved with one server, for deployment `applied`.
2. She takes the server's credential and runs the command it comes with:
   the agent's image, which runs the fake app from its desired state.
3. A customer pays for three requests, which her server serves.
4. The node redeems the winning tickets, and the pool books them with her
   usage, the only usage there is.
5. The pool starts again a week and an hour ahead, so the week closes; the
   operator approves the payout.
6. Her address receives what the node redeemed less the 15% commission, to
   the wei.

## Load

`make load` measures what the running stack carries (`tools/cmd/load`; start
the stack with `make up` first). It prints the machine it ran on and four
tables:

- **Requests through one relay.** Single-shot requests to deployment `echo`
  on gpu-1, through the node, the relay and the QUIC tunnel, at 1, 8, 32
  and 128 in flight. Beside each level are the same requests straight to the
  app, the commonest reason a request failed, and the relay's CPU and memory
  halfway through.
- **Sessions held through one relay.** 10, 100 and 500 persistent sessions
  on deployment `live`, reserved 32 at a time and held, with the relay's
  CPU and memory while they are held.
- **QUIC against TCP under packet loss.** Requests to gpu-1 over QUIC
  (`agent`), then over TCP (`agent-tcp`), while the agent's link to the relay
  loses 0, 1 and 5% of its packets. The `netem` image runs `tc` in the
  agent's network namespace.
- **Media.** A live app publishing 64 MiB to the node: gpu-1's straight to
  the node's public address, gpu-2's through its agent's tunnel and the
  relay, with what the relay's network carried.

While it runs it raises the deployments' capacities, so the node refuses
nothing it measures, and swaps gpu-1's agent for `agent-tcp`; it puts both
back when it ends, even when stopped. `-each` sets how long each
measurement runs, 10 s by default:
`go run ./tools/cmd/load -each 30s`.

## A real runner

Everything else here serves the fake app. `make real-runner` serves
sessions from a real live runner: the live-transcode runner of the
operator's `livepeer-mux-concept` repository, which reads a live source from
a Trickle channel and writes an H.264 ladder to others. Its image is that
repository's, and private, so the tests run only where you give it one this
machine's Docker has; `make check` and CI skip them. There are two:

- **On the local stack** (`TestARealLiveTranscodeRunnerServesASession`):
  the runner as an app a server's operator started, encoding on the CPU.
- **In an install** (`TestARealLiveTranscodeRunnerServesASessionFromAnAgentsDesiredState`):
  `deploy/` installed as the install's test does, a server added with the
  command its credential comes with, and the runner as a deployment that
  server's agent starts from its signed desired state, on the machine's
  NVIDIA GPU with NVENC when it has one and Docker's NVIDIA runtime. The
  server's network does not lead to the node, so the agent carries the
  session's channels and media through its tunnel. The stack's certificate
  is signed by no public authority, and a deployment mounts no file, so the
  test copies the authority into the runner's cache volume and names it in
  the runner's environment. It takes about three and a half minutes.

Build the image from a checkout of that repository, or pull the published
one if your Docker Hub login may:

```bash
docker build --build-arg RUNNER=live-transcode -f deploy/production/runner.Dockerfile \
  -t live-transcode:local ~/git-repos/livepeer-mux-concept
LFM_LIVE_TRANSCODE_IMAGE=live-transcode:local make real-runner
```

The first lays `dev/real-runner/compose.yaml` over the stack: the runner as
an app `gpu-1`'s operator started, on the server's network and the one that
reaches the node's public address, encoding on the CPU; and a customer,
`dev/real-runner/customer.py`, which is the runner's own SDK run from the
runner's image. The customer reserves a session on the node, starts the
runner through the relay and the tunnel, feeds sixteen seconds of 1080p
MPEG-TS, reads four renditions and the events back, drains and releases.
Both want the session whole, a 1080p segment that is H.264 with AAC, and
the session in fleet control's usage. Each says how far behind its source a
segment came and does not judge it: that is the encoder's doing on a
machine doing other things. The first takes about two minutes.

Nothing in the runner is changed for it. The runner makes its session's
channels at the node's public address, from the session's headers, so the
app's network must reach that address and trust its certificate: here the
stack's own, named in `SSL_CERT_FILE`.

## Requirements and known differences

- Docker with Compose 2.23 or later. Rootless Docker works: the scripts take
  the socket from `DOCKER_HOST`.
- Go 1.27.1 or later, git and curl, which `make up` and `dev/q` use. The
  sites' `dev` commands need Node 24, pnpm 10.33.2 and `make web-deps` first.
- Vector reads container logs from the Docker socket, so it sees only
  containers started after it; the other services wait for it.
- VictoriaMetrics answers with data scraped a second ago (`-search.latencyOffset=1s`),
  not its default 30.

## Releasing

Pushing a version tag, such as `v0.2.0`, publishes what the operator's
installs run, the Fleet Manager ([deploy/README.md](../deploy/README.md)) and
a region of Open Pool over it ([deploy/POOL.md](../deploy/POOL.md)), from
`.github/workflows/release.yml`:

- the images `registry.livepeer.tools/livepeer-open-pool/fleet-agent`, `fleet-control`,
  `fleet-relay` and `fleet-console`, and `pool`, `pool-admin`, `pool-member`
  and `pool-site`, tagged `v0.2.0`, each built from its Dockerfile in `dev/`.
  `pool` holds the pool service, the redemption reader and the `openpool`
  CLI; `pool-admin` and `pool-member` come from one Dockerfile;
- `images.env`, on the tag's GitHub release: `FLEET_VERSION`, and each image
  by its tag and the digest its push gave, as
  `FLEET_CONTROL_IMAGE=registry.livepeer.tools/livepeer-open-pool/fleet-control:v0.2.0@sha256:…`.
  The guides put it in the install's `.env`, and `deploy/`'s Compose files
  take every image of ours from it;
- the fleet and openpool CLIs for Linux and macOS, on amd64 and arm64, with
  their `SHA256SUMS`, on the tag's GitHub release (`make cli-binaries` builds
  them, and `make check` does too, into `bin/release`).

`tools/release` fails when a Compose file in `deploy/` names an image of ours
by its tag, or takes one from a variable the release's `images.env` does not
set, or with a default; when a guide there fetches a CLI the Makefile's
`CLIS` does not list; and when the release pushes anywhere but the
operator's registry.

To cut a release:

1. In one pull request, name the new tag wherever `deploy/` names a release:
   the tag the guide clones, the release the guides fetch `images.env` and
   the CLIs from, and the example image in `CONFIG.md`.
   `tools/release` fails while they name more than one, so a tag's own tree
   installs that tag.
2. Once it is merged and main's CI run has passed, a person pushes the tag
   from main: `git tag v0.2.0 && git push origin v0.2.0`.
3. Watch the release's run. Each image is then at the registry
   (`curl https://registry.livepeer.tools/v2/livepeer-open-pool/fleet-agent/tags/list`),
   and `images.env` and the CLIs on the tag's GitHub release.

A tag is not moved once pushed: an install runs the digests its
`images.env` names, so a tag pushed again would change nothing it runs and
only mislead whoever reads the tag. A fix is the next tag.

The registry is the operator's own, `registry.livepeer.tools`, with our
images under `livepeer-open-pool/`. Anyone pulls from it without a login, so
operators and servers need none. It takes a push without a login too, so the
release holds no credential for it, and it stands behind Cloudflare, which
refuses a request over 100 MB: a layer that large cannot be pushed. The
largest layer of `v0.1.0` is 57 MB, the public site's. Since anyone can
push, an install pulls each image by the digest the release's own push gave,
not by its tag ([Security](../docs/SECURITY.md#trust-boundaries)).

Fleet control's config names the agent's image, with the relays' public
addresses, and every new credential comes with the command that starts the
agent:

```json
"agent": {
  "image": "registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.1.0",
  "relay_url": "wss://relay.us-east.example.com/tunnel",
  "relay_quic": "relay.us-east.example.com:443",
  "relay_ca_file": "/etc/fleet/relay-quic.pem"
}
```

`relay_ca_file` is for a relay whose QUIC certificate no public authority
signed: the command carries the certificates it holds (`FLEET_RELAY_CA`), and
agents trust the relay's QUIC by them. Leave it out when a public authority
signed it.

The local stack's fleet control names `gpu-3`'s image, built from the same
Dockerfile, the relay's plain tunnel, `ws://relay:7443/tunnel`, and its QUIC
address with the stack's self-signed certificate. So a
credential the stack issues, to a member's server through the pool or to one
the operator adds, comes with a command that works here once it runs on the
stack's network. Add `--network <project>_wan`, and give the agent's
container, volume and Compose project names of their own if two stacks
share this Docker. The contract test
`TestAServersOwnerStartsTheAgentWithTheCommandFleetControlGives` does that.
