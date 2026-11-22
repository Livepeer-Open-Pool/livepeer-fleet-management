# Security

Who can reach what, and which secret lives where.

## Trust boundaries

| Boundary | Rule |
| --- | --- |
| The node's bootstrap credential | Held by relays only, never by a server. It is all that lets a runner register with the node, at any price, so whoever holds it sets prices. |
| Server to relay | One credential per server, checked when the tunnel opens and stored only as a hash. The agent checks the relay's TLS identity. Revoking a credential disconnects the server at once. |
| Desired state | Signed by fleet control with an Ed25519 key, over the server's id, the time of issue and the file. The agent accepts a file only if the operator's key verifies it, it names this server, it is no older than the one the agent runs, and the agent's own allowlist accepts it: app containers on private networks, nothing reaching outside them. The relay only carries it. |
| Relay to server | Requests for sessions bound to that server, its deployments' tests, its sessions' events and its desired state. Payment headers are removed. A test carries no session headers unless the operator's test names them, so an app can tell a test from paid work. |
| Fallback media path | The agent carries what it accepts on its fallback listener, on the server's own network, and looks at none of it; the relay forwards only to the node's TLS proxy (`node_tls_address`), refusing any stream that asks for anything else. TLS runs end to end between app and node; the relay sees encrypted bytes. Neither is an open proxy. For the apps it runs, the agent listens in its own container, which publishes no port, so only containers on the networks it joined reach it; and it answers for one name there, the node's, which comes in the desired state the operator's key signed, as a name and a port and nothing else. An app that asks for the node by that name gets the agent whether or not the name is the node's in DNS: the agent answers for it only where the server did not reach the address, and what it carries goes to the node's TLS proxy alone, so a wrong name there breaks the app's TLS and reaches nothing else. |
| Pool to fleet control | An authenticated API on the private network. The pool calls it with the operator's API token, read from the file `control_token_file` names: to read the usage log, to register approved members' servers, and to forward the operator's fleet calls from the admin site. It forwards only fleet control's servers, deployments, the files tests upload, usage and signing key, never a call that retires or removes a member's server, changes what it runs, or caps it, only for an operator session or the pool's API token, and with its own token in place of the caller's, so fleet control's token never reaches a browser; cookies and origins are not forwarded. The credential fleet control answers a new server is dropped unread; the member is issued their own later. |
| Relays to fleet control | The relays' token, kept by fleet control as its SHA-256, opens only `/v1/relay/`, which includes reading the files tests upload; an operator's token opens the rest. A relay learns each server's credential only as its SHA-256, and a replaced or removed credential closes the server's tunnel at once. |
| Fleet console and CLI | Reach only the Control API, with an operator's token. The owner's is the one in the file fleet control's config names (`api_token_file`); the owner gives each other person a token of their own, which fleet control makes, shows once and keeps as its SHA-256, and takes it back at once without changing anyone else's. A named operator does everything the owner does but add and remove operators. The pool calls fleet control with the owner's token. Every change made through the Control API leaves an entry in fleet control's audit log, written in the change's own transaction: who (the owner, or the operator's name), when, what and to what. A change whose entry cannot be written is not made. An entry holds no credential and no token. The pool's changes are the owner's there; the pool's own audit log names the person. |
| The apps' error reports | `POST /v1/client-errors` on fleet control, for the console, and `POST /v1/public/client-errors` on the pool, for its three sites, take no token: a page fails before sign-in as well as after. So neither service trusts anything sent there. A report must hold to its contract, which has no field over a thousand characters, keeps the message to one line and the page to a path without its query; a body over 8 KiB is refused; thirty reports are logged a minute and the rest dropped. It is logged as JSON, so its text cannot begin a log line of its own, and nothing reads a report back. An app sends the error's message and stack, the page's path, and the component Gyral names: no token, and no address query, where a sign-in link keeps its code. The install serves fleet control on 127.0.0.1 only; the pool's endpoint faces the internet with its public API, so anyone can write those thirty lines a minute to the pool's log, and no more. |
| Member site | Reaches only the regions' pools, as the wallet the member signs in with. It holds no key: the browser's wallet signs the sign-in message and the application, and shows the member what they sign. It keeps the session in local storage, as the admin site does, under the same policy. |
| Admin site | Reaches only the regions' pools, after the operator signs in with a mailed code, and fleet control only through them. It keeps the session in the browser's local storage until the operator signs out or a region refuses it. Its policy runs only its own scripts and calls only the regions' pools, so a script injected into a page can neither load nor send the session elsewhere. |
| Redemption reader | It opens the node's payments database read-only, on the node's host, as the node's user. The install mounts the node's data volume into its container, writable, since reading a database another process writes takes its lock file. That volume holds the payments database alone: the node's keystore, its password and its RPC address are in a volume of their own, `node-keys`, which only the node's container mounts, and the install's test looks for a keystore from the reader's container and finds none. It delivers to the pool's API with a token of its own, which the pool keeps only as its SHA-256 and accepts nowhere else. |
| The pool's API | The reader's token opens only `POST /v1/redemptions`, which the install (`deploy/pool.yaml`) keeps off the internet: the reader delivers on the host's own network, and Caddy answers 404 for that path at the pool's public name. The rest of the API is public there, since members' browsers call it. The operator's endpoints (windows, batches, payouts, publishing terms, deciding applications and requests for servers, settings, the audit log) take the operator's API token (`api_token_file`), which the pool keeps only as its SHA-256; all but windows and batches also take an operator session. Every operator action that changes something is written to the audit log, with the operator's address for a session or `api token` for the token, in the same transaction as the change, for changes to the pool's own records. A fleet call the pool forwards is written once fleet control has made it; if that write fails the change stands, and the pool logs `audit_failed`. A wallet session applies and reads its own applications; a member's session also reaches the member's own servers, retires them, and reaches their test results and credentials, their requests for more, and their earnings, and nothing of anyone else's. A banned member's session reaches only their membership, with the reason, and the applications their wallet made. Reading the terms in force needs no sign-in, and neither does `/v1/public/`: the region's commission and terms of payout, its deployments' prices and capabilities without their images or settings, and its leaderboard, which names each active member by display name and the address they are paid at, as the fork's did; payouts to that address are public on chain. Browsers may call it only from the origins the `sites` section lists. |
| Signing in to the pool | Members and applicants sign a Sign-In with Ethereum message: addressed to one of the pool's sites, on the pool's chain, at most 15 minutes old, with a nonce the pool gave out, which works once. The operator signs in with a six-digit code mailed to the operator's address, good once for ten minutes and ended by five wrong guesses. Asking for a code answers the same for every address, so it never tells whose address is the operator's. Either way the answer is a session token: the role, the address or email, and an expiry, signed with HMAC-SHA256 under the session secret. A session cannot be revoked before it expires (12 hours by default). |
| An application | The applicant's wallet signs a text naming the region, its address, every server with its GPUs, and each version of the terms in force by its SHA-256. The pool builds that text again from what was submitted and the terms in force, and takes the application only if the wallet signed it; the text and signature are kept as the record of what was accepted. The database holds one waiting application, and one member, per address. |
| The payout wallet | Its key is a go-ethereum keystore, opened at start with a password; both come from files the `payouts` section names, and neither is logged. The chain's RPC address often holds its provider's key, so it can come from a file too (`rpc_file`), and no error the chain returns says it: not the log, and not the wallet's or a payment's problem, which the admin site shows. It signs only plain transfers to the addresses approved payouts name, on the chain the section names, and sends nothing through a node that answers for another chain. It must be the pool's alone: the pool reads a spent nonce with no receipt as one of its own transactions, mined. |
| The member's machine | The agent holds the Docker socket, which is effectively root on that machine, and the command that starts it runs it as root for that reason. It pulls apps' images with the registry logins its server's owner puts in `/etc/fleet-agent/docker`, which its command mounts read-only; they stay on that server, and never pass through fleet control, the relay or the desired state. An operator whose apps' images are private gives a server a login that may only pull: whoever runs an app on their machine can read its image either way. The signed desired state may name the image of the agent itself, and an agent that runs another replaces itself with it. That trusts the operator's key no further than before: the same signature already chooses every image the server runs, with the same socket. Its credential is in its environment, which only root on that machine can read (`docker inspect`). The image is the one the operator names in fleet control's `agent` config, published from this repository's version tags to the operator's registry (the row below). The pool's terms say so. It runs only what a desired state that passed its checks names, in a Compose project of its own, and puts its own container on its apps' networks. |
| The registry | Our images are published to `registry.livepeer.tools/livepeer-open-pool/`, the operator's own registry, which takes a push from anyone, without a login, and will go on doing so: anyone can push over a tag with other contents. So the install does not pull by tag. The release records the digest each image's own push gave and attaches `images.env` to the tag's GitHub release, naming every image as `<image>:<tag>@sha256:<digest>`; the guides put it in the install's `.env`, `deploy/`'s Compose files take every image of ours from it and start nothing without it, and fleet control's `agent` image comes from it too, so the agent servers start, and the one fleet control moves them to, is pinned as well. A push after the release changes nothing an install runs (`lfm-2z5`; `tools/release` fails on an image of ours named by tag). What remains trusted is who can push a version tag here and edit its release: `images.env` comes from GitHub, as the code does. |
| CI | `make check` and the nightly run execute on the operator's own runners, where a job is effectively root on the runner's host. The runners take only pushes, manual runs and schedules from this repository, and refuse pull requests' events, so whoever can push a branch here can run code on those hosts: write access goes only to people the operator trusts with them. The release runs on GitHub's machines: its images' job holds no credential, since the registry asks for none, and its CLIs' job has the job's token, to attach them to the tag's release. |
| Customer data | A member's server sees the inputs and outputs of the sessions it serves. Tests, fleet control's rotation rules and bans are the defenses: a ban holds every instance of the member's servers out of rotation and replaces their credentials, so they disconnect at once; nothing here prevents a member from reading what it serves. |

## Secrets

- Read from files, or by the CLIs from their environment, never from our
  binaries' flags, and never written to logs. The one exception is the
  agent's start command, which carries the server's credential as a
  `docker run -e` argument, into an environment only root on that machine
  reads.
- Never committed. `.gitignore` excludes `secrets/` and `.env` files.
- The pool's session secret (`session_secret_file`, at least 32 bytes) signs
  every session; regions that share it accept each other's sessions. Every
  region shares it, and the operator's address, so that the admin site's one
  sign-in works in all of them; a session stolen from one region therefore
  works in every region until it expires. The mail
  API's key comes from `api_key_file`. The operator's sign-in code is mailed
  and never logged: without mail set up, no code is sent.
- Credentials and session tokens are stored as hashes where the system only needs
  to check them. Fleet control keeps each server's credential, and each
  operator's API token, only as their SHA-256; a server's credential is shown
  once, when it is issued. A member takes theirs through the pool, which passes
  it on from fleet control and keeps and logs nothing of it.
- The node's public address serves HTTPS from the operator's reverse proxy; the
  relay trusts it by `node_ca_file` or the system's roots, and registers there,
  so the bootstrap credential travels under TLS. Apps reach it with
  the session token the node gave them, so a server reaches only its own
  sessions' callbacks and channels.
- A relay that takes QUIC tunnels reads its TLS certificate and key from files
  its config names; agents check the certificate against `relay_ca_file` or the
  system's roots. For a certificate no public authority signed, fleet
  control's agent config names it too (`relay_ca_file`), and the command each
  credential comes with carries it (`FLEET_RELAY_CA`), as it carries fleet
  control's public key. The WebSocket tunnel is checked against the system's
  roots only. The local stack's certificate is self-signed, made by
  `tools/devenv`.
- Fleet control's signing key lives in the file `signing_key_file` names,
  created the first time with mode 0600. Agents are installed with its public
  half (`GET /v1/signing-key`), so losing the file means installing every
  agent again.
- A relay keeps, in its state directory, the token of each session it has
  open, in its meter's checkpoint, readable by its owner alone: with it a
  relay that starts again releases the session on the node.
- A relay keeps the runner credential the node issued it in its state
  directory, in a file only the relay's user can read (mode 0600), so a restart
  re-attaches to its registration. Unregistering deletes it.

## Web

Every site sends a Content-Security-Policy. Tokens are bearer tokens in browser
storage, so script injection is the main risk; no page renders HTML from data.

## Reporting a vulnerability

Tell the maintainers privately through the repository's security advisories.
Do not open a public issue.
