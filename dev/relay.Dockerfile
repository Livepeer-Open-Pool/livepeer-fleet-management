# A relay for the local stack and the contract test, built from
# fleet/cmd/fleet-relay.
FROM golang:1.27.2-alpine AS build
# The fleet module requires contracts through a replace to ../contracts.
COPY contracts/ /src/contracts/
WORKDIR /src/fleet
COPY fleet/go.mod fleet/go.sum ./
RUN go mod download
COPY fleet/ ./
RUN CGO_ENABLED=0 GOWORK=off go build -trimpath -o /fleet-relay ./cmd/fleet-relay

FROM alpine:3.24.3
COPY --from=build /fleet-relay /usr/local/bin/fleet-relay
# The relay keeps its runner credential here; a volume mounted on it starts
# with this owner and mode.
RUN install -d -o 65532 -g 65532 -m 0700 /var/lib/fleet-relay
USER 65532:65532
EXPOSE 7000 7443
HEALTHCHECK --interval=2s --timeout=2s --retries=15 CMD wget -qO- http://127.0.0.1:7000/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/fleet-relay"]
