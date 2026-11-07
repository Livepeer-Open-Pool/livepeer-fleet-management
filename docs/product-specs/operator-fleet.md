# An operator's fleet

Status: specified.

Dana runs a Livepeer orchestrator and twelve GPU servers in two colocation
sites. The servers sit behind NAT and accept no inbound connections, and Dana
does not want to keep a static list of them in the node's configuration.

## Journey

1. **Install beside the node.** Dana runs `livepeer/node`, fleet control and one
   relay on the orchestrator's host. The relay holds the node's bootstrap
   credential; the node is told to allow the relay's private address as a runner
   destination.
2. **Sign in.** Dana opens the fleet console, or uses the CLI with an API token.
3. **Define a deployment.** The capability (`chat`), the container image pinned
   by digest, the model and its revision, the mode (single-shot), the price in
   USD per hour or per request, the session cap, and a test: a request and what
   a good answer looks like. A test of an app that takes files, such as speech
   to text, uploads one: a sample fleet control comes with, or a file Dana
   uploaded once.
4. **Add a server.** The console shows the server's credential once, with the
   command that starts the fleet agent. Dana runs it on the server.
5. **The server comes online.** The agent dials the relay, receives its desired
   state, and starts the app. Fleet control tests the instance; when it passes,
   Dana's rule puts it into rotation, and the node's discovery shows more
   capacity for the deployment.
6. **Customers use it.** Dana sees usage per server and per deployment, by hour
   and by day, and exports it for her own accounting.
7. **Change the price.** New sessions pay the new price; sessions already running
   keep the one they started at.
8. **Change what a server runs.** Dana gives a server other deployments from
   the console. Each instance it no longer runs leaves rotation and finishes
   its sessions before it goes; the new ones start on probation. Where a
   server's GPUs take more or fewer sessions than most, Dana caps what its
   instance takes, above or below the deployment's capacity.
9. **Retire a server.** It leaves rotation, finishes the sessions it is serving,
   and is removed; its credential stops working.

## Acceptance criteria

- No server in the fleet has a public address, an open port, or an entry in the
  node's static runner file.
- A price is set only in fleet control. Nothing a server sends can change what
  the node charges.
- A server that loses its network stops receiving new sessions at once, and the
  sessions it was serving are released, so their customers stop being charged.
- An instance that fails its test never enters rotation.
- Every console action is also possible through the CLI and the Control API.
- Usage per deployment can be reconciled against the node's charge metrics for
  the same registration, and a drift larger than one payment interval per
  session raises an alert.
