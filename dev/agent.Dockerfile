# The fleet agent, built from fleet/cmd/fleet-agent: for the local stack and
# the contract test, and published, on each version tag, as
# registry.livepeer.tools/livepeer-open-pool/fleet-agent (.github/workflows/release.yml).
# It listens on no port, so it has no health check. Without -config it reads
# its settings from its environment, as the command fleet control gives with
# each credential starts it, as root, with the Docker socket.
FROM golang:1.27.2-alpine AS build
# The fleet module requires contracts through a replace to ../contracts.
COPY contracts/ /src/contracts/
WORKDIR /src/fleet
COPY fleet/go.mod fleet/go.sum ./
RUN go mod download
COPY fleet/ ./
RUN CGO_ENABLED=0 GOWORK=off go build -trimpath -o /fleet-agent ./cmd/fleet-agent

FROM alpine:3.24.3
# An agent that runs its desired state drives Docker with Compose.
RUN apk add --no-cache docker-cli docker-cli-compose
COPY --from=build /fleet-agent /usr/local/bin/fleet-agent
# Where the agent keeps the last desired state it accepted.
RUN mkdir -p /var/lib/fleet-agent && chown 65532:65532 /var/lib/fleet-agent
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/fleet-agent"]
