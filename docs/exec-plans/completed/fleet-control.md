# Fleet control

Epic: `lfm-6sx`. Roadmap step 4. Closed 2026-11-07.

## Purpose

When this is done, an operator runs a fleet through the Control API alone.
They define a deployment and its price, add a server and get its credential
once, and the server comes online, runs what it is assigned, is tested, and
enters rotation. No relay or agent config names a server or a deployment, and
revoking a credential disconnects the server at once.

## Context

- [The Fleet Manager design](../../design-docs/fleet-manager.md): fleet control
  is the system of record for servers, credentials, deployments, prices,
  assignments and rotation; relays cache their config from it.
- [An operator's fleet](../../product-specs/operator-fleet.md): the journey and
  acceptance criteria this epic serves.
- [Carry-over](../../design-docs/carry-over.md): what ports from the
  go-livepeer pool. A map of that code, made for this plan, found:
  - **Desired state** (`pool/internal/compose`): a deterministic compose file
    per server, signed with Ed25519 over a domain-separated string (server id,
    issue time, file), checked by the agent against an allowlist that refuses
    anything reaching outside the containers. The agent applies it with
    `docker compose up`, keeps running the last good file when the pool is
    unreachable, and reports containers and GPUs.
  - **Tests** (`pool/internal/core/testspec.go`): a request and checks (status,
    content type, contains, JSON paths, minimum bytes, SSE events, timeout),
    run every 10 minutes; a pass ends probation, three failures suspend, three
    passes reinstate; operators can hold an instance.
  - **Rotation** lived on the forked node; here it is fleet control's.
  - **The known defect**: revoking a credential evicted nothing, because the
    fork checked credentials only when an instance registered.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| Fleet control: deployments, servers and credentials through the Control API | `lfm-6sx.1` | — |
| Relays take their config from fleet control | `lfm-6sx.2` | `lfm-6sx.1` |
| A server's Compose file, generated, checked and signed | `lfm-6sx.3` | `lfm-6sx.2` |
| Fleet control signs each server's desired state; relays hand it to the agent | `lfm-6sx.10` | `lfm-6sx.3` |
| The agent runs what fleet control assigns it | `lfm-6sx.11` | `lfm-6sx.10` |
| A deployment's test, ported from the fork | `lfm-6sx.4` | `lfm-6sx.2` |
| Rotation per instance: the fork's rules, holds and test results | `lfm-6sx.7` | `lfm-6sx.4` |
| Relays test the instances connected to them | `lfm-6sx.9` | `lfm-6sx.7` |
| Tests that upload files | `lfm-6sx.8` | `lfm-6sx.4` |
| Rollouts: a new version reaches servers a few at a time | `lfm-6sx.5` | `lfm-6sx.11` |
| Retire a server gracefully | `lfm-6sx.6` | `lfm-6sx.9` |

## Decision log

- **2026-11-06. SQLite in pure Go** (`modernc.org/sqlite` v1.61.0), so every
  image still builds without cgo. Migrations are embedded SQL files, each
  applied once and recorded. Foreign keys on, WAL, immediate transactions.
- **2026-11-06. Every change raises one revision number**, in the same
  transaction, so a relay can ask whether anything changed since it last
  looked.
- **2026-11-06. A credential is 32 random bytes in hex**, shown once; fleet
  control keeps its SHA-256, which is what relays compare.
- **2026-11-06. The Control API parses every body with the generated
  contracts** and maps them to fleet control's own values in one file
  (`runtime/convert.go`). The `fleet` module requires `contracts` through a
  `replace` to `../contracts`, so images copy both.
- **2026-11-06. The generator learned lists of strings** with a pattern or an
  enum (a server's deployments).
- **2026-11-06. A new server starts out of rotation**; tests put it in
  (`lfm-6sx.4`). Superseded below: rotation belongs to each instance.

- **2026-11-06. Relays follow fleet control with a long poll** (`lfm-6sx.2`):
  `GET /v1/relay/config?after=<revision>` answers as soon as the state is past
  the relay's revision, or after 30 s with the same one, so a revoked
  credential reaches every relay at once without a broker. Relays present one
  shared relay token, kept by fleet control as its SHA-256.
- **2026-11-06. A relay keeps its last catalog in its state directory** and
  serves it, after a restart, until fleet control answers.
- **2026-11-06. A tunnel is joined with the credential it opened with.** When
  a catalog drops that server or changes its credential, the relay closes the
  tunnel and drops its sessions at once: the fork's known defect, fixed.
- **2026-11-06. The local stack seeds fleet control through its own API**
  (`tools/devseed`), as an operator would, and writes each server's credential
  for its agent. `make up` and the contract test start everything but the
  agents, seed, then start the agents.
- **2026-11-06. A deployment's test is a resource of its own**
  (`lfm-6sx.4`), at `/v1/deployments/{id}/test`, because every field of a
  contract is required and a deployment may have no test. Relays get the
  tests as a list beside the deployments. The test and its checks live in
  `fleet/internal/apptest/types`, which fleet control and relays both import.
- **2026-11-06. A test's contract has no maps and no optional parts**: its
  headers are a list of names and values, and its stream check is always
  there, asking nothing while `min_events` is 0. A test may wait at most five
  minutes for its answer; the fork set no limit.
- **2026-11-06. Rotation belongs to each instance** (`lfm-6sx.7`), a server's
  assignment to a deployment, as it belonged to each runner in the fork. A new
  instance is on probation. Fleet control applies the fork's rules as the
  operator's own (a pass ends probation; three failures in a row take an
  instance out; three passes bring it back), with the fork's defaults, not yet
  configurable. An operator holds an instance anywhere, and the pool's trust
  policy will do the same; releasing a hold restarts the counts. Reassigning
  a server keeps the rotation of what it keeps.
- **2026-11-06. Relays report test results with ids they choose**, so a
  report sent twice is counted once. Only a change of rotation raises the
  revision, since that is all relays need. Results are kept two weeks.
- **2026-11-06. Until relays run tests (`lfm-6sx.9`), the local stack holds
  its instances in rotation**, as an operator would by hand. Superseded below:
  the stack's deployments have tests.
- **2026-11-06. Relays run the tests, not fleet control** (`lfm-6sx.9`). The
  design had fleet control ask the relay holding a server to test it, but
  only the relay knows when a server connects, and fleet control has no
  channel to relays except their long poll. So each relay tests the
  instances connected to it when the server connects and every 10 minutes
  (the fork's interval, fixed for now), and reports; fleet control still
  decides rotation. A test goes straight to the app over the tunnel, under
  `/d/<deployment>/`, without the node, so nobody pays for it and no session
  is opened. Answers are read as the fork's prober read them: the first
  16 MB, and the last 64 kB of a longer one.
- **2026-11-06. The local stack tests its instances**: every deployment has a
  test the fake app passes, and a `broken` deployment's test asks for
  something the fake app does not have, so its instance stays on probation.
- **2026-11-06. Relays report the servers connected to them** (`lfm-6sx.6`),
  every 5 seconds, with the sessions bound to each and the revision they
  serve. Fleet control shows the relay and sessions on each server, and
  forgets a report 20 seconds old. Only a relay knows a server's sessions,
  so retiring a server holds its instances out of rotation and waits for a
  report, from a relay serving the revision that began the retirement, of no
  session on it; a server no relay has reported for 20 seconds since then is
  connected to none and is removed too. Removal revokes its credential, so
  the relay closes its tunnel at once.
- **2026-11-06. A server's Compose file holds only its apps** (`lfm-6sx.3`).
  The fork ran a tunnel container beside each app; here the agent holds the
  server's one tunnel, so each app runs alone on a network of its own, and
  labels name its deployment and port, inside the signature, for the agent
  to route by. The signature covers `lfm-desired-state-v1`, the server id,
  the issue time and the file. Keeping the signing key is fleet control's
  (`lfm-6sx.10`), so the shared package does no I/O.
- **2026-11-06. Relays carry each server's desired state in their catalog**
  (`lfm-6sx.10`). Fleet control signs every server's file into each answer to
  a relay's long poll, so a change of assignment or deployment reaches the
  agent at the revision that made it, with no channel of its own. A relay
  hands an agent its state, as a PUT of `/fleet/desired-state` over the
  tunnel, when the server connects and when the generation changes; the agent
  answers 204, or 400 or 409 with why it refused, and a state not taken is
  sent again 5 seconds later. An agent refuses a state older than the one it
  runs, so a relay serving a cached catalog cannot roll it back.
- **2026-11-06. Deployments gain what a container needs**: command,
  environment, GPUs (all, none or a number), shared memory and a cache path.
  The cache volume is named after the deployment, so a new image keeps the
  model files.
- **2026-11-06. The agent runs in a container with the Docker socket**
  (`lfm-6sx.11`), as the fork's did. Given `compose_project`, it applies each
  state it accepts with `docker compose up --remove-orphans`, removes the
  networks the file dropped (Compose does not), puts its own container
  (`agent_container`) on each app's network and routes to
  `http://app-<deployment>:<port>` by Docker's DNS; a refused state is applied
  again every 30 seconds. An agent on the host itself, not in a container, is
  not supported yet. A deployment the config's `apps` name still goes there,
  so the stack's other servers keep their apps until `apps` goes.
- **2026-11-06. Relays test an instance not in rotation every 30 seconds**,
  and one in rotation every 10 minutes: a new instance's app may still be
  pulling when its server connects.
- **2026-11-06. The local stack has a registry and a third server**: `dev/up.sh`
  pushes the fake app to the registry, so `gpu-3`'s desired state pins it by
  digest, and `gpu-3`'s agent runs it with this machine's Docker.
- **2026-11-07. A deployment's spec is its version** (`lfm-6sx.5`): image,
  command, environment, GPUs, shared memory and cache path. Each instance
  keeps the spec its server was last given, and its desired state is built
  from that, so changing a deployment changes nothing until a rollout moves
  each instance. A rollout runs the fork's rule in fleet control every
  5 seconds: a quarter at a time, at least one, idle first; held out of
  rotation, given the new spec once a relay that knows it was held reports
  no session on that instance, and done when its test puts it back in
  rotation, or after 15 minutes. Relays now report sessions per instance.
  The fork's version deadlines and its "outdated" suspension do not carry
  over: an instance runs only what fleet control signed for it.

## Surprises

- **2026-11-06.** The relay had refused a server with no deployments; fleet
  control adds servers before assigning them, so that rule went.
- **2026-11-06.** The generator wrote `CredentialSha256`; it now knows the
  `SHA256` initialism.
- **2026-11-06.** `docker compose up --remove-orphans` removes the containers
  of a service a file drops, but not its network; the agent removes those
  itself. And `down` cannot remove a network the agent's own container is
  still on, so the agent leaves an app's network before the app goes.
- **2026-11-07.** A relay tests a server as soon as it connects, before its
  agent has pulled and started its apps, so the first test of a new instance
  fails; instances out of rotation are tested every 30 seconds for that.
- **2026-11-07.** On rootless Docker the socket is `$DOCKER_HOST`, not
  `/var/run/docker.sock`; the stack and the contract test mount whichever the
  machine uses.

## Outcome

Closed 2026-11-07, with roadmap step 4 done. Twelve pull requests (#20, #22 to
#30) made fleet control the system of record that drives the relays and the
agents, ported from the fork where the fork had it:

- **The Control API** keeps deployments with their prices and container specs,
  servers and their credentials (shown once, kept as SHA-256), assignments,
  each deployment's test, each instance's rotation and holds, and retiring
  servers, on SQLite. Relays follow it by long poll, so a revoked credential
  closes its tunnel at once.
- **Tests and rotation.** Relays send each deployment's test straight to the
  apps on their servers and report the results; fleet control applies the
  fork's rules (a pass ends probation, three failures take an instance out,
  three passes bring it back), and relays count capacity and place sessions
  only on instances in rotation.
- **Signed desired state.** Fleet control signs each server's Compose file
  with its Ed25519 key; relays carry it to the agent, which checks the
  signature, the server, the time and its allowlist, keeps it, and runs it
  with Docker Compose, routing to the apps it started.
- **Rollouts and retirement.** A deployment's new spec reaches its instances a
  quarter at a time, each drained first; a retired server finishes its
  sessions and is then removed.

The contract test proves each against the pinned node: 18 subtests, with a
third server whose agent runs the fake app from its signed state, through a
local registry.

Open threads, each a bead or noted here:

- Tests that upload files (`lfm-6sx.8`) came after the epic closed: fleet
  control keeps the files, by their content, and relays fetch them.
- The stack's first two servers still serve the apps their config names; the
  agent's `apps` goes once nothing needs it.
- An agent outside a container cannot reach its apps by name yet, and apps
  the agent starts are not pointed at its fallback listener for the node's
  hostname yet (from the live-video plan).
- Rotation rules and the test interval are the fork's defaults, not settings.
- One contract-test flake: a killed relay once did not start again
  (`lfm-kfz`).
