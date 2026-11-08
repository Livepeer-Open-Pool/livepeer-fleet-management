# The devnet: anvil with Livepeer's protocol contracts deployed by the
# protocol's own scripts, from a pinned commit, plus a stand-in ETH/USD feed
# (lfm-c2w.2). Deploying takes minutes, so the image keeps anvil's state once
# deployed and starts from it; /devnet/addresses.json names each contract.
# Build from the repository root: docker build -f dev/devnet/Dockerfile .

# Foundry's anvil 1.5.1, pinned by digest as the contract tests pin it.
ARG FOUNDRY=ghcr.io/foundry-rs/foundry@sha256:3a70bfa9bd2c732a767bb60d12c8770b40e8f9b6cca28efc4b12b1be81c7f28e
# Node 16, which the protocol's CI builds with.
ARG NODE=node@sha256:cd59a61258b82b86c1ff0ead50c8a689f6c3483c5ed21036e11ee741add419eb

FROM ${NODE} AS node

# The foundry image's glibc is newer than Node's Debian, so Node joins it.
FROM ${FOUNDRY} AS deploy
USER root
RUN apt-get update \
    && apt-get install -y --no-install-recommends git ca-certificates python3 make g++ \
    && rm -rf /var/lib/apt/lists/*
COPY --from=node /usr/local /usr/local
COPY --from=node /opt /opt

# The protocol's delta branch, as deployed on Arbitrum One.
ARG PROTOCOL_COMMIT=46c24fef8c7ccccfb4a55038bd80af7799c904c7
WORKDIR /protocol
RUN git init -q \
    && git remote add origin https://github.com/livepeer/protocol.git \
    && git fetch -q --depth 1 origin "${PROTOCOL_COMMIT}" \
    && git checkout -q FETCH_HEAD \
    && git submodule update -q --init --recursive --depth 1
RUN yarn install --frozen-lockfile --network-timeout 600000
COPY dev/devnet/DevnetPriceFeed.sol contracts/test/DevnetPriceFeed.sol
COPY dev/devnet/deploy_devnet.ts deploy/deploy_devnet.ts
RUN yarn compile
COPY dev/devnet/deploy.sh /deploy.sh
RUN mkdir /devnet && sh /deploy.sh

FROM ${FOUNDRY}
COPY --from=deploy /devnet /devnet
EXPOSE 8545
# A block a second keeps the stand-in feed's time fresh.
ENTRYPOINT ["anvil", "--load-state", "/devnet/state.json", "--host", "0.0.0.0", "--port", "8545", "--chain-id", "31337", "--block-time", "1", "--slots-in-an-epoch", "1"]
