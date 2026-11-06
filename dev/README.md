# The local stack

`make up` starts the whole system for this git worktree; `make down` stops it
and deletes its data. Each worktree gets its own Compose project, its own block
of ports and its own runner bootstrap secret, so several worktrees, and several
agents, can run at once.

## What runs

| Service | Is | Local address (`dev/q urls`) |
| --- | --- | --- |
| `node` | `livepeer/node`, pinned, off-chain, taking only dynamic registrations | the node port; metrics on the next one |
| `fakeapp` | A stand-in app container: `/healthz`, and a JSON echo of every other request with its headers | the fake app port |
| `relay` | A relay (`fleet/cmd/fleet-relay`, configured by `relay.json`) registering the fake app as `relay-1-echo`; `curl <node>/apps/relay-1-echo/app/hello` reaches it through the node. Its runner credential survives restarts in the `relay-state` volume | the relay port |
| `victoriametrics` | Metrics, scraping each service in `victoria-metrics-scrape.yaml` every 5 s | the metrics port |
| `victorialogs` + `vector` | Logs of every container in this project; JSON log fields become queryable fields | the logs port |
| `jaeger` | Traces: OTLP over HTTP in, query API out | the traces port; OTLP on its own |

Fleet control, fleet agents and the pool join the stack as they are built.

Logs, metrics and traces are the Compose profile `observability`, which the dev
scripts always turn on. The contract tests (`make contract`) start only the
node, the fake app and the relay, as a project of their own on free ports, and
remove it afterwards.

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

## How it is kept apart

`tools/cmd/devenv` writes `dev/.state/env` the first time: the project name
(`lfm-` and 8 hex digits from the worktree's path), a block of 10 free ports
between 20000 and 24000, and a fresh bootstrap secret. Later runs reuse the
file, because the stack itself holds those ports. Delete it to choose again.
A file written before a service existed gains that service's port from its
own block. The relay reads the bootstrap secret from a Compose secret file,
never from its environment.
Every port listens on 127.0.0.1 only.

## Requirements and known differences

- Docker with Compose 2.23 or later. Rootless Docker works: the scripts take
  the socket from `DOCKER_HOST`.
- Vector reads container logs from the Docker socket, so it sees only
  containers started after it; the other services wait for it.
- VictoriaMetrics answers with data scraped a second ago (`-search.latencyOffset=1s`),
  not its default 30.
