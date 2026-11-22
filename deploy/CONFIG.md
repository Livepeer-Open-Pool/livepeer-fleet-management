# Settings

Every setting each binary of ours reads. Each config is a JSON file, named
with `-config`; an unknown field is refused, so a typo is not ignored. A
setting whose name ends in `_file` names a file to read a value from:
secrets come from files, never from the config itself. The fleet agent, as
a credential's command starts it, reads its environment instead.

The install's files set most of these for you: [the Fleet Manager's
guide](README.md), [the pool's](POOL.md). `make docs` holds this page to the
code both ways: a setting a config reads has a row here, and a row here names
a setting a config still reads.

## Fleet control

`fleet-control -config control.json`

| Setting | Needed | Says |
| --- | --- | --- |
| `listen` | yes | Where the Control API is served, such as `:8080`. |
| `database` | yes | Its SQLite file, an absolute path. |
| `api_token_file` | yes | The file holding the owner's API token. Kept only as its SHA-256. |
| `relay_token_file` | yes | The file holding the token relays present. |
| `signing_key_file` | yes | The key servers' desired state is signed with, an absolute path; made the first time. Losing it means starting every agent again. |
| `console_origins` | no | The origins the console is served from, which may call the API from a browser. None by default. |
| `node_address` | no | The node's public address, a name and a port such as `node.example.com:443`, where live apps make their sessions' channels. Every server's signed state names it, and an agent whose server does not reach it carries its apps' connections there through its tunnel. None by default: then no agent does. |
| `agent` | no | How servers' owners start the fleet agent; with it, each credential comes with the command that does. Its settings follow. |
| `image` | with `agent` | The agent's image, such as `registry.livepeer.tools/livepeer-open-pool/fleet-agent:v0.2.0@sha256:<digest>`, pinned by the digest its push gave; `deploy/compose.yaml` takes it from `FLEET_AGENT_IMAGE`, which the release's `images.env` sets. Also the image fleet control moves running agents to. |
| `relay_url` | with `agent` | The relays' public tunnel endpoint, `wss://`. |
| `relay_quic` | no | Their public QUIC address, `host:port`. |
| `relay_ca_file` | no | Certificates, PEM, that agents trust the relays' QUIC by, for a certificate no public authority signed. |
| `metrics_listen` | no | Where its metrics are served, such as `:9100`: a listener of their own. None by default. |
| `otlp_endpoint` | no | The collector its traces go to, over OTLP/HTTP, such as `http://jaeger:4318`. None by default. |

## The relay

`fleet-relay -config relay.json`

| Setting | Needed | Says |
| --- | --- | --- |
| `relay_id` | yes | The relay's name, which its app ids at the node begin with, such as `relay-1`. |
| `listen` | yes | Where the node reaches the runner endpoint, such as `:7000`. |
| `public_url` | yes | The address the node reaches that endpoint at; it must be within the node's `RunnerGrants`. |
| `tunnel_listen` | yes | Where servers' agents dial in over a WebSocket, such as `:7443`. |
| `quic_listen` | no | The UDP address for tunnels over QUIC. Without it, agents use the WebSocket. |
| `tls_cert_file` | with `quic_listen` | The relay's certificate for QUIC. |
| `tls_key_file` | with `quic_listen` | Its private key, a secret. |
| `node_url` | yes | The node's address for runners: its `RunnerServiceURL`. The node answers 404 under any other name. |
| `node_ca_file` | no | Certificates to trust the node's address by; the system's when empty. |
| `node_bootstrap_secret_file` | yes | The file holding the node's bootstrap secret, read byte for byte. |
| `node_tls_address` | no | The node's TLS proxy, `host:port`: the one place servers' fallback connections are carried to. |
| `node_metrics_url` | no | The node's metrics, for a node that charges: the relay then checks what it metered against what the node charged. |
| `control_url` | yes | Fleet control. |
| `control_token_file` | yes | The file holding the relays' token for fleet control. |
| `state_dir` | yes | What the relay keeps across restarts: its registration, its catalog, its usage not yet delivered. An absolute path only the relay writes. |
| `version` | no | What the relay tells the node it is; the install names its release. `fleet-relay/dev` by default. |
| `metrics_listen` | no | Where its metrics are served, such as `:9101`. None by default. |
| `otlp_endpoint` | no | The collector its traces go to. None by default. |

## The fleet agent

Started by the command a credential comes with, the agent reads its
environment:

| Setting | Needed | Says |
| --- | --- | --- |
| `FLEET_SERVER_ID` | no | The server's name, for the agent's logs; the relay knows the server by its credential. |
| `FLEET_CREDENTIAL` | yes | The server's credential. |
| `FLEET_RELAY_URL` | yes | The relay's tunnel endpoint. |
| `FLEET_RELAY_QUIC` | no | The relay's QUIC address, tried first. |
| `FLEET_RELAY_CA` | no | Certificates to trust the relay's QUIC by: each one's DER in base64, separated by commas. |
| `FLEET_OPERATOR_KEY` | yes | Fleet control's public key, which desired state is signed with. |
| `FLEET_STATE_DIR` | no | Where the agent keeps the last desired state it accepted. `/var/lib/fleet-agent` by default. |
| `FLEET_COMPOSE_PROJECT` | no | The Docker Compose project its apps run in. `fleet` by default. |
| `FLEET_AGENT_CONTAINER` | no | The agent's own container, which joins its apps' networks and which it replaces to upgrade. `fleet-agent` by default. |
| `FLEET_NODE_FALLBACK_LISTEN` | no | Where, on the server's own network, the node's hostname leads when the server cannot reach the node. |
| `FLEET_METRICS_LISTEN` | no | Where its metrics are served, such as `:9104`. None by default: the agent opens no listener unless told. |
| `FLEET_OTLP_ENDPOINT` | no | The collector its traces go to. None by default. |
| `FLEET_QUIC_RETRY_EVERY` | no | How often an agent that fell back to TCP tries QUIC again, while nothing runs on its tunnel, such as `10m`. `10m` by default. |

Started with `-config agent.json`, it reads the same from a file, with
files for its secrets, and may name apps its operator starts by hand:

| Setting | Needed | Says |
| --- | --- | --- |
| `server_id` | no | As `FLEET_SERVER_ID`. |
| `credential_file` | yes | The file holding the server's credential. |
| `relay_url` | yes | As `FLEET_RELAY_URL`. |
| `relay_quic` | no | As `FLEET_RELAY_QUIC`. |
| `relay_ca_file` | no | Certificates, PEM, to trust the relay by; the system's when empty. |
| `operator_key_file` | yes | The file holding fleet control's public key. |
| `state_dir` | yes | As `FLEET_STATE_DIR`. |
| `compose_project` | no | As `FLEET_COMPOSE_PROJECT`. Without it the agent keeps its desired state and runs only the apps below. |
| `agent_container` | no | As `FLEET_AGENT_CONTAINER`. |
| `node_fallback_listen` | no | As `FLEET_NODE_FALLBACK_LISTEN`. |
| `metrics_listen` | no | As `FLEET_METRICS_LISTEN`. |
| `otlp_endpoint` | no | As `FLEET_OTLP_ENDPOINT`. |
| `quic_retry_every` | no | As `FLEET_QUIC_RETRY_EVERY`. |
| `apps` | no | Apps the server's operator starts, each with the two settings below. |
| `deployment` | with `apps` | The deployment the app serves. |
| `url` | with `apps` | The app's local address. |

## The pool

`pool -config pool.json`

The pool's config has sections, each a JSON object of its own; a section's
settings follow its row.

| Setting | Needed | Says |
| --- | --- | --- |
| `listen` | yes | Where the pool's API is served, such as `:8090`. |
| `database` | yes | Its SQLite file, an absolute path. |
| `control_api` | yes | Fleet control's Control API. |
| `control_token_file` | yes | The file holding fleet control's owner token, which the pool calls it with. |
| `reader_token_file` | yes | The file holding the token the redemption reader presents. |
| `api_token_file` | yes | The file holding the operator's token for the pool's API, which `openpool` signs in with. |
| `counts_from` | yes | The first day the pool counts, such as `2026-11-09`: usage and redemptions before it are not booked. |
| `poll_every` | no | How often the ledger reads fleet control's usage log. `1m` by default. |
| `settle_delay` | no | How long after its end a week waits to close, for what is still on its way. `10m` by default. |
| `clock_offset` | no | Moves the pool's clock ahead, so a test stack can close a week without waiting. Refused on any chain but a local test chain. |
| `metrics_listen` | no | Where its metrics are served, such as `:9102`: the API is public, and never answers `/metrics`. None by default. |
| `otlp_endpoint` | no | The collector its traces go to. None by default. |
| **sign_in**, a section | yes | How people sign in. Its settings follow. |
| `session_secret_file` | yes | The file holding the secret sessions are signed with, 32 bytes or more; the same file in every region. |
| `session_ttl` | no | How long a session lasts. `12h` by default. |
| `domains` | yes | The sites wallets may sign in on: the member site's host. |
| `chain_id` | no | The chain a wallet's sign-in names. `42161`, Arbitrum One, by default. The `payouts` section has one too, which it needs: the chain the wallet pays on, and nothing is sent on another. |
| `operator_email` | yes | The one address the operator's sign-in code is mailed to. |
| **mail**, a section | no | The mail API. Without it nothing is mailed, and the operator signs in with the API token only. |
| `api` | with `mail` | The mail API's address; Resend's by default. |
| `api_key_file` | with `mail` | The file holding its key. |
| `from` | with `mail` | The address mail is sent from. |
| **people**, a section | yes | Who the pool is. Its settings follow. |
| `region` | yes | The region's id, such as `us-east`. |
| `region_name` | yes | Its name, for people to read. |
| `admin_site` | yes | The admin site's address, which mailed links lead to. |
| **settings**, a section | no | What the pool starts with; the operator changes both through the API after. |
| `commission` | no | The pool's share of the pot, such as `0.15`. |
| `batches_need_approval` | no | Whether a week's payout waits for the operator's approval. |
| **payouts**, a section | no | The payout wallet. Without it payouts are approved and not sent. |
| `rpc_file` | one of the two | The file holding the chain's JSON-RPC address, which usually holds its provider's key. |
| `rpc` | one of the two | That address in the config itself, for one that holds no key. |
| `keystore_file` | with `payouts` | The wallet's encrypted keystore. |
| `password_file` | with `payouts` | The file holding the keystore's password. |
| `replace_after` | no | How long a payment's transaction may wait unmined before it is replaced with a higher fee. `5m` by default. |
| **sites**, a section | no | The sites that may call the API from a browser. |
| `origins` | with `sites` | Their origins: the admin, member and public sites'. |

## The redemption reader

`pool-redemption-reader -config reader.json`

| Setting | Needed | Says |
| --- | --- | --- |
| `payments_database` | yes | The node's `payments.sqlite`, an absolute path. The reader runs as the node's user and only reads it. |
| `node_id` | yes | The node's name in what the reader delivers, such as `us-east-1`. |
| `pool_api` | yes | The pool, on the host's own network. |
| `pool_token_file` | yes | The file holding the reader's token for the pool. |
| `poll_every` | no | How often it reads the database. `1m` by default. |
| `metrics_listen` | no | Where its metrics are served, such as `:9103`. None by default. |
