# An operator's fleet

Status: built. `make contract` installs it from `deploy/`, as
[the install guide](../../deploy/README.md) says, with this checkout's images,
and runs the relay, the agents and rotation against the pinned node; the
console runs in a browser against fleet control, and the CLI against it in
unit tests; `make devnet` reconciles usage with a node that charges.

Dana runs a Livepeer orchestrator and twelve GPU servers in two colocation
sites. The servers sit behind NAT and accept no inbound connections, and Dana
does not want to keep a static list of them in the node's configuration.

## Journey

1. **Install beside the node.** Dana follows the install guide: the node,
   fleet control, one relay, the console, and Caddy in front, on the
   orchestrator's host, from the release's images. The relay holds the node's
   bootstrap secret, which is all that lets a runner register; the node's
   runner grant lets it send requests to the relay's private address on the
   host's own network.
   `TestAnOperatorInstallsFromTheExample`.
2. **Sign in.** Dana opens the fleet console, or uses the CLI, with the API
   token. Console: 'signs in, adds a server and shows its credential once,
   holds an instance, and signs out'. CLI:
   `TestTheTokenComesFromTheEnvironmentOrAFile`. She is the owner: her token
   is the one in fleet control's config. She gives Eli, who works with her, a
   token of his own, shown once, and takes it back when he leaves, without
   changing hers; the console says who is signed in.
   `TestTheOwnerGivesAnOperatorATokenOfTheirOwn`,
   `TestARemovedOperatorIsRefusedAtOnce`,
   `TestTheOwnerAddsListsAndRemovesOperatorsFromATerminal`; console: 'the
   owner gives an operator a token of their own, who signs in with it, and
   takes it back'. Whatever either of them changes afterwards is recorded
   under their name, with when, what and to what, and Dana reads it with
   `fleet audit` or on the console's Audit log.
   `TestEachChangeAnOperatorMakesIsRecordedWithTheirName`,
   `TestAChangeAndItsAuditEntryAreKeptTogether`,
   `TestTheOperatorReadsWhoChangedWhat`; console: 'shows who changed what,
   newest first: a named operator’s change under their name'.
3. **Define a deployment.** The capability (`chat`), the container image pinned
   by digest, with the model in its command, the mode (single-shot), the price
   in USD per hour or per request, the session cap, and a test: a request and
   what a good answer looks like. A test of an app that takes files, such as
   speech to text, uploads one: a sample fleet control comes with, or a file
   Dana uploaded once. `TestADeploymentIsPutReadAndListed`,
   `TestTheOperatorUploadsATestFileAndRelaysFetchIt`; console: 'creates a
   deployment, changes its price and keeps it, writes its test, and deletes
   it', 'uploads a file a test sends, and saves a test that uploads it'.
4. **Add a server.** The console, or `fleet server add`, shows the server's
   credential once, with the command that starts the fleet agent. Dana runs it
   on the server. `TestEachCredentialComesWithTheCommandThatStartsTheAgent`,
   `TestANewCredentialComesWithTheCommandThatStartsTheAgent`,
   `TestAServersOwnerStartsTheAgentWithTheCommandFleetControlGives`.
5. **The server comes online.** The agent dials the relay, over QUIC or a
   WebSocket on TCP 443, receives its desired state, and starts the app. An
   agent that fell back to TCP moves to QUIC once QUIC opens and nothing runs
   on its tunnel (`TestAnAgentOnItsFallbackMovesToItsFirstTransportOnceIdle`,
   `TestAServerMovesToQUICOnlyWhileNoSessionIsBoundToItsTunnel`). The
   Fleet control shows the image the agent runs, beside the one it wants
   (`fleet agents`, and the servers page's Agent column). The
   relay tests the instance; a pass takes it off probation and into rotation,
   by fleet control's rule (three failures in a row take it out, three passes
   bring it back), and the node's discovery shows more capacity for the
   deployment. An instance that stays out says why: Dana reads what each test
   of the server found, newest first, with `fleet server tests`, or Tests on
   the server's row in the console. Contract test: 'an agent runs the apps
   its desired state names, and they serve';
   `TestPassingItsTestTakesAnInstanceOffProbation`,
   `TestTheOperatorReadsWhatAServersTestsFound`; console: 'shows what a relay’s
   tests of a server found, newest first, and says when there are none'.
6. **Customers use it.** Dana sees usage per server and per deployment, by
   hour and by day, and exports it for her own accounting, from the console or
   `fleet usage --csv`. `TestTheOperatorReadsUsageByServerOrDeploymentByHourOrDay`,
   `TestUsageIsReadByServerByHourAndExportedAsCSV`; console: 'shows what a
   relay delivered, by deployment and by server, each day and hour, and
   exports it'.
7. **Change the price.** New sessions pay the new price; sessions already running
   keep the one they started at: the relay books each at the price agreed when
   it was reserved, and the node keeps the price it quoted.
   `TestASessionIsWorthItsTimeAtThePriceAgreedWhenItWasReserved`,
   `TestAnUpdateChangesWhatTheRelayServes`.
8. **Change what a server runs.** Dana gives a server other deployments from
   the console. Each instance it no longer runs leaves rotation and finishes
   its sessions before it goes; the new ones start on probation. Where a
   server's GPUs take more or fewer sessions than most, Dana caps what its
   instance takes, above or below the deployment's capacity. Contract test: 'an
   instance taken off its server finishes its session, then goes', 'an
   instance capped takes only as many sessions as its cap';
   `TestTheOperatorCapsAnInstance`.
9. **Change what a deployment runs.** Dana puts the deployment again with a
   new image, command or port. Its instances move a quarter at a time, idle
   ones first: each stops taking sessions, finishes those it has, is given
   the new spec, and returns once its test passes. The last one serving
   waits until another does, so a spec that fails its test does not take the
   deployment down. An instance whose sessions do not finish in time, 15
   minutes, or twelve hours for a persistent deployment's live streams, is
   put back on its old spec, cutting none of them, and tried again an hour
   later. She follows it with `fleet rollouts`, or on the
   console's deployments page, which says how many instances are done and
   where each of the others is, and asks again every few seconds while one
   is on its way.
   `TestTheOnlyInstanceServingWaitsWhileAnotherIsConnected`,
   `TestARolloutMovesAnInstanceToTheNewSpecOnceItsSessionsFinish`,
   `TestARolloutPutsBackAnInstanceThatDoesNotEmptyAndHoldsItAgainLater`,
   `TestTheOperatorReadsHowFarARolloutHasGot`; console: 'shows a rollout
   moving an instance to a new spec: finishing its session, waiting for its
   test, done'.
10. **Upgrade.** Dana sets the new version on the orchestrator's host and
    starts it again. Fleet control, the relay and the console move at once;
    then fleet control moves each server's agent, a few at a time and only
    once its server is idle, and Dana goes to no server. `fleet agents`
    shows how far it has got. `TestAgentsMoveAFewServersAtATimeIdleFirst`,
    `TestAnAgentIsToldItsNewImageOnceItsServerIsIdle`,
    `TestAServerThatAloneServesADeploymentWaitsForAnother`,
    `TestAnAgentReplacesItselfWithTheImageItsStateNames`,
    `TestAnOperatorInstallsFromTheExample`.
11. **Retire a server.** It leaves rotation, finishes the sessions it is serving,
    and is removed; its credential stops working. Contract test: 'a retired
    server finishes its session and is then refused'.

## Acceptance criteria

- No server in the fleet has a public address, an open port, or an entry in the
  node's static runner file. The agent dials out and publishes nothing; its
  apps are reached only through its tunnel; the install names no runner file.
  Contract test: 'reaches the app only through the tunnel';
  `TestTheGeneratedFileIsWhatAServerRuns`; `TestAnOperatorInstallsFromTheExample`.
- A price is set only in fleet control. Nothing a server sends can change what
  the node charges. Relays register each deployment at the price fleet control
  gives, and the node takes registrations only with its bootstrap secret, which
  no server holds. `TestTheSnapshotRegistersEveryDeploymentAtTheOperatorsPrice`;
  contract test: 'a heartbeat without the bootstrap secret is refused'.
- A server that loses its network stops receiving new sessions once its tunnel
  goes quiet, at QUIC's 15 s idle timeout or TCP's 30 s, and the sessions it
  was serving are released then, so their customers stop being charged.
  Contract test: 'a server that loses its network has its session released and
  its capacity taken off once its tunnel goes quiet' (measured on QUIC: 20 s
  from the cut to the node releasing the session); for a server stopped
  cleanly, at once: 'a session whose server leaves is released on the node'.
- An instance that fails its test never enters rotation. Contract test: 'an
  instance enters rotation once its test passes, and one that fails never
  does'.
- Every console action is also possible through the CLI and the Control API.
  `TestTheOperatorRunsAFleetFromATerminal`,
  `TestTheOperatorChangesDeploymentsAndServersFromATerminal`,
  `TestTheOperatorCapsAnInstance`,
  `TestTheOperatorListsAndUploadsTheFilesTestsSend`,
  `TestUsageIsReadByServerByHourAndExportedAsCSV`.
- Usage per deployment can be reconciled against the node's charge metrics for
  the same registration, and a drift larger than one payment interval per
  session raises an alert. The node charges a live session every second and a
  single-shot request once, so a relay beside a node that charges warns
  (`usage_drift`) when the two part by more than two seconds a live session, or
  by more than the requests under way.
  `TestTheNodeChargingMoreThanTheRelayMeteredIsDrift` and the drift tests
  beside it; `make devnet`: the node labels its charges as the relay reads them,
  and the end-to-end run finds no drift.
