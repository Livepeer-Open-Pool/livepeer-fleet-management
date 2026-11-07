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
| `agent3` | Server `gpu-3`'s agent, which names no app in its config: it runs the apps of the desired state fleet control signs for it, with this machine's Docker (it mounts the Docker socket and runs as root), as Compose project `<project>-gpu-3`, joins their networks and routes to them. It serves deployment `applied`, the fake app from `registry`: `curl <node>/apps/relay-1-applied/app/hello` | — |
| `registry` | A registry `dev/up.sh` pushes the fake app to, so a desired state can pin its image by digest; this machine's Docker pulls it from here for `gpu-3` | the registry port |
| `agent-tcp` | The same agent with a QUIC address that leads nowhere, so it falls back to TCP. Only the contract test starts it (profile `fallback`) | — |
| `fakeapp` | A stand-in app container on the server's own network, which also reaches the node's public address: `/healthz`; `POST /v1/live/start`, which starts a live session as a live runner does, creating a channel and publishing to it; `/v1/live/events`, where the relay tells it of its sessions (`GET ?session=` lists what it was told); and a JSON echo of every other request with its headers. `curl <node>/apps/relay-1-echo/app/hello` reaches it through node, relay and tunnel | the fake app port, for poking it by hand |
| `victoriametrics` | Metrics, scraping each service in `victoria-metrics-scrape.yaml` every 5 s | the metrics port |
| `victorialogs` + `vector` | Logs of every container in this project; JSON log fields become queryable fields | the logs port |
| `jaeger` | Traces: OTLP over HTTP in, query API out | the traces port; OTLP on its own |

The pool and its redemption reader join the stack with `lfm-clp`.

Four networks stand for where each part runs. `default` is the node's
private network, which the relay shares; `wan` is the internet between the
relay's tunnel endpoint and the agents that dial it; `public` is the internet
between servers and the node's public HTTPS address; `server` is a GPU
server's own network. The relay is on neither `public` nor `server`, so it
cannot reach the fake app except through the agent's tunnel. A second server's
network, `server2`, reaches neither the node nor the internet.

Logs, metrics and traces are the Compose profile `observability`, which the dev
scripts always turn on. The contract tests (`make contract`) start the node,
the relay, the agents, the fake apps and the registry, as a project of their
own on free ports, and remove it afterwards, with what `gpu-3`'s agent ran.

## Commands

```bash
make up                      # start, or update after a change; prints the addresses
dev/q urls                   # the addresses again
dev/q status                 # the containers
dev/q node /discovery        # GET any path on the node
dev/q metrics 'up'           # MetricsQL, e.g. 'livepeer_runners' or 'rate(livepeer_http_requests_total[1m])'
dev/q logs 'container_name:~"node" _time:10m'   # LogsQL; JSON fields too: 'event:request'
dev/q logs 'event:session_released'            # the sessions the relay saw end
dev/q traces fleet-relay     # the last hour of a service's traces
make down                    # stop and delete the data
```

Answers are JSON, for agents to parse.

The fleet CLI drives the stack's fleet control as an operator would:

```bash
. dev/lib.sh   # LFM_CONTROL_PORT and LFM_API_TOKEN
FLEET_API_URL=http://127.0.0.1:$LFM_CONTROL_PORT FLEET_TOKEN=$LFM_API_TOKEN go run ./fleet/cmd/fleet servers
```

So does the fleet console, at <http://127.0.0.1:5173>; sign in with
`$LFM_API_TOKEN`. The stack's fleet control allows that origin.

```bash
FLEET_API_URL=http://127.0.0.1:$LFM_CONTROL_PORT pnpm -C web/apps/fleet-console dev
```

The pool does not run in the stack yet (`lfm-clp`). The admin site runs
against pools you start, each with `http://127.0.0.1:5173` in its
`sites.origins`; `POOL_REGIONS` lists them for its `/config.json`:

```bash
POOL_REGIONS='[{"id":"us-east","name":"US East","api":"http://127.0.0.1:8090"}]' pnpm -C web/apps/admin dev
```

The member site runs the same way, with `pnpm -C web/apps/member dev`; each
pool must also list its host, `127.0.0.1:5173`, in `sign_in.domains`.

The public site builds to files and serves them:
`SITE_CONFIG='{"regions":[…],"member_site":"http://127.0.0.1:5174","origin":"http://127.0.0.1:4173"}' pnpm -C web/apps/marketing dev`,
on <http://127.0.0.1:4173>, with each pool listing that origin in `sites.origins`.

Their browser tests start two such regions of their own:
`pnpm -C web/apps/admin e2e`, `pnpm -C web/apps/member e2e` and
`pnpm -C web/apps/marketing e2e`, as
`make web-browser` does.

## How it is kept apart

`tools/cmd/devenv` writes `dev/.state/env` the first time: the project name
(`lfm-` and 8 hex digits from the worktree's path), a block of 10 free ports
between 20000 and 24000, a fresh bootstrap secret, and fleet control's API
token and relay token. Later runs reuse the file, because the stack itself
holds those ports; delete it to choose again. A file written before a service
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

## Requirements and known differences

- Docker with Compose 2.23 or later. Rootless Docker works: the scripts take
  the socket from `DOCKER_HOST`.
- Vector reads container logs from the Docker socket, so it sees only
  containers started after it; the other services wait for it.
- VictoriaMetrics answers with data scraped a second ago (`-search.latencyOffset=1s`),
  not its default 30.

## Releasing the fleet agent

Pushing a version tag, such as `v0.1.0`, publishes the fleet agent's image as
`ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0`
(`.github/workflows/release.yml`), built from `dev/agent.Dockerfile`. The
first push creates the package private: make it public in the organization's
package settings, so servers can pull it. Then name it in fleet control's
config, with the relays' public addresses, and every new credential comes with
the command that starts the agent:

```json
"agent": {
  "image": "ghcr.io/livepeer-open-pool/fleet-agent:v0.1.0",
  "relay_url": "wss://relay.us-east.example.com/tunnel",
  "relay_quic": "relay.us-east.example.com:443"
}
```
