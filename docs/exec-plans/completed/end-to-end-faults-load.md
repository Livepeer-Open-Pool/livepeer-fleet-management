# End to end, faults and load

Epic: `lfm-c2w`. Roadmap step 8.

## Purpose

When this is done, three claims the earlier steps could not make are tested:

- **Money moves for real.** A nightly run on a devnet has a customer pay a
  node through its signer, the node redeem the winning tickets, the week close,
  and Alice's address receive exactly her share. Every piece runs as it
  would in production: Livepeer's own contracts, the pinned node as a paid
  orchestrator, and the fleet agent's published image on a server.
- **Faults are survived.** Every fault the testing strategy names has a test
  in `make contract`.
- **The scaling stages have numbers.** `make load` measures what one relay
  carries, and the stages say when to move on in those measurements, not
  guesses.

## Context

- [Testing strategy](../../design-docs/testing-strategy.md): the end-to-end,
  faults and load rows this step fills.
- [Fleet Manager, scaling](../../design-docs/fleet-manager.md#scaling): the
  three stages, each waiting for a measured trigger.
- [Reliability, limits](../../RELIABILITY.md#limits): the node's own limits,
  and the promise that targets come from the load tests.
- [Settlement](../../design-docs/settlement.md): the pot is what the node
  redeemed, read by the redemption reader from the node's own database.
- The node's references: [chain commands](../../references/livepeer-node/chain.md)
  (accounts, staking, registration, TicketBroker funding) and the
  [remote signer](../../references/livepeer-node/signer.md), which needs a
  Controller and an ETH/USD feed, both Arbitrum One's by default.
- What exists to build on:
  - `make contract` runs the relay against the pinned node off-chain, with a
    fake app, and the pool against a dev chain for its payouts.
  - `make journey` runs the sites and the payout on anvil, with a relay's
    usage report standing in for the node.
  - `livepeer/node` tests its own chain code against a fake chain, so there
    is no devnet to borrow. Livepeer's
    [protocol](https://github.com/livepeer/protocol) repository deploys its
    contracts with hardhat-deploy to any chain at `127.0.0.1:8545`, anvil
    included.

## Approach

| Pull request | Bead | Needs |
| --- | --- | --- |
| A devnet: Livepeer's contracts on anvil, from a pinned protocol commit | `lfm-c2w.2` | — |
| A paid node on the devnet | `lfm-c2w.3` | `.2` |
| A customer pays through the node's signer, and winning tickets are redeemed | `lfm-c2w.4` | `.3` |
| The pool's clock can run ahead, on a test chain only | `lfm-c2w.9` | — |
| The local stack gives members a working agent command | `lfm-c2w.10` | — |
| The end-to-end run, nightly | `lfm-c2w.5` | `.4`, `.9`, `.10` |
| The faults the testing strategy names, each tested | `lfm-c2w.6` | — |
| `make load`: what one relay carries | `lfm-c2w.7` | — |
| Set the scaling triggers from what `make load` measured | `lfm-c2w.8` | `.7` |

**The devnet** is anvil with the protocol's contracts deployed by their own
scripts, from a commit pinned as the node's image is. Deploying takes
minutes, so the image keeps anvil's state once deployed and starts from it.
The signer and the node price in USD, so the devnet also has a stand-in
ETH/USD feed at a fixed price, which keeps every amount exact.

**The paid node** is the pinned image with a chain config: its account
funded and bonded, registered as an orchestrator and active in the current
round, which the test initializes. The relay registers with it as it does
off-chain. The signer's account has a TicketBroker deposit and reserve.

**Paying and redeeming.** A client pays for a single-shot request and a live
session through the signer. On the devnet every ticket wins, so a short run
redeems a few; the redemption reader reads them from the node's database as
in production.

**The end-to-end run** puts everything together: the agent's published image
on a server container, fleet control, a relay, and the pool with its API. It
takes longer than the 20 minutes CI gives `make check`, so a scheduled
workflow runs it nightly. It fails when Alice's payment is a wei away from
the settlement rule applied to what the node redeemed.

**Faults.** The strategy names five. Usage delivered twice, a relay killed
mid-session and a server dropped have tests. The node restarted mid-session
has none, and `reserved` arriving after the first request needs checking
against what the node sends.

**Load.** `make load` drives the local stack:

- requests per second and concurrent streams through one relay;
- QUIC against TCP 443 under packet loss, with `netem` on the tunnel;
- media through a relay against straight to the node.

It prints each measure with the machine it ran on. The last pull request
writes the numbers into RELIABILITY and the scaling stages.

## Decision log

- **2026-11-07. A devnet of our own, not a public testnet** (`lfm-c2w`).
  Anvil with the protocol's own deployment runs offline, in CI, with no
  faucet, no shared state and no keys beyond test ones. A public testnet
  would test the same code against someone else's uptime.
- **2026-11-07. Nightly, not on every pull request.** `make check` already
  takes about ten of CI's twenty minutes; the end-to-end run adds a chain,
  rounds and redemptions. `make contract` keeps testing each part on every
  pull request.

- **2026-11-07. The devnet** (`lfm-c2w.2`). Anvil with the protocol's
  contracts, deployed by its own hardhat-deploy scripts in a Docker build
  from the head of its `delta` branch (`46c24fe`), and kept as anvil state.
  Whether that commit's contracts are byte for byte the ones Arbitrum One
  runs is not checked. On a local network the scripts deploy
  `AdjustableRoundsManager`, which keeps its own block number: a test passes
  a round with its `mineBlocks`, gives it a block hash with `setBlockHash`,
  and initializes it. The Minter reads L1's circulating supply from an
  `L2LPTDataCache`, which only Arbitrum has, so the protocol's own dummy is
  deployed and registered too; without it no round initializes. A stand-in
  ETH/USD feed answers 2,000 USD an ether at the latest block's time, and
  anvil mines a block a second to keep it fresh.

- **2026-11-07. The paid node** (`lfm-c2w.3`). A Compose file laid over
  the stack's: a one-shot setup job, the node's image with foundry's `cast`,
  creates the accounts with the node's own `account create`, funds them
  from anvil, registers the orchestrator with `orchestrator register`, and
  passes a round so it is active; then writes the environment the paid node
  and the signer source at start, since the contracts' addresses are only
  known once the chain runs. The signer runs without Kafka, which only
  accounting needs. The node checks its feed's description says ETH / USD,
  which the stand-in now does.

- **2026-11-07. Paying and redeeming** (`lfm-c2w.4`). The test is the
  customer: it asks the node for work with the signer's address, takes the
  402 challenge to the signer's `/generate-live-payment`, and asks again
  with the two headers the signer answers; a live session pays again as it
  runs. No gateway SDK is needed: the challenge's `payment_params` pass
  through as they are. Every ticket wins, the largest winning probability
  the node accepts, so the run is the same every time. The test checks the
  money three ways: the node's settled tickets, the signer's deposit on
  chain, and the pool's ledger, which must agree to the wei, also after the
  reader restarts and delivers everything again.

- **2026-11-07. The week closes by moving the pool's clock** (`lfm-c2w.9`).
  The node stamps a redemption with the time it settled, so the run's
  redemptions fall in the current week, which closes only after next
  Monday. The pool gains one clock, which a test stack moves ahead with
  `clock_offset`: the run restarts the pool a week and an hour ahead once
  the ledger holds the week's redemptions and usage. The pool refuses an
  offset unless it pays on the local test chain, so no pool paying real
  money can close a week early. Rejected: a fake time library, which Go's
  static binaries ignore; and scheduling the run across a Monday, which
  makes it weekly.

- **2026-11-08. The end-to-end run** (`lfm-c2w.5`). A Go test in
  `fleet/contracttest`, beside the paid node's, not the web journey: it
  needs the Compose stack on the devnet, which the journey's harness does
  not run. Alice acts through the pool's API, signing with `cast` in the
  chain container, so the fleet module needs no Ethereum library; the
  journey already drives the sites. Her server runs the command her
  credential comes with (`lfm-c2w.10`). The setup job makes the pool's
  payout wallet; the pool restarts a week ahead to close the week
  (`lfm-c2w.9`). Only her server serves, so the expected payment is what
  the node redeemed less the 15% commission, and the pool's line, the
  chain and the test must agree to the wei. `.github/workflows/nightly.yml`
  runs `make devnet` at 03:00 UTC, so a run never spans Monday 00:00.

- **2026-11-08. `make load`** (`lfm-c2w.7`). A command against the running
  stack, not a test: it measures, and prints what it measured with the
  machine. It raises the deployments' capacities while it runs, so the
  node refuses nothing it measures, and puts them back. Packet loss comes
  from `tc netem` in a sidecar sharing the agent's network namespace, on the
  interface that leads to the relay; this works under rootless Docker. The
  fake app gains `?bytes=N` on a live start, to publish media in 1 MiB
  segments and time it.

- **2026-11-08. The scaling triggers** (`lfm-c2w.8`). Stage 1 moves on at
  80% of the request rate one relay carried (2,900 of 3,600 a second, once
  `lfm-9dr` fixed the agent), at a
  p99 above 10 ms, or when tunnelled media nears the relay's bandwidth: the
  request rate is what limited it, while 500 held sessions cost it nothing
  measurable. The numbers come from a machine shared with the node, the
  agents and the apps, so they are floors; RELIABILITY and the stages say
  to measure again on a relay's own hardware. Stage 2's trigger stays the
  node's documented limits.

## Questions to answer first

Each is answered in the bead that needs it, and recorded here:

- What a client needs to pay through the signer: the node's discovery,
  the signer's API, and the ticket parameters a devnet node offers.
  Answered in `lfm-c2w.4`: no discovery, only the app's URL and the signer's
  address. The node's 402 challenge carries its ticket parameters, which
  the signer turns into the payment headers (`dev/README.md`, the devnet).
- What the node sends when `reserved` arrives after the first request, and
  whether that fault can happen with the pinned node at all. Answered in
  `lfm-c2w.6`: the node decides the order, so no contract test can force
  it, and the relay keeps the session where its first request went, which
  a relay unit test pins. Since `lfm-n4f` the first request opens the
  session, so a late `reserved` finds it open and changes nothing.

## Surprises

- **Redemptions are one at a time per payer, each waiting for finality**
  (`lfm-c2w.4`). The node submits a payer's next ticket only once the last
  redemption is final, by the chain's `finalized` block. Anvil finalizes 64
  blocks deep by default, over a minute a ticket at a block a second, so
  the devnet finalizes two blocks deep. On Arbitrum One a backlog of
  winning tickets from one signer drains at the same pace, one finalization
  at a time; RELIABILITY now says so (`lfm-3ow`).
- **The relay trusted every o2r event, and the node's trickle drops them**
  (`lfm-c2w.7`, fixed in `lfm-n4f`). The first `make load` run refused
  31,527 requests at 8 in flight and left gpu-1 full after it: lost
  `released` events held places forever, and lost `reserved` events lost
  usage. The relay now opens a session on its first request, ends a
  single-shot one once answered, and reconciles against each heartbeat's
  list of the node's live sessions.
- **The agent ran out of ports dialing its app** (`lfm-9dr`). At 128
  requests in flight the node answered over 1,300 of them 502; its metrics
  put the 5xx upstream, and gpu-1's agent logged "cannot assign requested
  address" dialing the fake app. Its proxy kept Go's default two idle
  connections per host. With 256 per app, the relay carries 3,600 requests
  a second at 128 in flight, and QUIC's odd result at 1% loss (`lfm-d89`)
  went away with it: those runs began right after the 128 phase, likely
  while the agent's closed connections still held its ports.
- **A contract test that started no agent started them all**
  (`lfm-c2w.5`). `compose up` with no service names starts every service,
  so the operator's agents connected, and gpu-3, which serves `applied`,
  took the end-to-end run's requests; the pool booked them as the
  operator's. The stack now starts only what a test names, and the
  owner's-agent test serves a deployment of its own (`lfm-c2w.10`).

## Outcome

Closed 2026-11-08, with roadmap step 8 done, and with it the roadmap. Ten
pull requests of the epic's own (#88, #89, #91 to #96, #98, #99) and six
for what turned up along the way (#90, #97, #100 to #103) made the three
claims and tested them:

- **Money moves for real.** `make devnet` builds Livepeer's contracts on
  anvil and runs the pinned node as a paid orchestrator with a funded
  signer. A customer pays a single-shot request and a live session through
  the signer, the node redeems every ticket, and the node's database, the
  signer's deposit on chain and the pool's ledger agree to the wei. In the
  end-to-end run, Alice applies, runs the agent's published image with the
  command her credential comes with, serves a paid week, and is paid
  exactly what the node redeemed less the commission.
  `.github/workflows/nightly.yml` runs both at 03:00 UTC; its first run on
  `main` passed in 12 minutes.
- **Faults are survived.** Each of the five faults the testing strategy
  names has a test that runs on every pull request. Writing them found
  that a node which crashes never releases its sessions, which the relay
  now ends itself, and that a relay crash lost its open sessions' usage,
  which it now checkpoints every second (`lfm-qfl`).
- **The scaling stages have numbers.** `make load` measured one relay at
  3,600 single-shot requests a second, at a p99 of 77 ms with 128 in
  flight, and QUIC holding at 5% packet loss where TCP 443 fell to a
  seventh. Stage 1 moves on at 80% of that rate or a p99 above 10 ms.
  RELIABILITY says what was measured on which machine, and that these are
  floors until measured on a relay's own hardware.

`make load` found three defects that no functional test had, all fixed
before the numbers were written: the relay trusted o2r events the node's
trickle drops under load (`lfm-n4f`), and both the relay and the agent ran
out of ports, dialing the node and the apps (`lfm-3kc`, `lfm-9dr`).

Open threads, each a bead or noted here:

- The node's pin moves to a release with multi-app registration once one
  is out (`lfm-10z`); v1.0.6 is the latest and does not have it.
- The relay has no metrics or traces of its own; `make load` reads its
  CPU and memory from Docker.
- Sessions are measured only to 500 through one relay, and the load
  numbers come from a machine the relay shared with everything else.
- Whether the devnet's contracts, from the protocol's `delta` branch, are
  byte for byte the ones Arbitrum One runs is not checked.
- From step 7, still open: fleet control's own API and console can retire
  or remove a member's server without the pool knowing, and nothing
  reports the sites' own errors.
