# A relay for the local stack and the contract test, built from
# fleet/cmd/fleet-relay. The fleet module needs only the standard library.
FROM golang:1.27.2-alpine AS build
WORKDIR /src/fleet
COPY fleet/ ./
RUN CGO_ENABLED=0 GOWORK=off go build -trimpath -o /fleet-relay ./cmd/fleet-relay

FROM alpine:3.24.3
COPY --from=build /fleet-relay /usr/local/bin/fleet-relay
USER 65532:65532
EXPOSE 7000
HEALTHCHECK --interval=2s --timeout=2s --retries=15 CMD wget -qO- http://127.0.0.1:7000/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/fleet-relay"]
