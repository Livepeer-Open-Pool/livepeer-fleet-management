# Installing the Fleet Manager

The Fleet Manager lets a Livepeer orchestrator running an unchanged
`livepeer/node` serve work on GPU servers that open no ports. This folder
installs it on the orchestrator's host: the node, fleet control, one relay,
the fleet console, and Caddy in front. Each GPU server then runs one command,
the fleet agent, which dials out to the relay.

For a pool, where other people's servers join and are paid, install this
first, then [a region of Open Pool](POOL.md) over it.

This is the first [scaling stage](../docs/design-docs/fleet-manager.md#scaling):
one node, and fleet control and one relay on its host. A contract test
installs from these files on every push to a branch
(`TestAnOperatorInstallsFromTheExample`, `make contract`), so what this guide
says is what runs.

## What runs where

| Where | What | Image |
| --- | --- | --- |
| The orchestrator's host | `livepeer/node`, unchanged | `ghcr.io/livepeer/node`, at the release this repository pins |
| | Fleet control: servers, credentials, deployments, prices, usage | `registry.livepeer.tools/livepeer-open-pool/fleet-control` |
| | The relay: the node's runner, and the end of every server's tunnel | `registry.livepeer.tools/livepeer-open-pool/fleet-relay` |
| | The fleet console, the operator's pages | `registry.livepeer.tools/livepeer-open-pool/fleet-console` |
| | Caddy: TLS, with certificates from Let's Encrypt | `caddy` |
| Each GPU server | The fleet agent, and the apps it runs for the deployments fleet control gives it | `registry.livepeer.tools/livepeer-open-pool/fleet-agent` |

The node is pinned to `livepeer/node` v1.0.7, the release the contract tests
run against. `NODE_IMAGE` in `.env` overrides it.

## What faces the internet

Everything goes through the host's one address, under two names.

| Port | Name | What answers |
| --- | --- | --- |
| TCP 443 | `NODE_HOST` | Caddy, for the node: gateways, and servers' apps calling back and publishing live media |
| TCP 443 | `RELAY_HOST` | Caddy, for the relay's WebSocket tunnel, the fallback for servers whose network drops UDP |
| UDP 443 | `RELAY_HOST` | The relay's QUIC tunnel, which servers try first |
| TCP 80 | both | Caddy, answering Let's Encrypt and sending the rest to HTTPS |

Fleet control's API and the console listen on 127.0.0.1 only. The API's
token controls every price and server, so it stays off the internet unless you
put it there ([the console](#6-open-the-console)).

## Before you start

- A Linux host with Docker Engine and Docker Compose 2.23 or later.
- Two DNS names, such as `node.example.com` and `relay.example.com`, whose A
  (and AAAA) records lead to the host.
- TCP 80 and 443, and UDP 443, open to the host.
- The release to install: one of the repository's version tags, such as
  `v0.2.0`.
- For a node that charges: its chain account and settings, as for any
  `livepeer/node` orchestrator
  ([enable payments](../docs/references/livepeer-node/orchestrator.md#enable-payments)).

## 1. Get the files

Take this folder from the release you install:

```sh
git clone --depth 1 --branch v0.2.0 https://github.com/Livepeer-Open-Pool/livepeer-fleet-management.git
cd livepeer-fleet-management/deploy
```

## 2. Fill in the settings

```sh
cp .env.example .env
cp node.env.example node.env
release=https://github.com/Livepeer-Open-Pool/livepeer-fleet-management/releases/download/v0.2.0
curl -fsSL "$release/images.env" >> .env
```

In `.env`, set `NODE_HOST`, `RELAY_HOST` and `ACME_EMAIL`. The rest have
defaults that fit a host of its own.

The last lines of `.env` now come from the release's `images.env`: the
release's tag, and each of its images by the digest the release pushed it
with. Leave them as they are. The registry takes a push from anyone, so
whatever is pushed under a tag later, a digest still names what the release
built ([SECURITY](../docs/SECURITY.md)).

`node.env` holds the node's own settings. Left as it is, the node runs
off-chain and charges nothing. For a node that charges, give its chain,
account and payments there, and set `NODE_METRICS_URL` in `.env`
([a node that charges](#7-a-node-that-charges)).

## 3. Make the secrets

```sh
install -d -m 700 secrets
openssl rand -hex 32 | tr -d '\n' > secrets/node_bootstrap
openssl rand -hex 32 > secrets/api_token
openssl rand -hex 32 > secrets/relay_token
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 3650 \
  -subj "/CN=relay.example.com" -addext "subjectAltName=DNS:relay.example.com" \
  -keyout secrets/relay-quic.key -out secrets/relay-quic.crt
chmod 644 secrets/*
```

Use your `RELAY_HOST` in the last command.

- **`node_bootstrap`** is the secret the relay registers with the node by. It
  ends without a newline: the node reads it byte for byte.
- **`api_token`** is yours, the owner's: the CLI and the console sign in with
  it, and it is what gives anyone else a token of their own (step 6).
- **`relay_token`** is what relays present to fleet control.
- **`relay-quic.crt`** and its key are the relay's certificate for QUIC.
  Caddy holds TCP 443 and 80, so Let's Encrypt cannot reach the relay; each
  agent trusts this certificate instead, because the command its credential
  comes with carries it. Replacing it means starting every agent again with a
  new command, so it lasts ten years.

The containers run as users of their own, so the files are readable; the
`secrets` folder, readable by you alone, keeps them private.

## 4. Start it

```sh
docker compose up -d
docker compose ps
docker compose logs relay | grep '"event":"registered"'
```

Caddy gets its certificates within a minute of starting. The relay reaches
the node at `NODE_HOST`, through Caddy, the one name the node serves runners
under; until Caddy has that certificate the relay's log says
`heartbeat_failed`. The relay has registered with the node once its log says
`registered`.

## 5. Add a deployment and a server

Take the fleet CLI from the release you installed, check it, and give it the
API's address and your token:

```sh
release=https://github.com/Livepeer-Open-Pool/livepeer-fleet-management/releases/download/v0.2.0
curl -fsSL --remote-name-all "$release/fleet-linux-amd64" "$release/SHA256SUMS"
sha256sum --check --ignore-missing SHA256SUMS
install -m 755 fleet-linux-amd64 fleet
install -D -m 600 secrets/api_token ~/.config/fleet/token
export FLEET_API_URL=http://127.0.0.1:8080
./fleet servers
```

The release has it for Linux and macOS, on amd64 and arm64.

A deployment is an app the node sells: its container image, pinned by digest,
how many sessions one instance takes, its price, and a test that tells a
working instance from a broken one. For example, `chat.json`:

```json
{"id": "chat", "capability": "chat", "image": "ghcr.io/example/vllm@sha256:<digest>",
 "command": ["--model", "Qwen/Qwen3-8B"], "env": [], "port": 8000, "gpus": "1",
 "shm_size": "8g", "cache_path": "/root/.cache/huggingface", "mode": "single-shot",
 "capacity": 4, "price_usd": "0.002", "price_unit": "request", "events_path": "", "envelope": ""}
```

`envelope` is how customers' gateways find the deployment: the
[live runner standard](../docs/references/live-runner-standard/SPEC.md)'s
envelope, as compact JSON of at most 1,024 bytes inside a JSON string, naming
the wire profiles the app speaks and its model. The node shows it in discovery
exactly as you write it. Empty, the deployment is registered without one.

`events_path` is for an app that wants to hear of its live sessions, which it
cannot learn from the node behind a relay. Set to a path such as
`/v1/live/events`, the relay POSTs there, for each session, first

```json
{"event": "reserved", "app_id": "relay-1-live", "session": "<id>", "timestamp": "2026-11-18T10:00:00Z"}
```

and, when the session ends, the same with `"event": "released"`, each with
the session's `Livepeer-Session-Id` header. Answer with a 2xx. An event you
answer with a 5xx, 408 or 429, or not at all within five seconds, is sent
again for up to ten minutes, the session's later events waiting behind it, so
your app may hear one twice. Any other status tells the relay not to send it
again. Empty, the app is told nothing.

Its test, `chat-test.json`:

```json
{"method": "GET", "path": "/health", "headers": [], "body_kind": "none", "body": "",
 "parts": [], "expect_status": 200, "expect_content_type": "", "expect_contains": [],
 "expect_json": [], "expect_min_bytes": 0, "expect_stream": {"min_events": 0, "last_contains": ""},
 "timeout_ms": 5000}
```

```sh
./fleet deployment put chat.json
./fleet deployment test put chat chat-test.json
./fleet server add gpu-1 --deployments chat
```

`server add` shows the server's credential once, with the command that starts
its agent. Run that command on the server, which needs Docker, and the NVIDIA
Container Toolkit for apps that use GPUs. The agent dials the relay, runs the
deployment's app, and the relay tests it:

```sh
./fleet servers
```

An instance starts on probation, and enters rotation once its test passes:
`chat:probation`, then `chat:in`. The node's discovery then offers the
deployment, at the capacity of every instance in rotation. An instance that
stays on probation is failing its test: `./fleet server tests gpu-1` shows
what each test found, as does Tests on the server's row in the console.

### A live runner, for example

A live runner serves sessions, not single requests: the customer's gateway
reserves one on the node, and for as long as it lasts the app reads and
writes the session's channels on the node. The node knows the relay as the
runner; your app is the same container it would be beside a node of its own,
with nothing to register and no secret of the node's.

Take the live transcoder of `livepeer-mux-concept`, which reads a live source
from one channel and writes an H.264 ladder to others. `transcode.json`:

```json
{"id": "transcode", "capability": "live-transcode",
 "image": "tztcloud/livepeer-runner-live-transcode@sha256:<digest>", "command": [],
 "env": [{"name": "ZIO_RUNNER_HOST", "value": "0.0.0.0"}, {"name": "ZIO_RUNNER_ENCODER", "value": "h264_nvenc"}],
 "port": 9200, "gpus": "all", "shm_size": "", "cache_path": "", "mode": "persistent",
 "capacity": 1, "price_usd": "0.7125", "price_unit": "hour", "events_path": "", "envelope": ""}
```

- **`mode` is `persistent`**, and the price is by the hour: the relay meters
  each session from when the node reserves it to when it is released.
- **`capacity` is the sessions one server takes at once**: one, for an
  encoder that fills a GPU.
- **`gpus`** gives the container the server's GPUs, or as many as you name.
  That was enough for NVENC on the card it was tried on. On a server with no
  GPU, say `"gpus": "none"` and `libx264`: the same ladder, far slower.
- **`envelope`** comes from the runner's own registration tool, which
  computes its `deployment_revision` from the image's digest: leave it empty
  until you have run that.

Its test asks what the node's health check would. This runner answers 503
until a test encode has passed, so an instance enters rotation only once it
can encode. `transcode-test.json`:

```json
{"method": "GET", "path": "/healthz", "headers": [], "body_kind": "none", "body": "",
 "parts": [], "expect_status": 200, "expect_content_type": "application/json", "expect_contains": ["ready"],
 "expect_json": [], "expect_min_bytes": 0, "expect_stream": {"min_events": 0, "last_contains": ""},
 "timeout_ms": 5000}
```

Two things a live runner needs of a server that a single-request app does
not:

- **It must reach the node's public address.** The app makes its session's
  channels there and sends its media there, straight, not through the relay.
  A server that reaches `https://node.example.com` from inside a container
  needs nothing more. On one whose network blocks it, the agent answers for
  the node's name on the app's network and carries what the app sends
  through its tunnel, so the session works and its media costs the relay's
  bandwidth; the agent's log says so, `node_fallback_on`.
- **Its image is private**, so the server needs a login to its registry
  (below).

What has been seen, and what has not: this runner, started beside an agent
by hand, serves whole sessions through the node, the relay and a tunnel, in
a test (`make real-runner`, [the developer guide](../dev/README.md#a-real-runner)).
Started by an agent from the deployment above, it ran on a GPU and passed
its test. A session from an agent-started one has not yet been run.

### An image in a registry that wants a login

The agent pulls apps' images with the logins in `/etc/fleet-agent/docker` on
its server, which its command mounts read-only: a Docker client's config, kept
there and nowhere else. Fleet control and the relay never see it. To add one,
run `docker login` from the agent's own image, as root on the server, with a
token that may only pull:

```sh
sudo install -d -m 700 /etc/fleet-agent/docker
sudo docker run --rm -i --user 0 -v /var/run/docker.sock:/var/run/docker.sock \
  -v /etc/fleet-agent/docker:/root/.docker --entrypoint docker <the agent's image> \
  login --username <user> --password-stdin <registry> < pull-token.txt
```

`<registry>` is `docker.io` for Docker Hub. The agent needs no restart: its
next try at the deployment, within 30 seconds, pulls with the login; until
then its log says `desired_state_unapplied`, `no basic auth credentials`.
Log in from the agent's image and not with the server's own `docker login`:
the agent's image has no credential helper, so it writes the login where the
agent can read it, and a login another helper keeps would stop the agent
pulling anything.

This is for Docker running as root, as the agent's command is. Rootless
Docker's daemon works in a copy of `/etc` of its own: a login kept there is
not in the server's `/etc`, and is gone when the daemon starts again.

## 6. Open the console

The console listens on the host's 127.0.0.1:8081 and calls the API on
127.0.0.1:8080. From your own machine:

```sh
ssh -L 8080:127.0.0.1:8080 -L 8081:127.0.0.1:8081 you@your-host
```

Then open <http://127.0.0.1:8081> and sign in with your API token. To publish
the console and the API through Caddy instead, give each a name and a site
block in the `Caddyfile`, set the console's `FLEET_API_URL` and fleet
control's `console_origins` to those names, and limit who reaches them.

Give anyone else who operates the fleet a token of their own, not yours:

```sh
./fleet operator add alice
```

It is shown once. Alice signs in to the console with it, or puts it in
`FLEET_TOKEN` for the CLI, and does everything you do but add and remove
operators. `./fleet operator remove alice` takes it back at once, and
changes nobody else's. The console's Operators page does the same.

Fleet control records every change made through it, under the name of
whoever made it: `./fleet audit`, or the console's Audit log.

## 7. A node that charges

A node that charges needs its chain's RPC address, its account's keystore and
the keystore's password, each in a file only the node's user reads. Put them
in the `node-keys` volume, which only the node's container mounts, and give
each to that user:

```sh
for f in rpc-url keystore.json keystore.password; do
  docker compose run --rm --no-deps -T --user 0 --entrypoint install node \
    -o livepeer -g livepeer -m 600 /dev/stdin "/home/livepeer/keys/$f" < "$f"
done
```

`node.env.example` names those paths. The node keeps its payments database,
`payments.sqlite`, in another volume, `node-data`: the tickets it has won
and not yet redeemed. Put nothing secret there: a pool's redemption reader
mounts that volume to read the database.

Set the ticket's face value above what a redemption costs in gas. The node
redeems a winning ticket only if its face value is more than the
transaction's gas limit times its fee cap, twice the base fee plus the tip.
A ticket worth less waits, and is tried again, until gas is cheaper or the
ticket expires; the node's log then repeats `event=redemption_transition`
with `outcome=retryable` and names no error
([RELIABILITY](../docs/RELIABILITY.md#redemptions-one-payer-at-a-time)).

With the node's payments set in `node.env`, set in `.env`:

```sh
NODE_METRICS_URL=http://node:8936/metrics
```

The relay then reconciles, every minute, what it metered with what the node
charged, and warns `usage_drift` when they part, or `usage_unreconciled` when
it cannot read the node's metrics. Alert on both
([RELIABILITY](../docs/RELIABILITY.md#usage-against-what-the-node-charged)).
Leave it unset for a node that charges nothing: every minute of usage would
look like drift.

## Keeping it running

- **Upgrading.** Put the new release's `images.env` in `.env` in place of
  the last one's, from its first line to its last, then start the stack
  again, with the new tag in the address:

  ```sh
  release=https://github.com/Livepeer-Open-Pool/livepeer-fleet-management/releases/download/<the new tag>
  curl -fsSL "$release/images.env" > images.env
  sed -i '/^# images.env of /,/^# end of images.env/d' .env && cat images.env >> .env
  docker compose up -d
  ```

  That is all: fleet control then moves each server's agent to the new
  image, and no one goes to a server. It takes a
  quarter of the connected servers at a time: each stops taking sessions,
  finishes those it has, has its agent replace itself, and returns once its
  tests pass. A server is never taken while it alone serves a deployment
  others run. `./fleet agents`, or the Agent column of the console's servers
  page, shows each agent's image and how far it has got. An agent that does
  not come back with the image in fifteen minutes is left as it is, its
  server put back to work, and tried again an hour later; one that does not
  say what it runs (`does not say`) is never moved, and moves by hand: issue
  its server a new credential with `./fleet server credential gpu-1` and run
  the command that comes with it. Holding one of a server's instances keeps
  its agent where it is.
- **A new version of an app.** Put its deployment again with the new image:
  `./fleet deployment put chat.json`. Its instances move a quarter at a
  time, each once its sessions have finished, and return when their test
  passes. `./fleet rollouts`, or the console's deployments page, shows how
  many are done and where the others are. The last instance serving waits
  until another serves, so an image that fails its test leaves the app
  served by the old one: put the deployment again with one that works.
- **Backups.** Keep `secrets/`, `.env`, `node.env`, and the `control-data`
  volume: fleet control's database, and its signing key. Losing the signing
  key means starting every agent again. The `relay-state` volume holds the
  relay's registration and its usage not yet delivered; the `node-data`
  volume, the node's payments database, which holds the tickets it has won
  and not yet redeemed; and the `node-keys` volume, its keystore, the
  keystore's password and its RPC address.
- **Metrics.** Fleet control serves its metrics on `:9100` and the relay on
  `:9101`, as the node serves its own on `:8936`: on this host's own
  network, published nowhere. Scrape them from a Prometheus on that network
  (`fleet_default`), or publish the ports to where yours runs. An agent
  serves metrics only if you start it with `-e FLEET_METRICS_LISTEN=:9104`
  added to its command: nothing listens on a server unless you say so.
- **Traces.** None are sent unless you name a collector that takes OTLP over
  HTTP: add `"otlp_endpoint": "http://your-collector:4318"` to fleet
  control's and the relay's config in `compose.yaml` (and the pool's in
  `pool.yaml`), and `-e FLEET_OTLP_ENDPOINT=…` to an agent's command for a
  server of your own. A customer's `traceparent` is continued through the
  relay and the tunnel to the app
  ([RELIABILITY](../docs/RELIABILITY.md#traces)).
  [RELIABILITY](../docs/RELIABILITY.md#metrics) lists them, and what to
  alert on.
- **Settings.** [CONFIG.md](CONFIG.md) lists every setting of every binary,
  for when you change what `compose.yaml` sets.
- **Logs.** Fleet control and the relay log JSON, one event a line, with an
  `event` field: `docker compose logs relay`. The node logs `event=` fields in
  logfmt. [RELIABILITY](../docs/RELIABILITY.md) says what each failure looks
  like.
- **Outgrowing one relay.** The scaling stages say when, in what `make load`
  measured ([fleet-manager design](../docs/design-docs/fleet-manager.md#scaling)).
