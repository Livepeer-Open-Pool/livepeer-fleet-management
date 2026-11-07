# The devnet's setup job: the pinned node's own CLI, which creates accounts
# and registers the orchestrator as an operator would, and foundry's cast,
# which funds accounts and passes rounds on anvil (dev/devnet/setup.sh).
# Build from the repository root.
ARG FOUNDRY=ghcr.io/foundry-rs/foundry@sha256:3a70bfa9bd2c732a767bb60d12c8770b40e8f9b6cca28efc4b12b1be81c7f28e
ARG NODE=ghcr.io/livepeer/node:sha-d5af6f14f102a3857eb4cdd29d5bdd7f76a31f27

FROM ${FOUNDRY} AS foundry

FROM ${NODE}
COPY --from=foundry /usr/local/bin/cast /usr/local/bin/cast
COPY dev/devnet/setup.sh /usr/local/bin/devnet-setup
# Root, to write owner-only files the node and the signer read as root.
USER 0:0
ENTRYPOINT ["/bin/sh", "/usr/local/bin/devnet-setup"]
