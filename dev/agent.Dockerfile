# A fleet agent for the local stack and the contract test, built from
# fleet/cmd/fleet-agent. It listens on no port, so it has no health check.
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
