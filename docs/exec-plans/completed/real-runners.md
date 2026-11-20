# Real runners

Epic: `lfm-14l`.

## Purpose

Everything the Fleet Manager has served is a fake app, written here to
answer as an app would. This plan proves it with real ones. When it is done:

- **A real live runner serves sessions through it**, and a test anyone with
  the runner's image can run says so: mux-concept's live-transcode runner,
  one ffmpeg per session, reading a live source from a Trickle channel and
  writing an H.264 ladder to others.
- **A member's server serves that session too**: from the container its
  agent started from signed desired state, on its GPU, whether or not its
  network lets it reach the node.
- **vLLM answers chat completions through it on a real GPU host**, installed
  from `deploy/` at a release, as an operator would.
- **The guide says how**, with the runner as its worked example.

The operator chose the two runners and their order on 2026-11-19.

## Context

- [The Fleet Manager design](../../design-docs/fleet-manager.md): the relay
  is the runner the node knows; the app is a container on a GPU server, which
  the agent reaches for it.
- [The media path](../../design-docs/media-path.md): a live session's media
  goes straight from the app to the node's public address, and through the
  server's tunnel only when the server cannot reach it.
- [The live runner standard](../../references/live-runner-standard/SPEC.md),
  pinned at v0.3.0.
- [Quality score](../../QUALITY_SCORE.md): live sessions are "contract-tested
  with a fake live app; no real live runner tested yet".
- The runners, which are not in this repository:
  - **live-transcode**, in the operator's `livepeer-mux-concept`
    (`runners/live-transcode`; image `tztcloud/livepeer-runner-live-transcode`,
    private on Docker Hub, built by `deploy/production/runner.Dockerfile`).
    Capability `live-transcode`, persistent, priced by the hour. It is a
    plain HTTP app: it registers with nothing, and makes each session's
    channels on the node from the session's headers, with the Python SDK
    (`livepeer-python-gateway`). `/healthz` answers 503 until a test encode
    passes. It encodes with NVENC, or with libx264 where there is no GPU.
  - **vLLM**, as `inference-gateway`'s live-runner bundle runs it: upstream
    `vllm/vllm-openai`, capability `chat`, single requests, streamed. Its
    supported configuration is a 27B model on a 32 GB card.
- No runner on this machine does `live-video-to-video`.

### What a trial showed, 2026-11-20

Before this plan was written, the live-transcode runner was run on the local
stack, built from mux-concept at its head, unchanged.

- **As an app the server's operator started** (beside `gpu-1`'s agent, on
  networks that reach the node): fleet control's test of `/healthz` put it in
  rotation, the node listed `relay-1-transcode`, and a customer using the
  runner's own SDK ran a whole session through the node, the relay and the
  tunnel. Start answered 201 with six channels; four renditions came back
  with nine segments each, a 1080p segment was H.264 with AAC, and each
  segment was on its channel 0.3 to 0.4 s after its source was fed. The relay
  metered 13.085 s, and fleet control showed it at the deployment's price.
  Nothing in the Fleet Manager had to change.
- **From signed desired state** (`gpu-3`, whose agent runs what fleet control
  signs): the agent pulled the image, started it with the GPU
  (`gpus: all`), and it passed its test encoding with NVENC on this
  machine's GTX 1650. A session then failed at its start, as expected there:
  the app's own network does not resolve the test stack's name for the node.
  On a real server that name is in public DNS; in a test, and on a server
  whose network blocks the node, there is nothing to carry it (`lfm-ltz`).

### The vLLM run, 2026-11-20

A record of one run by hand, not a test anyone can repeat.

**What ran where.** The orchestrator's side was installed from `deploy/` on
one machine, as the guide says, with main's images (`9ff6d94`) built there
under the release's names and Caddy's own authority for certificates: the
pinned node, fleet control, the relay. The GPU server was another machine on
the same network, with an RTX 5090, where the operator's own vLLM already
served `Qwen3.8-27B-AWQ-INT4` to other users: upstream
`vllm/vllm-openai`, the configuration inference-gateway supports. That
container was not touched. One container was added beside it, on its Docker
network: the fleet agent, as a user of no privilege, with no Docker socket
and no published port, its config naming the vLLM as an app the server's
operator started. It was removed afterwards, with its image and its files.

**What was seen.**

- The agent opened its tunnel over QUIC across the network. Fleet control's
  test of `/health` passed through it in 15 ms and put the instance in
  rotation, and the node offered `relay-1-chat`.
- A chat completion came back in 108 ms, from a new TLS connection to the
  node each time. Ten in a row all answered, rightly, in 91 to 109 ms each.
  The same request made inside the vLLM's own container took 42 ms.
- A streamed completion arrived as it was generated: 113 events from 87 ms
  to 1.5 s, and a longer one 584 events over 7.1 s, 582 tokens, with never
  more than 38 ms between two events, each ending in `[DONE]` with its
  usage. Nothing on the way held the stream back.
- With the deployment's capacity at two, four requests at once got two
  answers and two refusals from the node, `runner at capacity`, in 42 ms.
- The relay saw every session reserved and released, and fleet control's
  usage showed the requests at the deployment's price within a minute:
  fourteen, 0.028 USD, when it was read.
- The relay logged one warning, for a probe of mine that carried no
  credential; the agent logged none. The other services' logs were not
  read for warnings.

**What it does not show.**

- vLLM started by an agent from desired state on that card: the running
  one held it. The runner that was started that way, on a GPU, is the
  live transcoder above.
- A release: the images were main's, built by hand. No tag after `v0.1.0`
  exists yet.
- A server across the internet, a private image pulled by an agent
  (`lfm-zuy`), a paid session, tool calls, or reasoning: the requests
  turned thinking off, to be light on a model others were using.

## Approach

Each row is one pull request.

| Pull request | Bead | Needs |
| --- | --- | --- |
| This plan | `lfm-14l.1` | — |
| A contract test serves a session from the real runner | `lfm-14l.2` | — |
| The fallback media path reaches apps run from desired state | `lfm-ltz` | — |
| A real session from desired state, in an install | `lfm-14l.3` | `lfm-ltz` |
| The guide says how to run a real runner | `lfm-14l.4` | `.2` |
| The local stack's third agent reaches the trace collector | `lfm-14l.5` | — |
| The live runner standard at v0.3.0 | `lfm-ale` | — |
| vLLM on a real GPU host: the record of the run | `lfm-14l.6` | `lfm-ale`, a host |
| The outcome | `lfm-14l.7` | all above |

**The test of a real session** is a contract test that needs an image this
repository cannot build or pull in CI: the runner's source is in another
repository and its image is private. So it is opt-in. It runs when
`LFM_LIVE_TRANSCODE_IMAGE` names an image the machine's Docker has, and is
skipped otherwise, saying how to run it; `make real-runner` runs it, and
`make check` does not. The customer in it is the runner's own SDK, run from
the runner's image, which also holds ffmpeg to make the source and to read a
rendition back: what a gateway uses, and nothing more to install.

**The fallback for desired-state apps** is what `lfm-ltz` asks for and the
design already describes: the agent answers for the node's name on the
networks of the apps it runs, and carries what they send through its tunnel.
It is here because the member's path cannot be tested without it. It is
also the one step the operator did not name; it can be cut, and then the
install's test of a real session goes with it.

**The install's test** then runs the same session from `deploy/`, with the
runner as a deployment a server's agent starts. A test stack's certificate
is signed by no public authority, and a deployment has no way to mount a
file, so the test puts the authority in the deployment's cache volume and
names it in the app's environment. Where the machine has an NVIDIA GPU the
deployment asks for it, and the test wants NVENC.

**vLLM** needs a host with a card that holds its model, which this machine's
4 GB is not. It is installed from `deploy/` at a release, by hand, with what
was run and seen kept in the repository: a record, not a repeatable test.
The standard's v0.3.0 comes first, since the bundle declares its chat
profiles.

## Decision log

- **2026-11-19. Live-transcode first, then vLLM on a real GPU host.** The
  operator's choice, over a chat engine on a CPU in CI.
- **2026-11-20. The runner is not changed, and not copied here.** It is the
  operator's product in another repository. A fault found in it is reported
  there.
- **2026-11-20. The real-runner tests are opt-in.** CI has neither the image
  nor a GPU. A test that is skipped in CI proves nothing by itself, so the
  quality score will say when it was last run, on what, and by whom.
- **2026-11-20. The customer in the tests is the runner's SDK.** Writing a
  Trickle client of our own would test our client against the runner, not
  the system against what gateways run.

- **2026-11-20. The agent decides whether to carry, by trying the node.**
  The design said the fallback is per server and did not say who chooses.
  An operator would have to know each member's network; a member would
  have to be asked. The agent tries the node's address with each state and
  carries only where the node does not take the connection. The cost: a
  server that begins to reach the node goes on being carried, since an
  agent that answers for the node's name cannot ask where the node is,
  until its container is made again or it runs no app.
- **2026-11-20. The node's address comes in the signed state, not in the
  command that starts an agent.** Agents already running get it at their
  next state, and it is the operator's key that says which name an agent
  may answer for.
- **2026-11-20. The agent answers for the name by joining the app's network
  under it.** Docker names a container on a network only as it connects, so
  an agent that begins or stops carrying leaves each network and joins it
  again, and loses its connections to that app for a moment.

- **2026-11-20. The vLLM run used the operator's running vLLM, as an app
  its operator started.** The plan said vLLM installed from `deploy/` at a
  release. The host the operator named had its card full of a model in
  use, and stopping that to start our own would have proved less than it
  cost. So the orchestrator's side was installed from `deploy/` and the
  GPU server got an agent beside the model that was there.

- **2026-11-20. The install's real session is a test of its own, and its
  server cannot reach the node.** It runs only with the runner's image, so
  it cannot be a part of the install's test that `make check` runs. Its
  server's agent is told the node's name leads to the server itself, which
  no app answers, so the session goes through the agent's tunnel: the path
  a member whose network blocks the node depends on, and the one a test
  could not take before `lfm-ltz`.

## Surprises

- **2026-11-20. It worked unchanged.** The fake app had been written to do
  what the standard asks of a live runner, and the real one, on the SDK,
  asked nothing more of the relay, the tunnel or the node.
- **2026-11-20. So did vLLM.** Streamed and plain, through a tunnel between
  two machines, with nothing changed for it.
- **2026-11-20. An agent that answered for the node took itself for the
  node.** The first version tried the node's address with each state. Once
  the agent had joined an app's network under the node's name, that name
  led to the agent's own listener, the try succeeded, and the agent stopped
  carrying; at the state after, it started again. Every run here happened
  to end on a state that carried, so `make check` passed; CI caught it,
  because there the test also read a log line the agent writes only when a
  connection closes. The agent now never takes an address of its own for
  the node's, and the contract test fails if an agent that carries stops.
  The first version was merged before the fix was pushed (#168), so the
  fix is a pull request of its own (`lfm-cxu`), and main ran with the
  defect for the hours between.

## Outcome

Done on 2026-11-20, in one day, in ten pull requests: #160, #161, #163,
#164, #166, #168, #169, #170, #171 and this outcome's.
Each thing the purpose names is true, with the limits below:

- **A real live runner serves sessions through the Fleet Manager.**
  mux-concept's live-transcode runner, unchanged, ran whole sessions in two
  tests anyone with its image can run (`make real-runner`): as an app a
  server's operator started (#161), and from a server's signed desired state
  in an install from `deploy/`, on a GPU with NVENC, through the agent's
  tunnel (#171).
- **A member's server serves it too, whether or not it reaches the node.**
  An agent whose server does not reach the node's public address answers for
  its name on its apps' networks and carries their connections there (#168,
  fixed in #170). It was the one change the Fleet Manager itself needed: the
  runner asked nothing of the relay, the tunnel or the node that the fake app
  had not.
- **vLLM answered chat completions through it on a real GPU host**, a 27B
  model on an RTX 5090 on another machine, streamed and plain, with capacity
  held and usage booked (#169). It parted from the plan: the operator's own
  running vLLM, named as an app its operator started, and main's images, not
  a release.
- **The guide says how**, with the live transcoder as its example (#166).

What went wrong on the way, and stays written in Surprises: #168 was merged
with a defect its own CI run had found, because the fix was committed and not
yet pushed; main ran with it for half an hour until #170. Several tests
written before this plan proved to depend on the machine's speed, and failed
here under other projects' load; five were fixed (#156, #157, #158, #162,
#165) and the rest are beads.

Open threads, each a bead or noted here:

- **The real-runner tests run only where someone has the runner's image**,
  which is private, so CI never runs them. The quality score says when each
  last ran, on what, and by whom; nothing makes anyone run them again.
- **A private image cannot be pulled by an agent** (`lfm-zuy`): it has to be
  on the server already.
- **An agent that carries goes on carrying** until its container is made
  again or it runs no app, even if its server comes to reach the node.
- **No release has any of this.** `v0.2.0` is named in the install and not
  tagged.
- **vLLM has not been started from desired state on a GPU**, and no server
  across the internet has served a session.
- **The registry takes pushes from anyone** (`docs/SECURITY.md`).
- Tests that fail on a loaded machine: the relay's crash tests when a restart
  outlasts the node's window (`lfm-eg1`), the public site's image (`lfm-kgx`),
  a site image's port (`lfm-a0j`); and the install's agent move that once
  stalled (`lfm-42n`).

